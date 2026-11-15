// gitutil_test.go: unit tests for link management (unix symlink / Windows junction) and
// context-aware clone/pull (deadline propagation into go-git transport operations).
package gitutil

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestEnsureLinkCreatesAndIdempotent(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "target")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")

	if err := EnsureLink(link, target); err != nil {
		t.Fatalf("EnsureLink create: %v", err)
	}
	// Resolve both sides fully so the comparison holds on platforms where the
	// temp dir itself sits behind a symlink (macOS /var -> /private/var).
	got, err := filepath.EvalSymlinks(link)
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(target)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("link resolves to %q, want target %q", got, want)
	}

	// Second call with the same target is a no-op (idempotent).
	if err := EnsureLink(link, target); err != nil {
		t.Fatalf("EnsureLink idempotent: %v", err)
	}

	// An existing link pointing elsewhere must not be silently replaced.
	other := filepath.Join(root, "other")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := EnsureLink(link, other); err == nil {
		t.Fatal("EnsureLink with a different target should error")
	}
}

func TestCloneOrPullCtxTimeout(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "repo")
	remote := "file://" + filepath.Join(t.TempDir(), "no-such-repo")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	// Let the deadline lapse before the call so expiry is deterministic.
	time.Sleep(15 * time.Millisecond)
	err := CloneOrPullCtx(ctx, dir, remote, "")
	if err == nil {
		t.Fatal("expired context should fail the clone")
	}
	if !strings.Contains(err.Error(), "deadline") {
		t.Fatalf("error should mention deadline, got: %v", err)
	}
}
