// scv_agent_scan_test.go: the agent-mode SCV path selection (spec
// 2026-11-15-scv-agent-docgen ADR-1) — a fake scvEmbedRunner pins the
// three-way choice without an engine runtime: active agent-mode wins over
// the subprocess path, an inactive one falls back to it, and agent-mode
// failures ride the partial-success stats with their typed error codes.
// The lang resolution (Accept-Language -> zh/en) is pinned over the same
// fake, which records what Run received.
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
	"sentia/internal/scvembed"
	"sentia/internal/scvrun"
	"sentia/internal/store"
)

// fakeScvEmbed satisfies the scvEmbedRunner seam with a scripted Run.
type fakeScvEmbed struct {
	active bool

	mu       sync.Mutex
	runs     int
	lastLang string
	lastSrc  string
	res      *scvembed.Result
	err      error
}

func (f *fakeScvEmbed) Active() bool { return f.active }

func (f *fakeScvEmbed) Run(_ context.Context, source, _ string, _ bool, lang string, _ func(scvrun.Event)) (*scvembed.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.runs++
	f.lastLang = lang
	f.lastSrc = source
	return f.res, f.err
}

// newAgentScanApp reuses the stub-subprocess fixture (newScvScanApp) and
// overlays the fake agent-mode runner: the subprocess stub stays armed so
// the fallback tests prove the selection, not just the winner. Returns
// the store, app, token and the stub call-log path.
func newAgentScanApp(t *testing.T, fake *fakeScvEmbed) (*store.Store, *fiber.App, string, string) {
	t.Helper()
	s, st, app, token, callLog := newScvScanApp(t)
	s.scvEmbed = fake
	return st, app, token, callLog
}

// agentScanResp decodes the agent-mode stats extension of POST /scan.
type agentScanResp struct {
	Scv struct {
		Available bool     `json:"available"`
		Engine    string   `json:"engine"`
		State     string   `json:"state"`
		Lang      string   `json:"lang"`
		Docs      []string `json:"docs"`
		Error     *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	} `json:"scv"`
}

func postScanAcceptLang(t *testing.T, app *fiber.App, token string, repoID int64, acceptLang string) (int, agentScanResp) {
	t.Helper()
	req := httptest.NewRequest(fiber.MethodPost, fmt.Sprintf("/api/repos/%d/scan", repoID), nil)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	if acceptLang != "" {
		req.Header.Set("Accept-Language", acceptLang)
	}
	resp, err := app.Test(req, 10000)
	if err != nil {
		t.Fatalf("app.Test(scan): %v", err)
	}
	raw, _ := io.ReadAll(resp.Body)
	var out agentScanResp
	if err := json.Unmarshal([]byte(unwrapAPIEnvelope(string(raw))), &out); err != nil {
		t.Fatalf("decode scan body: %v; body=%s", err, raw)
	}
	return resp.StatusCode, out
}

func okAgentResult(lang string) *scvembed.Result {
	return &scvembed.Result{
		JobID: "j_agent", State: "done", AnalysisDir: "/analysis/r1",
		Stages: []string{"checking", "perceiving", "generating"}, Lang: lang,
		Docs: []string{"/analysis/r1/README.md", "/analysis/r1/SUMMARY.md", "/analysis/r1/ARCHITECTURE.md", "/analysis/r1/FILE_INDEX.md"},
	}
}

// TestScanAgentModeWinsOverSubprocess: with the agent path active, the
// scan takes it and the subprocess stub is never spawned.
func TestScanAgentModeWinsOverSubprocess(t *testing.T) {
	fake := &fakeScvEmbed{active: true, res: okAgentResult("zh")}
	st, app, token, callLog := newAgentScanApp(t, fake)
	t.Setenv("SCV_STUB_MODE", "ok")
	repoID := scvScanRepo(t, st, newGitFixture(t))

	code, resp := postScanAcceptLang(t, app, token, repoID, "")
	if code != fiber.StatusOK {
		t.Fatalf("scan status = %d, want 200", code)
	}
	if resp.Scv.Engine != "agent" || resp.Scv.State != "done" {
		t.Fatalf("scv stats = %+v, want engine=agent state=done", resp.Scv)
	}
	if len(resp.Scv.Docs) != 4 {
		t.Fatalf("docs = %v, want the four documents", resp.Scv.Docs)
	}
	if resp.Scv.Lang != "zh" {
		t.Fatalf("lang = %q, want zh default without Accept-Language", resp.Scv.Lang)
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if fake.runs != 1 {
		t.Fatalf("agent runs = %d, want 1", fake.runs)
	}
	if got := scvCalls(t, callLog); got != 0 {
		t.Fatalf("subprocess stub calls = %d, want 0 (agent mode must bypass it)", got)
	}
}

// TestScanAgentModeInactiveFallsBack: an inactive agent path leaves the
// subprocess path exactly as before.
func TestScanAgentModeInactiveFallsBack(t *testing.T) {
	fake := &fakeScvEmbed{active: false, res: okAgentResult("zh")}
	st, app, token, callLog := newAgentScanApp(t, fake)
	t.Setenv("SCV_STUB_MODE", "ok")
	repoID := scvScanRepo(t, st, newGitFixture(t))

	code, resp := postScanAcceptLang(t, app, token, repoID, "")
	if code != fiber.StatusOK {
		t.Fatalf("scan status = %d, want 200", code)
	}
	if resp.Scv.Engine != "" || resp.Scv.State != "done" {
		t.Fatalf("scv stats = %+v, want subprocess shape (no engine key)", resp.Scv)
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if fake.runs != 0 {
		t.Fatalf("agent runs = %d, want 0 (inactive path never runs)", fake.runs)
	}
	if got := scvCalls(t, callLog); got != 1 {
		t.Fatalf("subprocess stub calls = %d, want 1 (fallback must reach it)", got)
	}
}

// TestScanAgentModeLangResolution: Accept-Language en selects the English
// assets; an explicit zh and an absent header keep the engine default.
func TestScanAgentModeLangResolution(t *testing.T) {
	fake := &fakeScvEmbed{active: true, res: okAgentResult("en")}
	st, app, token, _ := newAgentScanApp(t, fake)
	repoID := scvScanRepo(t, st, newGitFixture(t))

	code, resp := postScanAcceptLang(t, app, token, repoID, "en-US,en;q=0.9")
	if code != fiber.StatusOK || resp.Scv.Lang != "en" {
		t.Fatalf("scan = %d lang=%q, want 200 en", code, resp.Scv.Lang)
	}
	fake.mu.Lock()
	if fake.lastLang != "en" {
		fake.mu.Unlock()
		t.Fatalf("Run lang = %q, want en", fake.lastLang)
	}
	fake.mu.Unlock()

	code, resp = postScanAcceptLang(t, app, token, repoID, "zh-CN,zh;q=0.9")
	if code != fiber.StatusOK || resp.Scv.Lang != "zh" {
		t.Fatalf("scan = %d lang=%q, want 200 zh", code, resp.Scv.Lang)
	}
}

// TestScanAgentModeErrorPartialSuccess: an agent-mode failure keeps the
// partial-success contract — 200 with the typed code in stats.scv.error.
func TestScanAgentModeErrorPartialSuccess(t *testing.T) {
	bindScvSentinels()
	errcode.RegisterSentinel(scvembed.ErrDocGenFailed, errcode.SCV_DOCGEN_FAILED)
	errcode.RegisterSentinel(scvembed.ErrStageTimeout, errcode.SCV_STAGE_TIMEOUT)
	fake := &fakeScvEmbed{active: true, err: fmt.Errorf("%w: model refused after 2 attempts", scvembed.ErrDocGenFailed)}
	st, app, token, _ := newAgentScanApp(t, fake)
	repoID := scvScanRepo(t, st, newGitFixture(t))

	code, resp := postScanAcceptLang(t, app, token, repoID, "")
	if code != fiber.StatusOK {
		t.Fatalf("scan status = %d, want 200 (partial success)", code)
	}
	if resp.Scv.Engine != "agent" || resp.Scv.State != "failed" {
		t.Fatalf("scv stats = %+v, want engine=agent state=failed", resp.Scv)
	}
	if resp.Scv.Error == nil || resp.Scv.Error.Code != "SCV_DOCGEN_FAILED" {
		t.Fatalf("scv error = %+v, want SCV_DOCGEN_FAILED", resp.Scv.Error)
	}
}
