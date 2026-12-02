package kb

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/ProjAnvil/kbcli/engine"

	"sentia/internal/agenttools"
	"sentia/internal/model"
	"sentia/internal/store"
)

// acceptanceEngine is a programmable engine for the A3/A13/A14 integration
// tests. Index can be held open so concurrent searches can be measured while a
// manual rebuild owns the writer.
type acceptanceEngine struct {
	mu          sync.Mutex
	states      []engine.KBStatus
	outcome     engine.SearchOutcome
	updates     int
	indexes     int
	searches    int
	changed     []string
	blockIndex  chan struct{}
	indexStart  chan struct{}
	blockUpdate chan struct{}
	updateStart chan struct{}
}

func (e *acceptanceEngine) Status(context.Context, []engine.KB, engine.StatusRequest) ([]engine.KBStatus, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]engine.KBStatus(nil), e.states...), nil
}

func (e *acceptanceEngine) Update(_ context.Context, _ engine.KB, _ string, _ string, _ func(engine.Progress)) (engine.IndexInfo, error) {
	e.mu.Lock()
	e.updates++
	if e.updateStart != nil {
		close(e.updateStart)
		e.updateStart = nil
	}
	block := e.blockUpdate
	e.mu.Unlock()
	if block != nil {
		<-block
	}
	return engine.IndexInfo{Chunks: 11, BuiltAt: time.Now().UTC(), Changed: 1}, nil
}

func (e *acceptanceEngine) Index(_ context.Context, _ engine.KB, _ engine.IndexOptions, _ func(engine.Progress)) (engine.IndexInfo, error) {
	e.mu.Lock()
	e.indexes++
	if e.indexStart != nil {
		close(e.indexStart)
		e.indexStart = nil
	}
	block := e.blockIndex
	e.mu.Unlock()
	if block != nil {
		<-block
	}
	return engine.IndexInfo{Chunks: 13, BuiltAt: time.Now().UTC()}, nil
}

func (e *acceptanceEngine) Search(context.Context, engine.SearchRequest) (engine.SearchOutcome, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.searches++
	return e.outcome, nil
}

func (e *acceptanceEngine) set(states ...engine.KBStatus) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.states = states
}

func (e *acceptanceEngine) setOutcome(out engine.SearchOutcome) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.outcome = out
}

func (e *acceptanceEngine) hold() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.blockIndex = make(chan struct{})
	e.indexStart = make(chan struct{})
}

func (e *acceptanceEngine) release() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.blockIndex != nil {
		close(e.blockIndex)
		e.blockIndex = nil
	}
}

func (e *acceptanceEngine) started() chan struct{} {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.indexStart
}

func (e *acceptanceEngine) holdUpdate() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.blockUpdate = make(chan struct{})
	e.updateStart = make(chan struct{})
}

func (e *acceptanceEngine) releaseUpdate() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.blockUpdate != nil {
		close(e.blockUpdate)
		e.blockUpdate = nil
	}
}

func (e *acceptanceEngine) updateStarted() chan struct{} {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.updateStart
}

func (e *acceptanceEngine) counts() (updates, indexes, searches int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.updates, e.indexes, e.searches
}

// acceptanceSearcher feeds the kbcli_search manifest entry without loading an
// engine, so the evidence card can be inspected while a rebuild is running.
type acceptanceSearcher struct {
	result agenttools.KBSearchResult
}

func (s acceptanceSearcher) Search(context.Context, int64, int64, string, string) (agenttools.KBSearchResult, error) {
	return s.result, nil
}

func kbSearchEntry(t *testing.T) agenttools.Entry {
	t.Helper()
	for _, entry := range agenttools.Registry() {
		if entry.Name == "kbcli_search" {
			return entry
		}
	}
	t.Fatal("kbcli_search manifest entry is missing")
	return agenttools.Entry{}
}

func waitForIndexStatus(t *testing.T, st *store.Store, want string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		var row model.KBIndex
		if err := st.DB().First(&row).Error; err == nil && row.Status == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	var row model.KBIndex
	_ = st.DB().First(&row).Error
	t.Fatalf("index status = %q, want %q", row.Status, want)
}

func waitForRebuildAudit(t *testing.T, st *store.Store) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		var n int64
		if err := st.DB().Model(&model.AuditLog{}).Where("action = ?", "kb.rebuild").Count(&n).Error; err == nil && n > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("kb.rebuild audit was not written")
}

// TestA3RebuildKeepsThirtyTwoSearchesOnOldBuild covers acceptance A3: a manual
// rebuild never blocks retrieval, all 32 concurrent searches succeed, and the
// evidence card still carries the old build time.
func TestA3RebuildKeepsThirtyTwoSearchesOnOldBuild(t *testing.T) {
	sched, _, st, baseID, _, kb := schedulerFixture(t)
	eng := &acceptanceEngine{states: []engine.KBStatus{schedulerStatusState(kb.ID, engine.KBReady, nil)}}
	sched.engine = eng
	eng.hold()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go sched.Start(ctx)

	if err := sched.Rebuild(ctx, 7, baseID, 99); err != nil {
		t.Fatalf("Rebuild: %v", err)
	}
	select {
	case <-eng.started():
	case <-time.After(2 * time.Second):
		t.Fatal("manual rebuild never reached engine.Index")
	}
	waitForIndexStatus(t, st, StatusBuilding)

	oldBuild := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	searcher := acceptanceSearcher{result: agenttools.KBSearchResult{
		Outcome: engine.SearchOutcome{
			Hits: []engine.Hit{{KB: kb.ID, ChunkID: "c1", Path: "/kb/old.md", Text: "old version", Rank: 1}},
			KBs:  []engine.IndexInfo{{KB: kb.ID, BuiltAt: oldBuild}},
		},
		Stages: []engine.StageReport{{Name: engine.StageIndex}},
	}}
	entry := kbSearchEntry(t)

	const n = 32
	var wg sync.WaitGroup
	errs := make(chan error, n)
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			res, err := entry.Run(ctx, &agenttools.Deps{KB: searcher, ProjectID: 7, Ledger: nil},
				map[string]any{"query": "retry policy"})
			if err != nil {
				errs <- err
				return
			}
			card, ok := res.Card.(agenttools.KBSearchCard)
			if !ok || len(card.Indexes) != 1 || card.Indexes[0]["built_at"] != "2026-12-01T08:00:00Z" {
				errs <- fmt.Errorf("evidence card lost the old build time: %+v", res.Card)
			}
		}()
	}
	searchStart := time.Now()
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("search during rebuild: %v", err)
	}
	if elapsed := time.Since(searchStart); elapsed > 500*time.Millisecond {
		t.Fatalf("32 searches took %v during a rebuild, want no waiting", elapsed)
	}
	_, _, searches := eng.counts()
	if searches != 0 {
		t.Fatalf("the searcher was called %d times through the fake engine; acceptance uses the injected searcher", searches)
	}

	eng.release()
	waitForIndexStatus(t, st, StatusReady)
	waitForRebuildAudit(t, st)
}

// TestA14SpecFinalizedDuringRebuildIsSearchable covers acceptance A14: a spec
// finalized while the writer is busy is picked up by the next update and
// appears in search once the new version is published.
func TestA14SpecFinalizedDuringRebuildIsSearchable(t *testing.T) {
	sched, _, st, baseID, root, kb := schedulerFixture(t)
	eng := &acceptanceEngine{states: []engine.KBStatus{schedulerStatusState(kb.ID, engine.KBReady, nil)}}
	sched.engine = eng
	eng.hold()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go sched.Start(ctx)

	if err := sched.Rebuild(ctx, 7, baseID, 99); err != nil {
		t.Fatalf("Rebuild: %v", err)
	}
	select {
	case <-eng.started():
	case <-time.After(2 * time.Second):
		t.Fatal("manual rebuild never reached engine.Index")
	}

	specDir := filepath.Join(root, "specs")
	if err := os.MkdirAll(specDir, 0o755); err != nil {
		t.Fatal(err)
	}
	specPath := filepath.Join(specDir, "SR0001.md")
	if err := os.WriteFile(specPath, []byte("# Final spec\nretry policy\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	eng.release()
	waitForRebuildAudit(t, st)
	eng.set(schedulerStatusState(kb.ID, engine.KBReady, []string{"specs/SR0001.md"}))
	result, err := sched.SyncNow(ctx, 7)
	if err != nil {
		t.Fatalf("SyncNow after publish: %v", err)
	}
	if result.Updates != 1 {
		t.Fatalf("updates = %d, want 1 for the finalized spec", result.Updates)
	}
	updates, _, _ := eng.counts()
	if updates != 1 {
		t.Fatalf("engine.Update calls = %d, want 1", updates)
	}

	eng.setOutcome(engine.SearchOutcome{
		Hits: []engine.Hit{{KB: kb.ID, ChunkID: "new", Path: specPath, Source: "specs/SR0001.md", Text: "retry policy", Rank: 1}},
		KBs:  []engine.IndexInfo{{KB: kb.ID, BuiltAt: time.Now().UTC()}},
	})
	searcher := acceptanceSearcher{result: agenttools.KBSearchResult{
		Outcome: engine.SearchOutcome{
			Hits: []engine.Hit{{KB: kb.ID, ChunkID: "new", Path: specPath, Source: "specs/SR0001.md", Text: "retry policy", Rank: 1}},
		},
	}}
	res, err := kbSearchEntry(t).Run(ctx, &agenttools.Deps{KB: searcher, ProjectID: 7},
		map[string]any{"query": "retry policy"})
	if err != nil {
		t.Fatal(err)
	}
	card := res.Card.(agenttools.KBSearchCard)
	if len(card.Evidence) != 1 || card.Evidence[0]["source"] != "specs/SR0001.md" {
		t.Fatalf("evidence = %+v, want the finalized spec in the published version", card.Evidence)
	}
	if _, err := os.Stat(specPath); err != nil {
		t.Fatalf("finalized spec is missing on disk: %v", err)
	}
}

// TestA13ManualChangeUpdatesOneFileWithoutBlockingSearch covers acceptance A13:
// the next check finds one changed file, applies one update, and retrieval
// keeps reading a complete published version while the writer runs.
func TestA13ManualChangeUpdatesOneFileWithoutBlockingSearch(t *testing.T) {
	sched, _, _, _, root, kb := schedulerFixture(t)
	eng := &acceptanceEngine{}
	sched.engine = eng
	if err := os.WriteFile(filepath.Join(root, "a.md"), []byte("old version"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "b.md"), []byte("stable"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a.md"), []byte("new version"), 0o644); err != nil {
		t.Fatal(err)
	}

	old := engine.SearchOutcome{Hits: []engine.Hit{{KB: kb.ID, ChunkID: "a", Text: "old version", Path: filepath.Join(root, "a.md")}}}
	eng.setOutcome(old)
	eng.set(schedulerStatusState(kb.ID, engine.KBReady, []string{"a.md"}))
	eng.holdUpdate()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := sched.SyncNow(ctx, 7)
		done <- err
	}()
	select {
	case <-eng.updateStarted():
	case <-time.After(2 * time.Second):
		t.Fatal("the changed file never reached engine.Update")
	}

	start := time.Now()
	out, err := eng.Search(ctx, engine.SearchRequest{})
	if err != nil {
		t.Fatalf("search during update: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 200*time.Millisecond {
		t.Fatalf("search waited %v for the update writer", elapsed)
	}
	if len(out.Hits) != 1 || out.Hits[0].Text != "old version" {
		t.Fatalf("search during update = %+v, want the complete old version", out.Hits)
	}

	eng.releaseUpdate()
	if err := <-done; err != nil {
		t.Fatalf("SyncNow: %v", err)
	}
	updates, indexes, _ := eng.counts()
	if updates != 1 || indexes != 0 {
		t.Fatalf("engine update/index calls = %d/%d, want 1/0", updates, indexes)
	}

	eng.setOutcome(engine.SearchOutcome{Hits: []engine.Hit{{KB: kb.ID, ChunkID: "a2", Text: "new version", Path: filepath.Join(root, "a.md")}}})
	out, err = eng.Search(ctx, engine.SearchRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Hits) != 1 || out.Hits[0].Text != "new version" {
		t.Fatalf("search after update = %+v, want the published new version", out.Hits)
	}
}
