# AOA 用于主分支持续代码安全与缺陷审查的可行性调研

- 日期：2026-12-11
- 状态：调研结论，未进入实现
- 对象：`https://github.com/ProjAnvil/aoa`，本地克隆 `v0.3.0`，HEAD `3922a02c3d648587e44196b8e7f32a0e8f172fd3`
- 输入：aoa 源码与 README、Sentia 代码库与产品文档、GitHub Docs 与 octokit webhook payload 示例、`docs/investigation/2026-12-06-aoa-always-on-agent-product-brainstorm.md`

> 方向修正（2026-12-11 后续）：本报告的 GitHub webhook 对接前提已撤销。触发源改为 Sentia 平台内部状态与本地 repo HEAD。见 `docs/investigation/2026-12-11-sentia-coding-runtime-post-completion-review-shapes.md`。本报告保留 aoa 运行预算与 pinned-commit 取证部分。

## 1. 结论

可行。aoa 只做常驻调度底座，不做代码审查。

目标系统必须分两层。aoa 负责事件唤醒、定时复查、状态落库、离线送达。Sentia 与扫描器负责代码取证、安全分析、缺陷判定。

三个硬前提必须先补齐：

1. GitHub push 事件转译器。aoa 的签名与 payload 契约不兼容 GitHub webhook。
2. pinned-commit 审查执行器。Sentia 现有 MCP 读工具读感知索引，不读指定 commit。
3. findings 落地链路。每条结论要带 `base_sha`、`head_sha`、`file:line`、证据来源。

直接把 GitHub webhook 打到 aoa 不可行。单靠 aoa 也无法审查代码。aoa 内置工具没有 git、没有静态分析、没有缺陷写入。

「always online」在 aoa 里不是常驻进程做长分析。它是「事件或定时器唤醒 → 一次短 run → 状态落库 → 再睡」。

## 2. 与已有调研的关系

`2026-12-06` 脑暴以缺陷状态为触发。它提出六个产品概念。其中概念 4「回归守卫」和概念 5「代码库哨兵」已覆盖周期性后台复查。

本调研换触发源。触发源改为 git 合并回主分支。审查对象改为代码安全与代码 bug。结论与脑暴一致：aoa 不提供代码探索，也不提供根因分析。分析逻辑仍由 Sentia 提供。

脑暴附录建议 sidecar 加 ConnectRPC `Enqueue`／`Approve`。本调研确认这条路径成立。`docs/adr/0004` 明确禁止把 agent 负载嵌进 Sentia API 进程。因此不嵌入主二进制。

## 3. 需求映射到 aoa 五个原语

| 需求 | aoa 原语 | 现有实现 | 缺口 |
| --- | --- | --- | --- |
| 检测合并回主分支 | ingress、inbox | CloudEvents、Dapr、webhook、Kubernetes、NATS、Kafka、Watermill | 无 GitHub push 解码器。签名不兼容。body 上限 1 MiB |
| 持续复查 | timers | `aoa_set_timer` 支持 periodic；`MarkTimerFired` 按 `due_at += interval*1000` 重排 | 需首个事件或宿主 `store.AddTimer` 播种。interval 上限 30 天 |
| 长分析可恢复 | checkpoint、memory | SQLite checkpoint、`progress/<task>.md`、`instructions.md`、`index.md`、`reported.md` | 每 run 一次模型调用。跨 run 状态要显式写稳定文件 |
| 结果送达 | outbox | `aoa_send` 每 run 一条；dispatcher 默认 30 秒限流；payload 上限 16 KiB | 需结构化 findings sink 与缺陷草稿创建 |
| 人工审批 | HITL、`Control.Approve` | `defer_tools`、`/approvals`、审批卡绕过限流 | 修复落地需审批工具与 worktree 隔离 |

事件种类只有五种：`user.message`、`webhook`、`timer.fired`、`approval.decision`、`background.job`。`Control.Enqueue` 只接受前四种加 `background.job`。`approval.decision` 必须走 `Approve`。

## 4. aoa 能力核验

### 4.1 唤醒与去重

- `pkg/runtime/worker.go:118-169`：worker 先抢租约，再 `Claim` 一批。默认 `Poll=200ms`、`BatchSize=8`、`LeaseTTL=2min`、`MaxAttempts=5`。
- `pkg/runtime/worker.go:144-167`：同 `SessionID` 的事件合成一次 run。空 `SessionID` 会新建 `s-<uuid>` 会话。
- `pkg/runtime/worker.go:277`：prompt 里 `ev.Payload` 经 `telemetry.Redact(..., 4096)` 截断。webhook 原文不能当 prompt。
- `pkg/store/store.go:247-277`：`Enqueue` 用 `dedup(source_id)` 做幂等。`source_id` 必须全局唯一。
- `pkg/store/store.go:923-952`：`Prune` 会删 `dedup` 墓碑。超期重投的旧事件可能重新触发。
- `internal/ingress/server.go:118-137`：外部事件禁止携带 `approval.decision`。`ResumeJSON` 被强制清空。

### 4.2 运行预算

- `cmd/aoad/main.go:187-210`：`RunTimeout=5min`、`RecursionLimit=64`、dispatcher `MinInterval=30s`。
- `pkg/agent/tools.go:24`：工具输入上限 16 KiB。
- `pkg/store/store.go:710-712`：outbox 单条上限 16 KiB。
- `pkg/agent/agent.go:153-164`：一个 run 只有三种结局。发一条消息、什么都不做、挂起等审批。
- `pkg/agent/tools.go:81-111`：`aoa_send` 用 `runOnce` 限制每 run 一条。

大型合并不能在一个 run 里审完。必须按文件或按 commit 分片。

### 4.3 跨 run 状态

- `pkg/memory/memory.go:136-148`：`ContextBundle` 每 run 只加载 `instructions.md`、`index.md`、`reported.md`。它不加载 `progress/<task>.md`。
- `pkg/runtime/worker.go:253-256`：`taskIDFor` 是 `sha256(ev.SourceID)[:12]`。timer 事件的 `SourceID` 与 push 事件不同。`aoa_progress` 会写到不同文件。

因此分片链不能用 `aoa_progress` 传状态。要用 `aoa_memory_write` 写稳定文件名，或依赖 session checkpoint。

### 4.4 工具与权限

- `pkg/agent/tools.go:81-308`：内置工具为 `aoa_send`、`aoa_set_timer`、`aoa_memory_read`、`aoa_memory_write`、`aoa_progress`、`aoa_external_request`、`aoa_rollback`、`aoa_drop_database`。
- `pkg/agent/tools.go:310-330`：`ExtraTools` 追加宿主工具。所有工具包一层 `guardedTool`。
- `pkg/permission/permission.go:77-83`：默认分类器只按工具名与短语拦截。短语是 `drop table`、`rm -rf /`。
- `internal/mcpbridge/mcpbridge.go:141-196`：`AOA_MCP_CONFIG` 可挂 HTTP 或 stdio MCP。`block_tools` 与 `defer_tools` 进分类器与 HITL。
- `pkg/permission/safe_proxy.go` 与 `AOA_PROXY_TOKEN`：`aoa_external_request` 由 SafeProxy 注入凭据。agent 不接触 token。

### 4.5 硬约束

README 列出七条：副作用幂等、`maxScale=1`、SQLite 起步、无 `interrupt_mode="per_call"`、checkpoint 与控制面分库、DNS rebinding 要 egress 策略、dedup 墓碑有保留窗口。

`internal/ingress/middleware.go:59-117`：aoa 签名是 `X-AOA-Signature` 加 `X-AOA-Timestamp`。HMAC 绑定 method、path、timestamp、body。`AOA_SIGNATURE_KEY` 为空时校验关闭。

## 5. GitHub 事件对接设计

### 5.1 已核验的 GitHub 契约

GitHub Docs 确认 delivery headers：`X-GitHub-Event`、`X-GitHub-Delivery`、`X-Hub-Signature-256`、`X-GitHub-Hook-ID`、`User-Agent: GitHub-Hookshot/`。

`X-Hub-Signature-256` 值为 `sha256=` 加 HMAC-SHA256 十六进制摘要。密钥是 webhook secret。摘要只覆盖原始 body。比较必须常数时间。payload 上限 25 MB。

octokit/webhooks 的 `push` 示例确认顶层字段：`ref`、`before`、`after`、`created`、`deleted`、`forced`、`base_ref`、`compare`、`commits`、`head_commit`、`pusher`、`repository`、`sender`。

`repository` 含 `full_name`、`default_branch`、`clone_url`。`head_commit` 与 `commits[]` 含 `id`、`message`、`added`、`removed`、`modified`、`author`、`committer`、`timestamp`、`url`。

### 5.2 不兼容点

aoa 的 webhook 解码器只认 `source_id`、`session_id`、`payload`、`kind`、`resume_json`。GitHub push payload 不匹配。`internal/ingress/webhook.go:61-64` 会把整个 body 塞进 `payload`。

签名算法不同。GitHub 摘要只覆盖 body。aoa 摘要覆盖 method、path、timestamp、body。GitHub 也不会发 `X-AOA-Timestamp`。

body 上限不同。aoa 默认 1 MiB。GitHub 允许 25 MB。大 push 会被 aoa 拒绝。

### 5.3 转译器

增加 Sentia 入站端点，或独立 relay。推荐放在 Sentia 侧。

1. 收 `POST /api/ci/github/push`。
2. 校验 `X-Hub-Signature-256`。常数时间比较。
3. 过滤 `X-GitHub-Event: push`。
4. 过滤 `ref == "refs/heads/" + repository.default_branch`。
5. 丢弃 `deleted == true` 或 `after` 全零的事件。
6. 单独处理 `forced == true`。force push 要全量重审。
7. 按 `repository.full_name` 找 Sentia repo。repo token 留在 Sentia，不进 aoa。
8. 按 `(repo_id, branch)` 做 30 至 120 秒 debounce。合并连续 push。
9. 用 `Control.Enqueue` 提交 compact event。配 `AOA_RPC_TOKEN`。

compact event 字段：

- `source_id` = `github:` 加 `X-GitHub-Delivery`
- `kind` = `webhook`
- `session_id` = `review:<repo_id>:main`
- `payload` = 紧凑 JSON

`payload` 只放 `repo_id`、`base_sha`、`head_sha`、`forced`、`commit_count`、文件路径列表。不放 commit message、作者名、README、注释。这些内容属于不可信输入。执行器从 pinned commit 取文件内容。

若只订阅 `pull_request` 的 `closed` 且 `merged == true`，会漏掉直接 push。推荐以默认分支 push 为准，PR 事件只作补充。

## 6. 审查执行层设计

### 6.1 现有可复用能力

- `internal/gitutil/gitutil.go:139-160`：`DiffCommits` 计算两个 commit 的文件级增删。
- `internal/agent/worktree.go:192`：`GitShow` 读任意 rev 的文件内容。
- `internal/execgov/command.go:42-120`：`RunCommand` 管外部命令。它有超时、进程组、输出截断与事件流。
- `internal/scvrun/scvrun.go:1-11`：SCV 引擎以子进程执行，不 import 进 Sentia 进程。
- `internal/server/mcpserver.go:194-199`：`/mcp` 挂 `authMiddleware`。工具调用记录 `mcp.tool` 审计。
- `internal/server/mcpserver.go:55-111`：现有只读工具为 `sentia_repo_list_files`、`sentia_repo_read_file`、`sentia_repo_get_kb`、`sentia_context_overview`，加 manifest 的 readonly 投影。

### 6.2 缺口

这些读工具读感知索引与本地副本 HEAD。它们不读指定 `head_sha`。证据无法绑定到合并 commit。

需新增一组 review 专用 MCP 工具。工具集只挂 `AOA_MCP_CONFIG`，不开放 chat agent 全量工具。

| 工具 | 作用 | 风险级别 |
| --- | --- | --- |
| `sentia_review_prepare` | 按 `head_sha` 建 pinned worktree，返回 `snapshot_id` | 只读外部状态 |
| `sentia_review_diff` | 返回 `base_sha...head_sha` 的文件级 diff | readonly |
| `sentia_review_file` | 从 pinned commit 读行窗口 | readonly |
| `sentia_review_sast` | 在 execgov 沙箱跑 `gosec`、`govulncheck`、semgrep | readonly |
| `sentia_review_findings` | 写缺陷草稿与证据 | 写操作，进 `defer_tools` |

### 6.3 审查顺序

1. `prepare` 固定 `head_sha`。
2. `diff` 取变更文件。
3. `sast` 跑确定性扫描器。扫描器输出结构化 JSON。
4. LLM 只复核扫描结果与变更行窗口。LLM 不直接读整库。
5. findings 按 `rule_id`、`file:line`、`head_sha` 去重。
6. `aoa_send` 只发摘要。Sentia sink 把结构化 findings 写成「AI 发现」缺陷草稿。
7. 人工确认后才转正式缺陷。

确定性扫描器先行可压低幻觉率。LLM 负责排序、归因与误报过滤。

### 6.4 不可信输入边界

仓库内容不可信。README、注释、文件名、commit message 都能注入指令。

控制措施：

- aoa prompt 只收 SHA 与路径。代码内容经 MCP 工具以数据形式返回。
- 扫描器在 `execgov` 沙箱跑。设 step、token、时间、工具次数预算。
- MCP 工具最小集。写操作进 `defer_tools`。
- `AOA_PROXY_ALLOWLIST` 与 egress 网络策略限制外连。
- repo token 只在 Sentia 侧解密。aoa 进程不持有 repo token。

Sentia 当前还有两个已知缺口。KB 检索无项目级 RBAC 隔离。项目切换只是视图过滤。`/mcp` 用 session bearer。`AOA_MCP_CONFIG.headers` 里的静态 token 需换成最小权限服务主体，并建立轮换。

## 7. 「持续」的三种语义

| 语义 | 触发 | aoa 原语 | 优先级 |
| --- | --- | --- | --- |
| A 每次合并审查一次 | push 事件 | inbox、checkpoint | 先做 |
| B 新 HEAD 上复查未闭合 findings | periodic timer、follow-up timer | timers、memory、outbox | 次做 |
| C 全库周期性哨兵扫描 | periodic timer | timers、后台自主 | 最后做 |

只做 A，用 CI 加 Sentia runner 就够。aoa 的增量价值在 B 与 C。B 对应脑暴概念 4。C 对应脑暴概念 5。C 噪声最高，放到信任建立之后。

B 的实现要点：宿主用 `store.AddTimer` 播种 periodic timer。agent 用 `aoa_set_timer` 建 follow-up 分片。每片用稳定 `aoa_memory_write` 文件名续状态。open findings 在新 HEAD 上重跑。疑似复现走审批卡。

## 8. 风险与缓解

| 风险 | 事实 | 缓解 |
| --- | --- | --- |
| 吞吐瓶颈 | `maxScale=1`，单 worker 租约，BatchSize 8，5 分钟每 run | 按文件分片；多仓用独立 aoa 实例或迁 Postgres |
| 大 merge 超时 | `RunTimeout=5min`、`RecursionLimit=64` | follow-up timer 分片；超预算 suspend 或 do nothing |
| 结果丢失 | 每 run 一条消息，16 KiB 上限，30 秒限流 | 结构化 findings 落 Sentia 库；outbox 只发指针 |
| 重复审查 | `dedup` 墓碑会被 `Prune` 删除 | Sentia 侧保留 `(delivery_id, head_sha)` 处理台账，保留期长于 Prune |
| 签名绕过 | 空 `AOA_SIGNATURE_KEY` 关闭校验 | 生产必须设置；转译器校验 GitHub 签名后再签名或走 RPC token |
| 提示注入 | 分类器只按工具名与短语拦截 | 不把仓库文本放进 aoa prompt；沙箱；只读工具 |
| 证据漂移 | 现有 MCP 读感知索引 HEAD | pinned worktree；每条结论带 `base_sha`、`head_sha`、`file:line` |
| 凭据泄漏 | `AOA_MCP_CONFIG` 支持静态 headers | 最小权限服务主体；token 轮换；repo token 不出 Sentia |
| 事务不原子 | checkpoint 与控制面分库 | 副作用按 `(repo_id, head_sha, rule_id)` 幂等；Ack 放最后 |
| 数据外发 | 远端 LLM 会收到 prompt 与材料片段 | 本地模型或脱敏；见 `docs/product/security-and-limits.md` |

## 9. 推荐路径

### Phase 0：接线 spike

- 部署 `aoad` 为 sidecar。用 `AOA_RPC_TOKEN`、`AOA_SIGNATURE_KEY`、`AOA_MODEL`、`AOA_MCP_CONFIG_PATH`。
- 实现 GitHub push 转译器与 debounce。
- 用真实 delivery 验证签名、过滤、`source_id` 去重。
- 验收：一次合并只产生一条 inbox 行。

### Phase 1：A，事件驱动审查

- 接入 pinned worktree 与 `DiffCommits`。
- 先跑 `gosec` 与 `govulncheck`。LLM 只复核扫描结果。
- findings 写缺陷草稿。outbox 发摘要。
- 用 20 个历史合并统计误报率与接受率。

### Phase 2：B，回归守卫

- 播种 periodic timer。
- 新 HEAD 上复查 open findings。
- 用 follow-up timer 分片。
- 复现走审批卡与 `Control.Approve`。

### Phase 3：C 与修复闭环

- 全库哨兵扫描。
- `defer_tools` 挂修复提案工具。
- 人工审批后才落地 worktree 改动。

### 不推荐路径

不把 aoa `pkg/*` 嵌进 Sentia API 进程。`store.FromDB` 与 `DispatcherConfig.Deliver` 技术上可做。`docs/adr/0004` 已否决进程内 agent 负载。sidecar 保留崩溃面、资源面、令牌面隔离。

## 10. 待验证问题

1. 用 GitHub App 还是 repository webhook。App 可拿细粒度 installation token。
2. force push、squash merge、merge queue 的 SHA 语义。
3. 首期只支持 Go，还是多语言扫描器矩阵。
4. 每次合并的 LLM 成本预算与本地模型质量。
5. 多仓并发下 Postgres 迁移时机。
6. `AOA_MODEL` 远端调用的代码片段脱敏规则。
7. `sentia_review_findings` 写操作是否需要 HITL，还是只产出草稿。

## 11. 证据索引

- aoa `v0.3.0`：`/tmp/aoa-research`，tag `v0.3.0`，HEAD `3922a02c`
- `cmd/aoad/main.go:187-210`：worker、scheduler、dispatcher 配置
- `pkg/runtime/worker.go:118-169`、`253-256`、`267-290`：租约、批处理、taskID、短 run
- `pkg/runtime/scheduler.go:72-99`：timer 转 inbox 事件
- `pkg/store/store.go:19-86`、`247-277`、`676-697`、`710-712`、`923-952`：schema、去重、periodic 重排、outbox、Prune
- `pkg/agent/tools.go:24`、`81-163`、`310-330`：工具输入上限、内置工具、ExtraTools
- `pkg/agent/agent.go:100-141`、`148-168`：Build、HITL、run contract
- `pkg/memory/memory.go:136-168`：ContextBundle 与 ProgressPath
- `internal/ingress/webhook.go:30-71`：webhook 字段映射
- `internal/ingress/middleware.go:31-42`、`59-117`：BodyLimit 与 aoa 签名
- `internal/ingress/server.go:62-64`、`75-90`、`118-137`：1 MiB 上限、路由、approval 保留
- `internal/rpc/server.go:79-115`、`117-151`：Enqueue 与 Approve
- `internal/mcpbridge/mcpbridge.go:141-196`：MCP 装载与策略
- `pkg/permission/permission.go:77-83`：默认分类器
- GitHub Docs：delivery headers 与 `X-Hub-Signature-256` 校验
- octokit/webhooks `payload-examples/api.github.com/push/*.payload.json`：push payload 字段
- Sentia `internal/gitutil/gitutil.go:139-160`、`internal/agent/worktree.go:192`、`internal/execgov/command.go:42-120`、`internal/scvrun/scvrun.go:1-11`、`internal/server/mcpserver.go:55-111`、`194-199`
- Sentia 文档：`docs/investigation/2026-12-06-aoa-always-on-agent-product-brainstorm.md`、`docs/adr/0004-agent-executor-and-runner.md`、`docs/product/security-and-limits.md`、`docs/reports/product-gap-analysis.md`
