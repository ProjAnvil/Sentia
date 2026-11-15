// list_page_store_test.go: store-level contract for ListDefectsPage and
// ListFeaturesPage (scale-readiness spec D1, Task 2) — pagination
// slice/count coherence, the filter sets (q LIKE with metacharacter
// escaping, status/severity/feature_id on defects, state on features), the
// fixed updated_at DESC ordering, and the RBAC scoped variants. The page/size
// clamp contract itself is the shared PageQuery already pinned by
// TestListReposPageClamp; one spot check per function suffices here.
package store

import (
	"testing"
	"time"

	"sentia/internal/model"
)

// mustDefectPage runs ListDefectsPage, failing the test on error.
func mustDefectPage(t *testing.T, s *Store, status, severity string, featureID, projectID int64, q string, page, size int) ([]model.Defect, int64) {
	t.Helper()
	rows, total, err := s.ListDefectsPage(status, severity, featureID, projectID, q, page, size)
	if err != nil {
		t.Fatalf("ListDefectsPage(%q, %q, %d, %d, %q, %d, %d): %v", status, severity, featureID, projectID, q, page, size, err)
	}
	return rows, total
}

// pageDefect seeds a defect directly through the store (status open/manual,
// as the API would create it).
func pageDefect(t *testing.T, s *Store, featureID int64, title, severity string) *model.Defect {
	t.Helper()
	d := &model.Defect{Title: title, Severity: severity, FeatureID: featureID}
	if err := s.CreateDefect(d); err != nil {
		t.Fatal(err)
	}
	return d
}

// TestListDefectsPageSliceAndCount: items are the LIMIT/OFFSET slice of the
// fixed updated_at DESC ordering while total stays the full filtered count;
// the existing status/severity/feature_id filters keep their semantics; the q
// LIKE matches the title as a literal substring.
func TestListDefectsPageSliceAndCount(t *testing.T) {
	s := openMaterialStore(t)
	p := matProject(t, s, "defect-page-proj")
	f := matFeature(t, s, p, "checkout rewrite", 0)
	pageDefect(t, s, f.ID, "payment timeout", "blocker")
	pageDefect(t, s, f.ID, "payment retry storm", "major")
	time.Sleep(2 * time.Millisecond)
	d := pageDefect(t, s, f.ID, "login 500", "minor")
	if err := s.TransitionDefect(d.ID, "in_progress", "tester", 1); err != nil {
		t.Fatal(err)
	}

	rows, total := mustDefectPage(t, s, "", "", 0, 0, "", 1, 2)
	if total != 3 || len(rows) != 2 {
		t.Fatalf("page 1/size 2: rows=%d total=%d, want 2/3", len(rows), total)
	}
	// The just-transitioned defect has the newest updated_at and leads page 1.
	if rows[0].ID != d.ID {
		t.Fatalf("first row = defect %d, want the just-transitioned %d (updated_at DESC)", rows[0].ID, d.ID)
	}
	rows, total = mustDefectPage(t, s, "", "", 0, 0, "", 2, 2)
	if total != 3 || len(rows) != 1 {
		t.Fatalf("page 2/size 2: rows=%d total=%d, want 1/3", len(rows), total)
	}
	rows, _ = mustDefectPage(t, s, "", "", 0, 0, "", 3, 2)
	if len(rows) != 0 {
		t.Fatalf("page beyond range: rows=%d, want 0", len(rows))
	}

	// Existing filters compose inside the page read.
	_, total = mustDefectPage(t, s, "open", "", 0, 0, "", 1, 50)
	if total != 2 {
		t.Fatalf("status=open: total=%d, want 2", total)
	}
	_, total = mustDefectPage(t, s, "", "blocker", 0, 0, "", 1, 50)
	if total != 1 {
		t.Fatalf("severity=blocker: total=%d, want 1", total)
	}
	_, total = mustDefectPage(t, s, "", "", f.ID, 0, "", 1, 50)
	if total != 3 {
		t.Fatalf("feature_id: total=%d, want 3", total)
	}
	_, total = mustDefectPage(t, s, "", "", 999999, 0, "", 1, 50)
	if total != 0 {
		t.Fatalf("unknown feature_id: total=%d, want 0", total)
	}

	// q LIKE on the title; metacharacters are literals.
	_, total = mustDefectPage(t, s, "", "", 0, 0, "payment", 1, 50)
	if total != 2 {
		t.Fatalf("q=payment: total=%d, want 2", total)
	}
	pageDefect(t, s, f.ID, "pay_underscore", "minor")
	_, total = mustDefectPage(t, s, "", "", 0, 0, "pay_", 1, 50)
	if total != 1 {
		t.Fatalf("q=pay_ (escaped underscore): total=%d, want 1 (pay_underscore only)", total)
	}

	// One clamp spot check (full contract pinned via PageQuery in T1).
	rows, _ = mustDefectPage(t, s, "", "", 0, 0, "", 0, 0)
	if len(rows) != 4 {
		t.Fatalf("default clamp: rows=%d, want 4", len(rows))
	}
}

// TestListDefectsPageScopedUnion: the RBAC variant narrows to the member
// project union (through the feature join) and treats an empty union as an
// empty page — never the unfiltered all-view.
func TestListDefectsPageScopedUnion(t *testing.T) {
	s := openMaterialStore(t)
	p1 := matProject(t, s, "du1")
	p2 := matProject(t, s, "du2")
	f1 := matFeature(t, s, p1, "f1", 0)
	f2 := matFeature(t, s, p2, "f2", 0)
	pageDefect(t, s, f1.ID, "in p1", "major")
	pageDefect(t, s, f2.ID, "in p2", "major")

	rows, total, err := s.ListDefectsPageScoped("", "", 0, []int64{p1.ID, p2.ID}, "", 1, 50)
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(rows) != 2 {
		t.Fatalf("union: rows=%d total=%d, want 2/2", len(rows), total)
	}
	rows, total, err = s.ListDefectsPageScoped("", "", 0, []int64{p1.ID}, "", 1, 50)
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || rows[0].Title != "in p1" {
		t.Fatalf("single project: rows=%d total=%d, want p1's defect only", len(rows), total)
	}
	rows, total, err = s.ListDefectsPageScoped("", "", 0, nil, "", 1, 50)
	if err != nil {
		t.Fatal(err)
	}
	if total != 0 || len(rows) != 0 {
		t.Fatalf("empty union: rows=%d total=%d, want 0/0 (never all)", len(rows), total)
	}
}

// mustFeaturePage runs ListFeaturesPage, failing the test on error.
func mustFeaturePage(t *testing.T, s *Store, projectID int64, q, status string, page, size int) ([]model.Feature, int64) {
	t.Helper()
	rows, total, err := s.ListFeaturesPage(projectID, q, status, page, size)
	if err != nil {
		t.Fatalf("ListFeaturesPage(%d, %q, %q, %d, %d): %v", projectID, q, status, page, size, err)
	}
	return rows, total
}

// TestListFeaturesPageSliceAndCount: slice/count coherence, the q title LIKE
// with escaping, the status (state column) exact filter, the project scope
// and the fixed updated_at DESC ordering (advancing a feature floats it).
func TestListFeaturesPageSliceAndCount(t *testing.T) {
	s := openMaterialStore(t)
	p := matProject(t, s, "feat-page-proj")
	matFeature(t, s, p, "pay checkout", 0)
	matFeature(t, s, p, "pay refunds", 0)
	matFeature(t, s, p, "site redesign", 0)

	rows, total := mustFeaturePage(t, s, 0, "", "", 1, 2)
	if total != 3 || len(rows) != 2 {
		t.Fatalf("page 1/size 2: rows=%d total=%d, want 2/3", len(rows), total)
	}
	if rows[0].ProjectName != "feat-page-proj" {
		t.Fatalf("project_name projection = %q, want feat-page-proj", rows[0].ProjectName)
	}
	rows, _ = mustFeaturePage(t, s, 0, "", "", 3, 2)
	if len(rows) != 0 {
		t.Fatalf("page beyond range: rows=%d, want 0", len(rows))
	}

	// q LIKE on the title; escaping keeps metacharacters literal.
	_, total = mustFeaturePage(t, s, 0, "pay", "", 1, 50)
	if total != 2 {
		t.Fatalf("q=pay: total=%d, want 2", total)
	}
	matFeature(t, s, p, "pay_webhook", 0)
	_, total = mustFeaturePage(t, s, 0, "pay_", "", 1, 50)
	if total != 1 {
		t.Fatalf("q=pay_ (escaped underscore): total=%d, want 1 (pay_webhook only)", total)
	}

	// status filters on the lifecycle state column.
	matFeature(t, s, p, "spec'd one", 0)
	var feats []model.Feature
	if err := s.DB().Where("title = ?", "spec'd one").Find(&feats).Error; err != nil || len(feats) != 1 {
		t.Fatalf("find spec'd one: %v (%d rows)", err, len(feats))
	}

	// Project scope is a pure filter both shapes.
	other := matProject(t, s, "feat-other-proj")
	matFeature(t, s, other, "elsewhere", 0)
	_, total = mustFeaturePage(t, s, other.ID, "", "", 1, 50)
	if total != 1 {
		t.Fatalf("project scope: total=%d, want 1", total)
	}

	// Advance AFTER the last create so the move is the newest updated_at.
	if err := s.AdvanceFeature(feats[0].ID, "specified", "pm", 1); err != nil {
		t.Fatal(err)
	}
	_, total = mustFeaturePage(t, s, 0, "", "specified", 1, 50)
	if total != 1 {
		t.Fatalf("status=specified: total=%d, want 1", total)
	}
	_, total = mustFeaturePage(t, s, 0, "", "draft", 1, 50)
	if total != 5 {
		t.Fatalf("status=draft: total=%d, want 5", total)
	}

	// updated_at DESC: the just-advanced feature leads the full page.
	rows, _ = mustFeaturePage(t, s, 0, "", "", 1, 50)
	if rows[0].ID != feats[0].ID {
		t.Fatalf("first row = feature %d, want the just-advanced %d (updated_at DESC)", rows[0].ID, feats[0].ID)
	}

	// One clamp spot check (full contract pinned via PageQuery in T1).
	rows, _ = mustFeaturePage(t, s, 0, "", "", 0, 0)
	if len(rows) != 6 {
		t.Fatalf("default clamp: rows=%d, want 6", len(rows))
	}
}

// TestListFeaturesPageScopedUnion: the RBAC variant narrows to the member
// project union and treats an empty union as an empty page.
func TestListFeaturesPageScopedUnion(t *testing.T) {
	s := openMaterialStore(t)
	p1 := matProject(t, s, "fu1")
	p2 := matProject(t, s, "fu2")
	matFeature(t, s, p1, "in p1", 0)
	matFeature(t, s, p2, "in p2", 0)

	rows, total, err := s.ListFeaturesPageScoped([]int64{p1.ID, p2.ID}, "", "", 1, 50)
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(rows) != 2 {
		t.Fatalf("union: rows=%d total=%d, want 2/2", len(rows), total)
	}
	rows, total, err = s.ListFeaturesPageScoped(nil, "", "", 1, 50)
	if err != nil {
		t.Fatal(err)
	}
	if total != 0 || len(rows) != 0 {
		t.Fatalf("empty union: rows=%d total=%d, want 0/0 (never all)", len(rows), total)
	}
}
