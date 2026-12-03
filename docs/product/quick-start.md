# Sentia Quick Start

This document gets a local Sentia instance running with demo data, lists the supported build and serve commands, and states the cautions for shared use. Read the [Overview](overview.md) first for the product model.

## Prerequisites

- Go toolchain, for a source build.
- Node.js and npm, for the frontend build step that `make build` runs.
- A release binary, if you do not want to build from source. No Go or Node.js needed.
- Claude Code CLI, only for `sentia agent`. Sentia does not bundle it.

## Run the demo

```bash
make demo
```

The target seeds Jiade sample data, then starts the server in the foreground on port 8321. The seed uses English by default. `make LANG=zhcn demo` seeds Chinese text.

Open http://localhost:8321.

Default accounts:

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
| `padmin@jiade.demo` | `demo123` | Project administration |

Change these passwords before you expose the instance to other users.

## Build and serve

```bash
make build            # build the frontend and the binary into bin/sentia
./bin/sentia serve    # or: sentia serve, when the binary is on PATH
```

`make serve` starts the built binary with `--addr :8321 --data ./data`. It does not rebuild. `make start` builds, then starts the binary in the background and records the PID in `.sentia.pid`.

The binary reads the data directory from `--data <dir>` or `SENTIA_DATA`. The binary default is `~/.sentia` on Linux and macOS, and `%USERPROFILE%\.sentia` on Windows. The Makefile targets default to `./data`.

## Other commands

Makefile targets:

| Command | Purpose |
| --- | --- |
| `make demo` | Seed demo data and start in the foreground |
| `make start` | Build and start in the background |
| `make serve` | Start the built binary in the foreground, no rebuild |
| `make build` | Build the frontend and the single binary |
| `make test` | Build all packages, run vet and frontend typecheck, run the error-code gate |
| `make help` | List all targets |

CLI subcommands: `serve`, `demo`, `agent`, `worktrees`, `version`.

Run `sentia agent --data <same dir>` in a separate process to claim and run agent tasks. Point it at the same data directory as `sentia serve`.

## Production cautions

Do not treat a default instance as production-ready.

- Change the administrator and demo passwords.
- Member credentials can be stored in plaintext in the database. Do not reuse real credentials.
- Project switching filters the view. It does not isolate data between projects.
- Material and prompts sent to a remote LLM endpoint leave the host. Review endpoint settings and outbound masking first.
- The Rembed embedding model may download weights on first use. The kbcli engine has model downloads disabled.
- The agent runner needs Claude Code CLI installed on the host.

Read [Security and Limits](security-and-limits.md) for details.

## Related documents

- [Overview](overview.md)
- [Feature Map](feature-map.md)
- [Security and Limits](security-and-limits.md)
