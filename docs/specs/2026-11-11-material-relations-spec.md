# 物料关联关系产品规格（Material Relations Spec）

| 项 | 值 |
| --- | --- |
| 日期 | 2026-11-11 |
| 状态 | Draft v2（v1 待评审 → 用户拍板四点后修订，修订记录见 §9；与 v1 冲突的旧设计已在原位标注「v2 取代」） |
| 关联 | docs-PRD.md v0.7、ADR 0003（repo_groups）、SPEC-AE（agent 执行层） |
| 诉求来源 | 用户：「很多物料需要相关关联。project 可切换，project 下可关联 repo，repo 可关联 API group。project 关联 sprint，sprint 下关联 prd，prd 关联微服务的 spec，spec 关联测试用例。sprint 关联的微服务还要关联各自的发布计划、文档。要从产品层面把这些关联关系做好。」 |

---

## 1. 背景与目标

**背景**：Sentia 的物料（project / repo / API group / sprint / feature(PRD) / requirement / spec / plan / test case / release / KBDoc）各自落库，但关联散落在不同入口：有的有外键无消费（repo.project_id），有的只有间接推导链无展示（sprint→repo），有的缺失（sprint↔微服务、发布计划的服务维度、手动文档）。用户视角无法沿「project → sprint → PRD → 微服务 → spec/用例/发布/文档」一条链走通。

**目标**：
- G1 关联链路产品化：每条用户口中的关联，有明确的数据承载、建立/解除入口、展示位置。
- G2 project 成为全局工作上下文：一处切换，各页数据范围联动。
- G3 关联进图谱：补全的关联成为 graph 边，扩大 /graph/impact 可回答的问题面。

**非目标**（与 PRD 0.7 非目标对齐）：
- 不做缺陷跟踪、不做 Jira 化：sprint_repos 只做「圈定」，不做排期/工时/任务分派。
- 不推翻 B 链：B1–B8 步骤、gate、Release 由 B8 自动产出的机制不变；本规格只做「关联补全与展示」，spec 拆分等 B 链演进项后置。
- 不做独立「发布计划」排期实体：发布计划 = sprint × 微服务维度的 Release 聚合视图。

---

## 2. 现状判定一览（先读代码后判定）

| # | 用户关联链 | 判定 | 证据 |
| --- | --- | --- | --- |
| ① | project 全局切换 | **缺失** | project 仅是表单字段。`web/src/views/Layout.vue` 无任何 project 元素；`Features.vue:177` 拉 `/features` 不带参数；后端 `handleFeatures`（server.go:1406）已支持 `project_id` query 但前端未消费；无 URL/记忆机制 |
| ② | project↔repo | **部分** | `Repo.ProjectID` 外键已有（types.go:~90），创建表单可选项目；但 `ListRepos`（entities.go:88）无 project 过滤参数，列表页不过滤；Projects.vue 仅显示 repo_count 统计 |
| ③ | repo↔API group | **已有** | `repo_groups` 关联表（ADR 0003）+ `GET/PUT /repos/:id/groups`、`GET /repo-groups`（server.go:233–240）+ Repos.vue 分组 chip（点击跳 `/apis?group=`）+ APIs.vue 挂靠 modal（useGroupAttach 对称差回写） |
| ④ | project↔sprint | **已有** | `Sprint.ProjectID`（types.go:248）；`handleSprints` 支持 `project_id`（server.go:1364）；Sprints.vue 创建表单选项目（列表未按项目过滤） |
| ⑤ | sprint↔PRD(feature) | **已有** | `Feature.IterationID` → sprint（注意字段名是 iteration_id）；`/features?sprint_id=`（server.go:1407）+ `ListFeaturesBySprint`；Sprints.vue 展开行显示 features + CSV 导出；Features.vue 创建时选迭代。**缺口**：feature 创建后无改挂迭代的 UI 入口（后端 `PUT /features/:id` 已存在） |
| ⑥ | PRD↔微服务 spec | **部分** | 「微服务」在现有体系 **= repo**（B2 步骤名「挂靠微服务」，落 `requirement_repos` 表：requirement↔repo+reason；AgentPipeline 亦有 feature_id+repo_id 双外键）。spec 是 **feature 级单文档**（specs 表仅 feature_id，store.go:95 手动建表，版本化+冻结），无 repo 维度。即「每个微服务各一份 spec」的形态不存在；PRD↔微服务经 requirement→requirement_repos 间接成立。执行层 AgentPipeline 已冻结 per-repo 的 SpecSnapshot/PlanSnapshot（types.go:483–490） |
| ⑦ | spec↔测试用例 | **部分** | `TestCase.RequirementID + FeatureID` 双外键（types.go:192），graph 有 COVERS(testcase→requirement) 边：PRD→requirement→case 链已有。**缺口**：用例不记录「基于哪个 spec 版本生成」，spec 迭代后用例是否过期不可判 |
| ⑧ | sprint↔微服务 | **缺失** | sprint 与 repo 无直接关联；仅可经 sprint→feature→requirement→requirement_repos 多跳推导，且无任何物化与展示 |
| ⑨ | 微服务↔发布计划/文档 | **部分** | Release 挂 **feature**（types.go:259，B8 自动产出，无 repo 维度）；repo 文档仅 sense 引擎自动产的 KBDoc 四件套（types.go:106，`GET /repos/:id/kb`），无用户手动挂载的文档物料 |

图谱现状（internal/graph/graph.go）：已有边 BELONGS(repo/feature→project)、IN_SPRINT(feature→sprint)、CALLS(repo↔repo)、PROVIDES(repo→api，经 repo_groups)、USES(repo→database/redis_key)、REFERENCES(api→redis_key)、HAS_REQ(feature→requirement)、ATTACH(requirement→repo)、COVERS(testcase→requirement)、RELEASE_OF(release→feature)。查询入口 `GET /graph/impact?entity_type&entity_id&depth`。

---

## 3. 关联关系总图

```mermaid
graph TD
    subgraph 组织层
        PROJ[project]
    end
    subgraph 物料层
        REPO[repo 微服务]
        APIG[API group Knot]
        API[api]
        DB[(database)]
        RK[redis_key]
        KBD[KBDoc 自动四件套]
        DOC[repo_doc 手动文档 P1新增]
        CALLS[repo_calls]
    end
    subgraph 交付层
        SPRINT[sprint]
        FEAT[feature PRD]
        REQ[requirement]
        SPEC[spec 版本化]
        PLAN[plan]
        TC[test case]
        REL[release]
    end

    PROJ -->|外键 project_id| REPO
    PROJ -->|外键 project_id| SPRINT
    PROJ -->|外键 project_id| FEAT
    REPO <-->|repo_groups 关联表 ADR0003| APIG
    APIG --- API
    REPO -->|repo_id| DB
    REPO -->|repo_id| RK
    REPO -->|repo_id| KBD
    REPO -->|repo_id| DOC
    REPO <-->|repo_calls| CALLS
    SPRINT -->|推导P0 / sprint_repos关联表P1| REPO
    SPRINT -->|feature.iteration_id| FEAT
    FEAT -->|feature_id| REQ
    REQ -->|requirement_repos| REPO
    FEAT -->|feature_id| SPEC
    SPEC -.->|specs.repo_id 可空列 P2| REPO
    FEAT -->|feature_id| PLAN
    REQ -->|requirement_id| TC
    FEAT -->|feature_id| REL
    REL -.->|release.repo_id 可空列 P1| REPO
```

实线 = 现有；`-.->` = 本规格新增/演进；`sprint→repo` P0 用推导、P1 落关联表。

> **v2 修订（2026-11-11 用户拍板）**：本图与下文各分期按 v1 绘制。v2 确立一跳关联原则后：`SPRINT -->|sprint_repos P1| REPO` 物化取消（§9.1）；`SPEC -.-> specs.repo_id P2` 方案被系统需求实体取代（§9.3/§9.4）；新增 `FEAT -->|feature_repos| REPO` 与 `FEAT -->|system_requirements| SYSREQ -->|repo_id| REPO` 两条一跳边。以 §9.7 的 v2 图谱口径为准。

---

## 4. 逐条设计

设计原则：关联表风格贴 ADR 0003（复合主键、ID 解耦名字、全量替换写法、删除级联、变更后防抖重建图谱）；前端复用 useGroupAttach / DataTable / jump.ts / AppModal 模式；权限复用 `entity:write`（物料挂靠）与 `feature:write`（交付层挂靠）。

### 4.1 project 全局切换器（判定①，P0）

**形态决定**：project 是**全局工作上下文**，不是页面级筛选。入口在 Layout.vue 顶栏（header 区，挨着页面标题），不是侧边栏。

- **交互**：下拉（daisyUI select）：「全部项目」+ 项目列表（`GET /projects` 已有）。切换即改写当前路由 query 并重载页面数据。
- **URL 记忆**：选定项目 → `?project=<id>` 追加到当前页 URL（vue-router query，replace 不入历史栈）；「全部项目」= 移除该参数。深链/分享直接可用。
- **默认行为**：无 `?project=` 参数时，读 `localStorage.sentia_project`；两者皆无 → 默认「全部项目」。不强制选择（避免新用户空库被卡）。
- **各页过滤语义**（选定具体 project 时）：

| 页面 | 过滤途径 | 后端改动 |
| --- | --- | --- |
| Features | `GET /features?project_id=` | 无（已支持） |
| Sprints | `GET /sprints?project_id=` | 无（已支持） |
| Repos(设置) | `GET /repos?project_id=` | 加参数（ListRepos 加 where） |
| Releases | feature join | `GET /releases?project_id=` 加参数（join features） |
| TestCases | feature join | `GET /test-cases?project_id=` 加参数 |
| Pipelines | feature join | `GET /pipelines?project_id=` 加参数 |
| APIs / RedisKeys / Databases | repo.project_id 传导（APIs 经 repo_groups→repos） | P0 先做 RedisKeys/Databases（Sentia 自有表）；APIs（Knot 侧）P1 做（需经关联表 join knot_apis） |
| Dashboard / Chat | 不过滤（全局视角） | 无 |

- **未关联 project 的物料呈现——明确决定**：选定具体 project 时**严格过滤，未关联物料不出现**；「全部项目」视图显示全部，未关联（project_id 为 0/NULL）的行加灰色 badge「未关联项目」，点击可补挂。不设「未归类」虚拟项目（避免虚拟实体语义歧义）。理由：多项目并行是切换器的核心场景，混入未归类物料会破坏「范围可信」；未归类物料在「全部」视图有确定的收敛入口。
- **实现落点**：新 `web/src/stores/project.ts`（Pinia，projectRef + watch 同步 URL/localStorage）；`api/http.ts` 拦截器统一注入 `project_id` query（仅对上表接口），避免每页手写。

### 4.2 project↔repo（判定②，P0 补消费）

模型不动（`Repo.ProjectID` 已有）。补三件事：
1. `ListRepos` 支持 project_id 过滤（见 4.1 表）。
2. Repos.vue 列表「未关联项目」badge + 行内快捷补挂（下拉改 project_id，PUT /repos/:id 已有）。
3. Projects.vue 行内「代码库数」变为可点击，跳 `/settings/repos?project=<id>`（复用切换器参数）。

### 4.3 repo↔API group（判定③，已有，不动）

维持 ADR 0003 现状。唯一增补：project 切换器下 APIs 页的过滤（P1，经 repo_groups join）。

### 4.4 project↔sprint（判定④，已有，P0 补消费）

模型不动。Sprints.vue 接入切换器过滤；Sprints.vue 的项目下拉（创建表单）在切换器生效时预选当前 project。

### 4.5 sprint↔PRD(feature)（判定⑤，已有，P0 补一个缺口）

模型不动（`Feature.IterationID`）。补：
1. **feature 改挂迭代入口**：FeatureDetail.vue 头部 meta 区加「迭代」下拉（`PUT /features/:id` 更新 iteration_id，后端已存在，需确认 body 接受该字段——预期零/极小改动）。
2. FeatureDetail 头部 meta 区展示 project / sprint chip，点击经 jump.ts 跳转（sprint → `/sprints` 并高亮展开该行）。

### 4.6 PRD↔微服务 spec（判定⑥）

**「微服务」映射判定**：微服务 = repo。依据：B2 步骤官方名「挂靠微服务」，落 requirement_repos；AgentPipeline 按 (feature_id, repo_id) 执行。不引入新的「微服务」实体。

**spec 形态判定**：spec 当前是 feature 级单文档（一份混合 spec 覆盖所有挂靠微服务），且执行层已有 per-repo 快照。**P0/P1 不拆 spec**，做两件事：
1. **P0 推导展示**：FeatureDetail 的 Spec tab 顶部展示「覆盖微服务」chip 列表（由 requirement_repos 聚合去重），点击跳 `/settings/repos?focus=`。零数据模型改动。
2. **P2 演进（明确列为 B 链演进项，需架构评审）**：specs 表加可空 `repo_id` 列（NULL = feature 级全量 spec，默认行为不变）；多服务 feature 在 B4 gate 通过后可「按服务分片」生成本地 spec。与 B 链的兼容：B4 产出的默认 spec 恒为 repo_id=NULL；SPEC-AE 的 AgentPipeline.SpecSnapshot 语义不变。

> **v2 取代（2026-11-11 用户拍板）**：上条 P2「specs.repo_id 直挂列」方案作废——spec 不直接挂 repo，改为引入系统需求实体（feature × repo 组合），spec 挂 system_requirement_id，repo 维度经系统需求传导（一跳原则下 spec↔repo 属两跳，不物化）。B4 按 system_requirement_id 分片生成提前至 P1。见 §9.4/§9.5。

### 4.7 spec↔测试用例（判定⑦）

PRD→requirement→test case 链已有，**P0 不动**。补一个 P1 增强：
- `test_cases` 加可空列 `spec_version`（生成时记录所依据的 spec 版本，B6 产出时由后端写入当前冻结版本）；spec 出新版本后，FeatureDetail 用例矩阵对「基于旧版 spec 的用例」加「待复核」标记。字段语义只读记录，不改变 B6 流程。

### 4.8 sprint↔微服务（判定⑧，本规格核心新增）

> **v2 取代（2026-11-11 用户拍板）**：一跳关联原则确立后，本节「两段式」中的 **P1 物化（sprint_repos 关联表 + 圈定 UI）整体取消**——sprint↔repo 是经 feature→requirement→requirement_repos 的多跳推导关系，不落推导表。下方 P0 推导聚合（`GET /sprints/:id/services`）升级为**唯一正式方案**（不设分期，长期口径）。P1 物化段原文保留仅作历史记录，不再实施。

两段式：**P0 推导、P1 物化**。

**P0 推导（零迁移）**：
- 新聚合 API：`GET /api/sprints/:id/services` → `[{repo_id, repo_name, feature_count, requirement_count, release_count}]`。实现：sprint 下 features → 各 feature 的 requirement_repos 去重（SQL 一条 join），release_count 按 4.9 的推导口径（P0 阶段 = 该 sprint 下挂靠此 repo 的 features 的 releases 计数）。
- Sprints.vue 展开行新增「微服务」段：DataTable 风格行 + jump.ts 跳转 repo / releases。

**P1 物化（显式圈定）**：
- 新关联表 `sprint_repos`（ADR 0003 风格）：

```go
// SprintRepo 是迭代与微服务(repo)的显式圈定关联：本迭代重点服务的白名单，
// 兼作发布计划聚合与文档锚点。推导链(feature→requirement_repos)仍保留，
// 展示时并集 = 圈定 ∪ 推导，圈定项带「手动圈定」标记。
type SprintRepo struct {
    SprintID int64 `json:"sprint_id" gorm:"primaryKey;autoIncrement:false"`
    RepoID   int64 `json:"repo_id" gorm:"primaryKey;autoIncrement:false"`
}
func (SprintRepo) TableName() string { return "sprint_repos" }
```

- store 方法贴 repo_groups.go 模式：`SetSprintRepos`（全量替换、事务、去重）、`ListSprintRepos`、`SprintRepos`；`DeleteSprint` / `DeleteRepo` 级联删关联行（事务）。
- API：`GET /api/sprints/:id/repos` → `{repoIds}`；`PUT /api/sprints/:id/repos` body `{repoIds:[...]}` 全量替换，校验 repo 存在，权限 `feature:write`，变更后防抖重建图谱。
- 前端：Sprints.vue 展开行「微服务」段加「圈定」按钮 → AppModal 勾选列表（复用 useGroupAttach 的对称差回写模式，抽通用化 `useAttach(:base)`）；区别是 sprint_repos 后端是单端点全量替换，比 repo_groups 简单（无需逐 repo PUT）。

### 4.9 微服务↔发布计划 / 文档（判定⑨）

**发布计划——明确决定：不建独立排期实体**（不做 Jira 化）。发布计划 = **sprint × 微服务维度的 Release 聚合视图**：

- P1：`releases` 加可空列 `repo_id`（`model.Release` 加字段 + AutoMigrate 自动加列，存量行 NULL）。
  - 回填规则：B8 产出 Release 后，若 feature 的 requirement_repos 只挂 1 个 repo → 直接写 repo_id；挂多个 → 每 repo 复制一份 Release 行（同 feature_id/version，repo_id 各异，webhook 只发一份：以「主行」为准，主行 = 第一份，其余 WebhookStatus 标 `split` 不投递）；挂 0 个 → repo_id 保持 NULL。存量数据一次性回填脚本（幂等，风格同 BackfillRepoGroups）。
- 新 API：
  - `GET /api/repos/:id/releases` → 该微服务的发布历史（P1）。
  - `GET /api/sprints/:id/services`（4.8 的聚合）在 P1 后 release_count 精确为 `releases.repo_id` 口径，并附 `latest_version / latest_status`。
- 前端：Repos.vue（及未来的 repo 详情区）加「发布」段；Sprints.vue 展开行的微服务行加「发布计划」链接 → Releases 页带 `?sprint=&repo=` 过滤（Releases.vue 需支持这两个 query）。

**文档**：
- KBDoc（自动四件套）不动，保持 sense 产出语义纯净。
- P1 新增手动文档关联表 `repo_docs`（不是把手动文档混进 kb_docs）：

```go
// RepoDoc 是挂在微服务(repo)下的人工文档链接/片段：设计文档、runbook、
// 值班手册等。与 KBDoc（sense 自动产）分表，来源语义不混淆。
type RepoDoc struct {
    ID        int64     `json:"id" gorm:"primaryKey;autoIncrement"`
    RepoID    int64     `json:"repo_id"`
    Title     string    `json:"title" gorm:"size:255"`
    URL       string    `json:"url" gorm:"size:512"`           // 外链（confluence/wiki 等）
    Content   string    `json:"content" gorm:"type:text"`      // 或内联片段，二选一可都填
    Kind      string    `json:"kind" gorm:"size:32"`           // design | runbook | ops | other
    CreatedBy string    `json:"created_by" gorm:"size:255"`
    CreatedAt time.Time `json:"created_at"`
}
func (RepoDoc) TableName() string { return "repo_docs" }
```

- API：`GET/POST /api/repos/:id/docs`、`DELETE /api/docs/:id`；权限 `entity:write`；写审计（audit_logs，entity=repo_doc）。
- 前端：Repos.vue 行展开或操作列「文档」→ AppModal 列表 + 新增表单（title/url/kind）；列表项外链新窗口打开。
- 向量化：repo_docs 内容进 VecChunk（chatbot 可检索），对齐现有物料入库即索引的约定。

### 4.10 物料详情页统一「关联物料」区

不新建大页面，在现有位置补齐（贴当前信息架构）：

| 位置 | 关联物料区内容 | 分期 |
| --- | --- | --- |
| FeatureDetail 头部 meta | project chip / sprint chip（可改挂）/ 覆盖微服务 chips | P0 |
| FeatureDetail Spec tab | 「覆盖微服务」chips + （P1）各用例 spec_version 标记 | P0/P1 |
| Sprints.vue 展开行 | 本迭代 features（已有）+ 微服务段（推导∪圈定）+ 各服务发布汇总 | P0/P1 |
| Repos.vue | 分组 chips（已有）+ 项目 badge（P0）+ 发布段（P1）+ 文档段（P1） | P0/P1 |
| Releases.vue | 行内 feature 跳转（已有 jump）+ （P1）repo 列 | P1 |

jump.ts 扩展：`case 'sprint'` → `/sprints`（带展开高亮 query）、`case 'project'` → `/settings/projects?focus=`。

---

## 5. 与物料图谱（graph/impact）的打通

新增边（graph build 增量，变更后防抖重建）：

| 边 | 方向 | 来源 | 分期 |
| --- | --- | --- | --- |
| SPRINT_SERVICE | sprint → repo | sprint_repos 关联表（P1；P0 期间可先由推导链临时连边，物化后替换） | P1 |
| DEPLOYS | release → repo | releases.repo_id | P1 |
| HAS_DOC | repo → repo_doc | repo_docs | P1 |
| SPEC_OF | spec → repo | specs.repo_id（P2，随 spec 分片） | P2 |

> **v2 取代（2026-11-11 用户拍板）**：SPRINT_SERVICE 边取消——impact 为无向扩散遍历，sprint 经 IN_SPRINT→HAS_REQ→ATTACH 三跳即可到达 repo，无需派生边缩短路径（产品入口预填 `depth≥4` 即可）；SPEC_OF（spec→repo 直连）取消，改为 §9.7 的 HAS_SYSREQ / SYSREQ_OF / SPEC_OF(spec→system_requirement) 三条一跳边。DEPLOYS / HAS_DOC 为一跳关联，维持不变。

关联补全后，`GET /graph/impact` 新增可回答的问题：

1. **迭代交付面**：本 sprint 动了哪些微服务、各自要发几个版本？（sprint→repo→release， presently 只能逐 feature 人肉拼）
2. **服务迭代负载**：这个微服务本迭代承接了哪些 PRD / 哪些 spec 片段？（repo←sprint←feature→spec 反向）
3. **变更反查交付**：某 API / 某库 schema 变更，波及哪些 sprint 的交付承诺？（api→repo→sprint 反向， presently 到 feature 为止）
4. **发布风险**：该服务本次发布关联哪些文档（runbook 是否齐）？（release→repo→repo_doc）
5. **spec 局部性**（P2）：spec 片段变更直接影响哪个服务的 API 面？（spec→repo→api）

口径说明：Impact 是无向扩散语义（现实现按边遍历），新增边自动被现有 `/graph/impact` 消费，无需改查询协议。

---

## 6. 分期

> **v2 取代（2026-11-11 用户拍板）**：本节 v1 三期划分整体被 §9.6 新分期取代。主要变化：①系统需求分层模型（最大变化）进入主干，P0 新增 feature_repos 与系统需求实体 CRUD；②B4 分片生成定为 P1（理由见 §9.6）；③sprint_repos 物化从 P1 移除。原文保留作历史记录。

### P0 —— 最小闭环（零数据模型迁移，纯消费已有外键 + 一个聚合 API）

1. project 全局切换器：顶栏下拉 + `?project=` URL + localStorage 默认 + http 拦截器注入过滤（Features/Sprints/Repos/Releases/TestCases/Pipelines）。
2. 「未关联项目」badge 与补挂入口（Repos.vue；Features 创建必选项目已有）。
3. `GET /sprints/:id/services` 推导聚合 + Sprints.vue 展开行「微服务」段。
4. FeatureDetail meta 区：project/sprint chip + sprint 改挂入口 + Spec tab 覆盖微服务 chips。
5. jump.ts 扩展 sprint/project 两个分支。

**为什么这是 P0**：用户九条关联链里，①②⑤⑥⑧ 的「看得到、走得通」全部在此闭环，且不动 B 链、不写迁移，风险最低。

### P1 —— 关联物化与发布/文档维度

1. `sprint_repos` 关联表 + 圈定 UI（useAttach 通用化）。
2. `releases.repo_id` 可空列 + B8 后拆分规则 + 存量回填 + `GET /repos/:id/releases` + Releases 页 repo 列与 sprint/repo 过滤。
3. `repo_docs` 手动文档 + CRUD + 向量化。
4. APIs 页接入 project 过滤（经 repo_groups join knot_apis）。
5. graph 新边 SPRINT_SERVICE / DEPLOYS / HAS_DOC + 防抖重建。
6. test_cases.spec_version 记录与「待复核」标记。

### P2 —— B 链演进项（需架构评审，单独立项）

1. specs.repo_id 可空列与「按服务分片」生成（SPEC_OF 边）。
2. Dashboard 按 project 切换的统计联动。
3. 影响面查询的 sprint 维度产品化入口（如 Sprints 展开行「影响面」按钮直达 /graph/impact 预填参数）。

**与现有链路的兼容声明**：B1–B8 步骤、gate 机制、模板版本 pin 均不变；B8 产出 Release 的时机与 webhook 主行为不变（多服务拆分行不重复投递）；AgentPipeline / SPEC-AE 零改动；ADR 0003 的 repo_groups 不动。

---

## 7. 对 PRD 0.7 的增补条目清单

| 条目 | 内容 | 优先级 |
| --- | --- | --- |
| A12 项目上下文与关联导航 | project 全局切换器（顶栏、URL 记忆、默认行为）；各列表按项目过滤；未关联物料的「全部视图 + badge + 补挂」。验收：切换项目后 Features/Sprints/Repos/Releases/TestCases/Pipelines 六页范围联动；`?project=` 深链可分享 | Must（P0） |
| A13 迭代×微服务关联 | sprint 微服务聚合视图（推导）；sprint_repos 显式圈定。验收：Sprints 展开行可见本迭代微服务清单及各自 feature/release 计数；可圈定/解除 | Should（P0 推导 Must / P1 圈定 Should）。**v2 取代**：sprint_repos 圈定取消，推导聚合为唯一方案（§9.1），验收改为「展开行可见微服务清单及计数」 |
| A14 发布单服务维度 | releases.repo_id 拆分与回填；微服务发布历史视图；sprint×repo 发布计划聚合。验收：挂单一 repo 的 feature 走完 B8 后 release 自动带 repo；多 repo 拆多行且 webhook 仅投一次 | Should（P1） |
| A15 服务文档 | repo_docs 手动文档挂载（design/runbook/ops），入 chatbot 检索。验收：repo 下可增删文档；chatbot 可引用 | Should（P1） |
| B 系增补（B6 注记） | test_cases 记录生成时 spec 版本；spec 新版本后旧用例「待复核」提示。验收：B6 产出的用例带 spec_version；spec 迭代后矩阵有标记 | Could（P1） |
| §2 非目标补一行 | 「不做发布排期/工时实体：发布计划=sprint×微服务的 Release 聚合视图」（防 Jira 化边界外扩） | Must（随本规格评审） |

---

## 8. 边界与风险

1. **iteration_id 命名歧义**：feature↔sprint 外键叫 iteration_id 而非 sprint_id（历史命名）。本规格不改列名（避免无收益迁移），但 API/前端文案统一用「迭代 = sprint」，新增代码不再用 iteration 措辞。
2. **release 多行拆分对既有消费者的影响**：Releases 页与 webhook 重发逻辑按 feature_id 聚合的假设需回归测试（拆分后同 feature 多行）；`ListReleases` 排序去重口径要在实现时明确（按 version+repo_id 聚合展示）。
3. **Knot 侧过滤的实现位置**：APIs 页 project 过滤需 join repo_groups + repos，放在 Sentia 侧查询而非改 Knot 引擎（对齐 ADR 0001/0002 边界）。
4. **project 过滤的权限语义**：project_members 目前只做成员管理不做数据隔离（RBAC 按动作不按范围）。本规格的切换器是**视角过滤不是权限边界**，PRD 需明示，防止用户误以为项目数据已隔离（单组织部署前提下的合理简化）。
5. **推导口径漂移**：P0 的 sprint 微服务聚合依赖 requirement_repos 质量（B2 全拒绝挂靠则空）。产品上接受「空 = 未挂靠」，用空态文案引导去 B2 确认，不静默用启发式补。

---

## 9. v2 修订（2026-11-11 用户拍板）

用户对 v1 拍板四点，本节为修订后的正式设计；与 v1 冲突处已在原位标注「v2 取代」。

**拍板记录**：
1. 一跳关联原则：物化只做直接一跳关联，多跳一律级联推导（sprint_repos 物化取消）。
2. PRD(feature) ↔ repo 直接一跳关联（与现有条目级 requirement_repos 并存，评估复用或新表）。
3. 需求分层模型：业务需求(PRD) → 多微服务的系统需求 → 每系统需求一份 spec；B4 从 feature 级单文档改为按系统需求分片生成。
4. project 全局切换器进 P0，沿用 v1 §4.1 原设计。

### 9.1 原则：一跳关联（决定 1）

**判定标准**：两端实体之间是否发生**直接业务动作**（创建时显式声明、或业务流程直接产出）——是则一跳、可物化（外键或关联表）；关系只能沿既有边走出来的，是多跳、只做推导（后端聚合端点或前端拼接），**不落推导表**。

据此对 v1 的修正：
- **sprint_repos 物化取消**：sprint 与 repo 之间无直接动作，关系 = sprint→feature→requirement→requirement_repos 级联。`GET /sprints/:id/services` 推导聚合（v1 §4.8 P0 设计）升级为**唯一正式方案**，无 P1 物化段；`/sprints/:id/services` 在 P1 拿到 `releases.repo_id` 后口径自动精确化（v1 §4.9 的 release_count 演进口径保留）。
- **图谱不加派生边**：impact 是无向扩散遍历，sprint 经 IN_SPRINT→HAS_REQ→ATTACH 三跳可达 repo；产品入口（Sprints 展开行「影响面」）预填 `depth≥4`，无需 SPRINT_SERVICE 边缩短路径。
- **一跳合法的新增保留**：feature_repos（§9.2）、system_requirements 实体（§9.3）、repo_docs / releases.repo_id（v1 §4.9）——release 由 B8 发到具体 repo 是直接动作，符合一跳。

### 9.2 PRD ↔ repo 一跳关联：新表 feature_repos（决定 2）

**决定：新建关联表，不复用 requirement_repos。** 理由：requirement_repos 是复合主键 (requirement_id, repo_id) + reason 的**条目级**挂靠产出（B2）；复用扩语义需引入 feature_id 可空列或哨兵值，主键语义被破坏，且 B2 写入路径要防两条路径打架。分表后两者语义干净：

```go
// FeatureRepo 是 PRD(feature) 级声明的微服务范围：本 PRD 涉及哪些 repo。
// 与条目级 requirement_repos 并存：声明只增不减（B2 挂靠新 repo 时自动并入），
// 移除需手动。它是显式声明的一跳关联，不是 requirement_repos 的聚合缓存。
type FeatureRepo struct {
    FeatureID int64 `json:"feature_id" gorm:"primaryKey;autoIncrement:false"`
    RepoID    int64 `json:"repo_id" gorm:"primaryKey;autoIncrement:false"`
}
func (FeatureRepo) TableName() string { return "feature_repos" }
```

- **写入时机**：PRD 创建/编辑时手动声明；B2 条目挂靠新 repo 时自动并入 feature_repos（只增）。展示时与 requirement_repos 聚合并集，PRD 级声明带「PRD 声明」标记。
- **API**：`GET/PUT /features/:id/repos`（全量替换，ADR 0003 风格），权限 `feature:write`，变更后防抖重建图谱。
- **消费**：FeatureDetail meta 区微服务 chips（数据源从纯推导改为「声明 ∪ 推导」标注来源）；§9.3 系统需求默认拆分的候选 repo 集（声明范围优先，兜底 requirement_repos 聚合）。

### 9.3 需求分层模型：系统需求实体（决定 3，核心）

**分层**：业务需求（PRD/feature，拆出 requirement 条目）→ 系统需求（微服务级，每条挂一个 repo）→ spec / 测试用例（每系统需求一份 spec，用例挂系统需求）。

**与 PRD 条目（requirement）的映射——明确决定**：系统需求 = **requirement × repo 的组合实体**。`RequirementID` 为可空溯源指针（0 = 无对应条目的技术性需求）；**同一 requirement 在同一 repo 下可拆出多条系统需求**（如「下单」条目在订单服务拆为「创建订单」+「扣减库存」两条）；同 feature 同 repo 允许多条（来自不同条目或同条目拆分）。不复用 requirement_repos 承载此语义——它是无标题/无描述/无生命周期的纯关联表，复合主键的 1:1 约束承载不了 1:N 拆分。

```go
// SystemRequirement 系统需求：业务需求(feature)落到单个微服务(repo)上的需求单元。
// 溯源可空的 PRD 条目（RequirementID=0 表示无条目对应）；同一 (requirement, repo)
// 可多条。B4 按它分片生成 spec；B6/B7 以它为用例生成与验收粒度。
type SystemRequirement struct {
    ID            int64     `json:"id" gorm:"primaryKey;autoIncrement"`
    FeatureID     int64     `json:"feature_id" gorm:"index"`
    RepoID        int64     `json:"repo_id"`
    RequirementID int64     `json:"requirement_id"` // 溯源 PRD 条目，0=无
    Title         string    `json:"title" gorm:"size:255"`
    Description   string    `json:"description" gorm:"type:text"`
    SortOrder     int       `json:"sort_order"`
    CreatedBy     string    `json:"created_by" gorm:"size:255"`
    CreatedAt     time.Time `json:"created_at"`
    UpdatedAt     time.Time `json:"updated_at"`

    RepoName         string `json:"repo_name" gorm:"-"`
    RequirementTitle string `json:"requirement_title" gorm:"-"`
}
func (SystemRequirement) TableName() string { return "system_requirements" }
```

**关系一句话**：系统需求是 (feature, repo) 下的微服务级需求单元，可选溯源一条 PRD 条目，spec、测试用例、验收矩阵都以它为挂载粒度；repo 维度经它传导给 spec（spec 不直挂 repo）。

**默认拆分规则**（一键生成入口，生成后可增删/拆分/改挂）：遍历 feature 的 requirement_repos（§9.2 后优先 feature_repos 声明范围），每行生成一条默认系统需求（标题 = 条目标题 @ repo 名，描述继承条目），即 requirement × repo 的 1:1 展开，用户再按需细化拆分。

**CRUD API**：`GET/POST /features/:id/system-requirements`、`PUT/DELETE /system-requirements/:id`；权限 `feature:write`；`POST /features/:id/system-requirements/generate-defaults`（幂等，只补缺失组合。勘误 2026-11-11：原文冒号风格 `system-requirements:generate-defaults` 为 AIP 自定义方法写法，Fiber 路由不支持段中冒号参数，落地为子路径）。前端：FeatureDetail 新「系统需求」tab，按 repo 分组列表 + 默认拆分按钮 + 行内编辑。

### 9.4 B 链影响面逐项（决定 3 连锁）

| # | 受影响点 | 现状（代码证据） | v2 改动 | 分期 |
| --- | --- | --- | --- | --- |
| a | specs 表 | DDL 仅 feature_id（store.go:95-101），version 为 feature 内递增 | 加列 `system_requirement_id INTEGER NULL`；存量 NULL = feature 级全量 legacy（只读保留，不强行归属）；新写入必填。feature_id 保留（冗余便于列表）。version 语义改为**系统需求内递增** | P1 |
| b | spec 读写族 | `SaveSpec/ListSpecs/LatestSpec/FreezeSpec` 全为 feature 维度（entities.go:743-770、849-855） | 四方法加 systemRequirementID 参数；`FreezeSpec` 改为冻结指定系统需求的最新版，B4 gate 通过时逐分片冻结 | P1 |
| c | B4 生成 | `e.b4Spec(ctx, featureID, runID)` 单次生成 feature 级文档（engine.go:189） | 函数内部改为遍历系统需求逐个生成分片 spec（可并行）；feature 无系统需求时先触发**默认拆分前置步骤**（§9.3，人工确认后继续）；B4 gate 保持 feature 级一次审（架构角色审全部分片），驳回可指定系统需求重跑（RejectTarget 扩展编码，如 `B4:SR123`） | P1 |
| d | WorkflowRun / WorkflowNode | run 挂 feature_id；B4 节点 OutputJSON 记单份 spec | run 主干不变（B1–B8 八步与 gate 机制不动）；B4 节点 OutputJSON 变为分片清单 `[{system_requirement_id, repo_id, spec_version}]`；TemplateVersions pin 机制不变 | P1 |
| e | B6 用例生成 | 按 requirement 生成，`TestCase{FeatureID, RequirementID}`（engine.go:842） | TestCase 加可空 `system_requirement_id`；有系统需求的 feature 改按系统需求出用例（RequirementID 双填溯源）；老 feature 无系统需求时回退条目级路径 | P1 |
| f | B7 验收矩阵 | `byReq[RequirementID]` 聚合出「需求×用例矩阵」（engine.go:900-933） | 聚合键改 `bySysReq[SystemRequirementID]`，矩阵一级行 = 系统需求（按 repo 分组），向上汇总 requirement 一级；无系统需求的老 feature 回退 byReq 兼容 | P1 |
| g | B5 plan + AgentPipeline | plans 表同仅 feature_id；AgentPipeline 已有 (feature_id, repo_id) + SpecVersion/SpecSnapshot per-repo 快照（types.go:483–490），AgentPipelineTask 多 repo 预留未启用 | plans 对称加 `system_requirement_id`（B5 同步分片）；AgentPipeline 的 SpecVersion/SpecSnapshot 改引用该 repo 下系统需求的冻结分片，派发时校验 `pipeline.RepoID == system_requirement.RepoID`；AgentPipelineTask 与系统需求一一对应，预留字段直接启用 | P1 |
| h | 存量迁移 | 老 feature 的 spec 为混合全量文档 | **惰性迁移，不批量建实体**：下次进入 B4 时若无系统需求，先跑默认拆分（人工确认）；存量 spec 行保持 system_requirement_id=NULL 只读；已过 B8 的 feature 永不迁移（历史只读） | P1 随 c |

**B 链兼容声明（v2）**：B1–B3、B8 与 gate 机制零改动；B4/B5/B6/B7 的**步骤边界与 gate 角色不变**，仅生成粒度从 feature 细化为系统需求；AgentPipeline 对外协议不变，仅快照取数口径对齐分片。

#### 9.4.1 legacy 整档路径移除（2026-11-18 用户裁决）

Sentia 是新应用：**不做兼容、不做降级**。上表 a/e/f/h 行中的 legacy 回退条款全部作废，落地为：

- **spec/plan 只挂系统需求分片**：`SaveSpec/SavePlan` 拒绝 `system_requirement_id<=0`；specs/plans 不再存在 NULL 整档行（写入口全封，`handleSaveSpec/handleSavePlan` 强制必填）。
- **B4 无系统需求 = 硬错误**：进入 B4 时无分片先自动默认拆分（由 B2 挂靠推导，幂等），拆分后仍为空（零挂靠）则节点失败并指引回 B2 挂靠——不再回退 feature 级全量文档。惰性迁移（原 h 行）与「已过 B8 永不迁移」的状态豁免一并删除。
- **B5/B6/B7 同口径**：无系统需求的 feature 一律硬错误（B4 前置保证可达）；B6 用例只按分片出（RequirementID 双填溯源不变），B7 矩阵只按 bySysReq 聚合（原 e/f 行的「老 feature 回退」条款作废）。
- **前端**：Spec 分组下拉只含分片组（`未分片（legacy）`组与只读徽标删除），plan 保存下拉同理（默认选中第一个分片）；demo 只灌分片 spec + 分片冻结归档。

### 9.5 project 切换器（决定 4）

v1 §4.1 原设计整体确认进 P0，零修改：顶栏下拉 + `?project=` URL 记忆 + localStorage 默认 + http 拦截器统一注入（Features/Sprints/Repos/Releases/TestCases/Pipelines），未关联 badge 与补挂入口同入 P0。

### 9.6 重新分期（取代 §6）

**P0 —— 切换器 + 两条一跳关联 + 分层实体**（两张新表均 AutoMigrate，不动存量表）：
1. project 全局切换器全套（§4.1/§9.5）+ 未关联 badge 补挂。
2. `feature_repos` 表 + CRUD + FeatureDetail PRD 级微服务声明区 + B2 挂靠自动并入。
3. `system_requirements` 实体 + CRUD + 默认拆分入口 + FeatureDetail「系统需求」tab（按 repo 分组）。
4. FeatureDetail 关联链展示：project/sprint chip、sprint 改挂、微服务 chips（PRD 声明 ∪ 条目推导，标注来源）、系统需求列表。
5. `GET /sprints/:id/services` 推导聚合（正式方案）+ Sprints.vue 展开行微服务段。
6. jump.ts 扩展 sprint/project。

**B4 分片生成定为 P1，不放 P0。理由**：①影响面——分片牵动 specs 读写族 4 个方法 + B4/B6/B7 三个节点执行体 + AgentPipeline 取数校验（§9.4 表 a–g），属 B 链行为变更，与 P0「新表 + 展示」不同风险等级，混排则评审与回滚粒度都差；②依赖——分片输入是系统需求集合，P0 先让实体落地并被用户经默认拆分校对，P1 生成建立在清洗后的数据上，避免新实体模型随 B 链返工联动；③僵尸表顾虑的缓解——P0 已有消费方（FeatureDetail 展示、默认拆分、关联链），且 P1 紧随同一发布线。

**P1 —— B 链分片 + 服务维度发布/文档**：
1. B4 按系统需求分片生成 + specs.system_requirement_id + spec 读写族改造 + 默认拆分前置 + 驳回指定分片（§9.4 a/b/c/h）。
2. B6 用例挂系统需求 + B7 矩阵按系统需求聚合（含回退兼容）（§9.4 e/f）。
3. B5 plan 分片 + AgentPipeline 分片引用与 repo 一致性校验（§9.4 g）。
4. `releases.repo_id` + B8 拆分规则 + 存量回填 + `GET /repos/:id/releases` + Releases 页 sprint/repo 过滤（v1 §4.9）。
5. `repo_docs` 手动文档 + 向量化（v1 §4.9）。
6. `test_cases.spec_version`（v1 §4.7）。
7. APIs 页 project 过滤 + graph 新边 DEPLOYS / HAS_DOC。

**P2**：Dashboard 按 project 统计联动；impact 查询 sprint 维度产品入口（预填 depth≥4）。~~specs.repo_id 分片~~（v1 P2 首项，被 §9.3 系统需求方案取代，删除）。

### 9.7 图谱 v2 口径（取代 §5 新边表）

新增边全部为一跳：HAS_FREPO(feature→repo, feature_repos, P0)、HAS_SYSREQ(feature→system_requirement, P0)、SYSREQ_OF(system_requirement→repo, P0)、COVERS_SYSREQ(testcase→system_requirement, P1)、SPEC_OF(spec→system_requirement, P1)、DEPLOYS(release→repo, P1)、HAS_DOC(repo→repo_doc, P1)。取消：SPRINT_SERVICE（多跳遍历可达）、v1 版 SPEC_OF(spec→repo)。新增可回答问题：「该微服务本迭代承接哪些系统需求」「某系统需求 spec 变更波及哪些用例与验收项」（spec→sysreq→testcase）。

### 9.8 风险增补

1. **系统需求粒度失控**（一条条目被拆过细）：默认拆分 1:1 起步、UI 只引导不强制上限；B7 矩阵按 repo 分组后粒度自然可視。
2. **spec version 语义迁移**：version 从 feature 内递增改为系统需求内递增，`GET /features/:id/specs` 响应结构随分片变（按系统需求分组）——前端 Spec tab 与 P1 后端同发，不做两阶段协议。
3. **默认拆分依赖 requirement_repos 质量**：空挂靠 = 无系统需求可生成，沿用 §8.5 空态策略（引导回 B2），不静默补启发式。
4. **B4 gate 一次审多分片的评审负担**：分片报告按 repo 分组、每分片独立结论区，gate 意见可锚定 system_requirement_id。
