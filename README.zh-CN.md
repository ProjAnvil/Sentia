# Sentia

**英文版为主文档。** [阅读英文 README](README.md)。

Sentia 是开源的研发物料感知与交付平台。它把需求、代码、API、库表、用例、发布记录和聊天连接在一个自托管应用里。项目以单个 Go 二进制交付，内嵌 Vue 界面和 SQLite 存储。

> **项目阶段：早期软件。** 建议先用本地数据或非生产数据评估。共享使用前请阅读[安全与限制](docs/product/security-and-limits.md)。

## 目录

- [为什么需要 Sentia](#为什么需要-sentia)
- [能做什么](#能做什么)
- [快速开始](#快速开始)
- [从源码构建](#从源码构建)
- [命令](#命令)
- [核心概念](#核心概念)
- [文档](#文档)
- [许可证](#许可证)

## 为什么需要 Sentia

团队常把需求、代码、API、库表、用例和发布记录分散在多个工具中。信息容易脱节。Sentia 把这些物料连接起来，并让一条业务需求从 PRD 走到发布。每个工作流步骤都会把产出保存为物料。后续步骤直接复用这些物料。

Sentia 帮助团队：

- 从 PRD 开始工作。
- 保持 spec、plan、用例和发布记录关联。
- 修改 API 或服务前查看影响面。
- 基于自身物料进行带引用的问答。
- 在隔离 git worktree 中执行编码任务。

## 能做什么

| 领域 | 能力 |
| --- | --- |
| 物料管理 | 项目、业务需求、代码库、API、库表和缓存设计、用例、模板、迭代、发布记录 |
| 工作流 | B1-B8 步骤、人工 gate、重跑、暂停、分支对比 |
| 感知 | 仓库文件索引、KB 文档、向量条目、设计物料草稿、环境探测 |
| 影响面 | 跨需求、用例、API、服务、发布记录的物料图谱遍历 |
| 聊天 | 全物料 RAG 问答，SSE 流式输出，引用可点击跳转 |
| 知识库检索 | 只读 `kbcli_search`，检索已索引知识库 |
| Agent 执行 | 独立 runner、隔离 worktree、日志、diff、测试报告、人工审核 |
| 运维 | RBAC、审计、发布 webhook、组件日志 |

完整能力与限制见[功能地图](docs/product/feature-map.md)。

## 快速开始

### 前置条件

- 源码构建需要 Go 工具链，版本见 `go.mod`。
- 前端构建需要 Node.js 20 或更高版本，以及 npm。
- 不构建源码时，可使用发布二进制。
- `sentia agent` 需要本机安装 Claude Code CLI。Sentia 不捆绑该 CLI。

### 运行演示

```bash
make demo
```

打开 http://localhost:8321。

该命令会灌入 Jiade 示例数据，然后前台启动服务。默认使用英文种子数据。`make LANG=zhcn demo` 使用中文种子数据。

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

共享使用前请修改密码。成员凭据可能以明文保存在数据库中。

## 从源码构建

```bash
make deps
make build
./bin/sentia serve
```

`make build` 生成 `bin/sentia`，并把 Vue 界面嵌入二进制。`make serve` 直接启动已构建二进制。`make start` 先构建，再后台启动。

二进制通过 `--data <dir>` 或 `SENTIA_DATA` 读取数据目录。二进制默认目录是 `~/.sentia`。Makefile 默认使用 `./data`。

运行 `make help` 查看全部命令。

## 命令

| 命令 | 用途 |
| --- | --- |
| `sentia serve` | 前台启动 Web 界面和 API |
| `sentia demo` | 灌入演示数据并前台启动服务 |
| `sentia start` | 后台启动服务 |
| `sentia stop` | 停止后台服务 |
| `sentia restart` | 重启后台服务 |
| `sentia status` | 查看后台服务状态 |
| `sentia agent` | 运行 Agent 任务 runner |
| `sentia worktrees` | 检查或清理 Agent worktree |
| `sentia version` | 打印二进制版本 |

`--data` 设置应用数据目录。后台控制文件固定放在 `~/.sentia/`：

```text
~/.sentia/sentia.pid         后台服务 PID
~/.sentia/sentia.daemon.json 地址、数据目录、程序路径、启动时间
~/.sentia/sentia.start.lock  启动期间的临时锁
~/.sentia/logs/sentia-daemon.log 后台服务标准输出与错误输出
```

示例：

```bash
sentia start --addr :8321 --data ~/.sentia
sentia status
sentia restart
sentia stop
```

用独立进程运行 `sentia agent --data <同一目录>`。数据目录必须与 `sentia serve` 一致。

## 核心概念

| 概念 | 含义 |
| --- | --- |
| 业务需求 | 面向用户的 requirement，存储为 `feature` |
| 系统需求 | 对应 spec 文档 |
| plan | 从 spec 派生出的任务文档 |
| 物料 | 项目中的可追踪资产，如 API、库表、用例、发布记录 |
| 工作流 | B1-B8 交付流程，带人工 gate |
| 感知 | 从仓库和运行环境抽取物料知识 |
| 知识库 | 供只读聊天检索使用的索引物料 |
| 流水线 | 一个 spec 与 worktree 对应的 Agent 执行记录 |

产品术语遵循[文档统一规范](docs/specs/2026-11-20-docs-unification-spec.md)。

## 架构

| 层 | 实现 |
| --- | --- |
| 二进制 | Go，`CGO_ENABLED=0` |
| HTTP | Fiber v2，REST 与 SSE |
| 界面 | Vue 3、Vite、Pinia、Tailwind CSS、daisyUI，`go:embed` 内嵌 |
| 存储 | SQLite，通过 GORM 与 gormlite 访问 |
| 向量 | sqlite-vec，本地哈希 embedder 或配置的 embedding provider |
| 图谱 | projanvil/vectra |
| Git | go-git v5 |
| 知识库 | kbcli engine v0.5.0，作为 Go 库内嵌 |
| LLM | OpenAI 兼容 provider；未配置时规则降级 |
| 日志 | 中央日志与按组件滚动日志，目录为 `<dataDir>/logs/components/` |

kbcli engine 不作为外部 CLI 运行。聊天只调用只读的 `kbcli_search`。Sentia 生成最终答案。聊天不能编辑索引，也不能删除物料。经用户确认的写工具可在 RBAC 下创建 Sentia 业务需求、缺陷和工作流运行。索引更新由 Sentia 管控资源变化触发。

## 仓库结构

```text
cmd/sentia          CLI 入口
internal/agent      Agent runner
internal/agenttools 聊天工具
internal/chatbot    RAG 聊天
internal/graph      物料图谱
internal/kb         KB 服务、调度、observer、索引策略
internal/kbengine   kbcli engine 宿主
internal/knotapi    API 管理后端
internal/logx       中央日志与组件日志
internal/model      GORM 模型
internal/perception 仓库与设计物料感知
internal/scvrun     SCV 执行
internal/server     HTTP 路由与内嵌 SPA
internal/store      存储、RBAC、审计、向量记录
internal/workflow   B1-B8 工作流引擎
web/                Vue 3 SPA
docs/product/       公开产品文档
```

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

## 许可证

Sentia 使用 [MIT License](LICENSE)。

版权归 ProjAnvil，年份为 2026。

第三方组件保留各自许可证。详见 [NOTICE](NOTICE) 与 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
