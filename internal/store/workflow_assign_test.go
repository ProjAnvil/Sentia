// workflow_assign_test.go: store-layer tests of the workflows page backend
// (plan 2026-11-15 Task 1) — the global run-list aggregate ListAllRuns
// (current-node join shape, waiting_gate-only filter, updated_at DESC order)
// and the gate ownership marker SetNodeAssignee (atomic waiting_gate guard ->
// ErrGateNotWaiting, missing node row -> ErrNotFound, re-assign overwrites).
package store

import (
	"errors"
	"testing"
	"time"

	"sentia/internal/model"
)

// wfSetRunUpdatedAt pins a run's updated_at explicitly so list ordering is deterministic.
func wfSetRunUpdatedAt(t *testing.T, s *Store, runID int64, at time.Time) {
	t.Helper()
	if err := s.DB().Model(&model.WorkflowRun{}).Where("id = ?", runID).
		Update("updated_at", at).Error; err != nil {
		t.Fatal(err)
	}
}

// TestListAllRunsAggregation: GET /api/runs store side — every run carries the
// run summary plus the current-node gate aggregate; only status=waiting_gate
// filters (any other value does not filter); rows come back updated_at DESC.
func TestListAllRunsAggregation(t *testing.T) {
	s := openWorkflowStore(t)
	fa := mustFeature(t, s, "list-alpha", "planned")
	fb := mustFeature(t, s, "list-beta", "planned")

	waiting, err := s.CreateRun(fa.ID, 0, "alice")
	if err != nil {
		t.Fatal(err)
	}
	running, err := s.CreateRun(fb.ID, 0, "bob")
	if err != nil {
		t.Fatal(err)
	}
	done, err := s.CreateRun(fa.ID, 0, "carol")
	if err != nil {
		t.Fatal(err)
	}

	// waiting: the B4 gate waits (node + run status synced the way the engine does).
	if _, err := s.SetNodeStatus(waiting.ID, "B4", "waiting_gate", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRunStatus(waiting.ID, "waiting_gate", "B4"); err != nil {
		t.Fatal(err)
	}
	// done run parked at B8; running run keeps its default current node B1 (pending).
	if err := s.SetRunStatus(done.ID, "done", "B8"); err != nil {
		t.Fatal(err)
	}

	// Distinct updated_at values: waiting newest, running middle, done oldest.
	base := time.Now().UTC().Add(-time.Hour)
	wfSetRunUpdatedAt(t, s, done.ID, base)
	wfSetRunUpdatedAt(t, s, running.ID, base.Add(10*time.Minute))
	wfSetRunUpdatedAt(t, s, waiting.ID, base.Add(20*time.Minute))

	rows, err := s.ListAllRuns("")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("ListAllRuns = %d rows, want 3", len(rows))
	}
	if rows[0].ID != waiting.ID || rows[1].ID != running.ID || rows[2].ID != done.ID {
		t.Fatalf("order = [%d %d %d], want updated_at DESC [%d %d %d]",
			rows[0].ID, rows[1].ID, rows[2].ID, waiting.ID, running.ID, done.ID)
	}

	// Aggregate shape of the waiting row: run summary + current-node gate fields.
	w := rows[0]
	if w.FeatureID != fa.ID || w.FeatureName != "list-alpha" || w.Status != "waiting_gate" ||
		w.CurrentNode != "B4" || w.BranchOf != 0 || w.CreatedBy != "alice" {
		t.Fatalf("waiting row summary wrong: %+v", w)
	}
	if w.Current == nil {
		t.Fatalf("waiting row current aggregate missing: %+v", w)
	}
	if w.Current.NodeID != "B4" || w.Current.Title != "生成 spec" || w.Current.Status != "waiting_gate" ||
		w.Current.GateRole != "architect" || w.Current.Assignee != "" {
		t.Fatalf("current aggregate wrong: %+v", w.Current)
	}

	// The running row aggregates its pending B1 node as well (non-gate rows included).
	r := rows[1]
	if r.Current == nil || r.Current.NodeID != "B1" || r.Current.Status != "pending" {
		t.Fatalf("running row current aggregate wrong: %+v", r.Current)
	}

	// Only waiting_gate filters; any other value is no filter at all.
	gated, err := s.ListAllRuns("waiting_gate")
	if err != nil {
		t.Fatal(err)
	}
	if len(gated) != 1 || gated[0].ID != waiting.ID {
		t.Fatalf("waiting_gate filter = %+v, want only run %d", gated, waiting.ID)
	}
	if all, _ := s.ListAllRuns("running"); len(all) != 3 {
		t.Fatalf("status=running must not filter, got %d rows", len(all))
	}

	// The assignee marker surfaces in the aggregate once written (id-keyed: the name
	// resolves through the users join).
	archDana := &model.User{Email: "arch-dana@t.local", Name: "arch-dana"}
	if err := s.db.Create(archDana).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.SetNodeAssignee(waiting.ID, "B4", archDana.ID); err != nil {
		t.Fatal(err)
	}
	gated, _ = s.ListAllRuns("waiting_gate")
	if len(gated) != 1 || gated[0].Current == nil || gated[0].Current.Assignee != "arch-dana" || gated[0].Current.AssigneeID != archDana.ID {
		t.Fatalf("assignee not surfaced in aggregate: %+v", gated)
	}
}

// TestSetNodeAssigneeGuards: the assign write is guarded by the node's
// waiting_gate state (conditional update), mirroring PauseRun's atomic guard.
func TestSetNodeAssigneeGuards(t *testing.T) {
	s := openWorkflowStore(t)
	f := mustFeature(t, s, "assign-feature", "planned")
	run, err := s.CreateRun(f.ID, 0, "alice")
	if err != nil {
		t.Fatal(err)
	}

	// Non-waiting node (B5 is pending): rejected with the gate sentinel.
	if err := s.SetNodeAssignee(run.ID, "B5", 1); err == nil || !errors.Is(err, ErrGateNotWaiting) {
		t.Fatalf("pending node assign = %v, want ErrGateNotWaiting", err)
	}

	// Unknown node row: ErrNotFound.
	if err := s.SetNodeAssignee(run.ID, "B9", 1); err == nil || !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown node assign = %v, want ErrNotFound", err)
	}

	// Unknown run: ErrNotFound as well (via the GetNode fallback).
	if err := s.SetNodeAssignee(9999, "B4", 1); err == nil || !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown run assign = %v, want ErrNotFound", err)
	}

	// Waiting gate: the marker lands and a re-assign overwrites it.
	if _, err := s.SetNodeStatus(run.ID, "B4", "waiting_gate", "", ""); err != nil {
		t.Fatal(err)
	}
	dana := &model.User{Email: "dana@t.local", Name: "dana"}
	erin := &model.User{Email: "erin@t.local", Name: "erin"}
	if err := s.db.Create(dana).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.db.Create(erin).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.SetNodeAssignee(run.ID, "B4", dana.ID); err != nil {
		t.Fatalf("waiting gate assign: %v", err)
	}
	node, err := s.GetNode(run.ID, "B4")
	if err != nil || node.AssigneeID != dana.ID {
		t.Fatalf("assignee not persisted: %+v %v", node, err)
	}
	if err := s.SetNodeAssignee(run.ID, "B4", erin.ID); err != nil {
		t.Fatal(err)
	}
	if node, _ = s.GetNode(run.ID, "B4"); node.AssigneeID != erin.ID {
		t.Fatalf("re-assign should overwrite, got %d", node.AssigneeID)
	}
}
