// repos_updated_at_utc_test.go: C1 (final fix wave) — the single-column repo write
// paths (UpdateRepoHead at scan-terminal, UpdateRepoLocalPath at clone completion)
// count as recency activity and must stamp updated_at as UTC. GORM's auto-touch
// appends time.Now() in the process LOCAL zone; the ncruces driver serializes
// time.Time as RFC3339 text preserving that offset, and the paginated /repos list
// orders by updated_at as STRINGS — a +08:00 row next to Z rows mis-sorts by 8h.
// The deterministic pin: force a non-UTC local zone, call the write path, read the
// RAW stored text back, and require a UTC suffix (Z or +00:00).
package store

import (
	"strings"
	"testing"
	"time"
	// Embed the tz database into the test binary: TZ=Asia/Shanghai (and
	// time.LoadLocation below) must resolve on every host OS, including ones
	// without a system zoneinfo (Windows CI runs the build gate only, but the
	// pin should not depend on host tzdata either way).
	_ "time/tzdata"

	"sentia/internal/model"
)

// forceLocalShanghai pins the process local zone to Asia/Shanghai (+08:00) for
// the test's duration. t.Setenv alone is not sufficient: time.Local is resolved
// lazily ONCE per process, and an earlier test may already have triggered that
// resolution — so time.Local is assigned directly and restored on cleanup. The
// store package runs no parallel tests, so the global swap is race-free here.
func forceLocalShanghai(t *testing.T) {
	t.Helper()
	t.Setenv("TZ", "Asia/Shanghai")
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatalf("load Asia/Shanghai: %v", err)
	}
	prev := time.Local
	time.Local = loc
	t.Cleanup(func() { time.Local = prev })
}

// rawRepoUpdatedAt reads the stored updated_at TEXT verbatim — no driver parsing,
// exactly the bytes SQLite's ORDER BY updated_at compares.
func rawRepoUpdatedAt(t *testing.T, s *Store, id int64) string {
	t.Helper()
	var raw string
	if err := s.db.Raw(`SELECT updated_at FROM app_material_repos WHERE id = ?`, id).Scan(&raw).Error; err != nil {
		t.Fatalf("read raw updated_at: %v", err)
	}
	return raw
}

// assertStoredUTC fails unless raw is an RFC3339 text stamped in UTC (Z or
// +00:00 suffix) — the only shape that sorts correctly beside the rows written
// by CreateRepo/UpdateRepo (store.Now = time.Now().UTC()).
func assertStoredUTC(t *testing.T, what, raw string) {
	t.Helper()
	if !strings.HasSuffix(raw, "Z") && !strings.HasSuffix(raw, "+00:00") {
		t.Errorf("%s stored %q: want a UTC suffix (Z or +00:00); a local-offset stamp mis-sorts under the /repos updated_at DESC string ordering", what, raw)
	}
	if _, err := time.Parse(time.RFC3339Nano, raw); err != nil {
		t.Errorf("%s stored %q: not RFC3339 text: %v", what, raw, err)
	}
}

// TestUpdateRepoHeadLocalPathStampUTC: both single-column write paths must leave
// a UTC updated_at AND advance it (recency activity, house UpdateRepo/TransitionDefect
// precedent). Pre-fix this fails on any non-UTC host zone: GORM auto-touch stamps
// time.Now() with the local offset (e.g. +08:00 on the forced Asia/Shanghai host).
func TestUpdateRepoHeadLocalPathStampUTC(t *testing.T) {
	forceLocalShanghai(t)
	if _, offset := time.Now().Zone(); offset != 8*3600 {
		t.Fatalf("local zone sanity: offset=%d, want +8h", offset)
	}

	s := openMaterialStore(t)
	r := &model.Repo{Name: "utc-pin"}
	if err := s.CreateRepo(r, ""); err != nil {
		t.Fatal(err)
	}
	createStamp := mustParseStamp(t, "CreateRepo", rawRepoUpdatedAt(t, s, r.ID))

	// Scan-terminal (UpdateRepoHead): value written, stamp stays UTC and advances.
	time.Sleep(2 * time.Millisecond) // guarantee a visible tick between stamps
	if err := s.UpdateRepoHead(r.ID, "deadbeef"); err != nil {
		t.Fatalf("UpdateRepoHead: %v", err)
	}
	headStamp := mustParseStamp(t, "UpdateRepoHead", rawRepoUpdatedAt(t, s, r.ID))
	assertStoredUTC(t, "UpdateRepoHead updated_at", rawRepoUpdatedAt(t, s, r.ID))
	got, err := s.GetRepo(r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.LastHead != "deadbeef" {
		t.Errorf("last_head = %q, want deadbeef", got.LastHead)
	}

	// Clone completion (UpdateRepoLocalPath): same contract.
	time.Sleep(2 * time.Millisecond)
	if err := s.UpdateRepoLocalPath(r.ID, "/srv/utc-pin"); err != nil {
		t.Fatalf("UpdateRepoLocalPath: %v", err)
	}
	pathStamp := mustParseStamp(t, "UpdateRepoLocalPath", rawRepoUpdatedAt(t, s, r.ID))
	assertStoredUTC(t, "UpdateRepoLocalPath updated_at", rawRepoUpdatedAt(t, s, r.ID))
	got, err = s.GetRepo(r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.LocalPath != "/srv/utc-pin" {
		t.Errorf("local_path = %q, want /srv/utc-pin", got.LocalPath)
	}

	// Recency activity counts (controller ruling): each write advances the stored
	// stamp — the fixed updated_at DESC ordering moves the row to the top of /repos.
	if !headStamp.After(createStamp) {
		t.Errorf("UpdateRepoHead did not advance updated_at: before=%s after=%s", createStamp, headStamp)
	}
	if !pathStamp.After(headStamp) {
		t.Errorf("UpdateRepoLocalPath did not advance updated_at: before=%s after=%s", headStamp, pathStamp)
	}
}

// mustParseStamp asserts the raw text parses as UTC RFC3339 and returns it as a
// comparable time (assertStoredUTC keeps the suffix-specific failure message).
func mustParseStamp(t *testing.T, what, raw string) time.Time {
	t.Helper()
	assertStoredUTC(t, what, raw)
	ts, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		t.Fatalf("%s stored %q: %v", what, raw, err)
	}
	return ts.UTC()
}
