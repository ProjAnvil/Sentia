# Sentia kbcli engine integration

Implementation plan for `docs/specs/2026-11-25-kbcli-dispatch-kb-qa-spec.md` (fourteenth draft).

Goal: batches S0-S5. Acceptance A1-A17. Red lines R1-R9.

Branch: `feat/kbcli-engine`.
Worktree: `/Users/yuhaochen/Documents/codebase/projanvil/Sentia-kbcli-engine`.
Baseline: `e832df6`; first commit `a21b24e` adds the approved spec and diagram.

Engine module: `github.com/ProjAnvil/kbcli/engine v0.5.0`.
Engine module Go version: `1.27.4`.
No `replace`. No copied engine code. No edits in kbcli or SCV.

## Rules

- Follow the approved spec. No redesign.
- Every task: RED test first, GREEN implementation second, commit after each task.
- Commit messages, code comments, and test assertion messages use English.
- Chinese only in i18n values and UI copy.
- Do not touch unrelated files in the main worktree: `go.mod`, `go.sum`, `.vscode/`, `.zcode/`, `node_modules/`, `sentia`, `.DS_Store`.
- Do not push, tag, open PR, or merge.
- Rebuild is manual only.
- Strict policy only in `kbcli_search`.
- No database triggers, no SQLite update hooks, no GORM hooks.
- No global knowledge base list. No hard-coded `scv/analysis` outside discovery.
- Detail views use the right-side subpage convention, not a modal.
- i18n keys must match between `zh-CN.ts` and `en-US.ts`.

## Decision gates

Stop once before S2 and S3 tasks. Ask the owner these §20 items in one message:

1. Index file location. Spec current answer: inside the knowledge base directory (`.kbvec`).
2. Cross-KB result shape. Spec current answer: one global ranked list, not grouped by KB.
3. Stale material behavior. Spec current answer: search continues and marks the index build time.

No other design question is open. If an engine contract gap appears, stop and report.

## Batches

| Batch | Plan | Scope |
|---|---|---|
| S0 | [s0.md](s0.md) | Dependency, engine assembly, tables, error codes, roles |
| S1 | [s1.md](s1.md) | Transaction observer, outbox, materialization, guards |
| S2 | [s2.md](s2.md) | Project KB bases, SCV discovery, scheduler, status, rebuild |
| S3 | [s3.md](s3.md) | `kbcli_search`, file tools, prompt, ledger, evidence events |
| S4 | [s4.md](s4.md) | KB pages, settings page, repos tab, chat UI, e2e LLM stub |
| S5 | [s5.md](s5.md) | Acceptance A1-A17, gates, code review |

## Final gates

Run all in the worktree:

```bash
make test
make build-windows
make lint-error-codes
cd web && npm run typecheck
cd web && npm run test:unit
cd web && npm run test:e2e
go test ./internal/kbengine -run StrictMatrix -count=1
```

`go.mod` must contain no `replace` for kbcli.
`git status` in the main worktree must still show only the unrelated pre-existing changes.
