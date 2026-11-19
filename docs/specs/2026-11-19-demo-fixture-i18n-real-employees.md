# Demo Fixture i18n + Real-Person Employees (2026-11-19)

## 0. Ruling

Two user rulings drive this batch:

1. **i18n seed data** — `sentia demo` defaults to an ALL-English world; `sentia demo
   --lang zhcn` seeds an all-Chinese world. No mixed content: every user-visible seeded
   string (project, sprints, users, repos, KB docs, APIs, designs, features/PRDs/specs/
   plans/cases, defects, releases, knowledge titles, chat history, gate comments) comes
   from the selected language bundle.
2. **Real employees** — demo accounts carry hardcoded real-person names, not role
   titles and not random generation. The zh and en worlds each have a fixed roster,
   mirrored account-for-account.

## 1. Language bundles

New files in `internal/demo`:

- `lang.go` — `Lang` (`en` default | `zhcn`), `ParseLang`, all seed-shape types
  (`userSeed`, `apiSeed`, `volFeatureSeed`, …), the `seedContent` struct, `bundleFor`.
- `lang_zhcn.go` — the Chinese bundle: content moved verbatim from the pre-i18n
  fixture, with the roster swapped to real names.
- `lang_en.go` — the English bundle: full translation, row-for-row identical shape.

Structural fields (emails, repo keys, HTTP methods/paths, JSON schemas, statuses,
severities, dates, run shapes) are language-neutral and MUST match across bundles.
`TestSeedLanguageParity` (demo_i18n_test.go) guards this: it seeds both worlds and
compares row counts across 16 tables. `TestSeedEnglishWorld` pins the English default
(English project name, roster names, zero Han characters in features/defects).

### Anchor refactor (title-free)

Volume-pass rows used to anchor to the two original features and to shards by TITLE
lookup. Titles are now language-dependent, so anchors are key-based:

- `featMain`/`featShowcase` constants (+ volFeatures index) replace title strings;
  `Seed` passes both feature IDs into `seedVolume`.
- `seedVolumePipelines` resolves shards by `(feature_id, sort_order = ShardIdx+1)`.
- Defect reporters/comment authors are account EMAILS; display names resolve through
  the bundle roster at seed time.
- `projectIDOf` (project-name lookup) is gone — the project ID is passed down.
- The db-design MERGE decodes into `map[string]any` so unknown sibling JSON keys
  (e.g. `unique`) survive the round-trip; the extension suffix string is bundled.

## 2. Employee roster

| account | zh name | en name | group |
|---|---|---|---|
| pm@jiade.demo | 林晓岚 | Emily Carter | product |
| dev@jiade.demo | 周明远 | Daniel Reyes | development |
| qa@jiade.demo | 吴倩文 | Grace Kim | testing |
| ops@jiade.demo | 郑凯 | Marcus Bell | operations |
| arch@jiade.demo | 沈立群 | Victor Hayes | architect |
| padmin@jiade.demo | 方雨桐 | Nora Sullivan | project_admin |
| dev2@jiade.demo | 王浩然 | Ethan Walsh | development |
| qa2@jiade.demo | 陈思远 | Chloe Bennett | testing |

Emails/passwords/groups unchanged (all suites log in by email; RBAC contracts ride the
groups). The demo bootstrap admin display name localizes too (`demo.AdminName`):
系统管理员 / System Administrator.

## 3. Plumbing

- `cmd/sentia demo --lang en|zhcn` (default `en`); invalid values fail fast.
  `demo.Seed` takes the `Lang`; `usage` documents the flag.
- `make demo` / `make example` accept `LANG=zhcn` passthrough (default English).
- Test worlds pin the Chinese fixture (their assertions are Chinese):
  - `web/playwright.config.ts` webServer seeds `demo --lang zhcn`.
  - `tests/integration/gen_fixture.py` regenerates the IT snapshot with `--lang zhcn`.
  - `internal/demo` unit tests seed zhcn (`seedDemo`).
- e2e name assertions updated to the zh roster: helpers.ts (PM/DEV/QA/PADMIN/ARCH),
  workflows.spec (吴倩文/陈思远 picker + toast), implementation-defect.spec (周明远),
  defect.spec (吴倩文 history).
- IT fixture snapshot regenerated (zhcn world, new roster).

## 4. Verification

- `go test ./...` green; demo package adds the parity + English-world guards.
- `sentia demo` (en) and `--lang zhcn` seeded worlds inspected: rosters, project,
  feature titles, defect comments, KB README, enum names, test env (staging/预发) all
  localized; counts identical (16 features, 8 defects, 29 APIs, 10 redis keys).
- IT suite: full B1..B8 chain green in both a clean main worktree and this branch
  (28/30 without an LLM key — the 2 fails are the known degraded-env cases). NOTE: with
  the repo `.env` present (real LLM), the run stalls at the B3 generation call — a
  pre-existing environmental hang (same root cause as the 11-19 "IT 卡 B4" note), not
  introduced here.
- `make lint-error-codes`: pre-existing failures only (prddoc/store/web preview debt);
  no file in this batch's diff is flagged.

## 5. Deferred

- Serve-side default admin name stays 系统管理员 (product default, not demo).
- Seed log lines remain Chinese (developer-facing, internal/demo exempt from the
  English-comments gate).
- The B3/B4 real-LLM IT stall needs a separate look (LLM timeout/retry policy).
