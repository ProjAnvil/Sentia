# Sentia Quick Start

This document gets a local Sentia instance running with demo data. It also lists the supported build, serve, and daemon commands. Read the [Overview](overview.md) first for the product model.

## Prerequisites

- Go toolchain, for a source build.
- Node.js and npm, for the frontend build step that `make build` runs.
- A release binary, if you do not want to build from source. No Go or Node.js needed.
- Claude Code CLI, only when you select the `claude` executor. The default `woca` engine is embedded. Sentia does not bundle the CLI.

## Run the demo

```bash
make bank LANG=en   # omit LANG=en for the Chinese demo
```

`make bank` recreates the temporary banking demo in the OS temporary directory, then starts Web + Agent on 127.0.0.1:8321. It refuses to reset a directory that holds an existing instance, so stop the running demo first. Use `make demo DATA_DIR=./data-demo` for a persistent directory; `make demo` against a `DATA_DIR` that already holds `sentia.db` fails by design.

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

`make serve` starts the built binary with `--addr :8321 --data ./data`. It does not rebuild. `make start` builds, then starts the binary in the background through the CLI.

The binary reads its data directory from `--data <dir>` > `SENTIA_HOME` > legacy `SENTIA_DATA`, otherwise `.sentia` under the user home (`$HOME` on Linux and macOS, `%USERPROFILE%` on Windows). Ordinary Make targets use `DATA_DIR`, otherwise the environment overrides or `./data`.

To run the server as a background service, use the CLI daemon commands:

```bash
sentia start --addr :8321 --data ~/.sentia
sentia status
sentia restart
sentia stop
```

`start`, `stop`, `restart`, and `status` keep their control files in the default home. On Linux and macOS, this is `~/.sentia`:

- `sentia.pid`: managed server PID.
- `sentia.daemon.json`: address, data directory, executable, and start time.
- `sentia.start.lock`: short-lived start lock.
- `logs/sentia-daemon.log`: daemon stdout and stderr.

The application data directory remains controlled by `--data`. Daemon control files do not move when `--data` changes.

## Other commands

Makefile targets:

| Command | Purpose |
| --- | --- |
| `make demo` | Seed demo data and start in the foreground |
| `make start` | Build and start in the background |
| `make stop` | Stop the background server |
| `make restart` | Stop and start the background server |
| `make serve` | Start the built binary in the foreground, no rebuild |
| `make build` | Build the frontend and the single binary |
| `make test` | Build all packages, run vet and frontend typecheck, run the error-code gate |
| `make help` | List all targets |

CLI subcommands: `serve`, `demo`, `start`, `stop`, `restart`, `status`, `agent`, `worktrees`, `version`.

Run `sentia agent --data <same dir>` in a separate process to claim and run agent tasks. Point it at the same data directory as `sentia serve`.

## Production cautions

Do not treat a default instance as production-ready.

- Change the administrator and demo passwords.
- Member credentials can be stored in plaintext in the database. Do not reuse real credentials.
- Project switching filters the view. It does not isolate data between projects.
- Material and prompts sent to a remote LLM endpoint leave the host. Review endpoint settings and outbound masking first.
- The Rembed embedding model may download weights on first use. The kbcli engine has model downloads disabled.
- The `claude` fallback executor needs Claude Code CLI installed on the host.

Read [Security and Limits](security-and-limits.md) for details.

## Related documents

- [Overview](overview.md)
- [Feature Map](feature-map.md)
- [Security and Limits](security-and-limits.md)
