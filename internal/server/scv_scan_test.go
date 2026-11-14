// scv_scan_test.go: partial-success scan API + skip/HEAD interplay (spec 0
// and 1.1, Task 1 of the SCV P1a plan). The Server runs against the full
// HTTP stack (designs_test.go helpers) with s.scv pointed at a stub scv
// binary — the internal/scvrun/scvrun_test.go pattern: a shell script
// masquerading as the engine, driven by $SCV_STUB_MODE and appending every
// run invocation to $SCV_STUB_CALL_LOG so tests can prove the engine step
// ran even when the outer native skip hits.
package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
	"sentia/internal/gitutil"
	"sentia/internal/graph"
	"sentia/internal/model"
	"sentia/internal/scvrun"
	"sentia/internal/store"
)

// scvStubScript masquerades as the scv binary (same pattern as
// internal/scvrun/scvrun_test.go). $SCV_STUB_MODE selects the behavior:
// ok streams a minimal done NDJSON run; env_incomplete exits 9 (the
// engine's ENV_INCOMPLETE code); hold streams events then blocks until
// $SCV_STUB_RELEASE appears (progress-endpoint tests observe the running
// state mid-scan). Every `run` invocation appends its argv to
// $SCV_STUB_CALL_LOG; admin verbs (repo remove) exit clean.
const scvStubScript = `#!/bin/sh
if [ "$1" = "repo" ]; then
  exit 0
fi
echo "run $*" >> "$SCV_STUB_CALL_LOG"
case "$SCV_STUB_MODE" in
  ok)
    echo '{"id":"j_1","seq":1,"ts":"2026-11-14T00:00:00Z","type":"stage_started","stage":"checking"}'
    echo '{"id":"j_1","seq":2,"ts":"2026-11-14T00:00:01Z","type":"stage_finished","stage":"checking"}'
    echo '{"id":"j_1","seq":3,"ts":"2026-11-14T00:00:02Z","type":"job_result","stage":"done","detail":{"analysis_dir":"'"$SCV_STUB_ANALYSIS_DIR"'","perception_status":"ok"}}'
    exit 0
    ;;
  env_incomplete)
    echo "uv not found on PATH" >&2
    echo "install uv >= 0.4" >&2
    exit 9
    ;;
  hold)
    echo '{"id":"j_9","seq":1,"ts":"2026-11-14T00:00:00Z","type":"stage_started","stage":"checking"}'
    echo '{"id":"j_9","seq":2,"ts":"2026-11-14T00:00:01Z","type":"stage_finished","stage":"checking"}'
    echo '{"id":"j_9","seq":3,"ts":"2026-11-14T00:00:01Z","type":"degraded","stage":"checking","detail":{"reason":"llm-unconfigured"}}'
    while [ ! -f "$SCV_STUB_RELEASE" ]; do sleep 0.05; done
    echo '{"id":"j_9","seq":4,"ts":"2026-11-14T00:00:02Z","type":"job_result","stage":"done","detail":{"analysis_dir":"'"$SCV_STUB_ANALYSIS_DIR"'","perception_status":"ok"}}'
    exit 0
    ;;
esac
echo "stub failure: $SCV_STUB_MODE" >&2
exit ${SCV_STUB_EXIT:-1}
`

// bindScvSentinels registers the scvrun sentinel-to-code bindings that
// production performs in server.New — direct Server construction in tests
// skips New, and errcode.CodeOf needs the table for the SCV_ codes to
// resolve. RegisterSentinel is idempotent, so repeated calls are harmless.
func bindScvSentinels() {
	errcode.RegisterSentinel(scvrun.ErrLocked, errcode.SCV_RUN_LOCKED)
	errcode.RegisterSentinel(scvrun.ErrEnvIncomplete, errcode.SCV_ENV_INCOMPLETE)
	errcode.RegisterSentinel(scvrun.ErrVersionIncompatible, errcode.SCV_VERSION_INCOMPATIBLE)
	errcode.RegisterSentinel(scvrun.ErrCancelled, errcode.SCV_CANCELLED)
	errcode.RegisterSentinel(scvrun.ErrTimeout, errcode.SCV_TIMED_OUT)
	errcode.RegisterSentinel(scvrun.ErrRunFailed, errcode.SCV_RUN_FAILED)
}

// newScvScanApp builds a full test app (designs_test.go style) whose SCV
// step is a stub-backed scvrun.Runner. Returns the server, store, app,
// session token and the stub call-log path.
func newScvScanApp(t *testing.T) (*Server, *store.Store, *fiber.App, string, string) {
	t.Helper()
	bindScvSentinels()
	dir := t.TempDir()
	st, err := store.OpenPlain(dir+"/scvscan.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.SeedGroupsOnly(); err != nil {
		t.Fatal(err)
	}
	u, err := st.CreateUser("scvscan@test.local", "scvscan", "pass123", true, nil, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	token, err := st.CreateSession(u.ID)
	if err != nil {
		t.Fatal(err)
	}
	gr := graph.New(st, "")
	t.Cleanup(func() { gr.Close() })
	// Stub binary + the runtime marker Available() requires + the call log.
	stub := filepath.Join(dir, "scv")
	if err := os.WriteFile(stub, []byte(scvStubScript), 0o755); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(dir, "scvhome")
	if err := os.MkdirAll(filepath.Join(home, "perception"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "perception", "perceive.py"), []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	callLog := filepath.Join(dir, "calls.log")
	t.Setenv("SCV_STUB_CALL_LOG", callLog)
	t.Setenv("SCV_STUB_ANALYSIS_DIR", filepath.Join(home, "analysis", "r1"))
	s := &Server{St: st, DataDir: dir, G: gr,
		scv: &scvrun.Runner{Binary: stub, Home: home, Timeout: 10 * time.Second}}
	return s, st, s.Handler(), token, callLog
}

// newGitFixture creates a one-commit git working copy and returns its path
// (the scan chain needs a real HEAD for the outer skip to engage).
func newGitFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	git("init", "-q")
	git("config", "user.email", "scvscan@test.local")
	git("config", "user.name", "scv scan test")
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-q", "-m", "init")
	return dir
}

// scvScanRepo registers a repo bound to the given local working copy.
func scvScanRepo(t *testing.T, st *store.Store, url string) int64 {
	t.Helper()
	p := &model.Project{Name: "scv-proj"}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	r := &model.Repo{ProjectID: p.ID, Name: "scv-svc", URL: url}
	if err := st.CreateRepo(r, ""); err != nil {
		t.Fatal(err)
	}
	return r.ID
}

// scvScanResp decodes the POST /repos/:id/scan result (spec 1.1 shape).
type scvScanResp struct {
	Files       int    `json:"files"`
	Head        string `json:"head"`
	Incremental bool   `json:"incremental"`
	Skipped     bool   `json:"skipped"`
	Scv         struct {
		Available  bool   `json:"available"`
		Job        string `json:"job"`
		State      string `json:"state"`
		Skipped    bool   `json:"skipped"`
		SkipReason string `json:"skip_reason"`
		Graph      bool   `json:"graph"`
		Error      *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	} `json:"scv"`
}

// scvCalls counts the stub's run invocations.
func scvCalls(t *testing.T, logPath string) int {
	t.Helper()
	b, err := os.ReadFile(logPath)
	if err != nil {
		if os.IsNotExist(err) {
			return 0
		}
		t.Fatal(err)
	}
	n := 0
	for _, ln := range strings.Split(string(b), "\n") {
		if strings.TrimSpace(ln) != "" {
			n++
		}
	}
	return n
}

// postScan fires one scan request and decodes the result map.
func postScan(t *testing.T, app *fiber.App, token string, repoID int64, force bool) (int, scvScanResp) {
	t.Helper()
	code, body := designReq(t, app, token, fiber.MethodPost,
		fmt.Sprintf("/api/repos/%d/scan", repoID), map[string]any{"force": force})
	var resp scvScanResp
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatalf("decode scan body: %v; body=%s", err, body)
	}
	return code, resp
}

// TestScanSkipStillRunsScv is the spec 0 skip/HEAD fix: with LastHead==head
// and a file index present, the outer skip short-circuits the native chain
// only — the scv stub is still spawned (the engine's inner --skip-unchanged
// is the graph freshness authority).
func TestScanSkipStillRunsScv(t *testing.T) {
	_, st, app, token, callLog := newScvScanApp(t)
	t.Setenv("SCV_STUB_MODE", "ok")
	repoID := scvScanRepo(t, st, newGitFixture(t))

	// First scan: full native chain + a successful scv run.
	code, resp := postScan(t, app, token, repoID, false)
	if code != fiber.StatusOK {
		t.Fatalf("first scan status = %d, want 200", code)
	}
	if resp.Skipped || resp.Files == 0 || resp.Scv.State != "done" || resp.Scv.Error != nil {
		t.Fatalf("first scan resp = %+v, want full chain + scv done", resp)
	}
	if got := scvCalls(t, callLog); got != 1 {
		t.Fatalf("scv stub calls after first scan = %d, want 1", got)
	}
	repo, err := st.GetRepo(repoID)
	if err != nil {
		t.Fatal(err)
	}
	if repo.LastHead == "" {
		t.Fatal("first scan must record HEAD")
	}

	// Second scan, HEAD unchanged: outer skip hits (skipped=true) but the
	// stub is spawned again — the second call log line is the assertion.
	code, resp = postScan(t, app, token, repoID, false)
	if code != fiber.StatusOK {
		t.Fatalf("skip-round scan status = %d, want 200", code)
	}
	if !resp.Skipped || !resp.Incremental || resp.Files == 0 || !resp.Scv.Available {
		t.Fatalf("skip-round resp = %+v, want skipped=true incremental with scv stats", resp)
	}
	if got := scvCalls(t, callLog); got != 2 {
		t.Fatalf("scv stub calls after skip round = %d, want 2 (outer skip must still run the SCV step)", got)
	}
}

// TestScanScvFailurePartialSuccess is the spec 1.1 core change: a failing
// scv step (stub exit 9 -> ErrEnvIncomplete) no longer fails the request —
// POST /repos/:id/scan stays 200 with scv.state=failed and the typed error
// embedded, while the native chain's file index is still reported.
func TestScanScvFailurePartialSuccess(t *testing.T) {
	_, st, app, token, _ := newScvScanApp(t)
	t.Setenv("SCV_STUB_MODE", "env_incomplete")
	repoDir := newGitFixture(t)
	repoID := scvScanRepo(t, st, repoDir)

	code, resp := postScan(t, app, token, repoID, false)
	if code != fiber.StatusOK {
		t.Fatalf("scan status = %d, want 200 (partial success)", code)
	}
	if !resp.Scv.Available || resp.Scv.State != "failed" {
		t.Fatalf("scv stats = %+v, want available=true state=failed", resp.Scv)
	}
	if resp.Scv.Error == nil {
		t.Fatalf("scv error missing: %+v", resp)
	}
	if resp.Scv.Error.Code != "SCV_ENV_INCOMPLETE" {
		t.Fatalf("scv error code = %q, want SCV_ENV_INCOMPLETE", resp.Scv.Error.Code)
	}
	if resp.Scv.Error.Message == "" || strings.Contains(resp.Scv.Error.Message, "\n") {
		t.Fatalf("scv error message must be a non-empty single line, got %q", resp.Scv.Error.Message)
	}
	if resp.Skipped || resp.Files == 0 {
		t.Fatalf("native chain must succeed despite scv failure: %+v", resp)
	}
}

// TestScanScvFailureStillRecordsHead is the other half of the spec 0 fix:
// HEAD write-back follows native success and no longer depends on the scv
// outcome — without it, a failed graph build re-ran the whole native chain
// every round.
func TestScanScvFailureStillRecordsHead(t *testing.T) {
	_, st, app, token, _ := newScvScanApp(t)
	t.Setenv("SCV_STUB_MODE", "env_incomplete")
	repoDir := newGitFixture(t)
	repoID := scvScanRepo(t, st, repoDir)

	code, resp := postScan(t, app, token, repoID, false)
	if code != fiber.StatusOK || resp.Scv.State != "failed" {
		t.Fatalf("scan = %d %+v, want 200 with scv failed", code, resp)
	}
	wantHead, err := gitutil.HeadHash(repoDir)
	if err != nil {
		t.Fatal(err)
	}
	repo, err := st.GetRepo(repoID)
	if err != nil {
		t.Fatal(err)
	}
	if repo.LastHead != wantHead {
		t.Fatalf("repo.LastHead = %q, want %q (HEAD write-back must not depend on SCV success)", repo.LastHead, wantHead)
	}
}

// TestScvErrorDetail pins the {code, message} rendering of the embedded
// scv error: sentinel->code mapping, stderr-tail flattening onto one line,
// the uncoded fallback, and the 300-rune cap.
func TestScvErrorDetail(t *testing.T) {
	bindScvSentinels()
	tests := []struct {
		name     string
		err      error
		wantCode string
		wantMsg  string
	}{
		{
			name:     "sentinel code with flattened multi-line stderr tail",
			err:      fmt.Errorf("%w: uv not found on PATH\ninstall uv >= 0.4\n\nsee docs", scvrun.ErrEnvIncomplete),
			wantCode: "SCV_ENV_INCOMPLETE",
			wantMsg:  "scv: host environment incomplete: uv not found on PATH install uv >= 0.4 see docs",
		},
		{
			name:     "timeout sentinel keeps single-line message",
			err:      fmt.Errorf("%w after 20m0s (tail text)", scvrun.ErrTimeout),
			wantCode: "SCV_TIMED_OUT",
			wantMsg:  "scv: run exceeded wall-clock budget after 20m0s (tail text)",
		},
		{
			name:     "uncoded error falls back to SCV_RUN_FAILED",
			err:      errors.New("boom"),
			wantCode: "SCV_RUN_FAILED",
			wantMsg:  "boom",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := scvErrorDetail(tt.err)
			if got["code"] != tt.wantCode {
				t.Errorf("code = %v, want %v", got["code"], tt.wantCode)
			}
			if got["message"] != tt.wantMsg {
				t.Errorf("message = %v, want %v", got["message"], tt.wantMsg)
			}
		})
	}
	// Cap: an over-long message is truncated to exactly scvErrorMsgCap runes.
	got := scvErrorDetail(fmt.Errorf("%w: %s", scvrun.ErrRunFailed, strings.Repeat("x", 500)))
	msg, _ := got["message"].(string)
	if n := len([]rune(msg)); n != scvErrorMsgCap {
		t.Fatalf("message length = %d runes, want %d", n, scvErrorMsgCap)
	}
}
