package kb

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/ProjAnvil/kbcli/engine"

	"sentia/internal/model"
	"sentia/internal/store"
)

type projectSyncCall struct {
	projectID int64
	featureID int64
	fileCount int
}

type recordingProjectHook struct {
	mu    sync.Mutex
	calls []projectSyncCall
}

func (h *recordingProjectHook) SyncFiles(projectID, featureID int64, files []KBMaterializedFile) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.calls = append(h.calls, projectSyncCall{projectID: projectID, featureID: featureID, fileCount: len(files)})
	return nil
}

func (h *recordingProjectHook) snapshot() []projectSyncCall {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]projectSyncCall(nil), h.calls...)
}

// TestObserverUsesPerProjectRootResolver proves a committed change is
// materialized under the root of the project that owns the feature, not under
// one process-wide root.
func TestObserverUsesPerProjectRootResolver(t *testing.T) {
	fx := newMaterializeFixture(t)
	rootA := fx.root
	rootB := t.TempDir()

	projectB := &model.Project{Key: "P0002", Name: "Second project"}
	if err := fx.st.DB().Create(projectB).Error; err != nil {
		t.Fatalf("create project B: %v", err)
	}
	featureB := &model.Feature{ProjectID: projectB.ID, Key: "FB", Title: "Second feature",
		State: "draft", CreatedAt: store.Now(), UpdatedAt: store.Now()}
	if err := fx.st.DB().Create(featureB).Error; err != nil {
		t.Fatalf("create feature B: %v", err)
	}
	fx.addPRD(t, fx.feature1.ID, 0, "one.md", "first project body")
	fx.addPRD(t, featureB.ID, 0, "two.md", "second project body")

	hook := &recordingProjectHook{}
	resolver := func(projectID int64) (string, error) {
		if projectID == fx.project.ID {
			return rootA, nil
		}
		if projectID == projectB.ID {
			return rootB, nil
		}
		return "", errors.New("unknown project")
	}
	observer := NewObserver(fx.st, resolver, hook)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	observer.Start(ctx)
	fx.st.RegisterKBObserver(observer)

	updated := *fx.feature1
	updated.Title = "Changed in project A"
	if err := fx.st.UpdateFeature(&updated); err != nil {
		t.Fatalf("UpdateFeature: %v", err)
	}
	if err := fx.st.CreateFeature(featureB); err != nil {
		t.Fatalf("CreateFeature: %v", err)
	}

	waitForObserver(t, func() bool { return len(hook.snapshot()) == 2 })
	calls := hook.snapshot()
	seen := map[int64]int64{}
	for _, call := range calls {
		seen[call.projectID] = call.featureID
	}
	if seen[fx.project.ID] != fx.feature1.ID {
		t.Errorf("project A hook calls = %+v, want feature %d", calls, fx.feature1.ID)
	}
	if seen[projectB.ID] != featureB.ID {
		t.Errorf("project B hook calls = %+v, want feature %d", calls, featureB.ID)
	}
	if !fileExists(filepath.Join(rootA, "docs", "features", "F0001", "feature.md")) {
		t.Error("project A feature was not materialized under its own root")
	}
	if !fileExists(filepath.Join(rootB, "docs", "features", "FB", "feature.md")) {
		t.Error("project B feature was not materialized under its own root")
	}
}

// TestPostCommitObserverSyncsProjectIndexWithoutPoll proves the normal path:
// a store commit reaches the engine through the observer's SyncHook, with no
// scheduler tick and no manual SyncNow call. The outbox remains the crash
// recovery path, not the primary delivery mechanism.
func TestPostCommitObserverSyncsProjectIndexWithoutPoll(t *testing.T) {
	fx := newMaterializeFixture(t)
	docsRoot := filepath.Join(fx.root, "docs")
	fx.addPRD(t, fx.feature1.ID, 0, "one.md", "post-commit body")
	files, err := MaterializeFeature(fx.st, docsRoot, fx.feature1.ID)
	if err != nil {
		t.Fatalf("MaterializeFeature: %v", err)
	}
	index := model.KBIndex{RootPath: realKBRoot(docsRoot), Kind: "docs", RootProjectID: fx.project.ID}
	if err := fx.st.DB().Create(&index).Error; err != nil {
		t.Fatalf("create docs index: %v", err)
	}

	eng := &fakeEngine{}
	changed := make([]string, 0, len(files))
	for _, file := range files {
		rel, err := filepath.Rel(docsRoot, file.Path)
		if err != nil {
			t.Fatal(err)
		}
		changed = append(changed, filepath.ToSlash(rel))
	}
	eng.setStates(schedulerStatusState("docs", engine.KBReady, changed))
	settings := func(*store.Store, int64) (engine.IndexOptions, engine.QueryOptions, []engine.Issue, error) {
		return engine.IndexOptions{Profile: engine.ProfileLite}, engine.QueryOptions{IntentMode: engine.IntentDeepRAG}, nil, nil
	}
	resolver := func(int64) (string, error) { return fx.root, nil }
	sched := NewScheduler(fx.st, eng, resolver, settings,
		func(*store.Store, int64) ([]engine.KB, error) {
			return []engine.KB{{ID: "docs", Root: docsRoot}}, nil
		})

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	observer := NewObserver(fx.st, resolver, NewSchedulerSyncHook(sched))
	observer.Start(ctx)
	fx.st.RegisterKBObserver(observer)

	if err := fx.st.CreateTestCase(&model.TestCase{FeatureID: fx.feature1.ID, Title: "post-commit case",
		CreatedAt: store.Now()}); err != nil {
		t.Fatalf("CreateTestCase: %v", err)
	}

	waitForObserver(t, func() bool {
		updates, _, _ := eng.counts()
		return updates == 1
	})
	pending, err := fx.st.ListPendingKBChanges(10)
	if err != nil {
		t.Fatalf("ListPendingKBChanges: %v", err)
	}
	if len(pending) != 0 {
		t.Errorf("outbox rows after post-commit sync = %d, want 0", len(pending))
	}
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
