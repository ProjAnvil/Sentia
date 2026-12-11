// workflow_state_test.go: store-layer tests backing the SPEC-AE Phase 0 hard dependencies
// — the B-12 active-pause state machine (PauseRun), A6-2/A6-4 template versioning with run recording/pinned
// versions, the GET /gates/pending aggregate (ListPendingGateNodes), and audit keyset pagination
// (ListAudit BeforeID). The DB-building method is the same as agent_state_test.go (not via store.Open;
// the vec0 migration is unusable in the test binary).
package store

import (
	"errors"
	"testing"

	_ "github.com/ncruces/go-sqlite3/driver" // Register the sqlite3 driver
	_ "github.com/ncruces/go-sqlite3/embed"  // Embed the SQLite WASM binary
	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"sentia/internal/model"
)

// openWorkflowStore builds a temp DB and AutoMigrates this file's prerequisite tables.
func openWorkflowStore(t *testing.T) *Store {
	t.Helper()
	db, err := gorm.Open(gormlite.Open(t.TempDir()+"/workflow.db"), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Project{}, &model.Feature{}, &model.AuditLog{}, &model.User{},
		&model.Template{}, &model.WorkflowRun{}, &model.WorkflowNode{}, &model.KBChange{}); err != nil {
		t.Fatal(err)
	}
	return &Store{db: db}
}

// seedTemplates creates a set of spec/plan templates (spec with two versions, plan with one), returning no error.
func seedTemplates(t *testing.T, s *Store) {
	t.Helper()
	if err := s.CreateTemplate("spec-默认", "spec", "spec-v1-内容", true, 100); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateTemplate("spec-默认", "spec", "spec-v2-内容", true, 100); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateTemplate("plan-默认", "plan", "plan-v1-内容", true, 100); err != nil {
		t.Fatal(err)
	}
}

// TestPauseRunStateMachine B-12 active-pause state machine: running/waiting_gate → paused
// is reachable; already-paused/terminal rejected (conditional-update guard); a nonexistent run returns ErrNotFound.
func TestPauseRunStateMachine(t *testing.T) {
	s := openWorkflowStore(t)
	f := mustFeature(t, s, "pause-feature", "planned")
	run, err := s.CreateRun(f.ID, 0, "tester")
	if err != nil {
		t.Fatal(err)
	}

	// running → paused.
	if err := s.PauseRun(run.ID); err != nil {
		t.Fatalf("running should allow pause: %v", err)
	}
	got, _ := s.GetRun(run.ID)
	if got.Status != "paused" {
		t.Fatalf("after pause, status = %q, want paused", got.Status)
	}

	// Already paused: pausing again is rejected.
	if err := s.PauseRun(run.ID); err == nil || !errors.Is(err, ErrRunStateInvalid) {
		t.Fatalf("pausing an already paused run should fail, got %v", err)
	}

	// waiting_gate → paused is also reachable.
	if err := s.SetRunStatus(run.ID, "waiting_gate", "B4"); err != nil {
		t.Fatal(err)
	}
	if err := s.PauseRun(run.ID); err != nil {
		t.Fatalf("waiting_gate should allow pause: %v", err)
	}

	// Terminal state done: rejected.
	if err := s.SetRunStatus(run.ID, "done", "B8"); err != nil {
		t.Fatal(err)
	}
	if err := s.PauseRun(run.ID); err == nil || !errors.Is(err, ErrRunStateInvalid) {
		t.Fatalf("pausing a terminal run should fail, got %v", err)
	}

	// Nonexistent: ErrNotFound.
	if err := s.PauseRun(9999); err == nil {
		t.Fatal("pausing a missing run should fail")
	}
}

// TestCreateRunRecordsTemplatePins A6-4: creating a run freezes the used template version pins (for retroactive
// "which version was used"); branch runs inherit the parent pins; SetRunTemplatePins overrides explicitly.
func TestCreateRunRecordsTemplatePins(t *testing.T) {
	s := openWorkflowStore(t)
	seedTemplates(t, s)
	f := mustFeature(t, s, "pin-feature", "planned")

	run, err := s.CreateRun(f.ID, 0, "tester")
	if err != nil {
		t.Fatal(err)
	}
	pins := s.RunTemplatePins(run.ID)
	if got := pins["spec"]; got.Name != "spec-默认" || got.Version != 2 {
		t.Fatalf("spec pin = %+v, want {spec-default 2} (current default version)", got)
	}
	if got := pins["plan"]; got.Name != "plan-默认" || got.Version != 1 {
		t.Fatalf("plan pin = %+v, want {plan-default 1}", got)
	}
	if _, ok := pins["testcase"]; ok {
		t.Fatalf("when no testcase template exists, that pin should not exist, got %v", pins)
	}

	// Freeze semantics: publishing new template versions afterwards does not drift existing runs' pins.
	if err := s.CreateTemplate("spec-默认", "spec", "spec-v3-内容", true, 100); err != nil {
		t.Fatal(err)
	}
	if got := s.RunTemplatePins(run.ID)["spec"]; got.Version != 2 {
		t.Fatalf("run pin should freeze at the creation-time version, got v%d", got.Version)
	}

	// A branch run inherits the parent pins.
	branch, err := s.CreateRun(f.ID, run.ID, "tester")
	if err != nil {
		t.Fatal(err)
	}
	if got := s.RunTemplatePins(branch.ID)["spec"]; got.Name != "spec-默认" || got.Version != 2 {
		t.Fatalf("a branch run should inherit the parent run pin, got %+v", got)
	}

	// Explicitly specified versions (the template_versions override path of start run).
	if err := s.SetRunTemplatePins(run.ID, map[string]model.TplPin{
		"spec": {Name: "spec-默认", Version: 1},
	}); err != nil {
		t.Fatal(err)
	}
	if got := s.RunTemplatePins(run.ID)["spec"]; got.Version != 1 {
		t.Fatalf("after an explicit choice, spec pin = %+v, want v1", got)
	}
	// A specified historical version's original text can be fetched by name+version (immutable replay).
	tpl, err := s.TemplateByNameVersion("spec-默认", 1)
	if err != nil || tpl.Content != "spec-v1-内容" {
		t.Fatalf("TemplateByNameVersion replay of a historical version failed: %+v %v", tpl, err)
	}
}

// TestUpdateTemplateVersioning A6-2 PUT semantics: a content change produces a new version and old versions are immutable;
// unchanged content only updates metadata in place (no new version); invalid rollout values are rejected.
func TestUpdateTemplateVersioning(t *testing.T) {
	s := openWorkflowStore(t)
	if err := s.CreateTemplate("spec-默认", "spec", "spec-v1-内容", true, 100); err != nil {
		t.Fatal(err)
	}
	list, _ := s.ListTemplates("spec")
	if len(list) != 1 {
		t.Fatalf("precondition: only v1 should exist, got %d rows", len(list))
	}
	v1 := list[0]

	// Content change → v2; v1 preserved as-is (immutable).
	next, err := s.UpdateTemplate(v1.ID, "", "spec-v2-内容", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if next.Version != 2 || next.Content != "spec-v2-内容" {
		t.Fatalf("a content change should produce a new version: %+v", next)
	}
	old, err := s.GetTemplate(v1.ID)
	if err != nil || old.Content != "spec-v1-内容" || old.Version != 1 {
		t.Fatalf("historical versions should be immutable: %+v %v", old, err)
	}
	if n := len(s.mustCountTemplates()); n != 2 {
		t.Fatalf("after a content change there should be 2 versions, got %d", n)
	}

	// In-place metadata update (nil keeps current values): no new version.
	ro := 50
	meta, err := s.UpdateTemplate(next.ID, "spec-改名", "", nil, &ro)
	if err != nil {
		t.Fatal(err)
	}
	if meta.Version != 2 || meta.Name != "spec-改名" || meta.Rollout != 50 {
		t.Fatalf("metadata update result mismatch: %+v", meta)
	}
	if meta.ID != next.ID {
		t.Fatalf("unchanged content should update the same row, id %d != %d", meta.ID, next.ID)
	}
	if n := len(s.mustCountTemplates()); n != 2 {
		t.Fatalf("metadata update should not add a version, got %d", n)
	}

	// Invalid rollout value rejected.
	bad := 101
	if _, err := s.UpdateTemplate(next.ID, "", "", nil, &bad); err == nil {
		t.Fatal("gray release 101 should be rejected")
	}
	// Nonexistent template.
	if _, err := s.UpdateTemplate(9999, "", "x", nil, nil); err != ErrNotFound {
		t.Fatalf("updating a missing template should return ErrNotFound, got %v", err)
	}
}

// mustCountTemplates: count helper (fails on error).
func (s *Store) mustCountTemplates() []model.Template {
	list, err := s.ListTemplates("")
	if err != nil {
		panic(err)
	}
	return list
}

// TestListPendingGateNodes GET /gates/pending aggregate: only gates whose node is waiting_gate and whose run
// is waiting_gate are listed (actively paused runs do not enter the todo list), with the feature title attached.
func TestListPendingGateNodes(t *testing.T) {
	s := openWorkflowStore(t)
	f := mustFeature(t, s, "gate-feature", "specified")
	run, err := s.CreateRun(f.ID, 0, "tester")
	if err != nil {
		t.Fatal(err)
	}

	// Precondition: no waiting_gate nodes → empty.
	if rows, _ := s.ListPendingGateNodes(); len(rows) != 0 {
		t.Fatalf("with no waiting gate, should return empty, got %d rows", len(rows))
	}

	// Node B4 enters waiting_gate, run synced → 1 row, fields complete.
	if _, err := s.SetNodeStatus(run.ID, "B4", "waiting_gate", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRunStatus(run.ID, "waiting_gate", "B4"); err != nil {
		t.Fatal(err)
	}
	rows, err := s.ListPendingGateNodes()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("should aggregate into 1 pending gate, got %d", len(rows))
	}
	g := rows[0]
	if g.RunID != run.ID || g.NodeID != "B4" || g.FeatureID != f.ID ||
		g.FeatureTitle != "gate-feature" || g.GateRole != "architect" {
		t.Fatalf("aggregate row fields mismatch: %+v", g)
	}

	// The run is actively paused (B-12) → no longer in the todo list.
	if err := s.PauseRun(run.ID); err != nil {
		t.Fatal(err)
	}
	if rows, _ := s.ListPendingGateNodes(); len(rows) != 0 {
		t.Fatalf("gates of a paused run should not enter the todo list, got %d rows", len(rows))
	}
}

// TestListAuditBeforeID keyset pagination: BeforeID>0 fetches only earlier batches; omitting it (0) keeps the old behavior.
func TestListAuditBeforeID(t *testing.T) {
	s := openWorkflowStore(t)
	for i := 0; i < 5; i++ {
		s.Audit(1, "tester", "test.action", "feature", int64(i+1), "")
	}
	full, err := s.ListAudit(AuditFilter{Limit: 100})
	if err != nil || len(full) != 5 {
		t.Fatalf("precondition: 5 rows total, got %d %v", len(full), err)
	}
	// No BeforeID: latest 3, id descending.
	b1, _ := s.ListAudit(AuditFilter{Limit: 3})
	if len(b1) != 3 || b1[0].ID != full[0].ID || b1[2].ID != full[2].ID {
		t.Fatalf("first-screen batch mismatch: %v", b1)
	}
	// BeforeID = the oldest id of the first page → the earlier 2, no overlap.
	b2, _ := s.ListAudit(AuditFilter{Limit: 3, BeforeID: b1[2].ID})
	if len(b2) != 2 || b2[0].ID != full[3].ID || b2[1].ID != full[4].ID {
		t.Fatalf("page batch mismatch: %v", b2)
	}
	// Paged to the end: nothing further.
	b3, _ := s.ListAudit(AuditFilter{Limit: 3, BeforeID: full[4].ID})
	if len(b3) != 0 {
		t.Fatalf("earlier batches should be empty, got %d", len(b3))
	}
}
