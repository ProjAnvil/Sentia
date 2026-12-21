# Sentia

**英文版为主文档。** [Read in English](README.md)。

Sentia 是开源的研发物料感知与交付平台。它把需求、代码、API、库表、用例、发布记录和聊天连在一个自托管应用里。单个 Go 二进制提供 REST API、SSE 流和内嵌 Vue 3 界面。数据存在 SQLite 里。

> **项目阶段：v0.2.0，早期软件。** 请先用本地数据或非生产数据评估。共享使用前阅读[安全与限制](docs/product/security-and-limits.md)。

## 目录

- [为什么需要 Sentia](#为什么需要-sentia)
- [产品支柱](#产品支柱)
- [功能地图](#功能地图)
- [快速开始](#快速开始)
- [从源码构建](#从源码构建)
- [配置](#配置)
- [命令](#命令)
- [核心概念](#核心概念)
- [架构](#架构)
- [文档](#文档)
- [仓库结构](#仓库结构)
- [参与贡献](#参与贡献)
- [许可证](#许可证)

## 为什么需要 Sentia

团队把交付物料放在不同工具里。需求、代码、API、库表、用例和发布记录会脱节。Sentia 连接这些物料，让一条需求从 PRD 走到发布。每个工作流步骤把产出写成物料。后续步骤复用这些物料。

Sentia 带来五项结果：

- 从 PRD 开工，保持 spec、plan、用例和发布记录关联。
- 改 API、服务或库表前查看影响面。
- 基于团队自己的物料问答，引用可点击。
- 在隔离 git worktree 里跑编码任务，执行器可插拔。
- 每次推进和每个 agent 结果都留人工 gate。

## 产品支柱

| 支柱 | 作用 | 主要界面 |
| --- | --- | --- |
| 物料中心 | 管项目、需求、代码库、API、库表、用例、模板、迭代、发布 | `/materials/*`、`/features`、`/apis`、`/docs` |
| 交付工作流 | B1-B8，含人工 gate、重跑、暂停、分支、归档 | `/workflows`、`/runs`、`/features/:key` |
| 感知与知识 | 建文件索引、KB 文档、向量条目、设计草稿、环境探测 | `/repos`、`/designs`、`/kb`、`/settings/general` |
| 查询与影响面 | 遍历物料图谱，用全物料 RAG 聊天回答 | `/graph/impact`、`/chat` |
| Agent 执行 | 把冻结 spec 派进隔离 worktree，回收日志、diff、测试报告、审核门 | `/implementation`、`/pipelines`、`/defects/drafts` |
| 治理 | 按动作 RBAC、菜单可见性、审计、写预算、执行治理、密钥加密 | `/settings/permissions`、`/audit`、`/execgov` |

## 功能地图

### 物料管理

- 项目带归属组和迭代。业务需求有状态机。
- Git 代码库和本地路径。支持 HEAD 检测与增量感知。仓库 token 加密落库。
- HTTP 与 RPC API。支持分组、markdown 文档、嵌套参数树、示例、OpenAPI 3.x 导入导出。
- 数据库与缓存设计。支持 SQLite、MySQL、PostgreSQL 只读 DDL 快照。支持手写 Redis key 设计。DSN 加密落库。
- 用例增删改查。用例关联需求条目和执行结果。
- 版本化生成模板，采用 SDD 结构。内置默认模板。
- 迭代、发布记录、发布说明、webhook 投递状态。
- uv、python3、Java 环境探测。支持启动时、每日、手动运行。
- 按动作的 RBAC。含六个内置组和项目角色。

### PRD 到发布

B1-B8 工作流实现这条链路。每步都有人工 gate。每步把产出写成物料。

`PRD 上传 → 业务需求 → spec → plan → 用例 → 验收 → 发布`

- 上传 PDF、TXT、MD、DOCX、XLSX。可抓取 URL，也可用双页签手动填写。
- 为每条需求推荐并挂接服务。
- 用代码库、API、库表和探测结果生成探索报告。结论带引用。
- 生成 spec 草稿，含用户故事、功能要求、验收场景。
- 生成 plan，含任务、依赖、到用户故事的追踪。生成 Given/When/Then 用例。
- 每个系统需求独立交付即可开始测试，全部交付后产品需求才进入测试。B7 生成覆盖矩阵，提交验收环境后才能审批。
- B8 生成发布清单草稿。归档或审批前，须逐项填写或明确勾选留空。B8 审批后归档并通知 CI，不代表生产上线。
- 运维在发布单中分别确认开始发布和完成上线，只有完成上线才将业务需求标记为已发布。可参考 [Azure 安全部署实践](https://learn.microsoft.com/zh-cn/azure/well-architected/operational-excellence/safe-deployments) 规划分批放量、健康检查、观测时长与回滚条件。

### 感知、查询与影响面

- 从代码库建文件索引、KB 文档和向量条目。HEAD 变化触发更新。
- 从感知物料生成设计物料 AI 草稿。
- 物料图谱双向遍历。覆盖需求、用例、API、服务、发布记录。
- 全物料聊天，SSE 流式输出，引用可点击。只读 `kbcli_search` 返回重排证据。Sentia 生成最终答案。
- 引用或缺陷证据卡可跳进代码查阅。URL 带 `?path=` 和 `?line=`，编辑器高亮目标行。

### Agent 执行与审查

- 把冻结 spec 派进隔离 git worktree，分支名为 `sentia/feature-*`。
- 默认用 `woca/engine v0.4.1` 跑编码任务。`claude-agent-sdk-golang` 作备选。系统管理员和项目管理员在设置页选择执行器。
- 跨轮保存 transcript。可中断进行中的轮次。可复用或清扫 worktree。
- 编码 agent 用 `sentia_report_defect` 工具登记缺陷。
- 在流水线视图审核结果。人工 gate 可批准或驳回。
- 只读审查模式用 `sentia_draft_defect` 产出缺陷草稿。人类确认后草稿才转为缺陷。
- 组织级自动代码缺陷审查开关。Phase 0 只在审核门记录请求，尚未派发审查 run。

### 治理与运维

- LLM 密钥、仓库 token、数据库 DSN 加密落库。`llm.mask` 做外发脱敏。
- Provider 注册表，支持按功能绑定。文档解析运行时可配置。
- 菜单可见性覆盖表、deny-only 语义、按用户的聊天工具策略。
- 执行治理覆盖 agent run、感知 run、工具命令。
- `/mcp` 内嵌 MCP 服务，带 token 鉴权和 `mcp.tool` 审计。
- 中央日志加按组件滚动日志，目录为 `<dataDir>/logs/components/`。

完整能力与当前限制见[功能地图](docs/product/feature-map.md)。

## 快速开始

### 前置条件

- 源码构建需要 Go 1.27.4 或更高版本，见 `go.mod`。
- 前端构建需要 Node.js 20 或更高版本，以及 npm。
- 不构建源码时可用发布二进制。无需 Go 或 Node.js。
- AI 功能需要 OpenAI 兼容端点。未配置时规则降级。
- `woca/engine` 不需外部 CLI。选 `claude` 执行器才需 Claude Code CLI。

### 运行演示

```bash
make demo TEMPLATE=bank  # 简写：make bank
```

打开 http://localhost:8321。

在「测试用例」中点击标题可打开独立详情，查看关联需求、前置条件、执行步骤、预期结果和执行记录。复制地址即可分享给有权限的同事。看板按角色展示产品需求、系统需求、缺陷或发布记录，不再按工作流节点分列。

`make bank` 默认使用中文，重建系统临时目录中带标记的 `.sentia_bank`，再启动 Web 和 Agent Runner。请先停止上一次演示；重建会清除旧演示配置和任务，不会清空正式实例。`make reset` 只清理并重新构建程序。如需指定新的持久目录，使用 `make demo LANG=zhcn DATA_DIR=./.examples/bank-dev`。配置支持工具调用的全局 LLM Provider 后，即可用 `woca` 下发[五个待开发服务](examples/banking/README.md)。

| 账号 | 密码 | 角色 |
| --- | --- | --- |
| `admin@sentia.local` | `sentia-admin` | 系统管理员 |
| `pm@jiade.demo` | `demo123` | 产品 |
| `dev@jiade.demo` | `demo123` | 开发 |
| `dev2@jiade.demo` | `demo123` | 开发 |
| `qa@jiade.demo` | `demo123` | 测试 |
| `qa2@jiade.demo` | `demo123` | 测试 |
| `ops@jiade.demo` | `demo123` | 运维 |
| `arch@jiade.demo` | `demo123` | 架构 |
| `padmin@jiade.demo` | `demo123` | 项目管理员 |

共享使用前请修改密码。成员凭据可能以明文存在数据库里。

## 从源码构建

```bash
make deps
make build
./bin/sentia serve
```

`make build` 生成 `bin/sentia`，并把 Vue 界面嵌入二进制。`make serve` 直接启动已构建二进制。`make start` 先构建，再后台启动。

数据目录优先级：`--data` > `SENTIA_HOME` > 兼容变量 `SENTIA_DATA` > 系统用户主目录下的 `.sentia`（macOS/Linux 取 `$HOME`，Windows 取 `%USERPROFILE%`）。建议使用绝对路径。普通 Make 目标优先用 `DATA_DIR`，其次是上述环境变量，未设置时用 `./data`。`make clean` 只清理构建产物。

运行 `make help` 查看全部命令。

## 配置

在网页设置页配置产品。生产配置不要依赖 `.env` 文件。

| 区域 | 键 / API | 说明 |
| --- | --- | --- |
| LLM provider | `/api/llm-providers`、`/api/settings` | 注册表加按功能绑定。密钥加密落库。 |
| Embedding | `GET/PUT /api/settings/embed-model` | 本地哈希 embedder 或配置的 embedding provider。 |
| 编码执行器 | `GET/PUT /api/agent/executor` | 系统默认值。项目覆盖：`GET/PUT /api/projects/:id/agent-executor`。 |
| 自动审查 | `GET/PUT /api/agent/auto-review` | 组织级开关，存 `sys_core_settings`。默认关。 |
| 菜单可见性 | `/api/menu-visibility` | 在派生角色矩阵上做 deny-only 覆盖。 |
| 解析运行时 | `/api/parser-config` | 可配置文档解析设置。 |
| 执行治理 | `/api/execgov/*` | 策略、授权、run。 |
| 外发脱敏 | `llm.mask` | 每行一条正则。非法行跳过。 |

`agent.executor` 接受 `woca` 或 `claude`。解析顺序为请求体、项目覆盖、系统默认值、`woca`。流水线行冻结所选执行器。

## 命令

| 命令 | 用途 |
| --- | --- |
| `sentia serve` | 前台启动 Web 界面和 API |
| `sentia demo` | 仅灌入演示数据；`make demo` 还会启动 Web 和 Agent Runner |
| `sentia start` | 后台启动服务 |
| `sentia stop` | 停止后台服务 |
| `sentia restart` | 重启后台服务 |
| `sentia status` | 查看后台服务状态 |
| `sentia agent` | 运行 Agent 任务 runner |
| `sentia execgov run -- <命令>` | 在执行治理策略下运行外部命令 |
| `sentia worktrees` | 检查或清理 Agent worktree |
| `sentia version` | 打印二进制版本 |

后台控制文件相对 `SENTIA_HOME`（默认用户主目录下的 `.sentia`）存放。启动、查询和停止需使用同一环境。`--data` 和旧变量 `SENTIA_DATA` 仅覆盖应用数据目录：

```text
sentia.pid              后台服务 PID
sentia.daemon.json      地址、数据目录、程序路径、启动时间
sentia.start.lock       启动期间的临时锁
logs/sentia-daemon.log  后台服务标准输出与错误输出
```

示例：

```bash
sentia start --addr :8321
sentia status
sentia restart
sentia stop
```

用独立进程运行 `sentia agent --data <同一目录>`。数据目录必须与 `sentia serve` 一致。

## 核心概念

| 概念 | 含义 |
| --- | --- |
| 业务需求 | 面向用户的 requirement，存储为 `feature` |
| 系统需求 | 规格文档，存为 `spec` 分片 |
| plan | 从 spec 派生的任务文档 |
| 物料 | 项目中的可追踪资产，如 API、库表、用例、发布记录 |
| 工作流 | B1-B8 交付流程，带人工 gate |
| 感知 | 从仓库和运行环境抽取物料知识 |
| 知识库 | 供只读聊天检索使用的索引物料 |
| 流水线 | 一个 spec 与 worktree 对应的 Agent 执行记录 |
| 缺陷草稿 | 审查 run 产出的人工把关发现 topic，带证据数组 |

产品术语遵循[文档统一规范](docs/specs/2026-11-20-docs-unification-spec.md)。

## 架构

| 层 | 实现 |
| --- | --- |
| 二进制 | Go 1.27.4，`CGO_ENABLED=0` |
| HTTP | Fiber v2，REST、SSE、内嵌 MCP StreamableHTTP 端点 |
| 界面 | Vue 3、Vite、Pinia、Tailwind CSS、daisyUI，`go:embed` 内嵌 |
| 存储 | SQLite，通过 GORM 与 gormlite 访问 |
| 向量 | sqlite-vec，本地哈希 embedder 或配置的 embedding provider |
| 图谱 | `projanvil/vectra` |
| Git | go-git v5 |
| 知识库 | `ProjAnvil/kbcli/engine v0.8.0`，作为 Go 库内嵌 |
| 编码执行器 | 默认 `projanvil/woca/engine v0.4.1`，备选 `ProjAnvil/claude-agent-sdk-golang v0.2.176` |
| LLM | OpenAI 兼容 provider 注册表，未配置时规则降级 |
| 日志 | 中央日志与按组件滚动日志，目录为 `<dataDir>/logs/components/` |

kbcli engine 不作为外部 CLI 运行。聊天只调用只读 `kbcli_search`。Sentia 生成最终答案。聊天不能编辑索引，也不能删除物料。经用户确认的写工具可在 RBAC 下创建业务需求、缺陷和工作流运行。索引更新由 Sentia 管控的资源变化触发。

agent runner 是独立的 `sentia agent` 进程。默认编码执行器是内嵌 Go 引擎。API server 不内嵌 agent 循环。见 [ADR 0004](docs/adr/0004-agent-executor-and-runner.md) 与 [ADR 0007](docs/adr/0007-woca-default-coding-executor.md)。

## 文档

### 产品文档

- [产品概览](docs/product/overview.md)
- [快速开始](docs/product/quick-start.md)
- [功能地图](docs/product/feature-map.md)
- [安全与限制](docs/product/security-and-limits.md)
- [许可证说明](docs/product/licensing.md)

以上产品文档目前以英文为主。

### 运维与设计

- [演示 runbook](docs/runbooks/production-demo.md)
- [Windows 手动验收](docs/runbooks/windows-manual-acceptance.md)
- [架构决策](docs/adr/)
- [规格文档](docs/specs/)
- [PRD](docs-PRD.md)

## 仓库结构

```text
cmd/sentia          CLI 入口
internal/agent      Agent 执行器、runner、worktree、host tool
internal/agenttools 聊天工具与受控写入
internal/chatbot    RAG 聊天
internal/execgov    执行治理
internal/graph      物料图谱
internal/kb         KB 服务、调度、observer、索引策略
internal/kbengine   kbcli engine 宿主
internal/knotapi    API 管理后端
internal/logx       中央日志与组件日志
internal/model      GORM 模型
internal/perception 仓库与设计物料感知
internal/server     HTTP 路由与内嵌 SPA
internal/store      存储、RBAC、审计、向量记录
internal/workflow   B1-B8 工作流引擎
web/                Vue 3 SPA、vitest 与 Playwright e2e
docs/product/       公开产品文档
```

## 参与贡献

欢迎在 [GitHub](https://github.com/ProjAnvil/Sentia) 提 issue 和 pull request。

提交 pull request 前跑检查：

```bash
make lint-error-codes
make test
cd web && npx vitest run && npx vue-tsc --noEmit
```

代码注释、测试断言文案、commit message、release notes 用英文。只有产品需要时才保留中文，例如 zh-CN 语言包和中文演示种子数据。

## 许可证

Sentia 使用 [MIT License](LICENSE)。

版权归 ProjAnvil，年份为 2026。

第三方组件保留各自许可证。详见 [NOTICE](NOTICE) 与 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。其中两项仍标记为 `Verify before release`。
