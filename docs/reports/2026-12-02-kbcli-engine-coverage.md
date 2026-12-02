# KBcli engine coverage report

Branch: `feat/kbcli-engine` (worktree `/Users/yuhaochen/Documents/codebase/projanvil/Sentia-kbcli-engine`).
Date: 2026-12-02. Both commands were run in the worktree with a temporary
`web/node_modules -> /Users/yuhaochen/Documents/codebase/projanvil/Sentia/web/node_modules`
symlink, removed before the final report and never committed.

## Go: `make cover-kbcli`

The target runs `go test -count=1 -coverprofile=coverage-kbcli.out` over the
packages this branch directly changes, prints a per-package breakdown and a
total, and fails below a 50% total floor. `-count=1` is required so every test
binary rewrites the shared profile. `coverage-kbcli.out` is gitignored.

| Package | Statement coverage |
| --- | --- |
| `sentia/internal/kb` | 74.6% |
| `sentia/internal/kbengine` | 87.5% |
| `sentia/internal/agenttools` | 65.1% |
| `sentia/internal/store` | 62.2% |
| `sentia/internal/server` | 52.6% |
| `sentia/internal/chatbot` | 50.3% |
| `sentia/internal/sense` | 43.4% |
| `sentia/cmd/sentia` | 25.2% |
| **TOTAL** | **56.5–56.6%** |

The total varies by ~0.1% between runs (timing-dependent test branches); both
observed values are recorded. Gate: `PASS: KB integration coverage 56.5% >= 50.0%`
(also observed `56.6% >= 50.0%`).
A negative check (`make cover-kbcli COVER_KBCLI_MIN=99`) exits non-zero with
`FAIL: KB integration coverage ... < 99.0%`, confirming the floor is enforced.

The 50% floor is a deliberate floor, not a target. `cmd/sentia` (25.2%) and
`internal/sense` (43.4%) are pre-existing low-coverage packages inside the
changed set; a high global threshold would be unrealistic and would gate on
unrelated code. The threshold was validated against the measured ~56% baseline
and does not lower or bypass any existing gate.

## Web: `cd web && npm run test:unit:coverage`

Vitest + `@vitest/coverage-v8`. Configured thresholds in `web/vitest.config.ts`
are `lines: 70, functions: 70, branches: 70, statements: 70` and were **not
changed**. Result: 98 test files, 737 tests, all passing; all thresholds pass.

| Scope | % Stmts | % Branch | % Funcs | % Lines |
| --- | --- | --- | --- | --- |
| All files | 97.76 | 84.91 | 82.9 | 97.76 |
| `api/featureRecords.ts` | 100 | 100 | 100 | 100 |
| `ui/labels.ts` | 98.78 | 97.67 | 96.55 | 98.78 |
| `views/features` | 94.81 | 79.72 | 68.08 | 94.81 |
| `views/features/modals` | 99.71 | 87.96 | 70 | 99.71 |
| `views/features/tabs` | 100 | 86.19 | 93.75 | 100 |
| `views/settings/General.vue` | 97.36 | 84.11 | 92.59 | 97.36 |

Per-file details are in the raw `npm run test:unit:coverage` output; the run is
reproducible with the command above. No coverage threshold was lowered.
