# 人工审核通过后派发 woca engine 做代码安全审查的可行性调研

- 日期：2026-12-11
- 状态：调研结论 + Phase 0 已实现（2026-12-11 19:15）。Phase 1-5 未实现。
- 范围：先研究可能性，再实现 Phase 0 的数据层、草稿 tool 与人工确认 API。不派发 run。
- 决策：2026-12-11 用户拍板四条，见 §11。本文按决策重写。
- 关联：`docs/investigation/2026-12-11-aoa-post-merge-continuous-review-research.md`、`docs/investigation/2026-12-11-sentia-coding-runtime-post-completion-review-shapes.md`、`docs/specs/2026-12-10-woca-executor-default-spec.md`

## 1. 结论

技术上可行。woca engine 能承担审查执行。现有 pipeline 机制不能直接复用。

三条核心判断：

1. 用户要的是审核**通过后**的审查。已有文档推荐形态 A，即审核门**前置**审查。两者触发点不同。形态 A 的结论不能搬用。
2. approve 会把 pipeline 写进终态 `success`。同时写入 `finished_at`。审查只能作为旁路任务运行。
3. 审查对主分支是**只读访问**，不是变更。ADR 0005「主分支零变更」保留。审查产出缺陷草稿。人类据此决定是否发起变更。

四条已定约束：

- findings 先进草稿，人工确认。审查 tool 建草稿，不建正式缺陷。
- 不建公网漏洞库方案。依赖漏洞审查只用仓库内数据与本地工具。
- 审查不通过视为拒绝。
- 审查只访问主分支，不写主分支。

需要五项适配。Phase 0 已落地数据层与工具层：

- 新增 `ReviewRun` 实体。不复用 `AgentPipeline` 状态机。已实现。
- 新增 `DefectDraft` 草稿实体与人工确认入口。已实现。
- 参数化 `WocaExecutor` 的权限模式。`ReviewMode` 与 `DefectDraftSink` 已实现。系统提示与用户提示的参数化仍待 Phase 2。
- 补 `AgentPipeline.ResultHead`。已实现，写入待 runner 接线。
- 草稿按 `(review_run_id, title)` 去重。`file:line` 只作证据点，不参与去重。已实现。

不需要 aoa。不需要 GitHub webhook。不需要合并动作。不需要公网漏洞库。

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

因此审查产物**不能**回退 gate。审核结论已提交。审查只写草稿与审查卡。产品红线保持：AI 结论只做输入，不自动改 gate 状态。

审查不通过记为 `rejected`。`rejected` 是 `ReviewRun` 的结论，不是 pipeline 的状态。它不把 `success` 改回 `waiting_review`，也不回退 `in_test`。人类看审查卡与草稿，再决定是否发起变更。

触发源取 `pipeline:<id>:success`。挂载点放在 `handlePipelineReview` 的 approve 分支末尾。派发必须异步。审核请求不能被审查耗时拖住。

## 3. woca engine 的审查能力核验

### 3.1 工具集够用

`WocaExecutor` 用 `engine.UseBuiltin()` 装配整套内置工具。已核验 v0.3.0 `tools/registry.go` 的类别表：

| 工具 | 类别 | 审查用途 |
| --- | --- | --- |
| `Read` | CatRead | 读变更行窗口 |
| `Glob` / `Grep` / `ListDir` | CatRead | 定位危险 API 与共享状态 |
| `Bash` | CatShell | 跑扫描器与 race 测试 |
| `Write` / `Edit` | CatWrite | 审查 run 应禁用 |

`wocaBashGuard`（`internal/agent/woca.go:125-139`）只拦两类命令：git push 到非任务分支、云元数据地址。`go test -race`、`gosec`、`semgrep` 都能执行。

### 3.2 沙箱可复用

`internal/execgov/command.go` 的 `(*Supervisor).RunCommand` 提供超时、进程组、8 KiB 输出截断、事件流。`CommandInput` 带 `Kind`、`RefID`、`Policy`、`Dir`、`Env`。

`runner.go` 已把 `Policies = execgov.NewSettingsProvider(st)` 与 `EventSink` 接好。审查 run 可复用同一套治理配置。

`docs/specs/2026-11-11-agent-execution-layer-spec.md` 明确排除沙箱容器。现有 execgov 只有进程级控制。不建公网漏洞库后，egress 白名单不再是本方案的前置条件。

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
- `Rules.Allow` 里显式放草稿 tool 名。
- `HostTool(..., tools.CatWrite)` 仍能写草稿表。

这条机制让「只读代码 + 只写草稿」成立。不需要新权限模式。

### 3.4 草稿通道与已实现工具的差异

本轮已实现 `sentia_report_defect`。链路如下：

```text
coding agent -> buildDefectTool -> DefectSink -> store.CreateAgentDefect
                                              -> Source=agent, Status=open
                                              -> 同 (pipeline, title) 幂等
```

该 tool 落的是**正式缺陷**。它不满足决策 1。

审查 run 不能复用这条链路。需要独立的草稿通道：

| 项 | 编码 agent | 审查 run |
| --- | --- | --- |
| tool 名 | `sentia_report_defect` | `sentia_draft_defect`（设计名） |
| 落库表 | `app_quality_defects` | 独立 `app_quality_defect_drafts` |
| 状态 | `open` | `draft` |
| 人工确认 | 无 | 有。确认后才转正式缺陷 |
| 来源 | `agent` | `review` |

草稿表与正式缺陷表物理隔离。草稿不进缺陷列表。人工确认入口是新 API 与新 UI，本轮不实现。

项目已有独立草稿先例：`UpsertDesignDraft`（`internal/store/designs.go`）让 AI perception 产 `draft` 行，人类再确认。`DefectDraft` 沿用这个形状，不侵入 `Defect` 状态机。

`UpsertAutoDefect` 已按 `source = 'pipeline'` 限定查询。草稿表不共享 `pipeline_run_id` 键空间。测试失败的去重不受影响。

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

### 4.2 漏洞审查（不接公网库）

用户已定：先不建立公网漏洞库的方案。

本阶段只做仓库内可判定项：

| 目标 | 手段 | 边界 |
| --- | --- | --- |
| 依赖版本清单 | 读 `go.sum` / lock 文件 | 只列版本，不判 CVE |
| 危险依赖模式 | semgrep 规则匹配 | 只覆盖已知调用点 |
| 已知危险 API | `gosec` G 规则 | 不等同 CVE 库 |
| 硬编码凭据 | `gitleaks` 本地规则 | 不联网 |

`govulncheck`、`osv-scanner`、`trivy`、`npm audit`、`pip-audit` 都依赖外部漏洞库。本阶段不接。Phase 4 移除。若未来开放，需要单独立项并重评网络策略。

结论必须标注「本地规则命中」。不得写成「CVE 已确认」。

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
| 状态机 | `waiting_review -> success` 终态 | 独立 `queued/running/passed/rejected/failed` |
| `finished_at` | approve 时已写入 | 审查有自己的起止时间 |
| `buildSystemPrompt` | 拼 Spec 与 Plan 快照 | 审查提示词。含 SHA、范围、证据要求 |
| `UserPrompt` | 硬编码「按 plan 逐任务实施」 | 「只读审查，不修改文件，产出草稿」 |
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
| `base_ref` | 主分支 ref。只读访问用 |
| `trigger` | `post_approval` |
| `status` | `queued/running/passed/rejected/failed` |
| `verdict_reason` | 拒绝理由。`rejected` 时必填 |
| `scanner_result` | 结构化扫描输出 |
| `draft_ids` | 本次产出的草稿 id 列表 |
| `executor` | 固定 `woca` |
| `budget` / `started_at` / `finished_at` | 预算与时间 |

`DefectDraft` 字段建议：`id`、`review_run_id`、`pipeline_id`、`repo_id`、`feature_id`、`base_sha`、`head_sha`、`title`、`severity`、`description`、`evidence`（JSON 数组）、`status`（`draft/confirmed/rejected`）、`confirmed_by`、`created_at`。

一条草稿是一个 topic。`evidence` 数组装多个证据点。每个证据点含 `file:line`、`rule_id`、输出片段。`file:line` 不是草稿的列。缺陷可以跨多个文件与多段代码。

执行顺序固定：

1. approve 分支末尾写一行 outbox 事件。
2. `sentia agent` 进程领取。宿主仍是独立进程。
3. 读 `refs/heads/<BaseBranch>` 取 pinned SHA。只读访问，不 checkout 写、不推送。
4. 按 `head_sha` 建 pinned worktree。
5. 跑确定性扫描器。输出结构化 JSON。
6. woca engine 复核扫描结果与变更行窗口。
7. 审查 agent 调 `sentia_draft_defect` 写草稿。不写正式缺陷。
8. 生成审查卡。挂到 pipeline 详情页。
9. 审查不通过写 `status=rejected` + `verdict_reason`。
10. 不改 pipeline 状态。不改 feature 状态。不写主分支。

woca engine 进程内执行。API server 不承载审查负载。ADR 0004 决策 2 与 3 保持。

## 7. 证据模型与去重

分两层。缺陷草稿是 topic 层。证据点是 `file:line` 层。一条草稿挂多个证据点。

草稿必带四件：

| 字段 | 来源 |
| --- | --- |
| `base_sha` | `RepoHead` 或主分支 pinned SHA |
| `head_sha` | `ResultHead`（待补） |
| `title` / `description` | LLM 归纳的 topic |
| `evidence` | 一到多个证据点 |

证据点必带 `file:line`、`rule_id`、输出片段。`rule_id` 取扫描器规则号，LLM 结论用 `llm:<类别>`。

草稿去重键 `(review_run_id, title)`。同一审查 run 同一 topic 只留一条草稿。`file:line` 不参与去重。同一 topic 跨多个文件与多段代码时，证据点合并进 `evidence` 数组，不拆成多条草稿。

`evidence` 为空或缺少 SHA 的结论标 `unverified`。`unverified` 不生成草稿。这条规则沿用已有文档的产品红线。

`store.UpsertAutoDefect` 的 `verified -> open` 重开规则只作用于正式缺陷。草稿确认走 `ConfirmDefectDraft`，直接插入 `Source=review` 的 `Defect` 与一条创建事件。不复用 `CreateDefect`，因为它强制 `Source=manual`。也不复用 upsert。

## 8. 人工确认与红线

审核已通过。审查 findings 的处理只有两条路：

- 生成 `DefectDraft`。人类确认后转正式缺陷。
- 输出审查卡。人类据此决定是否发起变更。

「发起变更」指新 pipeline、新 worktree 或人工修复。审查 run 自己不发起。

审查不通过记为 `rejected`。`rejected` 不回退 gate。它把拒绝理由与草稿交给人类。人类决定是否打回，或是否修复。

审查不能做五件事：

1. 不能把 `success` 改回 `waiting_review`。
2. 不能回退 `AdvanceFeature` 的 `in_test`。
3. 不能自动合并，也不能推送分支。
4. 不能修改仓库文件。
5. 不能写主分支，也不能写正式缺陷表。

第 4 条由 `ModeReadOnly` 保证。第 1、2、3 条由 `ReviewRun` 不写 pipeline 状态保证。第 5 条由草稿表隔离保证。

主分支的准确语义：审查**访问**主分支 ref 取 pinned SHA。访问是 `git show` / `git rev-parse` 一类只读操作。变更是 merge、push、commit。ADR 0005 `G-AE1` 禁止后者。本方案只做前者。

## 9. 风险与门槛

| 风险 | 影响 | 缓解 |
| --- | --- | --- |
| 仓库内容注入 | LLM 被诱导改结论或外泄 | 代码以数据形式返回。prompt 只收 SHA 与路径 |
| 扫描器不可信输出 | 大段输出挤占上下文 | execgov 8 KiB 截断。只传结构化 JSON |
| 无 CVE 库 | 依赖漏洞覆盖不全 | 结论标「本地规则命中」。不写 CVE 已确认 |
| `-race` 假阴性 | 结论被误读为无竞争 | 标注「静态候选」与「动态复现」 |
| 误报率高 | 草稿队列被噪声灌满 | 确定性扫描先行。LLM 只做排序与归因 |
| 草稿无人确认 | findings 长期悬空 | 草稿卡进审核页。设过期与清理 |
| `ResultHead` 缺失 | 证据漂移 | 先在 `SavePipelineResult` 补列 |
| worktree 14 天清理 | 复查取证失败 | 按 SHA 从本地 clone 取证 |
| 扫描器未安装 | run 直接失败 | 预检工具链。缺失时降级为纯 LLM 审查 |

`docs/product/security-and-limits.md` 已记录远端 LLM 会收到代码片段。审查 run 会放大这一点。需要在项目设置里给审查开关。

## 10. 分阶段路径

Phase 0：**已完成**。补 `ResultHead`，补 `ReviewRun` 与 `DefectDraft` 表，补草稿确认 API 与 `sentia_draft_defect` host tool，补 `WocaExecutor.ReviewMode`。不派发任何 run。

Phase 1：只跑确定性扫描器。产出审查卡与草稿。不接 woca engine。用 20 条历史 pipeline 统计误报率与草稿接受率。

Phase 2：接入 woca engine。参数化权限模式与提示词。审查 agent 复核扫描结果。findings 走 `sentia_draft_defect`。

Phase 3：补并发专项。加 `go test -race` 与语义检查清单。区分静态候选与动态复现。接 `passed/rejected` 结论。

Phase 4：草稿确认闭环。人工确认转正式缺陷。复查时重开 `verified` 缺陷。

Phase 5：视误报率决定是否做定时全库哨兵。此时才评估 aoa。

Phase 4 原计划接 `govulncheck` / `osv-scanner`。用户已否决公网漏洞库方案，该计划移除。若未来开放，单独立项。

Phase 1 与 Phase 3 覆盖用户提出的三类审查。aoa 全程不必引入。

## 11. 决策记录（2026-12-11）

用户拍板四条。本文按此重写。

| 编号 | 决策 | 落点 |
| --- | --- | --- |
| D1 | findings 先进草稿，人工确认。审查 tool 新建草稿，不建正式缺陷 | §3.4、§6、§8、§10 |
| D2 | 先不建立公网漏洞库的方案 | §4.2、§9、§10 |
| D3 | 不是对主分支发起变更，而是对主分支发起访问。建缺陷草稿，由人类决定是否发起变更 | §1、§6、§8 |
| D4 | 审查不通过，则视为拒绝 | §2、§6、§8 |

D3 纠正了上一版 §11 问题 3 的措辞。原问题写成「是否保留 ADR 0005 主分支零变更」。用户澄清：审查读主分支，不写主分支。ADR 0005 保留，无需再拍板。

D1 决定了两条链路并存。已提交的 `sentia_report_defect`（`857c856`）落 `Status=open` 正式缺陷，服务编码 agent。审查 run 用独立的 `sentia_draft_defect`，只建草稿。编码链路未改写。

Phase 0 已实现草稿链路：`model.ReviewRun`、`model.DefectDraft`、`store/defect_drafts.go`、`internal/agent/defect_draft_tool.go`、`internal/server/defect_drafts.go`，以及 `WocaExecutor` 的 `ReviewMode` 与 `DefectDraftSink`。`ExecInput.ReviewRunID` 锚定草稿。未派发任何 run，未接扫描器，未参数化系统提示与用户提示。

草稿的人工确认界面与代码跳转已补齐（规格第 14 节）。`/defects/drafts` 列出草稿；证据卡片的 `file_line` 是代码库相对路径，点击后新开 `/materials/repos/<key>?tab=code&path=...&line=...`，代码浏览器自动打开文件并高亮行号。浏览器读 `repoRoot(id)` 的本地副本 HEAD，不按 `head_sha` 取证；按 SHA 读取需给 file API 加 `rev` 参数，属后续后端工作。

## 12. 证据索引

| 结论 | 位置 |
| --- | --- |
| 人工 gate 顺序 | `internal/server/agent.go:750-789` |
| approve 原子写终态 | `internal/store/agent.go:354-371` |
| `RepoHead` 不是结果 SHA | `internal/model/types.go:941` |
| 已实现缺陷登记 host tool | `internal/agent/defect_tool.go`、`internal/agent/woca.go` |
| `CreateAgentDefect` 幂等与溯源 | `internal/store/defects.go` |
| `UpsertAutoDefect` 来源隔离 | `internal/store/defects.go:244-292` |
| 独立草稿先例 | `internal/store/designs.go` `UpsertDesignDraft` |
| `PermissionSpec` 四字段 | woca engine v0.3.0 `options.go:135-140` |
| readOnly 下 allow host tool | woca engine v0.3.0 `agent/hostplane_permission_test.go:77` |
| `ModeAcceptEdits` 放行 CatWrite | woca engine v0.3.0 `agent/approval.go:654-661` |
| Bash guard 只拦 push 与元数据 | `internal/agent/woca.go:125-139`、`internal/agent/claude.go:375-397` |
| execgov 命令治理 | `internal/execgov/command.go:42-55` |
| 形态 A 至 E 与底座选型 | `docs/investigation/2026-12-11-sentia-coding-runtime-post-completion-review-shapes.md` §7-8 |
| 审查执行层与不可信输入边界 | `docs/investigation/2026-12-11-aoa-post-merge-continuous-review-research.md` §6 |
| 主分支零变更 | `docs/adr/0005`、`docs/specs/2026-11-11-agent-execution-layer-spec.md` §3 |
