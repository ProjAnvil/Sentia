package kbengine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ProjAnvil/kbcli/engine"
	"github.com/projanvil/langchain-golang/core/language"

	"sentia/internal/kb"
	"sentia/internal/model"
	"sentia/internal/store"
)

// heldEngine pauses one writer call on a real kbcli engine. Searches go
// straight through to that same engine, so R5 observes the real published
// version while a rebuild or update owns the writer.
type heldEngine struct {
	*engine.Engine
	indexHold     chan struct{}
	indexStarted  chan struct{}
	updateHold    chan struct{}
	updateStarted chan struct{}
}

func newHeldEngine(eng *engine.Engine) *heldEngine {
	return &heldEngine{
		Engine:        eng,
		indexHold:     make(chan struct{}),
		indexStarted:  make(chan struct{}, 1),
		updateHold:    make(chan struct{}),
		updateStarted: make(chan struct{}, 1),
	}
}

func (e *heldEngine) Index(ctx context.Context, kb engine.KB, opts engine.IndexOptions, progress func(engine.Progress)) (engine.IndexInfo, error) {
	e.indexStarted <- struct{}{}
	<-e.indexHold
	return e.Engine.Index(ctx, kb, opts, progress)
}

func (e *heldEngine) Update(ctx context.Context, kb engine.KB, target, sourceTag string, progress func(engine.Progress)) (engine.IndexInfo, error) {
	e.updateStarted <- struct{}{}
	<-e.updateHold
	return e.Engine.Update(ctx, kb, target, sourceTag, progress)
}

func (e *heldEngine) releaseIndex()  { close(e.indexHold) }
func (e *heldEngine) releaseUpdate() { close(e.updateHold) }

func realRedlineFixture(t *testing.T) (*store.Store, int64, engine.KB, model.KBIndex, func(string) string, *heldEngine, *kb.Service, *kb.Scheduler) {
	t.Helper()
	st, err := store.OpenPlain(t.TempDir()+"/r5-real.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	storage := t.TempDir()
	docsRoot := filepath.Join(storage, "docs")
	if err := os.MkdirAll(docsRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docsRoot, "a.md"), []byte("# A\nold version\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docsRoot, "b.md"), []byte("# B\nstable content\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	project := &model.Project{Key: "PR5", Name: "R5 real"}
	if err := st.DB().Create(project).Error; err != nil {
		t.Fatal(err)
	}
	rootFn := func(string) string { return storage }
	kbs, err := kb.KBsForProject(st, rootFn, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(kbs) != 1 {
		t.Fatalf("KBs = %+v, want the docs KB", kbs)
	}
	var row model.KBIndex
	if err := st.DB().Where("kind = ? AND root_project_id = ?", "docs", project.ID).First(&row).Error; err != nil {
		t.Fatal(err)
	}
	if err := st.DB().Model(&model.KBIndex{}).Where("id = ?", row.ID).Update("status", kb.StatusReady).Error; err != nil {
		t.Fatal(err)
	}

	real, err := engine.Open(engine.Options{AllowDownload: false})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = real.Close() })
	if _, err := real.Index(context.Background(), kbs[0], engine.IndexOptions{Profile: engine.ProfileLite}, nil); err != nil {
		t.Fatalf("initial Index: %v", err)
	}
	held := newHeldEngine(real)
	settings := func(*store.Store, int64) (engine.IndexOptions, engine.QueryOptions, []engine.Issue, error) {
		return engine.IndexOptions{Profile: engine.ProfileLite},
			engine.QueryOptions{CondenseEnabled: engine.Bool(false)}, nil, nil
	}
	kbsFn := func(*store.Store, int64) ([]engine.KB, error) { return kbs, nil }
	sched := kb.NewScheduler(st, held, func(int64) (string, error) { return storage, nil }, settings, kbsFn)
	svc := kb.NewService(st, held, rootFn, func() (language.ChatModel, error) { return &redlineModel{}, nil })
	return st, project.ID, kbs[0], row, rootFn, held, svc, sched
}

// TestR5ConcurrentUpdateRebuildAndSearch covers red line R5 with a real
// engine: one KB is held open by a rebuild and then an update while
// Service.Search keeps reading the complete published version. No fake
// searcher or ignored write remains.
func TestR5ConcurrentUpdateRebuildAndSearch(t *testing.T) {
	st, projectID, kbRow, indexRow, _, held, svc, sched := realRedlineFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go sched.Start(ctx)

	if err := sched.Rebuild(ctx, projectID, -indexRow.ID, 1); err != nil {
		t.Fatal(err)
	}
	select {
	case <-held.indexStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("rebuild did not reach the held real writer")
	}
	done := make(chan struct{})
	go func() {
		res, err := svc.Search(context.Background(), projectID, 0, "version", "en")
		if err != nil || len(res.Outcome.Hits) == 0 {
			return
		}
		var text string
		for _, hit := range res.Outcome.Hits {
			text += hit.Text + "\n"
		}
		if strings.Contains(text, "old version") && strings.Contains(text, "stable content") {
			close(done)
		}
	}()
	select {
	case <-done:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("Service.Search waited for the real rebuild")
	}
	held.releaseIndex()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var row model.KBIndex
		if err := st.DB().Where("id = ?", indexRow.ID).First(&row).Error; err == nil && row.Status == kb.StatusReady {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	if err := os.WriteFile(filepath.Join(kbRow.Root, "a.md"), []byte("# A\nnew version\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	updated := make(chan error, 1)
	go func() {
		_, err := sched.SyncNow(ctx, projectID)
		updated <- err
	}()
	select {
	case <-held.updateStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("update did not reach the held real writer")
	}
	searched := make(chan struct{})
	go func() {
		res, err := svc.Search(context.Background(), projectID, 0, "version", "en")
		if err != nil {
			return
		}
		var text string
		for _, hit := range res.Outcome.Hits {
			text += hit.Text + "\n"
		}
		if strings.Contains(text, "old version") && strings.Contains(text, "stable content") {
			close(searched)
		}
	}()
	select {
	case <-searched:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("Service.Search waited for the real update")
	}
	held.releaseUpdate()
	select {
	case err := <-updated:
		if err != nil {
			t.Fatalf("SyncNow: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("held update did not finish")
	}
	var row model.KBIndex
	if err := st.DB().Where("id = ?", indexRow.ID).First(&row).Error; err != nil {
		t.Fatal(err)
	}
	if row.Status != kb.StatusReady || row.BuiltAt.IsZero() {
		t.Fatalf("index row = %+v, want a complete published version", row)
	}
}
