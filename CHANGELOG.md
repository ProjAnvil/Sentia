# Changelog

Release sections are written in English.

## Unreleased

## v0.2.3 - 2027-01-02

### Changed

- Upgrade `github.com/projanvil/woca/engine` to v0.5.7. `v0.5.6` adds the workflows authoring skill, its assembly gate and the `WorkflowRun` shell class; `v0.5.7` fixes static extras being dropped on a tool refresh and makes dependent assemblies follow settings rebuilds. `github.com/projanvil/langchain-golang` stays at v0.21.0.
- Refresh pinned dependency assertions, third-party notices, and product documentation to match the upgraded coding executor.
- Apply the 12-column grid and UIUX layout rules across web views.
- The engine's new tool and skill gate on `workflows.enabled`, which defaults to off; its public integration surface is unchanged. No host-side adaptation was needed.

### Validation

- `go build ./...`, `go vet ./...`, `go test ./... -count=1` pass.
- `go mod tidy -diff` is clean.

## v0.2.2 - 2027-01-01

### Changed

- Upgrade `github.com/projanvil/woca/engine` to v0.5.5 and `github.com/projanvil/langchain-golang` to v0.21.0, which the engine requires.
- Refresh pinned dependency assertions, third-party notices, and product documentation to match the upgraded coding executor.
- The engine's new interactive-app and workflow planes are gated by settings that default to off; its public integration surface is unchanged. No host-side adaptation was needed.

### Validation

- `go build ./...`, `go vet ./...`, `go test ./... -count=1` pass.
- `go mod tidy` produces no further changes.

## v0.2.1 - 2026-12-27

### Changed

- Upgrade `github.com/projanvil/woca/engine` to v0.5.0 and `github.com/projanvil/langchain-golang` to v0.20.0, which the engine requires.
- Refresh pinned dependency assertions, third-party notices, and product documentation to match the upgraded coding executor.
- `woca/engine v0.5.0` accepts `anthropic` or `openai` as the provider. Vendor gateways use a standard provider plus a base URL.

## v0.2.0 - 2026-12-22

### Added

- Design versioning: three statuses (`draft`, `in_review`, `confirmed`), version chains in `app_design_versions`, human-triggered confirmation, and AI-created draft versions. New MCP tools `sentia_design_list_versions` and `sentia_design_create_version`.
- Human supervision inbox: `GET /api/supervision/pending` aggregates workflow gates, code delivery reviews, pending design versions, and defect drafts. Each row uses the same permission as its decision endpoint. Dashboard card links to each queue.
- Workflow followers: participants add and remove followers. Followers read workflow changes and node state, and they can comment on nodes with details. They cannot rerun nodes or perform flow operations.
- New view `watched-workflows`, watch and comment endpoints, and an e2e spec `web/e2e/workflow-followers.spec.ts`.
- `Server` background-job tracking (`goBackground` / `WaitBackground`) with a regression test.

### Changed

- Upgrade `github.com/projanvil/woca/engine` to v0.4.6 and `github.com/projanvil/langchain-golang` to v0.19.0.
- Natural-key indexes on the three design tables are now plain indexes. Duplicate detection for manual creation is query-based.
- `/api/gates/pending` now checks `gate:confirm` in addition to the gate role.
- `sentia_design_list_versions` now scopes rows by the same project/action rule as the design confirm endpoint. `sentia_design_create_version` also requires project membership.
- Creating a new design version now requires a confirmed version, as the versioning spec requires.

### Fixed

- Race where a fire-and-forget repo-sensing goroutine wrote to `DataDir` after `t.TempDir()` removed it.
- Race where `WatchedWorkflows.vue` did not select the first run after `useAsyncPage` dropped an older response.
- `PipelineDetail.vue` breadcrumb pointed to `/pipelines`, which redirects to `/system-requirements`.
- Watcher comment endpoints returned a typed error but still stored the comment and audit row on closed or missing nodes.
- Retired v0.1.1 designs (`rejected`/`deprecated`) were promoted to confirmed/current during version backfill. They now stay retired, non-current, and outside the supervision inbox.
- CI git fixture now pins the base branch to `main`, so `TestGitShowAndLiveNumstat` passes on runners whose `init.defaultBranch` is `master`.

### Upgrade notes

`store.Open` drops legacy UNIQUE indexes on `app_design_enums`, `app_design_tables`, and `app_design_redis_keys`, then rebuilds them as plain indexes. `EnsureDesignVersions()` backfills version rows. Three tables are added: `app_design_versions`, `app_flow_run_watchers`, `app_flow_node_comments`. Back up the SQLite database before upgrading.

## v0.1.1 - 2026-12-17

- Migrate workflow orchestration to `langchain-golang/langgraph` and harden authorization with JWT, a live-token registry, permission snapshots, and declarative `/api` middleware.
- Add conformance specs, auth coverage gate, CI workflow, JWT e2e tests, and release hygiene updates.
- Upgrade `woca/engine` to v0.4.4 and `langchain-golang` to v0.17.0.

## v0.1.0 - 2026-12-11

First public release.
