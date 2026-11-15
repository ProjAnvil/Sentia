// storageroot_test.go: the storage.dataDir setting (D7) — storageRoot() resolves the
// effective root for every path-joining consumer (repos dir, scv home, materials.vg):
// no setting = the startup DataDir (identical behavior, e2e constraint); a non-empty
// ABSOLUTE setting wins; relative values fall back (filepath discipline, D8 — a relative
// root would resolve against the process CWD). Per-use consumers re-read the setting on
// every call (hot); the OPEN graph is the exception — its vg path is read at open/reload
// time only and reloadGraph is explicit (the T5 storage migration calls it after moving
// the vg file). Store uses OpenPlain (no vec0 in the test binary, see mcpserver_test.go).
package server

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"sentia/internal/graph"
	"sentia/internal/model"
	"sentia/internal/store"
)

// storageRootFixture builds a Server over a plain store with the startup DataDir dirA and
// a spare root dirB standing in for the configured storage.dataDir target. The graph opens
// a real snapshot under dirA so reloadGraph's re-targeting is observable on disk, and the
// fixture keeps the original *graph.Graph pointer to assert reload never swaps the handle.
func storageRootFixture(t *testing.T) (*Server, *store.Store, *graph.Graph, string, string) {
	t.Helper()
	dirA, dirB := t.TempDir(), t.TempDir()
	st, err := store.OpenPlain(filepath.Join(dirA, "storageroot.db"), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	gr := graph.New(st, filepath.Join(dirA, "materials.vg"))
	t.Cleanup(func() { gr.Close() })
	s := &Server{St: st, DataDir: dirA, G: gr}
	return s, st, gr, dirA, dirB
}

// TestStorageRootDefaultsAndOverride: unset = the startup DataDir (behavior identical to
// pre-D7, the e2e constraint); a non-empty absolute setting wins and is re-read from the
// DB per call; empty clears the override (SetSetting deletes on empty); a relative value
// is ignored — a relative root would resolve against the process CWD (D8 filepath rule).
func TestStorageRootDefaultsAndOverride(t *testing.T) {
	s, st, _, dirA, dirB := storageRootFixture(t)

	if got := s.storageRoot(); got != dirA {
		t.Fatalf("storageRoot() with no setting = %q, want the startup DataDir %q", got, dirA)
	}
	if err := st.SetSetting("storage.dataDir", dirB); err != nil {
		t.Fatal(err)
	}
	if got := s.storageRoot(); got != dirB {
		t.Fatalf("storageRoot() after setting storage.dataDir=%q = %q, want %q", dirB, got, dirB)
	}
	if err := st.SetSetting("storage.dataDir", ""); err != nil {
		t.Fatal(err)
	}
	if got := s.storageRoot(); got != dirA {
		t.Fatalf("storageRoot() after clearing the setting = %q, want %q", got, dirA)
	}
	if err := st.SetSetting("storage.dataDir", filepath.Join("relative", "root")); err != nil {
		t.Fatal(err)
	}
	if got := s.storageRoot(); got != dirA {
		t.Fatalf("storageRoot() with a relative setting = %q, want the fallback %q (only absolute paths override)", got, dirA)
	}
}

// TestStorageRootHotSwap: after the setting changes, every per-use consumer lands under
// the new root with no restart — the repo link (repoLocalPath through repoDir), the scv
// structure home, and the vg path derivation (MaterialsGraphPath). The open graph is NOT
// hot-swapped implicitly: it keeps saving under the old root until the explicit
// reloadGraph, which re-derives the path from storageRoot() and re-targets the SAME graph
// handle (holders — the chatbot bot, main's deferred Close — keep a working graph).
func TestStorageRootHotSwap(t *testing.T) {
	s, st, gr, dirA, dirB := storageRootFixture(t)
	fixture := t.TempDir()
	if err := os.WriteFile(filepath.Join(fixture, "README.md"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	repo := &model.Repo{Name: "hot-swap", URL: fixture}
	if err := st.CreateRepo(repo, ""); err != nil {
		t.Fatal(err)
	}

	// Before the swap everything resolves under the startup DataDir.
	linkA := filepath.Join(dirA, "repos", fmt.Sprintf("%d", repo.ID))
	if got, err := s.repoLocalPath(repo); err != nil || got != linkA {
		t.Fatalf("repoLocalPath before swap = %q, %v (want %q)", got, err, linkA)
	}
	if home, _ := s.scvStructureHome(); home != filepath.Join(dirA, "scv") {
		t.Fatalf("scv home before swap = %q, want %q", home, filepath.Join(dirA, "scv"))
	}
	if got := MaterialsGraphPath(st, dirA); got != filepath.Join(dirA, "materials.vg") {
		t.Fatalf("vg path before swap = %q, want %q", got, filepath.Join(dirA, "materials.vg"))
	}

	// Hot swap: the setting alone re-routes every per-use consumer.
	if err := st.SetSetting("storage.dataDir", dirB); err != nil {
		t.Fatal(err)
	}
	linkB := filepath.Join(dirB, "repos", fmt.Sprintf("%d", repo.ID))
	got, err := s.repoLocalPath(repo)
	if err != nil {
		t.Fatal(err)
	}
	if got != linkB {
		t.Fatalf("repoLocalPath after swap = %q, want %q", got, linkB)
	}
	// The relocated link is a fresh link to the (absolutized) original path, not a copy.
	abs, err := filepath.Abs(fixture)
	if err != nil {
		t.Fatal(err)
	}
	if target, err := os.Readlink(linkB); err != nil || target != abs {
		t.Fatalf("link %q -> %q, %v (want the absolutized original %q)", linkB, target, err, abs)
	}
	if home, _ := s.scvStructureHome(); home != filepath.Join(dirB, "scv") {
		t.Fatalf("scv home after swap = %q, want %q", home, filepath.Join(dirB, "scv"))
	}
	if got := MaterialsGraphPath(st, dirA); got != filepath.Join(dirB, "materials.vg") {
		t.Fatalf("vg path after swap = %q, want %q (the derivation reads the setting, not the startup dir)", got, filepath.Join(dirB, "materials.vg"))
	}

	// The open graph keeps its original vg path after a settings-only change (no implicit
	// hot-swap): a rebuild still saves under dirA.
	s.G.Refresh()
	if _, err := os.Stat(filepath.Join(dirA, "materials.vg")); err != nil {
		t.Fatalf("the open graph abandoned its snapshot after a settings-only change (implicit hot-swap): %v", err)
	}

	// reloadGraph is the explicit switch (the T5 migration calls it after moving the vg
	// file): the path is re-derived from storageRoot() and the reopened graph persists
	// under the new root — with the SAME handle.
	before := s.G
	s.reloadGraph()
	if s.G != before || s.G != gr {
		t.Fatal("reloadGraph swapped the *graph.Graph handle — holders (chatbot bot, main's deferred Close) would strand on a closed graph")
	}
	if got := s.graphPath; got != filepath.Join(dirB, "materials.vg") {
		t.Fatalf("graphPath after reloadGraph = %q, want %q", got, filepath.Join(dirB, "materials.vg"))
	}
	s.G.Refresh()
	if _, err := os.Stat(filepath.Join(dirB, "materials.vg")); err != nil {
		t.Fatalf("the reloaded graph does not save under the new root: %v", err)
	}
	// The reloaded handle still serves queries (rebuilt from SQLite at the new root).
	if nodes, _ := s.G.Stats(); nodes < 1 {
		t.Fatalf("reloaded graph has %d nodes, want the registered repo material", nodes)
	}
	// A reload with the snapshot already present (restart-after-migration shape, plus a
	// pending debounced refresh being dropped) loads the snapshot instead of rebuilding —
	// and the handle stays the same again.
	nodesBefore, _ := s.G.Stats()
	s.touchGraph()
	s.reloadGraph()
	if s.G != before {
		t.Fatal("second reloadGraph swapped the handle")
	}
	if nodes, _ := s.G.Stats(); nodes != nodesBefore {
		t.Fatalf("snapshot reload changed the graph: %d nodes, want %d", nodes, nodesBefore)
	}
}
