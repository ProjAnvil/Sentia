// feature_cascade_test.go: behavioral test of DeleteFeature's cascade ruling (sidebar IA spec
// §14.5 + material-linkage spec §9.2/§9.3) — feature_repos, system_requirements and the
// feature's defects (defect_events removed through the id subselect before the defects
// themselves) die with the feature, while test_cases — the historical execution ledger —
// deliberately survive it, and sibling features stay untouched.
package store

import (
	"errors"
	"testing"

	"sentia/internal/model"
)

func TestDeleteFeatureCascadesChildren(t *testing.T) {
	s := openMaterialStore(t)
	// TransitionDefect (used to grow real defect_events) appends audit rows.
	if err := s.DB().AutoMigrate(&model.AuditLog{}); err != nil {
		t.Fatal(err)
	}

	p := matProject(t, s, "cascade-proj")
	r1 := matRepo(t, s, p, "order-svc")
	f1 := matFeature(t, s, p, "下单优化", 0)
	f2 := matFeature(t, s, p, "库存盘点", 0)

	// f1's children: PRD-repo declaration, system requirement, defect (with 2 events), test case.
	if err := s.DB().Create(&model.FeatureRepo{FeatureID: f1.ID, RepoID: r1.ID}).Error; err != nil {
		t.Fatal(err)
	}
	sr := &model.SystemRequirement{FeatureID: f1.ID, RepoID: r1.ID, Title: "余额查询 @ order-svc"}
	if err := s.CreateSystemRequirement(sr); err != nil {
		t.Fatal(err)
	}
	d1 := &model.Defect{Title: "下单重复扣款", Severity: "major", FeatureID: f1.ID, CreatedBy: "qa"}
	if err := s.CreateDefect(d1); err != nil {
		t.Fatal(err)
	}
	for _, to := range []string{"in_progress", "fixed"} {
		if err := s.TransitionDefect(d1.ID, to, "qa", 7); err != nil {
			t.Fatal(err)
		}
	}
	if evs := defectEventTuples(t, s, d1.ID); len(evs) != 2 {
		t.Fatalf("fixture events = %v, want 2", evs)
	}
	tc := &model.TestCase{FeatureID: f1.ID, Title: "重复扣款回归", Steps: "s", Expected: "e"}
	if err := s.CreateTestCase(tc); err != nil {
		t.Fatal(err)
	}
	// Sibling feature keeps its own defect — the cascade must not leak across features.
	d2 := &model.Defect{Title: "盘点慢查询", Severity: "minor", FeatureID: f2.ID, CreatedBy: "ops"}
	if err := s.CreateDefect(d2); err != nil {
		t.Fatal(err)
	}

	if err := s.DeleteFeature(f1.ID); err != nil {
		t.Fatal(err)
	}

	if _, err := s.GetFeature(f1.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted feature err = %v, want ErrNotFound", err)
	}
	remaining, err := s.ListDefects("", "", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !equalInt64s(defectIDs(remaining), []int64{d2.ID}) {
		t.Fatalf("defects after cascade = %v, want only f2's defect", defectIDs(remaining))
	}
	if evs, err := s.ListDefectEvents(d1.ID); err != nil || len(evs) != 0 {
		t.Fatalf("defect_events after cascade = %d (%v), want 0", len(evs), err)
	}
	if rows, err := s.ListSystemRequirements(f1.ID); err != nil || len(rows) != 0 {
		t.Fatalf("system_requirements after cascade = %d (%v)", len(rows), err)
	}
	if ids, err := s.FeatureRepoIDs(f1.ID); err != nil || len(ids) != 0 {
		t.Fatalf("feature_repos after cascade = %v (%v)", ids, err)
	}
	// Ledger ruling: test cases outlive their feature.
	cases, err := s.ListTestCases(f1.ID, 0)
	if err != nil || len(cases) != 1 || cases[0].ID != tc.ID {
		t.Fatalf("test_cases must survive the feature: %d rows (%v)", len(cases), err)
	}
	// Sibling intact.
	if _, err := s.GetFeature(f2.ID); err != nil {
		t.Fatalf("sibling feature hit by cascade: %v", err)
	}
}

// TestDeleteFeatureAtomicOnCascadeFailure: a failing cascade step aborts the whole delete — the
// feature (and the steps already taken inside the transaction) survive. Fault injection: drop
// feature_repos so the first child delete errors; the remaining three error returns of the
// transaction are the same propagation shape (see the task-7 report).
func TestDeleteFeatureAtomicOnCascadeFailure(t *testing.T) {
	s := openMaterialStore(t)
	p := matProject(t, s, "cascade-fail-proj")
	r1 := matRepo(t, s, p, "order-svc")
	f1 := matFeature(t, s, p, "下单优化", 0)
	if err := s.DB().Create(&model.FeatureRepo{FeatureID: f1.ID, RepoID: r1.ID}).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.DB().Exec("DROP TABLE app_flow_feature_repos").Error; err != nil {
		t.Fatal(err)
	}

	if err := s.DeleteFeature(f1.ID); err == nil {
		t.Fatal("cascade step failure must surface an error")
	}
	// Rollback: the feature row and the untouched children all survive.
	got, err := s.GetFeature(f1.ID)
	if err != nil || got.ID != f1.ID {
		t.Fatalf("feature must survive a failed cascade: %+v (%v)", got, err)
	}
	if rows, err := s.ListSystemRequirements(f1.ID); err != nil || len(rows) != 0 {
		t.Fatalf("system_requirements changed despite rollback: %d (%v)", len(rows), err)
	}
}
