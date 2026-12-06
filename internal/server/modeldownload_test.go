// modeldownload_test.go: the D9 background rembed model download — PUT
// /api/settings that switches llm.embed_provider to rembed (or changes
// llm.embed_model while rembed is active) starts a background slot; GET
// /api/settings/embed-model is always 200 with the slot state
// {state, model, bytes, total?, percent?, error?}; a completed download
// swaps the model in via store.SetEmbedder (version domain rembed:<ref>),
// a failed one keeps the old embedder untouched. The download+load step is
// a startRunField-style Server seam (scvembed.Runner precedent) so the slot
// machinery is covered without the Hugging Face network.
package server

import (
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/embed"
	"sentia/internal/errcode"
	"sentia/internal/store"
)

// stubRembedEmbedder is the scripted loader's stand-in for a loaded rembed
// model: store.EmbedDim vectors plus the rembed:<ref> version domain, so the
// swap-in is observable through st.EmbedderVersion().
type stubRembedEmbedder struct{ version string }

func (e *stubRembedEmbedder) Dim() int { return store.EmbedDim }
func (e *stubRembedEmbedder) Embed(string) ([]float32, error) {
	return make([]float32, store.EmbedDim), nil
}
func (e *stubRembedEmbedder) Version() string { return e.version }

// embedModelGet fetches GET /api/settings/embed-model once and asserts the
// always-200 contract (a 404/error would trip the frontend interceptor and
// "no download" is a normal answer — handleScanProgress precedent).
func embedModelGet(t *testing.T, app *fiber.App, token string) map[string]any {
	t.Helper()
	code, raw := designReq(t, app, token, fiber.MethodGet, "/api/settings/embed-model", nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET /api/settings/embed-model = %d %s (want 200: the endpoint is always 200)", code, raw)
	}
	m := map[string]any{}
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatalf("embed-model state %q is not JSON: %v", raw, err)
	}
	return m
}

// embedModelWait polls GET /api/settings/embed-model until the slot reaches
// wantState (or the deadline expires).
func embedModelWait(t *testing.T, app *fiber.App, token, wantState string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		m := embedModelGet(t, app, token)
		if state, _ := m["state"].(string); state == wantState {
			return m
		}
		if time.Now().After(deadline) {
			t.Fatalf("embed-model slot never reached %q (last: %v)", wantState, m)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// embedModelNum returns a numeric response field as float64.
func embedModelNum(t *testing.T, m map[string]any, key string) float64 {
	t.Helper()
	v, ok := m[key].(float64)
	if !ok {
		t.Fatalf("embed-model field %q = %v (%T), want a number", key, m[key], m[key])
	}
	return v
}

// TestModelDownloadLifecycle: the full slot round trip. idle before any
// trigger; switching llm.embed_provider to rembed starts the background
// download of the effective ref (llm.embed_model or the default) whose
// progress callback drives bytes/total/percent; completion swaps the model
// in (version domain rembed:<ref>); changing the model ref while rembed is
// active retriggers with the new ref; re-PUTting the provider when the
// target model is already active starts nothing; switching back to local
// swaps the local embedder in (D9 hot-reload principle).
func TestModelDownloadLifecycle(t *testing.T) {
	s, st, app, token := designTestApp(t)

	var mu sync.Mutex
	var calls []string
	release := make(chan struct{})
	s.embedModelLoad = func(ref string, progress func(bytes, total int64)) (store.Embedder, error) {
		mu.Lock()
		calls = append(calls, ref)
		mu.Unlock()
		progress(50, 100)
		if ref == embed.DefaultRembedRef {
			<-release // hold the default-ref download open so "downloading" is observable
		}
		return &stubRembedEmbedder{version: "rembed:" + ref}, nil
	}

	// Before any trigger: always-200 idle, bytes 0, no total/percent.
	m := embedModelGet(t, app, token)
	if state, _ := m["state"].(string); state != "idle" {
		t.Fatalf("initial state = %q, want idle", m["state"])
	}
	if got := embedModelNum(t, m, "bytes"); got != 0 {
		t.Fatalf("initial bytes = %v, want 0", got)
	}
	if _, has := m["total"]; has {
		t.Fatalf("idle state carries total: %v", m["total"])
	}
	if _, has := m["percent"]; has {
		t.Fatalf("idle state carries percent: %v", m["percent"])
	}
	if _, has := m["error"]; has {
		t.Fatalf("idle state carries error: %v", m["error"])
	}

	// Switching the provider to rembed triggers the download of the default
	// ref (llm.embed_model is unset).
	code, _ := putSetting(t, app, token, "llm.embed_provider", "rembed")
	if code != fiber.StatusOK {
		t.Fatalf("PUT provider rembed: status %d, want 200", code)
	}
	// Mid-flight: downloading with the progress callback's bytes/total and
	// the derived percent. Poll until the callback has landed.
	deadline := time.Now().Add(15 * time.Second)
	for {
		m = embedModelGet(t, app, token)
		if state, _ := m["state"].(string); state == "downloading" &&
			embedModelNum(t, m, "bytes") == 50 && embedModelNum(t, m, "total") == 100 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("slot never showed downloading 50/100 (last: %v)", m)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if model, _ := m["model"].(string); model != embed.DefaultRembedRef {
		t.Fatalf("downloading model = %q, want the default ref %q", m["model"], embed.DefaultRembedRef)
	}
	if got := embedModelNum(t, m, "percent"); got != 50 {
		t.Fatalf("downloading percent = %v, want 50", got)
	}

	// Completing the download swaps the model in atomically: the version
	// domain follows the new embedder while the old provider served until now.
	close(release)
	m = embedModelWait(t, app, token, "done")
	if _, has := m["error"]; has {
		t.Fatalf("done state carries an error: %v", m["error"])
	}
	if got := embedModelNum(t, m, "bytes"); got != 50 {
		t.Fatalf("done bytes = %v, want 50", got)
	}
	if got := st.EmbedderVersion(); got != "rembed:"+embed.DefaultRembedRef {
		t.Fatalf("EmbedderVersion after done = %q, want rembed:%s", got, embed.DefaultRembedRef)
	}

	// Changing the model ref while rembed is active retriggers with the new ref.
	code, _ = putSetting(t, app, token, "llm.embed_model", "org/other-model")
	if code != fiber.StatusOK {
		t.Fatalf("PUT embed_model: status %d, want 200", code)
	}
	m = embedModelWait(t, app, token, "done")
	if model, _ := m["model"].(string); model != "org/other-model" {
		t.Fatalf("retrigger model = %q, want org/other-model", m["model"])
	}
	if got := st.EmbedderVersion(); got != "rembed:org/other-model" {
		t.Fatalf("EmbedderVersion after retrigger = %q, want rembed:org/other-model", got)
	}

	// Re-PUTting the provider with the target model already active starts
	// nothing (the embedder's version domain equals the effective ref).
	code, _ = putSetting(t, app, token, "llm.embed_provider", "rembed")
	if code != fiber.StatusOK {
		t.Fatalf("re-PUT provider rembed: status %d, want 200", code)
	}
	time.Sleep(150 * time.Millisecond) // a spurious run would append to calls within this window
	mu.Lock()
	n := len(calls)
	mu.Unlock()
	if n != 2 {
		t.Fatalf("loader calls = %d after the redundant PUT, want 2 (no retrigger)", n)
	}

	// Switching back to local swaps the local hash embedder in — the settings
	// never lie about the active provider (D9 hot-reload principle).
	code, _ = putSetting(t, app, token, "llm.embed_provider", "local")
	if code != fiber.StatusOK {
		t.Fatalf("PUT provider local: status %d, want 200", code)
	}
	if got := st.EmbedderVersion(); got != store.LocalEmbedderVersion {
		t.Fatalf("EmbedderVersion after switching to local = %q, want %q", got, store.LocalEmbedderVersion)
	}
}

// TestModelDownloadFailureKeepsOld: a failing download settles the slot on
// failed with the coded error and leaves the old embedder in place
// (SetEmbedder is not called). A model-key PUT while the provider is local
// never starts a download; re-PUTting the model key after a failure retries
// (the retry path Task 9's retry button uses).
func TestModelDownloadFailureKeepsOld(t *testing.T) {
	s, st, app, token := designTestApp(t)

	var calls int
	s.embedModelLoad = func(ref string, progress func(bytes, total int64)) (store.Embedder, error) {
		calls++
		progress(10, 0) // indeterminate: bytes flow, no total
		return nil, errors.New("network unreachable")
	}

	// Provider local (unset): a model-key PUT must not start any download.
	code, _ := putSetting(t, app, token, "llm.embed_model", "org/x")
	if code != fiber.StatusOK {
		t.Fatalf("PUT embed_model under local provider: status %d, want 200", code)
	}
	m := embedModelGet(t, app, token)
	if state, _ := m["state"].(string); state != "idle" {
		t.Fatalf("state after a model PUT under the local provider = %q, want idle", m["state"])
	}
	if calls != 0 {
		t.Fatalf("loader ran %d time(s) under the local provider, want 0", calls)
	}

	// A distinguishable old embedder, planted AFTER the local-provider check
	// (a rembed embedder under a local provider setting would be swapped back
	// by design): its version domain must survive the failed download.
	st.SetEmbedder(&stubRembedEmbedder{version: "rembed:old/model"})
	if got := st.EmbedderVersion(); got != "rembed:old/model" {
		t.Fatalf("fixture EmbedderVersion = %q, want rembed:old/model", got)
	}

	// Switching the provider to rembed downloads the configured org/x — and fails.
	code, _ = putSetting(t, app, token, "llm.embed_provider", "rembed")
	if code != fiber.StatusOK {
		t.Fatalf("PUT provider rembed: status %d, want 200", code)
	}
	m = embedModelWait(t, app, token, "failed")
	e, _ := m["error"].(map[string]any)
	if e == nil {
		t.Fatalf("failed state carries no error object: %v", m)
	}
	if e["code"] != string(errcode.EMBED_MODEL_DOWNLOAD_FAILED) {
		t.Fatalf("error code = %v, want EMBED_MODEL_DOWNLOAD_FAILED", e["code"])
	}
	if msg, _ := e["message"].(string); !strings.Contains(msg, "network unreachable") {
		t.Fatalf("error message %q must carry the raw failure", msg)
	}
	if model, _ := m["model"].(string); model != "org/x" {
		t.Fatalf("failed model = %q, want org/x", m["model"])
	}
	// The old embedder stays: no SetEmbedder call happened.
	if got := st.EmbedderVersion(); got != "rembed:old/model" {
		t.Fatalf("EmbedderVersion after failure = %q, want the old rembed:old/model", got)
	}
	if calls != 1 {
		t.Fatalf("loader calls = %d, want 1", calls)
	}

	// Re-PUTting the same model key retries the download (the retry button path).
	code, _ = putSetting(t, app, token, "llm.embed_model", "org/x")
	if code != fiber.StatusOK {
		t.Fatalf("retry PUT embed_model: status %d, want 200", code)
	}
	embedModelWait(t, app, token, "failed")
	if calls != 2 {
		t.Fatalf("loader calls after retry = %d, want 2", calls)
	}
	if got := st.EmbedderVersion(); got != "rembed:old/model" {
		t.Fatalf("EmbedderVersion after the retried failure = %q, want rembed:old/model", got)
	}
}

// closableStubRembed is stubRembedEmbedder plus a Close recorder, for the
// discard path: the loaded model must be closed, not leaked.
type closableStubRembed struct {
	stubRembedEmbedder
	closed *atomic.Bool
}

func (e *closableStubRembed) Close() error { e.closed.Store(true); return nil }

// TestModelDownloadDiscardedOnProviderSwitchAway (T8 review): a download in
// flight when the provider switches away from rembed must NOT swap its model
// in afterwards — the PUT already swapped the local embedder in, and a late
// rembed swap would resurrect a provider the user just turned off. The
// finished model is closed (discarded) and the slot settles failed with the
// discard reason.
func TestModelDownloadDiscardedOnProviderSwitchAway(t *testing.T) {
	s, st, app, token := designTestApp(t)

	release := make(chan struct{})
	var closed atomic.Bool
	s.embedModelLoad = func(ref string, progress func(bytes, total int64)) (store.Embedder, error) {
		progress(25, 50)
		<-release // hold the download open so the provider switch lands mid-flight
		return &closableStubRembed{stubRembedEmbedder{version: "rembed:" + ref}, &closed}, nil
	}

	code, _ := putSetting(t, app, token, "llm.embed_provider", "rembed")
	if code != fiber.StatusOK {
		t.Fatalf("PUT provider rembed: status %d, want 200", code)
	}
	// Wait until the loader is inside the download (progress landed).
	deadline := time.Now().Add(15 * time.Second)
	for {
		m := embedModelGet(t, app, token)
		if state, _ := m["state"].(string); state == "downloading" && embedModelNum(t, m, "bytes") == 25 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("slot never showed downloading 25/50 (last: %v)", m)
		}
		time.Sleep(20 * time.Millisecond)
	}

	// Mid-download provider switch away: the local embedder swaps in now.
	code, _ = putSetting(t, app, token, "llm.embed_provider", "local")
	if code != fiber.StatusOK {
		t.Fatalf("PUT provider local mid-download: status %d, want 200", code)
	}
	if got := st.EmbedderVersion(); got != store.LocalEmbedderVersion {
		t.Fatalf("EmbedderVersion after switching to local = %q, want %q", got, store.LocalEmbedderVersion)
	}

	// The download finishes: the loaded model is closed and discarded, never
	// swapped in — the local embedder stays active.
	close(release)
	m := embedModelWait(t, app, token, "failed")
	e, _ := m["error"].(map[string]any)
	if e == nil {
		t.Fatalf("discarded state carries no error object: %v", m)
	}
	// Cross-layer contract: the web UI's discard-benign detection matches this exact
	// substring (web/src/ui/settings/EmbeddingCard.vue), so rewording the Go message
	// silently regresses the card to error styling — pin the wording here.
	if msg, _ := e["message"].(string); !strings.Contains(msg, "loaded but discarded") {
		t.Fatalf("error message %q must contain the pinned substring \"loaded but discarded\"", msg)
	}
	if !closed.Load() {
		t.Fatal("the loaded model was not closed on discard — leaked embedder")
	}
	if got := st.EmbedderVersion(); got != store.LocalEmbedderVersion {
		t.Fatalf("EmbedderVersion after the discarded download = %q, want the local %q (no late rembed swap)", got, store.LocalEmbedderVersion)
	}
}

// TestEmbedModelChainNextOwnershipGuard (T8 review): after a runner settles
// its slot, chaining to the newest target is allowed ONLY while that slot is
// still the current one. A newer runner spawned in the settle→chain window
// replaces s.embedModelSlot, and pointer identity must stop the old runner
// from double-running the ref.
func TestEmbedModelChainNextOwnershipGuard(t *testing.T) {
	s, st, _, _ := designTestApp(t)
	if err := st.SetSetting("llm.embed_provider", "rembed"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetSetting("llm.embed_model", "org/b"); err != nil {
		t.Fatal(err)
	}
	mySlot := &modelDownloadSlot{State: embedModelStateDone, Model: "org/a"}
	s.embedModelSlot = mySlot

	// Owner of the current slot, settings moved to a new ref: chain to it.
	if got := s.embedModelChainNext(mySlot, "org/a"); got != "org/b" {
		t.Fatalf("chainNext as owner = %q, want org/b", got)
	}
	// Superseded: a newer runner replaced the slot pointer — no chaining.
	s.embedModelSlot = &modelDownloadSlot{State: embedModelStateDownloading, Model: "org/b"}
	if got := s.embedModelChainNext(mySlot, "org/a"); got != "" {
		t.Fatalf("chainNext after supersession = %q, want \"\" (a newer runner owns the target)", got)
	}
	// Owner again but the target is unchanged: stop.
	s.embedModelSlot = mySlot
	if err := st.SetSetting("llm.embed_model", "org/a"); err != nil {
		t.Fatal(err)
	}
	if got := s.embedModelChainNext(mySlot, "org/a"); got != "" {
		t.Fatalf("chainNext with an unchanged target = %q, want \"\"", got)
	}
}
