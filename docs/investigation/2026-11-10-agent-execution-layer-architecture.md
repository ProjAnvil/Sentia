# Agent 执行层技术调查与架构规划

- 状态：调查报告（供决策）
- 日期：2026-11-10
- 作者：系统架构师
- 关联：ADR 0001/0002/0003、PRD B 层 workflow（B3–B6）、`internal/llm`、`internal/workflow`、`internal/gitutil`
- 范围：agent 执行层选型（langchaingo createReactAgent 本地移植 vs Claude Agent SDK Go 移植）、插件机制（Claude Code / Codex 风格 skills/hooks/MCP/plugins）、spec→repo 下发架构、插件安装机制。**只调查不实现。**

---

## 0. 核心结论（TL;DR）

1. **推荐路线 (b) Claude Agent SDK Go 移植为主执行器，(a) langchain 移植保留为编排底座与后备执行器。** 硬性需求"加载 Codex / Claude Code 风格插件"在 (b) 是 SDK 一等公民（`Plugins`/`Skills`/`Hooks`/`MCPServers`/`Agents`/`Sandbox` 全部现成），在 (a) 需要自建整套插件加载器且永远追赶格式演进。
2. **插件统一由 Sentia 配置台集中管理，runner 物化后以 local plugin 注入；agent 自装默认禁止，可演进为"申请—审批—集中安装"流程。** 插件 hooks 会执行任意 shell，信任边界在插件准入而非运行时。
3. **agent 进程独立于 Sentia 服务器进程**（同一仓库新增 cobra 子命令 `sentia-agent` 即可），任务队列首版用 DB 表 + 轮询认领，不引入消息中间件。
4. **下发用 git worktree 每任务一分支**（`sentia/feature-{id}-{ts}`），测试执行遵循 PRD 约束"不自建 CI runner"：agent 在沙箱内跑快速测试，正式验收走已有 CI 的 webhook/回调。
5. 两个移植仓**当前都能直接 `go build ./...` 通过**，成熟度远超预期；真正的风险不是代码质量，而是 (b) 对 Claude Code CLI 的进程外依赖与 Anthropic 生态锁定。

---

## 1. 两个移植仓实地考察

### 1.1 langchain_port / langchain_golang（路线 a）

| 维度 | 事实 |
|---|---|
| 位置 | `/Users/yuhaochen/Documents/codebase/projanvil/langchain_port/langchain_golang`，模块 `github.com/projanvil/langchain-golang`，Go 1.26 |
| 规模 | 822 个 Go 文件（含测试）；`go build ./...` 通过；非测试代码 TODO/FIXME 仅 1 处 |
| 版本 | v0.10.0，声明与 2026-10 上游对齐：langchain-core 1.6.6 / langchain 1.4.3 / langgraph 1.2.13 |
| 核心 API | `langgraph/prebuilt.CreateReactAgent(model language.ChatModel, toolList []coretools.Tool, opts ...agents.AgentOption) (*agents.Agent, error)` —— 28 行薄委托到 `langchain/agents.CreateAgent`（Python 已废弃 create_react_agent，改由 create_agent 承接，选项逐一透传） |
| AgentOption 家族 | SystemPrompt（含模板）、Middleware、Checkpointer、Store、Cache、InterruptBefore/After（HITL）、RecursionLimit、DynamicModel（按 state 换模型）、ResponseFormat/结构化输出、ContextSchema/StateSchema |
| 工具注册 | `[]coretools.Tool` 编译期注册；middleware 可动态增删工具（wrap-tool-call） |
| 子 agent | 无内建 Task 工具，采用 "agent-as-tool" 模式（`newSubagentTool`，测试覆盖嵌套流不泄漏） |
| MCP | 有：镜像 langchain 1.4 `langchain.mcp` 蓝图，基于 mcp-go；elicitation 桥接到 LangGraph interrupt |
| 工程质量 | `DIVERGENCES.md` 逐条记录与 Python 的刻意差异（含上游 issue 号），是严肃的 parity 移植 |

**关键提醒：Sentia 现在用的不是这个仓。** `Sentia/go.mod` 依赖 `smallnest/langgraphgo v0.8.5` + `tmc/langchaingo v0.1.14`（indirect），workflow engine 建在其上。采用路线 (a) 意味着 workflow 底座迁移到本仓（或双依赖并存）。采用路线 (b) 则 workflow 底座可原样保留，agent 执行是另一个进程、另一个 seam。

### 1.2 claude_agent_sdk_port / claude-agent-sdk-go（路线 b）

| 维度 | 事实 |
|---|---|
| 位置 | `/Users/yuhaochen/Documents/codebase/projanvil/claude_agent_sdk_port/claude-agent-sdk-go`，模块 `github.com/ProjAnvil/claude-agent-sdk-golang`，Go 1.25.5（Sentia go 1.27.3，兼容） |
| 规模 | 104 个 Go 文件（约半数为测试：coverage_*、hardening_*、session_* 系列）；`go build ./...` 通过 |
| 版本 | 跟踪 Python SDK v0.2.176；**不捆绑 Claude Code CLI**，要求 runner 侧另行安装 |
| 进程模型 | 薄 SDK：spawn Claude Code CLI 子进程，`-p --input-format stream-json --output-format stream-json --verbose`（`internal/transport/subprocess.go`）；Go 侧做控制协议解析 |
| 核心 API | `Query(ctx, prompt, opts) (<-chan Message, <-chan error)` 一次性；`QuerySync`；`ClaudeSDKClient`：`Connect/Send/Query/ReceiveResponse/Interrupt/SetPermissionMode/SetModel/RewindFiles/ReconnectMCPServer/ToggleMCPServer`（长会话、断点续聊） |
| 会话 | `SessionID/Resume/ForkSession/ResumeSessionAt/ResumeDropsTurn`（从任意 transcript 分叉）；`SessionStore`（transcript mirror，`--session-mirror` 回写，可入库审计） |
| **插件相关（全部一等公民）** | `Plugins []PluginConfig{Type:"local", Path}`；`Skills interface{}`（nil/`"all"`/`[]string` 白名单，注入 Skill 工具）；`Hooks map[HookEvent][]HookMatcher`（**Go 回调函数**，PreToolUse/PostToolUse/Stop/UserPromptSubmit…）；`MCPServers`（stdio/sse/http + `CreateSdkMcpServer` 进程内 SDK MCP server）；`Agents map[string]AgentDefinition`（子 agent：独立 prompt/model/tools/skills/mcpServers/maxTurns/background）；`SettingSources`（user/project/local）；`StrictMCPConfig`（忽略环境内其它 MCP 配置） |
| 管控 | `PermissionMode` + `CanUseTool` 回调（权限请求走 stdio 控制协议，可对接策略引擎）；`Sandbox`（bash 沙箱：网络策略、豁免命令表、嵌套弱化开关）；`MaxBudgetUSD`/`TaskBudget`/`MaxTurns`；`VerbatimPrompts`（防 prompt 注入展开 @file） |

**结论：(b) 的插件能力不是"能做"，是"已经做了"**，且以 Go 原生回调形态暴露（hooks、CanUseTool 都是进程内函数，Sentia 可直接桥接自己的审计/策略）。

### 1.3 成熟度对比一句话

两者都能编译、测试密度都高、文档都严谨。(a) 的风险是**长期追赶插件格式**；(b) 的风险是**外部 CLI 依赖 + 单一模型生态**。

---

## 2. MindForge 插件机制考察（格式样例）

MindForge 仓库本身就是"一个仓库服务多个 harness"的插件市场样例：

- **市场清单**：仓库根 `.claude-plugin/marketplace.json`——`{name, owner, plugins[]}`，每个插件 `{name, source("./plugins/xxx"), description, version}`。当前 4 个插件（mindforge-en、mindforge-zh-cn、style-rules、style-rules-zh-cn）。
- **插件清单**：`plugins/<name>/.claude-plugin/plugin.json`——`{name, description, version, author}`。内容物三类：
  - `agents/*.md`：子 agent 定义（frontmatter 描述 + prompt），对应 SDK 的 `AgentDefinition`；
  - `skills/<name>/SKILL.md`：YAML frontmatter（`name` + `description`）+ Markdown 正文，即 Claude Code skill 标准格式；
  - `hooks/hooks.json`：事件（SessionStart / UserPromptSubmit，Claude 还支持 SubagentStart）→ shell/python 命令。
- **多 harness 收敛（关键事实）**：MindForge 文档与 CLI 证明 **Claude Code、zcode、Codex 读取同一份 `.claude-plugin/marketplace.json`**（`codex plugin marketplace add ProjAnvil/MindForge`、`codex plugin add mindforge-zh-cn@mindforge`）；Codex 侧 hooks 落在 `~/.codex/hooks.json`（要求 codex 0.145+，见 `cli/mindforge/doctor.go`）。即：**插件格式已事实标准化（Claude 格式为公约数），引擎各自实现**。
- **安装形态两套**：(1) 各 CLI 的 plugin marketplace 命令；(2) 自带 `mindforge install --platform=claude,zcode,codex`——symlink 到 `~/.claude/` 等目录，幂等、逐字节保留外来 hooks 配置。
- 另有 MCP 模板（`mcp/_template`、`mcp-db-ro`），说明插件包内含 MCP server 也是常规形态。

## 3. Claude Code 与 Codex 插件机制要点（结合本地证据）

| 机制 | Claude Code | Codex | Go 进程内动态加载 |
|---|---|---|---|
| 插件包 | 目录 + `.claude-plugin/plugin.json`（commands/agents/skills/hooks/.mcp.json 可选），市场用 marketplace.json | **兼容同一市场清单**（MindForge 实证）；native 配置在 `~/.codex/config.toml` | (b)：SDK `Plugins{type:local,path}` 只收**本地路径**——marketplace 安装（git 源）需 runner 先物化（clone 固定 rev）再以 local 注入；(a)：无任何内建，自建 loader |
| Skills | SKILL.md（frontmatter name/description），来自 user/project/plugins 目录；SDK 可白名单 | 支持 SKILL.md（0.145+ hooks 生态，skills 同格式） | (b)：`Skills` 选项 + `SettingSources` 直接控制发现范围；(a)：需自写 frontmatter 解析 + prompt/工具注入 |
| Hooks | hooks.json，PreToolUse/PostToolUse/Stop/SessionStart 等 | `~/.codex/hooks.json`（事件子集） | (b)：进程内 Go 回调（`Hooks` 选项）+ 插件自带 shell hooks 由 CLI 执行；(a)：用 agent middleware 模拟 Pre/PostToolUse，事件面要自己对齐 |
| MCP | .mcp.json（project）/user 配置；SDK `MCPServers` | config.toml `[mcp_servers.x]` command/args/env | (b)：`MCPServers` + `StrictMCPConfig`；(a)：port 有 mcp-go 适配器，可用但要自己拼 |
| 子 agent | Task 工具 + agents/*.md | 有 subagent 机制 | (b)：`Agents` 选项/插件自动注册；(a)：agent-as-tool 自组 |

**判断**："在 Go 进程内为 agent 动态装插件"——路线 (b) 做得到且就是设计意图（local plugin + skills 白名单 + strict MCP + setting sources，全可每次 Query 重配）；**做不到的**只有"marketplace 在线安装"这一步（SDK 不收 git 源），必须由 runner 预物化——这恰好是集中管控想要的注入点。路线 (a) 则是从零建格式层：SKILL.md 解析、hooks 事件模型、plugin.json 清单、marketplace 解析、工具动态注册，全部自研并随两个上游 CLI 的格式演进持续维护。

---

## 4. spec→repo 下发推荐架构

### 4.1 架构图（文字版）

```
┌─────────────────────────── Sentia 服务器进程（现有单二进制）───────────────────────────┐
│  webui/Fiber API        workflow Engine(langgraphdo, B1–B8 + gates)   auth/secrets     │
│      │                        │ feature 状态机                                    │
│      │  ① spec 冻结版本(B4 通过) + 用户触发"执行"                                   │
│      ▼                        ▼                                                   │
│  agent_tasks 表（GORM）: feature_id, repo_id, spec_version, base_branch,             │
│      plugin_set_id, budget_usd, status(queued/claimed/running/reporting/done/failed)│
│  plugin_registries / plugin_sets 表：marketplace 源、pin 版本/rev、skills 白名单      │
└──────────┬─────────────────────────────▲──────────────────────────────┬─────────────┘
           │ ② 轮询认领（v1，复用 auth 的 runner token）                  │ ④ 回报：事件流、
           │    （v2 可换 Redis Streams/NATS，接口不变）                   │    transcript(SessionStore
           ▼                                                             │    →Sentia)、diff、测试结果
┌─────────────────────── runner 进程：`sentia-agent`（新 cobra 子命令，同仓库）─────────┐
│  ⑤ fetch + `git worktree add` sentia/feature-{id}-{ts}（shell 出 git，见 4.3）       │
│  ⑥ 插件物化：按 plugin_set 从 pin 的 rev clone/更新到 <runner>/plugins/<name>@<rev>   │
│  ⑦ 组装 ClaudeAgentOptions：                                                        │
│      CWD=worktree; SystemPrompt=spec模板+repo上下文(repo_groups→Knot API 清单)        │
│      Plugins=[]PluginConfig{local,path}; Skills=白名单; StrictMCPConfig=true         │
│      SettingSources=[project](最小); Sandbox{network,…}; MaxBudgetUSD;                │
│      CanUseTool→Sentia 策略; Hooks(Go 回调)→事件桥→Sentia 实时 UI                     │
│  ⑧ claude.Query / ClaudeSDKClient 流式执行；结束跑快速测试（Bash，沙箱内）             │
│  ⑨ gitutil diff 摘要 → push 任务分支 → 回调 Sentia                                   │
└────────────────────────────────────────────────────────────────────────────────────┘
   ⑩ Sentia：feature → in_test；正式验收触发已有 CI（webhook 出、回调收，PRD 约束）
              人工 gate 审 diff/测试报告 → merge → accepted
```

### 4.2 关键决策与理由

| 决策 | 选择 | 理由与权衡 |
|---|---|---|
| agent 进程位置 | **独立 runner（同仓库 cobra 子命令）**，不嵌 Sentia 进程 | agent 本质是"在仓库里跑任意 shell"的工作负载：与 API 服务器同进程 = 崩溃面、资源面、令牌面全部耦合；独立进程可用不同机器/密度部署（按 repo_group 分 runner），令牌只下发到 runner。代价：多一个部署单元——用子命令把它留在同一个二进制里，代价最小。 |
| 任务队列 | **v1：DB 表 + 轮询认领**；v2 视吞吐换 Redis Streams/NATS | Sentia 是单二进制 + GORM，加消息件是纯运维成本；任务量（每 feature 一个编码任务）撑不起 Kafka。轮询间隔 5–10s 足够；接口上留 `ClaimTask/Report` 抽象，替换不动业务。 |
| 下发方式 | **git worktree，每任务一分支** | repo 已被 gitutil 克隆到 LocalPath（ADR 0003 语境），worktree 让同 repo 多任务并行且互不污染；分支命名可审计。**权衡**：go-git 不能创建 worktree，需 shell 出系统 `git`（runner 机器本就装 git/Claude CLI，可接受；worktree 生命周期要 GC，失败任务残留清理进 runner 职责）。 |
| 测试执行 | **双层**：agent 沙箱内跑快速测试（自反馈循环）+ 正式验收走已有 CI webhook | PRD 明文"不自建 CI runner"。权衡：快速层结果不作为验收依据，只作 agent 自纠错信号；验收只认 CI 回调。 |
| 与现有 workflow 的关系 | workflow Engine（langgraphdo）不动，agent 执行是它调用的一个外部步 | B 层已有 gate/状态机/驳回回跳，全部复用；agent 层只是把 B5 之后的"人写代码"换成"runner 执行"。这也是 (b) 不与 langgraphdo 冲突的原因。 |
| repo 上下文注入 | spec + repo_groups → knotapi API 清单作为 prompt 上下文 | ADR 0003 刚把关联表做成 ID 制，此处直接消费 `ListAPIsByGroupIDs`，agent 知道改哪个服务、动哪些接口。 |

### 4.3 每路线在 Go 进程内装插件的可做/不可做（汇总）

- **(b) 可做**：local 插件注入、skills 白名单、Go 回调 hooks、三类 MCP server、进程内 SDK MCP server、子 agent 定义、严格 MCP/设置源隔离、沙箱与预算。**不可做**：SDK 内直接 marketplace 在线安装（runner 物化解决）；模型只能走 Claude 生态（CLI 决定）。
- **(a) 可做**（自建后）：SKILL.md→动态工具/prompt 注入、Pre/PostToolUse→middleware、MCP→port 的 mcp-go 适配、plugin.json/marketplace.json→自写 loader、子 agent→agent-as-tool。**不可做/无意义**：复用 Claude Code 内建工具链（Edit/Bash 沙箱/文件检查点），全部要在 Go 侧重造；且无 CI 侧（Codex）执行能力。

---

## 5. 路线对比矩阵与推荐

| 维度 | (a) langchain_golang createReactAgent | (b) claude-agent-sdk-go |
|---|---|---|
| agent 循环完成度 | 高（tool loop、HITL interrupt、checkpointer、结构化输出） | 高（CLI 全量：文件编辑、Bash、Task 子 agent、检查点 RewindFiles） |
| **插件生态兼容（硬性需求）** | **无内建，全自建，永久追赶** | **原生：plugins/skills/hooks/MCP/agents 全一等公民** |
| 模型自由度 | 任意 provider（Sentia llm.Provider 同为 OpenAI 兼容路线） | Claude 系（CLI 绑定；可配代理但生态单一） |
| 依赖体量 | 大（全家桶：providers/vectorstores/textsplitters；Go 1.26） | 极小（go.mod 约 12 行，核心依赖 mcp go-sdk）+ **进程外 Claude Code CLI** |
| 进程模型 | 纯进程内库 | spawn CLI 子进程（stream-json） |
| 可控性/可观测 | 全可控（自写每一步）；观测自建 | CanUseTool 策略点 + Hooks 回调 + SessionStore transcript 镜像 + IncludeHookEvents 事件流 |
| 安全机制 | 自建（工具级） | 内建：PermissionMode、Sandbox（网络/命令表）、MaxBudgetUSD、VerbatimPrompts 防 @file 注入 |
| 成本控制 | 自管 token | MaxBudgetUSD / TaskBudget / Effort 现成 |
| 与 Sentia 现状契合 | 需替换/并存 langgraphdo 底座 | 零侵入：新进程新 seam，workflow 不动 |
| 长期维护风险 | 格式追赶 + 自研工具链 bug 面 | Python SDK 版本跟踪（现 v0.2.176）+ CLI 升级破坏（部分选项要求 CC 2.1.248+）+ Anthropic 锁定 |

**推荐：主 (b) + 备 (a)，且分工而非对赌。**

- **主：claude-agent-sdk-go 作执行器。** 硬性需求（Claude/Codex 风格插件）它已实现、测试覆盖密、Go 回调形态正好接 Sentia 的审计与策略；依赖极轻；独立 runner 天然匹配其子进程模型。
- **备/并行：langchain_golang 不弃用。** 现有 workflow（langgraphdo）继续做编排；若未来要求模型自由（如内网 OpenAI 兼容端点）或 Anthropic 成本/合规出问题，在 `AgentExecutor` 接口后面把 (b) 换成 (a)——(a) 的 CreateAgent+middleware+MCP 适配器足以实现一个"插件子集兼容"的执行器（skills/marketplace 解析可复用同一套物化代码）。
- 权衡声明：选 (b) 接受的代价是——runner 必须安装并 pin Claude Code CLI 版本（`CLIPath`）、token 费用走 Anthropic 计价、SDK 跟 Python 版本节奏走。这些都有缓解手段（CLI pin、预算上限、执行器接口），而 (a) 的代价（自建格式层且追不上两个上游 CLI 的演进）无法靠工程缓解。

---

## 6. 插件安装机制方案（回答"agent 自装 vs 集中管理"）

### 6.1 推荐：配置台集中管理 + runner 物化（"集中装，运行时注入"）

1. **Sentia 建 `plugin_registries`（marketplace 源，含 git URL + 凭据）与 `plugin_sets`（插件清单：name@rev/version、skills 白名单、hooks 启用位、MCP 配置）**，控制台 UI 维护，复用 `entity:write` 权限模型（与 ADR 0003 的管理接口同风格）。
2. 安装动作 = Sentia（或 runner 首次认领时）clone/checkout **pin 的 rev** 到 `<runner>/plugins/<name>@<rev>`，内容物校验（plugin.json 存在、skills frontmatter 可解析）。
3. 运行时通过 `Plugins []PluginConfig{Type:"local", Path:...}` + `Skills` 白名单 + `StrictMCPConfig:true` + `SettingSources:[project]` 注入——**每次 Query 全量可重配**，两次运行之间零隐式状态。
4. 升级 = 改 plugin_set 的 rev → 新任务自动用新版；回滚同路径。审计 = plugin_sets 变更历史 + 每个任务的 plugin_set 快照。

理由（与 ADR 0003 同哲学：**状态归 Sentia，引擎保持零宿主耦合**——Knot 不加宿主字段，Claude CLI/Codex 同样不做全局安装污染）：

- **可复现**：任务报告里"用了哪些插件哪个版本"是确定性的；
- **可审计可撤销**：出事时一个 rev 回滚，不用登 runner 清 `~/.claude`；
- **安全边界前置**：插件 hooks 是任意 shell 执行，信任边界必须在准入（人审 marketplace 源 + rev pin），而不是运行时（agent 自己 fetch 时已经晚了——恶意 SKILL.md/hook 在加载即生效）。

### 6.2 agent 自装：默认禁止，演进为"申请—审批"

- 直接允许 agent 运行时 `claude plugin install` / fetch 任意源：供应链风险（prompt 注入即可诱导装后门插件）、运行不可复现、绕过审计。**默认关闭。**
- 可接受的演进形态：给 agent 一个 `request_plugin(name, source, reason)` 工具（Sentia 侧实现，走 CanUseTool 同款策略通道），落到人工/策略 gate，批准后进 plugin_set 集中物化，**下一次运行生效**（不在当前会话热插拔——热插拔破坏可复现性，且 CLI 会话中段加载插件语义不明）。
- Codex 侧同理：`codex plugin add` / config.toml 变更都视为 runner 机器全局状态变更，统一收敛到 plugin_set 管线。

### 6.3 沙箱与安全要求（runner 最小清单）

1. 每任务独立 worktree + 独立临时 HOME（`Env` 注入），`SettingSources` 收紧到 project，杜绝 runner 宿主 `~/.claude`/`~/.codex` 泄入；
2. `StrictMCPConfig:true`，MCP 只来自 plugin_set；SDK MCP server（`CreateSdkMcpServer`）优先用于 Sentia 自有工具（如"查 Knot API 清单"），避免 shell MCP；
3. `Sandbox` 开启（网络按 repo 需要配白名单，如仅允许包管理源）；`MaxBudgetUSD` + `MaxTurns` 双上限；
4. `CanUseTool` 回调接 Sentia 策略：Bash 命令黑名单（curl 外网/curl 内网元数据）、git push 仅允许任务分支；
5. 仓库凭据走 `internal/secrets`（TokenEnc 已加密），按任务注入 Env，不落 runner 磁盘；
6. `VerbatimPrompts:true`（spec 文本来自外部需求，防 @file 注入展开）；
7. transcript 经 `SessionStore` 全量回 Sentia 入库（审计 + 前端回放）。

---

## 7. 风险与未决问题

**风险**

| # | 风险 | 缓解 |
|---|---|---|
| R1 | Claude Code CLI 升级破坏 SDK 协议（选项注明部分需 CC 2.1.248+） | runner pin CLI 版本（`CLIPath`），升级走灰度 runner；SDK 仓跟踪 Python 版本发布 |
| R2 | Anthropic 模型/计费锁定 | `AgentExecutor` 接口隔离；(a) 路线保底（skills/marketplace 物化代码两路线复用） |
| R3 | 插件供应链（hooks=任意 shell） | 只允许审批过的 marketplace 源 + rev pin + 内容物校验；默认无自装 |
| R4 | go-git 无 worktree 创建，shell 出系统 git 的错误面 | worktree 操作收敛 runner 单点 + 失败 GC；`gitutil` 已有纯 Go 基础可兜底 fetch/diff |
| R5 | 长任务（数十分钟）与轮询队列的可见性 | Hooks 事件桥 + transcript mirror 实时上行，UI 不依赖任务完成 |
| R6 | DB 轮询在多 runner 下的竞争 | 认领用条件 UPDATE（`WHERE status='queued'`）即可，GORM 单语句；无需引队列件 |
| R7 | (a)(b) 双线并存的认知成本 | 明文分工：(b)=执行器，(a)/langgraphdo=编排；不在 (a) 上复刻插件层，除非触发 R2 |

**未决问题（需产品/用户拍板）**

1. runner 部署拓扑：v1 单机（与 Sentia 同机）是否可接受？还是首日就按 repo_group 分机（涉及 runner 注册与心跳设计）？
2. 插件审批流：单人直批还是引入类似 feature gate 的评审角色（架构组）？
3. Codex 引擎是否要作为 (b) 之外的第三执行器（`codex exec` + config.toml）？插件格式已兼容，但 runner 需多管一套 CLI——建议 R2 触发时再评估。
4. 测试结果作为 feature 状态机输入的口径：快速测试失败是否允许 agent 自动重试（重试预算几个 turn）？
5. spec 模板版本化（B4 已有模板概念）与 plugin_set 的版本组合是否要绑定成"执行配置档位"（一次定义，多 feature 复用）？

---

## 附：证据索引（本地路径）

- createReactAgent：`langchain_port/langchain_golang/langgraph/prebuilt/create_react_agent.go`、`langchain/agents/create_agent.go`（With* 选项族）、`langchain/agents/subagent_test.go`（agent-as-tool）
- SDK 选项：`claude_agent_sdk_port/claude-agent-sdk-go/options.go`（Plugins/Skills/Hooks/Agents/Sandbox/SessionStore 全量注释）、`types.go`（PluginConfig/MCPServerConfig/AgentDefinition）、`internal/transport/subprocess.go`（CLI spawn 参数）
- SDK API：`query.go`（Query/QuerySync）、`client.go`（ClaudeSDKClient 全方法）
- 插件样例：`MindForge/.claude-plugin/marketplace.json`、`MindForge/plugins/mindforge-zh-cn/.claude-plugin/plugin.json`、`MindForge/hooks/README.md`（多 harness 事件矩阵）、`MindForge/cli/mindforge/doctor.go`（`~/.codex/hooks.json`、codex 0.145+）
- Sentia 侧：`docs/adr/0003-repo-group-association-owned-by-sentia.md`、`internal/llm/llm.go`（Provider/WithTools）、`internal/workflow/engine.go`（langgraphdo 底座）、`internal/gitutil/gitutil.go`（CloneOrPull/diff）、`internal/model/types.go`（Repo/LocalPath）、`docs-PRD.md`（"不自建 CI runner"约束、B3–B6、feature 状态机）
- 构建验证：两仓 `go build ./...` 均退出码 0（2026-11-10）
