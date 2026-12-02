package kb

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ProjAnvil/kbcli/engine"
	"github.com/projanvil/langchain-golang/core/language"

	"sentia/internal/agenttools"
	"sentia/internal/model"
	"sentia/internal/store"
)

// heldRealEngine is one real kbcli engine whose writer calls can be paused
// before they reach the engine. Search is never paused: it goes straight to
// the same engine instance, so a concurrent retrieval proves the published
// version is readable while Index or Update owns the writer lock.
type heldRealEngine struct {
	*engine.Engine
	indexHold     chan struct{}
	indexStarted  chan struct{}
	updateHold    chan struct{}
	updateStarted chan struct{}
}

func newHeldRealEngine(eng *engine.Engine) *heldRealEngine {
	return &heldRealEngine{
		Engine:        eng,
		indexHold:     make(chan struct{}),
		indexStarted:  make(chan struct{}, 1),
		updateHold:    make(chan struct{}),
		updateStarted: make(chan struct{}, 1),
	}
}

func (e *heldRealEngine) Index(ctx context.Context, kb engine.KB, opts engine.IndexOptions, progress func(engine.Progress)) (engine.IndexInfo, error) {
	e.indexStarted <- struct{}{}
	<-e.indexHold
	return e.Engine.Index(ctx, kb, opts, progress)
}

func (e *heldRealEngine) Update(ctx context.Context, kb engine.KB, target, sourceTag string, progress func(engine.Progress)) (engine.IndexInfo, error) {
	e.updateStarted <- struct{}{}
	<-e.updateHold
	return e.Engine.Update(ctx, kb, target, sourceTag, progress)
}

func (e *heldRealEngine) releaseIndex()  { close(e.indexHold) }
func (e *heldRealEngine) releaseUpdate() { close(e.updateHold) }

type concurrencyFixture struct {
	st       *store.Store
	project  *model.Project
	rootFn   func(string) string
	docsRoot string
	kb       engine.KB
	row      model.KBIndex
}

func newConcurrencyFixture(t *testing.T) *concurrencyFixture {
	t.Helper()
	st, err := store.OpenPlain(t.TempDir()+"/concurrency.db", nil)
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
	project := &model.Project{Key: "PCON", Name: "Concurrency"}
	if err := st.DB().Create(project).Error; err != nil {
		t.Fatal(err)
	}
	rootFn := func(string) string { return storage }
	kbs, err := KBsForProject(st, rootFn, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(kbs) != 1 || kbs[0].ID != "docs" {
		t.Fatalf("KBs = %+v, want the docs KB", kbs)
	}
	row := model.KBIndex{}
	if err := st.DB().Where("kind = ? AND root_project_id = ?", "docs", project.ID).First(&row).Error; err != nil {
		t.Fatal(err)
	}
	if err := st.DB().Model(&model.KBIndex{}).Where("id = ?", row.ID).Update("status", StatusReady).Error; err != nil {
		t.Fatal(err)
	}
	return &concurrencyFixture{st: st, project: project, rootFn: rootFn, docsRoot: docsRoot, kb: kbs[0], row: row}
}

func (fx *concurrencyFixture) service(eng SearchEngine) *Service {
	return NewService(fx.st, eng, fx.rootFn,
		func() (language.ChatModel, error) { return &stubChatModel{}, nil })
}

func (fx *concurrencyFixture) scheduler(eng EngineAPI) *Scheduler {
	settings := func(*store.Store, int64) (engine.IndexOptions, engine.QueryOptions, []engine.Issue, error) {
		return engine.IndexOptions{Profile: engine.ProfileLite},
			engine.QueryOptions{IntentMode: engine.IntentDeepRAG, CondenseEnabled: engine.Bool(false)}, nil, nil
	}
	kbs := func(*store.Store, int64) ([]engine.KB, error) { return []engine.KB{fx.kb}, nil }
	return NewScheduler(fx.st, eng, func(int64) (string, error) { return fx.rootFn(""), nil }, settings, kbs)
}

func assertPublishedHits(t *testing.T, res agenttools.KBSearchResult, want ...string) {
	t.Helper()
	if len(res.Outcome.Hits) == 0 {
		t.Fatalf("published hits = %+v, want evidence", res.Outcome.Hits)
	}
	var text string
	for _, hit := range res.Outcome.Hits {
		text += hit.Text + "\n"
	}
	for _, marker := range want {
		if !strings.Contains(text, marker) {
			t.Fatalf("published hits = %q, want %q", text, marker)
		}
	}
}

// TestA3RealEngineRebuildDoesNotBlockRetrieval covers acceptance A3: with one
// real engine held inside Index, 32 Service.Search calls still read a complete
// published version, and the new version appears only after release.
func TestA3RealEngineRebuildDoesNotBlockRetrieval(t *testing.T) {
	fx := newConcurrencyFixture(t)
	real, err := engine.Open(engine.Options{AllowDownload: false})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = real.Close() }()
	if _, err := real.Index(context.Background(), fx.kb, engine.IndexOptions{Profile: engine.ProfileLite}, nil); err != nil {
		t.Fatalf("initial Index: %v", err)
	}
	held := newHeldRealEngine(real)
	sched := fx.scheduler(held)
	svc := fx.service(held)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go sched.Start(ctx)

	if err := os.WriteFile(filepath.Join(fx.docsRoot, "a.md"), []byte("# A\nnew version\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := sched.Rebuild(ctx, fx.project.ID, -fx.row.ID, 99); err != nil {
		t.Fatalf("Rebuild: %v", err)
	}
	select {
	case <-held.indexStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("rebuild never reached the held real Index")
	}

	const n = 32
	var wg sync.WaitGroup
	errs := make(chan error, n)
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			res, err := svc.Search(ctx, fx.project.ID, 0, "version", "en")
			if err != nil {
				errs <- err
				return
			}
			var text string
			for _, hit := range res.Outcome.Hits {
				text += hit.Text + "\n"
			}
			if !strings.Contains(text, "old version") || !strings.Contains(text, "stable content") || strings.Contains(text, "new version") {
				errs <- fmt.Errorf("search during rebuild = %q, want the complete old version", text)
			}
		}()
	}
	began := time.Now()
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("search during rebuild: %v", err)
	}
	if elapsed := time.Since(began); elapsed > time.Second {
		t.Fatalf("%d searches waited %v on the rebuild writer", n, elapsed)
	}

	held.releaseIndex()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var row model.KBIndex
		if err := fx.st.DB().Where("id = ?", fx.row.ID).First(&row).Error; err == nil && row.Status == StatusReady {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	res, err := svc.Search(ctx, fx.project.ID, 0, "version", "en")
	if err != nil {
		t.Fatalf("search after rebuild: %v", err)
	}
	assertPublishedHits(t, res, "new version", "stable content")
}

// TestA13RealEngineUpdateDoesNotBlockRetrieval covers acceptance A13: one
// changed file is applied while searches keep reading the complete published
// version from the same real engine instance.
func TestA13RealEngineUpdateDoesNotBlockRetrieval(t *testing.T) {
	fx := newConcurrencyFixture(t)
	real, err := engine.Open(engine.Options{AllowDownload: false})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = real.Close() }()
	if _, err := real.Index(context.Background(), fx.kb, engine.IndexOptions{Profile: engine.ProfileLite}, nil); err != nil {
		t.Fatalf("initial Index: %v", err)
	}
	held := newHeldRealEngine(real)
	sched := fx.scheduler(held)
	svc := fx.service(held)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := os.WriteFile(filepath.Join(fx.docsRoot, "a.md"), []byte("# A\nnew version\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := sched.SyncNow(ctx, fx.project.ID)
		done <- err
	}()
	select {
	case <-held.updateStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("the changed file never reached the held real Update")
	}

	began := time.Now()
	res, err := svc.Search(ctx, fx.project.ID, 0, "version", "en")
	if err != nil {
		t.Fatalf("search during update: %v", err)
	}
	if elapsed := time.Since(began); elapsed > time.Second {
		t.Fatalf("search waited %v on the update writer", elapsed)
	}
	assertPublishedHits(t, res, "old version", "stable content")

	held.releaseUpdate()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("SyncNow: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("held Update did not finish")
	}
	res, err = svc.Search(ctx, fx.project.ID, 0, "version", "en")
	if err != nil {
		t.Fatalf("search after update: %v", err)
	}
	assertPublishedHits(t, res, "new version", "stable content")
}
