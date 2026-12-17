# 验收一致性加固规格（Conformance Hardening）

- 日期：2026-12-16
- 状态：实现中
- 来源：四队验收审查（`code review` / `pm` / `design` / `fe`），见 `.workbuddy/memory/2026-12-15.md`
- 关联：`docs-PRD.md` v0.7、`docs/specs/2026-11-11-rbac-menus-project-scope-spec.md`、`docs/specs/2026-11-10-agent-execution-layer-spec.md`、`docs/specs/2026-12-10-woca-executor-default-spec.md`

## 1. 验收口径

一家公司、多个员工、多个项目、多个部门共用一个平台。平台下发不同 agent 完成 product → dev → release 全周期所有内容。永远有 human in the loop。

四队合并裁决均为 PARTIAL。本规格把每个否决项转成可实现、可验证的约束。

## 2. 裁决

| 编号 | 裁决 | 理由 |
|---|---|---|
| D1 | 项目成员身份是授权的必要条件 | 全局矩阵短路使 `requireProject` 形同虚设。sysadmin 除外 |
| D2 | 组织节点参与 gate 路由与项目范围 | 部门不能只是展示树 |
| D3 | 每个周期阶段必须登记一次 agent 派发 | 「不同 agent」需要可查询的派发账本，不要求把 LLM 节点改成完整 ReAct agent |
| D4 | 手动交付是显式人工闸门，须带理由并记审计；派发账本暴露每个 SR 的 agent 覆盖 | 30 例集成链 `/system-requirements/:id/complete` 是无 runner 环境下 B6 的唯一通路。禁止它会切断现有验收链。裁决：手动交付作为人工替代路径保留，但不再是静默绕过 |
| D5 | 审核前不写远端 | `PushBranch` 移到 approve 之后 |
| D6 | 审批人与派发人分离 | B5.5 审核用 `gate:confirm` + 项目维 |
| D7 | 所有人类待办队列按项目收窄，深链带 gate 身份 | 「我的闸门」必须落到具体闸门 |
| D8 | 发布与上线保持显式人工确认 | 现有状态机不再放宽 |
| D9 | 部署执行仍为范围外 | PRD 非目标；「上线」= 生产状态确认 + 发布证据 |

## 3. 数据模型

### 3.1 `AgentDispatch`（新表 `app_agent_dispatches`）

| 字段 | 类型 | 说明 |
|---|---|---|
| `id` | int64 PK | |
| `stage` | string | `B1`…`B8`、`B5.5`、`REVIEW`、`PERCEPTION`、`CHAT` |
| `agent_id` | string | 具名 agent：`workflow-llm`、`docgen`、`woca`、`claude`、`perception`、`review`、`chat-tool` |
| `project_id` | int64 | 归属项目，0 表示全局工具 |
| `feature_id` / `run_id` / `node_id` / `pipeline_id` | int64 | 可选上下文 |
| `actor_id` | int64 | 触发人；0 表示系统 |
| `status` | string | `dispatched` / `done` / `failed` / `awaiting_human` |
| `detail` | string | JSON：provider、model、executor、快照大小 |
| `created_at` / `finished_at` | time | |

唯一性：`(stage, run_id, node_id, pipeline_id)` 上建立索引，允许 rerun 产生多行。

### 3.2 组织节点

`org_nodes` 增加可空 `project_ids` 文本列，存逗号分隔的项目 id。`org_nodes.type` 的 `department` 值参与 gate 路由解析。不新建 Company/Tenant 实体：单公司由部署边界定义，本轮不引入多租户。

### 3.3 `AgentPipeline`

`pushed` 语义改为「人工批准后已推送」。runner 在 `waiting_review` 前不写 `pushed`。新增 `push_pending` 布尔列，表示存在待批准推送。

## 4. 后端约束

### 4.1 项目边界（D1）

`Store.AllowedWithProject` 改为：

1. `u == nil` → false。
2. `IsSysAdmin(u)` → true。
3. 目标 `projectID > 0` 且不在 `MemberProjectIDs(u.ID)` → false。
4. 全局矩阵允许 → true。
5. 项目 overlay 允许 → true。

删除「全局矩阵先短路」的分支。`requireProject` 直接继承。`AllowedAnyProject` 不变，服务无项目归属的工具端点。

`Server.projectOfRun(id)` 加入 `rbac_helpers.go`：`run → feature → project`。

以下 handler 全部改用 `requireProject(c, action, projectOfRun(runID))`：
`handleGateApprove`、`handleGateReject`、`handleNodeAssign`、`handleBranch`、`handlePause`、`handleResume`、`handleRerunNode`、`handleGetRun`、`handleRunNodes`、`handleArtifacts`。

`handleListAllRuns` 用 `scopeProjectList(c, queryInt64(c,"project_id"))` 收窄 `ListAllRuns`。
`handleGatesPending` 同法收窄。
`handleDashboard` 的 `ListFeatures` / `ListRepos` 用同一收窄结果。
`/features?sprint_id=` 旧分支同样收窄。

`handleCreateFeature`、`handleCreatePipeline`、`handleDeleteProject`、`handleArchiveRelease`、`handleResendWebhook`、`handleAdvanceFeature` 改用 `requireProject` 与 `requireProjectOwner`（删除项目必须 owner）。

`/defect-drafts` 的 list/confirm/reject 用 `projectOfDefectDraft` 解析项目并 `requireProject`；list 用 `scopeProjectList` 收窄。

### 4.2 组织节点（D2）

`Store.GateRoleMembers(u, gateRole)` 解析顺序：

1. 全局 group 角色（`BuiltinGroups`）匹配 → 放行。
2. `org_nodes` 中 `type=department` 且 `gate_role=gateRole` 的节点，其 `user_org_nodes` 含该用户 → 放行。

`gateRoleAllowed` 调用此函数。`projectOfFeature` 与部门 `project_ids` 取交集，用于 `handleGatesPending` 的二次收窄。

### 4.3 派发账本（D3）

`Store.RecordDispatch(...)` 在下列位置各写一行：

- `workflow.Engine.execNode` 每个 B1…B8 的 `execNode` 入口，按阶段解析 `agent_id`（B4/B5 为 `docgen` 或 `workflow-llm`，其余 `workflow-llm`）。
- `handleCreatePipeline` 成功派发后写 `B5.5` 行，`agent_id` = 解析出的 executor。
- `internal/perception` 生成 draft 时写 `PERCEPTION` 行。
- chat 工具调用写 `CHAT` 行。
- review dispatcher 写 `REVIEW` 行。

新增 `GET /api/agent-dispatches?project_id=&stage=&run_id=`，受 `feature:read` 与 `scopeProjectList` 约束。前端在 `ExecutionOverview.vue` 增加「派发账本」区块，回答「哪个 agent 做了这件事」。

### 4.4 手动交付（D4）

`CompleteSystemRequirement` 已写 `system_requirement.complete` 审计并带 `pipeline=<id>`；`pipeline=0` 即人工替代路径，操作人在审计里。本轮不改 `deliveryCompleteSQL`，避免切断集成验收链。派发账本增加按 SR 的 `stage=B5.5` 覆盖查询，让「哪些 SR 没有 agent 派发」可查。

`handleAdvanceFeature` 只允许 `CanTransition` 的 NextState，禁止前向跳态。

### 4.5 审核与推送（D5、D6）

`internal/agent/runner.go` 的 reporting 阶段删除 `PushBranch` 调用，改为：

- 计算 `push_pending = gitutil.IsRemoteURL(repo.URL)`，写入 `SavePipelineResult` 的 `pushed=false`。
- 状态转 `waiting_review`。

`Store.ReviewPipelineDelivery` 在 approve 分支内，若 `push_pending` 为真，则同步调用 `agent.PushApprovedBranch(p)`（新函数，按 pipeline 的 worktree 目录与 repo URL 推任务分支），成功后写 `pushed=true`。reject 不推送。

`handlePipelineReview` 改为 `requireProject(c, "gate:confirm", projectOfPipeline(id))` + `pipelineAccess` 保留。前端 `PipelineDetail.vue` 的 approve/reject 用 `DeniedButton` 且 `canConfirm` 取 `gate:confirm`。

### 4.6 审核后 review agent（D6 延伸）

`AgentAutoReviewEnabled()` 为真时，`handlePipelineReview` 调 `Store.CreateReviewRun(pipelineID, projectID)`，并把 `ReviewRunID` 传给 `agent` 的 review 请求。`CreateReviewRun` 的状态流转补齐 `UpdateReviewRun` 与 audit。若 review 执行器不可用，记录 `failed` 状态并保留人工闸门，不阻塞审批。

### 4.7 待办队列（D7）

`GET /gates/pending` 返回行增加 `run_key`、`node_id`、`project_key`、`project_id`。
`goPending(p)` 改为 `router.push('/workflows?run=' + p.run_key + '&node=' + p.node_id)`。
`Workflows.vue` 消费 `?run=&node=`，自动展开对应 run 与 stage。

## 5. 前端约束

1. `PROJECT_SCOPED_LISTS` 增加 `/runs`、`/gates/pending`、`/stats/dashboard`、`/defect-drafts`、`/agent-dispatches`、`/chat/notifications`。
2. `PipelineDetail.vue`：`TERMINAL` 去掉 `waiting_review`，保持轮询；`Implementation.vue` 的 `LIVE` 纳入 `waiting_review`；`DefectDrafts.vue` 加 visibility-aware 轮询。
3. `Workflows.vue` 增加 `DeniedButton`「从此 gate 分叉」调 `branchNode`，展示分支血缘。
4. `Dashboard.vue` pending 卡补 error / denied / empty 三态。
5. `stores/project.ts` 的 `setProjectByKey` 缓存未命中时把 `currentProjectId` 归零。
6. `PipelineDetail.vue` approve/reject 用 `DeniedButton`；`backfill()` 后 `refreshNow()`。
7. 收敛后 `?tab` 双向同步与 Monaco diff 默认视图保持不变。

## 6. 验收标准（Given-When-Then）

- **AC1 项目边界**：Given 用户是 P0001 成员、非 sysadmin；When 请求 P0002 的 entity 详情、gate approve、defect draft confirm；Then 返回 `PERM_DENIED`，且不产生副作用。
- **AC2 Gate 归属**：Given 用户持全局 `gate:confirm` 但不是该 run 所属项目成员；When 调 `/runs/:id/nodes/B4/approve`；Then 403。
- **AC3 待办队列**：Given 全局项目选择 P0001；When 打开 `/workflows`、`/gates/pending`、`/stats/dashboard`；Then 只出现 P0001 的数据。
- **AC4 派发账本**：Given 一个走完 B1→B8 的 run 加一次 B5.5 派发；When 查 `/agent-dispatches?run_id=`；Then 至少 9 行，`stage` 与 `agent_id` 非空，`B5.5` 行的 `agent_id` ∈ {`woca`,`claude`}。
- **AC5 手工交付可审计**：Given 某 SR 无成功 pipeline；When 调手动交付；Then 审计含 `pipeline=0` 与操作人；When 查 `/agent-dispatches?stage=B5.5`；Then 该 SR 无派发记录，可被识别。
- **AC6 审核前不推送**：Given 远端 repo 的 pipeline 执行完成；When 状态为 `waiting_review`；Then `pushed=false` 且 `push_pending=true`，无任何远端推送。When 人工 approve；Then `pushed=true`。
- **AC7 审批人分离**：Given 用户只有 `entity:write`；When 调 `/pipelines/:id/review`；Then 403。Given 用户有 `gate:confirm` 且是项目成员；Then 通过。
- **AC8 Review dispatcher**：Given 自动审查开关开启；When approve；Then 存在一条 `ReviewRun` 与一条 `REVIEW` 派发记录，finding 仍走人工 draft 确认。
- **AC9 深链**：Given `/gates/pending` 的一条待办；When 点「去处理」；Then URL 带 `run`/`node` 且 `/workflows` 自动展开该 gate。
- **AC10 部门路由**：Given 用户属于 department 节点且节点绑定 gate role 与项目；When 打开 `/gates/pending`；Then 出现该角色该项目的待办。
- **AC11 回归**：`go test ./...`、`npm run test:unit`、`vue-tsc --noEmit`、`make lint-error-codes`、`npm run build`、`make build` 全通过；既有 8 道 gate、B7 验收环境、B8 checklist、两次 ops 生产确认不变。

## 7. 实施顺序

1. 项目边界根因（4.1）— 一处改动消除多个 P0。
2. Gate / run / 待办 / dashboard 收窄（4.1、4.7、5.1）。
3. 审核与推送（4.5）、审批人分离（4.5）、review dispatcher（4.6）。
4. 派发账本（4.3）、强制派发（4.4）、部门路由（4.2）。
5. 前端 HITL 一致性（5.2–5.6）。
6. 按 AC1–AC11 补测试并全量验证。

## 8. 明确不做

- 不引入多租户 Company 实体与租户隔离。
- 不把 B1–B8 的 LLM 节点改写成完整 ReAct agent；只登记派发身份与证据。
- 不实现部署执行、CI runner、真实邮件邀请、A10 时间回放、图谱 v2、E-8/E-9/E-10/E-12。这些属于后续周期，不阻塞本轮一致性裁决。

## 9. 实现状态（2026-12-16）

| AC | 状态 | 落点 |
|---|---|---|
| AC1 | 已实现 | `internal/server/server.go` `requireProject` 强制成员；`requireRunProject` 覆盖 7 个 gate/run 变更端点；`agent.go`/`features_handlers.go`/`projects_handlers.go` 创建与删除改用项目维 |
| AC2 | 已实现 | `internal/server/workflow_handlers.go` 全部 gate 决策改 `requireRunProject`；测试 `TestGateDecisionRequiresProjectMembership` |
| AC3 | 已实现 | `ListAllRunsScoped`、`ListPendingGateNodesScoped`、dashboard 收窄、sprint 旧分支收窄、`api/http.ts` 注入 6 个新端点；测试 `TestProjectScopedHumanQueues` |
| AC4 | 已实现 | `model.AgentDispatch` + `store/agent_dispatch.go` + `GET /api/agent-dispatches`；`workflow/engine.go` 每阶段、`agent.go` B5.5、`pipeline_delivery.go` REVIEW 写账本；`ExecutionOverview.vue` 展示；测试 `TestDispatchLedgerEndpoint` |
| AC5 | 已实现（按裁决） | `handleAdvanceFeature` 只允许 NextState；手动交付保留且仍写 `system_requirement.complete` 审计 |
| AC6 | 已实现 | `AgentPipeline.PushPending`；runner 不再 push；`pushApprovedPipeline` 在 approve 后推送；`MarkPipelinePushed`；`TestRunnerHappyPath` / `TestRunnerRetryAfterCodingFailure` 断言审核前未推送 |
| AC7 | 已实现 | `reviewGateCheck`（`gate:confirm` + 架构/开发角色 + 项目维）与派发人不得自审；`TestReviewGateRequiresGateConfirmRole` |
| AC8 | 已实现（创建与登记） | `dispatchApprovedReview` 创建 `ReviewRun` + REVIEW 派发；`UpdateReviewRun` 状态流转；draft 人工确认闸门不变 |
| AC9 | 已实现 | `Dashboard.goPending` 带 `run`/`node`；`Workflows.vue` 消费 `?run=&node=` 自动展开并选阶段 |
| AC10 | 已实现 | `OrgNode.GateRole`/`ProjectIDs`；`DepartmentGateRole`/`DepartmentProjectIDs`；`gateRoleAllowed` 与 `/gates/pending` 接入；`TestDepartmentGateRole` |
| AC11 | 已实现 | `go test ./...`、985 个 vitest、`vue-tsc`、`make lint-error-codes` (4/4)、`npm run build`、`make build`、`make test` 全通过 |

另补：chat 写工具的 `PolicyAllow` 覆盖被强制降级为 `PolicyAsk`（`agenttools/policy.go` + `chat_handlers.go`），消除策略级 HITL 旁路；`PipelineDetail.vue` 审批改 `DeniedButton` 且 `waiting_review` 不再停止轮询；`Workflows.vue` 增加 gate 分叉按钮；`stores/project.ts` 修复 key/id 错配。

**仍未覆盖**（不阻塞上述 AC，但四队若按最严口径复核会再提）：A10 时间回放、图谱 v2、E-8/E-9/E-10/E-12、真实邮件邀请、KB/chat 检索的项目隔离、A4 DDL diff 进 B3、worktree GC、`GET /healthz` 与上线证据联动、审计链访问日志、部门信息在卡片上的展示、前端 API 与 e2e 的补充覆盖。
