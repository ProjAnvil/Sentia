// defects_auto_test.go: store-layer tests for the P1 pipeline-failure auto-linkage (sidebar IA spec §11):
// UpsertAutoDefect's full rule matrix — create-new defaults, dedup per status, verified reopen,
// the wont_fix human-terminal exception, same-run replay idempotency, and the per-case discrimination
// of runtime cases (caseID=0, title-keyed) — asserted through both defects and defect_events rows.
package store

import (
	"testing"

	_ "github.com/ncruces/go-sqlite3/driver" // Register the sqlite3 driver
	_ "github.com/ncruces/go-sqlite3/embed"  // Embed the SQLite WASM binary
	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"sentia/internal/model"
)

// openDefectStore builds a temp DB with the defect tables plus the pipeline/feature/repo prerequisites
// (same hand-built pattern as openAgentStore: store.Open is unusable in the test binary, see its note).
func openDefectStore(t *testing.T) *Store {
	t.Helper()
	db, err := gorm.Open(gormlite.Open(t.TempDir()+"/defects.db"), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Project{}, &model.Feature{}, &model.Repo{}, &model.User{},
		&model.AgentPipeline{}, &model.AgentPipelineTask{}, &model.Defect{}, &model.DefectEvent{}, &model.KBChange{}); err != nil {
		t.Fatal(err)
	}
	return &Store{db: db}
}

// setDefectStatus force-sets a defect status directly (test harness for non-happy-path states).
func setDefectStatus(t *testing.T, s *Store, id int64, status string) {
	t.Helper()
	if err := s.db.Model(&model.Defect{}).Where("id = ?", id).Update("status", status).Error; err != nil {
		t.Fatal(err)
	}
}

// defectEventTuples returns (from, to, actor) per event, oldest first.
func defectEventTuples(t *testing.T, s *Store, defectID int64) [][3]string {
	t.Helper()
	evs, err := s.ListDefectEvents(defectID)
	if err != nil {
		t.Fatal(err)
	}
	out := make([][3]string, 0, len(evs))
	for _, e := range evs {
		out = append(out, [3]string{e.FromStatus, e.ToStatus, e.Actor})
	}
	return out
}

// firstDefect returns the only defect (tests keep exactly one row when using it).
func firstDefect(t *testing.T, s *Store) model.Defect {
	t.Helper()
	got, err := s.ListDefects("", "", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("defect count = %d, want 1", len(got))
	}
	return got[0]
}

// countDefects totals the defects table for idempotency assertions.
func countDefects(t *testing.T, s *Store) int64 {
	t.Helper()
	var n int64
	if err := s.db.Model(&model.Defect{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

// TestUpsertAutoDefectCreate: no prior defect -> one row with the full P1 default set
// (source=pipeline, severity=major, status=open, feature/repo projected from the pipeline row,
// created_by=system, dedup key columns persisted) plus exactly one creation event "" -> open by system.
func TestUpsertAutoDefectCreate(t *testing.T) {
	s := openDefectStore(t)
	p := mustPipeline(t, s, "testing")

	title := "[自动] 用例 TestReportParse 失败"
	if err := s.UpsertAutoDefect(p.ID, 0, title, "流水线 #1 测试阶段用例失败", "", "", ""); err != nil {
		t.Fatalf("UpsertAutoDefect: %v", err)
	}

	got, err := s.ListDefects("", "", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("should create 1 defect, got %d", len(got))
	}
	d := got[0]
	if d.Source != "pipeline" || d.Severity != "major" || d.Status != "open" {
		t.Fatalf("default fields source/severity/status = %s/%s/%s, want pipeline/major/open", d.Source, d.Severity, d.Status)
	}
	if d.FeatureID != p.FeatureID || d.RepoID != p.RepoID {
		t.Fatalf("feature/repo should come from the pipeline row, got %d/%d want %d/%d", d.FeatureID, d.RepoID, p.FeatureID, p.RepoID)
	}
	if d.PipelineRunID != p.ID || d.TestCaseID != 0 {
		t.Fatalf("dedup key columns pipeline_run_id/test_case_id = %d/%d, want %d/0", d.PipelineRunID, d.TestCaseID, p.ID)
	}
	if d.CreatedBy != "system" {
		t.Fatalf("created_by = %q, want system", d.CreatedBy)
	}
	if d.Title != title || d.Description != "流水线 #1 测试阶段用例失败" {
		t.Fatalf("title/description pass-through failed: %q / %q", d.Title, d.Description)
	}
	evs := defectEventTuples(t, s, d.ID)
	if len(evs) != 1 || evs[0] != [3]string{"", "open", "system"} {
		t.Fatalf("defect-created event should be 1 row (\"\" -> open, system), got %v", evs)
	}
}

// TestUpsertAutoDefectDedup: an existing defect in open/in_progress/fixed absorbs the repeated fail —
// no second row, no second event, status untouched.
func TestUpsertAutoDefectDedup(t *testing.T) {
	for _, status := range []string{"open", "in_progress", "fixed"} {
		t.Run(status, func(t *testing.T) {
			s := openDefectStore(t)
			p := mustPipeline(t, s, "testing")
			if err := s.UpsertAutoDefect(p.ID, 0, "[自动] 用例 TestA 失败", "d", "", "", ""); err != nil {
				t.Fatal(err)
			}
			d := firstDefect(t, s)
			setDefectStatus(t, s, d.ID, status)

			if err := s.UpsertAutoDefect(p.ID, 0, "[自动] 用例 TestA 失败", "d", "", "", ""); err != nil {
				t.Fatal(err)
			}
			if n := countDefects(t, s); n != 1 {
				t.Fatalf("dedup failed: defect count = %d, want 1", n)
			}
			if got := firstDefect(t, s).Status; got != status {
				t.Fatalf("status was changed: %q, want %q", got, status)
			}
			if evs := defectEventTuples(t, s, d.ID); len(evs) != 1 {
				t.Fatalf("should not add events, got %v", evs)
			}
		})
	}
}

// TestUpsertAutoDefectReopenVerified: verified ("thought fixed") + a new fail of the same case ->
// reopened to open with a verified -> open system event; the replay right after the reopen no-ops
// (status is open again), so exactly two events ever.
func TestUpsertAutoDefectReopenVerified(t *testing.T) {
	s := openDefectStore(t)
	p := mustPipeline(t, s, "testing")
	if err := s.UpsertAutoDefect(p.ID, 7, "[自动] 用例 TestA 失败", "d", "", "", ""); err != nil {
		t.Fatal(err)
	}
	d := firstDefect(t, s)
	setDefectStatus(t, s, d.ID, "verified")

	if err := s.UpsertAutoDefect(p.ID, 7, "[自动] 用例 TestA 失败", "d", "", "", ""); err != nil {
		t.Fatal(err)
	}
	if got := firstDefect(t, s).Status; got != "open" {
		t.Fatalf("verified reopen failed: status = %q, want open", got)
	}
	want := [][3]string{{"", "open", "system"}, {"verified", "open", "system"}}
	if evs := defectEventTuples(t, s, d.ID); len(evs) != 2 {
		t.Fatalf("reopen should have 2 events, got %v", evs)
	} else if evs[1] != want[1] {
		t.Fatalf("reopen event = %v, want %v", evs[1], want[1])
	}

	// Replay right after the reopen: status is open -> dedup no-op, still two events.
	if err := s.UpsertAutoDefect(p.ID, 7, "[自动] 用例 TestA 失败", "d", "", "", ""); err != nil {
		t.Fatal(err)
	}
	if evs := defectEventTuples(t, s, d.ID); len(evs) != 2 {
		t.Fatalf("after reopen, replaying the same run should be a no-op, got %v", evs)
	}
	if n := countDefects(t, s); n != 1 {
		t.Fatalf("replay should not create a new defect, got %d", n)
	}
}

// TestUpsertAutoDefectWontFixUntouched: wont_fix is a human terminal decision — a new fail of the same
// case never auto-reopens it (unlike verified) and logs no event.
func TestUpsertAutoDefectWontFixUntouched(t *testing.T) {
	s := openDefectStore(t)
	p := mustPipeline(t, s, "testing")
	if err := s.UpsertAutoDefect(p.ID, 0, "[自动] 用例 TestA 失败", "d", "", "", ""); err != nil {
		t.Fatal(err)
	}
	d := firstDefect(t, s)
	setDefectStatus(t, s, d.ID, "wont_fix")

	if err := s.UpsertAutoDefect(p.ID, 0, "[自动] 用例 TestA 失败", "d", "", "", ""); err != nil {
		t.Fatal(err)
	}
	if got := firstDefect(t, s).Status; got != "wont_fix" {
		t.Fatalf("wont_fix was changed automatically: %q", got)
	}
	if evs := defectEventTuples(t, s, d.ID); len(evs) != 1 {
		t.Fatalf("wont_fix should not add events, got %v", evs)
	}
}

// TestUpsertAutoDefectReplayIdempotent: replaying the same run's results (fresh defect, still open)
// neither creates a duplicate row nor a duplicate event.
func TestUpsertAutoDefectReplayIdempotent(t *testing.T) {
	s := openDefectStore(t)
	p := mustPipeline(t, s, "testing")
	for i := 0; i < 3; i++ {
		if err := s.UpsertAutoDefect(p.ID, 0, "[自动] 用例 TestA 失败", "d", "", "", ""); err != nil {
			t.Fatal(err)
		}
	}
	if n := countDefects(t, s); n != 1 {
		t.Fatalf("replaying the same run 3 times should yield only 1 defect, got %d", n)
	}
	d := firstDefect(t, s)
	if evs := defectEventTuples(t, s, d.ID); len(evs) != 1 {
		t.Fatalf("replaying the same run should not duplicate events, got %v", evs)
	}
}

// TestUpsertAutoDefectPerCaseDiscrimination: several distinct failing cases within one run each get
// their own defect — runtime cases (caseID=0) dedup on the deterministic title, DB-referenced cases
// (caseID>0) on (run, test_case_id); the two key spaces do not collide.
func TestUpsertAutoDefectPerCaseDiscrimination(t *testing.T) {
	s := openDefectStore(t)
	p := mustPipeline(t, s, "testing")
	calls := []struct {
		caseID int64
		title  string
	}{
		{0, "[自动] 用例 TestA 失败"},
		{0, "[自动] 用例 TestB 失败"},
		{0, "[自动] 用例 TestA 失败"}, // replay of the first: dedup
		{9, "[自动] 用例 TestC 失败"},
		{9, "[自动] 用例 TestC 失败"}, // replay of caseID=9: dedup
	}
	for _, c := range calls {
		if err := s.UpsertAutoDefect(p.ID, c.caseID, c.title, "d", "", "", ""); err != nil {
			t.Fatal(err)
		}
	}
	if n := countDefects(t, s); n != 3 {
		t.Fatalf("3 failed cases should create 1 defect each, got %d", n)
	}
	all, err := s.ListDefects("", "", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range all {
		if evs := defectEventTuples(t, s, d.ID); len(evs) != 1 {
			t.Fatalf("defect %d event count = %d, want 1", d.ID, len(evs))
		}
	}
}

// TestUpsertAutoDefectMissingRun: creating for a nonexistent pipeline row fails (feature/repo cannot
// be projected) instead of writing a dangling defect.
func TestUpsertAutoDefectMissingRun(t *testing.T) {
	s := openDefectStore(t)
	if err := s.UpsertAutoDefect(9999, 0, "[自动] 用例 TestA 失败", "d", "", "", ""); err == nil {
		t.Fatal("missing pipeline should fail")
	}
	if n := countDefects(t, s); n != 0 {
		t.Fatalf("should not create any defect, got %d", n)
	}
}

// TestUpsertAutoDefectReproductionPassthrough: the reproduction three-field set from the caller lands
// on the created row (the runner path passes empty strings; future writers may fill them).
func TestUpsertAutoDefectReproductionPassthrough(t *testing.T) {
	s := openDefectStore(t)
	p := mustPipeline(t, s, "testing")
	if err := s.UpsertAutoDefect(p.ID, 3, "[自动] 用例 TestA 失败", "d",
		"pre-cond", "step-1", "expected-x"); err != nil {
		t.Fatal(err)
	}
	d := firstDefect(t, s)
	if d.Preconditions != "pre-cond" || d.Steps != "step-1" || d.Expected != "expected-x" {
		t.Fatalf("reproducing the three-stage pass-through failed: %+v", d)
	}
	if d.TestCaseID != 3 {
		t.Fatalf("test_case_id = %d, want 3", d.TestCaseID)
	}
}
