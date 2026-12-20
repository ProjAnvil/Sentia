// create_repo_test.go: registration-time materialization (Task 3, D6) — POST /repos must not
// just insert the row: a local-path repo leaves <DataDir>/repos/<id> as a link to the original
// path (repoLocalPath discipline), and a remote repo clones synchronously under the
// repo.cloneTimeoutSeconds budget: exceeding it fails the registration with 504
// REPO_CLONE_TIMEOUT and leaves no repo row, while a definitive remote refusal (git-level
// 404) fails fast with 502 UPSTREAM_UNAVAILABLE. Store uses OpenPlain (no vec0 in the test
// binary, see mcpserver_test.go); the remote fixtures are real local HTTP servers, no network.
package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/gofiber/fiber/v2"

	"sentia/internal/model"
	"sentia/internal/store"
)

// initGitRepo initializes a real git repository under dir with one committed README.md.
func initGitRepo(t *testing.T, dir string) {
	t.Helper()
	repo, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatalf("PlainInit: %v", err)
	}
	wt, err := repo.Worktree()
	if err != nil {
		t.Fatalf("Worktree: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("cloned"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := wt.Add("README.md"); err != nil {
		t.Fatalf("Add: %v", err)
	}
	if _, err := wt.Commit("init", &git.CommitOptions{
		Author: &object.Signature{Name: "test", Email: "test@sentia.local"},
	}); err != nil {
		t.Fatalf("Commit: %v", err)
	}
}

// createRepoFixture builds the full-stack app (designTestApp) plus a local fixture dir
// standing in for an original repository location.
func createRepoFixture(t *testing.T) (*Server, *store.Store, *fiber.App, string, string) {
	t.Helper()
	s, st, app, token := designTestApp(t)
	fixture := t.TempDir()
	if err := os.WriteFile(filepath.Join(fixture, "README.md"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	return s, st, app, token, fixture
}

// createRepoBody decodes the {"error","code"} JSON error contract of a failed registration.
func createRepoErrBody(t *testing.T, raw string) map[string]string {
	t.Helper()
	m := map[string]string{}
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatalf("response %q is not the {{error,code}} JSON contract: %v", raw, err)
	}
	return m
}

// TestCreateRepoLocalLinks: registering a local-path repo keeps the existing 200 response
// contract (not 201) and materializes the copy synchronously — <DataDir>/repos/<id> exists
// as a link whose target is the original path (absolutized), so consumers never read in place.
func TestCreateRepoLocalLinks(t *testing.T) {
	s, _, app, token, fixture := createRepoFixture(t)

	code, raw := designReq(t, app, token, "POST", "/api/repos", map[string]any{
		"name": "local-svc", "url": fixture,
	})
	if code != fiber.StatusOK {
		t.Fatalf("POST /api/repos = %d %s (want 200: the existing contract returns 200, not 201)", code, raw)
	}
	created := map[string]any{}
	if err := json.Unmarshal([]byte(raw), &created); err != nil {
		t.Fatalf("response %q is not the repo JSON: %v", raw, err)
	}
	id, _ := created["id"].(float64)
	if id <= 0 {
		t.Fatalf("response carries no repo id: %s", raw)
	}

	link := filepath.Join(s.DataDir, "repos", fmt.Sprintf("%d", int64(id)))
	target, err := os.Readlink(link)
	if err != nil {
		t.Fatalf("Readlink(%q): %v (expected <DataDir>/repos/<id> to be a link)", link, err)
	}
	abs, err := filepath.Abs(fixture)
	if err != nil {
		t.Fatal(err)
	}
	if target != abs {
		t.Fatalf("link target = %q, want the absolutized original path %q", target, abs)
	}
	// Reads through the link serve the original content.
	if b, err := os.ReadFile(filepath.Join(link, "README.md")); err != nil || string(b) != "hello" {
		t.Fatalf("read through link: %q, %v", b, err)
	}
}

// TestCreateRepoRemoteCloneSuccess: the happy path of the synchronous clone — a remote URL
// (the fixture is served over go-git's in-process file transport through a .git-suffixed
// file:// URL, which IsRemoteURL classifies as remote, so no network is involved) clones into
// <DataDir>/repos/<id> as a real directory, the row persists with LocalPath recorded, and the
// existing 200 response contract is kept.
func TestCreateRepoRemoteCloneSuccess(t *testing.T) {
	s, st, app, token, _ := createRepoFixture(t)
	origin := filepath.Join(t.TempDir(), "origin.git")
	initGitRepo(t, origin)

	code, raw := designReq(t, app, token, "POST", "/api/repos", map[string]any{
		"name": "remote-svc", "url": "file://" + origin,
	})
	if code != fiber.StatusOK {
		t.Fatalf("POST /api/repos = %d %s (want 200: the existing contract returns 200, not 201)", code, raw)
	}
	created := map[string]any{}
	if err := json.Unmarshal([]byte(raw), &created); err != nil {
		t.Fatalf("response %q is not the repo JSON: %v", raw, err)
	}
	id, _ := created["id"].(float64)
	if id <= 0 {
		t.Fatalf("response carries no repo id: %s", raw)
	}

	// The materialized copy is a real directory (never a link for remotes) holding the clone.
	dir := filepath.Join(s.DataDir, "repos", fmt.Sprintf("%d", int64(id)))
	if fi, err := os.Lstat(dir); err != nil || fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
		t.Fatalf("Lstat(%q) = %+v, %v (want a real directory, not a link)", dir, fi, err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "README.md")); err != nil || string(b) != "cloned" {
		t.Fatalf("cloned README through %q: %q, %v", dir, b, err)
	}
	// The row persists with the clone location recorded (repoLocalPath remote-branch contract).
	repos, err := st.ListRepos(0)
	if err != nil {
		t.Fatal(err)
	}
	if len(repos) != 1 {
		t.Fatalf("registered repos = %d, want 1", len(repos))
	}
	if repos[0].LocalPath != dir {
		t.Fatalf("row LocalPath = %q, want the clone dir %q", repos[0].LocalPath, dir)
	}
}

// TestCreateRepoRemoteCloneTimeout: an unreachable remote (connection refused counts as
// within-budget failure, not a definitive answer) must burn the configured budget and fail
// the registration with 504 REPO_CLONE_TIMEOUT — and the repo row must NOT persist, nor a
// partial clone dir linger. http://127.0.0.1:1/x.git is a remote per IsRemoteURL (file://
// would be treated as a local path, so it must not be used here).
func TestCreateRepoRemoteCloneTimeout(t *testing.T) {
	s, st, app, token, _ := createRepoFixture(t)
	if err := st.SetSetting("repo.cloneTimeoutSeconds", "1"); err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	code, raw := designReq(t, app, token, "POST", "/api/repos", map[string]any{
		"name": "unreachable-svc", "url": "http://127.0.0.1:1/x.git",
	})
	elapsed := time.Since(start)
	if code != fiber.StatusGatewayTimeout {
		t.Fatalf("POST /api/repos = %d %s (want 504 for a clone that exceeds its budget)", code, raw)
	}
	body := createRepoErrBody(t, raw)
	if body["code"] != "REPO_CLONE_TIMEOUT" {
		t.Fatalf("error code = %q, want REPO_CLONE_TIMEOUT (body %s)", body["code"], raw)
	}
	if elapsed > 8*time.Second {
		t.Fatalf("registration took %v with a 1s budget: the retry loop does not respect the budget", elapsed)
	}

	// The failed registration leaves no repo row.
	repos, err := st.ListRepos(0)
	if err != nil {
		t.Fatal(err)
	}
	if len(repos) != 0 {
		t.Fatalf("failed registration persisted %d repo row(s), want none", len(repos))
	}
	// And no partial-clone garbage under <DataDir>/repos.
	entries, err := os.ReadDir(filepath.Join(s.DataDir, "repos"))
	if err == nil && len(entries) != 0 {
		t.Fatalf("failed registration left %d entries under <DataDir>/repos, want none: %v", len(entries), entries)
	}
}

// TestCreateRepoRemoteCloneRefused: a remote that ANSWERS with a git-level refusal (404 on
// info/refs -> transport.ErrRepositoryNotFound) is not a timeout — it fails fast with the
// existing 502 UPSTREAM_UNAVAILABLE instead of burning the budget, and the row does not persist.
func TestCreateRepoRemoteCloneRefused(t *testing.T) {
	s, st, app, token, _ := createRepoFixture(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)
	if err := st.SetSetting("repo.cloneTimeoutSeconds", "5"); err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	code, raw := designReq(t, app, token, "POST", "/api/repos", map[string]any{
		"name": "missing-svc", "url": srv.URL + "/x.git",
	})
	elapsed := time.Since(start)
	if code != fiber.StatusBadGateway {
		t.Fatalf("POST /api/repos = %d %s (want 502: the remote answered with a definitive refusal)", code, raw)
	}
	body := createRepoErrBody(t, raw)
	if body["code"] != "UPSTREAM_UNAVAILABLE" {
		t.Fatalf("error code = %q, want UPSTREAM_UNAVAILABLE (body %s)", body["code"], raw)
	}
	if elapsed > 4*time.Second {
		t.Fatalf("a definitive refusal took %v of a 5s budget: it must fail fast, not retry", elapsed)
	}

	repos, err := st.ListRepos(0)
	if err != nil {
		t.Fatal(err)
	}
	if len(repos) != 0 {
		t.Fatalf("failed registration persisted %d repo row(s), want none", len(repos))
	}
	if entries, err := os.ReadDir(filepath.Join(s.DataDir, "repos")); err == nil && len(entries) != 0 {
		t.Fatalf("failed registration left %d entries under <DataDir>/repos, want none: %v", len(entries), entries)
	}
}

// TestRepoCloneTimeoutSeconds: the budget parser follows the agent.max_budget_usd precedent —
// empty/invalid/non-positive values fall back to the 300s default.
func TestRepoCloneTimeoutSeconds(t *testing.T) {
	tests := []struct {
		in   string
		want time.Duration
	}{
		{"", 300 * time.Second},
		{"300", 300 * time.Second},
		{"1", time.Second},
		{"abc", 300 * time.Second},
		{"0", 300 * time.Second},
		{"-5", 300 * time.Second},
	}
	for _, tt := range tests {
		if got := repoCloneTimeoutSeconds(tt.in); got != tt.want {
			t.Errorf("repoCloneTimeoutSeconds(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

// TestCreateRepoKbAddPermission: a project owner reaches repo registration through the
// kb:add project overlay even without global material:write; update and delete stay
// material:write, and a user outside the project cannot borrow the overlay.
func TestCreateRepoKbAddPermission(t *testing.T) {
	_, st, app, _ := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatalf("Seed: %v", err)
	}
	project := &model.Project{Name: "kb-add-project"}
	if err := st.CreateProject(project); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	fixture := t.TempDir()
	if err := os.WriteFile(filepath.Join(fixture, "README.md"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	owner, err := st.CreateUser("kbadd-owner@test.local", "kbadd-owner", "pass123", false,
		[]string{"product"}, model.CredentialStateNormal)
	if err != nil {
		t.Fatalf("CreateUser owner: %v", err)
	}
	if err := st.SetProjectMember(project.ID, owner.ID, "owner"); err != nil {
		t.Fatalf("SetProjectMember: %v", err)
	}
	token, err := st.CreateSession(owner.ID)
	if err != nil {
		t.Fatalf("CreateSession owner: %v", err)
	}

	code, raw := designReq(t, app, token, "POST", "/api/repos", map[string]any{
		"name": "kb-add-svc", "url": fixture, "project_id": project.ID,
	})
	if code != fiber.StatusOK {
		t.Fatalf("owner POST /api/repos = %d %s, want 200 via kb:add", code, raw)
	}
	created := map[string]any{}
	if err := json.Unmarshal([]byte(raw), &created); err != nil {
		t.Fatalf("repo response %q is not JSON: %v", raw, err)
	}
	id, _ := created["id"].(float64)
	if id <= 0 {
		t.Fatalf("repo response has no id: %s", raw)
	}

	code, raw = designReq(t, app, token, "PUT", fmt.Sprintf("/api/repos/%d", int64(id)),
		map[string]any{"name": "renamed"})
	if code != fiber.StatusForbidden {
		t.Errorf("owner PUT /api/repos/%d = %d %s, want 403 (update stays material:write)", int64(id), code, raw)
	}
	code, raw = designReq(t, app, token, "DELETE", fmt.Sprintf("/api/repos/%d", int64(id)), nil)
	if code != fiber.StatusForbidden {
		t.Errorf("owner DELETE /api/repos/%d = %d %s, want 403 (delete stays material:write)", int64(id), code, raw)
	}

	outsider, err := st.CreateUser("kbadd-outsider@test.local", "kbadd-outsider", "pass123", false,
		[]string{"product"}, model.CredentialStateNormal)
	if err != nil {
		t.Fatalf("CreateUser outsider: %v", err)
	}
	outsiderToken, err := st.CreateSession(outsider.ID)
	if err != nil {
		t.Fatalf("CreateSession outsider: %v", err)
	}
	code, raw = designReq(t, app, outsiderToken, "POST", "/api/repos", map[string]any{
		"name": "outsider-svc", "url": fixture, "project_id": project.ID,
	})
	if code != fiber.StatusForbidden {
		t.Errorf("outsider POST /api/repos = %d %s, want 403 without kb:add or material:write", code, raw)
	}
}

// TestWaitBackgroundBlocksUntilJobDone guards the Server background-job tracker:
// WaitBackground must not return before a job started by goBackground finishes.
func TestWaitBackgroundBlocksUntilJobDone(t *testing.T) {
	s := &Server{}
	done := make(chan struct{})
	s.goBackground(func() {
		time.Sleep(20 * time.Millisecond)
		close(done)
	})
	s.WaitBackground()
	select {
	case <-done:
	default:
		t.Fatal("WaitBackground returned before the background job finished")
	}
}
