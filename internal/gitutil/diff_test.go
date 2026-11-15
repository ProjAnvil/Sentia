// diff_test.go (Task 16 coverage gate): deterministic local-repo tests for the diff
// summary helpers (DiffCommits / LastCommitDiff / IgnorePatterns) plus the remaining
// cheap CloneOrPullCtx branches, lifting the package back over the plan's >=80% bar.
// All fixtures are plain go-git repos under t.TempDir() — no network, no exec of git.
package gitutil

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
)

func writeAndCommit(t *testing.T, wt *git.Worktree, msg string, files map[string]string) plumbing.Hash {
	t.Helper()
	for p, content := range files {
		full := filepath.Join(wt.Filesystem.Root(), filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := wt.Add(p); err != nil {
			t.Fatal(err)
		}
	}
	h, err := wt.Commit(msg, &git.CommitOptions{
		Author: &object.Signature{Name: "t", Email: "t@example.com", When: time.Now()},
	})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// DiffCommits and LastCommitDiff must report per-file +/- line counts over a two-commit
// history: one modified file (a deleted line), one added file, one untouched file.
func TestDiffCommitsAndLastCommitDiff(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "repo")
	repo, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	wt, err := repo.Worktree()
	if err != nil {
		t.Fatal(err)
	}

	h1 := writeAndCommit(t, wt, "first", map[string]string{
		"a.txt": "one\ntwo\n",
		"b.txt": "keep\n",
	})
	// Parentless HEAD: LastCommitDiff compares against the empty tree (both files added).
	head, files, err := LastCommitDiff(dir)
	if err != nil {
		t.Fatalf("LastCommitDiff parentless: %v", err)
	}
	if head != h1.String() {
		t.Fatalf("head = %s, want %s", head, h1)
	}
	if len(files) != 2 {
		t.Fatalf("parentless diff files = %v, want 2 entries", files)
	}

	h2 := writeAndCommit(t, wt, "second", map[string]string{
		"a.txt": "one\n", // drop the second line
		"c.txt": "new\n",
	})

	head, files, err = LastCommitDiff(dir)
	if err != nil {
		t.Fatalf("LastCommitDiff: %v", err)
	}
	if head != h2.String() {
		t.Fatalf("head = %s, want %s", head, h2)
	}
	got := map[string]FileSummary{}
	for _, fs := range files {
		got[fs.Path] = fs
	}
	if len(files) != 2 {
		t.Fatalf("files = %v, want exactly a.txt and c.txt", files)
	}
	if got["a.txt"].Del != 1 || got["a.txt"].Add != 0 {
		t.Fatalf("a.txt summary = %+v, want 1 deletion", got["a.txt"])
	}
	if got["c.txt"].Add != 1 || got["c.txt"].Del != 0 {
		t.Fatalf("c.txt summary = %+v, want 1 addition", got["c.txt"])
	}

	// Same history through the explicit-commit API.
	between, err := DiffCommits(dir, h1.String(), h2.String())
	if err != nil {
		t.Fatalf("DiffCommits: %v", err)
	}
	if len(between) != 2 {
		t.Fatalf("DiffCommits files = %v, want 2 entries", between)
	}
	for _, fs := range between {
		switch fs.Path {
		case "a.txt":
			if fs.Del != 1 || fs.Add != 0 {
				t.Fatalf("DiffCommits a.txt = %+v, want 1 deletion", fs)
			}
		case "c.txt":
			if fs.Add != 1 || fs.Del != 0 {
				t.Fatalf("DiffCommits c.txt = %+v, want 1 addition", fs)
			}
		}
	}

	// Error surfaces: not a repository, and unknown commit hashes.
	if _, err := DiffCommits(t.TempDir(), h1.String(), h2.String()); err == nil {
		t.Fatal("DiffCommits on a non-repo path should error")
	}
	if _, err := DiffCommits(dir, "0000000000000000000000000000000000000000", h2.String()); err == nil {
		t.Fatal("DiffCommits with an unknown from-hash should error")
	}
	if _, err := DiffCommits(dir, h1.String(), "0000000000000000000000000000000000000000"); err == nil {
		t.Fatal("DiffCommits with an unknown to-hash should error")
	}
}

// IgnorePatterns degrades to nil on both a healthy empty-exclude repo and a non-repo path.
func TestIgnorePatternsEmptyAndNonRepo(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "repo")
	if _, err := git.PlainInit(dir, false); err != nil {
		t.Fatal(err)
	}
	if pats := IgnorePatterns(dir); len(pats) != 0 {
		t.Fatalf("IgnorePatterns on a fresh repo = %v, want none", pats)
	}
	if pats := IgnorePatterns(t.TempDir()); pats != nil {
		t.Fatalf("IgnorePatterns on a non-repo = %v, want nil", pats)
	}
}

// EnsureLink on an existing non-link directory must refuse (the readlink error branch:
// EINVAL "not a symlink" is not IsNotExist, so the entry is reported, never replaced).
func TestEnsureLinkOnRegularDirErrors(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "plain")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := EnsureLink(dir, filepath.Join(root, "target")); err == nil {
		t.Fatal("EnsureLink over a regular directory should error")
	}
}

// HeadHash on a repository with no commits has no HEAD to resolve.
func TestHeadHashEmptyRepoErrors(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "repo")
	if _, err := git.PlainInit(dir, false); err != nil {
		t.Fatal(err)
	}
	if _, err := HeadHash(dir); err == nil {
		t.Fatal("HeadHash on an empty repo should error")
	}
}

// CloneOrPullCtx over a local file:// origin: fresh clone (with a token — ignored by the
// local transport, but it exercises the auth wiring), already-up-to-date pull, and a real
// pull that fast-forwards to a commit created after the clone. A clone of a missing
// repository with a live context covers the non-context wrap of the plain clone error.
func TestCloneOrPullLocalLifecycle(t *testing.T) {
	src := filepath.Join(t.TempDir(), "src")
	repo, err := git.PlainInit(src, false)
	if err != nil {
		t.Fatal(err)
	}
	wt, err := repo.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	h1 := writeAndCommit(t, wt, "first", map[string]string{"a.txt": "one\n"})
	h2 := writeAndCommit(t, wt, "second", map[string]string{"a.txt": "one\ntwo\n"})

	clone := filepath.Join(t.TempDir(), "clone")
	if err := CloneOrPullCtx(context.Background(), clone, "file://"+src, "token-ignored-by-file-transport"); err != nil {
		t.Fatalf("clone: %v", err)
	}
	// Pull with nothing new: already-up-to-date is a success.
	if err := CloneOrPull(clone, "file://"+src, "token-ignored-by-file-transport"); err != nil {
		t.Fatalf("up-to-date pull: %v", err)
	}

	// New upstream commit after the clone: the next pull fast-forwards to it.
	h3 := writeAndCommit(t, wt, "third", map[string]string{"a.txt": "one\ntwo\nthree\n"})
	if err := CloneOrPull(clone, "file://"+src, ""); err != nil {
		t.Fatalf("pull with new commit: %v", err)
	}
	got, err := HeadHash(clone)
	if err != nil {
		t.Fatal(err)
	}
	if got != h3.String() {
		t.Fatalf("pulled head = %s, want %s (h1=%s h2=%s)", got, h3, h1, h2)
	}

	// Live context + missing origin: a plain transport error, no context chaining.
	err = CloneOrPullCtx(context.Background(), filepath.Join(t.TempDir(), "nope"), "file://"+filepath.Join(t.TempDir(), "no-such-repo"), "")
	if err == nil {
		t.Fatal("clone of a missing repository should error")
	}
	if strings.Contains(err.Error(), "context deadline exceeded") {
		t.Fatalf("live-context clone error should not chain a context error: %v", err)
	}
}
