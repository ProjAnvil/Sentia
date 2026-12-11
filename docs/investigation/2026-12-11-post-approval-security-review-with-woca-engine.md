# 人工审核通过后派发 woca engine 做代码安全审查的可行性调研

- 日期：2026-12-11
- 状态：调研结论，未进入实现
- 范围：只研究可能性。本轮不写代码。
- 关联：`docs/investigation/2026-12-11-aoa-post-merge-continuous-review-research.md`、`docs/investigation/2026-12-11-sentia-coding-runtime-post-completion-review-shapes.md`、`docs/specs/2026-12-10-woca-executor-default-spec.md`

## 1. 结论

技术上可行。woca engine 能承担审查执行。现有 pipeline 机制不能直接复用。

三条核心判断：

1. 用户要的是审核**通过后**的审查。已有文档推荐形态 A，即审核门**前置**审查。两者触发点不同。形态 A 的结论不能直接搬用。
2. approve 会把 pipeline 写进终态 `success`。同时写入 `finished_at`。审查只能作为旁路任务运行。
3. 本轮已实现 `sentia_report_defect` host tool。审查 findings 已有落库通道。这项能力让闭环成本下降一档。

需要五项适配，才能把审查跑起来：

- 新增 `ReviewRun` 实体。审查不复用 `AgentPipeline` 的状态机。
- 参数化 `WocaExecutor` 的权限模式、系统提示、用户提示。
- 补 `AgentPipeline.ResultHead`。终态 commit SHA 现在没有存。
- 审查结果按 SHA 与 file:line 去重。
- 明确 egress 白名单。依赖漏洞扫描要访问漏洞库。

不需要 aoa。不需要 GitHub webhook。不需要合并动作。

## 2. 触发点的事实

`internal/server/agent.go:750-789` 是唯一的人工 gate。

`handlePipelineReview` 的顺序固定：

1. `require(c, "entity:write")` 验权。
2. `ReviewPipeline(id, approve, comment, by)` 写审核结论。
3. `AdvanceFeature(p.FeatureID, "in_test", ...)` 推 feature 状态。
4. `Audit` 记 `pipeline.review`。

`internal/store/agent.go:354-371` 的 `ReviewPipeline` 是原子条件更新：

```text
WHERE id = ? AND status = 'waiting_review'
UPDATE status = 'success' | 'rejected',
       review_comment, review_by, finished_at = Now()
```

approve 之后没有中间状态。`finished_at` 已落库。feature 已推进到 `in_test`。

因此审查产物**不能**回退 gate。审核结论已提交。审查 findings 只能登记缺陷，或输出审查卡。产品红线保持：AI 结论只做输入，不自动改 gate 状态。

这条约束与形态 A 相反。形态 A 让审查改变 approve/reject 的输入。审核通过后的审查不改变任何已提交的决策。

触发源建议取 `pipeline:<id>:success`。挂载点放在 `handlePipelineReview` 的 approve 分支末尾。派发必须异步。审核请求不能被审查耗时拖住。

## 3. woca engine 的审查能力核验

### 3.1 工具集够用

`WocaExecutor` 用 `engine.UseBuiltin()` 装配整套内置工具。已核验 v0.3.0 `tools/registry.go` 的类别表：

| 工具 | 类别 | 审查用途 |
| --- | --- | --- |
| `Read` | CatRead | 读变更行窗口 |
| `Glob` / `Grep` / `ListDir` | CatRead | 定位危险 API 与共享状态 |
| `Bash` | CatShell | 跑扫描器与 race 测试 |
| `Write` / `Edit` | CatWrite | 审查 run 应禁用 |

`wocaBashGuard`（`internal/agent/woca.go:125-139`）只拦两类命令：git push 到非任务分支、云元数据地址。`go test -race`、`gosec`、`govulncheck`、`semgrep` 都能执行。

### 3.2 沙箱可复用

`internal/execgov/command.go` 的 `(*Supervisor).RunCommand` 提供超时、进程组、8 KiB 输出截断、事件流。`CommandInput` 带 `Kind`、`RefID`、`Policy`、`Dir`、`Env`。

`runner.go` 已把 `Policies = execgov.NewSettingsProvider(st)` 与 `EventSink` 接好。审查 run 可复用同一套治理配置。

`docs/specs/2026-11-11-agent-execution-layer-spec.md` 明确排除沙箱容器。现有 execgov 只有进程级控制。egress 网络白名单仍是缺口。

### 3.3 权限模式需要反转

当前 `WocaExecutor.Run` 硬编码 `config.ModeAcceptEdits`。编码任务需要自动放行文件写入。审查任务需要相反姿态。

`engine/options.go:135-140` 的 `PermissionSpec` 有四个字段：`Mode`、`Rules`、`AllowCommands`、`DenyCommands`。

v0.3.0 `agent/hostplane_permission_test.go:77` 已验证一条关键规则：

```text
ModeReadOnly + declared CatWrite + Rules.Allow = [toolName] -> allow
```

也就是：

- 审查 run 设 `Mode: config.ModeReadOnly`。
- 内置 `Write` / `Edit` 被拒。
- `Rules.Allow` 里显式放 `sentia_report_defect`。
- `HostTool(..., tools.CatWrite)` 仍能写平台缺陷。

这条机制让「只读代码 + 只写缺陷」成立。不需要新权限模式。

### 3.4 缺陷登记通道已就绪

本轮实现把 `sentia_report_defect` 注册为 woca host tool。链路如下：

```text
coding agent -> buildDefectTool -> DefectSink -> store.CreateAgentDefect
                                              -> Source=agent, PipelineRunID=pipelineID
                                              -> 同 (pipeline, title) 幂等
```

审查 run 可复用整条链路。需要把 `pipelineID` 换成 `ReviewRun` 的锚点。两种做法：

- 复用 `pipelineID`。审查结果挂回原 pipeline。缺陷溯源简单。
- 引入独立 `review_run_id`。需要给 `Defect` 加列，或复用 `PipelineRunID` 并扩 `Source=review`。

推荐后者。审查 findings 与编码 agent 的发现应分开统计。`UpsertAutoDefect` 已按 `source = 'pipeline'` 限定查询。新来源不会污染测试失败的去重键。

## 4. 三类审查的具体做法

### 4.1 代码安全审查

确定性扫描先行。LLM 只复核结构化结果。

| 目标 | 工具 | 输出 |
| --- | --- | --- |
| Go 危险模式 | `gosec -fmt=json` | G 规则 + file:line |
| 多语言注入 | `semgrep --json` | 规则命中 + 代码片段 |
| Python | `bandit -f json` | 严重度 + 置信度 |
| 密钥硬编码 | `gitleaks` 或 semgrep 规则 | 文件路径 + 命中行 |

LLM 复核四类问题：输入未校验、鉴权缺失、反序列化、路径穿越与 SSRF。仓库内容不可信。README、注释、文件名、commit message 都可能带注入指令。代码只能以工具返回的数据形式进入上下文。

### 4.2 漏洞审查

| 目标 | 工具 | 前置条件 |
| --- | --- | --- |
| Go 依赖 CVE | `govulncheck -json ./...` | 漏洞库可达 |
| 多生态依赖 | `osv-scanner` / `trivy` | 锁文件存在 |
| 供应链 | `npm audit` / `pip-audit` | 对应生态 |

`govulncheck` 走调用图。它比纯版本匹配精度高。误报少。

egress 白名单是硬门槛。漏洞库默认走公网。要么允许指定域名，要么在 Sentia 侧维护本地镜像。当前 execgov 没有网络策略。

### 4.3 并发安全审查

这类问题最依赖组合手段。单一工具无法覆盖。

| 层次 | 手段 | 能力边界 |
| --- | --- | --- |
| 动态 | `go test -race ./...` | 只覆盖执行到的路径。需要 CGO |
| 静态 | `go vet`、`staticcheck` | 覆盖已知模式。缺失锁保护难判 |
| 语义 | LLM 读代码 | 给候选 findings。不能证明正确性 |

LLM 应重点看五类位置：

- 共享变量的读写。含包级变量与闭包捕获。
- `sync.Mutex` / `sync.RWMutex` 的加锁范围。
- channel 的发送、接收、关闭归属。
- goroutine 的启动点与退出条件。
- `context.Context` 的取消传播。含超时与泄漏。

`go test -race` 的产出应作为证据。没有 race 报告不代表没有竞争。结论必须标注「静态候选」或「动态复现」。

Java 与 Python 仓库要换工具链。Java 可用 SpotBugs 与 ErrorProne。Python 可用 `pytest` 并发插件。工具链需在目标仓库内可用。Sentia 不应在审查 run 里安装依赖。

## 5. 现有 pipeline 机制不能直接复用

| 项 | 现状 | 审查 run 的需要 |
| --- | --- | --- |
| 状态机 | `waiting_review -> success` 终态 | 独立 `queued/running/done/failed` |
| `finished_at` | approve 时已写入 | 审查有自己的起止时间 |
| `buildSystemPrompt` | 拼 Spec 与 Plan 快照 | 审查提示词。含 SHA、范围、证据要求 |
| `UserPrompt` | 硬编码「按 plan 逐任务实施」 | 「只读审查，不修改文件，登记缺陷」 |
| `Permission.Mode` | 硬编码 `ModeAcceptEdits` | `ModeReadOnly` + 显式 allow |
| `RepoHead` | 下发时 HEAD | 需要 `ResultHead` 终态 SHA |
| worktree | 默认保留 14 天 | 按 SHA 取证，不依赖目录 |
| `PushBranch` | 推 `sentia/feature-*` | 审查 run 不做任何推送 |

`RepoHead` 的缺口最硬。`model.AgentPipeline` 只存下发时 HEAD。审查必须绑定最终 commit。证据否则会漂移。

建议把参数化做成 `WocaExecutor` 的可选字段，不改 `Executor` 接口。编码 run 保持原值。审查 run 传入覆盖值。`ExecInput` 也可以承载这些覆盖项。两种做法都不破坏 claude 备选引擎。

## 6. 推荐的派发形态

新增 `ReviewRun` 实体。字段建议：

| 字段 | 说明 |
| --- | --- |
| `id` / `key` | 主键与人类键 |
| `pipeline_id` | 触发来源 |
| `repo_id` / `feature_id` | 锚点。从 pipeline 继承 |
| `base_sha` / `head_sha` | 取证范围 |
| `trigger` | `post_approval` |
| `status` | `queued/running/done/failed` |
| `scanner_result` | 结构化扫描输出 |
| `findings` | LLM 复核后的条目 |
| `executor` | 固定 `woca` |
| `budget` / `started_at` / `finished_at` | 预算与时间 |

执行顺序固定：

1. approve 分支末尾写一行 outbox 事件。
2. `sentia agent` 进程领取。宿主仍是独立进程。
3. 按 `head_sha` 建 pinned worktree。
4. 跑确定性扫描器。输出结构化 JSON。
5. woca engine 复核扫描结果与变更行窗口。
6. 审查 agent 调 `sentia_report_defect` 登记确认的 findings。
7. 生成审查卡。挂到 pipeline 详情页。
8. 不改 pipeline 状态。不改 feature 状态。

woca engine 进程内执行。API server 不承载审查负载。ADR 0004 决策 2 与 3 保持。

## 7. 证据模型与去重

每条 finding 必须带齐五件：

| 字段 | 来源 |
| --- | --- |
| `base_sha` | `RepoHead` |
| `head_sha` | `ResultHead`（待补） |
| `rule_id` | 扫描器规则号。LLM 结论用 `llm:<类别>` |
| `file:line` | 扫描器输出或行窗口 |
| `evidence` | 扫描器 JSON 片段或命令输出尾部 |

去重键建议 `(pipeline_id, head_sha, rule_id, file, line)`。

无 SHA 或无 file:line 的结论标 `unverified`。`unverified` 不落正式缺陷。这条规则沿用已有文档的产品红线。

`store.UpsertAutoDefect` 的 `verified -> open` 重开规则可推广到 review 来源。复查时发现旧问题仍存在，就重开缺陷。

## 8. 人工确认与红线

审核已通过。审查 findings 的处理只有两条路：

- 登记为 `Source=review` 的缺陷。由缺陷生命周期承接。
- 输出审查卡。供发布决策参考。

审查不能做四件事：

1. 不能把 `success` 改回 `waiting_review`。
2. 不能回退 `AdvanceFeature` 的 `in_test`。
3. 不能自动合并，也不能推送分支。
4. 不能修改仓库文件。

第 4 条由 `ModeReadOnly` 保证。第 1 至 3 条由 `ReviewRun` 不写 pipeline 状态保证。

若未来要「审查不通过就打回」，那需要产品决策。它等于重新开一个 gate。本轮不设计。

## 9. 风险与门槛

| 风险 | 影响 | 缓解 |
| --- | --- | --- |
| 仓库内容注入 | LLM 被诱导改结论或外泄 | 代码以数据形式返回。prompt 只收 SHA 与路径 |
| 扫描器不可信输出 | 大段输出挤占上下文 | execgov 8 KiB 截断。只传结构化 JSON |
| 漏洞库需要公网 | egress 不可控 | 补域名白名单。或维护本地镜像 |
| `-race` 假阴性 | 结论被误读为无竞争 | 标注「静态候选」与「动态复现」 |
| 误报率高 | 缺陷库被噪声灌满 | 确定性扫描先行。LLM 只做排序与归因 |
| `ResultHead` 缺失 | 证据漂移 | 先在 `SavePipelineResult` 补列 |
| worktree 14 天清理 | 复查取证失败 | 按 SHA 从本地 clone 取证 |
| 扫描器未安装 | run 直接失败 | 预检工具链。缺失时降级为纯 LLM 审查 |

`docs/product/security-and-limits.md` 已记录远端 LLM 会收到代码片段。审查 run 会放大这一点。需要在项目设置里给审查开关。

## 10. 分阶段路径

Phase 0：补 `ResultHead`。补 `ReviewRun` 表。补 i18n 的 `source=review`。不派发任何 run。

Phase 1：只跑确定性扫描器。产出审查卡。不接 woca engine。用 20 条历史 pipeline 统计误报率。

Phase 2：接入 woca engine。参数化权限模式与提示词。审查 agent 复核扫描结果。findings 走 `sentia_report_defect`。

Phase 3：补并发专项。加 `go test -race` 与语义检查清单。区分静态候选与动态复现。

Phase 4：补 egress 白名单，接 `govulncheck` / `osv-scanner`。做复查与 `verified -> open` 重开。

Phase 5：视误报率决定是否做定时全库哨兵。此时才评估 aoa。

Phase 1 与 Phase 2 覆盖用户提出的三类审查。aoa 全程不必引入。

## 11. 需要用户拍板的事项

1. 审查 findings 是自动建正式缺陷，还是先进草稿由人工确认。本调研默认自动建 `Source=review` 缺陷，因为 `sentia_report_defect` 已具备幂等与溯源。
2. 是否允许审查 run 访问公网拉漏洞库。这决定 Phase 4 能否做完整漏洞审查。
3. 是否保留 ADR 0005「主分支零变更」。本方案不触碰主分支，默认保留。
4. 「审查不通过是否打回」是否需要。需要则另开 gate 设计。

## 12. 证据索引

| 结论 | 位置 |
| --- | --- |
| 人工 gate 顺序 | `internal/server/agent.go:750-789` |
| approve 原子写终态 | `internal/store/agent.go:354-371` |
| `RepoHead` 不是结果 SHA | `internal/model/types.go:941` |
| 缺陷登记 host tool | `internal/agent/defect_tool.go`、`internal/agent/woca.go` |
| `CreateAgentDefect` 幂等与溯源 | `internal/store/defects.go` |
| `UpsertAutoDefect` 来源隔离 | `internal/store/defects.go:244-292` |
| `PermissionSpec` 四字段 | woca engine v0.3.0 `options.go:135-140` |
| readOnly 下 allow host tool | woca engine v0.3.0 `agent/hostplane_permission_test.go:77` |
| `ModeAcceptEdits` 放行 CatWrite | woca engine v0.3.0 `agent/approval.go:654-661` |
| Bash guard 只拦 push 与元数据 | `internal/agent/woca.go:125-139`、`internal/agent/claude.go:375-397` |
| execgov 命令治理 | `internal/execgov/command.go:42-55` |
| 形态 A 至 E 与底座选型 | `docs/investigation/2026-12-11-sentia-coding-runtime-post-completion-review-shapes.md` §7-8 |
| 审查执行层与不可信输入边界 | `docs/investigation/2026-12-11-aoa-post-merge-continuous-review-research.md` §6 |
| 主分支零变更 | `docs/adr/0005`、`docs/specs/2026-11-11-agent-execution-layer-spec.md` §3 |
