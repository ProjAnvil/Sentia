package kb

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/ProjAnvil/kbcli/engine"

	"sentia/internal/model"
	"sentia/internal/store"
)

// TestA4FeatureChangeOnlyRegeneratesItsFolder covers acceptance A4: a feature
// write lands in the outbox, the next sync materializes only that feature's
// folder and asks kbcli to update only its files.
func TestA4FeatureChangeOnlyRegeneratesItsFolder(t *testing.T) {
	fx := newMaterializeFixture(t)
	docsRoot := filepath.Join(fx.root, "docs")
	fx.addPRD(t, fx.feature1.ID, 0, "one.md", "one body")
	fx.addPRD(t, fx.feature2.ID, 0, "two.md", "two body")

	files1, err := MaterializeFeature(fx.st, docsRoot, fx.feature1.ID)
	if err != nil {
		t.Fatal(err)
	}
	files2, err := MaterializeFeature(fx.st, docsRoot, fx.feature2.ID)
	if err != nil {
		t.Fatal(err)
	}
	before1 := materializeMtimes(t, files1)
	before2 := materializeMtimes(t, files2)

	var feature model.Feature
	if err := fx.st.DB().Where("id = ?", fx.feature1.ID).First(&feature).Error; err != nil {
		t.Fatal(err)
	}
	feature.Title = "Feature One Renamed"
	if err := fx.st.UpdateFeature(&feature); err != nil {
		t.Fatalf("UpdateFeature: %v", err)
	}
	var changes []model.KBChange
	if err := fx.st.DB().Where("feature_id = ?", fx.feature1.ID).Find(&changes).Error; err != nil {
		t.Fatal(err)
	}
	if len(changes) == 0 {
		t.Fatal("the feature write did not create an outbox row")
	}
	foundUnprocessed := false
	for _, change := range changes {
		if change.ProcessedAt == nil {
			foundUnprocessed = true
		}
	}
	if !foundUnprocessed {
		t.Fatalf("outbox rows = %+v, want an unprocessed change", changes)
	}

	index := model.KBIndex{RootPath: realKBRoot(docsRoot), Kind: "docs", RootProjectID: fx.project.ID}
	if err := fx.st.DB().Create(&index).Error; err != nil {
		t.Fatal(err)
	}
	eng := &acceptanceEngine{}
	settings := func(*store.Store, int64) (engine.IndexOptions, engine.QueryOptions, []engine.Issue, error) {
		return engine.IndexOptions{Profile: engine.ProfileLite}, engine.QueryOptions{IntentMode: engine.IntentDeepRAG}, nil, nil
	}
	rootOf := func(int64) (string, error) { return fx.root, nil }
	kbs := func(*store.Store, int64) ([]engine.KB, error) {
		return []engine.KB{{ID: "docs", Root: docsRoot}}, nil
	}
	sched := NewScheduler(fx.st, eng, rootOf, settings, kbs)

	changed := make([]string, 0, len(files1))
	for _, file := range files1 {
		rel, err := filepath.Rel(docsRoot, file.Path)
		if err != nil {
			t.Fatal(err)
		}
		changed = append(changed, filepath.ToSlash(rel))
	}
	eng.set(schedulerStatusState("docs", engine.KBReady, changed))
	result, err := sched.SyncNow(context.Background(), fx.project.ID)
	if err != nil {
		t.Fatalf("SyncNow: %v", err)
	}
	updates, indexes, _ := eng.counts()
	if result.Updates != 1 || updates != 1 || indexes != 0 {
		t.Fatalf("updates/indexes = %d/%d, engine calls = %d/%d, want one Update and no Index",
			result.Updates, indexes, updates, indexes)
	}
	if result.Files != len(changed) {
		t.Fatalf("changed files = %d, want %d", result.Files, len(changed))
	}
	for _, file := range files1 {
		info, err := os.Stat(file.Path)
		if err != nil {
			t.Fatal(err)
		}
		if !info.ModTime().After(before1[file.Path]) {
			t.Errorf("changed feature file %s was not regenerated", file.Path)
		}
	}
	for _, file := range files2 {
		info, err := os.Stat(file.Path)
		if err != nil {
			t.Fatal(err)
		}
		if !info.ModTime().Equal(before2[file.Path]) {
			t.Errorf("untouched feature file %s was regenerated", file.Path)
		}
	}
	for _, change := range changes {
		var row model.KBChange
		if err := fx.st.DB().Where("id = ?", change.ID).First(&row).Error; err != nil {
			t.Fatal(err)
		}
		if row.ProcessedAt == nil {
			t.Errorf("outbox row %d was left unprocessed after the sync", row.ID)
		}
	}
}
