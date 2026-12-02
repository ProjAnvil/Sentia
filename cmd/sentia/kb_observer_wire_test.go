package main

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/ProjAnvil/kbcli/engine"

	"sentia/internal/kb"
	"sentia/internal/model"
	"sentia/internal/store"
)

type kbWireEngine struct {
	mu      sync.Mutex
	states  []engine.KBStatus
	updates int
}

func (e *kbWireEngine) Status(context.Context, []engine.KB, engine.StatusRequest) ([]engine.KBStatus, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]engine.KBStatus(nil), e.states...), nil
}

func (e *kbWireEngine) Update(context.Context, engine.KB, string, string, func(engine.Progress)) (engine.IndexInfo, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.updates++
	return engine.IndexInfo{Chunks: 3, Changed: 1, BuiltAt: time.Now().UTC()}, nil
}

func (e *kbWireEngine) Index(context.Context, engine.KB, engine.IndexOptions, func(engine.Progress)) (engine.IndexInfo, error) {
	return engine.IndexInfo{}, errors.New("manual rebuild is not part of this test")
}

func (e *kbWireEngine) Search(context.Context, engine.SearchRequest) (engine.SearchOutcome, error) {
	return engine.SearchOutcome{}, nil
}

func (e *kbWireEngine) updateCount() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.updates
}

// TestServeWiresPostCommitKBObserver proves the production wiring helper puts
// a real observer on the store: a committed feature write reaches the engine
// through the SyncHook without a scheduler tick or a manual SyncNow.
func TestServeWiresPostCommitKBObserver(t *testing.T) {
	st, err := store.OpenPlain(filepath.Join(t.TempDir(), "wire.db"), nil)
	if err != nil {
		t.Fatalf("OpenPlain: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	project := &model.Project{Key: "P0001", Name: "wire"}
	if err := st.DB().Create(project).Error; err != nil {
		t.Fatalf("create project: %v", err)
	}
	feature := &model.Feature{ProjectID: project.ID, Key: "F0001", Title: "wire feature", State: "draft",
		CreatedAt: store.Now(), UpdatedAt: store.Now()}
	if err := st.CreateFeature(feature); err != nil {
		t.Fatalf("CreateFeature: %v", err)
	}

	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("resolve root: %v", err)
	}
	docsRoot := filepath.Join(root, "docs")
	index := model.KBIndex{RootPath: docsRoot, Kind: "docs", RootProjectID: project.ID}
	if err := st.DB().Create(&index).Error; err != nil {
		t.Fatalf("create docs index: %v", err)
	}
	rootByProject := func(int64) (string, error) { return root, nil }
	settings := func(*store.Store, int64) (engine.IndexOptions, engine.QueryOptions, []engine.Issue, error) {
		return engine.IndexOptions{Profile: engine.ProfileLite}, engine.QueryOptions{IntentMode: engine.IntentDeepRAG}, nil, nil
	}
	eng := &kbWireEngine{states: []engine.KBStatus{{
		KB: "docs", State: engine.KBReady, Changed: []string{"features/F0001/feature.md"},
		Index: engine.IndexInfo{Chunks: 2},
	}}}
	sched := kb.NewScheduler(st, eng, rootByProject, settings,
		func(*store.Store, int64) ([]engine.KB, error) {
			return []engine.KB{{ID: "docs", Root: docsRoot}}, nil
		})

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	startKBPostCommitObserver(st, sched, ctx, rootByProject)

	if err := st.CreateTestCase(&model.TestCase{FeatureID: feature.ID, Title: "wire case", CreatedAt: store.Now()}); err != nil {
		t.Fatalf("CreateTestCase: %v", err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if eng.updateCount() == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := eng.updateCount(); got != 1 {
		t.Fatalf("engine updates = %d, want 1 from the post-commit hook", got)
	}
	pending, err := st.ListPendingKBChanges(10)
	if err != nil {
		t.Fatalf("ListPendingKBChanges: %v", err)
	}
	if len(pending) != 0 {
		t.Errorf("outbox rows after post-commit sync = %d, want 0", len(pending))
	}
}
