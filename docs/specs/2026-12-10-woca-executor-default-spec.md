# 编码执行器默认引擎切换规格

- 日期：2026-12-10
- 状态：已实现
- 依赖：`github.com/projanvil/woca/engine v0.4.1`（标签 `engine/v0.4.1`，提交 `fb4e89f`）
- 关联：`docs/adr/0004-agent-executor-and-runner.md`、`docs/adr/0007-woca-default-coding-executor.md`、`docs/investigation/2026-12-09-woca-engine-feature-requests.md`

## 1. 范围

改造对象只有 `agent.run`，即 `POST /api/pipelines` 下发到 `sentia-agent` 的编码执行。

不动 `internal/chatbot`、`internal/perception`、`internal/scvembed`、`internal/workflow`。

## 2. 决策

1. 默认执行器改成 `woca`。`claude` 保留为备选。
2. 系统设置 `agent.executor` 存系统默认值。值域 `woca` / `claude`。未存或非法值按 `woca`。
3. 项目覆盖存 `app_agent_settings`。项目值优先于系统值。空项目值表示跟随系统。
4. `POST /api/pipelines` 的 `body.Executor` 显式值优先。空值时按 `feature.ProjectID` 解析有效值。
5. `sentia-agent` 进程按 pipeline 的 `Executor` 字段逐个解析执行器。Runner 不再绑定单一 executor。
6. 进程模型不变。`woca engine` 嵌在 `sentia-agent` 子进程内，不进 API server。ADR 0004 决策 3 保留。

## 3. 引擎映射

`WocaExecutor` 实现 `internal/agent.Executor`。

| Executor 契约 | woca engine v0.2.3 |
|---|---|
| `Name()` | `"woca"` |
| `Available()` | 恒 true。纯 Go，无 CLI 探测 |
| `Run(ExecInput)` | `engine.New` + `Engine.Session` + `Session.Ask` |
| `Interrupt(pipelineID)` | `Session.CancelTurn()` |
| `ExecInput.SystemPrompt` | `engine.StaticPrompt(...)` 作为 `AgentSpec.Prompt` |
| `ExecInput.UserPrompt` | `Session.Ask(ctx, prompt)` |
| `ExecInput.Worktree` | `AgentSpec.Workdir` + `WithoutHostImports()` |
| `ExecInput.MaxTurns` | `LimitsSpec.MaxTurns` |
| `ExecInput.ResumeSessionID` | `WithThreadID` + `WithTranscript`（见第 3.1 节） |
| `ExecInput.OnEvent` | 事件流映射：`EventModelDelta` / `EventReasoningDelta` / `EventAssistant` / `EventUser` / `EventToolStart` / `EventToolEnd` / `EventCustom` / `EventInterrupt` |
| `ExecInput.OnSession` | `Session.ID()` 首轮通知 |
| `ExecResult` | `EventResult` 的 `Text` / `CostUSD` / `NumTurns` / `Usage` |
| `ExecInput.Plugins` | `plugins.LoadPlugin(p.Path).MCPSpecs` 汇入 `AgentSpec.MCPServers` |

工具面用 `engine.UseBuiltin()`。编码任务需要 Bash、Read、Write、Edit。`PermissionSpec.Mode` 用 `acceptEdits`。Bash 守卫复用 `canUseToolPolicy` 的判定逻辑，经 `ToolGuard` 实现。

`WithStreamDeltas()` 打开逐 token 事件。`WithEventSink` 把宿主事件桥到 `OnEvent`。`WithoutHostImports()` 关闭 `~/.woca` 与 `~/.claude` 导入，避免 runner 读宿主状态。它只丢弃宿主层；显式传入的 `Plugins`、`MCPServers`、`Prompt` 照常生效。

### 3.1 暂停续跑的 transcript 持久化

`WithThreadID` 只重设会话 ID，不恢复 `Session.history`。v0.2.3 的 engine 核心也不含文件 saver：`CheckpointDir` 单独使用仍是进程内 `MemorySaver`。因此续跑必须用 `WithTranscript`。

实现：每次 `Run` 结束前导出 `Session.Transcript()`，按 pipeline ID 写到 `<dataDir>/agent/transcripts/<id>.json`。下一轮带 `ResumeSessionID` 时读回，经 `WithTranscript` 播种历史。空 transcript 不覆盖已有文件，避免早期失败毁掉续跑状态。文件不在 worktree 内，不进 git diff。`sweepWorktrees` 随 worktree 保留期一起清理。

## 4. 设置与权限

| 端点 | 方法 | 权限 | 作用 |
|---|---|---|---|
| `/api/agent/executor` | GET | 登录用户 | 返回系统值、默认值、可选值、`can_edit` |
| `/api/agent/executor` | PUT | 系统管理员 | 写 `agent.executor` |
| `/api/projects/:id/agent-executor` | GET | 项目成员或管理员 | 返回系统值、项目值、有效值、来源、`can_edit` |
| `/api/projects/:id/agent-executor` | PUT | 系统管理员或项目管理员 | 写项目覆盖，空值清除 |

系统管理员判定：`u.IsAdmin || s.St.IsSysAdmin(u)`。
项目管理员判定：系统管理员或 `s.St.IsProjectAdmin(u, projectID)`。

写操作校验值域。非法值返回 400。审计键 `agent.executor.update`。

两个 GET 端点从通用 `feature:read` 读闸白名单放行，各自执行独立的读权限检查：系统端点要求登录，项目端点要求项目成员或管理员。GET 响应带 `can_edit`，前端不重复实现 RBAC。

## 5. 前端

- 系统级：`web/src/views/settings/General.vue` 新增卡片。下拉 `woca` / `claude`。仅系统管理员可编辑。
- 项目级：`web/src/views/ProjectDetail.vue` 新增卡片。下拉三值：跟随系统、`woca`、`claude`。仅项目管理员可编辑。
- 共用组件 `web/src/ui/settings/AgentExecutorCard.vue`。卡片读服务端的 `can_edit` 决定只读或可编辑。
- API client：`web/src/api/agentExecutor.ts`。
- i18n：`zh-CN.ts` 与 `en-US.ts` 新增 `settings.agentExecutor.*`；`parity.spec.ts` 加必需键断言。

## 6. 兼容性

- `langchain-golang` 从 v0.16.0 抬到 v0.16.2。`go build ./...` 已通过。
- `github.com/ProjAnvil/claude-agent-sdk-golang v0.2.176` 保留。
- `claude` 执行器行为不变。现有 `agent.cli_path` / `agent.model` / `agent.max_budget_usd` 保留。
- `Executors()` 空注册表时的 fallback 保留 `claude`，避免破坏未注入模型的测试路径。

## 7. 已知限制

- 续跑靠 `<dataDir>/agent/transcripts/<id>.json` 的 transcript 文件。数据目录被清空或迁移未带上该目录时，续跑退化为全新会话。`engine` 核心没有持久 checkpoint saver，interrupt 卡（HITL 暂停）跨进程恢复仍未接。
- `LimitsSpec` 没有成本上限。`ExecInput.BudgetUSD` 由 `execgov` 在 runner 外层治理，不传给 engine。不计划接入 `WithOutputTokenBudget`：当前无该需求（2026-12-10 决策）。
- 每任务临时 HOME 与网络白名单仍未实现。ADR 0004 的 P1 安全基线不受本次改造影响。
- 系统管理员可在设置里把默认改成 `claude`；此时 runner 侧仍需安装 Claude Code CLI。

## 8. 实施顺序

1. `go.mod` 引入 `woca/engine v0.2.3`，bump `langchain-golang v0.16.2`。已验证构建。
2. RED：`internal/agent/woca_test.go` 覆盖 `Name`、`Available`、事件映射、`Interrupt`。
3. GREEN：`internal/agent/woca.go`。
4. RED：设置存储与 API 测试。
5. GREEN：`model.AgentSetting`、`store/agent_executor_settings.go`、`server/agent_executor_handlers.go`。
6. 改派发解析与 runner 按 pipeline 解析执行器。`cmd/sentia/agent.go` 注册两个执行器并挂 `ResolveExecutor`。
7. transcript 持久化，保证暂停续跑恢复会话历史。
8. 前端组件、API client、i18n、测试。
9. 全量 `go test ./...`、`go vet ./...`、前端 `vitest` / `vue-tsc` / `vite build`。

## 9. v0.2.3 升级（2026-12-10）

- 依赖抬到 `v0.2.3`（标签 `engine/v0.2.3`，提交 `d1ac291`）。`engine/go.mod` 与 v0.2.2 一致，`langchain-golang v0.16.2` 不变。
- v0.2.3 修复 `WithoutHostImports()` 下的宿主插件泄漏。v0.2.2 的插件层仍从 `plugins.DefaultRoot()`，即 OS home，加载。v0.2.3 用 `resolveHostEnv(&opts).pluginsRoot()` 取根。无 home 时根为空，插件列表为空。Sentia 的隔离承诺自此成立。
- 显式输入不受影响。`opts.Plugins` 只喂 `eventObservers`。`opts.MCPServers` 是 `MergeMCPSpecsFrom` 的显式参数。两者都不走 `env.home`。
- 新增 `WithoutBuiltinTools()` 与 `NoBuiltinTools`：本执行器不启用。`Tools` 显式声明 `engine.UseBuiltin()`，两者互斥。编码任务需要 Bash、Read、Write、Edit。
- 新增 `MCPServerSpec.Optional`：本执行器不启用。插件 MCP 走 `MCPServers []string` 到 `ConnectMCP`。该路径对连接失败已是告警跳过，不阻断装配。`Optional` 只作用于 `ConnectMCPStructured`。
- `config.Normalize()` 移除 provider 白名单。宿主注入 `ChatModel` 时 provider 只作标签。校验移到 `BuildModel`。Sentia 无需改代码。

## 10. v0.2.4 与 kbcli v0.8.0 升级（2026-12-11）

- `woca/engine` v0.2.3 → v0.2.4（标签 `engine/v0.2.4`，提交 `6fe8eed`）。顶层 API 无变化。新增 SSE MCP transport：`mcp.NewSSE`、`NewSSEAuth`、`NewSSEAuthHeaders`、`agentbuild.MCPSSE`。`MCPServerSpec` 接受 `sse`。Sentia 走 `MCPServers []string`，无需改代码。
- `kbcli/engine` v0.7.0 → v0.8.0（标签 `engine/v0.8.0`，提交 `a5493bd`）。该版 `go.mod` 要求 `woca/engine v0.2.3` 与 `langchain-golang v0.16.2`。MVS 取 `v0.2.4`。`langchain-golang` 版本不变。
- kbcli v0.8.0 新增 `agent/woca.go` 的 `wocaBackend`。装配用 `woca.RunWithMessages`、`WithoutBuiltinTools()`、`HostTool(t, wtools.CatRead)`。`settings.go` 的 `agent` 枚举加 `woca`。`QueryOptions.Agent` 接受 `engine.AgentWoca`。
- **默认仍是 `react`**：`settings.go` 中 `agent` 的 Default 为 `"react"`。`answer.go` 注释写明 `""` 走 legacy react 路径。Sentia 的 `internal/kb/settings.go` 未覆盖 `agent`，KB 问答仍走 react。切到 woca 需显式设 `settings["agent"] = engine.AgentWoca`。
- pin 断言同步：`dependency_test.go`（kbcli v0.8.0、woca v0.2.4）、`redlines_test.go` 的 R9（kbcli v0.8.0）。

## 11. v0.3.0 升级（2026-12-11）

- `woca/engine` v0.2.4 → v0.3.0（标签 `engine/v0.3.0`，提交 `cdbee4d`）。`engine/go.mod` 与 v0.2.4 一致，`langchain-golang v0.16.2` 不变。
- **无阻塞性适配**。`Options.buildOptions` 新增校验：未注入 ChatModel 时要求 Provider 与 Name 非空。Sentia 的 `ModelSpec{Model: model}` 带 host-owned ChatModel，校验跳过。`resolveChatConfig` 从 `settings.None{}` 取默认 provider `anthropic`，Model 兜底 `claude-sonnet-4-5`，`config.Normalize()` 通过。
- 删除 provider：`config.ProviderGLM` / `ProviderDeepSeek`，以及 `settings` 的 GLM/DeepSeek key 与 secret。Sentia 全仓无引用。网关改用标准 provider 加 `--base-url`。
- 新增 `WithModelSpec`、`DefaultAnthropic`、`DefaultOpenAI`。Sentia 不使用。host 注入模型，provider 字符串只作标签。
- 行为变化：
  - `agent.New` 的 `RecursionLimit` 默认 100 → 200。`MaxTurns > 0` 时按下限 `MaxTurns*4+8` 推导。`LimitsSpec.MaxTurns` 成为权威上限。
  - Max-output-tokens escalator 现在对 `opts.ChatModel != nil` 禁用。v0.2.4 会为 host model 装配 escalator，截断恢复时可能换成 `DefaultAnthropic` 姿态。v0.3.0 修复。
  - `agent/stream.go` 合并 reasoning 的 `additional_kwargs`（`reasoning_content` / `reasoning`）。
- **model profile 已补齐**。`WocaExecutor` 新增 `ModelProfile func() engine.ModelSpec`。`cmd/sentia/agent.go` 用 `llm.ResolveProviderRecord(st, llm.FeatureChat)` 取 `Model`，设 `Provider: "openai"` 与 `Name: rec.Model`。`Run` 把 profile 的字符串字段合并进 `ModelSpec`，保留 host ChatModel 实例。不传 `APIKey`。registry 解析失败返回空 profile，不阻断派发。
- 验证：`go mod tidy`、`go build ./...`、`go vet ./...`、`go test ./... -count=1` 全绿。`woca_test.go` 新增 `TestWocaExecutorAppliesModelProfile`。

## 12. 缺陷登记 host tool（2026-12-11）

- 目标：把「缺陷登记」开放给 coding agent。chat 层的 `sentia_create_defect` 不适用。无人值守 pipeline 没有 chat user，没有 HITL 确认面，也没有每轮写预算。
- 新增 `internal/agent/defect_tool.go`：
  - `DefectDraft` 六个字段：Title、Severity、Description、Steps、Expected、Preconditions。
  - `DefectSink func(ctx, pipelineID, draft) (key, error)`。`DefectStore` 是窄接口，由 `*store.Store` 隐式满足。`NewDefectSink` 做适配。
  - `buildDefectTool(sink, pipelineID)` 用 `coretools.NewFunc` 造 `sentia_report_defect`。schema 全字符串，required 为 `title`。
  - tool 从不返回 error。缺 title、sink 为 nil、sink 失败都转成可操作文本。一次坏报告不中断编码轮次。
  - pipelineID 在装配时绑进闭包。不依赖 engine 内部的 ctx 传播。
- `WocaExecutor` 新增 `DefectSink`。`Run` 提前取 `PipelineIDFromContext`，`Tools` 从单个 `UseBuiltin()` 改为 decls 列表：
  - 有 sink 且有 pipelineID 时追加 `engine.HostTool(..., tools.CatWrite)`。
  - 否则不注册。缺陷必须锚定到一次派发。
  - `CatWrite` 在 `ModeAcceptEdits` 下自动放行（v0.3.0 `agent/approval.go:654-661`）。`UseBuiltin()` 与 `HostTool()` 可共存（`spec.go` 的 `toolPlanFor` 分两个 case）。
- `store.CreateAgentDefect`：
  - 从 `GetPipeline` 取 FeatureID 与 RepoID。`Source=agent`、`Status=open`、`CreatedBy=sentia-agent`。
  - severity 默认 `major`，非法值报错。空 title 报错。pipeline 不存在报错。
  - 按 `(pipeline_run_id, source='agent', title)` 幂等。重复报告返回已有 Key。
  - 事务里建 `Defect` 与一条 `"" -> open` 的 `DefectEvent`。Key 由 `keys.Register` 的 BeforeCreate 钩子发。
- `UpsertAutoDefect` 的查询加 `AND source = 'pipeline'`。两个自动来源共享 `pipeline_run_id`。同 title 时不能互相吸收。新增 `TestUpsertAutoDefectIsolatedFromAgentSource`。
- 前端 i18n 双语加 `defect.source.agent`。`web/src/api/defects.ts` 与 `model.Defect.Source` 注释同步。
- `cmd/sentia/agent.go` 用 `agent.NewDefectSink(st)` 装配。`internal/server/agent.go` 的实例只做 `Available()` 探测，不设 sink。
- 真实装配探针 `TestWocaDefectToolRealEngineAssembly` 验证 `UseBuiltin()` + `HostTool()` 在 v0.3.0 下能编译。fake session 不触发 `spec.Compile()`，该测试补上生产路径。
- 不在 `runnerPreamble` 加使用指引。preamble 会同时发给 claude 执行器，而 claude 没有该 tool。tool 的 description 是模型唯一的使用说明。专用审查 run 会在自己的 prompt 里显式要求登记。
- 验证：`go build ./...`、`go vet ./...`、`go test ./... -count=1` 全绿。前端 `vitest` 124 files / 947 tests、`vue-tsc --noEmit` 通过。

## 13. 审核通过后审查的 Phase 0（2026-12-11）

按 `docs/investigation/2026-12-11-post-approval-security-review-with-woca-engine.md` 的四条决策落地数据层与工具层。未派发 run。

- 模型：`model.ReviewRun`（`app_agent_review_runs`）、`model.DefectDraft`（`app_quality_defect_drafts`）、`model.DefectEvidenceItem`。`AgentPipeline.ResultHead` 补列，写入待 runner 接线。三个 model 进 `migrateBase` 的 AutoMigrate。
- 草稿是 topic 层。一条草稿挂 `evidence` JSON 数组，每项含 `file_line`、`rule_id`、`snippet`。`file:line` 不参与草稿去重。去重键 `(review_run_id, title)`（GORM 唯一索引 `idx_defect_drafts_run_title`）。重复报告按 `(file_line, rule_id)` 合并证据点。无证据点的结论不生成草稿。
- `store/defect_drafts.go`：`CreateDefectDraft`、`ListDefectDrafts`、`GetDefectDraft`、`ConfirmDefectDraft`、`RejectDefectDraft`，以及 `CreateReviewRun` / `GetReviewRun`。确认时插入 `Source=review` 的 `Defect` 与创建事件，并把证据渲染成 `Steps` 文本。不复用 `CreateDefect`（强制 `Source=manual`）。
- `internal/agent/defect_draft_tool.go`：`sentia_draft_defect` host tool，`DefectDraftSink` / `DefectDraftStore` / `NewDefectDraftSink`。schema 的 `evidence` 是数组；required 只有 `title`，让 handler 自己返回可操作文本。`DefectEvidence` 带 snake_case json tag，与 `model.DefectEvidenceItem` 对齐。
- `WocaExecutor` 新增 `DefectDraftSink` 与 `ReviewMode`。`ExecInput.ReviewRunID` 锚定审查 run。有 sink 且有 `ReviewRunID` 才注册 draft tool。`ReviewMode` 把权限切成 `ModeReadOnly` + `Rules.Allow=[sentia_draft_defect]`，内置 `Write` / `Edit` 被拒。编码 run 不设这些字段，行为不变。
- `internal/server/defect_drafts.go` + 三条路由：`GET /api/defect-drafts`、`POST /api/defect-drafts/:id/confirm`、`POST /api/defect-drafts/:id/reject`。确认与拒绝要 `defect:write`，列表走 `feature:read`。
- 未做：run 派发、确定性扫描器、`ModeReadOnly` 下系统提示与用户提示的参数化、主分支 ref 取证、公网漏洞库。
- 验证：`go build ./...`、`go vet ./...`、`go test ./... -count=1` 全绿。

## 14. 草稿证据卡片跳转代码库（2026-12-11）

把 Phase 0 的 `evidence` 从纯文本变成可点击的代码入口。本轮只改前端，不改后端。

- 证据里的 `file_line` 是**代码库相对路径 + 行号**，不是磁盘绝对路径。后端 `GET /repos/:id/file?path=` 用 `repoRoot(id)` + `sense.ReadRepoFile` 读本地代码库副本或 softlink。URL 只带相对路径与行号，不带 `~/.sentia/codebase` 之类的宿主目录。
- `web/src/ui/codeJump.ts`：`parseFileLine` 接受 `path`、`path:line`、`path:line-endLine`；去掉 `./` 与开头 `/`；拒绝 `..` 穿越。`codeJumpHref` 生成 `/materials/repos/<key>?tab=code&path=<encoded>&line=<n>`。`resolveCodeJump` 用 `keyOf('repo', id)` 解析 human key；解析失败返回 null。
- `web/src/api/defectDrafts.ts`：`DefectDraft` / `DefectEvidenceItem` 类型、三个 REST 封装、`parseEvidence`（坏 JSON 读 `[]`）。
- `web/src/ui/DefectDraftCard.vue`：一条草稿一个 topic 卡。每个证据点渲染成 `<a target="_blank" rel="noopener noreferrer">`，显示 `file_line`、`rule_id`、`snippet`。repo key 不可解析时降级为不可点击卡片。人工确认 / 拒绝按钮受 `defect:write` 控制，只在 `status=draft` 出现。
- `web/src/views/DefectDrafts.vue`：`/defects/drafts` 页。加载草稿 → 逐证据解析跳转 URL → 渲染卡片。状态筛选、确认、拒绝（二次确认）。`Defects.vue` 工具栏加「审查草稿」入口。
- `RepoDetail.vue`：读 `?path=` 与 `?line=`。有 `path` 时强制 `tab=code`，把 `initialPath` / `initialLine` 传给内联 `RepoBrowser`。
- `RepoBrowser.vue`：新增 `initialPath` / `initialLine`。文件列表到达后自动 `openFile(initialPath)`，`expandAncestors` 展开目录祖先使选中文件可见。`revealLine` 只在当前文件等于 `initialPath` 时生效；点其它文件不会把旧行号带过去。
- `CodeEditor.vue`：新增 `revealLine`。`revealLineInCenter` + `setPosition`，并用 `createDecorationsCollection` 加 `.code-jump-line` 整行高亮。只读模式没有 cursor 行高亮，装饰是唯一标记。
- 已知限制：浏览器读本地副本 **HEAD**，不按 `head_sha` 取证。草稿卡展示 `base_sha` / `head_sha` 并注明这一点。按 `head_sha` 读取需要给 file API 加 `rev` 参数（`git show <sha>:<path>`），属后端改动，本期不做。
- 验证：`vitest` 128 files / 973 tests、`vue-tsc --noEmit`、`go build ./...`、`go vet ./...`、`go test ./... -count=1` 全绿。刷新 `internal/webui/dist`（overlay，不删旧 hash 资产）。

## 15. 代码缺陷自动审查开关（2026-12-11）

- 位置：Settings → General，紧跟 `AgentExecutorCard`。该页已有 org-wide 派发执行器设置，同一 RBAC 面，无需新增 menu_registry 项。系统级，不做项目覆盖。
- 键 `agent.auto_review`，存 `sys_core_settings`，值域 `1` / `0`，默认 `0`（关）。`store.AgentAutoReviewEnabled()` 只认 `1`，未知值读为关。
- `GET/PUT /api/agent/auto-review` 返回 `{enabled, default, can_edit}`。PUT 要 `is_admin` 或 `IsSysAdmin`。GET 只要登录，已加入通用 `feature:read` 闸白名单。
- 通用 `PUT /api/settings` 加值域校验，防止绕过专用端点写非法值。
- `handlePipelineReview` 的 approve 分支读开关，开启时记 `pipeline.review.auto_review.requested` 审计。Phase 0 无 run 派发器，审计是唯一读取点与未来接线锚点。findings 仍按 D1 进草稿，人工确认后才成为正式缺陷。
- 前端 `AgentAutoReviewCard.vue` 即时生效：toggle 触发 PUT，失败回滚，成功 toast。`can_edit` 由服务端下发。i18n 双语加 `settings.agentAutoReview.*` 与 parity 必填键。
- 验证：Go build/vet/test 全绿；`vitest` 129 files / 978 tests；`vue-tsc --noEmit` 通过。刷新 `internal/webui/dist`（overlay 排除嵌套 `dist/`）。

## 16. v0.4.0 升级（2026-12-11）

结论：Sentia 无需功能性适配。只更新依赖 pin、声明、注释与文档。

- `woca/engine` v0.3.0 → v0.4.0（标签 `engine/v0.4.0`，提交 `16f48e0256223c237932cc0f6a73750ffd90e568`）。`engine/go.mod` 与 v0.3.0 一致，`langchain-golang v0.16.2` 不变。`go.sum` 只剩 v0.4.0 两条。
- 顶层 API 无新增、无删除、无签名变化。`engine.New`、`Session.Ask`、`UseBuiltin()`、`HostTool()`、`ModelSpec`、`AgentSpec`、`PermissionSpec`、`WithTranscript`、`WithThreadID` 全部保持兼容。
- 变更文件共 10 个：`spec.go`、`complete.go`、`agentbuild/toolplan.go`、`agentbuild/build.go`、`tools/registry.go`、`README.md`，以及 4 个测试文件。

逐条核对与 Sentia 的关系：

| v0.4.0 变化 | Sentia 是否触及 |
|---|---|
| `Use("Skill")` 选择 skills 子系统的 agent-built 工具；`selectableAgentTools`；`toolPlanFor` 把 `Skill` 路由到 `ToolPlan.AgentTools` | 否。Sentia 只用 `UseBuiltin()`（whole-layer case），该分支未改 |
| `ToolPlan.AgentTools`、`skillToolBound`、`toolFilterFor` 放行所选名字 | 否。Sentia 不设 `AgentTools`；`plan.All` 且未 Omit `Skill` 时 `skillToolBound` 为 true，与 v0.3.0 行为一致 |
| `agentbuild/build.go` 的 available-skills manifest 改为条件注入 | 否。Sentia 用 `engine.StaticPrompt` 传自己的系统提示；skills 子系统不加载 |
| `tools/registry.go` 的 `categoryByName` 新增 `"Skill": CatMeta` | 否。这只是权限分类查表。`tools/default.go` 与 v0.3.0 逐字节相同，默认工具层不变，`Skill` 不是 registry 成员 |
| `engine.Complete` 拒绝 session-plane inert options（`completeInertOptions`） | 否。Sentia 不调用 `Complete`，只走 `Engine.Session` + `Session.Ask` |

- 复核了真实装配测试 `TestWocaDefectToolRealEngineAssembly`。该测试调 `AgentSpec.Compile()`，覆盖 `UseBuiltin()` + `HostTool()` 的生产工具计划。v0.4.0 下仍通过，证明 whole-layer 与 host tool 共存未受影响。
- 同步更新：`internal/kbengine/dependency_test.go` 的 woca pin 断言、`THIRD_PARTY_NOTICES.md` 版本号、`cmd/sentia/agent.go` 与 `internal/agent/woca.go`、`internal/agent/woca_assembly_test.go` 的版本注释。历史章节与调研文档中的 v0.3.0 事实陈述保留。
- 验证：`go build ./...`、`go vet ./...`、`go test ./... -count=1` 全绿。

## 17. v0.4.1 升级（2026-12-12）

结论：Sentia 无需功能性适配。v0.4.1 是 issue #4 的装配生命周期修复，顶层 API 不变。

- `woca/engine` v0.4.0 → v0.4.1（标签 `engine/v0.4.1`，提交 `fb4e89feae9bfa62cc414019bc5968df2107698c`）。`engine/go.mod` 未变，`GoModSum` 与 v0.4.0 相同（`h1:fjJLuOd/7O/Ff1787XtcsDqYrFB4HPeSabujHeG+Z00=`），`langchain-golang v0.16.2` 不变。模块 sum 为 `h1:UuaOPWy2Vt096h0gYJbFdMMS8zIU3LjQCQqfcYZ0FBA=`。
- 变更文件共 7 个：`agentbuild/build.go`、`agentbuild/mcpspec.go`、`websearch/router.go`、`README.md`、`hostplane_mcp_test.go`、`websearch/router_test.go`，新增 `agentbuild/mcpspec_test.go`。engine 包根源码无改动。

逐条核对与 Sentia 的关系：

| v0.4.1 变化 | Sentia 是否触及 |
|---|---|
| `BuildAgent` 失败时用 `fail()` 释放已获取的 teardown 资源 | 受益。`engine.New` 调 `BuildAgent`，失败路径不再泄漏 client、sandbox 与 sink |
| MCP client 归 assembly 所有，`Engine.Close` 统一释放；rebuild 不再泄漏 stdio 子进程 | 受益。`WocaExecutor.Run` 每次 `engine.New`，结束时调 `engine.Close` |
| websearch `SetEventHook` 用 `sync.Once` 只装一次；`router.go` 全局 `eventHook` 加 `sync.RWMutex` | 受益。消除并发 assembly 的数据竞争 |
| `ConnectMCPStructured` 并行拨号、先全量 `Validate`、硬失败时关闭已连接 client | 否。Sentia 用 `WithMCPServers` 的 legacy 字符串路径，不用 `WithMCPServerSpecs` |
| `MCPServerSpec.ConnectTimeout` 新增字段，零值沿用调用方 deadline | 否。新增可选字段，向后兼容；Sentia 不构造该结构 |

- `engine.New` 内部确实调用 `agentbuild.BuildAgent`（`engine.go:71`）。上述生命周期修复对嵌入式宿主生效，不是只在 woca 二进制里生效。
- 同步更新：`go.mod` / `go.sum`、`internal/kbengine/dependency_test.go` 的 pin 断言、`THIRD_PARTY_NOTICES.md`、README 双语、`docs/product/*`、`cmd/sentia/agent.go` 与 `internal/agent/woca*.go` 的版本注释。第 16 节的历史事实陈述保留。
- 验证：`go build ./...`、`go vet ./...`、`go test ./... -count=1`、`make lint-error-codes`、`npx vitest run`、`npx vue-tsc --noEmit`。
