# Agent 操作层（agent-tools）设计文档

- 日期：2026-11-21
- 状态：已实现（worktree `feat/agent-tools`）
- 拍板：方案 D（ActionManifest 单源双投影）+ D2 fork Interrupt/Checkpointer + D3 同 SSE 端点 resume + D4 PM 红线

## 1. 背景与目标

产品此前只让 AI「感知」Sentia（/mcp 只读工具 + 感知 agent 草稿）。本批补上「操作」：
chat 里的 agent 能以登录用户身份调用工具——查实体、创建 feature/defect、
从 PRD 起草并启动 workflow run、在无权限时查出有权限者并指引。旗舰场景：

> 用户在问答页上传 PRD → agent 起草 run 预览 → 用户确认 → 启动 run；
> 若无 feature:write → agent 列出持有者（姓名+角色）指引用户去找谁。

外部依据（Anthropic《Writing effective tools for agents》勘误后要点）：按工作流
造复合工具而非 1:1 包装 API；搜索优于列举；响应返回 model-ready 值（key/标题，
非裸 id）；错误以「可行动的结果」返回，工具不抛异常；工具数量克制。
（该文并无「单 tool + action 参数分发」规则——用户原认知，已勘误。）

## 2. 架构（方案 D）

```
ActionManifest（internal/agenttools：name/description/schema/RBAC action/scope/
               risk 档/audit 动词/handler 直调 store+engine）
   ├─ 投影1（chat）：CreateAgent + 进程内 FromFunc 工具 + HITL 中断 + MemorySaver
   └─ 投影2（/mcp）：RiskReadonly 条目 + annotations（readOnly/idempotent/closed-world）
```

- 执行身份 = 会话用户；逐次 `Allowed`/`AllowedWithProject` fail-closed（与 handler 同一套）。
- HITL：fork `middleware.NewInterruptHumanInTheLoopMiddleware`，RiskWrite 条目在执行前
  中断（工具体绝不先跑，fork 保证 exactly-once）；resume = `Agent.Resume(Options{ThreadID, Resume})`。
- **RBAC 前置**：中断的 `When` 钩子先鉴权——无权限的用户根本不会看到确认卡
  （确认卡不是诱饵），工具直接返回 PERMISSION_DENIED 指引。
- 驱动方式：`InvokeWithStateOptions`/`Resume`（同步）+ middleware 钩子实时发 SSE。
  不用 `Agent.StreamEvents`：它不接受 `graph.Options`，无法与 checkpointer/中断配合。
  代价：文本粒度 = 每模型调用一块（非逐字），换取正确的暂停/恢复语义。
- Checkpointer：`checkpoint.MemorySaver`（Bot 持有一个，跨请求共享暂停线程）。
  进程重启丢弃 pending 确认（前端已有「已过期」终态）。SQLite saver 留待需要时补。

## 3. 工具清单（首期）

| 工具 | 档位 | RBAC | 说明 |
|---|---|---|---|
| sentia_search_entities | 只读 | feature:read | feature/defect/sprint 关键词搜索，返回 key+标题+状态（读收敛同列表页：sysadmin 全量/成员项目） |
| sentia_get_run_status | 只读 | feature:read | 最新 run + 当前节点 + 等待 gate 的角色 |
| sentia_create_feature | 写·确认 | feature:write(project) | 草稿态创建 |
| sentia_create_defect | 写·确认 | defect:write(project) | 可挂 feature_key |
| sentia_plan_workflow_run | 只读 | feature:read | 旗舰前半：feature 解析 + PRD 来源（附件/文本）+ 将创建什么 + 权限预检 |
| sentia_start_workflow_run | 写·确认 | feature:write(project) | 旗舰后半：PRD 文档登记（sha256 去重）+ CreateRun + 引擎 kick |
| sentia_guide_approval | 只读 | feature:read | who-can 反查：当前用户是否持有 + 持有者名单（姓名+lane） |

chat 原有 material_lookup / impact_analysis 保留为 chat-local 工具（分组过滤检索
不是平台操作，不进 manifest；/mcp 另有自己的 KB 读）。

## 4. SSE 协议（向后兼容）

新增事件（`useChatStream` 未知事件本就静默忽略，旧客户端零破坏）：

- `tool_start` `{name, args}`
- `tool_end` `{name, denied, content, card?}` —— card 为结构化卡片载荷
  （entity 结果卡 / permission 指引卡 / plan 预览卡）
- `confirmation_request` `{thread_id, actions:[{name,args,summary}]}`

resume：同一个 `POST /api/chat`，body 携带 `resume:{thread_id, decision:"approve"|"reject"}`
（无 message）。续跑事件流入同一气泡；`ResolveAgentMessage` 把续跑文本/事件归并回
暂停的那条 assistant 消息（按 events 里的 thread_id 定位）——一个 turn 一个气泡。

事件持久化：`ChatMessage.Events`（JSON 数组），历史加载时重放 timeline/卡片，
未决确认还原为 pending 卡（刷新后仍可确认）。

## 5. 权限、审计与限流

- **who-can 反查**：`GET /api/projects/:id/who-can?action=X`（feature:read 门）；
  lane 解析顺序 project overlay（成员角色+隐式 lead）→ owner → sysadmin → global。
  只列项目成员——全局持有但非成员者绝不泄露（stranger 不泄露规则）。
  store 修过一个真 bug：`Select("is_admin")` 丢 id 导致 global lane 误判。
- **审计 on-behalf-of**：`AuditLog` 加 `Via`（""=web / agent / mcp）与 `RequestID`
  列；`St.AuditVia` 单一出口。agent 写操作审计动词 `agent.*`，拒绝记 `rbac.denied`
  via=agent；MCP 投影调用记 `mcp.tool` via=mcp。
- **限流**：单 turn 写执行 ≤ `agenttools.WriteBudget`(10)；RecursionLimit 24。
  超限返回 WRITE_BUDGET_EXHAUSTED 文本（结果不是错误）。

## 6. chat 附件（S2）

`POST /api/chat/attachments`（chat:use 门）：沿用 PRD 管线白名单
（.pdf/.docx/.xlsx/.txt/.md）+ 20MB 上限 + `prddoc.ExtractFile` 抽取；
行落 `app_chat_attachments`（sha256、抽取文本、chars），原件存 `<storageRoot>/chat-files/`。
错误码族 CHAT_ATTACHMENT_UNSUPPORTED / TOO_LARGE / EXTRACT_FAILED（errcode 88 码，
spec 表守卫同步）。前端消息携带 `[attachment id=N name=X]` 行，模型据此把
attachment_id 传给 plan/start 工具。

## 7. 前端（UIUX spec 落地）

- `ToolTimeline.vue`：气泡上方垂直 timeline；进行中 dots、成功 ✓、拒绝 ✕（含原因）；
  turn 结束折叠为一行摘要（「执行了 N 个操作 · 1 个待确认」），点击展开。
- `ConfirmCard.vue`：行内卡（非弹窗，守裁决）；参数预览 + 确认执行/取消；
  executing/approved/rejected/expired 终态；批量动作同卡多块。
- `Cards.vue`：ResultCard（key 徽标 + 标题 + 打开 → jumpEntity，卡片即入口）、
  PermissionCard（缺失动作 + 持有者姓名/角色/lane 徽标）、plan 预览卡。
- 附件：📎 按钮 + chips + 上传 toast；i18n zh/en 双语键齐全。
- 历史重放：`ChatMessage.Events` 解析渲染（含未决确认卡还原）。

## 8. MCP 投影（投影2）

`mcpserver.go projectManifestTools`：manifest 的 RiskReadonly 条目自动注册到 /mcp
（schema 从 manifest JSON-schema 转换、annotations 由风险档映射）。
RiskWrite 不投影 v1——外部客户端没有确认面（design_upsert_draft 草稿级写仍是
唯一例外，维持现状）。每次调用过同一 `RunGuarded` choke point（RBAC+审计）。

## 9. 测试

- `internal/chatbot/agent_test.go`：脚本化 ChatModel 驱动真实 CreateAgent 图——
  approve 全链（暂停→工具体未跑→批准→恰好执行一次→via=agent 审计）、
  reject 不执行、只读不暂停、RBAC 拒绝可行动+审计。
- `internal/agenttools/manifest_test.go`：fail-closed（nil/全局/overlay/未解析项目）、
  写预算、deny 卡持有者、guide_approval、plan/start（PRD 去重、run+文档恰好一份）、
  HITL 配置只覆盖写工具。
- `internal/store/whocan_test.go`：四 lane + stranger 不泄露 + limit。
- vitest `AgentCards.spec.ts`：timeline 行合并/折叠、ConfirmCard 决策与终态。
- e2e `agent-tools.spec.ts`：who-can（holders+lane 枚举 + 400 参数缺失）、
  附件上传/抽取/415 映射、chat SSE 降级契约不回归。

## 10. 红线（PM 拍板）

- agent 绝不代审批：finalize/gate 审批只有指引进页面，无工具。
- 删除不给 agent 工具（指引进列表页多选）。
- 无权限 = 报错 + 指引（找谁），不重试、不绕过。
- 5 分钟撤销、hourly 写上限：本批未做（后续小批），turn 级预算已落地。

## 11. 遗留与后续

- SQLite/Postgres checkpointer（进程重启保 pending 确认）
- agent 写操作实体时间线「AI 起草 · user 确认」标记
- 通知审批人（「通知 TA」按钮 + 站内通知，本身需确认）
- evals 闭环（真实任务集 + verifier + per-tool telemetry）
- MCP 写投影（若未来出现草稿级写工具）
- 双 graph 运行时统一（smallnest/langgraphgo vs fork）——独立战役，未动
