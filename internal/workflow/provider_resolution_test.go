package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"sentia/internal/llm"
	"sentia/internal/model"
	"sentia/internal/secrets"
	"sentia/internal/store"
)

func TestTaskLLMUsesRegistryProvider(t *testing.T) {
	dir := t.TempDir()
	st, err := store.OpenPlain(dir+"/workflow.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	vault, err := secrets.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	st.SetVault(vault)

	var gotModel, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotModel, gotAuth = body.Model, r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"}}]}`))
	}))
	defer srv.Close()

	provider := model.LLMProvider{ID: "p1", Name: "primary", BaseURL: srv.URL, Model: "spec-model"}
	if err := st.CreateLLMProvider(&provider, "spec-key"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetGlobalLLMProvider(provider.ID); err != nil {
		t.Fatal(err)
	}
	e := New(st, noopLLM{})
	p, err := e.taskLLM(llm.FeatureSpec)
	if err != nil {
		t.Fatal(err)
	}
	answer, err := p.Complete(context.Background(), "sys", "user")
	if err != nil || answer != "ok" {
		t.Fatalf("Complete = %q, %v", answer, err)
	}
	if gotModel != "spec-model" || gotAuth != "Bearer spec-key" {
		t.Fatalf("provider request model=%q auth=%q", gotModel, gotAuth)
	}
}

func TestTaskLLMFallsBackToInjectedProvider(t *testing.T) {
	st, err := store.OpenPlain(t.TempDir()+"/workflow.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	e := New(st, noopLLM{})
	p, err := e.taskLLM(llm.FeatureSpec)
	if err != nil {
		t.Fatalf("unavailable registry must degrade to Engine.LLM: %v", err)
	}
	if p.Available() {
		t.Fatal("injected fallback provider should be unavailable")
	}
	if _, err := e.taskLLM("unknown"); !errors.Is(err, llm.ErrUnknownProviderFeature) {
		t.Fatalf("unknown feature = %v, want ErrUnknownProviderFeature", err)
	}
}
