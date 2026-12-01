package server

import (
	"os"
	"path/filepath"
	"testing"

	"sentia/internal/store"
)

func TestKBPathsRoots(t *testing.T) {
	st, err := store.OpenPlain(t.TempDir()+"/kb_paths.db", nil)
	if err != nil {
		t.Fatalf("OpenPlain: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	s := &Server{St: st, DataDir: "/data/root"}

	if got, want := s.kbRoot("P0001"), "/data/root/kb/P0001"; got != want {
		t.Errorf("kbRoot = %q, want %q", got, want)
	}
	if got, want := s.docsKBRoot("P0001"), "/data/root/kb/P0001/docs"; got != want {
		t.Errorf("docsKBRoot = %q, want %q", got, want)
	}
}

func TestKBPathsHashIgnoresHiddenFiles(t *testing.T) {
	root := t.TempDir()
	writeKBPathFile(t, root, "a.md", "alpha")
	writeKBPathFile(t, root, "sub/b.md", "beta")
	writeKBPathFile(t, root, ".DS_Store", "junk")
	writeKBPathFile(t, root, ".git/config", "junk")
	writeKBPathFile(t, root, ".kbvec", "junk")

	before, err := HashFolder(root)
	if err != nil {
		t.Fatalf("HashFolder: %v", err)
	}
	writeKBPathFile(t, root, ".DS_Store", "changed junk")
	writeKBPathFile(t, root, ".git/config", "changed junk")
	writeKBPathFile(t, root, ".kbvec", "changed junk")
	afterHidden, err := HashFolder(root)
	if err != nil {
		t.Fatalf("HashFolder after hidden changes: %v", err)
	}
	if afterHidden != before {
		t.Errorf("hidden file changes altered the folder hash: %q -> %q", before, afterHidden)
	}

	writeKBPathFile(t, root, "a.md", "alpha changed")
	afterVisible, err := HashFolder(root)
	if err != nil {
		t.Fatalf("HashFolder after visible change: %v", err)
	}
	if afterVisible == before {
		t.Error("changing a visible file did not alter the folder hash")
	}
}

func TestKBPathsHashOrderIndependent(t *testing.T) {
	first := t.TempDir()
	second := t.TempDir()
	writeKBPathFile(t, first, "b.md", "beta")
	writeKBPathFile(t, first, "a.md", "alpha")
	writeKBPathFile(t, second, "a.md", "alpha")
	writeKBPathFile(t, second, "b.md", "beta")

	h1, err := HashFolder(first)
	if err != nil {
		t.Fatalf("HashFolder first: %v", err)
	}
	h2, err := HashFolder(second)
	if err != nil {
		t.Fatalf("HashFolder second: %v", err)
	}
	if h1 != h2 {
		t.Errorf("hash depends on file creation order: %q vs %q", h1, h2)
	}
}

func writeKBPathFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create parent of %s: %v", rel, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}
