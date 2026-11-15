// repolocal_test.go: repoLocalPath linking semantics (Task 2, D6) — a local-path repo is no longer
// read in place: <DataDir>/repos/<id> must exist as a link to the original path (legacy rows are
// linked lazily on first touch = backfill) and the link path is returned. Also covers the default
// data dir helper (~/.sentia). Store uses OpenPlain (no vec0 in the test binary, see mcpserver_test.go).
package server

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sentia/internal/model"
	"sentia/internal/store"
)

// repoLocalFixture builds a Server over an OpenPlain store with DataDir in its own temp dir and a
// fixture dir (with a planted README.md) standing in for the original repository location.
func repoLocalFixture(t *testing.T) (*Server, *store.Store, string) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.OpenPlain(dir+"/repolocal.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	fixture := t.TempDir()
	if err := os.WriteFile(filepath.Join(fixture, "README.md"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	return &Server{St: st, DataDir: dir}, st, fixture
}

// TestRepoLocalPathLocalRepoLinked: both local-repo shapes (URL-only, legacy row with LocalPath set)
// must resolve to <DataDir>/repos/<id> as a link whose target is the original path; a second call is
// idempotent, and file reads through the link serve the original content.
func TestRepoLocalPathLocalRepoLinked(t *testing.T) {
	tests := []struct {
		name      string
		localPath bool // row carries LocalPath = fixture (legacy in-place row); false = URL only
	}{
		{"URL only, LocalPath empty", false},
		{"legacy row with LocalPath set (backfill)", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, st, fixture := repoLocalFixture(t)
			p := &model.Project{Name: "proj"}
			if err := st.CreateProject(p); err != nil {
				t.Fatal(err)
			}
			r := &model.Repo{ProjectID: p.ID, Name: "local-svc", URL: fixture}
			if tt.localPath {
				r.LocalPath = fixture
			}
			if err := st.CreateRepo(r, ""); err != nil {
				t.Fatal(err)
			}

			want := filepath.Join(s.DataDir, "repos", fmt.Sprintf("%d", r.ID))
			got, err := s.repoLocalPath(r)
			if err != nil {
				t.Fatalf("repoLocalPath: %v", err)
			}
			if got != want {
				t.Fatalf("repoLocalPath = %q, want %q", got, want)
			}
			// The returned path is a link whose raw target is the original path.
			original := r.LocalPath
			if original == "" {
				original = r.URL
			}
			target, err := os.Readlink(got)
			if err != nil {
				t.Fatalf("Readlink(%q): %v (expected a link)", got, err)
			}
			if target != original {
				t.Fatalf("link target = %q, want %q", target, original)
			}
			// Fully resolved, the link lands on the original location (both sides resolved:
			// macOS tempdirs sit behind /var -> /private/var).
			gotResolved, err := filepath.EvalSymlinks(got)
			if err != nil {
				t.Fatal(err)
			}
			wantResolved, err := filepath.EvalSymlinks(original)
			if err != nil {
				t.Fatal(err)
			}
			if gotResolved != wantResolved {
				t.Fatalf("EvalSymlinks(link) = %q, want %q", gotResolved, wantResolved)
			}
			// Reads through the link serve the original repo content.
			if b, err := os.ReadFile(filepath.Join(got, "README.md")); err != nil || string(b) != "hello" {
				t.Fatalf("read through link: %q, %v", b, err)
			}
			// Idempotent: a second call returns the same path without error.
			got2, err := s.repoLocalPath(r)
			if err != nil {
				t.Fatalf("second repoLocalPath: %v", err)
			}
			if got2 != want {
				t.Fatalf("second repoLocalPath = %q, want %q", got2, want)
			}
		})
	}
}

// TestRepoLocalPathRelativeTargetAbsolutized: a storable RELATIVE local URL must be absolutized
// before linking — os.Symlink stores the target verbatim, so a relative link would resolve against
// <DataDir>/repos/<id>'s directory (not the process CWD) and point at the wrong tree.
func TestRepoLocalPathRelativeTargetAbsolutized(t *testing.T) {
	cwd := t.TempDir()
	rel := "fixture-repo"
	fixture := filepath.Join(cwd, rel)
	if err := os.MkdirAll(fixture, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fixture, "README.md"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(cwd) // repo rows may carry relative paths; resolve them like the process would
	s, st, _ := repoLocalFixture(t)
	p := &model.Project{Name: "proj"}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	r := &model.Repo{ProjectID: p.ID, Name: "rel-svc", URL: rel} // relative local path
	if err := st.CreateRepo(r, ""); err != nil {
		t.Fatal(err)
	}

	want := filepath.Join(s.DataDir, "repos", fmt.Sprintf("%d", r.ID))
	got, err := s.repoLocalPath(r)
	if err != nil {
		t.Fatalf("repoLocalPath: %v", err)
	}
	if got != want {
		t.Fatalf("repoLocalPath = %q, want %q", got, want)
	}
	target, err := os.Readlink(got)
	if err != nil {
		t.Fatalf("Readlink(%q): %v (expected a link)", got, err)
	}
	if !filepath.IsAbs(target) {
		t.Fatalf("link target = %q, want an absolute path", target)
	}
	if target != fixture {
		t.Fatalf("link target = %q, want %q", target, fixture)
	}
	// Resolved, the link lands on the fixture and serves its content.
	gotResolved, err := filepath.EvalSymlinks(got)
	if err != nil {
		t.Fatal(err)
	}
	wantResolved, err := filepath.EvalSymlinks(fixture)
	if err != nil {
		t.Fatal(err)
	}
	if gotResolved != wantResolved {
		t.Fatalf("EvalSymlinks(link) = %q, want %q", gotResolved, wantResolved)
	}
	if b, err := os.ReadFile(filepath.Join(got, "README.md")); err != nil || string(b) != "hello" {
		t.Fatalf("read through link: %q, %v", b, err)
	}
}

// TestRepoLocalPathEmptyTarget: a repo row with neither URL nor LocalPath keeps the legacy contract
// — ("", nil), no link created — so the caller fails the native chain with "repo path is empty".
func TestRepoLocalPathEmptyTarget(t *testing.T) {
	s, st, _ := repoLocalFixture(t)
	p := &model.Project{Name: "proj"}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	r := &model.Repo{ProjectID: p.ID, Name: "empty-svc", URL: ""}
	if err := st.CreateRepo(r, ""); err != nil {
		t.Fatal(err)
	}

	got, err := s.repoLocalPath(r)
	if err != nil {
		t.Fatalf("repoLocalPath: %v", err)
	}
	if got != "" {
		t.Fatalf("repoLocalPath = %q, want empty", got)
	}
	// No link side effect for an empty row.
	if _, err := os.Lstat(filepath.Join(s.DataDir, "repos", fmt.Sprintf("%d", r.ID))); !os.IsNotExist(err) {
		t.Fatalf("expected no link at repos/%d, stat err = %v", r.ID, err)
	}
}

// TestDefaultDataDirHome: the default data dir is ~/.sentia built via filepath.Join over
// os.UserHomeDir — never a literal "~/" string (D8, Windows-compatible).
func TestDefaultDataDirHome(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skipf("UserHomeDir unavailable: %v", err)
	}
	got := DefaultDataDir()
	if got != filepath.Join(home, ".sentia") {
		t.Fatalf("DefaultDataDir() = %q, want %q", got, filepath.Join(home, ".sentia"))
	}
	if strings.HasPrefix(got, "~") {
		t.Fatalf("DefaultDataDir() = %q starts with a literal ~", got)
	}
}

// TestSenseRepoIndexesLinkedLocalRepo (Task 16 regression): repoLocalPath hands SenseRepo the
// storage LINK, and WalkDir does not follow a symlinked root — pre-fix the walk indexed one
// bogus "." file the size of the link target and the code-browser / knowledge-base FILE_INDEX
// e2e specs went empty. The scan must resolve the link and index the real tree underneath.
func TestSenseRepoIndexesLinkedLocalRepo(t *testing.T) {
	s, st, fixture := repoLocalFixture(t)
	fakeRedisVecTable(t, st)
	st.SetEmbedder(&stubRembedEmbedder{version: "rembed:link-test"})
	if err := os.MkdirAll(filepath.Join(fixture, "cmd", "svc"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fixture, "cmd", "svc", "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p := &model.Project{Name: "proj"}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	r := &model.Repo{ProjectID: p.ID, Name: "linked-svc", URL: fixture}
	if err := st.CreateRepo(r, ""); err != nil {
		t.Fatal(err)
	}

	stats, err := s.SenseRepo(r.ID, true, "")
	if err != nil {
		t.Fatalf("SenseRepo: %v", err)
	}
	if got, _ := stats["files"].(int); got != 2 {
		t.Fatalf("indexed files = %v (%v), want 2 (README.md + cmd/svc/main.go)", stats["files"], got)
	}
	files, err := st.ListRepoFiles(r.ID)
	if err != nil {
		t.Fatal(err)
	}
	paths := map[string]bool{}
	for _, f := range files {
		paths[f.Path] = true
	}
	if !paths["README.md"] || !paths["cmd/svc/main.go"] {
		t.Fatalf("indexed paths = %v, want README.md and cmd/svc/main.go", paths)
	}
	if paths["."] {
		t.Fatalf("indexed paths = %v: the symlinked root itself must never be indexed as a \".\" file", paths)
	}
}
