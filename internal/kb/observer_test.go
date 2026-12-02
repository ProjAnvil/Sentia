package kb

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"sentia/internal/model"
	"sentia/internal/store"
)

type countingSyncHook struct {
	mu    sync.Mutex
	calls int
	files []KBMaterializedFile
	err   error
}

func (h *countingSyncHook) SyncFiles(_ context.Context, projectID, featureID int64, files []KBMaterializedFile) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.calls++
	h.files = files
	return h.err
}

func (h *countingSyncHook) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.calls
}

func waitForObserver(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("observer did not reach the expected state before timeout")
}

func startTestObserver(t *testing.T, st *store.Store, projectID int64, root string, hook SyncHook) *Observer {
	t.Helper()
	resolver := func(id int64) (string, error) {
		if id != projectID {
			return "", errors.New("unknown project")
		}
		return root, nil
	}
	observer := NewObserver(st, resolver, hook)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	observer.Start(ctx)
	return observer
}

func TestObserverDedupesTenEventsIntoOneMaterialization(t *testing.T) {
	fx := newMaterializeFixture(t)
	hook := &countingSyncHook{}
	observer := startTestObserver(t, fx.st, fx.project.ID, fx.root, hook)

	var mu sync.Mutex
	materializations := 0
	observer.materialize = func(st *store.Store, root string, featureID int64) ([]KBMaterializedFile, error) {
		mu.Lock()
		materializations++
		mu.Unlock()
		return MaterializeFeature(st, root, featureID)
	}
	for i := 0; i < 10; i++ {
		observer.OnKnowledgeChanged(store.KBChange{ProjectID: fx.project.ID, Scope: "feature", EntityID: fx.feature1.ID, FeatureID: fx.feature1.ID})
	}
	waitForObserver(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return materializations == 1 && hook.count() == 1
	})
	time.Sleep(30 * time.Millisecond)
	mu.Lock()
	gotMaterializations := materializations
	mu.Unlock()
	if gotMaterializations != 1 {
		t.Errorf("materializations = %d, want 1", gotMaterializations)
	}
	if got := hook.count(); got != 1 {
		t.Errorf("sync hook calls = %d, want 1", got)
	}
}

func TestObserverFailedSyncKeepsOutboxRows(t *testing.T) {
	fx := newMaterializeFixture(t)
	hook := &countingSyncHook{err: errors.New("sync unavailable")}
	observer := startTestObserver(t, fx.st, fx.project.ID, fx.root, hook)

	caseRow := &model.TestCase{FeatureID: fx.feature1.ID, Title: "TC for outbox"}
	if err := fx.st.CreateTestCase(caseRow); err != nil {
		t.Fatalf("CreateTestCase: %v", err)
	}
	observer.OnKnowledgeChanged(store.KBChange{ProjectID: fx.project.ID, Scope: "testcase", EntityID: caseRow.ID, FeatureID: fx.feature1.ID})
	waitForObserver(t, func() bool { return hook.count() == 1 })

	pending, err := fx.st.ListPendingKBChanges(10)
	if err != nil {
		t.Fatalf("ListPendingKBChanges: %v", err)
	}
	if len(pending) == 0 {
		t.Fatal("failed sync removed the outbox rows")
	}
}

func TestObserverNoFileChangesDoesNotCallSync(t *testing.T) {
	fx := newMaterializeFixture(t)
	hook := &countingSyncHook{}
	observer := startTestObserver(t, fx.st, fx.project.ID, fx.root, hook)

	change := store.KBChange{ProjectID: fx.project.ID, Scope: "feature", EntityID: fx.feature1.ID, FeatureID: fx.feature1.ID}
	observer.OnKnowledgeChanged(change)
	waitForObserver(t, func() bool { return hook.count() == 1 })

	observer.OnKnowledgeChanged(change)
	waitForObserver(t, func() bool {
		pending, err := fx.st.ListPendingKBChanges(10)
		return err == nil && len(pending) == 0
	})
	time.Sleep(30 * time.Millisecond)
	if got := hook.count(); got != 1 {
		t.Errorf("sync hook calls after an unchanged materialization = %d, want 1", got)
	}
}

func TestObserverRegisteredOnStoreReceivesWriteEvents(t *testing.T) {
	fx := newMaterializeFixture(t)
	hook := &countingSyncHook{}
	observer := startTestObserver(t, fx.st, fx.project.ID, fx.root, hook)
	fx.st.RegisterKBObserver(observer)

	f := &model.Feature{ProjectID: fx.project.ID, Key: "F0003", Title: "Created through store"}
	if err := fx.st.CreateFeature(f); err != nil {
		t.Fatalf("CreateFeature: %v", err)
	}
	waitForObserver(t, func() bool { return hook.count() == 1 })
}
