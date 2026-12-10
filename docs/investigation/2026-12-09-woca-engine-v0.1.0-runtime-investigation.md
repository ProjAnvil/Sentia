# WoCA engine/v0.1.0 作为 Sentia runtime 唯一实现的调研

- 日期：2026-12-09
- 状态：调研阶段，未改动任何构建文件
- 调研对象：`https://github.com/ProjAnvil/WoCA/releases/tag/engine%2Fv0.1.0`
- 关联：`docs/adr/0004-agent-executor-and-runner.md`、`docs/specs/2026-11-21-agent-tools-spec.md` §11、`docs/specs/2026-12-06-execution-governance-spec.md`

## 1. 结论

技术上可接入。现在不能定为唯一实现。

原因有三：

1. 引擎缺少对外暴露的逐 token 事件。Sentia 的 SSE 契约以 `model_delta` 为主。
2. 引擎强制注入 18 个内建工具。Sentia 的 RBAC、审计、写预算只包住自己的 manifest 工具。
3. 唯一实现的范围未定。工作流状态机与独立 `sentia-agent` 进程都不属于会话式 agent 循环。

建议先做接入 spike，再按范围分批替换。保留 `docs/adr/0004` 的进程隔离决策，直到有新的 ADR 覆盖它。

## 2. 发布物核验

该 URL 是附注标签页，不是 GitHub Release 对象。

| 项 | 实测值 |
|---|---|
| `gh api .../releases/tags/engine%2Fv0.1.0` | 404 |
| GitHub Release 列表 | 只有 `v0.2.0`、`v0.1.0` |
| `v0.2.0` 发布时间 | 2026-12-09T02:46:46Z |
| `v0.1.0` 发布时间 | 2026-08-18T04:55:04Z |
| 本标签 assets | 0 |
| 标签对象 | `08cfa9f2a3f7c9c14c0b8ef42ece118aa03ae75e` |
| 指向提交 | `4380395b1336b83f6fcc5fc43aa06716d4f2a26a` |
| 提交信息 | `fix(engine): finish the module split's test relocation` |
| 提交时间 | 2026-12-09 11:27:01 +0800 |
| 发布说明来源 | 附注标签的 tag message |

标签 message 全文：

```
woca engine v0.1.0 — the embeddable agent engine as its own module

First release of github.com/projanvil/woca/engine as a standalone Go
module: the engine/session shape (New assembles once, Session converses),
host-part options (WithChatModel/WithTools/WithCheckpointSaver/
WithMemoryEngine/WithSettingsStore), built-in zero-dependency defaults
(none-posture settings, in-memory memory engine, in-process checkpoint
saver), and the host-implementable type-alias surface. The import closure
carries no LadyM, sqlite, pgx, or prometheus.
```

注意：`v0.2.0` 的正式 Release 说明已经描述同一个可嵌入引擎。模块标签在它之后 41 分钟才切出。

模块可从 Go 代理解析：

- 路径 `github.com/projanvil/woca/engine`
- 版本 `v0.1.0`
- Sum `h1:FDjutNgIP9nk1q4utzuZdsUwr4cNuslRr5Yi46srGXU=`
- Origin：`Subdir: engine`，`Hash: 4380395...`，`Ref: refs/tags/engine/v0.1.0`

## 3. 依赖与兼容性验证

在 `/tmp/sentia-probe` 做独立编译验证。Go 1.27.4，`langchain-golang v0.16.0`，`woca/engine v0.1.0`。

| 检查 | 结果 |
|---|---|
| `GOWORK=off go build ./...` | 通过 |
| 宿主工具类型 | `agenttools.BuildTools` 返回 `[]coretools.Tool`，可直接传给 `engine.WithTools` |
| 宿主 settings | `engine.SettingsNone` 可实现 `engine.SettingsSource` |
| 引擎模块 `GOWORK=off go test ./...` | 45 个包全 `ok`，约 14 秒 |
| 引擎模块规模 | 4.0 MB，385 个 `.go`，217 个测试文件，非测试代码 37233 行 |
| 编译闭包 | 无 LadyM、sqlite、pgx、prometheus、moby、nats |
| 许可证 | 两侧均为 MIT，同一组织 |

版本对齐：

- 引擎 `go 1.26.4`。Sentia `go 1.27.4`。Sentia 更高，兼容。
- 两侧 `langchain-golang v0.16.0` 完全一致。工具、消息、模型接口无需适配层。
- `engine/go.mod` 仍声明 `langgraph/checkpoint/sqlite v0.3.9` 与 `modernc.org/sqlite v1.64.0`。
- `go mod why` 显示 sqlite 只被 `engine/agent.test` 引用。
- 标签说明的「导入闭包无 sqlite」在编译图上成立。
- 宿主 `go.sum` 仍会写入 10 行 sqlite/modernc 校验和。它们不参与编译。

MVS 会抬升或新增 Sentia 的间接依赖：

| 依赖 | Sentia 现值 | 接入后 |
|---|---|---|
| `golang.org/x/image` | v0.47.0 | v0.48.0 |
| `golang.org/x/time` | v0.15.0 | v0.16.0 |
| `github.com/spf13/pflag` | v1.0.10 | v1.1.0 |
| `github.com/mattn/go-isatty` | v0.0.20 | v0.0.24 |
| `goquery` / `cascadia` / `zerolog` | 无 | 新增 |

接入后需要跑一次全量回归，并更新 `THIRD_PARTY_NOTICES.md`。

## 4. 引擎 API 与宿主契约

装配模型：`New` 一次，`Session` 多次，`Ask` 一轮。

| API | 语义 |
|---|---|
| `engine.New(ctx, opts...)` | 装配一次，返回 `*Engine` |
| `eng.Session(ctx)` | 开一个会话，会话间并发安全 |
| `s.Ask(ctx, prompt)` | 返回 `<-chan Event`，每轮以 `EventResult` 收尾 |
| `Engine.Close` / `Session.Close` | 释放装配 / 结束会话，可重复调用 |
| `Query` / `NewSession` | 一次性会话，Close 同时释放 engine |
| `ErrSessionClosed` / `ErrAskInProgress` | 一个会话同时只允许一轮流 |

公开事件只有三类：`EventAssistant`、`EventUser`、`EventResult`。`Event.WireJSON()` 与 `woca -p --output-format stream-json` 对齐。没有 delta 事件类型。

宿主可注入的部件：

- `WithChatModel(language.ChatModel)`
- `WithTools(...coretools.Tool)`
- `WithSettingsStore(settings.Source)`
- `WithMemoryEngine(memory.Engine)` / `WithoutMemory()`
- `WithCheckpointSaver(lgcheckpoint.Saver)`
- `WithInterruptHandler(func(Interrupt) (any, error))`
- `WithPlugins(...Plugin)` / `WithTelemetry(...TelemetrySink)` / `WithSandbox(endpoint, key)`
- `WithPermissionMode`、`WithMCPServers`、`WithMaxTurns`、`WithAllowCommands`、`WithDenyCommands` 等

零值默认：

| 部件 | 默认 |
|---|---|
| settings | none posture，默认值，不落盘，无密钥 |
| memory | `memory.InMemory`，进程内 |
| checkpoint | `lgcheckpoint.NewMemorySaver()`，进程内 |
| model | 无，必须由宿主给 provider 字符串或 `WithChatModel` |
| interrupt | 全部拒绝，fail-closed |

插件面有 `EventPlugin`、`ToolGuard`、`ModelHook`、`ModelWrapper`。`alias_contract_test.go` 用源码扫描钉死别名集合。公共 API 漂移会让该测试失败。宿主可实现的接口通过 type alias 导出，例如 `engine.MemoryEngine`、`engine.SettingsSource`。

## 5. Sentia 现有 runtime 清单

| 位置 | 实现 | 形态 |
|---|---|---|
| `internal/chatbot/agent.go` | `agents.CreateAgent` + `StreamEvents` | 会话式 agent，逐 token SSE |
| `internal/scvembed/agent.go` | 无工具 `agents.CreateAgent` | 一次性文档生成 |
| `internal/perception` | `language.ChatModel` + MCP 工具 | 感知 agent |
| `internal/agent/claude.go` | `claude-agent-sdk-golang` | Claude CLI 执行器 |
| `cmd/sentia/agent.go` | 注册 `NewClaudeExecutor` | 独立 `sentia-agent` 进程 |
| `internal/workflow/engine.go` | `smallnest/langgraphgo` | 八步状态机加四个人工闸门 |
| `internal/execgov` | 策略治理 | 管 `agent.run`、`scv.*`、`kbcli.*`、`tool.*` |

关键约束：

- `docs/adr/0004` 明确否决「agent 嵌入 Sentia 服务器进程」。理由是崩溃面、资源面、令牌面耦合。
- 该 ADR 要求执行器加载 `.claude-plugin/marketplace.json` 格式的 skills、hooks、MCP、子 agent、沙箱、预算。
- `docs/specs/2026-11-21-agent-tools-spec.md` §11 留了「双 graph 运行时统一（独立战役）」。
- chatbot 的 v2 确认流没有 graph 暂停。pending 确认存在 `ChatMessage.Events`，重启天然可答。
- `internal/llm.Provider` 是原始 HTTP 抽象。`internal/perception.NewChatModelForFeature` 已经产出 `language.ChatModel`。`WithChatModel` 可直接复用。

## 6. 差距与风险

### 6.1 逐 token SSE 事件缺失

`agent.Agent.modelNode` 把文本 delta 作为 `StreamCustom` 发出。`Session.turn` 的 render 只处理 `StreamUpdates`。公开 `EventType` 没有 delta。接入后现有 `/api/chat` 的首字延迟会退化成整段返回。

可行缓解：宿主用 `WithChatModel` 加 `ModelWrapper` 包住 `ChatModel.Stream`。在 wrapper 内把 chunk 推到 Sentia SSE。代价是宿主侧再写一套流转发，并验证 `BindTools` 每次重绑后的 wrapper 顺序。

根治方案：上游新增公开 delta 事件类型。v0.1.0 没有。

### 6.2 内建工具绕过 Sentia 治理

`tools.defaultTools` 固定注入 18 个工具。包含 Bash、Read、Write、Edit、Glob、Grep、LSP、WebFetch、WebSearch、AskUserQuestion、EnterPlanMode、ExitPlanMode。`Options` 没有关闭内建工具的开关。`ExtraTools` 只能追加。

`WithPermissionMode("readOnly")` 会拒绝写与 shell 工具。读与 web 内建工具仍可见。它们不走 `agenttools` 的授权、审计、写预算包装。

可行缓解：用 `ToolGuard` 插件拒绝非 manifest 工具名，并用 `WithDenyCommands` 封死 Bash。需要先做 spike 验证工具名集合与闸门顺序。

### 6.3 人在环路与重启

引擎的 interrupt 由 `OnInterrupt` 同步返回 resume 值。Sentia 的 ConfirmCard 跨 HTTP 请求，决策可能隔分钟，且必须跨进程重启存活。

三条路：

1. 沿用 v2 模式。自定义 `sentia_request_write` 工具只返回 pending，不产生副作用。轮次结束后宿主落 ConfirmCard。批准后用新 `Ask` 播种 transcript。这条路与引擎默认 checkpoint 无冲突。
2. `OnInterrupt` 阻塞等 channel。goroutine 会挂住。超时、取消、重启都会留下悬挂状态。
3. 宿主提供持久化 `Saver` 并新增公开 resume API。v0.1.0 没有该 API。

建议选 1。

### 6.4 checkpoint 与会话生命周期

默认 saver 只在进程内。引擎没有把 Sentia 的 DB 会话映射成 `Session` 的公开接口。Sentia 重启后 `Session` 内存 transcript 会丢。需要宿主自己把 `ChatMessage` 重放成 `Ask` 的输入，或提供持久 saver。

### 6.5 范围外的两套执行形态

`internal/workflow` 是状态机，不是 agent 循环。`langgraphgo` 的八步闸门无法由 `engine.Session.Ask` 直接表达。`sentia-agent` 是独立进程，由 ADR 0004 定下。把两者都算进「唯一实现」，等于同时替换编排语义与进程模型。

### 6.6 版本成熟度

- 模块首个版本，标签在今天切出。
- 没有 GitHub Release 对象，没有 assets，没有 changelog。
- 没有外部消费者历史可查。
- API 契约有源码级守卫，但 v0.1.0 未承诺 semver 稳定。
- 接入需按提交 hash 或等正式 Release 再钉版本。

## 7. 落地路径

阶段 0：接入 spike。不进主干。

1. 用 scripted `ChatModel` 在 Sentia 内起一个 `Engine`。
2. 验证 `WithChatModel` + wrapper 能否恢复 `model_delta`。
3. 验证 `ToolGuard` 能否挡住全部内建工具。
4. 验证 `Session` 到 DB 会话的映射与重启重放。
5. 跑一次全量 `go test ./...` 与 e2e chat 套件。

阶段 1：替换进程内 agent 循环。范围是 chatbot、scvembed、perception。保留 `internal/workflow` 与 `cmd/sentia/agent.go`。

阶段 2：单独评估编码执行器。若替换，让 `sentia-agent` 子进程内嵌引擎，而不是把引擎放进 API 服务器。需要新 ADR 覆盖 0004 的插件生态与 CLI pin 决策。

阶段 3：收敛后删掉 `agents.CreateAgent` 与 `claude-agent-sdk-golang` 的重复依赖，更新 `THIRD_PARTY_NOTICES.md`。

准入条件：`runtime` 范围书面确认；SSE 契约不变；ADR 更新；API surface freeze 检查（`docs/adr/0006`）。

## 8. 待确认问题

1. 「runtime 唯一实现」是否只指进程内 agent 循环？还是包含 workflow 状态机与 `sentia-agent` 执行器？
2. `/api/chat` 的逐 token `model_delta` 是否必须保持？
3. 是否允许放弃 Claude CLI 插件生态？这会影响 ADR 0004。
4. 版本钉法用 commit hash，还是等正式 Release 对象？
5. 内建工具是否需要全部禁用？若需要，接受 `ToolGuard` 方案还是要求上游加开关？

## 9. 复现命令

```bash
# 标签与提交
git ls-remote --tags https://github.com/ProjAnvil/WoCA.git
git clone --depth 1 --branch engine/v0.1.0 https://github.com/ProjAnvil/WoCA.git /tmp/woca-engine-v010
git -C /tmp/woca-engine-v010 cat-file -p 08cfa9f2a3f7c9c14c0b8ef42ece118aa03ae75e

# 模块解析
GOWORK=off go mod download -json github.com/projanvil/woca/engine@v0.1.0

# 独立测试与依赖闭包
cd /tmp/woca-engine-v010/engine
GOWORK=off go test ./...
GOWORK=off go list -deps ./... | grep -Ei "sqlite|pgx|prometheus|ladym|modernc"

# 宿主编译验证
cd /tmp/sentia-probe
GOWORK=off go mod tidy
GOWORK=off go build ./...
```

本轮没有修改 `go.mod`、`go.sum` 或任何 `internal/` 文件。新增文件只有本报告。
