// defects_crud_test.go: store-layer tests for the manual defect CRUD surface left uncovered by
// defects_auto_test.go (sidebar IA spec §11) — GetDefect's projections + ErrNotFound,
// UpdateDefect's full-replace semantics, ListDefects' four optional filters with newest-first
// ordering, and TransitionDefect's state machine: legal chain/send-back/wont_fix-reopen edges,
// the idempotent same-state no-op, the illegal-edge guard (ErrDefectStateInvalid + audit), and
// the per-transition event/audit trail.
package store

import (
	"errors"
	"strings"
	"testing"

	"sentia/internal/model"
)

// openDefectCrudStore extends openDefectStore with audit_logs: TransitionDefect appends audit
// rows, and the tests below assert them (not just the returned error).
func openDefectCrudStore(t *testing.T) *Store {
	t.Helper()
	s := openDefectStore(t)
	if err := s.DB().AutoMigrate(&model.AuditLog{}); err != nil {
		t.Fatal(err)
	}
	return s
}

// defectCrudEnv: two projects x one feature each + one repo; d1/d2 sit on f1 (p1), d3 on f2 (p2).
type defectCrudEnv struct {
	p1, p2     *model.Project
	f1, f2     *model.Feature
	r1         *model.Repo
	d1, d2, d3 *model.Defect
}

func defectCrudFixture(t *testing.T, s *Store) *defectCrudEnv {
	t.Helper()
	p1 := &model.Project{Name: "crud-proj-1"}
	p2 := &model.Project{Name: "crud-proj-2"}
	for _, p := range []*model.Project{p1, p2} {
		if err := s.CreateProject(p); err != nil {
			t.Fatal(err)
		}
	}
	f1 := &model.Feature{ProjectID: p1.ID, Title: "下单优化"}
	f2 := &model.Feature{ProjectID: p2.ID, Title: "库存盘点"}
	for _, f := range []*model.Feature{f1, f2} {
		if err := s.CreateFeature(f); err != nil {
			t.Fatal(err)
		}
	}
	r1 := &model.Repo{ProjectID: p1.ID, Name: "order-svc"}
	if err := s.CreateRepo(r1, ""); err != nil {
		t.Fatal(err)
	}
	d1 := &model.Defect{Title: "下单重复扣款", Severity: "critical", FeatureID: f1.ID, RepoID: r1.ID, CreatedBy: "qa"}
	d2 := &model.Defect{Title: "列表分页错误", Severity: "major", FeatureID: f1.ID, CreatedBy: "qa"}
	d3 := &model.Defect{Title: "盘点慢查询", Severity: "major", FeatureID: f2.ID, CreatedBy: "ops"}
	for _, d := range []*model.Defect{d1, d2, d3} {
		if err := s.CreateDefect(d); err != nil {
			t.Fatal(err)
		}
	}
	return &defectCrudEnv{p1: p1, p2: p2, f1: f1, f2: f2, r1: r1, d1: d1, d2: d2, d3: d3}
}

// defectIDs collects the id of each defect, preserving order.
func defectIDs(ds []model.Defect) []int64 {
	out := make([]int64, len(ds))
	for i, d := range ds {
		out[i] = d.ID
	}
	return out
}

// auditRows returns the audit entries of one action on one entity (any order).
func auditRows(t *testing.T, s *Store, action string, entityID int64) []model.AuditLog {
	t.Helper()
	var logs []model.AuditLog
	if err := s.DB().Where("action = ? AND entity_id = ?", action, entityID).Find(&logs).Error; err != nil {
		t.Fatal(err)
	}
	return logs
}

// TestDefectGetAndUpdate: CreateDefect defaults (status=open source=manual), GetDefect's
// feature-title/repo-name projections and ErrNotFound, UpdateDefect's editable-field replace
// (status is untouched — transitions own it), including clearing the optional repo anchor.
func TestDefectGetAndUpdate(t *testing.T) {
	s := openDefectCrudStore(t)
	env := defectCrudFixture(t, s)

	got, err := s.GetDefect(env.d1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "open" || got.Source != "manual" {
		t.Fatalf("CreateDefect defaults: status=%s source=%s", got.Status, got.Source)
	}
	if got.FeatureTitle != env.f1.Title || got.RepoName != env.r1.Name {
		t.Fatalf("projections: feature=%q repo=%q", got.FeatureTitle, got.RepoName)
	}

	if _, err := s.GetDefect(999999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing defect err = %v, want ErrNotFound", err)
	}

	env.d1.Title = "下单重复扣款(修正)"
	env.d1.Severity = "minor"
	env.d1.FeatureID = env.f2.ID
	env.d1.RepoID = 0 // repo anchor cleared
	env.d1.Description = "d2"
	env.d1.Preconditions = "pc2"
	env.d1.Steps = "st2"
	env.d1.Expected = "ex2"
	if err := s.UpdateDefect(env.d1); err != nil {
		t.Fatal(err)
	}
	got, err = s.GetDefect(env.d1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "下单重复扣款(修正)" || got.Severity != "minor" || got.FeatureID != env.f2.ID {
		t.Fatalf("UpdateDefect did not persist editable fields: %+v", got)
	}
	if got.RepoName != "" || got.Description != "d2" || got.Preconditions != "pc2" ||
		got.Steps != "st2" || got.Expected != "ex2" {
		t.Fatalf("UpdateDefect body fields: %+v", got)
	}
	if got.Status != "open" {
		t.Fatalf("UpdateDefect must not touch status, got %s", got.Status)
	}
}

// TestListDefectsFilters: each optional filter narrows independently, combinations intersect,
// and the default order is newest-first (id DESC).
func TestListDefectsFilters(t *testing.T) {
	s := openDefectCrudStore(t)
	env := defectCrudFixture(t, s)
	setDefectStatus(t, s, env.d2.ID, "in_progress")

	all, err := s.ListDefects("", "", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	want := []int64{env.d3.ID, env.d2.ID, env.d1.ID}
	if !equalInt64s(defectIDs(all), want) {
		t.Fatalf("no filter = %v, want %v (newest first)", defectIDs(all), want)
	}

	open, _ := s.ListDefects("open", "", 0, 0)
	if !equalInt64s(defectIDs(open), []int64{env.d3.ID, env.d1.ID}) {
		t.Fatalf("status filter = %v", defectIDs(open))
	}
	prog, _ := s.ListDefects("in_progress", "", 0, 0)
	if !equalInt64s(defectIDs(prog), []int64{env.d2.ID}) {
		t.Fatalf("status=in_progress = %v", defectIDs(prog))
	}

	crit, _ := s.ListDefects("", "critical", 0, 0)
	if !equalInt64s(defectIDs(crit), []int64{env.d1.ID}) {
		t.Fatalf("severity filter = %v", defectIDs(crit))
	}

	byFeature, _ := s.ListDefects("", "", env.f1.ID, 0)
	if !equalInt64s(defectIDs(byFeature), []int64{env.d2.ID, env.d1.ID}) {
		t.Fatalf("feature filter = %v", defectIDs(byFeature))
	}

	byProj, _ := s.ListDefects("", "", 0, env.p1.ID)
	if !equalInt64s(defectIDs(byProj), []int64{env.d2.ID, env.d1.ID}) {
		t.Fatalf("project filter = %v", defectIDs(byProj))
	}
	otherProj, _ := s.ListDefects("", "", 0, env.p2.ID)
	if !equalInt64s(defectIDs(otherProj), []int64{env.d3.ID}) {
		t.Fatalf("project=p2 = %v", defectIDs(otherProj))
	}

	both, _ := s.ListDefects("open", "major", 0, 0)
	if !equalInt64s(defectIDs(both), []int64{env.d3.ID}) {
		t.Fatalf("status+severity = %v", defectIDs(both))
	}
}

func equalInt64s(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestTransitionDefectHappyChain: the happy path open → in_progress → fixed → verified appends
// one event and one audit per hop; replaying the current state is an idempotent no-op (no new
// event, no new audit).
func TestTransitionDefectHappyChain(t *testing.T) {
	s := openDefectCrudStore(t)
	env := defectCrudFixture(t, s)
	id := env.d1.ID

	for _, to := range []string{"in_progress", "fixed", "verified"} {
		if err := s.TransitionDefect(id, to, "qa", 7); err != nil {
			t.Fatalf("transition to %s: %v", to, err)
		}
	}
	events := defectEventTuples(t, s, id)
	want := [][3]string{{"open", "in_progress", "qa"}, {"in_progress", "fixed", "qa"}, {"fixed", "verified", "qa"}}
	if len(events) != len(want) {
		t.Fatalf("events = %v, want %v", events, want)
	}
	for i, ev := range events {
		if ev != want[i] {
			t.Fatalf("event[%d] = %v, want %v", i, ev, want[i])
		}
	}
	audits := auditRows(t, s, "defect.state", id)
	if len(audits) != 3 {
		t.Fatalf("defect.state audits = %d, want 3", len(audits))
	}

	// Idempotent replay of the current state: no error, no new event, no new audit.
	if err := s.TransitionDefect(id, "verified", "qa", 7); err != nil {
		t.Fatalf("same-state transition: %v", err)
	}
	if evs := defectEventTuples(t, s, id); len(evs) != 3 {
		t.Fatalf("same-state transition appended events: %v", evs)
	}
	if n := len(auditRows(t, s, "defect.state", id)); n != 3 {
		t.Fatalf("same-state transition appended audits: %d", n)
	}
}

// TestTransitionDefectGuards: an illegal edge is rejected with ErrDefectStateInvalid, leaves
// status/events untouched and writes a defect.state.rejected audit; a missing defect returns
// ErrNotFound; the send-back (fixed → open) and the admin-gated reopen (wont_fix → open, the
// gate itself lives in the HTTP layer) are legal at the store layer.
func TestTransitionDefectGuards(t *testing.T) {
	s := openDefectCrudStore(t)
	env := defectCrudFixture(t, s)

	// Illegal edge: open -> verified skips the machine.
	err := s.TransitionDefect(env.d1.ID, "verified", "qa", 7)
	if !errors.Is(err, ErrDefectStateInvalid) {
		t.Fatalf("illegal edge err = %v, want ErrDefectStateInvalid", err)
	}
	got, gerr := s.GetDefect(env.d1.ID)
	if gerr != nil || got.Status != "open" {
		t.Fatalf("illegal edge changed status: %+v (%v)", got, gerr)
	}
	if evs := defectEventTuples(t, s, env.d1.ID); len(evs) != 0 {
		t.Fatalf("illegal edge appended events: %v", evs)
	}
	rejected := auditRows(t, s, "defect.state.rejected", env.d1.ID)
	if len(rejected) != 1 || !strings.Contains(rejected[0].Detail, "open -> verified") {
		t.Fatalf("defect.state.rejected audits = %+v", rejected)
	}

	// Missing defect.
	if err := s.TransitionDefect(999999, "fixed", "qa", 7); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing defect err = %v, want ErrNotFound", err)
	}

	// Send-back: fixed -> open is a legal edge (two hops to get there).
	for _, to := range []string{"in_progress", "fixed", "open"} {
		if err := s.TransitionDefect(env.d2.ID, to, "qa", 7); err != nil {
			t.Fatalf("send-back chain to %s: %v", to, err)
		}
	}
	got, gerr = s.GetDefect(env.d2.ID)
	if gerr != nil || got.Status != "open" {
		t.Fatalf("send-back status = %s (%v)", got.Status, gerr)
	}
	if evs := defectEventTuples(t, s, env.d2.ID); len(evs) != 3 {
		t.Fatalf("send-back events = %v", evs)
	}

	// wont_fix reopen: terminal then reopened (admin gate is an HTTP-layer permission).
	for _, to := range []string{"wont_fix", "open"} {
		if err := s.TransitionDefect(env.d3.ID, to, "admin", 1); err != nil {
			t.Fatalf("wont_fix reopen chain to %s: %v", to, err)
		}
	}
	if evs := defectEventTuples(t, s, env.d3.ID); len(evs) != 2 {
		t.Fatalf("wont_fix reopen events = %v", evs)
	}
}
