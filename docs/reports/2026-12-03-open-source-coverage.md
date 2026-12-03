# Open-Source Coverage Report — 2026-12-03

Branch `main`, HEAD `2c37c4b`. Go coverage work only; no commits were made.

## Summary

Two gaps from the coverage audit were closed:

1. `cover-p0` printed aggregate numbers but never failed on a regression. It now
   enforces `COVER_P0_MIN`.
2. `internal/logx` had no enforced gate. A focused `cover-logx` target now
   measures and enforces it.

Tests were added for the `componentSink` unwritable-directory degradation,
multi-level `With`/`WithGroup`, `multiHandler` filter/error branches, and the
graph snapshot lifecycle (load, corrupt-snapshot rebuild, rebuild failure),
plus a store-backed build test.

## Measured statement coverage

| Target | Before | After | Enforced floor | Result |
| --- | --- | --- | --- | --- |
| `internal/logx` | 87.8% | **92.2%** | `COVER_LOGX_MIN = 90` | PASS |
| `internal/graph` | 0.0% (no tests) | **75.5%** | none (see Limitations) | n/a |
| P0 aggregate (`perception`, `gitutil`, `server`) | ~54.9% | **~54.9%** | `COVER_P0_MIN = 50` | PASS |

P0 aggregate and per-package figures are approximate: replicated runs of
`make cover-p0` produced 54.8–54.9% for the aggregate and 52.8–52.9% for
`internal/server`. The breakdown from one deduplicated profile:

| Package | Coverage |
| --- | --- |
| `internal/perception` | 91.7% |
| `internal/gitutil` | 85.0% |
| `internal/server` | ~52.9% |

The existing `COVER_KBCLI_MIN = 50` gate was left unchanged; the new floors do
not lower it.

## Gates

### `cover-p0`

`COVER_P0_MIN := 50` is a deliberate floor, not a target. The measured baseline
is approximately 54.9% (54.8–54.9% across runs); 50% leaves headroom for
timing-dependent coverage while still failing on a large regression. The recipe:

- runs `go test -count=1 ./internal/... -coverpkg=$(COVERPKG)`;
- deduplicates the merged profile in place (max hit count per block wins);
- prints the aggregate, the per-package breakdown, and a `PASS`/`FAIL` line;
- exits non-zero when the aggregate is below the floor.

### `cover-logx`

`COVER_LOGX_MIN := 90` sits just below the measured 92.2% so the gate catches a
meaningful regression without flapping. `internal/logx` is outside the P0
`-coverpkg` set, so this target is the only place its coverage is enforced.
The target writes `coverage-logx.out` and is listed in `.PHONY`.

Both targets are plain `make` recipes: no new dependencies, no wrappers. They
are fail-closed whenever invoked — each exits non-zero when its floor is not
met. There is no CI configuration in this repository that invokes them
automatically; enforcement currently depends on someone running the targets.

## Exact commands

```sh
# Enforced gates
make cover-p0
make cover-logx

# Required race verification
go test ./internal/logx ./internal/graph -race -count=1

# Error-code gate (also re-run after the edits)
make lint-error-codes
```

Observed output (abridged; P0 figures vary slightly by run, see above):

```
$ make cover-p0
total:  (statements)  54.8%
P0 aggregate: 54.8% (floor 50%)
PASS: P0 aggregate coverage 54.8% >= 50.0%

$ make cover-logx
ok  sentia/internal/logx  0.433s  coverage: 92.2% of statements
total:  (statements)  92.2%
logx: 92.2% (floor 90%)
PASS: logx coverage 92.2% >= 90.0%

$ go test ./internal/logx ./internal/graph -race -count=1
ok  sentia/internal/logx  1.649s
ok  sentia/internal/graph  11.633s

$ make lint-error-codes
lint-error-codes: PASS (4/4)
```

## Tests added

`internal/logx/component_test.go`:

- `TestComponentSinkUnwritableDirDegrades` — one stderr warning for a blocked
  component directory, failure cached per component, central JSON log still
  receives every record, and a later `Setup` clears the cache.
- `TestComponentLoggerMultiLevelWithAndGroup` — nested groups keep slog
  ordering; record attrs follow the deepest open group and the component tag
  stays at the root.
- `TestComponentHandlerEmptyOpsAreNoOps` — empty `WithAttrs`/`WithGroup`
  inputs do not grow the op list.

`internal/logx/logx_test.go`:

- `TestMultiHandlerEnabledAndHandle` — `Enabled` with no sinks, with all
  sinks filtered, and with one accepting sink; `Handle` skips filtered sinks
  and joins errors from failing ones.
- `TestMultiHandlerWithAttrsAndGroup` — derived handlers reach every sink.

`internal/graph/graph_test.go` (new):

- `TestNewLoadsSnapshotOnColdStart` — a valid snapshot is loaded instead of
  rebuilding an empty store.
- `TestReopenLoadsValidSnapshot` — `Reopen` loads a valid snapshot and skips
  the rebuild callback.
- `TestReopenRebuildsCorruptSnapshot` — a corrupt snapshot triggers a rebuild
  and the file is repaired.
- `TestRefreshRebuildFailureKeepsLiveGraph` — a failed rebuild keeps the live
  graph and writes no snapshot.
- `TestReopenRebuildFailureLeavesEmptyGraph` — `Reopen` with a failing rebuild
  leaves a valid, empty handle.
- `TestBuildFromStoreCreatesMaterialEdges` — real SQLite fixtures verify
  `BELONGS`, `HAS_REQ`, `ATTACH`, `COVERS`, bidirectional `Impact`, and that the
  snapshot written by `New` reloads.
- `TestRefreshDebouncedCoalescesBursts` — rapid refreshes collapse into one
  rebuild and `Close` cancels a pending timer.
- `TestKeyRoundTrip` — node key helpers, including the no-separator branch.

No tests were skipped, no assertions were weakened, and no new dependencies
were introduced. All new comments and assertion messages are in English.

## Limitations / follow-ups

- `internal/graph` has no enforced coverage gate; this change adds tests and
  raises it to 75.5%, but the audit only requested gates for P0 and logx.
- `graph.contains` (a narrow confirmed-redis-key plus API-note path) and the
  `MkdirAll` failure branch of `graph.saveLocked` remain uncovered. Both are
  small direct-unit-test candidates and are left for a follow-up rather than
  being unreachable in practice.
- P0 remains dominated by `internal/server` at approximately 52.9%; the 50%
  floor is intentionally conservative until that package's own coverage
  improves.
