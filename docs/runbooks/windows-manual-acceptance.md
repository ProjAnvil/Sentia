# Windows Manual Acceptance Checklist

Spec D8⑥ (design-auto-perception): e2e runs on macOS; this checklist is the
Windows-side acceptance pass for the features that carry platform-specific
behavior (junction links, cross-volume moves, `\\?\` long paths are known
limits, see D8④). Run it on a plain user account — no Developer Mode and no
elevated prompt — unless a step says otherwise.

## Setup

```powershell
# Build (PowerShell, from the repo root; CGO is not needed)
$env:CGO_ENABLED = "0"
go build -o bin\sentia.exe .\cmd\sentia

# Serve against an explicit data dir (Windows path style; default without
# --data is %USERPROFILE%\.sentia)
.\bin\sentia.exe serve --addr :8321 --data C:\sentia\accept\data
```

Log in at `http://localhost:8321` (default admin `admin@sentia.local` /
`SENTIA_ADMIN_PASSWORD`), then walk the sections below in order — later steps
reuse the repos registered earlier.

## 1. Registration = synchronous clone (D6)

- [ ] Register a repo with a small **remote URL** (e.g. a GitHub https URL).
      The form must stay busy until the clone finishes, then the repo appears
      and `C:\sentia\accept\data\repos\<id>` holds a working copy.
- [ ] Register a repo pointing at an **unreachable URL** (e.g.
      `http://127.0.0.1:1/nope.git`). Expect a registration error mentioning
      the clone timeout (`REPO_CLONE_TIMEOUT`, default 300 s — use
      `repo.cloneTimeoutSeconds` to shorten the wait) and **no repo row left
      behind** and **no leftover `repos\<id>` directory**.
- [ ] Register a repo whose clone needs more than the budget (large repo,
      short `repo.cloneTimeoutSeconds`): same timeout error, same cleanup.

## 2. Local repo = directory junction (D6/D8②)

- [ ] Register a repo whose URL is an **existing local directory** (e.g.
      `C:\work\some-service`). Registration must succeed instantly (no clone).
- [ ] `C:\sentia\accept\data\repos\<id>` is a junction pointing at that
      directory (`Get-Item C:\sentia\accept\data\repos\<id>` shows
      `LinkType : Junction`) — created **without admin rights**.
- [ ] The junction target tree is readable through the app: open the repo's
      file browser; files list, and a repo scan (Repos → 感知/scan) indexes
      the real files under the link.
- [ ] Re-registering the same local path is idempotent (existing junction to
      the same target is kept, not replaced).

## 3. Storage DataDir migration (D7)

Settings → General → Data directory card. With `--data` set, the card is
read-only (locked note) — restart once without `--data` (or accept the lock
read-only check) to exercise the writable card.

- [ ] **Same volume**: enter a new absolute path on the same drive (e.g.
      `C:\sentia\accept\data2`). The wizard prechecks (parent exists/writable,
      free space, target not non-empty), then the card shows live progress
      (moved/total items, bytes) and ends in done. `repos\`, `scv\` and
      `materials.vg` now live under the new root; the old root no longer holds
      them. A repo scan still works (reads resolve under the new root).
- [ ] **Cross volume**: repeat targeting another drive (e.g. `D:\sentia\data`).
      The copy path takes minutes — progress must keep updating; on completion
      everything resolves under `D:\...` and scans still work.
- [ ] **Failure path**: precheck a non-empty target directory (e.g. point at
      `C:\Windows\Temp` content dir) — rejected up front with a readable
      reason; nothing moved.

## 4. Model download progress (D9)

- [ ] Settings → General → embedding: switch provider to `rembed` and pick a
      model ref (e.g. `intfloat/multilingual-e5-small`). The card shows a
      progress bar (downloaded bytes; percent when the hub reports a total),
      `role=status`, and swaps the embedder in only when the download
      finishes. First run downloads ~470 MB — watch bytes grow on Windows
      (`REMBED_CACHE` under `%LOCALAPPDATA%` by default).
- [ ] Failure: break network mid-download → failed state with a reason and a
      retry button that works after connectivity returns.

## 5. Sense loop (D9 + final review C1)

- [ ] Settings → General → periodic perception: with
      `repo.senseIntervalMinutes` = `1`, commit a change to a scanned repo and
      push; within ~1–2 minutes the repo's HEAD analysis advances without any
      manual scan (check the repo's scan timestamp or new knowledge entries).
      Set `0` and confirm no unattended scans happen over the next few
      minutes. Fresh instances default to `10` (migrated pre-branch
      always-on-10m behavior).
- [ ] One scanner only: with the interval enabled, watch the log — a repo is
      sensed once per round, never twice concurrently (the pre-branch
      scheduler arm in main.go was removed; only the settings-driven loop
      remains).

## 6. Batch perceive happy path (P0)

- [ ] On Enum Designs (and once on Redis Keys), toolbar → AI 探查 → 全部仓库
      (or a single repo). The status strip shows per-repo badges and total
      progress while the page stays operable.
- [ ] On completion the summary strip appears with a draft count; 仅看草稿
      filters; 全部确认 opens the confirm dialog and confirms exactly the
      batch's drafts; the graph shows the new DEFINES edges afterwards.
- [ ] Remount the page (F5) while a batch is running: the strip is adopted
      from the per-user localStorage key and polling resumes.

## Sign-off

Record Windows version, whether the account is a standard user, drive layout
for the cross-volume step, and any deviation from the expected behavior
above.
