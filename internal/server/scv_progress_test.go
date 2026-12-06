//go:build !windows

// scv_progress_test.go: GET /repos/:id/scan/progress (spec 1.2, Task 2 of
// the SCV P1a plan) — the pollable read side of the synchronous scan POST.
// Reuses the scv_scan_test.go harness (stub scv binary + full HTTP stack):
// the stub's hold mode blocks inside the engine segment so the running
// state is observable mid-scan, and a hand-held flock on the analysis-dir
// lock file exercises the orphan-run probe. Unix-only file: the harness
// stubs are /bin/sh scripts and the orphan probe is flock-based (the
// Windows probe is a compile-time false, pinned in
// internal/scvrun/platform_windows_test.go).
package server

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"syscall"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/model"
)

// scanProgressResp decodes the progress endpoint body (spec 1.2 shape).
type scanProgressResp struct {
	RepoID    int64     `json:"repo_id"`
	State     string    `json:"state"`
	Source    string    `json:"source"`
	Stage     string    `json:"stage"`
	Stages    []string  `json:"stages"`
	StartedAt time.Time `json:"started_at"`
	Force     bool      `json:"force"`
	Head      string    `json:"head"`
	JobID     string    `json:"job_id"`
	Degraded  []string  `json:"degraded"`
	Err       *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// getScanProgress fires one progress GET and decodes the body.
func getScanProgress(t *testing.T, app *fiber.App, token string, repoID int64) (int, scanProgressResp) {
	t.Helper()
	code, body := designReq(t, app, token, fiber.MethodGet,
		fmt.Sprintf("/api/repos/%d/scan/progress", repoID), nil)
	var resp scanProgressResp
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatalf("decode progress body: %v; body=%s", err, body)
	}
	return code, resp
}

// holdScvLock holds an exclusive flock on the repo's analysis-dir lock file
// from this process (an independent open-file description, so the server's
// LockHeld probe contends exactly as it would against a foreign engine
// subprocess) and returns the release func.
func holdScvLock(t *testing.T, home string, repoID int64) func() {
	t.Helper()
	dir := filepath.Join(home, "analysis", fmt.Sprintf("r%d", repoID))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(filepath.Join(dir, ".scv-lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatalf("hold flock: %v", err)
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}
}

// TestScanProgressIdle: a repo with no scan since process start answers
// 200 idle (never 404 — that would trip the frontend errcode interceptor),
// and the endpoint stays behind the login gate.
func TestScanProgressIdle(t *testing.T) {
	_, st, app, token, _ := newScvScanApp(t)
	repoID := scvScanRepo(t, st, newGitFixture(t))

	code, resp := getScanProgress(t, app, token, repoID)
	if code != fiber.StatusOK {
		t.Fatalf("progress status = %d, want 200", code)
	}
	if resp.RepoID != repoID || resp.State != "idle" {
		t.Fatalf("progress resp = %+v, want repo_id=%d state=idle", resp, repoID)
	}
	if resp.Err != nil || resp.Source != "" || len(resp.Stages) > 0 {
		t.Fatalf("idle resp must carry no scan detail: %+v", resp)
	}
	// Login gate: a tokenless GET must not reach the handler.
	if code, _ := designReq(t, app, "", fiber.MethodGet,
		fmt.Sprintf("/api/repos/%d/scan/progress", repoID), nil); code == fiber.StatusOK {
		t.Fatal("progress GET without a session must not be 200")
	}
}

// TestScanProgressRunningAndTerminal is the core polling contract: while
// the scan's engine segment is blocked (stub hold mode), GET returns
// running with the native synthetic stages plus the passed-through engine
// stage, the degraded reason and the job id; once the POST resolves, the
// terminal state is retained (stage cleared, stages and job id kept).
func TestScanProgressRunningAndTerminal(t *testing.T) {
	_, st, app, token, _ := newScvScanApp(t)
	t.Setenv("SCV_STUB_MODE", "hold")
	release := filepath.Join(os.TempDir(), fmt.Sprintf("scv-release-%d", time.Now().UnixNano()))
	t.Setenv("SCV_STUB_RELEASE", release)
	t.Cleanup(func() { os.Remove(release) })
	repoID := scvScanRepo(t, st, newGitFixture(t))

	// POST /scan in the background; it blocks inside the scv stub.
	done := make(chan struct{})
	var postCode int
	go func() {
		defer close(done)
		code, _ := designReq(t, app, token, fiber.MethodPost,
			fmt.Sprintf("/api/repos/%d/scan", repoID), map[string]any{"force": false})
		postCode = code
	}()

	// Poll until the engine segment is reached (stage passthrough).
	var resp scanProgressResp
	deadline := time.Now().Add(10 * time.Second)
	for {
		var code int
		code, resp = getScanProgress(t, app, token, repoID)
		if code != fiber.StatusOK {
			t.Fatalf("progress status = %d, want 200 mid-scan", code)
		}
		// The stub emits stage events before the degraded event. Wait for the
		// degraded reason as well so a slow event pump cannot make this test
		// observe the intermediate checking stage.
		if resp.State == "running" && resp.Stage == "checking" && len(resp.Degraded) == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("progress never reached running/checking: %+v", resp)
		}
		time.Sleep(10 * time.Millisecond)
	}
	wantStages := []string{"cloning", "indexing", "docs", "checking"}
	if !reflect.DeepEqual(resp.Stages, wantStages) {
		t.Fatalf("running stages = %v, want %v", resp.Stages, wantStages)
	}
	if len(resp.Degraded) != 1 || resp.Degraded[0] != "llm-unconfigured" {
		t.Fatalf("running degraded = %v, want [llm-unconfigured]", resp.Degraded)
	}
	if resp.JobID != "j_9" {
		t.Fatalf("running job_id = %q, want j_9", resp.JobID)
	}
	if resp.StartedAt.IsZero() || resp.Head == "" {
		t.Fatalf("running resp must carry started_at and head: %+v", resp)
	}
	if resp.Err != nil || resp.Source != "" {
		t.Fatalf("running resp must have no error/source: %+v", resp)
	}

	// Release the stub, let the POST finish, then read the terminal state.
	if err := os.WriteFile(release, []byte("go"), 0o644); err != nil {
		t.Fatal(err)
	}
	<-done
	if postCode != fiber.StatusOK {
		t.Fatalf("scan status = %d, want 200", postCode)
	}
	code, resp := getScanProgress(t, app, token, repoID)
	if code != fiber.StatusOK {
		t.Fatalf("terminal progress status = %d, want 200", code)
	}
	if resp.State != "done" {
		t.Fatalf("terminal state = %q, want done", resp.State)
	}
	if resp.Stage != "" {
		t.Fatalf("terminal stage = %q, want cleared", resp.Stage)
	}
	if resp.JobID != "j_9" {
		t.Fatalf("terminal job_id = %q, want j_9", resp.JobID)
	}
	if !reflect.DeepEqual(resp.Stages, wantStages) {
		t.Fatalf("terminal stages = %v, want %v (kept for the pills)", resp.Stages, wantStages)
	}
	if resp.Err != nil {
		t.Fatalf("successful scan must carry no error: %+v", resp.Err)
	}
}

// TestScanProgressPartialSuccessError: a failed engine step is partial
// success — POST 200 with the native chain done — and the progress
// terminal mirrors that composition: state done (not failed) with the
// typed SCV error attached.
func TestScanProgressPartialSuccessError(t *testing.T) {
	_, st, app, token, _ := newScvScanApp(t)
	t.Setenv("SCV_STUB_MODE", "env_incomplete")
	repoID := scvScanRepo(t, st, newGitFixture(t))

	code, scan := postScan(t, app, token, repoID, false)
	if code != fiber.StatusOK || scan.Scv.State != "failed" {
		t.Fatalf("scan = %d %+v, want 200 with scv failed", code, scan)
	}
	pcode, resp := getScanProgress(t, app, token, repoID)
	if pcode != fiber.StatusOK {
		t.Fatalf("progress status = %d, want 200", pcode)
	}
	if resp.State != "done" {
		t.Fatalf("terminal state = %q, want done (partial success)", resp.State)
	}
	if resp.Err == nil {
		t.Fatalf("partial success must carry the scv error: %+v", resp)
	}
	if resp.Err.Code != "SCV_ENV_INCOMPLETE" {
		t.Fatalf("error code = %q, want SCV_ENV_INCOMPLETE", resp.Err.Code)
	}
	if resp.Err.Message == "" {
		t.Fatal("error message must be non-empty")
	}
}

// TestScanProgressNativeFailure: a native-chain failure (empty repo root)
// writes the failed terminal state with the errcode of the error — the
// INTERNAL_ERROR fallback keeps the code field non-empty.
func TestScanProgressNativeFailure(t *testing.T) {
	_, st, app, token, _ := newScvScanApp(t)
	p := &model.Project{Name: "scv-proj"}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	r := &model.Repo{ProjectID: p.ID, Name: "scv-svc", URL: ""} // empty URL -> empty root -> native failure
	if err := st.CreateRepo(r, ""); err != nil {
		t.Fatal(err)
	}

	code, _ := designReq(t, app, token, fiber.MethodPost,
		fmt.Sprintf("/api/repos/%d/scan", r.ID), map[string]any{"force": false})
	if code < 400 {
		t.Fatalf("scan status = %d, want >= 400 (native chain failure)", code)
	}
	pcode, resp := getScanProgress(t, app, token, r.ID)
	if pcode != fiber.StatusOK {
		t.Fatalf("progress status = %d, want 200", pcode)
	}
	if resp.State != "failed" {
		t.Fatalf("terminal state = %q, want failed", resp.State)
	}
	if resp.Err == nil || resp.Err.Code != "INTERNAL_ERROR" || resp.Err.Message == "" {
		t.Fatalf("failed terminal error = %+v, want INTERNAL_ERROR with a message", resp.Err)
	}
}

// TestScanProgressOrphanEngineLock: with an empty in-memory map (no scan
// since restart) but the engine's analysis-dir flock held — the
// Sentia-restarted-while-scv-runs shape — the flock probe reports
// running with source engine; releasing returns to idle.
func TestScanProgressOrphanEngineLock(t *testing.T) {
	s, st, app, token, _ := newScvScanApp(t)
	repoID := scvScanRepo(t, st, newGitFixture(t)) // never scanned: map stays empty

	release := holdScvLock(t, s.scv.Home, repoID)
	code, resp := getScanProgress(t, app, token, repoID)
	if code != fiber.StatusOK {
		t.Fatalf("progress status = %d, want 200", code)
	}
	if resp.State != "running" || resp.Source != "engine" {
		t.Fatalf("orphan probe resp = %+v, want state=running source=engine", resp)
	}
	release()

	code, resp = getScanProgress(t, app, token, repoID)
	if code != fiber.StatusOK || resp.State != "idle" {
		t.Fatalf("post-release resp = %d %+v, want 200 idle", code, resp)
	}
}
