# Sentia Feature Map

This document groups Sentia features by the jobs users perform. It lists current limitations with each group. Use it to find the capability that matches a task. For the product model, read the [Overview](overview.md). To run the product, read the [Quick Start](quick-start.md).

## Manage development material

| Job | Features | Notes |
| --- | --- | --- |
| Track projects and features | Projects with owning groups and cycles; feature lifecycle state machine | States move forward only. Illegal transitions are rejected and audited. |
| Connect code | Git repositories and local paths; HEAD detection; incremental perception | Repo tokens are stored encrypted. |
| Document interfaces | HTTP and RPC APIs; groups; markdown docs; nested parameter schema; examples; OpenAPI 3.x import and export | Import and export round-trip without loss. |
| Track schemas | Database, enum, and cache designs; read-only DDL snapshots for SQLite, MySQL, PostgreSQL; manual Redis key design; version chains with three states and human confirmation | DSNs are stored encrypted. AI creates draft versions only; a person confirms. |
| Manage tests | Test case CRUD; links to requirement entries; execution results | Results feed acceptance. |
| Reuse prompts | Versioned generation templates with an SDD structure | Built-in defaults are available. |
| Plan cycles | Sprints attached to features | Minimal cycle management. |
| Record releases | Release records with linked features, test results, code diff, and webhook delivery status | Operations confirms the release document. |
| Check hosts | Environment probes for uv, python3, and Java; startup, daily, and manual runs | Probes can be disabled. |
| Control access | Role-by-action RBAC; six built-in groups; project roles | See [Security and Limits](security-and-limits.md). |

## Move work from PRD to release

| Job | Features | Notes |
| --- | --- | --- |
| Start from a PRD | Upload PDF, TXT, or MD, or fetch a URL; parse into business requirements | One-click start parses the PRD, creates a feature, and runs B1. |
| Attach services | Recommend services for each requirement | Developers can change or reject recommendations. |
| Explore context | Build an exploration report from repos, APIs, schemas, and environment probes | Conclusions carry references. |
| Write a spec | Generate spec drafts with user stories, functional requirements, and acceptance scenarios | Architects review at a human gate. |
| Plan work | Generate a plan with tasks, dependencies, and tracing to user stories | Developers can edit the plan. |
| Generate cases | Generate test cases with Given/When/Then acceptance scenarios | Cases attach to requirements. |
| Accept work | Build a requirement-by-result matrix; highlight uncovered items | Product confirms at a human gate. |
| Publish | Generate release notes and a release document; archive and trigger a CI webhook | Operations confirms at a human gate. |

The B1-B8 workflow implements this group. Human gates sit at each step. Each step writes its output as material.

## Understand and query material

| Job | Features | Notes |
| --- | --- | --- |
| Perceive a repository | Build a file index, KB documents, and vector entries from a repo | Updates follow HEAD changes. |
| Draft design material | Produce AI drafts of design material from perceived material | Drafts are generated output. |
| Check impact | Material graph impact analysis across features, cases, APIs, and releases | The graph traverses in both directions. |
| Ask questions | Full-material chat with clickable citations | SSE streaming; answer view follows the active group. |
| Supervise AI outputs | Dashboard inbox aggregates workflow gates, code delivery reviews, pending design versions, and defect drafts | Each row is filtered by the same permission its decision endpoint enforces. |
| Follow a workflow | Initiators, gate approvers, and node assignees add followers; followers see changes and comment on node details | Followers cannot rerun, pause, approve, or reject. |
| Search knowledge bases | Read-only `kbcli_search` returns reranked evidence from indexed knowledge bases | Sentia reads the evidence and writes the final answer. |

## Run agent tasks

| Job | Features | Notes |
| --- | --- | --- |
| Dispatch isolated work | Send a frozen spec to an isolated git worktree branch | Branch pattern: `sentia/feature-*`. |
| Execute coding tasks | A separate `sentia agent` runner claims tasks and runs the coding executor | `woca/engine v0.4.6` is the default; `claude` is the fallback and needs the Claude Code CLI on the host. |
| Review results | Pipeline view with logs, diff, and test report; approve or reject | Approval advances state. Rejection keeps a record for a rerun. |
| Report defects during coding | `sentia_report_defect` host tool writes an open defect with source `agent` | Idempotent per pipeline run and title. |
| Draft review findings | Read-only review mode plus `sentia_draft_defect`; a human confirms each draft | A draft is a topic with an evidence array. Evidence cards deep-link into the code browser. |
| Choose an executor | System default `agent.executor` with a project override | System and project administrators change it in Settings. |
| Govern execution | Execution governance for agent runs, perception runs, and tool commands; per-user chat tool policies | Policies, grants, and runs are auditable. |
| Serve MCP | Embedded `/mcp` StreamableHTTP server with token auth | Each tool call writes an `mcp.tool` audit entry. |

## Current limitations

| Area | Limitation |
| --- | --- |
| Project scope | Project switching is view filtering. It is not a security boundary. |
| Credentials | Member credentials may be stored in plaintext in the database. |
| Agent runtime | The `claude` fallback executor needs the Claude Code CLI on the host. The default `woca` engine is embedded. |
| Knowledge bases | kbcli engine v0.8.0 is embedded as a Go library. There is no external CLI. Model downloads are disabled for the engine. |
| Visibility | No project-level permission isolation for knowledge-base search. |
| Chat | `kbcli_search` is read-only. After user confirmation, chat can create Sentia features, defects, and workflow runs under RBAC. Chat has no delete tool. |
| Automatic review | The org-wide switch records a request at the approval gate. Phase 0 does not dispatch review runs. |
| Out of scope | Multi-tenancy, OIDC, chatbot deletion, direct kbcli index management, natural-language query, and a Jira replacement are not in this version. |

## Related documents

- [Overview](overview.md)
- [Quick Start](quick-start.md)
- [Security and Limits](security-and-limits.md)
