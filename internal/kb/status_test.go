package kb

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ProjAnvil/kbcli/engine"
)

func TestStatusMapEngineStates(t *testing.T) {
	built := time.Date(2026, 12, 1, 10, 30, 0, 0, time.UTC)
	cases := []struct {
		name      string
		state     engine.KBState
		changed   []string
		removed   []string
		want      string
		wantFiles int
	}{
		{"missing", engine.KBMissing, nil, nil, "not_built", 0},
		{"building", engine.KBBuilding, nil, nil, "building", 0},
		{"updating", engine.KBUpdating, nil, nil, "updating", 0},
		{"ready", engine.KBReady, nil, nil, "ready", 0},
		{"ready with changed file", engine.KBReady, []string{"feature.md"}, nil, "has_updates", 1},
		{"ready with removed file", engine.KBReady, nil, []string{"gone.md"}, "has_updates", 1},
		{"changed state", engine.KBState("changed"), []string{"a.md", "b.md"}, nil, "has_updates", 2},
		{"stale", engine.KBStale, nil, nil, "needs_rebuild", 0},
		{"incompatible", engine.KBIncompatible, nil, nil, "needs_rebuild", 0},
		{"failed", engine.KBFailed, nil, nil, "failed", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			states := []engine.KBStatus{{
				KB:      "base-1",
				State:   tc.state,
				Changed: tc.changed,
				Removed: tc.removed,
				Index:   engine.IndexInfo{Chunks: 42, BuiltAt: built},
			}}
			views := MapEngineStatus(states)
			if len(views) != 1 {
				t.Fatalf("views = %d, want 1", len(views))
			}
			view := views[0]
			if view.KB != "base-1" || view.Status != tc.want {
				t.Fatalf("view = %+v, want base-1/%s", view, tc.want)
			}
			if view.Chunks != 42 || !view.BuiltAt.Equal(built) {
				t.Fatalf("chunks/built-at = %d/%v, want 42/%v", view.Chunks, view.BuiltAt, built)
			}
			if view.ChangedFiles != tc.wantFiles {
				t.Fatalf("changed files = %d, want %d", view.ChangedFiles, tc.wantFiles)
			}
		})
	}
}

func TestStatusReconcileMaterialHash(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "feature.md"), []byte("body"), 0o644); err != nil {
		t.Fatalf("write material: %v", err)
	}
	view := KBStatusView{KB: "docs", Status: "ready"}
	if err := ReconcileStatusView(&view, root, "old-hash", "engine failed"); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if view.MaterialHash == "" || view.MaterialHash == "old-hash" {
		t.Fatalf("material hash = %q, want a fresh content hash", view.MaterialHash)
	}
	if view.IndexedHash != "old-hash" || !view.HashMismatch {
		t.Fatalf("indexed hash/mismatch = %q/%v, want old-hash/true", view.IndexedHash, view.HashMismatch)
	}
	if view.LastError != "engine failed" {
		t.Fatalf("last error = %q, want %q", view.LastError, "engine failed")
	}
	before := view.MaterialHash
	if err := os.WriteFile(filepath.Join(root, ".kbvec"), []byte("index"), 0o644); err != nil {
		t.Fatalf("write hidden index: %v", err)
	}
	if err := ReconcileStatusView(&view, root, view.MaterialHash, ""); err != nil {
		t.Fatalf("reconcile again: %v", err)
	}
	if view.MaterialHash != before || view.HashMismatch {
		t.Fatalf("hidden index changed the hash: %q (was %q), mismatch=%v", view.MaterialHash, before, view.HashMismatch)
	}
}
