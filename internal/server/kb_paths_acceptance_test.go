package server

import (
	"os"
	"path/filepath"
	"testing"

	"sentia/internal/kb"
)

// TestA5HiddenFilesDoNotChangeFolderHash covers acceptance A5: a .DS_Store (or
// any hidden file or directory, including the index itself) leaves both the
// reconciliation hash and the hash-mismatch verdict untouched.
func TestA5HiddenFilesDoNotChangeFolderHash(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.md"), []byte("material"), 0o644); err != nil {
		t.Fatal(err)
	}
	before, err := HashFolder(root)
	if err != nil {
		t.Fatal(err)
	}
	if before == "" {
		t.Fatal("an empty folder hash is not a valid baseline")
	}

	if err := os.WriteFile(filepath.Join(root, ".DS_Store"), []byte("finder junk"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".git", "config"), []byte("[core]"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".kbvec"), []byte("index bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	after, err := HashFolder(root)
	if err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Fatalf("hash after hidden files = %q, want %q", after, before)
	}

	var view kb.KBStatusView
	if err := kb.ReconcileStatusView(&view, root, before, ""); err != nil {
		t.Fatal(err)
	}
	if view.HashMismatch {
		t.Fatal("hidden files must not make the status view report a hash mismatch")
	}

	if err := os.WriteFile(filepath.Join(root, "b.md"), []byte("new material"), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := HashFolder(root)
	if err != nil {
		t.Fatal(err)
	}
	if changed == before {
		t.Fatal("a real material file must change the folder hash")
	}
}
