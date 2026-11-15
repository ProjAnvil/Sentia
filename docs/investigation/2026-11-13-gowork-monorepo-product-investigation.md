# go.work 多 module 仓库在 Sentia 中的呈现与管理——产品调研报告

版本 v1.0（2026-11-13）· 状态：待评审 · 范围：只调研、只出方案，不改代码

配套技术调研：`docs/investigation/2026-11-13-gowork-monorepo-architecture.md`

---

## 1. 现状概念模型（含文件引用）

### 1.1 repo 是唯一的一等公民「代码物料」，产品语言里的「服务」= repo

- **数据模型**（`internal/model/types.go` L140-158）：`Repo` 只有 `ProjectID / Name / URL / LocalPath / DefaultBranch / TokenEnc` 等字段，**没有 service/module 概念，也没有 stack 字段**。`RepoFile`（L180-187）是扁平文件索引（repo_id + path + size + hash），无目录语义。
- **「服务」出现在产品语言里时，指的就是 repo**：
  - workflow B2「挂靠微服务」：候选服务 = `ListRepos` 结果，LLM 按 repo 名称+描述挑选（`internal/workflow/engine.go` L375-475，prompt 原文「为需求挑选最相关的微服务」）；
  - 图谱 `CALLS` 边是 repo→repo（`internal/graph/graph.go` L103-105，数据源 `RepoCall`）；
  - demo「Jiade 银行 7 微服务」= 7 个目录、7 条 repo 记录 + 12 条手工 seed 的 `RepoCall`（`internal/demo/demo.go` L30-58、L172-196）。
- **所有物料挂靠点都锚定 repo_id**：API 分组（`repo_groups` 关联表，ADR 0003）、数据库 `databases_.repo_id`、Redis key 设计、enum/database design、feature↔repo（B2 `RequirementRepo`）、图谱 BELONGS/PROVIDES/USES/DEFINES 边。

### 1.2 「一目录一 repo」不变量的真实实现

- 去重发生在扫描预览层（`internal/server/server.go` L1137-1183 `markScanItems`）：按 normalize 后的 remote URL 或 local path 标记 `Registered`（已注册）/`Duplicate`（结果集内重复）/`NameConflict`（仅警告）。名称无唯一约束。
- 全站已无「repo.name 弱挂靠」：ADR 0003（`docs/adr/0003-repo-group-association-owned-by-sentia.md`）把 api_count、图谱边、B3 探索全部切到 `repo_groups` 关联表（按 ID，改名不脱钩）。

### 1.3 扫描发现（reposcan P0）的现状行为——go.work 场景有真实缺口

`internal/gitutil/discover.go`：

- build 标志表（L32-39）：`uv.lock / go.mod / pom.xml / build.gradle(.kts) / package.json` → 栈标签 Go/Maven/Gradle/Node/uv。**go.work 不在标志表内**。
- `DiscoverRepos`（L94-137）：根目录自身是项目目录（`.git` 或 build 标志）→ 整体返回 1 项且**不下钻**（注释明确「inner monorepo packages are not double-registered」）；否则递归最多 3 层，识别到项目目录即停。
- **由此 go.work 仓库在现状下有两种分裂行为**：
  1. 根有 `.git`（绝大多数真实 monorepo）→ 整棵树识别为 1 个 repo，符合直觉；但 stack 检测依赖 go.mod——若仓库根只有 go.work 无 go.mod（多 module 常见布局），`detectStack` 返回空，**栈徽标直接丢失**。
  2. 根无 `.git` 且只有 go.work（如父目录聚合多个 clone）→ 根不被判为项目目录，递归下钻后**每个含 go.mod 的 module 子目录各识别为一个独立项目**，用户一键全选会注册成 N 个 repo，且每个都没有 git 元数据（`HasGit=false`，触发「非 git 仓库」警示徽标）。
- 技术栈徽标目前**只存在于扫描预览行内**（`web/src/ui/ScanImportDialog.vue` L90 `it.stack` badge），不落库，repos 列表页没有栈列。

### 1.4 感知索引（SenseRepo）与 KB

`internal/server/server.go` L1341-1448：clone/定位本地路径 → `WalkDir` 收集文件（跳过 `.git/node_modules/vendor/dist/隐藏目录`，**上限 5000 文件**）→ `repo_files` 全量替换 + KB 四件套 + 向量索引。

`internal/sense/sense.go` 的 `architecture()`（L107-137）已经做「入口推断」（main.go/server.go/cmd）和「模块清单」（go.mod/package.json/pom.xml），**但只是 KB 文本输出，无结构化落库、无 module 类型判定**——这是本次方案可以直接借力的雏形。

### 1.5 repos 列表/详情交互与权限

- 列表页 `web/src/views/Repos.vue`（路由 `/materials/repos`，`web/src/router.ts` L36）：列为 名称/项目/地址/文件数/API 分组徽标（只读，点击跳 APIs 页挂靠）/接口数/数据库数；行操作：感知索引（长任务进度条）、AI 感知（轮询状态机）、Browse、文件索引弹窗、KB 弹窗（四件套 tab）、编辑、删除；未挂项目的行有「补挂项目」徽标（全项目视图）。
- Browse：`web/src/ui/RepoBrowser.vue` 左树（由扁平 repo_files 构建）+ 右 CodeViewer（`GET /repos/:id/file`），纯只读，无任何目录标注。
- **权限现状**（docs/specs/2026-11-11-rbac-menus-project-scope-spec.md + 2026-11-12-sidebar-ia-restructure-spec.md §3/D4）：
  - repo CRUD = `material:write`（全局决策，仅 admin + project_admin；server.go L977/L1187/L1215）；
  - scan-disk / fs-browse / 感知索引 / AI 感知 / repo↔Knot 分组挂靠 = `entity:write`（+项目叠加，server.go L1029/L1072/L1248、L1433）；
  - 读侧 `/api/repos` 在 `feature:read OR material:write` 白名单（server.go L260-264）；
  - 菜单：`menu_registry` 只存展示元数据（key/label/group/scope/required_action），可见性纯由矩阵推导 + deny-only overlay；repos 菜单行 `required_action=material:write, scope=global`。
  - 注意一个现存错位：Repos.vue 前端按钮 gate 用 `auth.can('entity:write')`（L273），与后端 `material:write` 不一致——本方案新增写面时需对齐。
- 统计口径：`handleDashboard` 的 `repo_count = ListRepos(0)` 条数（server.go L596-603），即一 repo 一计数；列表行带 `file_count/api_count/db_count` 计算列。

### 1.6 i18n 现状

vue-i18n 双字典（`web/src/i18n/zh-CN.ts / en-US.ts`），`labels.ts` 是全站唯一术语源（i18n spec DR4：值改键、函数按 locale 查字典、零组件改动）。scan 流程文案集中在 `scan.*` 节。新功能文案需双语词条 + labels.ts 范式接入。

---

## 2. 问题定义

用户核心疑问：**Go 仓库根有 go.work、`use` 指向多 module（多服务 + 公共库，类比 Maven/Gradle 多模块 monorepo）时，Sentia 该算「一个服务」还是「多个微服务」？代码库管理功能怎么做？**

拆成四个子问题：

1. **粒度问题**：挂靠、权限、列表、统计保持 repo 一等公民、module 作为 repo 内部结构？还是把 service 提升为可挂靠实体？
2. **判定问题**：module 类型（可部署服务候选 / 公共库）自动判定，还是自动+人工纠偏？（技术规则背景：module 内有 main package → 服务候选；无 main → 公共库；多 main + 各自 Dockerfile/compose → 微服务集合；单 main → 单服务多模块；go.work 只代表「一起开发」）
3. **公共库呈现**：栈徽标 / 目录树标注 / 依赖关系展示，哪个进 MVP？
4. **口径问题**：多 module 仓库在列表/详情/统计上算 1 个还是 N 个？

**问题的本质**：go.work 是「开发期聚合」信号而非「部署拓扑」信号。Sentia 现有的挂靠体系（API 分组、DB、feature、CALLS 图）反映的是部署/职责拓扑。把开发期结构误当成部署拓扑去拆实体，会污染全部挂靠点；完全忽略它，用户在 Browse 和 B2 推荐里又看不懂「这个 repo 里到底有几个可部署单元」。

---

## 3. 方案选项对比

| 维度 | **方案 A：repo 一等公民 + module 作为 repo 内只读结构展示** | **方案 B：service 提升为可挂靠实体（module 可升级为 service 实体）** | 方案 A'（A 的演进预留）：A + 「module 一键提升为独立 repo」 |
|---|---|---|---|
| 内容 | 感知层解析 go.work/go.mod 落库为 repo 内部结构（module 清单：路径/类型=服务候选\|公共库/入口/是否有 Dockerfile）；列表加徽标、详情加模块面板、Browse 树标注；判定纯展示性 | 新实体 service（挂 API 分组/DB/feature/CALLS），repo 降级为「容器」，B2 挂靠目标改 service | 同 A，P2 提供「把某 module 拆成独立 repo」的引导式操作（本质是新建 repo + 引导用户迁移挂靠） |
| 用户价值 | 立即回答「这个仓库里有几个可部署单元、公共库在哪」；B2/B3 上下文更准（LLM 可见 module 清单）；不破坏任何既有心智 | 理论上挂靠更精细（同一 repo 的两个服务各挂各的 API 分组）；CALLS 图粒度到服务 | A 的价值 + 解决「真的要拆库」的长尾诉求 |
| 实现成本 | 低-中：感知层新增结构化解析 + 1 张表 + 3 个 UI 触点；挂靠/RBAC/统计零改动 | 极高：repo_groups、databases_、redis/designs、RequirementRepo、图谱 6 类边、B2/B3、demo seed、e2e 全部改造 + 双粒度并存的迁移 | 中：A 之后增量，复用 POST /repos |
| 对不变量/RBAC 冲击 | 零（「一目录一 repo」保持；纠偏写操作归 material:write 域） | 根本性：「一目录一 repo」变成「一目录可 N 实体」；material:write 域需拆分或加 service:write；菜单注册表加新页 | 零（提升动作 = 注册新 repo，走既有路径） |
| 误判成本 | 近零：判定只是标注，错了改一下标签即可，不产生结构性后果 | 高：误判直接产生/遗漏可挂靠实体，B2 推荐、CALLS 图、权限面全部受污染，回滚要清实体 | 低（同 A） |
| 演进空间 | module 结构化数据是 B 方案的前置资产——将来要做 B，A 的数据模型可直接升级 | 一步到位但过早固化；10-200 人团队多数 monorepo 的服务边界本来就在漂移 | 演进路径最平滑 |

---

## 4. 推荐：方案 A（P2 预留 A' 的提升动作）

**理由：**

1. **「服务=repo」是贯穿 Sentia 的既有语义**（B2 prompt、CALLS 图、demo 7 服务、ADR 0003 挂靠体系、material:write 权限域全部按 repo 收口）。方案 B 要同时动 6 类挂靠点 + RBAC + 菜单 + 统计 + demo + e2e，是在没有用户压力的情况下重做物料层。
2. **go.work 的语义支撑不了 B 的成本**：它只声明「一起开发」。判定规则（main package + Dockerfile）是启发式——单个 binary 多个 `cmd/*/main.go` 是多入口而非多服务、工具类 main（codegen、migrate）会被误判为服务候选。启发式结果适合做**展示性标注**，不适合做**实体生成依据**。方案 A 把误判成本降到接近零（标注错了不产生任何结构性后果），这是本轮最重要的产品决策。
3. **真实诉求可以用 A 满足**：用户问「算一个还是多个」，背后是 (a) 我在列表里能不能看懂这个仓库；(b) B2 推荐别给我推荐错。两者都只需要 repo 内可见的结构化 module 信息，不需要新挂靠实体。
4. **多 module 算 1 个 repo（统计/列表/权限口径不变）**：git 历史、token、分支策略、感知索引天然整库一份；拆成 N 个会造成同目录 N 条 repo 记录互抢「一目录一 repo」去重逻辑。
5. **A 是 B 的前置而非对立**：结构化 module 数据落库后，任何未来升级（module 挂 API 分组）都只是在这张表上加外键，不需要推倒。

---

## 5. 用户故事与验收

**US-1 模块感知**
作为开发组长，我希望接入 go.work 多 module 仓库后，Sentia 自动解析出 module 清单及各自类型（服务候选/公共库），以便我不打开 IDE 就知道这个仓库的部署单元结构。
验收（Gherkin）：
- Given 仓库根含 go.work 且 `use` 指向 3 个 module（2 个含 `cmd/*/main.go`、1 个无 main）；When 感知索引完成；Then repo 的模块清单含 3 条记录，2 条标注「服务候选」并显示入口路径，1 条标注「公共库」，全部显示 module path（`github.com/x/svc-a` 形式）。
- Given 仓库只有单 module 且根有 main.go；Then 模块清单为 1 条且不显示「多模块」徽标（单模块仓库零打扰）。
- Given module 含 main 且同目录存在 Dockerfile 或 compose 配置；Then 该条目附加「独立部署」标注。
- Given `use` 指向仓库根之外的路径（`../shared-lib`）；Then 该项标注「外部模块（不在本仓库内）」，Browse 树中不出现，不报错。

**US-2 列表与栈徽标**
作为技术负责人，我希望 repos 列表能看出哪些是多 module 仓库、栈是什么，以便盘点资产时口径正确。
验收：
- Given 已感知的多 module 仓库；Then 列表行显示「N 模块」徽标（hover 展示服务候选数/公共库数）；栈徽标正常显示（go.work-only 根不再丢栈）。
- Given dashboard；Then `repo_count` 与改造前一致（多 module 仍计 1）——存量统计不跳变。

**US-3 Browse 树标注**
作为架构师，我希望 Browse 文件树里 module 根目录有类型标注，以便审阅代码时快速区分服务和库。
验收：
- Given 多 module 仓库打开 Browse；Then 各 module 根目录行尾显示「服务候选」或「公共库」小徽标（沿用 daisyUI badge-ghost 范式）；点击徽标无跳转（纯标注）。

**US-4 人工纠偏（P1）**
作为开发组长，我希望修正错误的 module 类型判定，以便平台展示与团队对服务的真实认知一致。
验收：
- Given 任一 module 条目；When 有 material:write 权限的用户切换其类型标注；Then 保存后列表/详情/Browse/B2 上下文同步更新，操作写审计日志（`repo.module_update`）。
- Given 感知索引重跑；Then 人工标注不被覆盖（自动判定只填空值）。

**US-5 B2 推荐增强（P1）**
作为开发负责人，我希望 B2「挂靠微服务」的候选推荐考虑 repo 内 module 信息，以便 monorepo 场景推荐理由不再含糊。
验收：
- Given 多 module 仓库参与 B2；Then LLM 候选输入包含 module 清单（名称/类型/入口），推荐理由可引用具体 module；规则降级路径的打分文本包含 module 名称关键词。

**US-6 扫描接入一致性（P0，属缺陷修复）**
作为接入者，我希望扫描发现对 go.work 仓库行为一致，以便不会误注册成 N 个 repo。
验收：
- Given 根目录含 go.work；Then 无论有无 `.git`，该目录被识别为一个项目目录且不下钻注册子 module（go.work 进入 build 标志表，栈=Go）。
- Given 已按旧逻辑注册成 N 条的存量数据；Then 不做自动合并（提供口径说明文档），新接入不再发生。

---

## 6. MVP 分期

**P0（Must，本迭代）**
1. 感知层：go.work/go.work-go.mod 解析 → 结构化 module 清单落库（新表，repo_id 外键；字段：dir、module path、类型=服务候选/公共库/外部、入口路径、独立部署标志）。解析在 WalkDir 前做，不受 5000 文件截断影响。
2. go.work 进 build 标志表（栈=Go），修复扫描发现的两类分裂行为（US-6）。
3. UI：列表「N 模块」徽标 + 栈徽标（stack 落库）；repo 行「更多▾」新增「模块」弹窗（清单表格）；Browse 树 module 根目录标注。
4. 统计口径冻结：一切计数按 1 repo。

**P1（Should）**
1. module 类型人工纠偏（PUT 语义，material:write，审计，自动判定不覆盖人工值）。
2. KB ARCHITECTURE 的「模块清单」从文件名猜测升级为结构化数据渲染。
3. B2 候选输入带 module 清单；B3 探索报告按 module 分节。
4. Dashboard 可选增加「服务候选单元数」辅助指标（不替换 repo_count）。

**P2（Could，明确缓期）**
1. module 间依赖展示（go.mod require 的 module path 交集 → repo 内依赖小图或清单）。
2. 「module 提升为独立 repo」引导流程（A' 演进）。
3. CALLS 边自动推断（从代码调用分析）、跨仓库 module 依赖图、B 方案（service 实体化）重评估——**明确缓期**，触发条件：出现真实用户案例「同一 repo 内两个 module 需挂不同 API 分组/不同权限」。

---

## 7. 对现有体系的冲击清单

| 体系 | 冲击 | 说明 |
|---|---|---|
| 挂靠（repo_groups/API 分组/DB/feature） | **零** | 全部锚点不变；module 只是 repo 属性 |
| 「一目录一 repo」不变量 | **正向修复** | go.work 入标志表后，无 .git 的 go.work 根不再被拆成 N 个 |
| RBAC | 小 | 读侧复用 `/api/repos` 白名单（feature:read OR material:write，server.go L260）；P0 纯只读无新写面；P1 纠偏归 material:write（与 repo 编辑同域，不新增 action）；**顺手修复** Repos.vue 前端 gate（entity:write）与后端（material:write）的现存错位 |
| 菜单注册表 | **零** | 不加菜单（模块面板在 repos 页内）；menu_registry 无 schema 变化 |
| i18n | 小 | 新增 `module.*` 词条（zh-CN/en-US 双字典）；labels.ts 按 DR4 范式加模块类型术语（服务候选/公共库/外部模块） |
| 统计口径 | **零** | repo_count/api_count/db_count 公式不动；P1 新指标独立命名 |
| 审计 | 小 | P1 新增 `repo.module_update` 动作类型 |
| demo/e2e | 小 | demo 可选加一个 go.work 双 module 示例仓库；e2e 断言 project_admin 物料可见性时覆盖模块弹窗 |

---

## 8. 风险

1. **判定启发式的固有误差**（工具 main、多入口单服务、main 在 testdata）：方案 A 下后果限于展示层，P1 纠偏兜底；文案上建议用「服务候选」而非「服务」以管理预期。
2. **`use` 指向仓库外部路径**：repo_files 体系表达不了；P0 明确标「外部模块」并排除出统计，验收已覆盖。
3. **大 monorepo 感知上限**（5000 文件截断）：module 解析须独立于文件遍历（优先读 go.work/go.mod），否则模块清单可能残缺。
4. **存量脏数据**：已按旧逻辑注册成 N 条的 go.work 仓库不做自动合并（合并涉及挂靠迁移，风险大于收益），文档给出口径与手工处理指引。
5. **对 B 方案的用户预期管理**：若早期出现「同 repo 内 module 需分权限/分挂靠」的真实诉求，P2 的评估点要提前；方案 A 的数据结构设计需为此预留（module 表带稳定 path 键，未来可作实体化主键）。
6. **范围红线**：本方案不触碰 SenseRepo 的 clone 策略、不动 repo_groups 关联语义、不新增权限域；任何实现若需要改上述三者，应回到评审。

---

**关键文件索引**：模型 `internal/model/types.go`；扫描发现 `internal/gitutil/discover.go`；感知 `internal/server/server.go`（SenseRepo L1341、markScanItems L1137、路由 L302-329）、`internal/sense/sense.go`；前端 `web/src/views/Repos.vue`、`web/src/ui/ScanImportDialog.vue`、`web/src/ui/RepoBrowser.vue`、`web/src/router.ts` L36；文档 `docs-PRD.md`（B2 L187-189）、`docs/adr/0003-repo-group-association-owned-by-sentia.md`、`docs/specs/2026-11-11-rbac-menus-project-scope-spec.md`、`docs/specs/2026-11-12-sidebar-ia-restructure-spec.md`（§3/D4）、`docs/specs/2026-11-11-i18n-spec.md`（DR4/DR7）；demo `internal/demo/demo.go`。
