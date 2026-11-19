# Chat 页面 daisyUI 化重写设计规格（2026-11-19）

| 项 | 内容 |
|---|---|
| 范围 | `web/src/views/Chat.vue` 整页 daisyUI 组件化重写：SSE 流式气泡 + 右侧 RAG 检索/记忆 drawer |
| 参照物 | Porto 前端（sibling 仓库 `~/Documents/codebase/projanvil/Porto/frontend`，技术栈 Next.js 16 + React 19 + Tailwind 4 + assistant-ui/ai-sdk v7，**非 Vue，组件代码不可直接移植**，仅借鉴结构与交互模式） |
| 关联 | daisyUI 组件采纳 spec（2026-11-12，⑥ 已列 chat-bubble 在用）、CSS join 自托管（`web/src/style.css:2-24`）、i18n spec（vue-i18n 双侧词典） |
| 红线 | 详情走右侧子页面/抽屉不弹窗；不做复杂重排；中文口头语不进产品文案；去过渡层直接切换（drawer 无滑入动画） |

---

## §1 目标 / 非目标

**目标**
1. Chat.vue 按 daisyUI 组件语义重写：消息区 chat-bubble 体系、会话列表 menu 化、检索面板 drawer drawer-end、加载 loading loading-dots。
2. SSE 流式链路保留现有 fetch + ReadableStream POST 解析（Chat.vue:216-246 已验证可用），抽成可测 composable，并补中断/停止/容错。
3. RAG 检索命中（citations）、影响面（impacts）、会话记忆（session summary + 近期消息）收敛进右侧 drawer，气泡内只留 [n] 标记与计数 badge。
4. 全部新文案 zh/en 双侧补齐；e2e 既有契约零破坏。

**非目标**
- 不引入 markdown 新依赖（沿用 `web/src/ui/markdown.ts:48` renderMarkdown 零依赖渲染；表格/代码高亮增强另立 spec）。
- 不做 Porto 的附件上传、Agent Steps、RAG Eval 展示（Sentia 后端无对应能力）。
- 不做后端改动（§8 只列缺口）；不做会话重命名/删除、分页（后端 ListSessions 无分页，chatbot.go:375）。

---

## §2 页面信息架构

### 2.1 布局图（≥lg）

```
┌───────────────────────────────────────────────────────────────────┐
│ Layout.vue 全局 drawer（侧栏导航，本页不改动）                          │
│ ┌───────────────────────────────────────────────────────────────┐ │
│ │ Chat.vue  drawer drawer-end（检索 drawer，勾选即开，无动画）      │ │
│ │ ┌────────────┬────────────────────────────────┤─────────────┐ │ │
│ │ │ 会话列表     │ 消息区（role=log）                │ drawer-side │ │ │
│ │ │ card        │ ┌────────────────────────────┐ │ 检索与记忆    │ │ │
│ │ │ ┌──────────┐│ │ chat-start chat-bubble      │ │ tabs-bordered│ │ │
│ │ │ │btn 新会话 ││ │  assistant（markdown+引用badge）│ │ ① 引用     │ │ │
│ │ │ └──────────┘│ │ chat-end chat-bubble-primary│ │ ② 影响面   │ │ │
│ │ │ menu       │ │  user                      │ │ ③ 会话记忆  │ │ │
│ │ │  menu-active│ │ [流式] loading-dots 占位气泡 │ │ collapse 列表│ │ │
│ │ │  会话项 ×N  │ └────────────────────────────┘ │ (空态文案)   │ │ │
│ │ │            │ ┌────────────────────────────┐ │             │ │ │
│ │ │  <lg 折叠为 │ │ textarea + 发送/停止 + footnote│ └─────────────┘ │ │
│ │ │  顶部 select │ └────────────────────────────┘                 │ │ │
│ │ └────────────┴────────────────────────────────┴─────────────┘ │ │
└───────────────────────────────────────────────────────────────────┘
```

- 12 列 grid 骨架不动（不复杂重排）：drawer 关闭时会话列表 `col-span-3` + 消息区 `col-span-9`；drawer 开启时 daisyUI drawer-end 自带推挤（≥lg）与遮罩（<lg），不挤 grid。
- <lg：会话列表折叠为顶部 select（现状保留，mobile-375.spec.ts:31-65 契约）；检索 drawer 为遮罩式覆盖，宽 `w-80`。
- 交互：assistant 气泡的引用 badge / [n] 标记 → 开 drawer 并定位；drawer 头部关闭按钮收起。无过渡动画，直接切换（用户口味红线）。

### 2.2 daisyUI 组件映射与取舍

| 区域 | 采用 | 取舍理由（置信度） |
|---|---|---|
| 消息气泡 | `chat chat-start/chat-end` + `chat-bubble`（user 加 `chat-bubble-primary`） | 【已验证惯例】平台已采纳（daisyUI 采纳 spec ⑥）；e2e 以 `.chat-bubble/.chat-start/.chat-end` 为契约（chat.spec.ts、mobile-375.spec.ts）。不用 card：card 适合块状详情，气泡对话语义更强 |
| 流式等待 | `loading loading-dots`（置于占位 chat-bubble 内） | 【行业趋势】dots 表「内容生成中」，spinner（平台惯例）表「操作忙」；prep 阶段非流式可能 >1s，dots 更贴切 |
| 会话列表 | `menu` + `menu-active` + `btn btn-primary btn-sm`（新会话） | 【已验证惯例】Layout.vue:101 已用 menu；比手写 div 行少自定义 hover/focus 态 |
| 检索 drawer | `drawer drawer-end`（checkbox toggle，v-model 绑定，同 Layout.vue:2-3 模式） | 【我的推断】不复用 DetailPanel（DetailPanel.vue:7-14 是 teleport 全高覆盖层，会盖住对话；drawer-end ≥lg 推挤、<lg 遮罩，聊天可继续）。不用 grid 第三列：移动端遮罩需手写 |
| drawer 内容分栏 | `tabs tabs-bordered`（引用/影响面/记忆 3 个 tab + `badge` 计数） | 【已验证惯例】FeatureDetail.vue:69 tabs-bordered + role=tablist 惯例；Porto Inspector（porto-workbench.tsx:4890-4990）纵向堆 5 节，Sentia 只有 3 类信息，tabs 省纵向空间 |
| citation 条目 | `collapse collapse-arrow border border-base-300 bg-base-100` + `badge badge-outline badge-sm`（entity_type） | 【行业趋势】等价 Porto ChunkList 的 `<details>` 卡片（porto-workbench.tsx:5047-5070）；excerpt 折叠默认收起 |
| 计数/类型标记 | `badge badge-ghost badge-sm`（引用 N）/ `badge badge-outline`（entity_type） | 【已验证惯例】labels.ts badge 单源体系 |
| 输入区 | `textarea textarea-bordered` + DeniedButton（btn-primary）+ 停止 `btn btn-outline btn-error btn-sm` | 现状保留；停止按钮新增（§3.4） |
| 错误提示 | 气泡内联「回答中断 + 重发」（现状）+ toast（FeedbackHost） | 可撤销/可重试优于确认弹窗 |

**不采用（Porto 部分）**：assistant-ui/ai-sdk v7 运行时（React-only 且封装了 SSE 契约，Sentia 需要显式 POST+Bearer 头，现有 fetch 解析已够用）；zinc 手写色系（Sentia 走 daisyUI 语义 token）；Inspector pin 固定钮（单页面无跨页保持需求）；Eval 卡片（无后端对应）。

**借鉴（Porto 部分，结构不抄码）**：① 检索命中作为流内数据旁路推送（data-part → Inspector，porto-workbench.tsx:1091-1096）→ 对应本 spec 的 `citations` SSE 事件（§3.2）；② Inspector 分节 + 空态文案模式；③ 历史「先加载完再挂运行时」的 ChatLoader 思路（porto-workbench.tsx:907-975）→ openSession 骨架屏已有等价物（Chat.vue:47-51）；④ 气泡内 Source/Reasoning 用折叠块（Sentia 对应 citations collapse）。

---

## §3 SSE 前端处理设计

### 3.1 传输方式

保留 **fetch + ReadableStream + 手写解析**（Chat.vue:216-246），抽成 `web/src/ui/useChatStream.ts`（行为契约：`send(question) => Promise<StreamResult>`、`stop()`、状态 `streaming/connectError/lastError`、事件回调注入）。不迁移 `api/sse.ts` 的 EventSource `subscribe`（sse.ts:16）——它是 GET 无鉴权头设计，给未来 `/runs/:id/events` 用；chat 必须 POST + `Authorization: Bearer`。

解析器保留 `\n\n` 切帧、`event:`/`data:` 行解析；补两点：JSON.parse 包 try/catch（坏帧丢帧不丢流）；`AbortController` 贯穿 fetch。

### 3.2 SSE 事件契约（现状 + 建议新增）

后端现状（server.go:5301-5352 handleChat；Answer 定义 chatbot.go:33-39）：

| 事件 | 现有 payload | 前端处理 |
|---|---|---|
| `session` | `{session_id}` | 落 currentSession、刷新会话列表（现状保留） |
| `delta` | `{text}` | 追加到 assistant 气泡，滚动策略见 §3.5 |
| `error` | `{error, code}` | 气泡标 failed + toast + 内联重发（保留） |
| `done` | `{text, citations[], impacts[], degraded, intent}` | citations/impacts 进 drawer；degraded → warning toast（保留） |

Citation 字段（model/types.go:648-653）：`entity_type / entity_id / title / excerpt`；ImpactItem（graph/graph.go:304-310）：`type / id / name / depth / via`。

**建议新增（后端配套，前端先做兼容降级）**：

| 事件 | 建议 payload | 用途 | 缺席时降级 |
|---|---|---|---|
| `citations` | `{citations[]}`（prepare 完成后、首个 delta 前发） | 流式中 drawer 即可展开命中列表（Porto data-part 等价） | drawer 引用 tab 显示 loading-dots，`done` 到达后填充 |
| `memory` | `{summary: string, hits: Citation[]}` | 记忆 tab 流中可见（SearchInSession 命中现在混进 citations，chatbot.go:121-128） | 记忆 tab 用会话列表自带 `summary` 字段 + 已加载历史渲染 |

前端对未知事件名一律忽略（向前兼容）。

### 3.3 乐观渲染与状态机

消息对象状态机（每条消息独立）：

```
user:      composing → sent(立即渲染) → [失败: failed+重发]
assistant: pending(loading-dots 占位) → streaming(delta 追加) → done(citations badge)
           pending/streaming → stopped(用户停止,保留部分文本) 
           pending/streaming → failed(网络/服务错,内联重发)
```

- 发送点击 100ms 内：用户气泡 + assistant 占位气泡（loading-dots）双落位（现状已达成，保留）。
- 会话打开：3 气泡骨架屏（Chat.vue:47-51 保留，daisyUI skeleton 已在用）。
- degraded 路径（LLM 未配置）：单个 delta 全文 + done.degraded=true → 正常渲染 + warning toast（保留，e2e chat.spec 依赖此路径）。

### 3.4 失败 / 中断 / 停止

| 场景 | 触发 | 处理 | 依据 |
|---|---|---|---|
| 网络错误/服务 error 事件 | fetch reject / `error` 帧 | failed 气泡 + toast（自然语言：发生了什么+怎么办，不露错误码）+ 内联「重发」 | 现状 Chat.vue:97-101 保留 |
| 用户主动停止 | 流式中「停止」按钮 | AbortController.abort()；AbortError 单独识别 → 气泡标 `stopped`（文案「已停止，保留已生成部分」），不发 error toast | 客户端 abort 已能使后端 onDelta 写失败 break、部分回答照常落库（chatbot.go:201-213），无需后端改动 |
| 切换会话/路由离开 | openSession / onUnmounted | 进行中的流 abort（丢弃 UI，不清后端），messages 整组替换 | 防串话 |
| 历史加载失败 | openSession catch | ErrorState 紧凑态 + 重试（Chat.vue:52-57 保留） | — |

### 3.5 自动滚动策略

现状每次 delta 强制 scrollHeight（Chat.vue:281-285）。改为「粘底式」：
- 用户视口距底 ≤48px → delta 追加后自动贴底（rAF 合并，同一帧多次 delta 只滚一次）。
- 用户上滚离开底部 → 停止自动滚动，消息区右下角浮现 `btn btn-circle btn-sm`（↓，回到最新）；点击回底并恢复粘底。
- 新用户消息发送 → 无条件回底。
- `role="log" aria-live="polite"` 保留（Chat.vue:59）；流式期间把 delta 播报静音（aria-live 容器只在 done 后整体announce 一次），避免读屏轰炸。

---

## §4 RAG 检索 drawer 设计

### 4.1 结构（drawer-side 内）

```
┌ 检索与记忆 ────────────────── [×] ┐   ← 标题 + 关闭（label for toggle）
│ tabs tabs-bordered（role=tablist）│
│ [引用 (5)] [影响面 (3)] [会话记忆]  │   ← tab 名 + badge 计数
│ ─────────────────────────────────│
│ ① 引用 tab：                      │
│   collapse collapse-arrow ×N      │
│   ┌ [1] 余额查询接口 spec  [api] ┐ │   ← 序号+title+badge entity_type
│   │ 展开: excerpt（line-clamp-6） │ │
│   │ [查看物料 →] btn btn-ghost-xs │ │   ← jumpEntity（Chat.vue:272-274 惯例）
│   └───────────────────────────────┘ │
│   空态: 本次回答无引用物料 / 加载中 loading-dots
│ ② 影响面 tab：                     │
│   行: name + badge-outline type + 「N 跳」→ 点击 jumpEntity
│   空态: 仅影响面类问题触发图遍历     │
│ ③ 会话记忆 tab：                   │
│   会话摘要 card（session.summary，whitespace-pre-wrap）
│   近期消息列表（最近 6 条: role badge + line-clamp-2）
│   空态: 会话摘要将在消息超过阈值后生成
└──────────────────────────────────┘
```

### 4.2 字段与点击行为

| 元素 | 数据源 | 点击行为 | 键盘 |
|---|---|---|---|
| citation collapse 头 | `citations[i]`：`[i+1] title` + `badge entity_type` | 展开/收起 excerpt | Enter/Space 切换，方向键在条目间移动 |
| 「查看物料」按钮 | `entity_type/entity_id/title` | `jumpEntity(router, ...)` 跳实体详情页（右侧子页面惯例） | Tab 可达 |
| 影响面行 | `impacts[i]`：name/type/depth（via 做 title 提示） | jumpEntity | Enter/Space |
| 气泡引用 badge（「引用 N」） | done.citations.length | 开 drawer + 激活引用 tab + 高亮首条 800ms（bg-base-200） | Enter/Space |
| 气泡内 [n] 文本标记 | LLM 按提示词输出（chatbot.go:199） | v1 不做内联热区；badge 开 drawer 后目视对位序号 | —（v2 可做 mark 定位，标非目标防复杂化） |
| 记忆 tab 摘要卡 | `sessions[].summary`（ListSessions 已返回，chatbot.go:375-378） | 纯展示 | — |
| drawer 开关 | 气泡 badge / 工具条「检索」btn-toggle | checkbox 切换，无动画直接显隐 | Esc 关 drawer |

### 4.3 drawer 生命周期

- 随每轮回答刷新：`citations`（或 `done`）事件覆盖上一轮列表；切换会话清空并回到「无检索数据」空态。
- 打开状态不持久化（切页/刷新即复位）——避免「幽灵面板」。
- z-index：drawer-side 用 `z-30`，低于全局导航 drawer 的 `z-40`（Layout.vue:40），嵌套 drawer 不互踩。

---

## §5 i18n 新键清单（zh / en 对照，`chat.*` 命名空间）

| 键 | zh-CN | en-US |
|---|---|---|
| `chat.retrievalTitle` | 检索与记忆 | Retrieval & Memory |
| `chat.tabCitations` | 引用 | Citations |
| `chat.tabImpacts` | 影响面 | Impact |
| `chat.tabMemory` | 会话记忆 | Session Memory |
| `chat.citationsEmpty` | 本次回答无引用物料 | No cited materials for this answer |
| `chat.citationsLoading` | 正在检索相关物料 | Retrieving related materials |
| `chat.viewCitation` | 查看物料 | View material |
| `chat.impactsEmpty` | 影响面分析仅在相关问题时生成 | Impact analysis appears only for relevant questions |
| `chat.memorySummaryTitle` | 会话摘要 | Session Summary |
| `chat.memoryEmpty` | 会话摘要将在消息超过阈值后生成 | Summary is generated after the conversation grows |
| `chat.recentMessages` | 近期消息 | Recent Messages |
| `chat.citationCount` | 引用 {n} | {n} citations |
| `chat.stop` | 停止 | Stop |
| `chat.stopped` | 已停止，保留已生成部分 | Stopped; generated part is kept |
| `chat.jumpBottom` | 回到最新 | Jump to latest |
| `chat.streamingAria` | 正在生成回答 | Generating answer |

保留沿用：`newSession / sessionSelect / placeholderTitle / placeholderHint / sessionTitle / loadingAria / loadFailed / retry / interrupted / resend / askPh / send / footnote / degradedToast / impactsTitle / impactHint`（zh-CN.ts:699-712 / en-US.ts:701-714，e2e 断言依赖其渲染文本）。删减：无（原键全部仍有用途）。文案规则：zh 侧书面语、无「哦/啦」类口头语；en 侧 sentence case。

---

## §6 e2e 选择器与测试影响

**既有契约（必须保住，零破坏）**：
- `chat.spec.ts`：`button 新会话`、`textarea[placeholder*="问点什么"]`（askPh 文本不改）、`button 发送`、`.chat-bubble` / `.chat-start .chat-bubble` 非空。→ 重写后全部保留。
- `mobile-375.spec.ts:31-65`：375 下 `新会话` 隐藏、`combobox[aria-label=切换会话]`、`.chat-end .chat-bubble` 文本过滤。→ 会话折叠 select 模式原样保留。
- `feature-archive.spec.ts:201-229`：走 `POST /api/chat` API 断言，不经 UI，不受影响。
- `.toast-item`（FeedbackHost.vue:11）：degraded toast 路径继续经 FeedbackHost，不新增 toast 容器。

**将失效（本 spec 内主动移除，当前无 e2e 引用）**：气泡下方 citation 文本行（`[1] title（type #id）`，Chat.vue:66-79）与 impacts 行内 badge（Chat.vue:80-96）迁入 drawer——现有用例未断言这些选择器，无破坏。

**新增断言（chat.spec.ts 扩展）**：
1. degraded 回答完成后，assistant 气泡出现 `badge`「引用 N」（N ≥ 1，degraded 必带 citations）。
2. 点击引用 badge → `data-testid="chat-retrieval-drawer"` 可见，且 `data-testid="citation-item"` 计数与 badge 一致。
3. tabs：`role=tab`「会话记忆」可激活并出现 `data-testid="memory-summary"`（或有空态文案）。
4. 流式中「停止」按钮可见；点击后按钮消失、气泡保留已生成文本且含「已停止」标记。
5. Esc 关 drawer；drawer 关闭后消息区 `.chat-bubble` 计数不变。

**data-testid 新增惯例**（沿用现有 kebab-case）：`chat-retrieval-drawer` / `citation-item` / `impact-item` / `memory-summary` / `chat-stop-btn` / `chat-jump-bottom`。

---

## §7 实施拆步（每步可独立验证、e2e 常绿）

| 步 | 内容 | 验证 |
|---|---|---|
| 1 | 抽 `useChatStream.ts`：SSE 解析 + AbortController + 事件回调，Chat.vue 接回 | chat.spec + mobile-375 原绿；行为零变化 |
| 2 | 会话列表 menu 化（menu/menu-active/新会话 btn），保留移动 select 与全部文案键 | mobile-375 会话切换用例 |
| 3 | 消息区重写：chat-bubble 结构保留，加 pending 占位（loading-dots）、renderMarkdown 渲染 assistant 内容、failed/stopped 态、粘底滚动 + 回底按钮 | chat.spec 冒烟 + 手验 IME（Chat.vue:192-195 守卫迁移不丢） |
| 4 | drawer 壳：drawer drawer-end + tabs 三栏 + 空态文案 + Esc/关闭 | 新 e2e 第 5 条 |
| 5 | 引用 tab 接 `done.citations`（兼容未来 `citations` 事件，先到先用）；气泡引用 badge + 计数；「查看物料」jumpEntity | 新 e2e 第 1、2 条 |
| 6 | 影响面 tab 接 `done.impacts`；记忆 tab 接 `sessions[].summary` + 近期消息 | 新 e2e 第 3 条 |
| 7 | 停止按钮（AbortError 分支）+ i18n 双侧补键 + e2e 第 4 条收尾 | 全量 chat 相关 e2e + i18n.spec（词典完备性） |

依赖顺序：1 → 3 → 5/6 依赖 4 的壳；2 独立。步骤 1-3 完成后即使 drawer 未接数据，页面已是可发布的 daisyUI 化状态。

---

## §8 后端配套缺口清单（只列不改，另行排期）

| # | 缺口 | 现状依据 | 影响的前端能力 |
|---|---|---|---|
| 1 | **流中无 citations/memory 事件**：检索结果只在 `done` 一次性下发，drawer 流式阶段只能转圈 | server.go:5332-5350 事件序列仅 session/delta/error/done；prepare 在 chatbot.go:108-130 | §3.2 `citations`/`memory` 事件；流中打开 drawer 即见命中 |
| 2 | **历史消息丢失 citations/impacts**：ChatMessage 仅 role/content（types.go:619-625），GET /chat/sessions/:id/messages 无法还原 badge/drawer | chatbot.go:380-385 ListMessages | 重开旧会话时引用 badge 无法显示（v1 降级：仅当轮回答带 badge，历史不显示） |
| 3 | **停止语义未显式化**：handleChat 用 context.Background()，客户端断开仅间接导致写失败；无 interrupted 标记落库 | server.go:5325；chatbot.go:201-213 | 「停止」后重开页面无法区分「已停止」与「完整回答」 |
| 4 | memory 命中与物料引用混在同一 citations 数组，前端无法分栏 | chatbot.go:121-128 SearchInSession 结果直接 append | 记忆 tab 的 hits 列表（v1 用 summary+近期消息替代） |
| 5 | 无 SSE 心跳：prep 阶段（检索+摘要）静默期可能 >30s，代理可能掐空闲连接 | handleChat 无 ping 帧 | 长问题下 drawer/占位气泡长时间无反馈（v1 靠 loading-dots 缓解感知） |
| 6 | 无 token/耗时统计：Answer 无用量字段 | chatbot.go:33-39 | 无法在 drawer 展示「本次引用 N 条 · 耗时 Xs」类元信息（非必需） |
| 7 | POST /chat/sessions 前端从未调用（会话懒创建在 handleChat 内），存在两套创建入口语义 | server.go:583 vs server.go:5316-5321 | 保持懒创建即可，建议后端文档化，避免后续误用 |
