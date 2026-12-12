# Sentia Product Overview

Sentia is an open-source platform for perceiving and delivering development materials. This document states the product value, the audience, the core workflow, the architecture shape, and the current maturity. Read it before the [Quick Start](quick-start.md) or the [Feature Map](feature-map.md).

## Product value

Teams keep requirements, code, APIs, schemas, tests, and release records in separate tools. Sentia connects these materials in one self-hosted application. It turns a PRD into tracked work. Each workflow step writes its output as material that later steps can use. Teams use Sentia to see progress without chasing people, to check change impact before editing, and to answer questions from their own material.

## Audience

- Developers: inspect repos, APIs, schemas, and specs; run agent tasks.
- Tech leads: see feature state, gate results, and cross-service impact.
- Product managers: upload a PRD and follow requirements through acceptance.
- OSS evaluators: run one binary and inspect the full loop locally.

## Core workflow

Sentia follows one loop:

`PRD upload -> business requirements -> system requirements and spec -> plan -> test cases -> acceptance -> release`

The B1-B8 workflow implements this loop. Each step stores its output as material. Human gates control promotion between steps. A gate approves a step or rejects it to an earlier step with a required comment. Rejected runs keep their snapshots. Steps can be rerun, paused, or branched for parallel comparison.

Product managers confirm requirements and acceptance. Developers attach services and confirm spec and plan. Architects review spec and plan. Testers confirm cases and run acceptance. Operations confirms the release document.

## Architecture summary

- One Go binary. No CGO. A Vue 3 SPA is embedded in the binary.
- SQLite stores material. sqlite-vec stores vector indexes. No separate vector service.
- The binary serves the web UI, the REST API, and SSE on one port.
- The kbcli engine v0.8.0 is embedded as a Go library. There is no external kbcli CLI. Chat uses one read-only `kbcli_search` tool. Sentia reads the evidence and generates the final answer.
- The agent runner is a separate `sentia agent` process. The default coding executor is the embedded `woca/engine v0.4.1`. The `claude` fallback needs the Claude Code CLI on the host. The CLI is not bundled.
- A data directory holds the database and files. The binary defaults to `~/.sentia`. The Makefile uses `./data`.

## Maturity note

Sentia is early-stage software. Evaluate it with local or disposable data first.

- Project switching filters the view. It is not a security boundary.
- Member credentials may be stored in plaintext in the database. Change all default passwords.
- The `claude` fallback executor depends on an external Claude Code CLI.
- The Rembed embedding model may download weights on first use. The kbcli engine does not download models.
- Project-level permission isolation is not implemented for knowledge-base search.

See [Security and Limits](security-and-limits.md) for the full list, and the [Feature Map](feature-map.md) for current limitations.

## Related documents

- [Quick Start](quick-start.md)
- [Feature Map](feature-map.md)
- [Security and Limits](security-and-limits.md)
