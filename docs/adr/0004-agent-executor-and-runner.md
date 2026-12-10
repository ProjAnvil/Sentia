# ADR 0004：Agent 执行器选型与独立 runner（claude-agent-sdk-go 为主执行器）

- 状态：已接受（决策 1 于 2026-12-10 由 `docs/adr/0007-woca-default-coding-executor.md` 覆盖；决策 2/3/4 保留）
- 日期：2026-11-11
- 关联：SPEC-AE（`docs/specs/2026-11-11-agent-execution-layer-spec.md` §7 决策 1–3）、ADR 0001–0003、PRD v0.7 B5.5、`docs/investigation/2026-11-10-agent-execution-layer-architecture.md`

## 背景

PRD 0.7 新增 B5.5 Agent 执行节点：spec 冻结后下发到目标 repo 的隔离分支，由执行器驱动 agent
编码并跑快速测试。选型受一条硬性需求支配：执行层必须能加载 Codex / Claude Code 风格插件
（MindForge 已实证三端共用 `.claude-plugin/marketplace.json` 格式）——skills、hooks、MCP、
子 agent、沙箱、预算要在执行器里全是一等公民。

候选路线（架构报告 §1）：

- (a) `langchain_golang` CreateReactAgent：Sentia 既有编排底座的一部分，但无插件层，
  skills/hooks/MCP 需全自建并永久追赶 marketplace 格式；
- (b) `claude-agent-sdk-go`：本地移植（模块 `github.com/ProjAnvil/claude-agent-sdk-golang`，
  追踪 Python SDK v0.2.176，包装 Claude Code CLI 但不捆绑 CLI），插件/沙箱/预算全内置；
  2026-11-10 实测 `go build ./...` 通过。

另外两个前提：agent 是「在仓库里跑任意 shell」的工作负载，不能嵌进 Sentia API 服务器进程
（崩溃面、资源面、令牌面全耦合）；任务分派需要队列，但 v1 吞吐用不上消息中间件。

## 决策

1. **执行器选型：(b) claude-agent-sdk-go 为主执行器，(a) langchain_golang 为备**——分工而非
   对赌：(b) 只做执行器，(a) 与现有 langgraphdo 继续做 workflow 编排。依赖引入方式：go.mod
   `replace` 指向本地移植仓 `../claude_agent_sdk_port/claude-agent-sdk-go`（模块名
   `github.com/ProjAnvil/claude-agent-sdk-golang`）。理由：插件/skills/hooks/MCP/子 agent/沙箱/
   预算在 (b) 全是一等公民，硬性需求零开发；(a) 无插件层需全自建且永久追赶格式。代价与缓解：
   CLI 版本 pin、Anthropic 锁定以执行器接口对冲。
2. **AgentExecutor 接口可插拔**：执行器是产品概念，不绑定具体 SDK。接口与首个执行器同批落地
   （输入：冻结 spec 快照 + repo/分支 + 插件清单快照 + 模板版本 + 预算/轮次上限；输出：步骤级
   事件流 + 变更 diff + 快测结果 + 成本记录，契约见 SPEC-AE §4.3），langchain_golang
   CreateReactAgent 为 v2 备选（面向本地/开源模型与去 CLI 依赖场景）。任何执行器不得绕过
   Sentia 的 gate/审计/插件清单。
3. **进程模型：独立 runner，同仓库二进制的 `sentia-agent` 子命令**，不嵌 Sentia 进程。非 cobra：
   沿用 `cmd/sentia/main.go` 现有的 `os.Args` switch 分发形态（serve/demo 旁新增 agent 分支），
   不为此引入 cobra（调查报告与 spec 原表述「cobra 子命令」取其语义——同一二进制的一个子命令
   ——实现上落地为现有 switch）。runner 独立进程使崩溃面/资源面/令牌面解耦，可同机也可按
   repo_group 分机部署；同一二进制把新增部署单元的代价压到最小。
4. **任务队列：v1 用 DB 表轮询认领**——单语句条件 UPDATE（`UPDATE … SET status='running' …
   WHERE status='queued'` 型认领）互斥抢任务，不引入消息中间件。队列语义收敛在
   `ClaimTask/Report` 抽象后；v2 视吞吐换 Redis Streams/NATS，抽象不变。

## 备选方案

- **(a) langchain_golang 作 v1 主执行器**：与既有底座同源、无 CLI 依赖，但插件层从零自建 +
  永久追赶三端共用格式，硬性需求开发量最大。否决——降为 v2 备选执行器，恰好构成对冲锁定的
  第二路线。
- **agent 嵌入 Sentia 服务器进程（进程内 goroutine）**：少一个部署单元，但「任意 shell」负载
  与 API 服务同进程，崩溃/资源/令牌全耦合。否决。
- **v1 即引入 Redis Streams/NATS**：为吞吐预留，但多一个必运维组件，违背轻量自托管主张；
  单语句条件 UPDATE 已满足 v1 互斥需求。否决——经抽象后置升级。
- **用 cobra 注册 `sentia-agent` 子命令**：Go 社区惯例，但现有入口是手工 switch，为一个子命令
  引入新依赖不值。否决。

## 后果

- 正面：硬性插件需求零开发即满足；执行器接口对冲 Anthropic 锁定与 CLI 协议升级风险
  （SPEC-AE R1/R2）；runner 可按 repo_group 独立扩部署；队列 v1 零新增组件。
- 负面/风险：
  - runner 侧必须安装 Claude Code CLI——例外于「零外部进程依赖」（PRD v0.7 非功能已标注）；
    CLI 版本须 pin（`CLIPath`），升级走灰度 runner（R2）；
  - `replace` 指向本地相对路径 `../claude_agent_sdk_port/claude-agent-sdk-go`：上游发布稳定
    模块版本之前，构建隐含「相邻目录布局」约定，异机检出需保证同布局或调整 replace；
  - DB 轮询在多 runner 下有竞争：单语句条件 UPDATE 天然互斥（R10），轮询间隔与任务规模
    需观察。
  - 安全基线三项缓期到 P1：Sandbox（网络白名单）、每任务临时 HOME、transcript 全量回传
    （SPEC-AE §5.1/§5.3/§5.7，已知边界清单见 prd-frontend-alignment.md §7）。
- 后续：AgentExecutor 接口定稿走工程 + 架构联合评审（SPEC-AE Phase 0）；`ClaimTask/Report`
  抽象与执行器接口同批冻结；langchain_golang 第二执行器接入排 Phase 2。
