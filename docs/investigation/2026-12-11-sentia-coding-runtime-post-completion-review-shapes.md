# Sentia coding runtime 完成后的可接入场景与产品形态调研

- 日期：2026-12-11
- 状态：调研结论，未进入实现
- 关联：`docs/investigation/2026-12-11-aoa-post-merge-continuous-review-research.md`、`docs/investigation/2026-12-06-aoa-always-on-agent-product-brainstorm.md`
- 范围：不接 GitHub／GitLab／Gitee 的 webhook、API、PR/MR 实体。触发与执行都在 Sentia 平台内

## 1. 结论

方向修正。前一版把「合并检测」当成 GitHub webhook 对接问题。这个前提撤销。

Sentia 的 coding runtime 已有内部完成信号。触发源应改为平台状态与本地 repo HEAD。

三条核心事实：

1. runtime 终点是 `waiting_review`，人工 approve 后是 `success`。两者都在 `app_agent_pipelines` 表里。
2. Sentia 没有「合并回主分支」动作。`PushBranch` 只推 `sentia/feature-*` 分支。ADR 0005 定死「主分支零变更」。SPEC-AE §3 明确排除自动合并与定时回归。
3. Sentia 已有四种后台周期机制。它们能定时，但状态在内存里。重启丢进度，没有持久 `due_at`，没有跨重启挂起审批。

因此产品形态分两层：

- 事件驱动审查：用现有 runner 与 gate 就能做。不需要 aoa。
- 持久定时与挂起恢复：aoa 才有增量价值。它不是事件接入层，是持久调度层。

「不依赖外部平台」的准确含义：不要 webhook、不要平台 API、不要 PR/MR 实体。Sentia 用自己的 git clone/pull 与 `HeadHash` 检测变化。本地路径 repo 可以零外部依赖。远端 repo 仍走 git transport，但那不是平台集成。

## 2. 前一版哪些结论保留，哪些撤销

撤销：

- GitHub push 转译器。
- `X-Hub-Signature-256` 与 `X-AOA-Signature` 的兼容分析。
- 25 MB payload 与 aoa 1 MiB body 上限的冲突。
- 默认分支过滤与 `X-GitHub-Delivery` 去重。
- `AOA_RPC_TOKEN` 作为唯一入站通道。

保留：

- aoa 运行预算：`RunTimeout=5min`、`RecursionLimit=64`、每 run 一条 16 KiB 消息、dispatcher 30s 限流、`maxScale=1`、checkpoint 与控制面分库。
- `aoa_progress` 按 `sha256(SourceID)` 分文件。跨 timer 分片要改用稳定 `aoa_memory_write` 文件名。
- pinned-commit 取证、`execgov` 沙箱、findings 证据三件套：SHA、file:line、来源。
- sidecar 或 `sentia agent` 宿主，不嵌 API 进程。

## 3. coding runtime 完成时有什么

### 3.1 状态与数据

`runner.go:500-554` 写终态：

- `SavePipelineResult` 落 `TestReport`、`DiffStat`、`Pushed`。
- `UpdatePipelineStatus(id, "waiting_review", "reporting", "")`。
- emit 一条 `执行完成...等待人工审核` 系统事件。

`model.AgentPipeline` 已持久化：`RepoHead`（下发时 HEAD）、`BaseBranch`、`BranchName`、`SpecSnapshot`、`PlanSnapshot`、`PluginSnapshot`、`SessionID`、`Executor`、`BudgetUSD`、`TestReport`、`DiffStat`、`ReviewComment`、`ReviewBy`。

`AppendEvent` 提供 `dispatch|agent|plugin|test|system` 事件流。`ListEventsAfter` 可按 seq 增量读。

worktree 目录是 `WorktreePath(storageRoot, pipelineID)`。默认保留 14 天，`agent.worktree_retention_days` 可配。worktree 删掉后分支仍在主 repo 或远端。

`GitShow(worktreeDir, rev, path)` 可读任意 rev 的文件。`DiffNumstat(base...HEAD)` 给文件级增删。`HeadOf` 给 `rev-parse HEAD`。

### 3.2 缺的字段

`RepoHead` 是下发时的 HEAD，不是最终提交。终态没存结果 SHA。

需新增 `ResultHead`。审查必须绑定最终 commit，否则证据漂移。

### 3.3 人工 gate

`handlePipelineReview`（`internal/server/agent.go:750-789`）：

- approve → `ReviewPipeline` 写 `success` → `AdvanceFeature(featureID, "in_test")`。
- reject → `rejected`，必须填意见。
- 顺序是 Review before Advance。审核结论先提交，再推 feature 状态。

这是最干净的接入点。审查卡可以直接挂进现有审核页。

### 3.4 没有合并

`PushBranch`（`internal/agent/worktree.go:227-252`）推 `HEAD:refs/heads/<branch>`。它不合并。

约束来源：

- ADR 0005 `G-AE1`：主分支零变更。
- SPEC-AE §3：排除自动合并、定时回归、直接写主分支、issue/PR 评论形态。
- `docs/reports/product-gap-analysis.md` X-3：不做代码托管、PR/MR 实体、code review 工作流。
- SPEC-AE E-12：同 repo 并行冲突时后者等待，不自动合并。

`finalizeRelease`（`internal/server/features_handlers.go:295-337`）算 `LastCommitDiff` 并发出站 `ci.webhook`。那是发布事件，不是合并事件。

## 4. 「合并回主分支」的四种平台内语义

| 方案 | 做法 | 是否改现有约束 | 评价 |
| --- | --- | --- | --- |
| M1 审核通过即入主干 | 把 `success` 当作平台内「已接受」 | 不改 | 最省。审的是 feature 分支，不是 main |
| M2 Sentia 本地 merge | 审核后由用户在本地 clone 执行 merge 并记 SHA | 改。推翻 ADR 0005 与 X-3 | 真实产生 main HEAD 变化，但要处理冲突、推送策略、审计、worktree 清理 |
| M3 用户声明已合并 | 用户填目标 SHA，Sentia 校验本地 clone 存不存在 | 不改 | 实现最小。依赖人填得对 |
| M4 HEAD 变化检测 | 比对 `Repo.LastHead` 与本地 clone 的 base 分支 ref | 不改 | 推荐。无 webhook，无新 git 写操作 |

推荐 M4，M3 兜底。M2 需要产品决策，不能当技术细节顺手做。

M4 的落点：

- `Repo.LastHead` 已持久化（`internal/model/types.go:216`）。
- `sense_handlers.go:147-148` 已读 `HeadHash` 并 `scanSetHead`。
- `repoSenseSkip`（`sense_handlers.go:102-110`）已有 HEAD-unchanged 短路。
- 审查触发应读 `refs/heads/<BaseBranch>`，不要只读工作副本 `HEAD`。runner 的 `AddWorktree` 会 `git checkout p.BaseBranch`，工作副本 HEAD 可能被切走。

事件形态：`source_id = repo:<repoID>:<baseBranch>:<newSHA>`。审查范围取 `oldSHA...newSHA`。

本地路径 repo（`gitutil.IsRemoteURL` 为 false）完全自足。远端 repo 仍用 `CloneOrPull` 拉，但不需要任何平台 webhook 或 API。

## 5. 可接入点清单

| 接入点 | 代码位置 | 触发语义 |
| --- | --- | --- |
| `waiting_review` 写入 | `internal/agent/runner.go:544` | coding 完成，等人工审 |
| `ReviewPipeline` approve | `internal/store/agent.go:354-371` | 人工接受 |
| `handlePipelineReview` | `internal/server/agent.go:750-789` | gate 与 feature 推进 |
| `SavePipelineResult` | `internal/store/agent.go:343-349` | 报告数据落库 |
| `scanSetHead` | `internal/server/sense_handlers.go:565` | 本地 HEAD 变化 |
| `runSenseLoop` | `internal/server/repos_handlers.go:379-404` | 周期扫描 |
| `finalizeRelease` | `internal/server/features_handlers.go:295-337` | 发布归档 |
| `UpsertAutoDefect` | `internal/store/defects.go:244-292` | 失败联动缺陷与重开 |

## 6. 现有周期机制与 aoa 的差别

Sentia 已有四种：

1. `cmd/sentia/main.go:143` 启动探测，`main.go:213-223` 24 小时 `probeTicker`。
2. `runSenseLoop`（`repos_handlers.go:368-404`）。热读 `repo.senseIntervalMinutes`。wait-then-scan。顺序扫全部 repo。ctx 可取消。失败只记日志，下轮重试。
3. `internal/kb/scheduler.go:104-137`。5 分钟 ticker，加每项目 `KBSchedule(minutes)`。`last` map 在内存里。另有手动 rebuild 队列。
4. `internal/perception/queue.go:28-62` DB 认领队列，加 `internal/store/kb_outbox.go` 事务型 outbox。`KBChangeClaimTTL=5min`。同键折叠。

它们能定时，但共同缺失：

- 没有持久 `due_at` 行。重启后 `last` 清空。
- 没有单任务级 schedule 的增删改查。
- 没有 suspend/resume 检查点。
- 没有跨时间的审批挂起。
- 没有离线发件箱与限流。

`cmd/sentia/main.go:208-212` 已经因「两个并发 scanner 扫同一 repo」退役过一个重复调度器。新增审查周期任务时，必须扩展 `runSenseLoop` 或协调，不能再挂第二个独立 scanner。

aoa 补的正是这五项：`timers` 表、`MarkTimerFired` 重排、SQLite checkpoint、`defer_tools` 挂起、`outbox` 限流投递。

## 7. 产品形态

### 形态 A：审核门前置审查

- 触发：`waiting_review`。
- 输出：AI 审查卡，附在现有审核页的 diff 与测试报告旁。
- 决策：改变人工 approve/reject 的输入。
- 执行：复用 `sentia agent` runner 的 `execgov` 与 pinned worktree。
- aoa：不需要。
- 价值：成本最低。符合脑暴硬门槛「结论必须改变一个 gate 决策」。

### 形态 B：入主干后审查

- 触发：M4 HEAD 变化，或 M1 `success`。
- 输出：对 `oldSHA...newSHA` 的安全与 bug findings。
- 决策：是否放行发布、是否立项缺陷。
- 执行：读 base 分支 pinned SHA，跑确定性扫描器，LLM 只复核结构化结果。
- aoa：可选。仅当需要持久重试与离线审批时才引入。
- 前置：补 `ResultHead`，补 `ReviewRun` 表。

### 形态 C：定时全库哨兵

- 触发：周期 timer，按 repo 或项目配。
- 输出：「AI 发现」草稿，不自动建正式缺陷。
- 决策：是否立项。
- aoa：用持久 timer 才不会重启丢节奏。
- 风险：噪声最高。放到信任建立之后。

### 形态 D：回归守卫

- 触发：新 HEAD 加未闭合 findings。
- 输出：复查报告；`verified` 缺陷重开；审批卡。
- 决策：是否重开缺陷。
- 执行：复用 `UpsertAutoDefect` 的 `verified → open` 规则，推广到 review 来源。
- aoa：强需求。要 timers、checkpoint、HITL、outbox 四件同时用。
- 对应脑暴概念 4。Sentia 现在完全做不到。

### 形态 E：闭环治理

- findings 落成 `Defect`，`Source` 扩 `review`。
- 新增 `HeadSHA`、`RuleID`、`FileLine`、`EvidenceJSON`。
- 去重键：`(repo_id, head_sha, rule_id, file, line)`。
- 人工确认走现有 `ConfirmCard`（`internal/agenttools/tools_confirm.go`），或 aoa `defer_tools` 加 `Control.Approve`。
- 修复提案走 `sentia agent` 新 worktree，不自动落地。

产品红线：AI findings 只做 gate 输入，不自动改 gate 状态。无 SHA 与 file:line 的结论标 unverified，不入材料库。

## 8. 底座选型

| 方案 | 组成 | 优点 | 代价 |
| --- | --- | --- | --- |
| S1 全在 Sentia | 现有 loop + DB outbox + `sentia agent` runner | 单二进制，无新进程，无新依赖 | 无持久单任务定时，无跨重启挂起，无离线送达 |
| S2 aoa sidecar | 独立 `aoad` + ConnectRPC + MCP | 定时、检查点、审批、发件箱齐全 | 多一个部署单元，`maxScale=1`，SQLite 单写 |
| S3 混合 | Sentia 管触发与执行；aoa 管定时与挂起 | 各用所长 | 两套状态库，`store.FromDB` 要串行化写 |

推荐 S3，但 aoa 的宿主优先选 `sentia agent` 进程，不选 API 进程，也不必再加第三个 sidecar。

理由：

- `docs/adr/0004` 禁止的是「agent 负载进 API 服务进程」。`sentia agent` 已是独立进程，且已拥有 worktree、`execgov`、LLM provider。
- aoa `pkg/*` 可通过 `store.FromDB` 共用同一个 SQLite 文件。checkpoint 用独立文件放 dataDir。
- aoa README 要求三个 loop 每部署只跑一份。`sentia agent` 正好一份。
- 代价：`store.FromDB` 要求宿主串行化写。Sentia 的 GORM 池需验证。checkpoint 与控制面仍分库，suspend 不能跨库事务。

若形态 A/B 已满足需求，直接 S1，不引 aoa。

## 9. 平台内事件契约

不需要外部事件源。`Control.Enqueue` 或直接 `store.Enqueue` 都行。

| 字段 | 取值 |
| --- | --- |
| `source_id` | `pipeline:<id>:waiting_review`／`pipeline:<id>:success`／`repo:<id>:<base>:<sha>`／`review:<id>:periodic:<due_ms>` |
| `kind` | 内部事件用 `background.job`；aoa 定时用 `timer.fired` |
| `session_id` | `review:pipeline:<id>` 或 `review:repo:<id>:<base>` |
| `payload` | 只放 id、SHA、文件路径清单。不放代码文本、commit message、README、注释 |

结果回程二选一：`AOA_OUTBOX_WEBHOOK` 打到 Sentia 入站端点，或嵌入时用 `DispatcherConfig.Deliver` 直接写 Sentia 表。

## 10. 数据模型缺口

1. `AgentPipeline.ResultHead`：终态 commit SHA。现在没有。
2. `ReviewRun`：id、repo_id、base_sha、head_sha、trigger、status、scanner 结果、LLM findings、预算、起止时间。
3. `Defect`：扩 `Source=review`，加 `HeadSHA`、`RuleID`、`FileLine`、`EvidenceJSON`。
4. `ReviewSchedule`：若走 S1，需要 repo_id、interval_minutes、enabled、last_run_at、next_run_at。若走 S3，直接用 aoa `timers` 表与 `ListTimers`／`UpdateTimer`／`CancelTimer`。
5. `ReviewFinding` 去重索引：`(repo_id, head_sha, rule_id, file, line)`。

## 11. 风险与门槛

- HEAD 取证要读 `refs/heads/<base>`。工作副本 `HEAD` 会被 `AddWorktree` 的 checkout 切走。
- worktree 默认 14 天后清理。审查按 SHA 取证，不依赖 worktree 目录。
- 不要挂第二个独立周期 scanner。`main.go:208-212` 已有前车之鉴。
- 仓库内容不可信。LLM 只看扫描器结构化输出与 pinned 行窗口。
- SPEC-AE §3 排除沙箱容器。现有 `execgov` 只有超时、进程组、输出截断、预算。要补网络白名单。
- KB 检索无项目级 RBAC 隔离。项目切换只是视图过滤。
- 远端 LLM 会收到代码片段。见 `docs/product/security-and-limits.md`。
- M2 会推翻 ADR 0005 与 X-3。必须先出 ADR，不能顺手改。

## 12. 推荐路径

Phase 1：形态 A。hook 在 `handlePipelineReview` 之前产出审查卡。用 20 条历史 pipeline 统计误报率与接受率。不引 aoa，不做 merge。

Phase 2：形态 B，用 M4。补 `ResultHead` 与 `ReviewRun`。扩展 `runSenseLoop` 的 HEAD 变化分支。仍不引 aoa。

Phase 3：形态 D。引入 aoa 的 timers、checkpoint、HITL、outbox。宿主放 `sentia agent` 进程。复用 `verified → open` 重开规则。

Phase 4：形态 C 与形态 E。等误报率可控后再做全库哨兵与修复闭环。

需要用户拍板的三件事：

1. 「合并」取 M1、M2、M3 还是 M4。
2. 是否保留 ADR 0005「主分支零变更」。
3. 是否需要形态 D。若不需要，aoa 不必引入。

## 13. 证据索引

- `internal/agent/runner.go:342-554`：dispatching／coding／testing／reporting、SavePipelineResult、`waiting_review`
- `internal/agent/runner.go:586-620`：worktree 保留与清理
- `internal/agent/worktree.go:33-43`、`140-158`、`192-201`、`227-252`、`291-298`：worktree、diff、GitShow、PushBranch、HeadOf
- `internal/agent/executor.go:13-56`：ExecInput／ExecResult／Executor
- `internal/agent/woca.go:1-100`：woca 执行器在 `sentia-agent` 进程内
- `cmd/sentia/agent.go:1-80`：`sentia agent` 独立进程接线
- `internal/model/types.go:419-443`：Defect 字段
- `internal/model/types.go:925-991`：AgentPipeline／Task／Event
- `internal/model/types.go:216`：`Repo.LastHead`
- `internal/store/agent.go:17-30`、`242-289`、`343-371`、`435-463`：状态机、认领、结果、审核、事件流
- `internal/store/defects.go:227-292`：`UpsertAutoDefect` 去重与 `verified → open`
- `internal/server/agent.go:742-789`：`handlePipelineReview`
- `internal/server/features_handlers.go:295-337`：`finalizeRelease` 与出站 webhook
- `internal/server/sense_handlers.go:102-110`、`147-156`、`564-565`：HEAD 变化检测
- `internal/server/repos_handlers.go:278-404`：`runSenseLoop` 与热配置
- `internal/server/server.go:925-940`：周期 loop 启动
- `cmd/sentia/main.go:143-144`、`208-223`：启动探测、24h ticker、退役重复 scanner 的说明
- `internal/kb/scheduler.go:68-137`：5min ticker 与内存 `last` map
- `internal/perception/queue.go:20-62`：DB 认领队列
- `internal/store/kb_outbox.go:1-25`：事务型 outbox 与折叠
- `internal/agenttools/tools_confirm.go:1-111`：现有 ConfirmCard HITL
- `internal/llm/llm.go:1-54`：provider 抽象与降级
- `internal/execgov/command.go:42-120`、`internal/scvrun/scvrun.go:1-11`：受治理子进程
- `docs/adr/0004`、`docs/adr/0005`、`docs/specs/2026-11-11-agent-execution-layer-spec.md`、`docs/reports/product-gap-analysis.md`、`docs/product/overview.md`、`docs/product/security-and-limits.md`
- aoa `v0.3.0`：`/tmp/aoa-research`，`pkg/store/store.go:676-697`、`pkg/runtime/worker.go:253-256`、`cmd/aoad/main.go:187-210`
