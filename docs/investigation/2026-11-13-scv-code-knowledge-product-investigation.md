# SCV 代码知识能力产品调研:结构图 → 代码档案 → 影响面问答

| 字段 | 值 |
| --- | --- |
| 依据 | `docs-PRD.md`、`docs/specs/2026-11-11-agent-execution-layer-spec.md`(SPEC-AE,B5.5/implementing)、`docs/specs/2026-11-11-ai-perception-and-design-materials-spec.md`(/mcp 六工具/感知派遣 HITL)、`docs/specs/2026-11-12-error-code-system-spec.md`、`docs/specs/2026-11-11-i18n-spec.md`、`docs/specs/2026-11-11-rbac-menus-project-scope-spec.md`(material:write/sidebar IA §3 D4)、`docs/investigation/2026-11-13-gowork-monorepo-product-investigation.md` §1.4 |
| 外部资产 | `projanvil/SCV`(perception/perceive.py 结构图层:P0 集成对象;scv run/batchRun 文档层:P1 备选)、`projanvil/Porto` 的 `docs/superpowers/plans/2026-10-17-vectra-graph-context.md`(SCV structure.vg 消费先例:fail-open 硬要求/只读/Tier 分层) |
| 已定架构(本文不重开论证) | 构建期 Sentia 后端子进程调 perceive.py,产物落 `<DataDir>/perception/<repoID>-<slug>/`;读取期进程内 vectra.LoadFile 直读(vectra 已 pin v0.14.4);知识查询工具挂 Sentia 自有 `/mcp`(不接 SCV graphmcp);增量沿用 SenseRepo HEAD-skip |
| 日期 | 2026-11-13 |
| 性质 | 只做产品调研,未改任何代码;结论供 SCV 集成 spec/plan 评审 |

---

## 0. 核心结论(TL;DR)

1. **SCV 结构图对 Sentia 的产品价值不是"又一个知识库",而是给三类既有消费者补上"结构化代码事实"**:① implement(B5.5)编码 agent 改代码前的影响面;② repo 物料域的人工浏览(代码档案);③ `/mcp` 工具面(感知派遣 agent 与外部 AI)。P0 只做①③的最小闭环,P1 才把②做给人看。
2. **P0 绑定 implement 节点缝合交付**。工作流固化线 P0(implement 节点缝合 + 统一待办收件箱,归属 workflow-HITL spec,见 ai-perception spec L21;FeatureDetail `allStates` 尚无 `implementing`,`web/src/views/FeatureDetail.vue:890`)是 SCV 图的第一个、也是回报最高的消费点——**下发即自动建图、coding 阶段 agent 可查、失败 fail-open 降级**,这三条构成 P0 验收主线。
3. **产品命名定为「结构图」与「代码档案」,禁用「知识库」一词**。原因:与既有 RAG 页 `web/src/views/KnowledgeBase.vue` 撞名,且会诱发"能问答任何代码问题"的错误预期(SCV 无语义/向量层,答不了自然语言搜索);查询入口只给结构化问题模板,不给自由文本框。
4. **构建动作不新增按钮,并入既有「感知索引」扫描链路**(`internal/server/server.go:1341` SenseRepo 尾部追加一步,HEAD-skip 沿用);手动触发权限即现有 `entity:write`(handleScanRepo,server.go:1433);`/mcp` 两个新读工具按读侧先例登录即可(mcpserver.go 读工具族)。
5. 最大的两个产品风险:用户把结构图当全知问答(用命名+查询形态规避)、perceive.py 失败阻断流水线(fail-open 硬要求,Porto vectra-graph-context plan 同款先例)。存储目录(`<DataDir>/perception/` 一 repo 一目录)的覆盖/GC 策略与失败态是否保留旧图,列待拍板(§7)。

---

## 1. 用户价值:三类受益者与场景故事

### 1.1 受益者映射

| 受益者 | 得到什么 | 对应消费点 |
| --- | --- | --- |
| 开发/开发组长(feature 执行者) | implement 下发后 agent 自动带着最新影响面编码;流水线详情可见"结构图就绪"事实 | PipelinesNew/PipelineDetail(P0) |
| 项目成员/新成员(repo 浏览者) | repo 页一键生成的「代码档案」:分层概览、按角色(RestController/Service…)浏览、谁调用 X/改 X 影响谁 | Repos.vue 代码档案 drawer(P1) |
| AI 功能本身(感知派遣 agent、B3 探索、外部 AI) | 经 `/mcp` 获得可机读的结构事实(callers/impact/实现类/stereotype),替代"翻文件猜结构" | /mcp 工具面(P0 起内部,P2 对外) |
| 架构师 | stale 可见、结构化影响查询、(P2)跨仓调用影响 | 状态徽标(P0/P1)、图谱融合(P2) |

### 1.2 场景故事(4 个)

**场景 A · implement 影响面(P0,核心)**。开发组长在 FeatureDetail 点「下发执行」进入四步向导(`web/src/views/PipelinesNew.vue:13-14` stepSpec/stepRepo/stepRunner/stepConfirm)。选定 repo 时,向导第 2/4 步显示该 repo 的结构图状态徽标:已构建@HEAD `a1b2c3d`(4,521 类型/12,038 边)或"落后于 HEAD,下发时将自动重建"。确认下发后,dispatching 阶段日志出现一条事件「结构图就绪:1,283 文件 / 4,521 类型 / 12,038 边,耗时 6.2s」(`web/src/views/PipelineDetail.vue:58-85` 左列四阶段条 + 右列 logs tab)。coding 阶段 agent 改 `RiskService` 前先查 callers/impact,产出的 diff 说明引用影响面事实——开发者第一次能在平台里看到"AI 改代码前知道改动了谁的依赖"。

**场景 B · 新成员 30 秒上手(P1)**。新成员打开 `/materials/repos`,在 Jiade 支付服务行操作里点「代码档案」(新增,与「浏览代码」并列,`web/src/views/Repos.vue:96-99` 行操作区),全屏 drawer 展开:概览卡(语言构成/入口/分层统计)、按 stereotype 分组的类型清单(所有 Controller/Service 一屏尽收)、关系查询面板。对比现状:只有 sense 引擎的四件套 KB 文本(Repos.vue:220-228 KB modal,`internal/sense/sense.go:16-22`)——是"关于代码的散文",没有可点可查的结构事实(gowork 调查 §1.4 已判定"无结构化落库"是现状缺口)。

**场景 C · 改接口前的架构评估(P1)**。架构师想在调整 `PaymentClient` 接口前评估波及面:代码档案的查询面板选问题模板「X 的实现类有哪些」→ 结果表列出实现类与文件路径,每行带「在浏览器中验证」链接跳入既有 RepoBrowser 代码抽屉(`web/src/ui/RepoBrowser.vue` + `web/src/ui/CodeViewer.vue` Shiki 高亮)——静态图给的答案永远可以一键落到源码验证,这是对图质量不完美的产品兜底(§6 R2)。

**场景 D · 外部 AI 评审(P2)**。开发者用 ZCode/Claude 连 Sentia `/mcp`(Bearer session,ai-perception spec §5.1 已建通道),在代码评审时直接问 `sentia_repo_impact`:"改这个方法影响谁"——外部 AI 与平台内置 agent 用同一套工具(感知派遣 CreateReactAgent 已是 InProcess 共用同一 MCP 实例,server.go:3253-3266),工具语义零分叉。

### 1.3 用户故事列表(带优先级)

P0 = 绑定 implement 节点缝合的最小闭环;P1 = MVP 后首迭代;P2 = 明确推迟。

| 编号 | 用户故事 | 优先级 | 验收标准(Gherkin 摘要) |
| --- | --- | --- | --- |
| K-1 | 作为开发组长,我希望下发执行时结构图自动就绪(必要时静默重建),以便 agent 编码基于当前 HEAD 的结构事实 | **P0** | Given repo 已注册;When 流水线进入 dispatching;Then 结构图为最新 HEAD(落后则先重建再进入 coding);重建过程在日志可见;失败不阻断流水线(降级事件标注"结构图不可用") |
| K-2 | 作为开发,我希望在流水线详情与下发向导看到结构图状态与统计,以便知道 agent 本次编码有没有结构事实可用 | **P0** | When 打开 PipelinesNew 第 2/4 步或 PipelineDetail;Then 徽标展示 已构建@HEAD/构建中/落后/失败/未构建 五态之一;PipelineDetail dispatching 事件含文件/类型/边数统计 |
| K-3 | 作为编码 agent(AI 用户),我希望在 coding 阶段能查询目标 repo 的调用关系与影响面,以便改动前评估波及面 | **P0** | Given 结构图就绪;Then agent 工具面可调 sentia_repo_graph_query/sentia_repo_impact;查询调用进 mcpAudit;图不可用时工具返回明确错误码而非空转 |
| K-4 | 作为系统管理员,我希望结构图构建失败时看到明确原因并可重试,以便不长期处于"无图"降级态 | **P0** | Given perceive.py 失败;Then 状态=失败+英文原因(错误码注册,见 §4.4);「感知索引」重扫即重试;失败不影响文件索引/KB 四件套照常产出 |
| K-5 | 作为项目成员,我希望在 repo 行操作打开「代码档案」浏览结构概览,以便不读源码就建立系统心智 | P1 | Given 结构图已构建;When 打开代码档案 drawer;Then 概览(统计+分层)/按 stereotype 浏览/文档四件套 可切换;未构建时显示引导按钮(触发即走既有扫描) |
| K-6 | 作为开发,我希望用结构化问题模板查询(谁调用 X/改 X 影响谁/X 的实现类/列出所有 Controller),以便拿到可验证的结构答案 | P1 | 查询面板只提供模板化问题(下拉+目标输入),无自由文本框;结果表每行带「在浏览器中验证」链接;查询无结果时提示可能原因而非空白 |
| K-7 | 作为开发者,我希望导入本机 SCV 文档层四件套(~/.scv/analysis 产物),以便 LLM 深度版档案与团队共享 | P1 | 导入入口要求 entity:write;导入物标记 source=ai 覆盖展示;与 sense 静态版四件套明确区分(标签);导入审计 |
| K-8 | 作为架构师,我希望 repo 列表与代码档案里看到"结构图落后于 HEAD"提示,以便知道浏览/下发的图不是最新的 | P1 | repo 列表文件数列旁徽标展示 stale;代码档案头部显示构建时间与 HEAD;提示附「立即重建」按钮 |
| K-9 | 作为感知派遣/B3 探索的发起人,我希望探索报告引用结构图事实(入口/调用链/实现关系),以便报告的代码论断可溯源 | P1 | B3 探索与感知派遣 prompt 注入结构图摘要;报告中结构论断附方法/文件定位 |
| K-10 | 作为外部 AI 用户,我希望经 /mcp 使用结构图工具,以便在自有客户端里做依赖感知的评审 | P2 | 外部客户端可发现并调用两工具;鉴权/审计与既有六工具一致;错误按 [CODE] 前缀格式(DR7) |
| K-11 | 作为架构师,我希望查询跨 repo 的调用影响(SCV 图 × 既有 graph CALLS 边),以便评估服务间波及 | P2 | 结构图边与 internal/graph(USES/REFERENCES/CALLS)融合;/graph/impact 可答跨仓问题;单仓查询不受影响 |

---

## 2. 产品入口设计(逐消费点 + 文字版 wireframe)

### 2.1 消费点全景

| 消费点 | 落点(现有页面/流程) | 触发 | 期 |
| --- | --- | --- | --- |
| 自动建图+状态 | SenseRepo 扫描链路尾部追加(server.go:1341) | 手动「感知索引」/注册后异步感知(A2-2,server.go:999-1005)顺带 | P0 |
| implement 前懒检查 | PipelinesNew 确认下发 + PipelineDetail dispatching | 下发动作自动 | P0 |
| agent 图查询工具 | `/mcp` 新增 sentia_repo_graph_query / sentia_repo_impact | agent 调用 | P0 |
| 人工代码档案 | Repos.vue 行操作新增「代码档案」全屏 drawer | 人工点击(读侧) | P1 |
| 文档层导入 | Repos.vue 代码档案 drawer 内「导入 AI 档案」 | 人工上传(entity:write) | P1 |
| B3/感知派遣增强 | workflow B3 探索(internal/workflow/engine.go:495)+ 感知派遣 prompt | 节点运行自动 | P1 |
| 对外开放+跨仓 | /mcp 文档承诺 + internal/graph 融合 | — | P2 |

**不新增顶级菜单/页面**:repo 侧全部挂在 `/materials/repos`(Repos.vue)行操作;流水线侧在既有向导与详情内;不进 FeatureDetail 新 tab(SPEC-AE L138 已裁决"不做 FeatureDetail 新 tab,已有 8 tab 过载",FeatureDetail.vue:882-890 同此约束)。

### 2.2 Repos.vue:结构图状态徽标(P0)与「代码档案」drawer(P1)

**P0(最小)**:复用既有扫描状态区(`web/src/views/Repos.vue:105-114`,行内 progress + 文案)。扫描进行中文案由"感知索引中"扩展为两段:文件索引→结构图构建;结构图失败时在该区显示 `text-error` 行内提示(与 perceive 失败展示同款,Repos.vue:113)+ 一键重扫入口(既有「感知索引」按钮,Repos.vue:76-79)。列表"文件数"列旁加结构图小徽标(tooltip 展示 HEAD 与统计),不新增列。

**P1「代码档案」drawer(文字版 wireframe)**:

```
行操作 dropdown(Repos.vue:81-99)新增一项「代码档案」,置于「浏览代码」之下
└─ 全屏 drawer(仿 Browse drawer 先例,AppModal max-w 放大或专用 drawer 组件,daisyUI card 外壳)
   ├─ 头部: repo 名 + 结构图状态徽标(已构建@HEAD a1b2c3d · 2026-11-13 14:02 · [立即重建])
   │        + 「导入 AI 档案」按钮(entity:write 门控,灰置带 denied tooltip 同 Repos.vue:44 先例)
   ├─ 左侧分区导航(daisyUI menu):
   │   ├─ 概览      统计卡(文件/类型/方法/边数) + 按 stereotype 分层卡(Controller 12 · Service 31 · …)
   │   ├─ 类型浏览   按 stereotype 分组的类型清单(路径+方法数),点击行 → 右侧方法列表
   │   ├─ 关系查询   问题模板下拉【谁调用 X│改 X 影响谁│X 的实现类│列出所有 Controller/Service】
   │   │            + 目标输入(类型/方法名自动补全) + 结果表(调用方/被调/路径)
   │   │            + 每行「在浏览器中验证」→ 打开既有代码抽屉定位该文件
   │   └─ 档案文档   四件套 tabs(复用既有 KB modal 的 tabs 形态,Repos.vue:220-228);
   │                source 标签: 静态生成(sense)/ AI 深度(导入,P1)
   └─ 空态: 结构图未构建 → 引导卡「先运行感知索引」(按钮=既有扫描动作)
```

查询面板**刻意不提供自然语言搜索框**(SCV 无语义层,自由提问必然落空,§6 R1);这是能力边界的产品化表达,不是功能缺失。

### 2.3 PipelinesNew / PipelineDetail:implement 前的知识库就绪(P0 核心)

**PipelinesNew 向导**(`web/src/views/PipelinesNew.vue`):第 2 步 repo 选择卡片(L68-107)每张卡右下角加结构图状态徽标(已构建/落后/未构建,无需展开);第 4 步确认摘要表(L137-177)加一行「结构图:已构建@HEAD a1b2c3d」或「落后于 HEAD——下发时将自动重建(约数秒)」。同 repo 已有流水线运行中的 409 内联提示先例在 L177,样式沿用。

**PipelineDetail**(`web/src/views/PipelineDetail.vue`):左列四阶段条(L58-85)不动;dispatching 阶段在右列 logs tab(L95+)追加两条结构化事件——「结构图重建完成(落后 N commits)」与「结构图就绪:1,283 文件 / 4,521 类型 / 12,038 边,耗时 6.2s」;若降级则事件为 warning 色「结构图不可用,编码阶段无结构事实([CODE] 原因)」。不给 diff/tests tab(L107+)增加任何结构图元素——图只服务 coding,不污染人工审核面。

### 2.4 /mcp 工具面:两个新读工具(P0)

挂 Sentia 自有 `/mcp`(已定,不接 SCV graphmcp),与既有六工具(`internal/server/mcpserver.go:51-101`)同注册、同鉴权(读侧登录,Bearer/cookie,mcpserver.go:127-131)、同审计(mcpAudit):

- `sentia_repo_graph_query(repo_id, query_type, target?)`:query_type ∈ callers/callees/implementors/imports/stereotype_list;返回结构化结果(路径+签名+行号,供 agent 直接定位)。
- `sentia_repo_impact(repo_id, target)`:改动的波及清单(调用方传递闭包,深度可限),返回按距离排序的受影响方法/文件。

工具描述文案必须写明边界:"基于静态结构图,不含语义相似检索"(工具 description 是 agent 与外部 AI 的第一认知,防 K-10 用户误解)。图不可用时返回 `[GRAPH_UNAVAILABLE] structure graph not built for repo <id>; trigger a scan first` 一类带码错误(DR7 前缀格式,error-code spec §1 DR7),不返回空结果——空结果会让 agent 误判"无影响"。

### 2.5 B3 探索与感知派遣(P1)

B3 探索节点(internal/workflow/engine.go:495,code+API+DB/cache→context report)与感知派遣(POST /repos/:id/perceive,server.go:312;InProcess agent 共用 /mcp,server.go:3253-3266)在 P1 获得结构图摘要注入:入口/分层/关键调用链进探索报告的代码段;感知 agent 可直接调 K-3 的两个工具。**P0 不动 B 链**——B3 prompt 改动牵连 workflow 回归,而 P0 主线是流水线;这符合"最小闭环"的分期纪律。

### 2.6 文档层导入(P1,谨慎)

SCV 文档层(scv run/batchRun,Claude Code skill,产物 ~/.scv/analysis/{repo}/ 四件套)**Sentia 不自动跑**(需开发者本机 Claude Code)。产品形态只有"导入":代码档案 drawer 头部「导入 AI 档案」→ 粘贴/上传四件套文件 → 校验结构 → 以 source=ai 展示在「档案文档」分区,覆盖静态版默认视图(静态版可切换查看)。与 `redis_keys` 补草稿语义的 Status/Source 先例同构(ai-perception spec §2 设计者 call);不进知识向量索引自动混灌——导入文档质量参差,先只做人工浏览,P2 再评估入索引。

---

## 3. 状态与生命周期

### 3.1 五态判定(用户可见口径)

| 态 | 判定 | 用户可见 |
| --- | --- | --- |
| 未构建 | 无 DB 状态记录(或产物目录缺失) | 徽标「未构建」;代码档案空态引导 |
| 构建中 | perceive.py 子进程运行 | 扫描行内 progress 文案第二段;向导徽标 spinner |
| 已构建 | 上次构建成功 且 构建时 HEAD == repo 当前 HEAD(`repo.LastHead`,server.go:1418-1419) | 绿徽标「@HEAD a1b2c3d」+ 统计 tooltip |
| stale(落后) | 上次构建成功 但 HEAD 已变(感知/clone-pull 后) | 黄徽标「落后」;下发时自动重建(§3.2-3) |
| 失败 | 上次构建非零退出/超时/产物校验失败 | 红徽标 + 英文原因;不阻断其它产物(K-4) |

注:四态命题(构建中/已构建/stale/失败)之上补"未构建"初始态,共五态;stale 判定锚点是 SenseRepo 维护的本地 HEAD 记录,本地路径 repo 用户自行 push 后 Sentia 不自知——这是既有感知域的固有约束(gowork 调查 §1.4 同源),P1 以"显示构建时间"缓解(R8)。

### 3.2 更新触发时机(建议)

1. **手动**:既有「感知索引」(Repos.vue:76-79,force 语义)整链重跑,结构图随之重建——不新增独立按钮,一次操作产出全部(文件索引/KB 四件套/结构图),用户心智最简。
2. **注册后自动**:A2-2 异步感知通道(server.go:999-1005,senseSem 限流 L971)顺带构建;失败只记状态,不打扰注册流程(与现状"失败仅日志,手动可重试"一致)。
3. **implement 前懒检查(P0 核心)**:下发确认(dispatching 起)检查五态——未构建/stale → 先建(秒级,超时上限内);已构建 → 直读;构建中 → 等待完成;失败/超时 → **fail-open 降级**,流水线继续,事件标注"编码阶段无结构事实"。降级不弹阻断对话框(agent 执行层已裁决失败可阶段级重试,SPEC-AE §4.1),但状态徽标保持红/黄供事后重扫。
4. **P1 强化**:repo 列表 stale 徽标 + 代码档案头部「立即重建」;不做定时后台轮询(增量以感知动作为锚,与 HEAD-skip 哲学一致)。

### 3.3 与 SenseRepo 既有语义的咬合

- HEAD-skip 沿用:感知跳过(server.go:1354-1356)时结构图同样跳过——HEAD 未变图必不过期,判定自洽。
- 部分失败解耦:文件索引/KB 四件套照常落库,结构图失败独立成态(K-4);注意统计口径文案——文件索引有 5000 文件截断(server.go:1369)而 perceive.py 全量,两处数字可能不同,UI 文案注明口径,避免"文件数对不上"的困惑(§6 R7)。
- 产物目录仅是缓存:产品口径"状态以 DB 为准,目录可删可重建";删除 repo 时目录随 DataDir 清理。

---

## 4. 权限与可见性

### 4.1 动作 × 权限矩阵

| 动作 | 权限 | 先例/依据 |
| --- | --- | --- |
| 手动构建/重建(随「感知索引」) | `entity:write`(项目叠加,requireProject) | handleScanRepo server.go:1433 |
| 注册后/下发前自动构建 | 系统行为,不设人工权限 | A2-2 通道先例 server.go:999 |
| 查看状态徽标/统计 | 登录(读侧) | repo 列表读侧与文件数列同级 |
| 打开代码档案 drawer / 关系查询 | 登录(读侧,无 canWrite 门控) | 「浏览代码/文件/KB」同款,Repos.vue:96-98 注释明确 read-only 无门控 |
| 导入 AI 档案(文档层) | `entity:write` | 感知派遣同门控,server.go:312 侧 requireProject |
| /mcp 两新工具 | 登录(读侧) | sentia_repo_read_file 等读工具族,mcpserver.go:51-73;写侧才走 mcpRequireDesignWrite(entity:write,L363-385) |
| 审计 | `repo.scan` detail 扩展 + `mcp.tool` | server.go:1445 / mcpAudit 每调用必录 |

### 4.2 菜单可见性

不新增 menu_registry 项:全部入口在 `/materials/repos`(既有菜单)行操作与流水线向导/详情内部——避开菜单注册表与 menu_visibility overlay(internal/store/auth.go:337 VisibleMenus)的任何变更;若 P2 跨仓关联升级为独立视图再走 MenuRegistry 增项 + role_matrix 对齐流程(redis_keys/enum-designs 先例)。

### 4.3 项目叠加

repo 挂项目(model.Repo.ProjectID):构建权限按项目叠加(requireProject);/mcp 工具按 repo 所属项目判定(AllowedWithProject,mcpserver.go:379)——两新工具照抄该判定,不新造范围。

### 4.4 错误码(注册门禁)

- 构建失败:按 error-code spec DR5 R3(外部依赖失败→UPSTREAM_*)首选复用 `UPSTREAM_UNAVAILABLE`(ScanRepo 已用,server.go:1443,perceive.py 是子进程上游);若前端需要按"结构图失败但扫描成功"分支渲染专属 UI(§2.2 的独立红字行),则按 R2 开域码 `GRAPH_BUILD_FAILED`(HTTP 200 场景内错误,建议 P0 一步到位,避免二次迁移)——二选一待拍板(§7-1)。
- MCP 面:DR7 前缀格式,新增 `GRAPH_UNAVAILABLE`(图未构建,引导 agent 先触发/放弃该工具);所有码进注册表过 lint-error-codes 门禁,消息恒英文。
- i18n:全部新 UI 文案进 `web/src/i18n/{zh-CN,en-US}.ts`(键建议 `graph.*` / `profile.*` 前缀);徽标/按钮/空态/错误翻译一套齐,i18n spec DR1/DR7 管辖。
- 组件:徽标用 daisyUI badge 变体,drawer/menu/tabs 按 daisyUI 采用 spec(2026-11-12)既有形态,不引新组件库。

---

## 5. 分期路线图

### 5.1 范围表

| 维度 | P0(最小闭环,绑 implement 缝合) | P1 | P2 |
| --- | --- | --- | --- |
| 构建 | SenseRepo 尾部追加 perceive.py 步骤;产物落 `<DataDir>/perception/<repoID>-<slug>/`;HEAD-skip 沿用;五态入库 | 超时上限调优;目录覆盖/GC 策略落地 | 按需增量/大仓分片 |
| 触发 | 手动扫描链路 + A2-2 + 下发前懒检查 | 列表 stale 徽标 + 档案内「立即重建」 | — |
| agent 消费 | /mcp 两读工具;coding 阶段可用 | B3 探索/感知派遣 prompt 注入 | 外部 AI 正式承诺(文档+工具描述打磨) |
| 人工浏览 | 仅状态徽标(Repos.vue/PipelinesNew/PipelineDetail) | 「代码档案」drawer 全量(概览/类型浏览/关系查询/文档) | 结构可视化(图渲染)评估 |
| 文档层 | 不做 | 导入本机四件套(source=ai) | 导入文档入向量索引评估 |
| 跨仓 | 不做 | 不做 | SCV 边 × internal/graph 融合,/graph/impact 增强 |
| 语义搜索 | **明确不做**(SCV 无向量层;Sentia 自有向量索引是另一通道,不混置) | 同左 | 同左(除非 SCV 出语义层再评估) |

### 5.2 每期验收标准

**P0**:
1. 端到端:Jiade 某 repo 落后 HEAD 两个提交 → FeatureDetail 下发执行 → dispatching 日志出现"重建完成+就绪统计" → coding 阶段 agent 日志出现 ≥1 次 graph 工具调用(mcpAudit 可查) → diff/测试/人工 gate 流程零变化。
2. 降级:卸载 python3/perceive.py 使构建失败 → 流水线照常走完,事件标注降级,repo 行内红字+可重扫恢复(K-4)。
3. 契约:两工具在 /mcp tools/list 可见,描述含能力边界句;未登录 401;错误带 [CODE] 前缀;e2e 断 `data-code`。
4. 一致性:HEAD-skip 场景(重扫未变更 repo)结构图零重建、状态仍"已构建"。

**P1**:
1. 代码档案:已构建 repo 打开 drawer 三分区可用;查询模板 4 类各有结果;「在浏览器中验证」正确打开 RepoBrowser 定位文件;未构建 repo 空态引导→扫描→drawer 可用。
2. stale:模拟 HEAD 前进 → 列表黄徽标 + 档案头部提示 → 「立即重建」→ 转绿。
3. 导入:上传 SCV 四件套 → 档案文档分区 source=ai 展示;entity:write 拒绝路径有 denied 提示;审计含 import 动作。
4. B3:探索报告代码段含结构事实并附定位(抽 1 条 feature 对比 P0 前后报告)。

**P2**:
1. 外部 AI:ZCode 经 /mcp 完成 impact 问答演示(对齐 ai-perception spec §6 演示验收 1 的形态)。
2. 跨仓:改 A repo 公共方法 → /graph/impact 答出 B repo 受影响(融合后回归:单仓 K-6 查询结果不变)。

---

## 6. 风险清单

| # | 风险 | 等级 | 缓解 |
| --- | --- | --- | --- |
| R1 | 用户误解"结构图=能问答任何代码问题"(无语义层,自然语言提问必落空) | 高 | 命名只用「结构图/代码档案」;查询面板只给 4 类模板问题不给自由文本框(§2.2);工具 description 写明边界(§2.4);文档与 onboarding 文案一致 |
| R2 | 图质量不完美(stereotype 误判/动态调用缺边)导致误信 | 中 | 每条结果带「在浏览器中验证」一键回源码(场景 C);概览统计透明,异常稀疏(如 0 边)显式警示;agent 侧 prompt 要求把图当线索不当结论 |
| R3 | perceive.py 环境依赖(python3 缺失/版本)静默失败 | 中 | 构建前置探测并给管理员可读原因(探测注册表可扩展,error-code spec §2 A11 先例);不静默——失败必须有态有码 |
| R4 | 构建失败/超时阻断 implement 流水线 | 高 | fail-open 为硬要求(Porto vectra-graph-context plan 同款:图不可用一律降级绝不抛断);降级事件显式标注;阶段级重试可补 |
| R5 | 大仓构建超"秒级"预期,下发等待感差 | 中 | 超时上限+异步化;向导第 4 步预告"将自动重建(约数秒)";超时即降级不卡 dispatching |
| R6 | `<DataDir>/perception/` 目录演进(orphan 旧目录/磁盘膨胀/slug 规则) | 低 | 产品口径"目录是缓存":一 repo 一目录覆盖写;状态以 DB 为准;GC 与 slug 规则待拍板(§7-4) |
| R7 | 统计口径打架(文件索引 5000 截断 vs perceive 全量,server.go:1369) | 中 | 两处数字 UI 文案注明口径("索引文件数(上限 5000)"vs"结构图覆盖文件数") |
| R8 | 本地路径 repo 的 stale 判定盲区(用户自行 push,Sentia 不知 HEAD 已变) | 中 | 沿用感知域既有约束不单独立项;P1 档案头部显示构建时间供人工判断 |
| R9 | 双"四件套"混淆(sense 静态版 vs SCV 文档层 AI 版同名 README/SUMMARY/ARCHITECTURE/FILE_INDEX,sense.go:16-22) | 低 | 档案文档分区强制 source 标签;默认视图静态版,AI 版显式切换(§2.6) |
| R10 | P0 与 implement 缝合同期交付的排期耦合(缝合延期则 P0 无消费点) | 中 | P0 交付物内部可独立验收(工具+构建+状态先行);缝合 plan 立项时把 K-1/K-3 写进其验收 |

---

## 7. 待决问题(需干系人拍板)

1. 结构图构建失败错误码:复用通用 `UPSTREAM_UNAVAILABLE`(改动最小)还是新域码 `GRAPH_BUILD_FAILED`(前端可分支渲染专属失败 UI)?倾向后者(R2 规则成立),但需按 error-code spec §1 DR5 复用裁定终审。
2. 失败态是否保留上一次成功产物供 agent 降级使用("旧图总比没图强" vs "旧图误导 agent")?影响 P0 降级语义与目录策略。
3. P1 代码档案形态确认:全屏 drawer(本文建议,复用 Browse drawer 先例)还是 KB modal 加 tab(modal 尺寸装不下交互查询,倾向否)。
4. `<DataDir>/perception/<repoID>-<slug>/` 的 slug 规则与重建覆盖/GC 策略(架构侧出方案,产品侧只关心"重建后旧图是否还可能被读到")。
5. 编码 agent 连 /mcp 取图的通道(runner 回连 HTTP vs 进程内注入)——技术归属架构,但影响产品可观测性(mcpAudit 是否覆盖编码 agent 的图查询),需联合确认 K-3 审计验收口径。
6. 文档层导入 P1 是否要"入向量索引"选项(默认否,§2.6);若 P2 开放,需评估导入物质量门槛。
