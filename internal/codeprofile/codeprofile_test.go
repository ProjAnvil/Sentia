package codeprofile

import (
	"errors"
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
