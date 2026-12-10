# 希望 woca engine 提供的能力

- 日期：2026-12-09
- 对象：`github.com/projanvil/woca/engine v0.1.0`（标签 `engine/v0.1.0`，提交 `4380395`）
- 用途：Sentia 把 woca engine 作为 runtime 唯一实现之前，需要上游补齐的能力
- 底座：`docs/investigation/2026-12-09-woca-engine-v0.1.0-runtime-investigation.md`

每条按同一格式写：本项目需要什么，woca engine 没有什么，希望 woca 提供什么。

## 1. 逐 token 流式输出

本项目需要：`/api/chat` 用 `model_delta` 推 SSE `delta` 事件。`internal/server/chat_handlers.go:228` 把 `OnDelta` 映射到 `send("delta", ...)`。

woca engine 没有：`EventType` 只有 `EventAssistant`、`EventUser`、`EventResult`（`engine/event.go:25`）。`runner.pump` 会把 `StreamCustom` 交给 render（`engine/runner/runner.go:270`）。`engine.Session.turn` 的 render 只处理 `StreamUpdates`（`engine/engine.go:270`），`streamWriter` 发出的文本 delta 与 `ReasoningDelta` 被丢掉。`Event.WireJSON()` 没有 delta 行。

希望 woca 提供：`EventModelDelta` 与 `EventReasoningDelta` 两个公开事件。`Session.turn` 把 `StreamCustom` 映射成事件。`WireJSON()` 输出对应的 stream-json 行。宿主不该靠 `ModelWrapper` 包 `ChatModel.Stream` 绕路。

## 2. 完整接管工具集与工具权限类别

本项目需要：`agenttools.BuildTools` 是唯一工具面。它把授权、审计、写预算烤进 wrapper（`internal/agenttools/tools.go:22`）。`WithPermissionMode("readOnly")` 要当安全基线。

woca engine 没有：`WithTools` 只把宿主工具追加到 18 个内建工具之后（`engine/options.go:81-84`、`engine/tools/default.go`）。没有 `WithoutBuiltinTools` 或替换工具集的选项。`tools.CategoryOf` 对未知工具名返回 `CatShell`（`engine/tools/registry.go:88-92`）。`ModeReadOnly` 只放行 `readOnly || CatMeta`（`engine/agent/approval.go:633`），所以 Sentia 自定义工具在该模式下全部被拒。`ToolGuard.Deny` 只跳过调用，工具仍暴露给模型（`engine/agent/approval.go:262`）。内建 Read、Glob、Web 工具也不走 Sentia 的 RBAC 与审计。

希望 woca 提供：`WithToolSet(...)` 完全替换工具集，或 `WithoutBuiltinTools()`。提供 `WithToolCategory(name, Category)` 或 `WithPermissionPolicy`，让宿主声明自定义工具的类别与 allow / deny / ask。宿主声明的类别必须进入 `CategoryOf` 的判定。

## 3. 跨请求、跨重启的确认流

本项目需要：`confirmation_request` 与 ConfirmCard。pending 确认存在 `ChatMessage.Events`。用户可以在另一个 HTTP 请求、另一个进程里批准。`docs/specs/2026-11-21-agent-tools-spec.md` §11 明确放弃 graph 暂停。

woca engine 没有：`WithInterruptHandler` 要求 `OnInterrupt` 同步返回 resume 值（`engine/interrupt.go`）。`WithCheckpointSaver` 可以注入持久 saver，但 `Session` 的公开方法只有 `Ask`、`Close`、`Events`。没有 `PendingInterrupts`、`Resume`，也没有导出 thread ID。同步 handler 只能阻塞等 channel。

希望 woca 提供：可持久化的 interrupt card ID。提供 `Session.PendingInterrupts()` 与 `Session.Resume(ctx, answer)`，或 `engine.Resume(ctx, saver, threadID, answer)`。恢复必须跨进程生效。

## 4. 会话 transcript 导出与重放

本项目需要：Sentia 把会话存在 DB `ChatMessage`。进程重启后要续聊。`ToolEvents` 要回放 `tool_start` / `tool_end`。

woca engine 没有：`Session.history` 是私有字段（`engine/engine.go:149`）。默认 `lgcheckpoint.NewMemorySaver()` 只在进程内（`engine/README.md:116`）。没有 `Transcript()` 或 `LoadTranscript()`。

希望 woca 提供：`Session.Transcript() []Message` 与 `Session.LoadTranscript([]Message)`。同时导出稳定的 checkpoint thread ID，让宿主把 DB 会话与 saver 对上。

## 5. 工具生命周期事件与自定义事件通道

本项目需要：SSE `tool_start`、`tool_end`（带 `denied`、`content`、`card`）、`citations`、`confirmation_request`、`done`、`error`。清单在 `internal/server/chat_handlers.go:139-252`。

woca engine 没有：公开事件只有 assistant / user / result。`EventPlugin` 的 `RunEventKind` 只有 `run_start`、`message`、`run_end`（`engine/plugin.go`），不能往事件流里送新事件。`ToolGuard.AfterTool` 只能回 feedback 字符串。`Event.WireJSON()` 是固定 shape。

希望 woca 提供：`EventToolStart` 与 `EventToolEnd`，带 run ID、耗时、denied、payload。提供 `EventCustom{Type, Data}` 或 `WithEventSink`，让宿主透传任意 SSE 事件。`WireJSON()` 要能序列化它们。

## 6. 单轮取消

本项目需要：用户中途停止时只结束当前轮。会话与 transcript 保留，后续 `Ask` 继续可用。

woca engine 没有：`turnCancel` 是私有字段（`engine/engine.go:152`）。取消只能调 `Session.Close()`，它会跑 session-end hooks 并把 `closed` 置 true（`engine/engine.go:111-129`）。

希望 woca 提供：`Session.CancelTurn()`，或让 `Ask` 返回带 `Cancel()` 的 handle。取消后 `Session` 保持可问。

## 7. 运行中预算与超时

本项目需要：`internal/execgov` 的 `wall_clock_seconds`、`idle_timeout_seconds`、`grace_period_seconds`（`docs/specs/2026-12-06-execution-governance-spec.md` §3）。ADR 0004 还要 `agent.max_budget_usd`。

woca engine 没有：`Options` 只有 `MaxTurns`、`MaxTokens`、`ThinkingBudget`（`engine/options.go`）。`runner.TokenBudget` 存在，但没有从 `Options` 暴露（`engine/runner/runner.go:50`）。`Result.Usage` 与 `Result.CostUSD` 是事后统计。`WOCA_SANDBOX_TIMEOUT_MS` 只管 sandbox 执行器。没有 idle 检测。

希望 woca 提供：`WithMaxCostUSD`、`WithWallClockTimeout`、`WithIdleTimeout`、`WithGracePeriod`。超限要中止当前轮并给出 `EventResult{Subtype:"error"}`。idle 检测要基于事件心跳。

## 8. 按会话注入系统提示

本项目需要：`b.agentSystemPrompt(u)` 按 `u.ActiveGroup` 与 `turn.Language` 生成完整系统提示。它包含 group persona、写规则、`GroundingPrompt(lang)`、evidence workflow（`internal/chatbot/agent.go:245-270`）。用户组与语言按会话变化。

woca engine 没有：`WithSystemPrompt` 写入 `Options.ExtraPrompt`，只是追加的一段（`engine/options.go:95`、`engine/agentbuild/phases.go:44`）。系统提示主体由 woca 内部的 `sysFor(ws, model)` 构造（`engine/agentbuild/build.go:137-146`）。`engine.Options` 不暴露 `SystemPromptFor`。`New` 一次装配，多会话共享同一套提示。

希望 woca 提供：`WithSystemPromptBuilder(func(ctx, ws) string)`，或 `Session.WithSystemPrompt(...)`。宿主必须能替换主体，并按自己的会话 key 缓存。

## 已具备，不列为需求

- `runws.With(ctx, ws)`（`engine/runws/runws.go`）已提供 per-session workdir。`Agent.systemPromptFor`、`tools/dir.go`、memory 都读它。上一轮把 per-session workdir 列为缺口，本轮更正。
- `WithChatModel`、`WithTools`、`WithSettingsStore`、`WithMemoryEngine`、`WithCheckpointSaver` 已提供宿主注入。
- `EventResult` 已带 `Usage` 与 `CostUSD`。缺的是事中中止，不是统计。

## 核验方式

```bash
GOWORK=off go doc github.com/projanvil/woca/engine
GOWORK=off go doc github.com/projanvil/woca/engine.Session
GOWORK=off go test ./...          # 45 个包全通过
gh api repos/ProjAnvil/WoCA/releases/tags/engine%2Fv0.1.0   # 404，只有附注标签
```

本轮没有修改 `go.mod`、`go.sum` 或 `internal/`。
