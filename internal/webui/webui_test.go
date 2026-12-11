// webui_test.go: guard the embed set against stale build residue and missing
// Vite output roots. internal/server/server.go calls fs.Sub(webui.FS, "dist"),
// so every embedded path must keep that prefix.
package webui

import (
	"io/fs"
	"strings"
	"testing"
)

func TestEmbedHasNoNestedDist(t *testing.T) {
	err := fs.WalkDir(FS, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == "dist/dist" || strings.HasPrefix(path, "dist/dist/") {
			t.Errorf("stale nested build directory embedded: %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestEmbedHasViteRoots(t *testing.T) {
	for _, p := range []string{"dist/index.html", "dist/assets", "dist/cmaps", "dist/vditor"} {
		if _, err := fs.Stat(FS, p); err != nil {
			t.Errorf("missing embedded Vite output %s: %v", p, err)
		}
	}
}
