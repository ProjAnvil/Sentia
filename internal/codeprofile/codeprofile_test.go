package codeprofile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/projanvil/vectra"
)

// buildVG writes a two-node one-edge snapshot through the same vectra
// pin the engine's loader uses, so Load reads exactly what scv run
// would have produced.
func buildVG(t *testing.T, path string) {
	t.Helper()
	g := vectra.New()
	_ = g.Batch(func(g *vectra.Graph) {
		_, _ = g.AddNode("f:main.go", "File", map[string]any{"lang": "go"})
		_, _ = g.AddNode("t:Server", "Type", map[string]any{"lang": "go"})
		_, _ = g.AddEdge("f:main.go", "t:Server", "DECLARES", nil)
	})
	if err := g.SaveFile(path); err != nil {
		t.Fatal(err)
	}
}

func TestSummarize(t *testing.T) {
	home := t.TempDir()
	if _, err := Summarize(home, 7); !errors.Is(err, ErrNotBuilt) {
		t.Fatalf("missing graph: %v", err)
	}
	dir := filepath.Join(home, "analysis", "r7")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	buildVG(t, filepath.Join(dir, "structure.vg"))
	if !Exists(home, 7) {
		t.Fatal("Exists should report the snapshot")
	}
	sum, err := Summarize(home, 7)
	if err != nil {
		t.Fatalf("summarize: %v", err)
	}
	if sum.Nodes != 2 || sum.Edges != 1 {
		t.Fatalf("counts: %+v", sum)
	}
}

// writeMeta writes the engine-shaped metadata sidecar with the given
// last_analyzed_commit (the one key Status/AnalyzedCommit consume).
func writeMeta(t *testing.T, home string, repoID int64, commit string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir(home, repoID), metadataFile),
		[]byte(fmt.Sprintf(`{"last_analyzed_commit":%q,"scv_version":"2.0"}`, commit)), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestStatus(t *testing.T) {
	home := t.TempDir()
	dir7 := filepath.Join(home, "analysis", "r7")
	if err := os.MkdirAll(dir7, 0o755); err != nil {
		t.Fatal(err)
	}
	buildVG(t, filepath.Join(dir7, "structure.vg"))

	tests := []struct {
		name string
		// setup mutates the metadata sidecar before the probe.
		setup func(t *testing.T)
		head  string
		want  string
	}{
		// Repo 8 has no snapshot at all (the none case needs its own dir).
		{"snapshot, empty head is weak fresh", func(t *testing.T) { writeMeta(t, home, 7, "abc") }, "", StatusFresh},
		{"commit matches head", func(t *testing.T) { writeMeta(t, home, 7, "abc") }, "abc", StatusFresh},
		{"commit differs from head", func(t *testing.T) { writeMeta(t, home, 7, "old") }, "abc", StatusStale},
		{"metadata absent, head known", func(t *testing.T) {
			// The previous row left a sidecar in dir7; removing it is what
			// makes this row exercise the file-missing branch instead of
			// re-proving the mismatch above.
			if err := os.Remove(filepath.Join(dir7, metadataFile)); err != nil {
				t.Fatal(err)
			}
		}, "abc", StatusStale},
		{"metadata unparseable, head known", func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(dir7, metadataFile), []byte("{not json"), 0o644); err != nil {
				t.Fatal(err)
			}
		}, "abc", StatusStale},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.setup(t)
			if got := Status(home, 7, tt.head); got != tt.want {
				t.Fatalf("Status(head=%q) = %q, want %q", tt.head, got, tt.want)
			}
		})
	}
	if got := Status(home, 8, "abc"); got != StatusNone {
		t.Fatalf("Status(no snapshot) = %q, want %q", got, StatusNone)
	}
	// Pin AnalyzedCommit itself: on the missing sidecar the ReadFile error
	// path must yield "" (the unparseable row above left a file behind, so
	// remove it first), and a known commit round-trips.
	if err := os.Remove(filepath.Join(dir7, metadataFile)); err != nil {
		t.Fatal(err)
	}
	if got := AnalyzedCommit(home, 7); got != "" {
		t.Fatalf("AnalyzedCommit(no sidecar) = %q, want empty", got)
	}
	writeMeta(t, home, 7, "c0ffee")
	if got := AnalyzedCommit(home, 7); got != "c0ffee" {
		t.Fatalf("AnalyzedCommit = %q, want c0ffee", got)
	}
}

// buildDumpVG writes a richer snapshot: a named File node, an unnamed Type
// node and two differently-labeled edges, so Dump must surface keys,
// labels, the props["name"] projection and per-edge labels.
func buildDumpVG(t *testing.T, path string) {
	t.Helper()
	g := vectra.New()
	_ = g.Batch(func(g *vectra.Graph) {
		_, _ = g.AddNode("f:main.go", "File", map[string]any{"name": "main.go"})
		_, _ = g.AddNode("t:Server", "Type", nil)
		_, _ = g.AddNode("p:handler", "Func", map[string]any{"name": "handler"})
		_, _ = g.AddEdge("f:main.go", "t:Server", "DECLARES", nil)
		_, _ = g.AddEdge("p:handler", "t:Server", "RECEIVES", nil)
	})
	if err := g.SaveFile(path); err != nil {
		t.Fatal(err)
	}
}

func TestDump(t *testing.T) {
	home := t.TempDir()
	if _, err := Dump(home, 7); !errors.Is(err, ErrNotBuilt) {
		t.Fatalf("missing graph: %v", err)
	}
	dir7 := filepath.Join(home, "analysis", "r7")
	if err := os.MkdirAll(dir7, 0o755); err != nil {
		t.Fatal(err)
	}
	buildDumpVG(t, filepath.Join(dir7, "structure.vg"))

	dump, err := Dump(home, 7)
	if err != nil {
		t.Fatalf("dump: %v", err)
	}
	if len(dump.Nodes) != 3 || len(dump.Edges) != 2 {
		t.Fatalf("dump sizes: nodes=%d edges=%d, want 3/2", len(dump.Nodes), len(dump.Edges))
	}
	byKey := map[string]DumpNode{}
	for _, n := range dump.Nodes {
		byKey[n.Key] = n
	}
	if n := byKey["f:main.go"]; n.Label != "File" || n.Name != "main.go" {
		t.Fatalf("file node = %+v, want label=File name=main.go", n)
	}
	if n := byKey["t:Server"]; n.Label != "Type" || n.Name != "" {
		t.Fatalf("unnamed node = %+v, want label=Type and no name", n)
	}
	got := map[string]DumpEdge{}
	for _, e := range dump.Edges {
		got[e.Src+"-"+e.Dst] = e
	}
	if e := got["f:main.go-t:Server"]; e.Label != "DECLARES" {
		t.Fatalf("edge f->t = %+v, want label DECLARES with key endpoints", e)
	}
	if e := got["p:handler-t:Server"]; e.Label != "RECEIVES" {
		t.Fatalf("edge p->t = %+v, want label RECEIVES", e)
	}
}

func TestDumpUnreadable(t *testing.T) {
	home := t.TempDir()
	dir7 := filepath.Join(home, "analysis", "r7")
	if err := os.MkdirAll(dir7, 0o755); err != nil {
		t.Fatal(err)
	}
	// A truncated/garbage snapshot stands in for engine version skew:
	// present on disk, rejected by the loader — Dump must pass it through
	// (never ErrNotBuilt) so the server maps it to the 502 code.
	if err := os.WriteFile(filepath.Join(dir7, "structure.vg"), []byte("VGX\x00garbage"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Dump(home, 7); err == nil || errors.Is(err, ErrNotBuilt) {
		t.Fatalf("unreadable snapshot: %v, want a non-ErrNotBuilt error", err)
	}
}
