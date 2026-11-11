// discover_test.go：目录探查（扫描接入 P0）单元测试——子目录枚举、根目录
// 仓库、空结果、空仓库（无提交）容忍、remote 无 origin 回退、路径展开与
// URL/路径归一化。仓库 fixture 用 go-git 纯内存 API 构造，不依赖 git 二进制。
package gitutil

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// initRepo 在 dir 内 git init；withCommit 时写一个提交；remote 非空时建 origin。
func initRepo(t *testing.T, dir string, withCommit bool, remote string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	r, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if remote != "" {
		if _, err := r.CreateRemote(&config.RemoteConfig{Name: "origin", URLs: []string{remote}}); err != nil {
			t.Fatal(err)
		}
	}
	if !withCommit {
		return
	}
	wt, err := r.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := wt.Add("README.md"); err != nil {
		t.Fatal(err)
	}
	if _, err := wt.Commit("init", &git.CommitOptions{Author: &object.Signature{Name: "t", Email: "t@t", When: time.Now()}}); err != nil {
		t.Fatal(err)
	}
}

func TestDiscoverSubRepos(t *testing.T) {
	root := t.TempDir()
	initRepo(t, filepath.Join(root, "alpha"), true, "https://github.com/acme/alpha")
	initRepo(t, filepath.Join(root, "gamma"), false, "") // 空仓库：无提交无 remote
	if err := os.MkdirAll(filepath.Join(root, "plain"), 0o755); err != nil { // 非 git 目录
		t.Fatal(err)
	}
	initRepo(t, filepath.Join(root, ".hidden"), true, "") // 隐藏目录：跳过

	got, err := DiscoverRepos(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("期望发现 2 个仓库（alpha/gamma），实际 %d: %+v", len(got), got)
	}
	a, g := got[0], got[1]
	if a.Name != "alpha" || a.RemoteURL != "https://github.com/acme/alpha" || a.IsRoot {
		t.Fatalf("alpha 字段不符: %+v", a)
	}
	if a.Branch == "" || a.Head == "" || a.LastCommit == "" {
		t.Fatalf("有提交的仓库应带 branch/head/last_commit: %+v", a)
	}
	if g.Name != "gamma" || g.RemoteURL != "" || g.Branch != "" || g.Head != "" {
		t.Fatalf("空仓库应字段留空仍列出: %+v", g)
	}
}

func TestDiscoverRootRepo(t *testing.T) {
	root := t.TempDir()
	initRepo(t, root, true, "git@github.com:acme/mono.git")
	got, err := DiscoverRepos(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !got[0].IsRoot || got[0].Name != filepath.Base(root) {
		t.Fatalf("根目录仓库应返回单条 IsRoot: %+v", got)
	}
	if got[0].RemoteURL != "git@github.com:acme/mono.git" {
		t.Fatalf("remote 不符: %+v", got[0])
	}
}

func TestDiscoverNone(t *testing.T) {
	root := t.TempDir()
	got, err := DiscoverRepos(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("无 git 仓库应返回空: %+v", got)
	}
}

func TestDiscoverFallbackRemote(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "fork")
	initRepo(t, dir, true, "")
	r, err := git.PlainOpen(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.CreateRemote(&config.RemoteConfig{Name: "upstream", URLs: []string{"https://github.com/acme/up"}}); err != nil {
		t.Fatal(err)
	}
	got, err := DiscoverRepos(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].RemoteURL != "https://github.com/acme/up" {
		t.Fatalf("无 origin 应回退第一个 remote: %+v", got)
	}
}

func TestExpandPath(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := ExpandPath("~/proj"); err != nil || got != filepath.Join(home, "proj") {
		t.Fatalf("~ 展开: %q %v", got, err)
	}
	if got, err := ExpandPath("~"); err != nil || got != home {
		t.Fatalf("~ 单独: %q %v", got, err)
	}
	if _, err := ExpandPath("  "); err == nil {
		t.Fatal("空路径应报错")
	}
	abs, err := ExpandPath("rel/dir")
	if err != nil || !filepath.IsAbs(abs) {
		t.Fatalf("相对路径应转绝对: %q %v", abs, err)
	}
}

func TestNormalize(t *testing.T) {
	cases := map[string]string{
		"https://github.com/acme/alpha.git": "https://github.com/acme/alpha",
		"https://github.com/acme/alpha/":     "https://github.com/acme/alpha",
		"git@github.com:acme/alpha.git":     "git@github.com:acme/alpha",
	}
	for in, want := range cases {
		if got := NormalizeRemote(in); got != want {
			t.Fatalf("NormalizeRemote(%q) = %q, want %q", in, got, want)
		}
	}
	root := t.TempDir()
	got := NormalizeLocalPath(root + "/")
	if got != root && !strings.HasPrefix(got, "/private") {
		t.Fatalf("NormalizeLocalPath 尾斜杠应归一: %q vs %q", got, root)
	}
	if NormalizeLocalPath("") == "" {
		t.Fatal("空路径不应归一为空串")
	}
}
