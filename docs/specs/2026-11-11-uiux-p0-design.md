# P0 修复设计规格 — Sentia 前端

- 日期：2026-11-11
- 来源：`docs/reports/uiux-review.md`（P0×5）
- 读者：前端工程师（照此实施，无需再做设计决策）
- 技术边界：Vue 3.5 + TypeScript + Tailwind CSS 4 + daisyUI 5 + axios + Pinia。**不引入任何新依赖**，全部基于现有组件体系。
- 状态：待评审 → 待实施

---

## 1. 范围、约束与现有资产

### 1.1 现有可复用资产（本规格的地基）

| 资产 | 位置 | 说明 |
|---|---|---|
| `_silent` 请求标记 | `web/src/api/http.ts:7-11` | 拦截器已支持：`_silent: true` 的请求失败不弹 toast。**注释明确写着「为高频轮询预留」**，P0-2 直接使用 |
| `errMsg(e)` | `web/src/api/http.ts:35-37` | 统一错误文案提取，所有 inline error 复用 |
| toast / confirm / prompt | `web/src/ui/feedback.ts` + `web/src/ui/FeedbackHost.vue` | 全局反馈体系，挂在应用根。本规格改造其内部，**对外 API 保持兼容** |
| 服务端搜索模式 | `web/src/views/APIs.vue`（300ms 防抖 + `searchSeq` 竞态守卫 + `pageSize` 上限提示） | 全站唯一正确实现，抽成 composable 复用 |
| daisyUI 已在用类 | `card / table table-zebra / badge / btn / dialog.modal / toast / alert / fieldset / input / select / steps / menu / join / loading loading-spinner / skeleton`（skeleton 未用过但 daisyUI 5 自带） | 全部规格只允许使用这批类 |
| 按钮次态正面样本 | `Repos.vue` scan、`Features.vue` kicking（`ref` 控制） | 沿用此模式 |

### 1.2 全局实现约定（对齐 daisyUI 5）

1. **按钮 loading 写法**：一律 `<button class="btn" :disabled="busy"><span v-if="busy" class="loading loading-spinner loading-sm"></span>文案</button>`。现存 `Features.vue` 的 `:class="{ loading: kicking }"` 是 daisyUI 4 残留写法，**v5 下无效果**，本次涉及处顺手替换。【已验证惯例】daisyUI 5 移除了 `.btn.loading` 修饰符，loading 是独立 `<span class="loading">` 组件。
2. **骨架屏 vs spinner**：页面级首载（预期 >1s）用 `skeleton`；按钮内/单行操作（<1s）用 `loading-spinner`。【已验证惯例】NNG response-time limits：>1s 等待用骨架占位，避免布局跳变。
3. **toast vs inline error**：toast 只用于「操作结果反馈」（成功/失败的一次性播报）；**页面数据加载失败一律 inline ErrorState + 重试按钮**，不再依赖 3.5s 后消失的 toast。
4. **错误文案模板**：`{errMsg(e)}` + 一句自然语言指引，禁止出现 HTTP 状态码/错误码原文裸奔。
5. **间距/圆角/阴影**：沿用现状（`card shadow-sm`、`gap-3/gap-4`、8px 基数），本规格不新增 design token，不改变视觉风格——这是行为修复，不是视觉改版。

---

## 2. 共享基座（第 0 步实施，所有 P0 的依赖）

> 以下 6 项先落地，之后各 P0 均只引用不重复定义。

### 2.1 `useAsyncPage` — 页面三态契约

**文件**：`web/src/ui/useAsyncPage.ts`（新建）

```ts
interface UseAsyncPage<T> {
  data: Ref<T | null>       // null = 尚未成功加载过
  loading: Ref<boolean>     // 首次加载中（骨架屏判定）
  error: Ref<any | null>    // 非 404 的加载失败
  notFound: Ref<boolean>    // fetcher 抛出且 response.status === 404
  reload: () => Promise<void> // 手动重拉（重试按钮/操作后刷新共用）
}
function useAsyncPage<T>(fetcher: () => Promise<T>, opts?: {
  immediate?: boolean        // 默认 true，onMounted 自动执行
  watchDeps?: () => unknown  // 返回值变化时自动 reload（路由参数用）
}): UseAsyncPage<T>
```

**行为契约**：

| 规则 | 说明 |
|---|---|
| 竞态守卫 | 内部维护递增 seq；`reload` 时旧请求的响应（无论成败）一律丢弃 |
| 404 判定 | `e?.response?.status === 404` → `notFound=true, error=null`；其余 → `error=e` |
| loading 语义 | 仅「没有旧数据可显示」时为 true；已有数据时的静默刷新（reload）不回到骨架态 |
| 错误不 toast | 页面级 fetch 失败由 ErrorState 呈现，fetcher 内的请求**须传 `_silent: true`**，避免拦截器 toast 与 inline error 双重播报（操作类请求不 silent） |
| 卸载安全 | 组件卸载后 resolve 的 promise 不再写状态 |

### 2.2 页面状态组件（3 个轻组件）

**文件**：`web/src/ui/PageStates.vue`（新建，一个文件三个具名导出组件或单文件三组件均可，建议拆三个 SFC）

| 组件 | Props | Slots | 渲染（daisyUI） |
|---|---|---|---|
| `PageSkeleton.vue` | `variant: 'cards' \| 'table' \| 'detail'`，`count?: number`（默认 cards=8 / table=6 行） | — | cards：复刻 Dashboard 的 `grid grid-cols-2 md:grid-cols-4 xl:grid-cols-8`，每卡 `skeleton h-8 w-12` + `skeleton h-3 w-16`；table：`table` 结构每行 4-6 个 `skeleton h-4`；detail：标题行 `skeleton h-6 w-64` + 正文块 `skeleton h-32 w-full` |
| `ErrorState.vue` | `error: any`，`title?: string`（默认「加载失败」） | `#action`（默认渲染重试按钮） | 居中 `alert alert-error` + 主文案一行 + `errMsg(error)` 一行 + `[重试]`（`btn btn-sm btn-outline`） |
| `NotFoundState.vue` | `title: string`，`desc: string`，`backTo?: { text: string; to: string }` | — | 居中 `alert alert-warning`（图标用文字「⚠」+标题+描述+返回按钮 `btn btn-sm`） |

**无障碍**：三组件根节点分别标注 `role="status" aria-live="polite" aria-label="正在加载"` / `role="alert"` / `role="alert"`。

**页面接入模板**（所有视图统一，这是 P0-1 的核心契约）：

```text
<PageSkeleton v-if="loading" variant="..." />
<ErrorState  v-else-if="error" :error="error" @retry 重构为调用 reload />
<NotFoundState v-else-if="notFound" ... />
<template v-else> 原页面内容 </template>
```

### 2.3 `usePolling` — 可见性感知轮询

**文件**：`web/src/ui/usePolling.ts`（新建）

```ts
interface UsePolling {
  active: Ref<boolean>      // 是否处于轮询中（true = 定时器在跑）
  degraded: Ref<boolean>    // 连续失败 ≥3 次，UI 显示降级条
  start: () => void
  stop: () => void
  tick: () => Promise<void> // 立即执行一次（操作后手动刷新用，不清退避）
}
function usePolling(fn: () => Promise<void>, opts: {
  interval?: number         // 基准间隔 ms，默认 5000
  maxInterval?: number      // 退避上限，默认 30000
  backoffFactor?: number    // 默认 1.5
  failureThreshold?: number // 进入 degraded 前的连续失败次数，默认 3
  pauseWhenHidden?: boolean // 默认 true
}): UsePolling
```

**行为契约**：

| 规则 | 说明 |
|---|---|
| 退避 | 连续失败：`interval × 1.5ⁿ`，封顶 30s；任一次成功立即回基准 5s 并清除 degraded |
| 401 例外 | 拦截器已直接跳登录页，轮询自然停止（组件卸载清理），不计入退避 |
| 页面不可见 | `document.visibilitychange`：`hidden` → 停定时器；`visible` → 立即 `tick()` 一次再恢复定时器（覆盖浏览器对后台 tab 的 timer throttle） |
| 防重入 | fn 未返回时跳过本次触发（不并发堆叠） |
| 卸载清理 | `onUnmounted` 自动 stop |
| 静默 | fn 内的请求必须 `_silent: true` |

**SSE 预留（重要）**：后端将来暴露 `GET /api/runs/:id/events`（`internal/store/agent.go` 的 `ListEventsAfter(pipelineID, afterSeq, limit)` 已有 seq 递增模型）后，将 `usePolling(fn)` 替换为 `subscribe(url, { onEvent })`，**前提是本规格 P0-2 中所有「状态变化 → UI 反应」的逻辑都收敛到 `onNodeChanged` 回调里，不散落在轮询函数内**。同时预留 `web/src/api/sse.ts` 文件与签名（本期只建签名不迁移 Chat.vue，迁移列后续任务）：

```ts
// web/src/api/sse.ts（本期仅预留）
export function subscribe(url: string, opts: {
  onEvent: (ev: { event: string; data: any }) => void
  onOpen?: () => void
  onError?: (e: any) => void
}): { close: () => void }   // 指数退避重连：1s/2s/4s…封顶 30s，复用 P0-2 的降级条 UI
```

### 2.4 `feedback.ts` 队列化改造 — 修复 confirm/prompt 并发 bug

**文件**：`web/src/ui/feedback.ts` + `web/src/ui/FeedbackHost.vue`（改内部，**对外函数签名向后兼容**）

**现状 bug**：`confirmState` 是模块级单例，`confirmState.resolve` 被第二次调用覆盖 → 第一个 Promise 永不 settle，调用方 `await` 永久挂起（`feedback.ts:22-42`；`promptState` 同构，44-68 行）。

**改造方案：排队（而非 reject 旧的）**——用户极少有意同时确认两件事，后开的说明显式意图，不该被静默取消；排队保证两个 Promise 都会 settle。

```ts
interface ConfirmItem {
  id: number
  title: string
  text: string
  confirmText: string   // 默认「确定」
  cancelText: string    // 默认「取消」
  tone: 'primary' | 'danger'  // danger → 确认按钮 btn-error
  resolve: (v: boolean) => void
}
export const confirmQueue = reactive<ConfirmItem[]>([])
// 对外 API（兼容旧调用）：
confirmDialog(text: string, title?: string, opts?: {
  confirmText?: string; cancelText?: string; tone?: 'primary' | 'danger'
}): Promise<boolean>
// promptDialog 同构队列化：promptQueue: PromptItem[]
```

**状态机（ConfirmDialog 整体）**：

```
empty --confirmDialog()--> showing(item) --用户点确认/取消/Backdrop/Esc--> settling
settling --resolve(item, v)--> queue 有下一个 ? showing(next) : empty
```

**FeedbackHost.vue 改动**：渲染 `confirmQueue[0]`（其余排队不渲染）；确认按钮 `:class="item.tone==='danger' ? 'btn-error' : 'btn-primary'"`；新增键盘处理：dialog `:open` 模式下原生不拦截 Esc，需在根监听 `keydown.esc` → `settle(false)`；dialog 打开时焦点移到**取消按钮**（安全默认，危险操作不让回车误确认）；关闭后焦点还原到触发元素（`document.activeElement` 记录/恢复）。

**交互规格**：

| 元素 | 触发 | 状态变化 | 反馈 | 时长/曲线 |
|---|---|---|---|---|
| 确认弹窗打开 | `confirmDialog()` 入队且队列为空 | empty→showing | dialog 淡入（daisyUI modal 默认 transition） | ~200ms ease-out（daisyUI 自带） |
| 排队场景 | 已有弹窗时再次调用 | 新 item 追加，不显示 | 首个处理完后自动显示下一个 | 立即 |
| Esc / Backdrop | keydown / click | showing→settling→… | `resolve(false)`，焦点还原 | 立即 |
| 确认按钮 | click | settling | `resolve(true)`，若 `tone=danger` 按钮短暂 `btn-disabled` 防双击 | 立即 |

### 2.5 `useDebouncedSearch` — 搜索防抖 + 竞态守卫

**文件**：`web/src/ui/useDebouncedSearch.ts`（新建，逻辑抽自 `APIs.vue:322-354`）

```ts
function useDebouncedSearch(opts: {
  debounce?: number                 // 默认 300ms
  mode: 'local' | 'server'
  local?: { source: () => any[]; predicate: (row: any, kw: string) => boolean }
  server?: { fetcher: (kw: string) => Promise<any[]> }
}): {
  keyword: Ref<string>
  results: Ref<any[]>               // local 模式=过滤结果；server 模式=服务端返回
  searching: Ref<boolean>           // 防抖等待或请求中（输入框右侧 spinner）
  total: Ref<number>                // server 模式的总数（用于 truncated 提示）
}
```

规则：keyword 清空 → 立即清结果、不发请求；过期响应丢弃（内置 seq）；`server` 模式请求带 `_silent: true`（错误由列表自己的 ErrorState 或空结果提示承接）。

### 2.6 `DataTable.vue` + `PaginationBar.vue`

**文件**：`web/src/ui/DataTable.vue`、`web/src/ui/PaginationBar.vue`（新建）

`DataTable`（包裹现有 `card > table table-zebra` 结构，不改变任何现有表格的视觉）：

| Props | 类型 | 说明 |
|---|---|---|
| `rows` | `any[]` | 当页数据 |
| `loading` / `error` / `notFound` | 同 useAsyncPage | 表格级三态（首载骨架用 `variant="table"` 的 PageSkeleton；行数 <8 时骨架行数跟随列数视觉） |
| `emptyText` | `string` | 空态文案，默认「暂无数据」 |
| `searchable` | `boolean \| { placeholder: string; predicate }` | 为 true 时内部用 `useDebouncedSearch(local)`，表头上方渲染 `join` 搜索框 |
| `paginated` | `boolean` | 默认 true |
| `pageSize` | `number` | 默认 20 |
| `page` | `number` | 受控当前页（v-model:page） |

| Slots | `#columns`（thead）、`#row="{ row }`（tbody 每行）、`#empty`（自定义空态）、`#toolbar`（搜索行右侧扩展位，放「新建」等按钮） |
|---|---|

| Events | `update:page` |
|---|---|

`PaginationBar`（daisyUI `join`，桌面优先）：

- 渲染：`join` 内 `btn btn-sm`：上一页 / 页码（当前页 `btn-primary` + `aria-current="page"`，超过 7 页折叠为 `1 … 4 [5] 6 … 20`）/ 下一页；右侧固定文案「第 {x}–{y} 条 / 共 {total} 条」+ pageSize 切换 `select select-xs`（20/50）。
- 边界：`total===0` 时整个分页条不渲染；仅一页时只渲染文案不渲染按钮。
- 事件：`prev / next / page(n) / size-change`。

**分页 vs 虚拟滚动的取舍**（结论：分页）：审计/用例/发布记录是「查找型」场景，用户需要筛选、跳页与稳定的行位置（点「查看」回来还在原页）；虚拟滚动适合「连续浏览型」（日志尾巴），且 daisyUI 无虚拟列表、自写复杂度高。数据量当前千行级，客户端分页已消除整表渲染的交互劣化。【行业趋势】管理后台表格默认 offset/cursor 分页（Ant Design Table、TanStack Table 生态）。

---

## 3. P0-1 全站 loading / error / notFound 三态契约

### 3.1 目标

任何页面任何时刻处于且仅处于：**骨架（loading）/ 错误（error，可重试）/ 不存在（notFound，可返回）/ 内容（含空态）** 四态之一。消灭「全 0 卡片」「白屏」「错误只剩 3.5s toast」。

### 3.2 交互流程（以三个典型页为例，其余同构）

**Dashboard（仪表盘）**
1. 用户进入 `/` → 立即渲染 `PageSkeleton variant="cards" count=8`（占位统计卡区）+ 下方两张 `variant="cards" count=3` 骨架（资源卡/过程指标卡）。onboarding 引导卡在 onboarding 数据返回前不渲染。
2. 两个请求（`/stats/dashboard`、`/onboarding`）任一失败 → 骨架替换为 `ErrorState`，主文案「仪表盘加载失败」，附 `errMsg`，[重试] 按钮 → `reload()`。
3. 成功 → 渲染现有内容。统计卡数值不再出现「加载中被误读为 0」。
4. 恢复路径：重试成功 → 正常渲染；重试再失败 → 维持 ErrorState（可无限重试，无次数限制）。

**FeatureDetail（功能详情）**
1. 进入 `/features/:id` → `PageSkeleton variant="detail"`（标题行 + 操作行 + Workflow 卡骨架）。
2. `GET /features/:id` 返回 404（无效 ID/已删除）→ `NotFoundState`：标题「找不到该功能」，描述「该功能可能已被删除，或链接不正确。」，按钮 [返回功能列表] → `/features`。
3. 其他失败 → `ErrorState` 标题「功能详情加载失败」+ [重试] + 次按钮 [返回功能列表]。
4. 详情主请求成功但从属请求（runs/requirements/artifacts/specs）失败 → 整页 ErrorState（Promise.all 语义不变，一次重试全部重拉，实现最简且一致）。
5. 路由内参数变化（`/features/1` → `/features/2`）→ `watchDeps: () => route.params.id` 自动回到骨架态重新加载。

**列表页（Audit / TestCases / Releases / Repos / Sprints / Templates / RedisKeys / Features / 设置各页）**
1. 进入 → `PageSkeleton variant="table"`（列数与各表一致）。
2. 失败 → 表格区域替换 `ErrorState` + [重试]；页头按钮（新建等）**不禁用**（失败的是读取，不阻塞创建）。
3. 成功 0 行 → 现有空态文案保留（「暂无数据」及各页自定义空态）。

### 3.3 模式选型

| 决策点 | 选择 | 理由 |
|---|---|---|
| 骨架 vs spinner | 骨架（页面级首载） | Dashboard 多卡片布局跳变代价大；NNG >1s 用骨架 |
| toast vs inline error | inline ErrorState + 重试 | toast 3.5s 消失后无处重试，页面停留在假数据；inline 是页面数据错误的唯一正确容器 |
| 404 与通用错误是否区分 | 区分，独立 NotFoundState | 无效 ID 的「恢复动作」是返回列表而非重试；重试一个必然再 404 的请求是欺骗用户 |
| 部分失败 vs 整页失败 | 整页（Promise.all 保持） | 现有页面数据强耦合（runs 驱动按钮禁用态）；部分态的复杂度不值得，后续如需拆分由 P1 决定 |

### 3.4 文案（全量）

| 场景 | 文案 |
|---|---|
| 骨架 aria | 「正在加载，请稍候」 |
| Dashboard 错误标题 | 「仪表盘加载失败」 |
| FeatureDetail 错误标题 | 「功能详情加载失败」 |
| 通用错误正文 | 「{errMsg(e)}。请检查网络连接后重试。」 |
| 通用重试按钮 | 「重试」 |
| FeatureDetail 404 标题 | 「找不到该功能」 |
| FeatureDetail 404 描述 | 「该功能可能已被删除，或链接不正确。」 |
| 404 返回按钮 | 「返回功能列表」 |
| 列表页错误标题 | 「列表加载失败」 |

### 3.5 改动清单（逐文件）

| 文件 | 改动 |
|---|---|
| `Dashboard.vue` | `onMounted` 裸 await → `useAsyncPage`；模板套四态；删除「0 值误读」路径 |
| `FeatureDetail.vue:3` | `v-if="feature"` 补 `v-else-if/else` 三分支；`load()`(314-336) 接 `useAsyncPage(watchDeps: route.params.id)` |
| `Repos.vue:189-193`、`APIs.vue:362-371`、`Audit.vue:25-28`、`TestCases.vue:54-56`、`RedisKeys.vue:70-74`、`Releases.vue:46-48`、`Templates.vue:81-83`、`Sprints.vue:83-89` | 同模式：`useAsyncPage` + 三态模板（Audit/TestCases/Releases 同时接 DataTable，见 P0-5） |
| `Chat.vue`（openSession）、`Features.vue`（load） | 已有部分 loading 的页补齐 error 分支 |

### 3.6 验收标准（DoD）

- [ ] 断网状态下访问任意页面：看到 ErrorState + 重试；恢复网络点重试回到内容；全程不出现 unhandled rejection（console 无红色报错）
- [ ] 访问 `/features/999999`：看到 NotFoundState，一键返回列表
- [ ] Dashboard 慢接口（DevTools throttle）下：骨架出现，任何时刻不出现「功能总数 0」假数据
- [ ] 两个 confirm 弹窗排队场景（见 P0-3）不再出现按钮永久无响应

---

## 4. P0-2 Workflow 运行自动刷新（前端轮询方案）

> **后端约束（已确认）**：gate 到达 `waiting_gate` 时后端只写审计 + 推外部 CI webhook（`internal/server/server.go:81-110`）；无通用 SSE 端点，唯一 SSE 在 `POST /chat`。因此本期**只做前端轮询**，SSE 切换通过回调契约预留（§2.3）。

### 4.1 目标

run 启动后，FeatureDetail 无需手动刷新浏览器即可看到节点推进；gate 就绪时用户在页面内得到明确信号。

### 4.2 交互流程

**启动**：用户点 [启动 Workflow]（或 kickoff 第三步完成）→ `startRun` 成功后调 `polling.start()`（而非现在的裸 `load()`）→ toast「workflow 已启动」。

**轮询中（用户停留页面）**：
1. 每 5s 请求 `GET /features/{fid}/runs`（轻）+ 当前选中 run 的 `GET /runs/{activeRunId}/nodes`，均 `_silent: true`。
2. 前端 diff 本次与上次节点 `status`：某节点 `pending/running → done` → toast success；`→ failed/rejected` → toast error；`→ waiting_gate` → toast warning（gate 就绪信号）。
3. run 整体状态进入终态（`done/failed/rejected`）→ stop 轮询 + 终态 toast + 一次完整 `reload()`（刷新 artifacts/releases 等从属数据）。
4. runs 列表出现**新的活跃 run**（他人分叉/重跑）→ 也纳入轮询活性判断。

**轮询条件**：`runs.some(r => ['running','waiting_gate'].includes(r.status))` 为真 → start；为假 → stop。启动按钮的 disabled 逻辑（`FeatureDetail.vue:13`）不变，但因状态实时，其语义恢复正确。

**页面不可见**：`document.hidden` → 定时器暂停（`usePolling` 内置）；回到可见 → 立即 tick 一次 + 恢复 5s。用户切走再切回，最多漏看 5s 内的变化，回来立即补齐。

**网络抖动**：连续失败 3 次 → Workflow 卡片头部出现降级条（`alert alert-warning` 文案见 4.4），轮询继续但间隔退避（5→7.5→11.25…封顶 30s）；恢复成功 → 降级条消失、回 5s。

**用户操作与轮询的竞态**：用户点 [通过]/[驳回]/[重跑] 等 → 操作成功回调里调 `polling.tick()` 立即拉一次（不等下个周期），消除「操作后最多 5s 才变」的迟滞感。

**gate 就绪的跨页面可见性（本期最小方案）**：轮询发现 `waiting_gate` 时：
- toast warning（页面内）；
- `document.title` 加前缀 `[待审批] `（恢复时移除）——用户切到别的 tab 也能看到浏览器标签标题变化；
- 浏览器 `Notification API`（原生，无依赖）：仅当 `document.hidden === true` 且用户曾授权，发送系统通知「Run #12 等待审批：b2_gate {title}」，点击通知聚焦本 tab。授权入口放在第一次出现 waiting_gate 时的一次性询问（拒绝不再问）。
- 顶栏全局「进行中」指示器**本期不做**：无「全部活跃 run」汇总端点，逐 feature 轮询不可接受；列人 §10 后端协同，端点就绪后加顶栏 badge。

### 4.3 模式选型与参数

| 参数 | 值 | 理由 |
|---|---|---|
| 轮询间隔 | 5s 基准 | workflow 节点执行为秒~分钟级，5s 的信息时延用户无感；两个 GET 均轻查询 |
| 退避 | ×1.5，封顶 30s | 失败通常为网络/服务重启，指数回暖避免雪崩 |
| 暂停 | visibilitychange | 后台 tab 定时器本就被浏览器 throttle 至 ≥1min，主动暂停更可控且省请求 |
| 请求 | `_silent: true` | `http.ts` 已预留该标记（注释原文「高频轮询请求标记」）；失败由降级条呈现，避免 toast 轰炸 |
| 变更通知 | diff 后 toast | 全量 reload 简单但会闪；diff 只播报增量，节点列表原地更新 |
| SSE 切换预留 | 状态反应收敛到 `onNodeChanged(prev, next)` 单一回调 | 后端 `GET /runs/:id/events` 就绪后换 subscribe，UI 零改动 |

### 4.4 文案（全量）

| 场景 | 文案 | 类型 |
|---|---|---|
| 卡片头部自动刷新开关 | toggle +「自动刷新」；关时「已暂停」 | — |
| 节点完成 | 「Run #{id}：{node_id} 已完成」 | toast success |
| 节点失败 | 「Run #{id}：{node_id} 执行失败」 | toast error |
| 节点被驳回 | 「Run #{id}：{node_id} 已被驳回」 | toast error |
| gate 就绪（页面内） | 「Run #{id} 等待审批：{node_id} {title}」 | toast warning |
| gate 就绪（系统通知） | 「Sentia · Run #{id} 等待审批」/ 正文「{node_id} {title} 已就绪，点击进入审批」 | Notification |
| run 终态-成功 | 「Run #{id} 已完成」 | toast success |
| run 终态-失败 | 「Run #{id} 未完成，可在节点上重跑」 | toast error |
| 降级条 | 「实时刷新暂时不可用（网络异常），正在自动重试…」 | inline warning |
| 标题前缀 | 「[待审批] 」 | document.title |

### 4.5 组件规格

- **改动文件**：`web/src/views/FeatureDetail.vue`；新增 `web/src/ui/usePolling.ts`（§2.3）、预留 `web/src/api/sse.ts`。
- 新增局部状态：`nodePrevStatus: Record<string, string>`（diff 基准）；自动刷新开关 `autoRefresh = ref(true)`，为 false 时 `polling.stop()`（用户显式关闭是控制感底线）。
- Workflow 卡头部右侧渲染：`<label class="label cursor-pointer gap-1"><span class="label-text text-xs">自动刷新</span><input type="checkbox" class="toggle toggle-xs" v-model="autoRefresh"></label>`。
- `onNodeChanged(prev, next)` 回调内部完成：toast 播报 / title 前缀 / 终态判定与停轮询。**禁止**在其他位置直接读轮询响应做 UI 决策（SSE 迁移前提）。

### 4.6 交互规格表

| 元素 | 触发 | 状态变化 | 反馈 | 时长/曲线 |
|---|---|---|---|---|
| 自动刷新开关 | click | polling start/stop | toggle 即时切换 | 立即 |
| 节点 badge | 轮询发现 status 变化 | stepClass 重算 | badge 颜色原地切换（无动画，避免频繁闪动） | 立即 |
| gate 节点出现 | status → waiting_gate | 该节点操作按钮组渲染 | toast + title 前缀 +（hidden 时）系统通知 | toast 3.5s（现有） |
| 降级条出现/消失 | 连续失败≥3 / 首次成功 | degraded 布尔 | warning 条高度展开/收起 | 200ms ease-out（Tailwind transition） |
| tab 回到可见 | visibilitychange visible | 立即 tick | 数据静默更新 | 立即 |

### 4.7 边缘场景

- 轮询期间 token 过期：401 由拦截器跳登录，`onUnmounted` 清理定时器。
- 用户在轮询中切到历史 run（activeRun 变更）：轮询目标跟随切换；活跃 run 的状态变化仍通过 runs 列表轮询捕获（列表级 diff：run.status 变化也触发对应 toast）。
- 同一节点 5s 内 status 两次变化（重跑）：diff 只看终值，至多 1 条 toast，不逐中间态播报。
- 离开 FeatureDetail：轮询停止（组件级生命周期）；不承诺后台推进通知（系统通知只在「本 tab 存活但处于后台」时有效，浏览器关闭即无——如实呈现，不过度承诺）。

### 4.8 DoD

- [ ] 启动 run 后不做任何操作，节点状态 5s 内自动更新；期间点击 [通过] 后 1s 内（tick）看到推进
- [ ] 切到其他 tab 30s 再切回：立即刷新且无 toast 风暴
- [ ] DevTools 断网 20s：出现降级条、无 toast 轰炸；恢复网络后回到 5s 节奏
- [ ] gate 就绪时：页面 toast + 标签页标题带 [待审批]；后台时收到系统通知且点击可聚焦

---

## 5. P0-3 危险操作保护 + 确认队列

### 5.1 目标

所有不可逆/外溢副作用操作必须二次确认且文案说清后果；`confirmDialog` 并发 bug 修复；消灭无 catch 的 async 操作。

### 5.2 交互流程

**归档发布单**（`FeatureDetail.vue:140,391-394`；`Releases.vue:51-54`）
1. 用户点 [归档] → confirmDialog（danger）：标题「归档发布单 {version}？」正文「归档后发布单将锁定为只读，不能再编辑或重发 Webhook。此操作不可撤销。」按钮 [取消][确认归档]。
2. 确认 → 按钮进入 loading（内嵌 spinner + disabled）→ POST 成功 → toast「发布单 {version} 已归档」+ 列表刷新；失败 → toast error（`errMsg`）+ 按钮恢复可点。
3. 取消/Esc/点背景 → 无事发生。

**重发 Webhook**（`Releases.vue:56-59`）
1. 点 [重发 Webhook] → confirmDialog（danger）：标题「重发部署通知？」正文「将向已配置的 CI Webhook 重新推送 {version} 的部署事件，外部系统可能重复执行部署动作。请确认 CI 侧可安全重入。」按钮 [取消][确认重发]。
2. 确认 → loading → POST `/releases/:id/resend-webhook` 成功 → toast「已触发重发，CI 回调状态稍后更新」+ 1.5s 后刷新（保留现有 `setTimeout(load, 1500)` 语义）。

**状态推进（两步式，`FeatureDetail.vue:15-19,378-384`）**
1. 用户在 select 选中目标状态 → [推进] 按钮文案变为「推进到「{中文状态名}」」（未选中时保持禁用，占位「手动推进状态…」）。
2. 点击 → confirmDialog（danger）：标题「推进功能状态？」正文「当前状态「{当前中文}」将推进为「{目标中文}」。状态只能向前推进，完成后无法回退。」按钮 [取消][确认推进]。
3. 确认 → POST `/features/:id/advance` → 成功 toast「已推进到「{目标中文}」」+ reload；失败 toast。
4. 中文状态名复用 Dashboard 的映射表（抽到 `web/src/ui/labels.ts`，一并解决 P1-5 的状态双语问题，此处仅先抽状态映射）。

**gate「通过」不加确认**（明确决定）：[通过] 是页面上显式命名的高频审批动作，按钮本身即确认；再加弹窗会打断审批节奏且无增量信息。驳回已有必填意见 prompt，维持。分叉（branch）维持现状 toast。

**并发确认排队**：用户快速点两个不同行的 [归档] → 第一个弹窗显示，第二个排队；处理完第一个（无论确认/取消）自动弹出第二个；两个 await 各自正确 resolve。

### 5.3 模式选型

| 决策点 | 选择 | 理由 |
|---|---|---|
| 确认 vs 可撤销（undo） | 确认弹窗 | 归档/推进/重发后端均无 undo 端点，前端假装 undo 是欺骗；确认是当前唯一诚实选项 |
| 单例排队 vs reject 旧 | 排队 | 后开的确认代表用户显式意图，静默取消前者（resolve false）会让用户误以为已处理；排队语义最不易惊讶 |
| danger 视觉 | `btn-error` 确认键 + 焦点默认在取消键 | 危险操作确认键必须红色、且不能让回车直接触发（防误确认） |
| 推进交互 | select 文案化 + 确认 | 两步式（先选择看清目标→再确认后果）替代「裸 select+裸按钮」的误触面 |

### 5.4 文案（全量）

| 操作 | 标题 | 正文 | 确认键 |
|---|---|---|---|
| 归档发布单 | 归档发布单 {version}？ | 归档后发布单将锁定为只读，不能再编辑或重发 Webhook。此操作不可撤销。 | 确认归档 |
| 重发 Webhook | 重发部署通知？ | 将向已配置的 CI Webhook 重新推送 {version} 的部署事件，外部系统可能重复执行部署动作。请确认 CI 侧可安全重入。 | 确认重发 |
| 状态推进 | 推进功能状态？ | 当前状态「{cur}」将推进为「{to}」。状态只能向前推进，完成后无法回退。 | 确认推进 |
| 归档成功 toast | 发布单 {version} 已归档 | — | — |
| 重发成功 toast | 已触发重发，CI 回调状态稍后更新 | — | — |
| 推进成功 toast | 已推进到「{to}」 | — | — |

### 5.5 改动清单

| 文件 | 改动 |
|---|---|
| `web/src/ui/feedback.ts` + `FeedbackHost.vue` | §2.4 队列化（confirm + prompt 都改） |
| `Releases.vue:51-59` | archive/resend 接 confirmDialog（danger）+ try/catch + 按钮 loading |
| `FeatureDetail.vue:391-394` | archiveRelease 同上 |
| `FeatureDetail.vue:15-19` | 推进按钮文案随 select 联动；advance() 前置 confirm |
| `FeatureDetail.vue:386-389,441-450,487-492`、`TestCases.vue:63-65`、`Repos.vue:224-228` | 补 `catch (e) { toast(errMsg(e), 'error') }` 统一模板（消灭 unhandled rejection） |
| 新建 `web/src/ui/labels.ts` | 状态英文→中文唯一映射（draft=草稿…），推进弹窗/按钮先行使用 |

### 5.6 边缘场景

- confirm 队列嵌套：确认回调里又触发新 confirm（如批量操作）——队列天然支持，逐个显示。
- 确认弹窗打开时页面路由变化：dialog 仍显示（FeedbackHost 挂在根），resolve 后正常；不特殊处理（低频）。
- 双击确认键：settling 后按钮立即 disabled（§2.4），POST 只发一次。

### 5.7 DoD

- [ ] 两个 confirm 并发：均能 resolve，调用方 await 均返回，无永久挂起
- [ ] 归档/重发/推进：确认前有弹窗且正文含后果说明；Esc 与点背景均等效取消
- [ ] 危险确认弹窗打开时按 Enter 不触发确认（焦点在取消键）
- [ ] 所有上表 async 操作断网时：toast 报错、按钮恢复、console 无 unhandled rejection

---

## 6. P0-4 「上传 PRD 开工」三步流程的失败恢复

### 6.1 目标

三连请求（`POST /features` → `POST /features/:id/prd` → `POST /features/:id/runs`，`Features.vue:141-167`）任一步失败时：用户清楚知道发生了什么、已保留了什么、下一步怎么走；重试绝不产生重复 feature。

### 6.2 补偿策略决定（明确决定，不再开放）

**决定：不回滚（不调用 `DELETE /features/:id`），保留已建 feature，失败就地停在步骤条，重试从失败步骤续传（会话内记住已建的 `feat.id`），并提供「去功能页补传」跳转。**

理由：
1. 三步中只有第 1 步创建实体，feature 记录本身是完整合法的 draft，无脏数据污染；「孤儿」问题本质是**信息不透明**（用户不知道已创建），而非数据错误。
2. 回滚自身也可能失败（网络/权限），「回滚又失败」比「保留+引导」更难解释；且会丢掉用户已填的标题/项目选择。
3. 用「同名 draft 检测」防重复在多用户并发下不可靠；**会话内续传**已消除绝大多数重复来源（同一弹窗内重试复用 `feat.id`，从失败步继续，绝不重新走第 1 步）。
4. 根治方向是后端单一幂等端点（§10），前端方案在其落地前完全自洽，落地后自然退役。

### 6.3 交互流程

**正常流**：打开弹窗（现有字段不变）→ 弹窗顶部渲染三步步骤条（`ul.steps steps-horizontal`：① 创建功能 ② 解析 PRD ③ 启动 Workflow）→ 点 [开工]：
1. 步骤① 进行中：步骤条 step-1 高亮，[开工] 按钮 loading + 文案「创建功能中…」→ 完成 → step-1 打勾（`step-primary`）。
2. 步骤② 进行中：按钮文案「解析 PRD 中…」（大文件此步最慢）→ 完成 → step-2 打勾。
3. 步骤③ 进行中：按钮文案「启动 Workflow 中…」→ 完成 → 关闭弹窗 + toast「已解析 PRD（{chars} 字），Workflow 已启动」+ 跳转 `/features/{id}`（现有行为）。

**失败流（任一步）**：
1. 步骤条停在失败步（`step-error`），按钮区下方渲染 inline `alert alert-error`（文案见 6.5）。
2. [重试]（`btn btn-sm btn-outline`）→ **从失败步骤继续**（已成功步骤不重做；若第 1 步失败则整步重来，此时无实体可复用）。
3. [去功能页补传]（仅第 2/3 步失败时出现，`btn btn-sm btn-ghost`）→ 关闭弹窗 + 跳转 `/features/{feat.id}`（该页已有独立「上传 PRD」入口 `FeatureDetail.vue` 的 prdDlg）。
4. 用户直接关弹窗（失败态下）：toast info「功能「{title}」（#{id}）已保留在功能列表，可随时补传 PRD」——杜绝静默孤儿。

**重试防重复**：弹窗会话期间 `createdId` 一直复用；用户关闭弹窗后再次打开则为新会话（重新从第 1 步开始）——诚实边界：跨会话的同名重复无法在纯前端可靠防（见 6.6）。

### 6.4 模式选型

| 决策点 | 选择 | 理由 |
|---|---|---|
| 进度呈现 | daisyUI `steps` 步骤条（已在 FeatureDetail 使用 `steps-vertical`，横版同组件族） | 三步是离散串行任务，步骤条天然表达「在哪一步/失败了哪步」；进度条（百分比）暗示可量化，但三请求无进度语义 |
| 失败呈现 | inline alert + 就地重试 | 失败信息必须与步骤条同视野（toast 会与弹窗层级冲突且 3.5s 消失） |
| 补偿 | 保留+续传（见 6.2） | — |
| 步骤级 loading | 按钮文案随步骤变化 + spinner | 用户知道「卡在哪一步」，大文件上传期（步骤②）不误判为死机 |

### 6.5 文案（全量）

| 场景 | 文案 |
|---|---|
| 步骤名 | ① 创建功能 ② 解析 PRD ③ 启动 Workflow |
| 按钮进行中文案 | 「创建功能中…」/「解析 PRD 中…」/「启动 Workflow 中…」 |
| 第 1 步失败 alert | 「创建功能失败：{errMsg}。请检查网络后重试。」 |
| 第 2 步失败 alert | 「功能「{title}」（#{id}）已创建。PRD 解析失败：{errMsg}。」 |
| 第 3 步失败 alert | 「PRD 已解析（{chars} 字）。启动 Workflow 失败：{errMsg}。」 |
| 重试按钮 | 「重试」/ 第 2 步「重试解析」/ 第 3 步「重试启动」 |
| 跳转按钮 | 「去功能页补传」 |
| 失败态关弹窗 toast | 「功能「{title}」（#{id}）已保留在功能列表，可随时补传 PRD」（info） |
| 成功 toast | 「已解析 PRD（{chars} 字），Workflow 已启动」（success，维持现有文案） |

### 6.6 边缘场景

- 第 2 步重试仍失败：停在原步，alert 更新最新 errMsg，可无限重试或跳转。
- 大文件上传中断网：步骤② alert「PRD 解析失败：network error」+ 重试；文件 input 保留已选文件（不清空），重试直接续传。
- 用户在步骤③ 失败后跳转功能页，再回来打开新弹窗：新会话从第 1 步开始——若建了同名 feature，属跨会话重复（后端幂等端点是根治，§10）。
- 会话内第 1 步成功后用户改了标题输入：不影响（feature 已建，标题不再同步；alert 中显示的是已创建时的标题）。

### 6.7 DoD

- [ ] 断网模拟第 2 步失败：alert 出现且包含 feature 标题与 #id；[重试解析] 不再 POST /features（Network 面板验证只发 prd 请求）
- [ ] 失败态关弹窗：toast 提示已保留，功能列表可见该 feature
- [ ] 全程成功：步骤条三步全勾后跳转详情页

---

## 7. P0-5 列表分页与审计日志筛选

### 7.1 目标

消灭整表渲染；Audit 页补齐筛选/分页/搜索/空态/loading 五维度；全站列表获得统一的分页与搜索能力。

### 7.2 分档策略（按数据特征分流）

| 页面 | 数据特征 | 方案 |
|---|---|---|
| **Audit**（`Audit.vue`，全站最缺） | 只增不减、合规查询刚需 | **两阶段**：阶段 1（纯前端，本期）：现有 `GET /audit`（后端已限 300 条）+ 客户端筛选 + DataTable 分页 50/页 + cap 提示；阶段 2（后端参数就绪，§10）：切服务端筛选 + 游标加载 |
| TestCases / Releases / RedisKeys | 只增不减 | DataTable 客户端分页（20/页）+ 本地搜索 |
| Features / Sprints / Templates / Repos | 中低量 | DataTable 客户端分页 + 本地搜索（Features 行点击跳转保留） |
| APIs.vue | 已有服务端搜索+pageSize | 仅把搜索逻辑迁到 `useDebouncedSearch(server)`，行为不变 |

### 7.3 Audit 页交互流程（阶段 1 完整形态）

**进入页面**：表格骨架（6 行）→ 成功渲染：工具栏（筛选行 + 表格）→ 表格（50/页）→ 底部分页条。

**筛选（全客户端，作用于已拉的 300 条）**：
- 操作人：`select select-sm`（选项 = 当前数据 `user_name` 去重排序，含「全部」）
- 动作类型：`select select-sm`（选项 = `action` 去重，含「全部」）
- 时间范围：`select select-sm`（全部 / 今天 / 近 7 天 / 近 30 天；preset 而非日期输入框——P2-5 日期控件问题不在此扩大）
- 任一筛选变化 → 立即重置到第 1 页（筛选本身无网络请求，无需防抖）

**cap 提示**：数据条数 = 300（后端上限）时，表格上方渲染 `alert alert-info`：「仅显示最近 300 条记录，更早记录需等待服务端分页支持（即将上线）。」条数 <300 时隐藏。

**搜索**：工具栏搜索框（`useDebouncedSearch` local 模式，predicate 匹配 action/detail/entity 字段），placeholder「搜索动作 / 详情 / 物料」。

**空态**：
- 无任何数据：「暂无审计记录」
- 筛选后 0 条：「没有符合当前筛选条件的记录」+ [清除筛选] 按钮（`btn btn-xs`，一键重置全部筛选与搜索）

### 7.4 模式选型

| 决策点 | 选择 | 理由 |
|---|---|---|
| 分页 vs 虚拟滚动 | 分页 | §2.6 已论证：查找型场景 + daisyUI 生态无虚拟列表 + 筛选/跳页刚需 |
| Audit 筛选前端 vs 等后端 | 前端先行，后端跟上后无缝切换 | 后端 `ListAudit` 现仅支持 `EntityType/EntityID/Limit(≤500)`（`internal/store/store.go:157-176`），handler 硬编码 Limit 300（`server.go:1912-1922`）；300 条内的客户端筛选已覆盖近期合规查询，且 UI 骨架（筛选栏/分页条/文案）与阶段 2 完全同构，切换零重构 |
| keyset vs offset（阶段 2） | keyset（`before_id` 游标，「加载更多」式追加） | 审计只增不改，`id DESC` 天然游标（后端已 `Order("id DESC")`）；offset 在持续写入时会跳行/重复 |
| 本地搜索 vs 服务端 | 本地（除 APIs） | 阶段 1 数据已全量在前端；APIs 的跨分组服务端搜索是既有正确行为，保留 |

### 7.5 文案（全量）

| 场景 | 文案 |
|---|---|
| 分页统计 | 「第 {x}–{y} 条 / 共 {total} 条」 |
| pageSize 切换 | 「20 条/页」「50 条/页」 |
| Audit cap 提示 | 「仅显示最近 300 条记录，更早记录需等待服务端分页支持（即将上线）。」 |
| Audit 筛选空态 | 「没有符合当前筛选条件的记录」 |
| 清除筛选按钮 | 「清除筛选」 |
| Audit 搜索 placeholder | 「搜索动作 / 详情 / 物料」 |
| TestCases 搜索 placeholder | 「搜索标题 / 关联功能」 |
| Releases 搜索 placeholder | 「搜索版本 / 功能」 |
| Features 搜索 placeholder | 「搜索标题 / 项目」 |
| 筛选器标签 | 「操作人」「动作类型」「时间范围」，默认项均「全部」 |

### 7.6 组件规格

- `Audit.vue` 重写（现 30 行 → 引用 `useAsyncPage` + `DataTable` + 本节筛选栏），表格列保持现有 7 列不变。
- `DataTable` / `PaginationBar` / `useDebouncedSearch` 契约见 §2.5、§2.6。
- `usePaginatedList`（薄封装，可选）：`useAsyncPage + DataTable` 的粘合层——`{ rows, filtered, keyword, page, pageSize, total, loading, error, notFound, reload }`，供 Audit/TestCases/Releases 三页直接消费；不想多一层抽象的页面直接组合两个基座亦可（给工程师的自由度，但三页以上建议用封装）。

### 7.7 边缘场景

- 正好 300 条：cap 提示按「条数 === 300」判定（保守：可能还有第 301 条被截断，提示照常显示）。
- 筛选组合无结果后清空搜索框：清除按钮同时重置筛选与搜索，回到第 1 页全量。
- 翻页后点行内「查看」（Releases 预览弹窗）：弹窗关闭仍在当前页（DataTable 受控 page 不受影响）。
- 用户改 pageSize（20→50）且当前页超界：钳制到最后一页。

### 7.8 DoD

- [ ] Audit 页：骨架 → 内容 → 筛选/搜索/翻页全可用；断网有 ErrorState+重试
- [ ] 1000 行 mock 数据下 TestCases 页首屏渲染流畅（DevTools Performance 无长任务阻塞交互）
- [ ] APIs.vue 搜索行为迁移后与现状一致（防抖、竞态、truncated 提示）

---

## 8. 实施顺序与依赖

```
第 0 批  §2 共享基座（useAsyncPage / PageStates / usePolling / feedback 队列 / useDebouncedSearch / DataTable）
第 1 批  P0-1（三态契约，纯页面改动）＋ P0-3（confirm 队列已在第 0 批，补齐各操作点）＋ P0-4（纯前端）
第 2 批  P0-2（轮询，依赖 usePolling）＋ P0-5（依赖 DataTable；Audit 阶段 1 纯前端）
后续     Audit 阶段 2、sse.ts 启用（依赖 §10 后端事项）
```

每批可独立发布；第 0 批 + 第 1 批为纯前端、零后端依赖。

## 9. 无障碍检查清单（汇总）

- [ ] 骨架 `role="status" aria-live="polite"`；ErrorState/NotFoundState `role="alert"`
- [ ] 分页 `nav aria-label="分页"`，当前页 `aria-current="page"`；所有分页按钮键盘可达（Tab 顺序 = 视觉顺序）
- [ ] confirm/prompt：`dialog` 元素语义 + `aria-modal`；打开时焦点进取消键、关闭后焦点还原触发元素；Esc 可取消
- [ ] 危险确认的红色按钮之外，正文文字本身说明后果（不只靠颜色区分危险性）
- [ ] toggle（自动刷新）配可见文字 label（`label.cursor-pointer` 方案已含）
- [ ] toast 容器保持现有视觉，不承载唯一错误信息（inline 态承担）——屏幕阅读器用户不依赖 3.5s 消失的内容

## 10. 后端协同事项（非本规格实施范围，建议转后端 issue）

| 事项 | 规格建议 | 受益 |
|---|---|---|
| `GET /api/audit` 参数扩展 | `user / action / entity_type / since / until / before_id / limit`；返回 `{ items, has_more }`；keyset 基于 `id DESC` | P0-5 Audit 阶段 2 |
| `GET /api/runs/:id/events`（SSE 或 afterSeq 长轮询） | 事件载荷 `{ seq, run_id, node_id, type, status, title, ts }`，seq 复用 `ListEventsAfter` 模型 | P0-2 轮询 → SSE 切换 |
| `POST /api/features/kickoff`（幂等） | 单端点聚合建 feature + PRD 解析 + 启动 run；支持 `clientRequestId` 幂等键 | P0-4 根治（前端续传方案届时退役） |
| 活跃 run 汇总端点 | `GET /api/runs/active`（running/waiting_gate 数与列表） | 顶栏全局「进行中」指示器（gate 跨页面可见性） |
