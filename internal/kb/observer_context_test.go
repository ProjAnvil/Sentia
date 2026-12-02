package kb

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/ProjAnvil/kbcli/engine"

	"sentia/internal/model"
	"sentia/internal/store"
)

// contextBlockingHook records the context the observer handed it and holds the
// worker so the test can cancel the observer mid-flight.
type contextBlockingHook struct {
	started chan struct{}
	release chan struct{}
	seen    chan context.Context
}

func (h *contextBlockingHook) SyncFiles(ctx context.Context, _, _ int64, _ []KBMaterializedFile) error {
	close(h.started)
	<-h.release
	h.seen <- ctx
	return nil
}

func TestObserverCarriesStartContextToSyncHook(t *testing.T) {
	fx := newMaterializeFixture(t)
	fx.addPRD(t, fx.feature1.ID, 0, "context.md", "context body")
	hook := &contextBlockingHook{
		started: make(chan struct{}),
		release: make(chan struct{}),
		seen:    make(chan context.Context, 1),
	}
	observer := NewObserver(fx.st, func(int64) (string, error) { return fx.root, nil }, hook)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	observer.Start(ctx)
	fx.st.RegisterKBObserver(observer)

	if err := fx.st.CreateTestCase(&model.TestCase{FeatureID: fx.feature1.ID,
		Title: "context case", CreatedAt: store.Now()}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-hook.started:
	case <-time.After(3 * time.Second):
		t.Fatal("observer did not reach the sync hook")
	}
	cancel()
	close(hook.release)
	select {
	case seen := <-hook.seen:
		if !errors.Is(seen.Err(), context.Canceled) {
			t.Fatalf("sync hook context error = %v, want context.Canceled from the observer", seen.Err())
		}
	case <-time.After(3 * time.Second):
		t.Fatal("observer did not report the sync hook context")
	}
}

// TestSchedulerSyncHookPassesContextToEngineUpdate proves shutdown cancellation
// reaches the engine write instead of being replaced by context.Background.
func TestSchedulerSyncHookPassesContextToEngineUpdate(t *testing.T) {
	fx := newMaterializeFixture(t)
	docsRoot := filepath.Join(fx.root, "docs")
	fx.addPRD(t, fx.feature1.ID, 0, "cancel.md", "cancel body")
	files, err := MaterializeFeature(fx.st, docsRoot, fx.feature1.ID)
	if err != nil {
		t.Fatal(err)
	}
	index := model.KBIndex{RootPath: realKBRoot(docsRoot), Kind: "docs", RootProjectID: fx.project.ID}
	if err := fx.st.DB().Create(&index).Error; err != nil {
		t.Fatal(err)
	}
	changed := make([]string, 0, len(files))
	for _, file := range files {
		rel, err := filepath.Rel(docsRoot, file.Path)
		if err != nil {
			t.Fatal(err)
		}
		changed = append(changed, filepath.ToSlash(rel))
	}
	eng := &fakeEngine{}
	eng.setStates(schedulerStatusState("docs", engine.KBReady, changed))
	settings := func(*store.Store, int64) (engine.IndexOptions, engine.QueryOptions, []engine.Issue, error) {
		return engine.IndexOptions{Profile: engine.ProfileLite}, engine.QueryOptions{IntentMode: engine.IntentDeepRAG}, nil, nil
	}
	sched := NewScheduler(fx.st, eng, func(int64) (string, error) { return fx.root, nil }, settings,
		func(*store.Store, int64) ([]engine.KB, error) {
			return []engine.KB{{ID: "docs", Root: docsRoot}}, nil
		})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := NewSchedulerSyncHook(sched).SyncFiles(ctx, fx.project.ID, fx.feature1.ID, files); err == nil {
		t.Fatal("a canceled context must reach the scheduler write")
	}
	if got := eng.lastUpdateContext(); got == nil || !errors.Is(got.Err(), context.Canceled) {
		t.Fatalf("engine Update context = %v, want the canceled caller context", got)
	}
}
