# Sentia

**English is the primary README.** [简体中文说明](README.zh-CN.md).

Sentia is an open-source platform for perceiving and delivering development material. It connects requirements, code, APIs, schemas, tests, releases, and chat in one self-hosted application. One Go binary ships the REST API, the SSE stream, and an embedded Vue 3 SPA. SQLite stores the data.

> **Project status:** v0.2.0, early-stage software. Evaluate with local or disposable data first. Read [Security and Limits](docs/product/security-and-limits.md) before shared use.

## Contents

- [Why Sentia](#why-sentia)
- [Product pillars](#product-pillars)
- [Feature map](#feature-map)
- [Quick start](#quick-start)
- [Build from source](#build-from-source)
- [Configuration](#configuration)
- [CLI commands](#cli-commands)
- [Core concepts](#core-concepts)
- [Architecture](#architecture)
- [Documentation](#documentation)
- [Repository layout](#repository-layout)
- [Contributing](#contributing)
- [License](#license)

## Why Sentia

Teams keep delivery material in separate tools. Requirements, code, APIs, schemas, tests, and release records drift apart. Sentia links the material and carries one requirement from PRD to release. Each workflow step writes its output as material. Later steps reuse that material.

Sentia gives a team five outcomes:

- Start work from a PRD and keep spec, plan, cases, and release records connected.
- Check the impact before changing an API, service, or schema.
- Ask questions against the team's own material with clickable citations.
- Run coding tasks in isolated git worktrees with a pluggable agent executor.
- Keep human gates on every promotion and every agent result.

## Product pillars

| Pillar | What it does | Main surfaces |
| --- | --- | --- |
| Material hub | Tracks projects, requirements, repos, APIs, schemas, test cases, templates, sprints, and releases | `/materials/*`, `/features`, `/apis`, `/docs` |
| Delivery workflow | Runs B1-B8 with human gates, reruns, pauses, branches, and archive records | `/workflows`, `/runs`, `/features/:key` |
| Perception and knowledge | Builds repo file indexes, KB documents, vector entries, design drafts, and environment probes | `/repos`, `/designs`, `/kb`, `/settings/general` |
| Query and impact | Traverses the material graph and answers with full-material RAG chat | `/graph/impact`, `/chat` |
| Agent execution | Dispatches frozen specs into isolated worktrees and returns logs, diff, test reports, and review gates | `/implementation`, `/pipelines`, `/defects/drafts` |
| Governance | Applies role-by-action RBAC, menu visibility, audit records, write budgets, execution governance, and encrypted secrets | `/settings/permissions`, `/audit`, `/execgov` |

## Feature map

### Material management

- Projects with owning groups and cycles. Feature lifecycle state machine.
- Git repos and local paths. HEAD detection and incremental perception. Repo tokens are encrypted at rest.
- HTTP and RPC APIs with groups, markdown docs, nested parameter trees, examples, and OpenAPI 3.x import/export.
- Database and cache designs. Read-only DDL snapshots for SQLite, MySQL, and PostgreSQL. Manual Redis key design. DSNs are encrypted at rest.
- Test case CRUD with links to requirement entries and execution results.
- Versioned generation templates with an SDD structure. Built-in defaults are available.
- Sprints, release records, release notes, and webhook delivery status.
- Environment probes for uv, python3, and Java. Startup, daily, and manual runs.
- Role-by-action RBAC with six built-in groups and project roles.

### PRD to release

The B1-B8 workflow implements the loop. Human gates sit at each step. Each step writes its output as material.

`PRD upload -> business requirements -> spec -> plan -> test cases -> acceptance -> release`

- Upload PDF, TXT, MD, DOCX, or XLSX. Fetch a URL or use the two-tab manual entry.
- Recommend and attach services for each requirement.
- Build an exploration report from repos, APIs, schemas, and probes. Conclusions carry references.
- Generate spec drafts with user stories, functional requirements, and acceptance scenarios.
- Generate a plan with tasks, dependencies, and tracing to user stories. Generate Given/When/Then cases.
- Test each delivered service independently. The feature enters testing only after all system requirements are delivered. B7 builds the coverage matrix and requires an acceptance environment before approval.
- B8 generates a draft deployment checklist. Fill in each item or explicitly mark it blank before archival or approval. B8 approval archives the document and notifies CI; neither confirms deployment.
- Operations explicitly confirms deployment start and completion in Releases. Only completion marks the feature released. Plan rollout waves, health checks, monitoring time and rollback criteria following [Azure safe deployment practices](https://learn.microsoft.com/en-us/azure/well-architected/operational-excellence/safe-deployments).

### Perception, query, and impact

- Build a file index, KB documents, and vector entries from a repo. Updates follow HEAD changes.
- Produce AI drafts of design material from perceived material.
- Traverse the material graph across features, cases, APIs, services, and releases in both directions.
- Chat over full material with SSE streaming and clickable citations. One read-only `kbcli_search` tool returns reranked evidence. Sentia writes the final answer.
- Open a citation or defect evidence card in the code browser. The URL carries `?path=` and `?line=`, and the editor highlights the target line.

### Agent execution and review

- Dispatch a frozen spec to an isolated git worktree branch named `sentia/feature-*`.
- Run the coding task with `woca/engine v0.4.8` by default. `claude-agent-sdk-golang` is the fallback. System and project administrators select the executor in Settings.
- Persist transcripts across runs. Interrupt a live turn. Reuse or sweep worktrees.
- Report defects from the coding agent with the `sentia_report_defect` host tool.
- Review results in the pipeline view. Approve or reject at a human gate.
- Run a read-only review mode. Findings become defect drafts via `sentia_draft_defect`. A human confirms each draft before it becomes a defect.
- Turn on the org-wide automatic code defect review switch. Phase 0 records the request at the approval gate; it does not dispatch review runs yet.

### Governance and operations

- Encrypted LLM keys, repo tokens, and database DSNs. Outbound masking through `llm.mask`.
- Provider registry with per-feature bindings and masking. Configurable document parser runtime.
- Menu visibility overlay, deny-only semantics, and per-user chat tool policies.
- Execution governance for agent runs, perception runs, and tool commands.
- Embedded MCP server at `/mcp` with token auth and `mcp.tool` audit entries.
- Central log plus per-component rotating logs under `<dataDir>/logs/components/`.

See the [Feature Map](docs/product/feature-map.md) for the full capability list and current limits.

## Quick start

### Prerequisites

- Go 1.27.4 or newer, for a source build. See `go.mod`.
- Node.js 20 or newer and npm, for the frontend build.
- A release binary, if you do not want to build from source. No Go or Node.js needed.
- An OpenAI-compatible LLM endpoint for AI features. Rules provide a fallback when none is configured.
- `woca/engine` needs no external CLI. The `claude` executor needs the Claude Code CLI if you select it.

### Run the demo

```bash
make demo TEMPLATE=bank LANG=en
```

Open http://localhost:8321.

Click a test case title to open its shareable detail page with linked requirements, preconditions, steps, expected results and execution information. Kanban groups features, system requirements, defects and releases into role-specific stages rather than workflow nodes.

`make bank` defaults to Chinese. It recreates the marked `.sentia_bank` directory under the OS temporary directory, then starts Web and Agent together on loopback. It discards prior demo settings and tasks, not your normal Sentia home. Stop the previous demo first. `make reset` only rebuilds the application. For a fresh persistent directory use `make demo DATA_DIR=./.examples/bank-dev`. Configure a tool-capable global LLM provider, then dispatch one of [five ready service tasks](examples/banking/README.md) with `woca`.

| Account | Password | Role |
| --- | --- | --- |
| `admin@sentia.local` | `sentia-admin` | System administrator |
| `pm@jiade.demo` | `demo123` | Product |
| `dev@jiade.demo` | `demo123` | Development |
| `dev2@jiade.demo` | `demo123` | Development |
| `qa@jiade.demo` | `demo123` | Test |
| `qa2@jiade.demo` | `demo123` | Test |
| `ops@jiade.demo` | `demo123` | Operations |
| `arch@jiade.demo` | `demo123` | Architecture |
| `padmin@jiade.demo` | `demo123` | Project administrator |

Change these passwords before shared use. Member credentials may be stored in plaintext in the database.

## Build from source

```bash
make deps
make build
./bin/sentia serve
```

`make build` creates `bin/sentia`. It embeds the Vue UI in the binary. `make serve` starts the built binary without rebuilding. `make start` builds, then starts the binary in the background.

Data directory precedence: `--data` > `SENTIA_HOME` > legacy `SENTIA_DATA` > the platform user home plus `.sentia` (`$HOME` on macOS/Linux, `%USERPROFILE%` on Windows). Use absolute paths. Ordinary Make targets use `DATA_DIR`, otherwise the environment overrides or `./data`. `make clean` removes only the build artifact.

Run `make help` for all targets.

## Configuration

Configure the product in the web Settings page. Do not rely on a `.env` file for production settings.

| Area | Key / API | Notes |
| --- | --- | --- |
| LLM providers | `/api/llm-providers`, `/api/settings` | Registry with per-feature bindings. Keys are encrypted at rest. |
| Embedding | `GET/PUT /api/settings/embed-model` | Local hash embedder or a configured embedding provider. |
| Coding executor | `GET/PUT /api/agent/executor` | System default. Project override: `GET/PUT /api/projects/:id/agent-executor`. |
| Automatic review | `GET/PUT /api/agent/auto-review` | Org-wide switch in `sys_core_settings`. Default off. |
| Menu visibility | `/api/menu-visibility` | Deny-only overlay on the derived role matrix. |
| Parser runtime | `/api/parser-config` | Configurable document parsing settings. |
| Execution governance | `/api/execgov/*` | Policies, grants, and runs. |
| Outbound masking | `llm.mask` | One regex per line. Invalid lines are skipped. |

`agent.executor` accepts `woca` or `claude`. Resolution order is request body, project override, system default, then `woca`. The pipeline row freezes the chosen executor.

## CLI commands

| Command | Purpose |
| --- | --- |
| `sentia serve` | Start the web UI and API in the foreground |
| `sentia demo` | Seed demo data only; `make demo` also starts the web server and agent runner |
| `sentia start` | Start the server in the background |
| `sentia stop` | Stop the background server |
| `sentia restart` | Restart the background server |
| `sentia status` | Show background server status |
| `sentia agent` | Run the agent task runner |
| `sentia execgov run -- <cmd>` | Run an external tool under execution governance |
| `sentia worktrees` | Inspect or clean agent worktrees |
| `sentia version` | Print the binary version |

Daemon control files are relative to `SENTIA_HOME` (default: `.sentia` under the user home). Use the same environment for start, status and stop. `--data` and legacy `SENTIA_DATA` only override application data:

```text
sentia.pid              PID of the managed server
sentia.daemon.json      address, data dir, executable, start time
sentia.start.lock       short-lived start lock
logs/sentia-daemon.log  daemon stdout and stderr
```

Example:

```bash
sentia start --addr :8321
sentia status
sentia restart
sentia stop
```

Run `sentia agent --data <same dir>` in a separate process. Point it at the same data directory as `sentia serve`.

## Core concepts

| Concept | Meaning |
| --- | --- |
| Business requirement | User-facing requirement, stored as `feature` |
| System requirement | Specification document, stored as a `spec` shard |
| Plan | Task document derived from a spec |
| Material | Any tracked project asset, such as an API, schema, test, or release |
| Workflow | B1-B8 delivery process with human gates |
| Perception | Extraction of material knowledge from repos and hosts |
| Knowledge base | Indexed material used by read-only chat search |
| Pipeline | Agent execution record for one spec and worktree |
| Defect draft | Human-gated finding topic from a review run, with an evidence array |

Product terms follow the [docs unification spec](docs/specs/2026-11-20-docs-unification-spec.md).

## Architecture

| Layer | Implementation |
| --- | --- |
| Binary | Go 1.27.4, `CGO_ENABLED=0` |
| HTTP | Fiber v2, REST, SSE, and an embedded MCP StreamableHTTP endpoint |
| UI | Vue 3, Vite, Pinia, Tailwind CSS, daisyUI, embedded with `go:embed` |
| Storage | SQLite through GORM and gormlite |
| Vectors | sqlite-vec plus a local hash embedder or a configured embedding provider |
| Graph | `projanvil/vectra` |
| Git | go-git v5 |
| KB | `ProjAnvil/kbcli/engine v0.8.0` as an embedded Go library |
| Coding executor | `projanvil/woca/engine v0.4.8` by default; `ProjAnvil/claude-agent-sdk-golang v0.2.176` as fallback |
| LLM | OpenAI-compatible provider registry; rules provide a fallback when absent |
| Logs | Central log plus per-component rotating logs under `<dataDir>/logs/components/` |

The kbcli engine does not run as an external CLI. Chat can call one read-only `kbcli_search` tool. Sentia generates the final answer. Chat cannot edit indexes or delete material. Confirmed chat write tools can create Sentia features, defects, and workflow runs under RBAC. Index updates follow Sentia-managed resource changes.

The agent runner is a separate `sentia agent` process. The default coding executor is an embedded Go engine. The API server never embeds the agent loop. See [ADR 0004](docs/adr/0004-agent-executor-and-runner.md) and [ADR 0007](docs/adr/0007-woca-default-coding-executor.md).

## Documentation

### Product docs

- [Product Overview](docs/product/overview.md)
- [Quick Start](docs/product/quick-start.md)
- [Feature Map](docs/product/feature-map.md)
- [Security and Limits](docs/product/security-and-limits.md)
- [Licensing](docs/product/licensing.md)

### Operations and design

- [Demo runbook](docs/runbooks/production-demo.md)
- [Windows manual acceptance](docs/runbooks/windows-manual-acceptance.md)
- [Architecture decisions](docs/adr/)
- [Specifications](docs/specs/)
- [PRD](docs-PRD.md)

## Repository layout

```text
cmd/sentia          CLI entry point
internal/agent      Agent executors, runner, worktrees, and host tools
internal/agenttools Chat tools and guarded writes
internal/chatbot    RAG chat
internal/execgov    Execution governance
internal/graph      Material graph
internal/kb         KB service, scheduler, observer, and indexing policy
internal/kbengine   kbcli engine host
internal/knotapi    API management backend
internal/logx       Central and component logging
internal/model      GORM models
internal/perception Repository and design perception
internal/server     HTTP routes and embedded SPA
internal/store      Storage, RBAC, audit, and vector records
internal/workflow   B1-B8 workflow engine
web/                Vue 3 SPA, vitest suite, and Playwright e2e suite
docs/product/       Public product documentation
```

## Contributing

Issues and pull requests are welcome on [GitHub](https://github.com/ProjAnvil/Sentia).

Before you open a pull request, run the checks:

```bash
make lint-error-codes
make test
cd web && npx vitest run && npx vue-tsc --noEmit
```

Write code comments, test assertion messages, commit messages, and release notes in English. Keep Chinese text only where the product needs it, for example the zh-CN locale dictionary and Chinese demo seed data.

## License

Sentia is licensed under the [MIT License](LICENSE).

Copyright (c) 2026 ProjAnvil.

Third-party components remain under their own licenses. See [NOTICE](NOTICE) and [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md). Two components are still marked `Verify before release` in that table.
