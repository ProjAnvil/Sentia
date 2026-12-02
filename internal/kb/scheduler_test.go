package kb

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/ProjAnvil/kbcli/engine"

	"sentia/internal/model"
	"sentia/internal/store"
)

// fakeEngine records writes so the scheduler's "no change, no write" contract
// is observable. Index can be held open to prove a rebuild never blocks a
// concurrent search.
type fakeEngine struct {
	mu           sync.Mutex
	states       []engine.KBStatus
	updates      int
	indexes      int
	searches     int
	updateCtx    context.Context
	blockIndex   chan struct{}
	indexStarted chan struct{}
}

func (f *fakeEngine) Status(context.Context, []engine.KB, engine.StatusRequest) ([]engine.KBStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]engine.KBStatus(nil), f.states...), nil
}

func (f *fakeEngine) Update(ctx context.Context, _ engine.KB, _, _ string, _ func(engine.Progress)) (engine.IndexInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.updateCtx = ctx
	if err := ctx.Err(); err != nil {
		return engine.IndexInfo{}, err
	}
	f.updates++
	return engine.IndexInfo{Chunks: 7, Changed: 1, BuiltAt: time.Now().UTC()}, nil
}

func (f *fakeEngine) lastUpdateContext() context.Context {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.updateCtx
}

func (f *fakeEngine) Index(context.Context, engine.KB, engine.IndexOptions, func(engine.Progress)) (engine.IndexInfo, error) {
	f.mu.Lock()
	f.indexes++
	if f.indexStarted != nil {
		close(f.indexStarted)
		f.indexStarted = nil
	}
	block := f.blockIndex
	f.mu.Unlock()
	if block != nil {
		<-block
	}
	return engine.IndexInfo{Chunks: 9}, nil
}

func (f *fakeEngine) Search(context.Context, engine.SearchRequest) (engine.SearchOutcome, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.searches++
	return engine.SearchOutcome{}, nil
}

func (f *fakeEngine) counts() (updates, indexes, searches int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.updates, f.indexes, f.searches
}

func (f *fakeEngine) holdIndex(block chan struct{}) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.blockIndex = block
	f.indexStarted = make(chan struct{})
}

func (f *fakeEngine) releaseIndex() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.blockIndex != nil {
		close(f.blockIndex)
		f.blockIndex = nil
	}
}

func (f *fakeEngine) started() chan struct{} {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.indexStarted
}

func (f *fakeEngine) setStates(states ...engine.KBStatus) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.states = states
}

// schedulerFixture wires a store, a base/index pair and programmable engine.
func schedulerFixture(t *testing.T) (*Scheduler, *fakeEngine, *store.Store, int64, string, engine.KB) {
	t.Helper()
	st, err := store.OpenPlain(t.TempDir()+"/scheduler.db", nil)
	if err != nil {
		t.Fatalf("OpenPlain: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("resolve root: %v", err)
	}
	index := model.KBIndex{RootPath: root, Kind: "user", RootProjectID: 7}
	if err := st.DB().Create(&index).Error; err != nil {
		t.Fatalf("create index: %v", err)
	}
	base := model.KBBase{ProjectID: 7, IndexID: index.ID, Name: "scv", Origin: "manual"}
	if err := st.DB().Create(&base).Error; err != nil {
		t.Fatalf("create base: %v", err)
	}

	eng := &fakeEngine{}
	kb := engine.KB{ID: "base-" + itoa64ForTest(base.ID), Root: root}
	settings := func(*store.Store, int64) (engine.IndexOptions, engine.QueryOptions, []engine.Issue, error) {
		return engine.IndexOptions{Profile: engine.ProfileLite}, engine.QueryOptions{
			IntentMode: engine.IntentDeepRAG,
		}, nil, nil
	}
	rootOf := func(int64) (string, error) { return root, nil }
	kbs := func(*store.Store, int64) ([]engine.KB, error) { return []engine.KB{kb}, nil }
	sched := NewScheduler(st, eng, rootOf, settings, kbs)
	return sched, eng, st, base.ID, root, kb
}

func itoa64ForTest(v int64) string {
	return strconv.FormatInt(v, 10)
}

func schedulerStatusState(kbID string, state engine.KBState, changed []string) engine.KBStatus {
	return engine.KBStatus{KB: kbID, State: state, Changed: changed, Index: engine.IndexInfo{Chunks: 5}}
}

func TestSchedulerNoUpdateWithoutChange(t *testing.T) {
	sched, eng, st, _, _, kb := schedulerFixture(t)
	eng.setStates(schedulerStatusState(kb.ID, engine.KBReady, nil))

	result, err := sched.SyncNow(context.Background(), 7)
	if err != nil {
		t.Fatalf("SyncNow: %v", err)
	}
	if result.Updates != 0 {
		t.Fatalf("updates = %d, want 0 for an unchanged KB", result.Updates)
	}
	updates, _, _ := eng.counts()
	if updates != 0 {
		t.Fatalf("engine.Update calls = %d, want 0", updates)
	}
	var row model.KBIndex
	if err := st.DB().First(&row).Error; err != nil {
		t.Fatal(err)
	}
	if row.SyncedAt != nil {
		t.Fatalf("unchanged KB must not be stamped as synced")
	}
}

func TestSchedulerUpdatesOneChangedFile(t *testing.T) {
	sched, eng, st, _, _, kb := schedulerFixture(t)
	eng.setStates(schedulerStatusState(kb.ID, engine.KBReady, []string{"feature.md"}))

	result, err := sched.SyncNow(context.Background(), 7)
	if err != nil {
		t.Fatalf("SyncNow: %v", err)
	}
	if result.Updates != 1 {
		t.Fatalf("updates = %d, want 1", result.Updates)
	}
	updates, indexes, _ := eng.counts()
	if updates != 1 || indexes != 0 {
		t.Fatalf("engine calls update/index = %d/%d, want 1/0", updates, indexes)
	}
	var row model.KBIndex
	if err := st.DB().First(&row).Error; err != nil {
		t.Fatal(err)
	}
	if row.SyncedAt == nil || row.Status != "ready" {
		t.Fatalf("index row after update = %+v, want synced ready row", row)
	}
}

func TestSchedulerConfigChangeMarksNeedsRebuild(t *testing.T) {
	sched, eng, st, _, _, kb := schedulerFixture(t)
	eng.setStates(schedulerStatusState(kb.ID, engine.KBStale, nil))

	result, err := sched.SyncNow(context.Background(), 7)
	if err != nil {
		t.Fatalf("SyncNow: %v", err)
	}
	if result.NeedsRebuild != 1 {
		t.Fatalf("needs rebuild = %d, want 1", result.NeedsRebuild)
	}
	updates, indexes, _ := eng.counts()
	if updates != 0 || indexes != 0 {
		t.Fatalf("engine calls update/index = %d/%d, want 0/0 on config change", updates, indexes)
	}
	var row model.KBIndex
	if err := st.DB().First(&row).Error; err != nil {
		t.Fatal(err)
	}
	if row.Status != "needs_rebuild" {
		t.Fatalf("index status = %q, want needs_rebuild", row.Status)
	}
}

func TestSchedulerRebuildDoesNotBlockSearch(t *testing.T) {
	sched, eng, st, baseID, _, _ := schedulerFixture(t)
	eng.holdIndex(make(chan struct{}))
	defer eng.releaseIndex()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go sched.Start(ctx)

	start := time.Now()
	if err := sched.Rebuild(ctx, 7, baseID, 99); err != nil {
		t.Fatalf("Rebuild: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 200*time.Millisecond {
		t.Fatalf("Rebuild waited %v for the writer, want a queue-only return", elapsed)
	}
	select {
	case <-eng.started():
	case <-time.After(2 * time.Second):
		t.Fatal("manual rebuild never reached engine.Index")
	}

	done := make(chan error, 1)
	go func() {
		_, err := eng.Search(ctx, engine.SearchRequest{})
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Search during rebuild: %v", err)
		}
	case <-time.After(200 * time.Millisecond):
		t.Fatal("search waited for the rebuild writer")
	}

	var logs []model.AuditLog
	if err := st.DB().Where("action = ?", "kb.rebuild").Find(&logs).Error; err != nil {
		t.Fatal(err)
	}
	// The audit is written when the queued rebuild finishes; unblock and wait
	// for it before checking.
	eng.releaseIndex()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if err := st.DB().Where("action = ?", "kb.rebuild").Find(&logs).Error; err != nil {
			t.Fatal(err)
		}
		if len(logs) > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal(errors.New("kb.rebuild audit was not written"))
}

// TestSchedulerSyncNowOnlyProcessesTargetProjectChanges is the RED case for the
// project-scoped outbox: a sync of project A must not materialize or acknowledge
// outbox rows that belong to project B.
func TestSchedulerSyncNowOnlyProcessesTargetProjectChanges(t *testing.T) {
	st, err := store.OpenPlain(t.TempDir()+"/scoped_sync.db", nil)
	if err != nil {
		t.Fatalf("OpenPlain: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	projectA := &model.Project{Key: "PA", Name: "Project A"}
	projectB := &model.Project{Key: "PB", Name: "Project B"}
	for _, p := range []*model.Project{projectA, projectB} {
		if err := st.DB().Create(p).Error; err != nil {
			t.Fatalf("create project: %v", err)
		}
	}
	featureA := &model.Feature{ProjectID: projectA.ID, Key: "FA", Title: "Feature A", State: "draft",
		CreatedAt: store.Now(), UpdatedAt: store.Now()}
	featureB := &model.Feature{ProjectID: projectB.ID, Key: "FB", Title: "Feature B", State: "draft",
		CreatedAt: store.Now(), UpdatedAt: store.Now()}
	for _, f := range []*model.Feature{featureA, featureB} {
		if err := st.DB().Create(f).Error; err != nil {
			t.Fatalf("create feature: %v", err)
		}
	}

	rootA := filepath.Join(t.TempDir(), "a")
	rootB := filepath.Join(t.TempDir(), "b")
	docsA := filepath.Join(rootA, "docs")
	docsB := filepath.Join(rootB, "docs")
	for _, root := range []string{docsA, docsB} {
		index := model.KBIndex{RootPath: realKBRoot(root), Kind: "docs", RootProjectID: 0}
		if root == docsA {
			index.RootProjectID = projectA.ID
		} else {
			index.RootProjectID = projectB.ID
		}
		if err := st.DB().Create(&index).Error; err != nil {
			t.Fatalf("create docs index: %v", err)
		}
	}

	// Raw INSERT mirrors the pre-fix schema and keeps the test independent of
	// the store helper while the project column is being introduced.
	for _, f := range []*model.Feature{featureA, featureB} {
		projectID := f.ProjectID
		if err := st.DB().Exec(`INSERT INTO app_kb_changes(scope, entity_id, feature_id, changed_at, project_id)
			VALUES(?,?,?,?,?)`, "feature", f.ID, f.ID, store.Now(), projectID).Error; err != nil {
			t.Fatalf("insert outbox row: %v", err)
		}
	}

	eng := &fakeEngine{}
	eng.setStates()
	settings := func(*store.Store, int64) (engine.IndexOptions, engine.QueryOptions, []engine.Issue, error) {
		return engine.IndexOptions{Profile: engine.ProfileLite}, engine.QueryOptions{IntentMode: engine.IntentDeepRAG}, nil, nil
	}
	rootOf := func(projectID int64) (string, error) {
		switch projectID {
		case projectA.ID:
			return rootA, nil
		case projectB.ID:
			return rootB, nil
		default:
			return "", errors.New("unknown project")
		}
	}
	kbs := func(st *store.Store, projectID int64) ([]engine.KB, error) {
		root, err := rootOf(projectID)
		if err != nil {
			return nil, err
		}
		return []engine.KB{{ID: "docs", Root: filepath.Join(root, "docs")}}, nil
	}
	sched := NewScheduler(st, eng, rootOf, settings, kbs)

	if _, err := sched.SyncNow(context.Background(), projectA.ID); err != nil {
		t.Fatalf("SyncNow(project A): %v", err)
	}

	var rowB model.KBChange
	if err := st.DB().Where("feature_id = ?", featureB.ID).First(&rowB).Error; err != nil {
		t.Fatalf("read project B outbox row: %v", err)
	}
	if rowB.ProcessedAt != nil {
		t.Errorf("project B outbox row was processed by a project A sync")
	}
	if _, err := os.Stat(filepath.Join(docsA, "features", "FB")); !os.IsNotExist(err) {
		t.Errorf("project B feature folder was written under project A docs root (stat error %v)", err)
	}
	if _, err := os.Stat(filepath.Join(docsA, "features", "FA")); err != nil {
		t.Errorf("project A feature folder was not materialized: %v", err)
	}
}

// TestProjectIDsIncludeDocsOnlyAndPendingChangeProjects covers the tick list:
// a project with only a docs index, or only an unprocessed change, must still
// be polled. Otherwise a docs-only project never gets its index updated.
func TestProjectIDsIncludeDocsOnlyAndPendingChangeProjects(t *testing.T) {
	sched, _, st, _, _, _ := schedulerFixture(t)

	docsRoot := filepath.Join(t.TempDir(), "other", "docs")
	docsIndex := model.KBIndex{RootPath: realKBRoot(docsRoot), Kind: "docs", RootProjectID: 8}
	if err := st.DB().Create(&docsIndex).Error; err != nil {
		t.Fatalf("create docs index: %v", err)
	}
	if err := st.DB().Exec(`INSERT INTO app_kb_changes(scope, entity_id, feature_id, changed_at, project_id)
		VALUES('feature', 9, 9, ?, 9)`, time.Now().UTC()).Error; err != nil {
		t.Fatalf("insert pending change: %v", err)
	}

	ids := sched.projectIDs()
	want := map[int64]bool{7: true, 8: true, 9: true}
	if len(ids) != len(want) {
		t.Fatalf("projectIDs = %v, want %v", ids, want)
	}
	for _, id := range ids {
		if !want[id] {
			t.Errorf("projectIDs = %v, unexpected project %d", ids, id)
		}
	}
}
