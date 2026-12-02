# S5 gates report — kbcli engine integration

Branch: `feat/kbcli-engine` (worktree `/Users/yuhaochen/Documents/codebase/projanvil/Sentia-kbcli-engine`).
Baseline for S5: `fcb1987`. S5 commits: `5d2cfae`, `794de83`, `7dc7d56`, `5634a52`, `72c140c`, `3181502`, `4e055bb`, `ec46f72`, `e2ab2aa`, `f4bcb04`, `18b3dfc`.

Commands were run in the worktree. The frontend e2e run used a temporary symlink
`web/node_modules -> /Users/yuhaochen/Documents/codebase/projanvil/Sentia/web/node_modules`;
the symlink is removed before the final report and is not committed.

## Gate results

| Gate | Command | Result |
| --- | --- | --- |
| Build/vet/typecheck/error-code lint | `make test` | PASS |
| Windows cross-compile | `make build-windows` | PASS |
| Error-code lint | `make lint-error-codes` | PASS (4/4) |
| Frontend typecheck | `cd web && npm run typecheck` | PASS |
| Frontend unit tests | `cd web && npm run test:unit` | PASS — 98 files, 725 tests |
| Full e2e | `cd web && npm run test:e2e` | FAIL — 168 passed, 22 failed (all pre-existing, non-KB) |
| Strict matrix | `go test ./internal/kbengine -run StrictMatrix -count=1` | PASS |
| Dependency pin | `grep -n replace go.mod` | PASS — no output |
| Main worktree untouched | `git -C /Users/yuhaochen/Documents/codebase/projanvil/Sentia status --short` | PASS — only unrelated pre-existing changes (`go.mod`, `go.sum`, `.vscode/`, `.zcode/`, `docs/specs/.DS_Store`, `docs/specs/2026-11-25-kbcli-dispatch-kb-qa-spec.md`, `docs/specs/assets/`, `node_modules/`, `sentia`) |

`make test` output ended with `lint-error-codes: PASS (4/4)`; `make build-windows` emitted only
`CGO_ENABLED=0 GOOS=windows go build ./...` and exited 0.

## Acceptance-test commands

| Acceptance | Command | Result |
| --- | --- | --- |
| A1/A2 | `go test ./internal/chatbot -run TestA1RetryPolicyUsesSearchHistoryEvidenceAndCitation -count=1`; `npx playwright test chat-kb.spec.ts --grep 'A1 pronoun\|A2 workflow'` | PASS |
| A3/A14 | `go test ./internal/kb -run 'A3\|A14' -race -count=1`; `npx playwright test knowledge-base-kbcli.spec.ts --grep 'A3\|A14'` | PASS |
| A4/A6 | `go test ./internal/kb -run TestA4FeatureChangeOnlyRegeneratesItsFolder -count=1`; `npx playwright test chat-kb.spec.ts --grep 'A6 code'` | PASS |
| A5/A13 | `go test ./internal/server ./internal/kb -run 'A5\|A13' -count=1` | PASS |
| A7/A16 | `go test ./internal/server -run 'A7\|A16' -count=1`; `npx playwright test knowledge-base-kbcli.spec.ts --grep 'A7/A16 lead'` | PASS |
| A9/A11/A12/A15 | `go test ./internal/kb ./internal/server -run 'A9\|A11\|A12\|A15' -count=1`; `npx playwright test knowledge-base-kbcli.spec.ts --grep 'A12/A15'` | PASS |
| A10 | `go test ./internal/kb -run A10 -count=1` | PASS |
| A17 | `go test ./internal/kb -run A17 -count=1` | PASS |
| R1–R9 | `go test ./internal/kbengine -run 'R[1-9]' -count=1`; `go test ./internal/kbengine ./internal/kb ./internal/agenttools -count=1` | PASS |

## Full e2e failure analysis

The full run produced `22 failed / 168 passed`. Every failure is in a spec file
that this branch never touched; none is in `chat-kb.spec.ts`,
`knowledge-base-kbcli.spec.ts`, or `settings-kb-config.spec.ts`. The same 22
failures were reported after S4 (before S5 began), so they are pre-existing
baseline drift, not introduced by S5. No unrelated expectations were changed.

1. `e2e/confirm-dialog.spec.ts:26:3` — dangerous confirm dialog focus/Esc
2. `e2e/confirm-dialog.spec.ts:44:3` — dangerous confirm dialog cancel/confirm
3. `e2e/dashboard.spec.ts:5:3` — dashboard skeleton to data transition
4. `e2e/defect.spec.ts:136:3` — required feature inline validation
5. `e2e/feature-archive.spec.ts:55:3` — archive tab keyboard access
6. `e2e/feature-archive.spec.ts:78:3` — archive list cards/chips
7. `e2e/feature-archive.spec.ts:115:3` — archive detail read-only view
8. `e2e/feature-archive.spec.ts:162:3` — pending index badge
9. `e2e/feature-detail.spec.ts:21:3` — invalid id NotFoundState
10. `e2e/feature-detail.spec.ts:38:3` — breadcrumb navigation
11. `e2e/feature-detail.spec.ts:57:3` — dirty spec navigation guard
12. `e2e/implementation-defect.spec.ts:11:3` — implementation page dispatch dialog
13. `e2e/navigation.spec.ts:7:3` — sidebar group structure
14. `e2e/navigation.spec.ts:33:3` — main page navigation errors
15. `e2e/org-tree.spec.ts:102:3` — org tree multi-membership
16. `e2e/org-tree.spec.ts:153:3` — org tree drag attach and toast
17. `e2e/pipelines.spec.ts:19:3` — `/pipelines/new` route
18. `e2e/project-detail.spec.ts:9:3` — Jiade project detail render
19. `e2e/rbac.spec.ts:158:3` — QA feature-family write buttons
20. `e2e/repo-scan.spec.ts:112:3` — scan progress idle semantics
21. `e2e/sidebar.spec.ts:15:3` — sidebar collapse rail
22. `e2e/system-requirements.spec.ts:77:3` — FeatureDetail execution tab empty state

Representative failure kinds: timeouts waiting for page elements (`locator.click`,
`toBeVisible`), and a few assertion mismatches (`toHaveText`, `toEqual`,
`toHaveAttribute`). Because these are outside S5 scope and existed at the S4
baseline, they are recorded as unresolved blockers for A8 rather than silently
"fixed" by changing unrelated expectations.

## Gate verdict

All S5 acceptance and red-line tests pass, and all non-e2e gates pass. The
full-e2e gate is red because of 22 pre-existing non-KB failures. Completion is
therefore **with unresolved blockers**; A8 (existing gates green) is FAIL.

## Code review (S5.11)

No subagent/Agent tool was available in this session. The superpowers
`requesting-code-review` methodology was loaded and applied as a two-stage
local diff review of all commits on `feat/kbcli-engine`: spec conformance
against `s5.md`, then code quality (readability, DRY, YAGNI, naming, races).

- Spec conformance: PASS — S5.1–S5.9 each has a focused commit, RED evidence,
  verification and the named acceptance/red-line test.
- Code quality finding (Major, fixed): `TestR5ConcurrentUpdateRebuildAndSearch`
  read `redlineEngine.indexStart` without its mutex while `Index` cleared the
  field; `go test -race` reported a data race. Fixed with locked
  `started()`/`setChanged()` accessors in commit `18b3dfc`. Re-verified with
  `go test ./internal/kbengine -run 'R[1-9]' -race -count=1` (PASS) and
  `go test ./internal/kbengine -run StrictMatrix -count=1` (PASS).
- No Critical findings; no production behavior change was needed after review.
