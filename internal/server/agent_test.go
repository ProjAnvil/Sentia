// agent_test.go: unit tests for plugin install rev resolution (T14 review fix).
// store.Open is unusable in the test binary because of the vec0 migration and Store fields are
// unexported, so a database-backed Server cannot be built in this package to exercise the
// full HTTP stack; therefore resolvePluginRev / cloneRegistryTemp are tested directly (rev
// normalization, HEAD resolution, temp-dir concurrency uniqueness); the handler-side 400/502 mapping and response echo are covered by a local serve smoke test (see the task report).
package server

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"

	"sentia/internal/model"
)

// mustMarketplaceRepo initializes under dir a local git repo with a commit containing
// .claude-plugin/marketplace.json (acting as the registry source) and returns its HEAD hash.
func mustMarketplaceRepo(t *testing.T, dir string) string {
	t.Helper()
	repo, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatalf("PlainInit: %v", err)
	}
	wt, err := repo.Worktree()
	if err != nil {
		t.Fatalf("Worktree: %v", err)
	}
	mp := filepath.Join(dir, ".claude-plugin", "marketplace.json")
	if err := os.MkdirAll(filepath.Dir(mp), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	manifest := `{"plugins":[{"name":"demo","version":"1.0.0","description":"测试插件"}]}`
	if err := os.WriteFile(mp, []byte(manifest), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if _, err := wt.Add(".claude-plugin/marketplace.json"); err != nil {
		t.Fatalf("Add: %v", err)
	}
	if _, err := wt.Commit("init marketplace", &git.CommitOptions{
		Author: &object.Signature{Name: "test", Email: "test@sentia.local"},
	}); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	head, err := repo.Head()
	if err != nil {
		t.Fatalf("Head: %v", err)
	}
	return head.Hash().String()
}

// TestResolvePluginRevPinsHead: when rev is empty/"HEAD" (including whitespace-wrapped) it resolves to the registry's
// current HEAD as the real 40-char hash before storage — no longer storing "HEAD", which drifts with upstream pushes; an explicit
// hash/tag passes through unchanged (treated as a pin).
func TestResolvePluginRevPinsHead(t *testing.T) {
	src := t.TempDir()
	head := mustMarketplaceRepo(t, src)
	if len(head) != 40 {
		t.Fatalf("test precondition: source repo HEAD should be a 40-char hash, got %q", head)
	}
	s := &Server{DataDir: t.TempDir()}
	reg := &model.PluginRegistry{ID: 7, Name: "local-market", GitURL: src}

	for _, rev := range []string{"HEAD", "", "  HEAD  "} {
		got, err := s.resolvePluginRev(reg, rev)
		if err != nil {
			t.Fatalf("resolvePluginRev(%q): %v", rev, err)
		}
		if got != head {
			t.Fatalf("resolvePluginRev(%q) = %q, want the source repo HEAD hash %q", rev, got, head)
		}
	}
	hash40 := strings.Repeat("a", 40)
	for _, rev := range []string{"v1.2.3", hash40} {
		got, err := s.resolvePluginRev(reg, rev)
		if err != nil {
			t.Fatalf("resolvePluginRev(%q): %v", rev, err)
		}
		if got != rev {
			t.Fatalf("an explicit rev (hash/tag) should be stored verbatim: got %q want %q", got, rev)
		}
	}
}

// TestResolvePluginRevCloneFailure: returns an error when the registry source is unreachable (the handler side
// maps it to 502, same rule as refresh).
func TestResolvePluginRevCloneFailure(t *testing.T) {
	s := &Server{DataDir: t.TempDir()}
	reg := &model.PluginRegistry{
		ID: 9, Name: "bad",
		GitURL: filepath.Join(t.TempDir(), "not-exist"),
	}
	_, err := s.resolvePluginRev(reg, "HEAD")
	if err == nil {
		t.Fatal("cloning a missing source should fail")
	}
	if !strings.Contains(err.Error(), "failed to clone registry source") {
		t.Fatalf("error should carry the clone failure reason, got %v", err)
	}
}

// TestCloneRegistryTempUniqueDirs: the temp dir is unique per call (os.MkdirTemp):
// concurrent refresh/install triggers no longer clobber each other through the old fixed-name directory registry-<id>.
func TestCloneRegistryTempUniqueDirs(t *testing.T) {
	src := t.TempDir()
	mustMarketplaceRepo(t, src)
	s := &Server{DataDir: t.TempDir()}
	reg := &model.PluginRegistry{ID: 3, Name: "r", GitURL: src}

	const n = 4
	dirs := make([]string, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			d, err := s.cloneRegistryTemp(reg)
			if err != nil {
				t.Errorf("concurrent clone #%d: %v", i, err)
				return
			}
			dirs[i] = d
		}(i)
	}
	wg.Wait()

	seen := map[string]bool{}
	for i, d := range dirs {
		if d == "" {
			t.Fatalf("concurrent clone #%d did not return a directory", i)
		}
		defer os.RemoveAll(d)
		if !strings.HasPrefix(filepath.Base(d), "registry-3-") {
			t.Fatalf("temp directory name should carry the registry id prefix: %q", filepath.Base(d))
		}
		if seen[d] {
			t.Fatalf("temp directory should be unique, duplicate: %s", d)
		}
		seen[d] = true
	}
}

// Workbench file-endpoint pure guards (2026-11-22): the path normalizer and the binary
// sniffer. The full HTTP path needs a store-backed Server (vec0 keeps that out of this
// test binary — see the file header); the worktree-side helpers are covered in
// internal/agent/worktree_test.go.
func TestCleanPipelineFilePath(t *testing.T) {
	ok := map[string]string{
		"src/main.go":           "src/main.go",
		"a/b/c.txt":             "a/b/c.txt",
		"deep/path/with.dots":   "deep/path/with.dots",
		"README.md":             "README.md",
		"dir.with.dots/file.go": "dir.with.dots/file.go",
	}
	for raw, want := range ok {
		if got := cleanPipelineFilePath(raw); got != want {
			t.Errorf("cleanPipelineFilePath(%q) = %q, want %q", raw, got, want)
		}
	}
	bad := []string{
		"", "..", "../etc/passwd", "a/../../b", "/abs/path", "./rel",
		"a//b", "a/./b", "a\\b", "path\x00", ".git/config", "a/.git/xx",
	}
	for _, raw := range bad {
		if got := cleanPipelineFilePath(raw); got != "" {
			t.Errorf("cleanPipelineFilePath(%q) = %q, want reject", raw, got)
		}
	}
}

func TestIsBinary(t *testing.T) {
	if isBinary([]byte("package main\n\nfunc main() {}\n")) {
		t.Error("plain Go source misdetected as binary")
	}
	if !isBinary([]byte{0x00, 0x01, 0x02}) {
		t.Error("NUL-leading bytes should be binary")
	}
	if !isBinary([]byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}) {
		t.Error("PNG magic should be binary")
	}
}
