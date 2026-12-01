package kb

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"sentia/internal/model"
	"sentia/internal/store"
)

type materializeFixture struct {
	st       *store.Store
	root     string
	project  *model.Project
	repo     *model.Repo
	feature1 *model.Feature
	feature2 *model.Feature
}

func newMaterializeFixture(t *testing.T) *materializeFixture {
	t.Helper()
	st, err := store.OpenPlain(t.TempDir()+"/materialize.db", nil)
	if err != nil {
		t.Fatalf("OpenPlain: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	root := t.TempDir()

	p := &model.Project{Key: "P0001", Name: "Materialize Project"}
	if err := st.DB().Create(p).Error; err != nil {
		t.Fatalf("seed project: %v", err)
	}
	repo := &model.Repo{ProjectID: p.ID, Name: "order-svc"}
	if err := st.DB().Create(repo).Error; err != nil {
		t.Fatalf("seed repo: %v", err)
	}
	newFeature := func(key, title string) *model.Feature {
		f := &model.Feature{ProjectID: p.ID, Key: key, Title: title, State: "draft",
			CreatedAt: store.Now(), UpdatedAt: store.Now()}
		if err := st.DB().Create(f).Error; err != nil {
			t.Fatalf("seed feature %s: %v", key, err)
		}
		return f
	}
	return &materializeFixture{
		st: st, root: root, project: p, repo: repo,
		feature1: newFeature("F0001", "Feature One"),
		feature2: newFeature("F0002", "Feature Two"),
	}
}

func (fx *materializeFixture) addPRD(t *testing.T, featureID int64, id int64, name, body string) *model.PRDDocument {
	t.Helper()
	d := &model.PRDDocument{FeatureID: featureID, OriginalName: name, Ext: "md",
		MimeType: "text/markdown", SHA256: name, Source: "upload", Status: "ready",
		ParsedMarkdown: body, CreatedAt: store.Now(), UpdatedAt: store.Now()}
	if id > 0 {
		d.ID = id
	}
	if err := fx.st.DB().Create(d).Error; err != nil {
		t.Fatalf("seed PRD: %v", err)
	}
	return d
}

func materializeMtimes(t *testing.T, files []KBMaterializedFile) map[string]time.Time {
	t.Helper()
	out := map[string]time.Time{}
	for _, f := range files {
		info, err := os.Stat(f.Path)
		if err != nil {
			t.Fatalf("stat %s: %v", f.Path, err)
		}
		out[f.Path] = info.ModTime()
	}
	return out
}

func TestMaterializeWritesChangedFilesOnly(t *testing.T) {
	fx := newMaterializeFixture(t)
	fx.addPRD(t, fx.feature1.ID, 0, "one.md", "one body")
	fx.addPRD(t, fx.feature2.ID, 0, "two.md", "two body")

	files1, err := MaterializeFeature(fx.st, fx.root, fx.feature1.ID)
	if err != nil {
		t.Fatalf("MaterializeFeature 1: %v", err)
	}
	files2, err := MaterializeFeature(fx.st, fx.root, fx.feature2.ID)
	if err != nil {
		t.Fatalf("MaterializeFeature 2: %v", err)
	}
	before := materializeMtimes(t, append(append([]KBMaterializedFile{}, files1...), files2...))

	time.Sleep(20 * time.Millisecond)
	if err := fx.st.DB().Model(&model.Feature{}).Where("id = ?", fx.feature1.ID).
		Update("title", "Feature One Renamed").Error; err != nil {
		t.Fatalf("change feature: %v", err)
	}
	changed, err := MaterializeFeature(fx.st, fx.root, fx.feature1.ID)
	if err != nil {
		t.Fatalf("MaterializeFeature after change: %v", err)
	}
	after := materializeMtimes(t, append(append([]KBMaterializedFile{}, files1...), files2...))

	for _, f := range files1 {
		if !after[f.Path].After(before[f.Path]) {
			t.Errorf("feature 1 file %s was not rewritten: %v -> %v", f.Path, before[f.Path], after[f.Path])
		}
	}
	for _, f := range files2 {
		if !after[f.Path].Equal(before[f.Path]) {
			t.Errorf("feature 2 file %s was rewritten unexpectedly: %v -> %v", f.Path, before[f.Path], after[f.Path])
		}
	}
	if len(changed) == 0 {
		t.Error("MaterializeFeature returned no files after a content change")
	}
}

func TestMaterializeNoChangeDoesNotWrite(t *testing.T) {
	fx := newMaterializeFixture(t)
	fx.addPRD(t, fx.feature1.ID, 0, "stable.md", "stable body")

	files, err := MaterializeFeature(fx.st, fx.root, fx.feature1.ID)
	if err != nil {
		t.Fatalf("first MaterializeFeature: %v", err)
	}
	time.Sleep(20 * time.Millisecond)
	if _, err := MaterializeFeature(fx.st, fx.root, fx.feature1.ID); err != nil {
		t.Fatalf("second MaterializeFeature: %v", err)
	}
	after := materializeMtimes(t, files)
	for _, f := range files {
		if !after[f.Path].Before(time.Now().Add(-10 * time.Millisecond)) {
			t.Errorf("unchanged file %s was rewritten", f.Path)
		}
	}
	var manifestCount int64
	if err := fx.st.DB().Model(&model.KBMaterialized{}).Where("feature_id = ?", fx.feature1.ID).
		Count(&manifestCount).Error; err != nil {
		t.Fatalf("count manifest: %v", err)
	}
	if manifestCount != int64(len(files)) {
		t.Errorf("manifest rows = %d, want %d", manifestCount, len(files))
	}
}

func TestMaterializeDeletesFilesRemovedFromDatabase(t *testing.T) {
	fx := newMaterializeFixture(t)
	doc := fx.addPRD(t, fx.feature1.ID, 0, "gone.md", "gone body")
	files, err := MaterializeFeature(fx.st, fx.root, fx.feature1.ID)
	if err != nil {
		t.Fatalf("MaterializeFeature: %v", err)
	}
	prdPath := filepath.Join(fx.root, "features", fx.feature1.Key, "prd", fmt.Sprintf("%d.md", doc.ID))
	found := false
	for _, f := range files {
		if f.Path == prdPath {
			found = true
		}
	}
	if !found {
		t.Fatalf("PRD file missing from %+v", files)
	}
	if err := fx.st.DB().Delete(doc).Error; err != nil {
		t.Fatalf("delete PRD: %v", err)
	}
	if _, err := MaterializeFeature(fx.st, fx.root, fx.feature1.ID); err != nil {
		t.Fatalf("MaterializeFeature after delete: %v", err)
	}
	if _, err := os.Stat(prdPath); !os.IsNotExist(err) {
		t.Errorf("deleted PRD file still on disk (stat err %v)", err)
	}
	var n int64
	if err := fx.st.DB().Model(&model.KBMaterialized{}).Where("path = ?", prdPath).Count(&n).Error; err != nil {
		t.Fatalf("count manifest row: %v", err)
	}
	if n != 0 {
		t.Errorf("deleted PRD manifest row still present: %d rows", n)
	}
}

func TestMaterializeSpecsAndPlansOnlyFinal(t *testing.T) {
	fx := newMaterializeFixture(t)
	sr := &model.SystemRequirement{FeatureID: fx.feature1.ID, RepoID: fx.repo.ID, Key: "SR0012", Title: "Retry worker"}
	if err := fx.st.CreateSystemRequirement(sr); err != nil {
		t.Fatalf("create SR: %v", err)
	}
	if _, err := fx.st.SaveSpec(fx.feature1.ID, sr.ID, "reviewing spec"); err != nil {
		t.Fatalf("SaveSpec: %v", err)
	}
	if _, err := fx.st.SaveSpec(fx.feature1.ID, sr.ID, "final spec"); err != nil {
		t.Fatalf("SaveSpec v2: %v", err)
	}
	if err := fx.st.FinalizeSpec(fx.feature1.ID, sr.ID); err != nil {
		t.Fatalf("FinalizeSpec: %v", err)
	}
	if _, err := fx.st.SavePlan(fx.feature1.ID, sr.ID, "reviewing plan"); err != nil {
		t.Fatalf("SavePlan: %v", err)
	}

	files, err := MaterializeFeature(fx.st, fx.root, fx.feature1.ID)
	if err != nil {
		t.Fatalf("MaterializeFeature: %v", err)
	}
	specPath := filepath.Join(fx.root, "features", fx.feature1.Key, "specs", sr.Key+".md")
	planPath := filepath.Join(fx.root, "features", fx.feature1.Key, "plans", sr.Key+".md")
	content, err := os.ReadFile(specPath)
	if err != nil {
		t.Fatalf("read spec file: %v", err)
	}
	if !strings.Contains(string(content), "Spec v2") || !strings.Contains(string(content), "final spec") {
		t.Errorf("spec file must hold the latest final version, got %q", content)
	}
	if _, err := os.Stat(planPath); !os.IsNotExist(err) {
		t.Errorf("reviewing-only plan must not be materialized (stat err %v)", err)
	}
	found := false
	for _, f := range files {
		if f.Path == specPath {
			found = true
		}
	}
	if !found {
		t.Errorf("spec file missing from returned files %+v", files)
	}
}

func TestMaterializeCreatesFeatureDirectoryForFeatureFile(t *testing.T) {
	fx := newMaterializeFixture(t)
	files, err := MaterializeFeature(fx.st, fx.root, fx.feature1.ID)
	if err != nil {
		t.Fatalf("MaterializeFeature: %v", err)
	}
	if len(files) != 1 || !strings.HasSuffix(files[0].Path, filepath.Join("features", fx.feature1.Key, "feature.md")) {
		t.Fatalf("empty feature files = %+v, want only feature.md", files)
	}
	if _, err := os.Stat(filepath.Join(fx.root, "features", fx.feature1.Key)); err != nil {
		t.Errorf("feature directory was not created: %v", err)
	}
}
