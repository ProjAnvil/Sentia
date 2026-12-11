# Sentia Security and Limits

This document states the current security posture and limits of Sentia. Read it before you add real data or shared accounts to an instance. It describes current behavior, not a target state. For setup steps, see the [Quick Start](quick-start.md).

## Default passwords

The demo seed creates known accounts. The administrator is `admin@sentia.local` with password `sentia-admin`. Demo users are `pm@jiade.demo`, `dev@jiade.demo`, `dev2@jiade.demo`, `qa@jiade.demo`, `qa2@jiade.demo`, `ops@jiade.demo`, `arch@jiade.demo`, and `padmin@jiade.demo`, all with password `demo123`.

Change these passwords before any shared use. Leaving them in place gives anyone with network access the administrator and demo accounts.

## Member credentials

Member credentials can be stored in plaintext in the database. Do not treat the current member credential storage as production-ready. Do not reuse corporate or personal passwords there.

Repo tokens, database DSNs, and the LLM API key are encrypted at rest. That protection does not extend to member credentials.

## Project scope is not a security boundary

Selecting a project filters the view. It does not isolate data between projects. Do not rely on project switching to keep one team's material away from another team.

Knowledge-base search has no project-level permission isolation. Retrieval does not filter material per person inside a project.

## Agent runner and coding executors

The agent runner is a separate `sentia agent` process. The default `woca` engine is embedded and needs no external CLI. The `claude` fallback needs the Claude Code CLI installed on the host. Sentia does not bundle the CLI. Runner tasks fail when the selected executor is unavailable. Check executor settings before you enable agent execution.

## Rembed model download

The Rembed embedding model may download weights on first use when the local cache is empty. This download uses the network. Allow outbound access or pre-seed the model cache if the host blocks it.

The kbcli engine is different. Model downloads are disabled for the embedded kbcli engine. There is no external kbcli CLI to run downloads, and there is no frontend control for kbcli model download management.

## LLM data egress

Sentia sends prompts and material excerpts to the configured LLM endpoint. That data leaves the host when the endpoint is remote. Review the endpoint and model settings in the web Settings page before you use sensitive material. Outbound content can be masked; the knowledge-base search path applies `llm.mask` before calling a model. For strict local processing, configure a local endpoint.

## Knowledge-base limits

- kbcli engine v0.8.0 is embedded as a Go library. No external CLI is installed or required.
- Chat uses one read-only `kbcli_search` tool. Sentia reads the evidence and generates the final answer.
- Index updates follow Sentia-managed material changes. Full rebuilds are manual.
- There is no project-level permission isolation for knowledge-base retrieval.

## Chat write boundary

Chat manages Sentia material only. It does not manage kbcli indexes and has no delete tool. After user confirmation, write tools can create Sentia features, defects, and workflow runs. Each write passes `RunGuarded`, which checks RBAC, applies the write budget, and records an audit entry.

## Scope note

The items above are known gaps in this version. Multi-tenancy, OIDC, chatbot deletion, and direct index management are out of scope. See the [Feature Map](feature-map.md) for the full limitation list.

## Related documents

- [Overview](overview.md)
- [Quick Start](quick-start.md)
- [Feature Map](feature-map.md)
