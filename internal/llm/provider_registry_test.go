package llm

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"sentia/internal/model"
	"sentia/internal/secrets"
	"sentia/internal/store"
)

type providerRequest struct {
	Model string
	Auth  string
	User  string
}

func providerUpstream(t *testing.T, got *providerRequest) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req chatReq
		_ = json.NewDecoder(r.Body).Decode(&req)
		*got = providerRequest{
			Model: req.Model,
			Auth:  r.Header.Get("Authorization"),
			User:  req.Messages[len(req.Messages)-1].Content,
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"}}]}`))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func providerTestStore(t *testing.T) *store.Store {
	t.Helper()
	dir := t.TempDir()
	st, err := store.OpenPlain(dir+"/providers.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	vault, err := secrets.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	st.SetVault(vault)
	return st
}

func createRegistryProvider(t *testing.T, st *store.Store, id, name, baseURL, providerModel, key string) {
	t.Helper()
	p := model.LLMProvider{ID: id, Name: name, BaseURL: baseURL, Model: providerModel}
	if err := st.CreateLLMProvider(&p, key); err != nil {
		t.Fatal(err)
	}
}

func TestNewProviderForBindingWinsAndDecrypts(t *testing.T) {
	st := providerTestStore(t)
	globalGot := providerRequest{}
	boundGot := providerRequest{}
	createRegistryProvider(t, st, "p-global", "global", providerUpstream(t, &globalGot), "global-model", "global-key")
	createRegistryProvider(t, st, "p-bound", "bound", providerUpstream(t, &boundGot), "bound-model", "bound-key")
	if err := st.SetGlobalLLMProvider("p-global"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetLLMProviderBinding("spec", "p-bound"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetSetting("llm.mask", "REDACTED"); err != nil {
		t.Fatal(err)
	}

	p, err := NewProviderFor(st, "spec")
	if err != nil {
		t.Fatal(err)
	}
	answer, err := p.Complete(context.Background(), "sys", "user REDACTED tail")
	if err != nil || answer != "ok" {
		t.Fatalf("Complete = %q, %v", answer, err)
	}
	if globalGot.Auth != "" {
		t.Fatalf("global provider was called: %+v", globalGot)
	}
	if boundGot.Auth != "Bearer bound-key" || boundGot.Model != "bound-model" {
		t.Fatalf("bound provider request = %+v", boundGot)
	}
	if boundGot.User != "user [REDACTED] tail" {
		t.Fatalf("masked user = %q", boundGot.User)
	}
}

func TestNewProviderForGlobalFallback(t *testing.T) {
	st := providerTestStore(t)
	got := providerRequest{}
	createRegistryProvider(t, st, "p-global", "global", providerUpstream(t, &got), "global-model", "global-key")
	if err := st.SetGlobalLLMProvider("p-global"); err != nil {
		t.Fatal(err)
	}

	p, err := NewProviderFor(st, "chat")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Complete(context.Background(), "sys", "hello"); err != nil {
		t.Fatal(err)
	}
	if got.Auth != "Bearer global-key" || got.Model != "global-model" {
		t.Fatalf("global provider request = %+v", got)
	}
}

func TestNewProviderForUnavailableAndUnknownFeature(t *testing.T) {
	st := providerTestStore(t)
	if _, err := NewProviderFor(st, "chat"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("no provider = %v, want ErrUnavailable", err)
	}
	createRegistryProvider(t, st, "p-global", "global", "https://global.test/v1", "m", "k")
	if err := st.SetGlobalLLMProvider("p-global"); err != nil {
		t.Fatal(err)
	}
	if _, err := NewProviderFor(st, "unknown"); !errors.Is(err, ErrUnknownProviderFeature) {
		t.Fatalf("unknown feature = %v, want ErrUnknownProviderFeature", err)
	}
}

func TestResolveProviderRecord(t *testing.T) {
	st := providerTestStore(t)
	createRegistryProvider(t, st, "p-global", "global", "https://global.test/v1", "global-model", "global-key")
	if err := st.SetGlobalLLMProvider("p-global"); err != nil {
		t.Fatal(err)
	}
	rec, err := ResolveProviderRecord(st, "kb")
	if err != nil {
		t.Fatal(err)
	}
	if rec.ID != "p-global" || rec.BaseURL != "https://global.test/v1" ||
		rec.Model != "global-model" || rec.Key != "global-key" {
		t.Fatalf("ProviderRecord = %+v", rec)
	}
}

func TestResolveProviderRecordByID(t *testing.T) {
	st := providerTestStore(t)
	createRegistryProvider(t, st, "p-direct", "direct", "https://direct.test/v1", "direct-model", "direct-key")
	rec, err := ResolveProviderRecordByID(st, "p-direct")
	if err != nil {
		t.Fatal(err)
	}
	if rec.ID != "p-direct" || rec.BaseURL != "https://direct.test/v1" ||
		rec.Model != "direct-model" || rec.Key != "direct-key" {
		t.Fatalf("ProviderRecord by id = %+v", rec)
	}
}

func TestResolveProviderRecordByIDUnavailable(t *testing.T) {
	st := providerTestStore(t)
	createRegistryProvider(t, st, "p-direct", "direct", "https://direct.test/v1", "direct-model", "direct-key")
	if _, err := ResolveProviderRecordByID(st, "missing"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("missing provider = %v, want ErrUnavailable", err)
	}
}

type stubProvider struct {
	available    bool
	answer       string
	completeCall int
}

func (p *stubProvider) Available() bool { return p.available }
func (p *stubProvider) Complete(context.Context, string, string) (string, error) {
	p.completeCall++
	return p.answer, nil
}
func (p *stubProvider) Stream(_ context.Context, _, _ string) (<-chan string, <-chan error) {
	out := make(chan string, 1)
	errc := make(chan error, 1)
	out <- p.answer
	close(out)
	errc <- nil
	close(errc)
	return out, errc
}
func (p *stubProvider) Structured(context.Context, string, string, map[string]any) (json.RawMessage, error) {
	return json.RawMessage(`{"ok":true}`), nil
}
func (p *stubProvider) WithTools(context.Context, string, string, []Tool) (string, error) {
	return p.answer, nil
}

func TestNewDescriptorProviderRegistryWins(t *testing.T) {
	st := providerTestStore(t)
	got := providerRequest{}
	createRegistryProvider(t, st, "p-chat", "chat", providerUpstream(t, &got), "registry-model", "registry-key")
	if err := st.SetGlobalLLMProvider("p-chat"); err != nil {
		t.Fatal(err)
	}
	fallback := &stubProvider{available: true, answer: "fallback"}
	p := NewDescriptorProvider(st, FeatureChat, fallback)
	answer, err := p.Complete(context.Background(), "sys", "hello")
	if err != nil || answer != "ok" {
		t.Fatalf("Complete = %q, %v", answer, err)
	}
	if fallback.completeCall != 0 {
		t.Fatalf("fallback called %d times, want 0", fallback.completeCall)
	}
	if got.Auth != "Bearer registry-key" || got.Model != "registry-model" {
		t.Fatalf("registry request = %+v", got)
	}
}

func TestNewDescriptorProviderUsesFallbackWhenRegistryEmpty(t *testing.T) {
	st := providerTestStore(t)
	fallback := &stubProvider{available: true, answer: "fallback"}
	p := NewDescriptorProvider(st, FeatureChat, fallback)
	if !p.Available() {
		t.Fatal("Available must reflect the fallback when the registry is empty")
	}
	answer, err := p.Complete(context.Background(), "sys", "hello")
	if err != nil || answer != "fallback" {
		t.Fatalf("Complete = %q, %v", answer, err)
	}
	if fallback.completeCall != 1 {
		t.Fatalf("fallback called %d times, want 1", fallback.completeCall)
	}
}

func TestNewDescriptorProviderResolvesOnEveryCall(t *testing.T) {
	st := providerTestStore(t)
	fallback := &stubProvider{available: false, answer: "fallback"}
	p := NewDescriptorProvider(st, FeatureChat, fallback)
	if p.Available() {
		t.Fatal("registry empty and fallback unavailable must be unavailable")
	}
	got := providerRequest{}
	createRegistryProvider(t, st, "p-chat", "chat", providerUpstream(t, &got), "registry-model", "registry-key")
	if err := st.SetGlobalLLMProvider("p-chat"); err != nil {
		t.Fatal(err)
	}
	if !p.Available() {
		t.Fatal("a wrapper created before registration must resolve the new registry state")
	}
	answer, err := p.Complete(context.Background(), "sys", "hello")
	if err != nil || answer != "ok" {
		t.Fatalf("Complete = %q, %v", answer, err)
	}
	if fallback.completeCall != 0 {
		t.Fatalf("fallback called %d times after registration, want 0", fallback.completeCall)
	}
}
