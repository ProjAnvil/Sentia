# Sentia

**English is the primary language of this README.** [Read the Chinese version](README.zh-CN.md).

Sentia is an open-source platform for development material perception and delivery. It connects requirements, code, APIs, schemas, tests, releases, and chat in one self-hosted application. It ships as one Go binary with an embedded Vue UI and SQLite storage.

> **Project status:** early-stage software. Use local or disposable data first. Read [Security and Limits](docs/product/security-and-limits.md) before shared use.

## Contents

- [Why Sentia](#why-sentia)
- [What you can do](#what-you-can-do)
- [Quick start](#quick-start)
- [Build from source](#build-from-source)
- [CLI commands](#cli-commands)
- [Core concepts](#core-concepts)
- [Architecture](#architecture)
- [Documentation](#documentation)
- [Repository layout](#repository-layout)
- [License](#license)

## Why Sentia

Teams keep delivery material in separate tools. Requirements, code, APIs, schemas, tests, and release records drift apart. Sentia links this material and carries one requirement from PRD to release. Each workflow step stores its output as material. Later steps reuse that material.

Sentia helps teams:

- Start work from a PRD.
- Keep spec, plan, tests, and release records connected.
- Check impact before changing an API or service.
- Ask questions against their own material with citations.
- Run coding tasks in isolated git worktrees.

## What you can do

| Area | Capability |
| --- | --- |
| Material management | Projects, business requirements, repos, APIs, database and cache designs, test cases, templates, sprints, and releases |
| Workflow | B1-B8 steps with human gates, reruns, pauses, and branch comparison |
| Perception | Repo file indexes, KB documents, vector entries, design material drafts, and environment probes |
| Impact analysis | Material graph traversal across requirements, cases, APIs, services, and releases |
| Chat | Full-material RAG chat with SSE streaming and clickable citations |
| KB search | Read-only `kbcli_search` against indexed knowledge bases |
| Agent execution | Separate runner, isolated worktrees, logs, diff, test reports, and human review |
| Operations | Role-based access control, audit records, release webhooks, and component logs |

See the [Feature Map](docs/product/feature-map.md) for the full list and current limits.

## Quick start

### Prerequisites

- Go toolchain from `go.mod`, for a source build.
- Node.js 20 or newer and npm, for the frontend build.
- Release binary, if you do not want to build from source.
- Claude Code CLI, only for `sentia agent`. Sentia does not bundle it.

### Run the demo

```bash
make demo
```

Open http://localhost:8321.

The target seeds Jiade sample data, then starts the server in the foreground. The seed uses English by default. Run `make LANG=zhcn demo` for Chinese seed text.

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

The binary reads its data directory from `--data <dir>` or `SENTIA_DATA`. The binary default is `~/.sentia` on Linux and macOS. The Makefile targets default to `./data`.

Run `make help` for all targets.

## CLI commands

| Command | Purpose |
| --- | --- |
| `sentia serve` | Start the web UI and API in the foreground |
| `sentia demo` | Seed demo data and start the server in the foreground |
| `sentia start` | Start the server in the background |
| `sentia stop` | Stop the background server |
| `sentia restart` | Restart the background server |
| `sentia status` | Show background server status |
| `sentia agent` | Run the agent task runner |
| `sentia worktrees` | Inspect or clean agent worktrees |
| `sentia version` | Print the binary version |

Use `--data` to set the application data directory. Daemon control files always live under `~/.sentia`:

```text
~/.sentia/sentia.pid          PID of the managed server
~/.sentia/sentia.daemon.json  address, data dir, executable, start time
~/.sentia/sentia.start.lock   short-lived start lock
~/.sentia/logs/sentia-daemon.log  daemon stdout and stderr
```

Example:

```bash
sentia start --addr :8321 --data ~/.sentia
sentia status
sentia restart
sentia stop
```

Run `sentia agent --data <same dir>` in a separate process. Point it at the same data directory as `sentia serve`.

## Core concepts

| Concept | Meaning |
| --- | --- |
| Business requirement | User-facing requirement, stored as `feature` |
| System requirement | Specification document, stored as `system requirement` |
| Plan | Task document derived from a spec |
| Material | Any tracked project asset, such as an API, schema, test, or release |
| Workflow | B1-B8 delivery process with human gates |
| Perception | Extraction of material knowledge from repos and hosts |
| Knowledge base | Indexed material used by read-only chat search |
| Pipeline | Agent execution record for one spec and worktree |

Product terms follow the [docs unification spec](docs/specs/2026-11-20-docs-unification-spec.md).

## Architecture

| Layer | Implementation |
| --- | --- |
| Binary | Go, `CGO_ENABLED=0` |
| HTTP | Fiber v2, REST and SSE |
| UI | Vue 3, Vite, Pinia, Tailwind CSS, daisyUI, embedded with `go:embed` |
| Storage | SQLite through GORM and gormlite |
| Vectors | sqlite-vec plus a local hash embedder or configured embedding provider |
| Graph | projanvil/vectra |
| Git | go-git v5 |
| KB | kbcli engine v0.5.0 as an embedded Go library |
| LLM | OpenAI-compatible provider; rules provide a fallback when absent |
| Logs | Central log plus per-component rotating logs under `<dataDir>/logs/components/` |

The kbcli engine does not run as an external CLI. Chat can call one read-only `kbcli_search` tool. Sentia generates the final answer. Chat cannot edit indexes or delete material. Confirmed chat write tools can create Sentia features, defects, and workflow runs under RBAC. Index updates follow Sentia-managed resource changes.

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
internal/agent      Agent runner
internal/agenttools Chat tools
internal/chatbot    RAG chat
internal/graph      Material graph
internal/kb         KB service, scheduler, observer, and indexing policy
internal/kbengine   kbcli engine host
internal/knotapi    API management backend
internal/logx       Central and component logging
internal/model      GORM models
internal/perception Repository and design perception
internal/scvrun     SCV execution
internal/server     HTTP routes and embedded SPA
internal/store      Storage, RBAC, audit, and vector records
internal/workflow   B1-B8 workflow engine
web/                Vue 3 SPA
docs/product/       Public product documentation
```

## License

Sentia is licensed under the [MIT License](LICENSE).

Copyright (c) 2026 ProjAnvil.

Third-party components remain under their own licenses. See [NOTICE](NOTICE) and [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
