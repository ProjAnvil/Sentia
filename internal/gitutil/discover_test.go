// discover_test.go: unit tests for directory discovery (scan ingestion P0) — subdirectory enumeration, root-level
// repos, empty results, empty-repo (no commits) tolerance, remote-without-origin fallback, path expansion, and
// URL/path normalization. Repo fixtures are built with go-git's pure in-memory API, no git binary dependency.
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

// initRepo git-inits inside dir; writes one commit when withCommit; creates origin when remote is non-empty.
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
	initRepo(t, filepath.Join(root, "gamma"), false, "")                     // empty repo: no commits, no remote
	if err := os.MkdirAll(filepath.Join(root, "plain"), 0o755); err != nil { // non-git directory
		t.Fatal(err)
	}
	initRepo(t, filepath.Join(root, ".hidden"), true, "") // hidden directory: skipped

	got, err := DiscoverRepos(root, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("want to discover 2 repos (alpha/gamma), got %d: %+v", len(got), got)
	}
	a, g := got[0], got[1]
	if a.Name != "alpha" || a.RemoteURL != "https://github.com/acme/alpha" || a.IsRoot {
		t.Fatalf("alpha fields mismatch: %+v", a)
	}
	if a.Branch == "" || a.Head == "" || a.LastCommit == "" {
		t.Fatalf("a repo with commits should carry branch/head/last_commit: %+v", a)
	}
	if g.Name != "gamma" || g.RemoteURL != "" || g.Branch != "" || g.Head != "" {
		t.Fatalf("an empty repo should still be listed with empty fields: %+v", g)
	}
}

func TestDiscoverRootRepo(t *testing.T) {
	root := t.TempDir()
	initRepo(t, root, true, "git@github.com:acme/mono.git")
	got, err := DiscoverRepos(root, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !got[0].IsRoot || got[0].Name != filepath.Base(root) {
		t.Fatalf("root repo should return a single IsRoot row: %+v", got)
	}
	if got[0].RemoteURL != "git@github.com:acme/mono.git" {
		t.Fatalf("remote mismatch: %+v", got[0])
	}
}

func TestDiscoverNone(t *testing.T) {
	root := t.TempDir()
	got, err := DiscoverRepos(root, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("no git repos should return empty: %+v", got)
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
	got, err := DiscoverRepos(root, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].RemoteURL != "https://github.com/acme/up" {
		t.Fatalf("no origin should fall back to the first remote: %+v", got)
	}
}

func TestExpandPath(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := ExpandPath("~/proj"); err != nil || got != filepath.Join(home, "proj") {
		t.Fatalf("~ expansion: %q %v", got, err)
	}
	if got, err := ExpandPath("~"); err != nil || got != home {
		t.Fatalf("~ alone: %q %v", got, err)
	}
	if _, err := ExpandPath("  "); err == nil {
		t.Fatal("an empty path should fail")
	}
	abs, err := ExpandPath("rel/dir")
	if err != nil || !filepath.IsAbs(abs) {
		t.Fatalf("a relative path should become absolute: %q %v", abs, err)
	}
}

func TestNormalize(t *testing.T) {
	cases := map[string]string{
		"https://github.com/acme/alpha.git": "https://github.com/acme/alpha",
		"https://github.com/acme/alpha/":    "https://github.com/acme/alpha",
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
		t.Fatalf("NormalizeLocalPath should normalize a trailing slash: %q vs %q", got, root)
	}
	if NormalizeLocalPath("") == "" {
		t.Fatal("an empty path should not normalize to an empty string")
	}
}

func touch(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDiscoverMarkers(t *testing.T) {
	root := t.TempDir()
	gomod := filepath.Join(root, "gopkg")
	node := filepath.Join(root, "nodepkg")
	nogit := filepath.Join(root, "plaindir")
	for _, d := range []string{gomod, node, nogit} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	touch(t, filepath.Join(gomod, "go.mod"))
	touch(t, filepath.Join(node, "package.json"))
	got, err := DiscoverRepos(root, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("build-marker directories should be recognized, got %d: %+v", len(got), got)
	}
	if got[0].Name != "gopkg" || got[0].Stack != "Go" || got[0].HasGit {
		t.Fatalf("gopkg fields mismatch: %+v", got[0])
	}
	if got[0].Head != "" || got[0].Branch != "" {
		t.Fatalf("a non-git directory should not have HEAD: %+v", got[0])
	}
	if got[1].Stack != "Node" {
		t.Fatalf("nodepkg should be marked Node: %+v", got[1])
	}
}

func TestDiscoverMarkerRoot(t *testing.T) {
	// a root directory with only build markers (no .git) should also be recognized wholesale
	root := t.TempDir()
	touch(t, filepath.Join(root, "pom.xml"))
	got, err := DiscoverRepos(root, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !got[0].IsRoot || got[0].Stack != "Maven" || got[0].HasGit {
		t.Fatalf("marker root detection mismatch: %+v", got)
	}
}

func TestDiscoverStackPriority(t *testing.T) {
	root := t.TempDir()
	d := filepath.Join(root, "hy")
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	touch(t, filepath.Join(d, "package.json"))
	touch(t, filepath.Join(d, "uv.lock"))
	got, _ := DiscoverRepos(root, 1)
	if got[0].Stack != "uv" {
		t.Fatalf("uv.lock should win over package.json: %+v", got[0])
	}
}

func TestDiscoverRecursive(t *testing.T) {
	root := t.TempDir()
	deep := filepath.Join(root, "x", "y")
	initRepo(t, deep, true, "") // second-level depth
	got, err := DiscoverRepos(root, 1)
	if err != nil || len(got) != 0 {
		t.Fatalf("depth=1 should not discover second-level repos: %+v %v", got, err)
	}
	got, err = DiscoverRepos(root, 2)
	if err != nil || len(got) != 1 || got[0].Name != "y" {
		t.Fatalf("depth=2 should discover second-level repos: %+v %v", got, err)
	}
}

func TestDiscoverNoDescendIntoProject(t *testing.T) {
	// a monorepo package inside a git repo (inner go.mod) is not registered twice
	root := t.TempDir()
	repo := filepath.Join(root, "mono")
	initRepo(t, repo, true, "")
	os.MkdirAll(filepath.Join(repo, "cmd"), 0o755)
	touch(t, filepath.Join(repo, "cmd", "go.mod"))
	got, err := DiscoverRepos(root, 3)
	if err != nil || len(got) != 1 || got[0].Name != "mono" {
		t.Fatalf("should not drill into a project directory: %+v %v", got, err)
	}
}

func TestDiscoverSkipsVendored(t *testing.T) {
	// a package.json inside node_modules is not a project
	root := t.TempDir()
	pkg := filepath.Join(root, "app")
	if err := os.MkdirAll(filepath.Join(pkg, "node_modules", "lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	touch(t, filepath.Join(pkg, "package.json"))
	touch(t, filepath.Join(pkg, "node_modules", "lib", "package.json"))
	got, err := DiscoverRepos(root, 3)
	if err != nil || len(got) != 1 || got[0].Name != "app" {
		t.Fatalf("dependency directories should be skipped: %+v %v", got, err)
	}
}

// TestProjectIdentityCoexistence pins the "one directory = one repo" invariant: when .git coexists
// with multiple build markers only one record is produced, stack takes the first hit by priority, and in recursive mode
// nested markers inside a project (whether identified via .git or markers) produce no second row.
func TestProjectIdentityCoexistence(t *testing.T) {
	root := t.TempDir()
	a := filepath.Join(root, "fullstack") // .git + go.mod + package.json + build.gradle
	b := filepath.Join(root, "jvm")       // pom.xml + build.gradle.kts (no .git)
	c := filepath.Join(root, "nest")      // go.mod marker project, inner sub/package.json
	for _, d := range []string{a, b, c, filepath.Join(c, "sub")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	initRepo(t, a, true, "https://example.com/acme/fullstack.git")
	touch(t, filepath.Join(a, "go.mod"))
	touch(t, filepath.Join(a, "package.json"))
	touch(t, filepath.Join(a, "build.gradle"))
	touch(t, filepath.Join(b, "pom.xml"))
	touch(t, filepath.Join(b, "build.gradle.kts"))
	touch(t, filepath.Join(c, "go.mod"))
	touch(t, filepath.Join(c, "sub", "package.json"))

	for _, depth := range []int{1, 3} {
		got, err := DiscoverRepos(root, depth)
		if err != nil {
			t.Fatalf("depth=%d: %v", depth, err)
		}
		if len(got) != 3 {
			t.Fatalf("depth=%d: multiple markers should give exactly one row per directory (3 total), got %d: %+v", depth, len(got), got)
		}
		seen := map[string]bool{}
		for _, it := range got {
			if seen[it.Path] {
				t.Fatalf("depth=%d: duplicate path registration %s", depth, it.Path)
			}
			seen[it.Path] = true
			if strings.Contains(it.Path, filepath.Join(c, "sub")) {
				t.Fatalf("depth=%d: nested markers inside a marker project should not be listed separately: %s", depth, it.Path)
			}
		}
		byName := map[string]DiscoveredRepo{}
		for _, it := range got {
			byName[it.Name] = it
		}
		fa := byName["fullstack"]
		if !fa.HasGit || fa.Stack != "Go" || fa.RemoteURL != "https://example.com/acme/fullstack.git" {
			t.Fatalf("depth=%d: fullstack should be git+Go (go.mod wins over gradle/node): %+v", depth, fa)
		}
		if fa.Head == "" || fa.Branch == "" {
			t.Fatalf("depth=%d: git metadata missing: %+v", depth, fa)
		}
		jb := byName["jvm"]
		if jb.HasGit || jb.Stack != "Maven" || jb.Head != "" {
			t.Fatalf("depth=%d: jvm should be non-git+Maven (pom wins over gradle.kts): %+v", depth, jb)
		}
		if ne := byName["nest"]; ne.HasGit || ne.Stack != "Go" {
			t.Fatalf("depth=%d: nest should be non-git+Go: %+v", depth, ne)
		}
	}
}

// TestStackPriorityMatrix spot-checks pairwise combinations of marker priority (total order: uv > go.mod > pom.xml
// > build.gradle(.kts) > package.json).
func TestStackPriorityMatrix(t *testing.T) {
	root := t.TempDir()
	cases := []struct {
		dir   string
		files []string
		want  string
	}{
		{"gomod_node", []string{"go.mod", "package.json"}, "Go"},
		{"maven_node", []string{"pom.xml", "package.json"}, "Maven"},
		{"gradle_node", []string{"build.gradle.kts", "package.json"}, "Gradle"},
		{"uv_gomod", []string{"uv.lock", "go.mod"}, "uv"},
	}
	for _, c := range cases {
		d := filepath.Join(root, c.dir)
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, f := range c.files {
			touch(t, filepath.Join(d, f))
		}
	}
	got, err := DiscoverRepos(root, 1)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]string{}
	for _, it := range got {
		byName[it.Name] = it.Stack
	}
	for _, c := range cases {
		if byName[c.dir] != c.want {
			t.Fatalf("%s: want stack=%s got=%s", c.dir, c.want, byName[c.dir])
		}
	}
}
