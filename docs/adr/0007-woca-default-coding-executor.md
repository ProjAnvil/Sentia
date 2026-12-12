# ADR 0007：编码执行器默认改为 woca engine（覆盖 ADR 0004 决策 1）

- 状态：已接受
- 日期：2026-12-10
- 关联：`docs/adr/0004-agent-executor-and-runner.md`、`docs/specs/2026-12-10-woca-executor-default-spec.md`、`docs/investigation/2026-12-09-woca-engine-feature-requests.md`

## 背景

ADR 0004 决策 1 定 `claude-agent-sdk-golang` 为主执行器。理由有三：插件格式兼容、skills/hooks/MCP 一等公民、CLI 承载预算与沙箱。

调研发现两个变化。

第一，`woca/engine v0.2.3` 补齐了 v0.1.0 的能力缺口。新增事件流、`ToolDecl` 工具治理、`AgentSpec` 声明式装配、`Transcript` 导出、`CancelTurn`、超时与预算上限。详见 `docs/investigation/2026-12-09-woca-engine-feature-requests.md`。

第二，`claude-agent-sdk-golang` 带来 CLI 版本 pin 与 Anthropic 锁定。ADR 0004 已把这两项列为负面风险。纯 Go 引擎可移除 runner 侧 CLI 依赖。

范围只限 `agent.run`，即派发写代码的编码执行。chatbot、perception、scvembed、workflow 不在本次决策内。

## 决策

1. **默认执行器改为 `woca/engine v0.2.3`**。`claude-agent-sdk-golang` 降为备选。此条覆盖 ADR 0004 决策 1。ADR 0004 决策 2、3、4 保留：接口可插拔、独立 `sentia-agent` 进程、DB 轮询队列。
2. **依赖从远程 tag `engine/v0.2.3` 引入**。不用 `replace`。`langchain-golang` 抬到 `v0.16.2`，即 v0.2.3 要求的版本。
3. **系统管理员与项目管理员可在设置里选择引擎**。系统默认值存 `sys_core_settings` 的 `agent.executor`。项目覆盖存 `app_agent_settings`。值域 `woca` / `claude`，默认 `woca`。
4. **解析顺序固定**：请求显式 `body.Executor` > 项目覆盖 > 系统默认 > `woca`。解析结果冻结进 pipeline 行的 `Executor` 字段。runner 按该字段逐任务解析执行器。后续改设置不改写已派发任务。
5. **进程模型不变**。`woca engine` 嵌在 `sentia-agent` 子进程内。API server 只探测可用性，不装配引擎。
6. **暂停续跑用 transcript 持久化**。`WithThreadID` 只重设会话 ID，不恢复历史。每轮 `Run` 导出 `Session.Transcript()` 写到 `<dataDir>/agent/transcripts/<id>.json`。下一轮用 `WithTranscript` 播种。文件随 worktree 保留期清理。

## 备选方案

- **保持 claude 为默认，woca 只做备选**：零迁移成本。但 CLI pin 与锁定风险不减。否决。
- **woca 作为所有 runtime 的唯一实现**：workflow 状态机、外部进程、Python/Node 运行时形态不同，接口不等价。否决。
- **把引擎嵌进 API server**：省一个进程。崩溃面、资源面、令牌面与 API 服务耦合。ADR 0004 决策 3 已否决。
- **用 engine 的持久 checkpoint saver 做续跑**：v0.2.3 的 engine 核心只有进程内 `MemorySaver`。文件 saver 在 woca 二进制装配层，embedder 拿不到。改用 transcript 文件。

## 后果

- 正面：runner 侧不再必须安装 Claude Code CLI；默认引擎无外部进程依赖；接口可插拔带来运行时可切换；管理员可按项目灰度回退到 claude。
- 负面/风险：
  - 选 `claude` 的项目仍需 CLI。CLI 版本 pin 风险从全局降级为按项目。
  - transcript 文件依赖数据目录留存。数据目录清空后，续跑退化为全新会话。
  - engine 的 interrupt 卡跨进程恢复未接。Sentia 的暂停是取消式，不依赖该机制。
  - 成本上限仍由 `execgov` 在 runner 外层治理。`LimitsSpec` 没有成本字段。不接入 `WithOutputTokenBudget`：当前无该需求（2026-12-10 决策）。
  - 每任务临时 HOME 与网络白名单仍未实现。ADR 0004 的 P1 安全基线不受影响。
- 后续：观察 woca 在真实编码任务的成本与轮次；等 engine 提供公开文件 saver 后，可替换 transcript 方案。

## 版本升级

2026-12-10：依赖抬到 `v0.2.3`（标签 `engine/v0.2.3`，提交 `d1ac291`）。决策不变。v0.2.3 修复 `WithoutHostImports()` 下的宿主插件泄漏。新增的 `WithoutBuiltinTools()` 与 `MCPServerSpec.Optional` 不适用于本执行器。详见规格第 9 节。

2026-12-11：依赖抬到 `v0.2.4`（标签 `engine/v0.2.4`，提交 `6fe8eed`），同时接入 `kbcli/engine v0.8.0`。顶层 API 无变化。kbcli 该版内置 woca 后端选项，默认仍为 `react`。详见规格第 10 节。

2026-12-11：依赖抬到 `v0.3.0`（标签 `engine/v0.3.0`，提交 `cdbee4d`）。模型改为显式指定；host 注入 ChatModel 的路径不受校验影响。删除 GLM/DeepSeek provider。`RecursionLimit` 默认改为 200。详见规格第 11 节。

2026-12-11：新增缺陷登记 host tool。`sentia_report_defect` 只对有 sink 与 pipeline 身份的 woca run 开放。`store.CreateAgentDefect` 以 `Source=agent` 落库，按 `(pipeline, title)` 幂等。`UpsertAutoDefect` 加来源过滤，隔离两个自动来源。claude 执行器不受影响。详见规格第 12 节。

2026-12-11：落地审核通过后审查的 Phase 0。新增 `sentia_draft_defect` host tool 与 `DefectDraft` 草稿表，findings 先进草稿由人工确认。`WocaExecutor.ReviewMode` 用 `ModeReadOnly` + 显式 allow 放行草稿 tool，仓库保持只读。新增 `ReviewRun` 与 `ResultHead`。未派发 run，未接扫描器。详见规格第 13 节。

2026-12-11：草稿证据卡片可跳转代码库。前端新增 `/defects/drafts` 人工确认页与 `?path=&line=` 深链；`RepoBrowser` 自动打开文件，`CodeEditor` 高亮目标行。证据地址是代码库相对路径，读 `repoRoot(id)` 的本地副本 HEAD，不按 `head_sha` 取证。ADR 0005 的主分支只读约束不变。详见规格第 14 节。

2026-12-11：依赖抬到 `v0.4.0`（标签 `engine/v0.4.0`，提交 `16f48e0`）。顶层 API 不变，Sentia 无功能性适配。v0.4.0 让 `Use("Skill")` 选择 skills 入口点，并让 `Complete` 拒绝 session-plane 选项；本执行器只用 `UseBuiltin()` + `HostTool()`，不调用 `Complete`。默认工具层逐字节不变。决策不变。详见规格第 16 节。

2026-12-12：依赖抬到 `v0.4.1`（标签 `engine/v0.4.1`，提交 `fb4e89f`）。顶层 API 不变，Sentia 无功能性适配。该版修复 issue #4 的装配生命周期：`BuildAgent` 失败时释放已获取资源，MCP client 交由 `Engine.Close` 统一回收，websearch 全局 event hook 加 `sync.Once` 与 `RWMutex` 消除并发竞争，`ConnectMCPStructured` 改为并行拨号。`engine.New` 走 `BuildAgent`，因此本执行器直接受益。新增的 `MCPServerSpec.ConnectTimeout` 是可选字段；Sentia 用 legacy `WithMCPServers` 字符串路径，不构造该结构。决策不变。详见规格第 17 节。
