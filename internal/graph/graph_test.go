// graph_test.go: snapshot lifecycle and rebuild control flow. The snapshot
// paths use a held rebuild callback so load/rebuild/failure branches can be
// driven deterministically; one store-backed test exercises the real build
// and the read surfaces (HasEdge, Impact, Stats) end to end.
package graph

import (
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/projanvil/vectra"

	"sentia/internal/model"
	"sentia/internal/store"
)

// fixtureGraph builds a sealed engine graph with one node per key and saves it
// as a snapshot. The source graph is closed before the path is returned so the
// file alone is the fixture.
func fixtureGraph(t *testing.T, keys ...string) string {
	t.Helper()
	g := vectra.New()
	for _, key := range keys {
		if _, err := g.AddNode(key, "project", map[string]any{"name": key}); err != nil {
			t.Fatal(err)
		}
	}
	if err := g.Seal(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "materials.vg")
	if err := g.SaveFile(path); err != nil {
		t.Fatal(err)
	}
	if err := g.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestNewLoadsSnapshotOnColdStart: when the snapshot is valid New skips the
// store rebuild entirely — the empty store would otherwise produce no nodes.
func TestNewLoadsSnapshotOnColdStart(t *testing.T) {
	snap := fixtureGraph(t, Key("project", 1), Key("project", 2))
	st, err := store.OpenPlain(t.TempDir()+"/graph.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	gr := New(st, snap)
	t.Cleanup(func() { _ = gr.Close() })

	if nodes, edges := gr.Stats(); nodes != 2 || edges != 0 {
		t.Fatalf("Stats() = (%d nodes, %d edges), want (2, 0) from the snapshot", nodes, edges)
	}
}

// TestReopenLoadsValidSnapshot: a valid snapshot is loaded instead of
// rebuilding, and its nodes are immediately queryable through the handle.
func TestReopenLoadsValidSnapshot(t *testing.T) {
	snap := fixtureGraph(t, Key("project", 1), Key("project", 2))
	rebuilds := 0
	gr := &Graph{g: vectra.New(), snap: snap, rebuild: func() (*vectra.Graph, error) {
		rebuilds++
		return nil, errors.New("rebuild must not run for a valid snapshot")
	}}
	t.Cleanup(func() { _ = gr.Close() })

	gr.Reopen(snap)

	if rebuilds != 0 {
		t.Fatalf("rebuild called %d times for a valid snapshot", rebuilds)
	}
	if nodes, edges := gr.Stats(); nodes != 2 || edges != 0 {
		t.Fatalf("Stats() = (%d nodes, %d edges), want (2, 0)", nodes, edges)
	}
	if _, ok := gr.g.NodeByKey(Key("project", 1)); !ok {
		t.Fatal("loaded snapshot is missing project:1")
	}
}

// TestReopenRebuildsCorruptSnapshot: an unreadable snapshot is ignored, the
// rebuild supplies a fresh graph, and the corrupt file is replaced by a valid
// snapshot so the next cold start can load it.
func TestReopenRebuildsCorruptSnapshot(t *testing.T) {
	snap := filepath.Join(t.TempDir(), "materials.vg")
	if err := os.WriteFile(snap, []byte("not a vectra snapshot"), 0o644); err != nil {
		t.Fatal(err)
	}
	fresh := vectra.New()
	if _, err := fresh.AddNode(Key("project", 7), "project", map[string]any{"name": "rebuilt"}); err != nil {
		t.Fatal(err)
	}
	if err := fresh.Seal(); err != nil {
		t.Fatal(err)
	}
	rebuilds := 0
	gr := &Graph{g: vectra.New(), snap: snap, rebuild: func() (*vectra.Graph, error) {
		rebuilds++
		return fresh, nil
	}}
	t.Cleanup(func() { _ = gr.Close() })

	gr.Reopen(snap)

	if rebuilds != 1 {
		t.Fatalf("rebuild calls = %d, want 1", rebuilds)
	}
	if nodes, _ := gr.Stats(); nodes != 1 {
		t.Fatalf("nodes after rebuild = %d, want 1", nodes)
	}
	loaded, err := vectra.LoadFile(snap)
	if err != nil {
		t.Fatalf("corrupt snapshot was not repaired: %v", err)
	}
	defer loaded.Close()
	if got := loaded.NodeCount(); got != 1 {
		t.Fatalf("repaired snapshot nodes = %d, want 1", got)
	}
}

// TestRefreshRebuildFailureKeepsLiveGraph: a failed rebuild logs and returns
// without discarding the graph currently serving reads. No snapshot is written.
func TestRefreshRebuildFailureKeepsLiveGraph(t *testing.T) {
	live := vectra.New()
	if _, err := live.AddNode(Key("project", 1), "project", map[string]any{"name": "live"}); err != nil {
		t.Fatal(err)
	}
	if err := live.Seal(); err != nil {
		t.Fatal(err)
	}
	snap := filepath.Join(t.TempDir(), "materials.vg")
	gr := &Graph{g: live, snap: snap, rebuild: func() (*vectra.Graph, error) {
		return nil, errors.New("rebuild boom")
	}}
	t.Cleanup(func() { _ = gr.Close() })

	gr.Refresh()

	if nodes, _ := gr.Stats(); nodes != 1 {
		t.Fatalf("nodes after failed rebuild = %d, want 1 (live graph kept)", nodes)
	}
	if _, ok := gr.g.NodeByKey(Key("project", 1)); !ok {
		t.Fatal("failed rebuild discarded the live graph")
	}
	if _, err := os.Stat(snap); !os.IsNotExist(err) {
		t.Fatalf("failed rebuild wrote a snapshot: %v", err)
	}
}

// TestReopenRebuildFailureLeavesEmptyGraph: Reopen closes the old graph first;
// when the rebuild then fails the handle stays valid but holds an empty graph.
func TestReopenRebuildFailureLeavesEmptyGraph(t *testing.T) {
	snap := filepath.Join(t.TempDir(), "materials.vg")
	gr := &Graph{g: vectra.New(), snap: snap, rebuild: func() (*vectra.Graph, error) {
		return nil, errors.New("rebuild boom")
	}}
	t.Cleanup(func() { _ = gr.Close() })

	gr.Reopen(snap)

	if nodes, edges := gr.Stats(); nodes != 0 || edges != 0 {
		t.Fatalf("Stats() = (%d nodes, %d edges) after failed rebuild, want (0, 0)", nodes, edges)
	}
}

// TestBuildFromStoreCreatesMaterialEdges: a real SQLite store is rebuilt into
// the graph. Every seeded relation must appear, Impact must traverse both
// directions, and the snapshot written by New must be reloadable.
func TestBuildFromStoreCreatesMaterialEdges(t *testing.T) {
	st, err := store.OpenPlain(t.TempDir()+"/graph.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	p := &model.Project{Name: "Atlas"}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	r := &model.Repo{ProjectID: p.ID, Name: "atlas-core", URL: "/tmp/atlas-core"}
	if err := st.CreateRepo(r, ""); err != nil {
		t.Fatal(err)
	}
	f := &model.Feature{ProjectID: p.ID, Title: "Payments"}
	if err := st.CreateFeature(f); err != nil {
		t.Fatal(err)
	}
	req := &model.Requirement{FeatureID: f.ID, Title: "BR-1"}
	if err := st.DB().Create(req).Error; err != nil {
		t.Fatal(err)
	}
	if err := st.SetRequirementRepos(req.ID, []model.RequirementRepo{{RepoID: r.ID}}); err != nil {
		t.Fatal(err)
	}
	tc := &model.TestCase{FeatureID: f.ID, RequirementID: req.ID, Title: "TC-1"}
	if err := st.CreateTestCase(tc); err != nil {
		t.Fatal(err)
	}

	snap := filepath.Join(t.TempDir(), "materials.vg")
	gr := New(st, snap)
	t.Cleanup(func() { _ = gr.Close() })

	for _, edge := range []struct{ from, to, label string }{
		{Key("repo", r.ID), Key("project", p.ID), LBelongs},
		{Key("feature", f.ID), Key("project", p.ID), LBelongs},
		{Key("feature", f.ID), Key("requirement", req.ID), LHasReq},
		{Key("requirement", req.ID), Key("repo", r.ID), LAttach},
		{Key("testcase", tc.ID), Key("requirement", req.ID), LCovers},
	} {
		if !gr.HasEdge(edge.from, edge.to, edge.label) {
			t.Errorf("missing edge %s --%s--> %s", edge.from, edge.label, edge.to)
		}
	}

	items, err := gr.Impact("requirement", req.ID, 2)
	if err != nil {
		t.Fatal(err)
	}
	// Compare the complete traversal shape: node type/id, reported depth, and
	// the direction that reached it. Vectra's layer 0 is the origin itself
	// (skipped by Impact), so the first hop is reported at depth 2 and the
	// second at depth 3. Order across equal depths is not guaranteed, so the
	// tuples are compared as a set.
	type impactTuple struct {
		typ   string
		id    int64
		depth int
		via   string
	}
	want := map[impactTuple]bool{
		{typ: "repo", id: r.ID, depth: 2, via: "out"}:     true,
		{typ: "project", id: p.ID, depth: 3, via: "out"}:  true,
		{typ: "feature", id: f.ID, depth: 2, via: "in"}:   true,
		{typ: "testcase", id: tc.ID, depth: 2, via: "in"}: true,
	}
	got := make(map[impactTuple]bool, len(items))
	for _, item := range items {
		got[impactTuple{typ: item.Type, id: item.ID, depth: item.Depth, via: item.Via}] = true
	}
	if len(got) != len(want) {
		t.Fatalf("Impact tuples = %v, want %v", got, want)
	}
	for tuple := range want {
		if !got[tuple] {
			t.Errorf("Impact missing %+v: got %v", tuple, got)
		}
	}

	loaded, err := vectra.LoadFile(snap)
	if err != nil {
		t.Fatalf("snapshot written by New is not loadable: %v", err)
	}
	defer loaded.Close()
	if _, ok := loaded.NodeByKey(Key("feature", f.ID)); !ok {
		t.Fatal("snapshot is missing the feature node")
	}
}

// TestRefreshDebouncedCoalescesBursts: rapid requests collapse into one
// rebuild after the debounce window, and Close cancels a pending timer.
func TestRefreshDebouncedCoalescesBursts(t *testing.T) {
	var calls atomic.Int32
	gr := &Graph{g: vectra.New(), rebuild: func() (*vectra.Graph, error) {
		calls.Add(1)
		return vectra.New(), nil
	}}
	gr.RefreshDebounced()
	gr.RefreshDebounced()
	gr.RefreshDebounced()

	// Margins are deliberately wide: a loaded CI runner can delay the timer
	// callback well past the production 300ms window. Waiting until the first
	// callback is observed, then for several times that window, still catches
	// a stray second rebuild without flaking on slow scheduling.
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) && calls.Load() == 0 {
		time.Sleep(5 * time.Millisecond)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("debounced rebuilds = %d, want 1", got)
	}
	time.Sleep(2 * time.Second) // past the window: no extra rebuild
	if got := calls.Load(); got != 1 {
		t.Fatalf("debounced rebuilds after the window = %d, want 1", got)
	}

	gr.RefreshDebounced()
	if err := gr.Close(); err != nil {
		t.Fatal(err)
	}
	pending := calls.Load()
	time.Sleep(2 * time.Second)
	if got := calls.Load(); got != pending {
		t.Fatalf("Close left a pending timer firing: %d -> %d", pending, got)
	}
}

// TestKeyRoundTrip covers the node key helpers, including the malformed-key
// branch where SplitKey finds no separator.
func TestKeyRoundTrip(t *testing.T) {
	if got := Key("feature", 42); got != "feature:42" {
		t.Fatalf("Key(feature, 42) = %q", got)
	}
	typ, id := SplitKey("feature:42")
	if typ != "feature" || id != 42 {
		t.Fatalf("SplitKey(feature:42) = (%q, %d)", typ, id)
	}
	typ, id = SplitKey("no-separator")
	if typ != "no-separator" || id != 0 {
		t.Fatalf("SplitKey(no-separator) = (%q, %d), want (\"no-separator\", 0)", typ, id)
	}
}
