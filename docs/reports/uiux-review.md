# Sentia 前端 UI/UX 审查报告

- 审查日期：2026-11-11
- 审查范围：`web/src`（Vue 3.5 + TypeScript + Vite 5 + Tailwind CSS 4 + DaisyUI 5 + Pinia + axios；见 `web/package.json`），共 22 个 view + 1 个 UI 组件（`ui/FeedbackHost.vue`）+ 1 个反馈模块（`ui/feedback.ts`）+ 1 个 api client（`api/http.ts`）。后端对照 `internal/server/server.go`（91 条路由）、`internal/store/agent.go`、`internal/agent/*`。
- 审查方法：逐文件通读全部 `.vue`/`.ts` 源码 + 与后端路由表交叉比对。
- 结论速览：**P0 共 5 项，P1 共 7 项，P2 共 8 项**。整体判断：CRUD 骨架完整、APIs.vue 是全站质量标杆（空态引导/搜索防抖/竞态守卫/导入预览俱备），但「页面状态完整性（loading/error）」「长任务反馈」「危险操作保护」三个维度全站性缺失；agent 执行层后端存储已就绪而前端零预留。

> 与背景信息的两处修正（按当前代码为准）：
> 1. 「repo_groups 前端 UI 为零」已过时——`docs/prd-frontend-alignment.md:207`（"5.2 前端现状（实现度：0，缺失）"）写于实现之前；当前 `web/src/views/Repos.vue:95-118,155-187` 与 `web/src/views/APIs.vue:219-245,283-427` 已实现挂靠管理（含孤儿分组警示）。该文档建议同步更新。
> 2. agent 执行层「后端在建设中」实际比预期完整：`internal/store/agent.go:40-343` 已含 pipeline 状态机（claim/heartbeat/review/pause/resume/cancel）、事件流（`AppendEvent`/`ListEventsAfter`，seq 递增，天然适配 SSE/轮询）、插件注册表 CRUD、`PipelineSummaries`（running/waitingReview/failedToday/doneToday 汇总，天然是仪表盘卡片）；`internal/agent/worktree.go` 有 AddWorktree/DiffNumstat/CommitAll/PushBranch。缺的只是 HTTP 路由（server.go 91 条路由中 0 条 agent）与全部前端界面。

---

## 现有信息架构（实测）

```
/ (Layout 侧栏 9 项扁平菜单, Layout.vue:50-60)
├─ 仪表盘          Dashboard.vue        统计卡片 + onboarding 引导
├─ 功能(Feature)   Features.vue → FeatureDetail.vue（workflow/gate/spec/plan/需求/发布单）
├─ API 接口        APIs.vue             分组↔接口两级 + 搜索 + 导入导出（调 /api/knot/*）
├─ 缓存设计        RedisKeys.vue
├─ 测试用例        TestCases.vue
├─ 周期            Sprints.vue
├─ 发布记录        Releases.vue
├─ Chatbot         Chat.vue             SSE 流式（自写 reader，Chat.vue:100-153）
└─ 设置 (Settings.vue 二级侧栏 8 项)
   ├─ 平台集成     settings/Integrations.vue  LLM/Webhook
   ├─ 服务与代码库 Repos.vue            含「分组挂靠」modal（repo_groups 主入口）
   ├─ 数据源       Databases.vue        快照/Diff 历史
   ├─ 运行环境     Probes.vue
   ├─ 生成配置     Templates.vue
   ├─ 组织与权限   Org.vue              用户 + RBAC 矩阵
   ├─ 组织结构     Projects.vue
   └─ 审计日志     Audit.vue
（旧路径 /repos /databases 等 redirect 兜底, router.ts:34-40）
```

---

# P0 —— 现在就在伤害用户

## P0-1 页面状态完整性缺失：全站无 loading 骨架、无页面级 error 态

**问题**：除 Login/Features/Integrations 有零星 loading 外，几乎所有页面 `onMounted` 直接 `await`，期间渲染空白或「全 0」假数据；请求失败时只有 http 拦截器的 3.5s toast（`web/src/api/http.ts:13-25`），toast 消失后页面停留在空/0 状态，无重试入口。

**证据**：
- `web/src/views/Dashboard.vue:24-37,101-108`：`stats` 初始 `{}`，加载期间渲染一排「功能总数 0」卡片——用户会把加载中误读为「没有数据」；`Promise.all` 无 catch，任一接口失败即 unhandled rejection，仪表盘永久停留 0 值。
- `web/src/views/FeatureDetail.vue:3`：`<div v-if="feature">` 无 `v-else` 分支；`:id` 无效或接口失败时**整页纯白，无任何提示**；`load()`（314-336 行）无 catch。
- `web/src/views/Repos.vue:189-193`、`APIs.vue:362-371`、`Audit.vue:25-28`、`TestCases.vue:54-56`、`RedisKeys.vue:70-74`、`Releases.vue:46-48`、`Templates.vue:81-83`、`Sprints.vue:83-89` 等同模式：await 无 catch、无 loading 变量。

**建议**（【已验证惯例】Nielsen Norman Group「response-time limits」：>1s 用骨架屏；shadcn/ui 的 Skeleton、Ant Design 的 Spin/Result 是标准件）：
1. 建立三态渲染契约，每个列表/详情页统一：`loading → skeleton`、`error → Result(empty, retry)`、`loaded → 内容`。DaisyUI 自带 `skeleton` 组件，零成本接入。
2. 封装一个 `useAsyncPage(fn)` composable（行为契约：返回 `{ data, loading, error, retry }`），一次性替换所有裸 `onMounted`。
3. Dashboard 加载完成前用骨架卡片占位，杜绝「0 值误读」。

```
┌─ Dashboard ────────────────────────────────┐
│ ▢▢▢▢▢▢▢▢  (skeleton 8 卡, 加载中)          │
│ ┌────────┐ ┌────────┐ ┌────────┐           │
│ │ ▢▢     │ │ ▢▢     │ │ ▢▢     │  …       │
│ │ ▢▢▢▢   │ │ ▢▢▢▢   │ │ ▢▢▢▢   │           │
│ └────────┘ └────────┘ └────────┘           │
└────────────────────────────────────────────┘
error 态:  ⚠ 加载失败：仪表盘数据获取超时  [重试]
```

## P0-2 Workflow 长任务不会自动更新；gate 就绪无任何前端通知

**问题**：workflow 是产品核心卖点（B1→gate→B2→B3），但 run 启动后节点状态**只能靠手动刷新浏览器**更新；gate 到达 `waiting_gate` 时，后端只向外部 CI webhook 推 `gate.pending`（`internal/server/server.go:81-110`），前端无通知中心、无轮询、无 SSE。审批人不知道何时该来审批；等待者不知道进度。

**证据**：
- `web/src/views/FeatureDetail.vue:314-336`：`load()` 仅在 onMounted 与用户操作后调用，之后无任何轮询/订阅。
- 后端 SSE 仅有一条，服务 Chatbot（`internal/server/server.go:1855-1899` `handleChat`），runs/pipeline 无事件端点。
- `internal/store/agent.go:245-274`：`AppendEvent`/`ListEventsAfter(pipelineID, afterSeq, limit)` 已按递增 seq 设计——**事件流的数据模型已就绪**，只差暴露。
- `FeatureDetail.vue:13`：启动按钮用 `runs.some(r => r.status==='running'||'waiting_gate')` 禁用——若状态不刷新，按钮可能永久禁用或永久可点，两者都误导。

**建议**：
1. 短期（1 天量级）：`FeatureDetail` 对 activeRun 启动 5s 轮询（`GET /features/:id/runs` + `GET /runs/:id/nodes`），页面不可见时暂停（`document.visibilitychange`）；节点状态变化时 toast「节点 X 完成」。
2. 中期：新增 `GET /api/runs/:id/events`（SSE 或 `afterSeq` 长轮询），复用 `ListEventsAfter`。同时把 `Chat.vue:100-138` 手写的 SSE 解析抽成 `web/src/api/sse.ts`（行为契约：`subscribe(url, { onEvent, onError, reconnect })`，指数退避重连），Chat 与未来的 pipeline 事件流共用。
3. 顶栏加全局「进行中」指示器（running run 数 / 待审 gate 数），点击跳 FeatureDetail——gate 是组织协作动作，必须有跨页面可见性。

```
┌─ FeatureDetail · Workflow 运行 ────────────────────────────────┐
│ Run #12 ▾   ● 运行中 · 已 3m12s          ⟳ 自动刷新: 开(5s)   │
│ ┌──────────────────────────────────────────────────────────┐ │
│ │ ✓ b1_parse      done     2.1s  [输出 ▾]                  │ │
│ │ ⏳ b2_gate  等待审批 ────────────────── 已等待 1m08s 👀3人 │ │
│ │    [通过]  [驳回▾→选目标步]  [分叉]      ← gate 高亮吸顶  │ │
│ │ ○ b3_explore   pending                                    │ │
│ ├──────────────────────────────────────────────────────────┤ │
│ │ ▶ 事件流 (live)                                    自动滚动│ │
│ │ 14:02:11  b1_parse  spec 生成 1.2KB                      │ │
│ │ 14:02:13  b1_parse  需求条目 5 条入库                    │ │
│ │ 14:02:14  b2_gate  → 通知: 开发组/张三 (webhook+站内)     │ │
│ └──────────────────────────────────────────────────────────┘ │
└────────────────────────────────────────────────────────────────┘
```

## P0-3 危险操作保护缺失 + 确认机制本身有并发 bug

**问题**（错误预防原则：不可逆操作必须二次确认或可撤销）：
1. **发布单归档无确认**：`FeatureDetail.vue:140`（`archiveRelease` 按钮）→ 391-394 行直接 POST，无 confirm、无 catch；`Releases.vue:51-54` 同样。归档是发布流程的状态锁。
2. **重发 Webhook 无确认**：`Releases.vue:56-59`——会触发外部 CI 动作。
3. **状态推进不可逆且无确认**：`FeatureDetail.vue:15-19,378-384`，`nextStates` 只列后续状态（单向），误点「推进」无回退手段也无确认。
4. **confirmDialog 全局单例，并发即坏**：`web/src/ui/feedback.ts:22-42`，`confirmState` 是模块级单例——两个 confirm 同时挂起时后者覆盖前者的 `resolve`，第一个 Promise 永不 settle（调用方 `await` 永久阻塞，视为「取消」都不会发生）。`promptState`（44-68 行）同构问题。
5. **多处 async 无 catch**：`FeatureDetail.vue:386-389`（saveCaseResult）、391-394、441-450（saveRepos）、487-492（saveRelease）、`TestCases.vue:63-65`、`Releases.vue:51-58`、`Repos.vue:224-228`（del 无 catch）——失败除了拦截器 toast 外无状态恢复，且属 unhandled rejection。

**建议**：
1. 归档/重发/状态推进加 `confirmDialog`，文案说明后果（「归档后发布单锁定，不可再编辑」）。
2. 状态推进改「选择 → 显示预览（draft → specified，不可回退）→ 确认」两步。
3. `feedback.ts` 改为队列或多实例：`confirmDialog` 返回前若已有挂起确认，排队或直接 reject 旧的；最小修法是单例内先 `settleConfirm(false)` 旧 Promise 再开新的。
4. 统一 catch 模板：`catch (e) { toast(errMsg(e), 'error') }`，配合 P0-1 的 `useAsyncPage` 一并解决。

## P0-4 「上传 PRD 开工」三连请求无事务性，失败留孤儿数据、重试建重复

**问题**：核心入口流程「上传 PRD 即开工」由三个串行请求组成（建 feature → 传 PRD → 启动 run），中途失败时：已创建的 feature 残留；toast 只报最后一步的错误，用户不知道 feature 已建；重试整个流程会再建一个重复 feature。

**证据**：`web/src/views/Features.vue:141-167`（`kickoffStart`：`POST /features` → `POST /features/:id/prd` → `POST /features/:id/runs`，任一步 throw 后前面成果不回滚也不提示）。`FeatureDetail.vue:397-412` 的单独 PRD 上传有同样的断裂（失败后 feature 已存在但无 spec，用户难以分辨）。

**建议**：
- 前端止血（立即可做）：失败 toast 分段提示——第一步成功后记住 `feat.id`，后续失败提示「功能已创建（#12），PRD 解析失败：{原因}，[去补传]」，并提供跳转；重试时检测已有同名 draft feature 询问复用。
- 后端根治（建议转后端 issue）：合并为单一 `POST /features/kickoff` 幂等端点（或 saga 补偿）。
- 中间态视觉：三步进度条（创建功能 → 解析 PRD → 启动 workflow），每步完成打勾，失败标红停在原步——这同时是「长任务进度」的 UI 雏形（见 P1-6）。

## P0-5 列表全量拉取、无分页；审计日志无分页无筛选必先崩

**问题**：除 APIs.vue 的搜索接口外，所有列表一次性 `GET` 全量并整表渲染。审计日志、测试用例、Redis Key、发布记录都是只增不减的数据，数据量到几千行时首屏与交互都会明显劣化。后端 Knot 侧已支持 `page/pageSize`（`APIs.vue:341` 调用时传 `pageSize:100`，注释注明上限 100），主 API 未跟进。

**证据**：
- `web/src/views/Audit.vue`（全文 30 行）：`GET /audit` 全量、无分页、无搜索、无空态、无 loading——五个维度全缺，且它是审计场景（合规刚需：按人/按动作/按时间筛选）。
- `Repos.vue:189-193`、`Features.vue:108-117`、`TestCases.vue:54-56`、`RedisKeys.vue:70-74`、`Releases.vue:46-48`、`Sprints.vue:83-89`、`Templates.vue:81-83` 同为全量。
- UI 级搜索框全站仅 1 处（`APIs.vue:51`）；`Probes.vue:59`、`Org.vue:120` 的 filter 命中是脚本内部逻辑，非用户搜索框。

**建议**：
1. 审计页最优先：加时间范围 + 操作人 + 动作类型筛选与 keyset 分页（后端 `GET /audit` 需加参数——转后端 issue）。
2. 通用列表封装 `DataTable` 组件（行为契约：props `columns/rows/total/page/pageSize/loading`，事件 `page-change/search`），先落在 Audit/TestCases/Releases 三页。
3. 服务端搜索模式直接照抄 `APIs.vue:322-354`（300ms 防抖 + searchSeq 竞态守卫）——这是站内已验证的正确实现，抽象成 `useDebouncedSearch` 复用。

---

# P1 —— 结构性缺陷，影响可发现性与效率

## P1-1 agent 执行层（pipeline/事件/插件）零 API 零界面，现有 UI 无任何预留

> **勘误（2026-11-11）**：本节结论已失效。后端 E 层路由已挂载（`internal/server/agent.go` 的 `mountAgentRoutes`：流水线 CRUD/动作/日志/diff/审核 + 插件市场），前端已落地 `web/src/views/Pipelines.vue`、`PipelinesNew.vue`、`PipelineDetail.vue`、`settings/Plugins.vue` 四个视图（含四阶段进度、日志流、变更 diff、人工审核、暂停/恢复/终止）。P1-1 据此**重定义为「agent 视图接入新基座的一致性改造」**：四态契约（useAsyncPage/PageSkeleton/ErrorState/NotFoundState）、usePolling、labels.ts 状态收敛、feedback.ts、daisyUI 4 残留写法清理。规格见 `docs/specs/2026-11-11-uiux-p1p2-design.md` §E。

**问题**：`internal/store/agent.go` 已备好 pipeline 状态机、事件流、插件注册表、worktree diff/push（见开头修正 2），但 server.go 无一条 agent 路由，前端无一行相关代码。将来落地时需要：任务列表页、任务详情（事件流/日志/diff/审批）、插件管理页、Dashboard 汇总卡。现有基础完全空白：无日志组件（只有 `<pre>`）、无 diff 组件、无 SSE 复用层（P0-2）、无虚拟滚动。

**证据**：`internal/store/agent.go:40-343`（能力清单）；`internal/server/server.go` 路由表 0 条 agent/pipeline/plugin；`web/src` 无 agent 相关文件；唯一 diff 能力是 `Databases.vue:54-66` 的 JSON pretty 打印（非结构化 diff）；`FeatureDetail.vue:59` 节点输出为原始 JSON pre。

**建议**：
1. 信息架构预留：侧栏「功能(Feature)」与「发布记录」之间预留「任务（Agent Runs）」一级入口；设置页预留「插件」分区（对应 PluginRegistry CRUD）。设计态先出，接口随后接。
2. 组件预留（框架无关行为契约）：
   - `<EventLog :events auto-scroll virtualized>`：时间戳 + 通道（stdout/llm/tool）着色 + 过滤器；数据源即 `ListEventsAfter` 的 seq 拉取模式。
   - `<DiffView :numstat :patches>`：先做 numstat 汇总行（`worktree.go:85` 已返回 FileStat），点击展开单文件 patch；无需引入重型库。
   - `<RunStatusBadge :status>` 统一 running/waiting_review/failed/done 语义色（与 workflow 节点复用）。
3. Dashboard 预留四张卡（running / waitingReview / failedToday / doneToday），数据源 `PipelineSummaries()`——后端函数签名就是按卡片设计的。

```
┌─ 任务 (Agent Runs) ──────────────────────────────────────────┐
│ [全部 24] [运行中 3] [待评审 1] [今日失败 1] [今日完成 12]    │
│ ┌──────────────────────────────────────────────────────────┐ │
│ │ #48  feat:余额查询  ▶运行中 stage=codegen  ♥ 12s 前      │ │
│ │ #47  feat:对账单    ⏸待评审 diff +212/-34  [批准][驳回]  │ │
│ │ #46  feat:登录      ✗失败 today   [日志▾] [重跑]         │ │
│ └──────────────────────────────────────────────────────────┘ │
└─ 点行 → 详情: 元信息 | 事件流(live) | Diff(numstat→patch) | 评审 ─┘
```

## P1-2 repo↔分组 挂靠双入口割裂，概念域归属不清

**问题**：「API 分组」在主菜单「API 接口」页管理（Knot 域），而「分组挂靠 repo」主入口在 设置→服务与代码库（Repos 域）。同一份关联数据有两个编辑入口（`Repos.vue:95-118` modal 与 `APIs.vue:219-245` 建组/改名 modal），能力不对称（APIs 侧改名时联动回写、孤儿警示在两边各有一份：`APIs.vue:36` 「未挂靠」徽标 / `Repos.vue:105-110` 孤儿列表），用户难以建立稳定心智模型：挂靠到底是「分组的事」还是「repo 的事」？

**证据**：`web/src/views/Repos.vue:26`（行内「分组挂靠」按钮）、`APIs.vue:227-237`（建组 modal 内挂 repo 多选）、`APIs.vue:36`、`Repos.vue:105-110`；两处各自实现「对差集逐个 PUT 全量回写」的容错逻辑（`APIs.vue:398-427` 注释详尽，说明作者已意识到复杂度）。

**建议**：选定单一「事实视角」：分组是 API 域的一等公民，挂靠是分组的属性 → 主入口收敛到 APIs 页（分组详情/侧栏项上直接管理挂靠），Repos 页保留只读徽标 + 「去分组设置」跳转。两份对称差回写逻辑合并为一个 `useGroupAttach()` composable。孤儿警示只保留一处（建议 APIs 侧栏底部汇总）。

## P1-3 spec/plan 有版本机制但无 diff 视图；schema diff 无结构化展示

**问题**：spec 支持多版本与冻结（`FeatureDetail.vue:101-103` 版本下拉 + 冻结徽标），但只能切换查看全文，无版本对比——而「v2 相对 v1 改了什么」恰是评审的核心动作。数据库 schema diff（`Databases.vue:54-66`）同样只 pretty-print JSON，无增/删/改着色。

**证据**：`FeatureDetail.vue:101-103,113`（版本切换仅替换 `specView`）；`Databases.vue:58-62`。

**建议**：spec 版本下拉边加「对比」模式：选 vA/vB，行级 diff（新增绿/删除红/变更黄，或 unified 视图）；纯前端可实现（文本 diff），无需后端改动。DB diff 按 `added/removed/changed` 分组渲染并着色。这也是 P1-1 DiffView 组件的第一落地场景。

## P1-4 表单校验普遍缺失：无必填标识、无字段级错误、无提交防护

**问题**：
- 必填无标识、可空提交：`Repos.vue:47-49`（名称/地址空可提交）、`Templates.vue`、`TestCases.vue`、`RedisKeys.vue`、`Sprints.vue:57-58`、`Databases.vue`、`Projects.vue` 的 modal 均无 required 约束。`TestCases.vue:52` 更有硬编码 `feature_id: 1`——用例默认挂到 1 号 feature，这是 bug 级默认值。
- 校验错误只 toast 不定位：`APIs.vue:432,489-490`（「名称必填」）是站内最好实践，但错误不标红具体字段。
- 保存按钮 loading/disabled 覆盖不全：`Repos.vue:58`、`Templates.vue:53`、`TestCases.vue:37`、`Sprints.vue:63`、`Databases.vue:48` 的保存按钮无 loading 态，可双击重复提交。

**建议**：统一表单契约：字段级 `required` 星标 + 提交时标红 + `aria-invalid`；保存按钮统一 `:disabled="saving"`；`TestCases` 的 feature_id 改为必选下拉（来自 features 列表）。JSON Schema 输入框（`APIs.vue:134,138`）升级为带行号与括号高亮的最小编辑器（textarea + 等宽字体 + 失焦校验亦可，先保证错误定位到字段）。

## P1-5 术语与文案混乱：同一概念多名、状态值中英文两副面孔

**问题**：
- Sprint：菜单「周期」（`Layout.vue:56`）/ 弹窗「新建迭代」（`Sprints.vue:47`）/ 列头「迭代」（`Features.vue:11`）/ API `sprint_id`。
- Repo：按钮「接入代码库」（`Repos.vue:4`）/ 设置分区「服务与代码库」（`Settings.vue:27`）/ 需求侧叫「挂靠服务」（`FeatureDetail.vue:74,84`）。
- Feature 状态：列表 badge 直接显示英文 `draft/specified`（`Features.vue:18`、`FeatureDetail.vue:7`），Dashboard 却有中文映射 `stateName`（`Dashboard.vue:93-97`）——同一状态两个名字，新手无法对应「已出 spec」= specified。
- 设置分区「组织与权限」（Org：用户+RBAC）vs「组织结构」（Projects：项目）——两个「组织×」命名几乎不可区分（`Settings.vue:31-32`）。

**建议**：出一份 10 行术语表（Sprint=迭代、Repo=代码库、Gate=审批点、状态中文映射全站唯一），状态 badge 统一走 `stateName` 映射（抽到 `web/src/ui/labels.ts`）；设置分区改名「人员与权限」「项目」。

## P1-6 长任务（感知索引/PRD 解析/探测）无进度反馈

**问题**：「感知索引」可能扫描整个代码库（秒级到分钟级），但按钮无 loading、无进度、无取消；同步 await 期间用户零反馈，且可重复点击。PRD 解析、重新探测同。

**证据**：`Repos.vue:204-210`（scan 同步 await，完成后才 toast）；`Probes.vue:68-74`（refresh 有 loading 态，是正面样本）；`Features.vue:141-167`（kickoff 的 kicking 态覆盖了按钮但无步骤进度）。

**建议**：统一长任务模式：按钮 loading + 行内进度行（「已扫描 1,204 文件…」如后端可流式；否则至少 indeterminate 进度条 + 耗时计数）；扫描期间该行按钮禁用防重入。与 P0-4 的三步进度条共用「任务步骤条」组件。

## P1-7 跨页跳转用旧路径且丢失目标上下文

**问题**：影响面/引用跳转（`FeatureDetail.vue:503-511`、`Chat.vue:154-176`）把 repo→`/repos`、database→`/databases` 等旧路径，依赖 `router.ts:34-40` 的 redirect 兜底（多一跳），且只到列表页不到具体条目（api 有 id 却丢弃）；`/repos` 现在 redirect 到设置页，跳转后上下文突变为「设置」心智。

**建议**：jump 目标统一用新路径；带上查询参数定位（`/settings/repos?focus=12`），列表页支持高亮/滚动到目标行（这也是 P0-5 DataTable 的能力之一）。

---

# P2 —— 打磨项

## P2-1 无障碍：全站 0 个 aria 属性，modal 无 Esc/focus trap，行级点击无键盘路径

**证据**：全 `.vue` 文件扫描 `aria-|role=` 命中 0；modal 用 `:open` 属性渲染（如 `Repos.vue:37`），未用 `showModal()`，Esc 不关闭、焦点不困在弹窗；`Features.vue:14` 整行 `@click` 导航无 `tabindex`/Enter 支持。
**建议**：modal 封装 `<AppModal>`（Esc 关闭 + 初始聚焦 + 焦点返回 + `aria-modal`）；可点行加 `tabindex=0` + `@keydown.enter`；状态 badge 补 `aria-label`（不依赖颜色，TestCases.vue:16-17 按钮带文字是正面样本）。

## P2-2 菜单无 RBAC 过滤，越权点击才 403

**证据**：`Layout.vue:50-60` 菜单硬编码 9 项；后端有 `/matrix`（server.go:212-213）与 `auth.groups`（Layout.vue:21-28 已有组切换）。
**建议**：`/auth/me` 返回可访问 action 列表，菜单按权限隐藏/置灰（置灰+tooltip「需要 XX 权限」优于隐藏，保持可发现性）。

## P2-3 toast 机制过于朴素

**证据**：`feedback.ts:13-20` 固定 3500ms，error 与 info 同寿命、无操作按钮、无堆叠上限。错误场景（需要重试/查看）与成功场景（可以短）不区分。
**建议**：error toast 8s + 「重试」动作插槽；成功 2.5s；同文本去重合并；`role="status"`/`aria-live="polite"`。

## P2-4 顶栏「LLM 已接入/未配置」badge 对普通用户是噪音

**证据**：`Layout.vue:18-20`，全角色可见，但配置入口在设置页且可能无权限。
**建议**：仅 admin/可配置者显示，或降级为设置页内状态；普通用户视角改成其关心的「当前组」上下文。

## P2-5 日期输入用纯文本框

**证据**：`Projects.vue:39-40`、`Sprints.vue:57-58`（start_date/end_date 为 text input，placeholder 提示格式）。
**建议**：`type="date"`；表格内日期统一 `YYYY-MM-DD` 格式化函数。

## P2-6 空态质量参差

**证据**：好样本 `APIs.vue:4-8`（解释 + 主 CTA）、`Repos.vue:83`（KB 空态有指引）；差样本 `Features.vue:22`（裸「暂无数据」）、Audit/Templates/RedisKeys/TestCases/Releases/Probes/Databases 无空态行（空数组时表格只剩表头）。
**建议**：空态统一「一句原因 + 一个动作」（「还没有测试用例——从功能详情页生成，或 [新建用例]」），随 DataTable 组件一并落地。

## P2-7 Chat 细节

**证据**：`Chat.vue:84-87`（新会话只是本地清空，列表不出现新会话直到首条消息）；`Chat.vue:88-92`（openSession 无 loading/error）；历史消息丢失 citations（91 行 map 丢弃字段）；SSE 无重连（P0-2 的 sse.ts 一并解决）。
**建议**：新会话即调 `POST /chat/sessions` 建空会话；openSession 加 loading 骨架；历史消息展示已存的 citations（若后端返回）。

## P2-8 表格交互密度

**证据**：`Repos.vue:24-31` 行内 6 个文字按钮（感知索引/分组挂靠/文件/KB/编辑/删除），窄屏溢出、误点率高；操作命名长短不一（「删」vs「删除」，`APIs.vue:41` vs `Repos.vue:30`）。
**建议**：收敛为 2 个常驻（编辑、更多▾），其余入下拉；危险项（删除）在下拉中分隔并红字；移动端 ≥44px 触控目标。全站操作动词统一（删除/编辑/复制/重命名）。

---

## 修复优先级路线图（建议）

| 批次 | 内容 | 覆盖 |
|---|---|---|
| 第 1 批（本周） | P0-1 三态契约 + `useAsyncPage`；P0-3 confirm 补齐与单例修复；P0-4 kickoff 分段提示 | 纯前端，无后端依赖 |
| 第 2 批 | P0-2 run 轮询（先轮询后 SSE）；P0-5 DataTable + Audit 筛选分页（audit 需后端加参数）；P1-4 表单契约 | 少量后端配合 |
| 第 3 批 | P1-2 挂靠入口收敛；P1-5 术语表 + labels.ts；P1-6 长任务模式；P1-7 跳转修正 | 纯前端 |
| 第 4 批（随 agent API 落地） | P1-1 任务/事件流/DiffView/插件页；P1-3 spec diff；Dashboard 汇总卡 | 与后端 agent 路由同步设计 |

## 审查覆盖声明

- 通读：`web/src` 全部 22 个 `.vue` + `feedback.ts`/`http.ts`/`router.ts`/`stores/auth.ts`（auth.ts 41 行未逐行引用，无发现级问题）。
- 后端交叉：`internal/server/server.go` 路由全表、`internal/store/agent.go` 签名全表、`internal/agent/*` 签名、`internal/knotapi/migrate.go`（repo_groups 回填，ADR 0003）。
- 未做：真实浏览器渲染验证（对比度实测、DaisyUI 主题下的视觉还原）、后端 handler 行为核验（仅以路由与前端调用对齐为准）。
