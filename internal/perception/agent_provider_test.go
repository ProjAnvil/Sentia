package perception

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/projanvil/langchain-golang/core/messages"

	"sentia/internal/llm"
	"sentia/internal/model"
	"sentia/internal/secrets"
	"sentia/internal/store"
)

func chatModelTestStore(t *testing.T) *store.Store {
	t.Helper()
	dir := t.TempDir()
	st, err := store.OpenPlain(dir+"/chatmodel.db", nil)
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

func createChatModelProvider(t *testing.T, st *store.Store, id, name, baseURL, providerModel, key string) {
	t.Helper()
	p := model.LLMProvider{ID: id, Name: name, BaseURL: baseURL, Model: providerModel}
	if err := st.CreateLLMProvider(&p, key); err != nil {
		t.Fatal(err)
	}
}

func TestNewChatModelForFeatureUsesBoundProvider(t *testing.T) {
	st := chatModelTestStore(t)
	var gotModel, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotModel, gotAuth = body.Model, r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"chatcmpl-1","object":"chat.completion","created":1,"model":"bound-model","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
	}))
	defer srv.Close()

	createChatModelProvider(t, st, "p-global", "global", "http://127.0.0.1:1/v1", "global-model", "global-key")
	createChatModelProvider(t, st, "p-bound", "bound", srv.URL, "bound-model", "bound-key")
	if err := st.SetGlobalLLMProvider("p-global"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetLLMProviderBinding("kb", "p-bound"); err != nil {
		t.Fatal(err)
	}

	cm, err := NewChatModelForFeature(st, "kb")
	if err != nil {
		t.Fatal(err)
	}
	out, err := cm.Invoke(context.Background(), []messages.Message{messages.Human("hello")})
	if err != nil {
		t.Fatal(err)
	}
	if out.Content != "ok" || gotModel != "bound-model" || gotAuth != "Bearer bound-key" {
		t.Fatalf("response=%q model=%q auth=%q", out.Content, gotModel, gotAuth)
	}
}

func TestNewChatModelForFeatureFallsBackToGlobal(t *testing.T) {
	st := chatModelTestStore(t)
	createChatModelProvider(t, st, "p-global", "global", "http://127.0.0.1:1/v1", "global-model", "global-key")
	if err := st.SetGlobalLLMProvider("p-global"); err != nil {
		t.Fatal(err)
	}
	if _, err := NewChatModelForFeature(st, "perception"); err != nil {
		t.Fatalf("global fallback: %v", err)
	}
}

func TestNewChatModelForFeatureErrors(t *testing.T) {
	st := chatModelTestStore(t)
	if _, err := NewChatModelForFeature(st, "chat"); !errors.Is(err, llm.ErrUnavailable) {
		t.Fatalf("no provider = %v, want ErrUnavailable", err)
	}
	if _, err := NewChatModelForFeature(st, "unknown"); !errors.Is(err, llm.ErrUnknownProviderFeature) {
		t.Fatalf("unknown feature = %v, want ErrUnknownProviderFeature", err)
	}
}

func TestNewChatModelForProviderUsesSelectedProvider(t *testing.T) {
	st := chatModelTestStore(t)
	var gotModel, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotModel, gotAuth = body.Model, r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"chatcmpl-2","object":"chat.completion","created":1,"model":"selected-model","choices":[{"index":0,"message":{"role":"assistant","content":"selected"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
	}))
	defer srv.Close()

	createChatModelProvider(t, st, "p-global", "global", "http://127.0.0.1:1/v1", "global-model", "global-key")
	createChatModelProvider(t, st, "p-selected", "selected", srv.URL, "selected-model", "selected-key")
	if err := st.SetGlobalLLMProvider("p-global"); err != nil {
		t.Fatal(err)
	}

	cm, err := NewChatModelForProvider(st, "p-selected")
	if err != nil {
		t.Fatal(err)
	}
	out, err := cm.Invoke(context.Background(), []messages.Message{messages.Human("hello")})
	if err != nil {
		t.Fatal(err)
	}
	if out.Content != "selected" || gotModel != "selected-model" || gotAuth != "Bearer selected-key" {
		t.Fatalf("response=%q model=%q auth=%q", out.Content, gotModel, gotAuth)
	}
}

func TestNewChatModelForProviderUnavailable(t *testing.T) {
	st := chatModelTestStore(t)
	if _, err := NewChatModelForProvider(st, "missing"); !errors.Is(err, llm.ErrUnavailable) {
		t.Fatalf("missing provider = %v, want ErrUnavailable", err)
	}
}

func TestNewChatModelForFeatureWithFallbackRegistryWins(t *testing.T) {
	st := chatModelTestStore(t)
	var gotModel, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotModel, gotAuth = body.Model, r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"chatcmpl-3","object":"chat.completion","created":1,"model":"registry-model","choices":[{"index":0,"message":{"role":"assistant","content":"registry"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
	}))
	defer srv.Close()

	envSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"chatcmpl-4","object":"chat.completion","created":1,"model":"env-model","choices":[{"index":0,"message":{"role":"assistant","content":"env"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
	}))
	defer envSrv.Close()
	t.Setenv("SENTIA_LLM_BASE", envSrv.URL)
	t.Setenv("SENTIA_LLM_KEY", "env-key")
	t.Setenv("SENTIA_LLM_MODEL", "env-model")

	createChatModelProvider(t, st, "p-registry", "registry", srv.URL, "registry-model", "registry-key")
	if err := st.SetGlobalLLMProvider("p-registry"); err != nil {
		t.Fatal(err)
	}
	cm, err := NewChatModelForFeatureWithFallback(st, llm.FeatureChat, llm.FromEnv())
	if err != nil {
		t.Fatal(err)
	}
	out, err := cm.Invoke(context.Background(), []messages.Message{messages.Human("hello")})
	if err != nil {
		t.Fatal(err)
	}
	if out.Content != "registry" || gotModel != "registry-model" || gotAuth != "Bearer registry-key" {
		t.Fatalf("response=%q model=%q auth=%q", out.Content, gotModel, gotAuth)
	}
}

func TestNewChatModelForFeatureWithFallbackUsesEnv(t *testing.T) {
	st := chatModelTestStore(t)
	var gotModel, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotModel, gotAuth = body.Model, r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"chatcmpl-5","object":"chat.completion","created":1,"model":"gpt-4o-mini","choices":[{"index":0,"message":{"role":"assistant","content":"env"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
	}))
	defer srv.Close()

	t.Setenv("SENTIA_LLM_BASE", srv.URL+"/")
	t.Setenv("SENTIA_LLM_KEY", "env-key")
	t.Setenv("SENTIA_LLM_MODEL", "")

	cm, err := NewChatModelForFeatureWithFallback(st, llm.FeatureChat, llm.FromEnv())
	if err != nil {
		t.Fatal(err)
	}
	out, err := cm.Invoke(context.Background(), []messages.Message{messages.Human("hello")})
	if err != nil {
		t.Fatal(err)
	}
	if out.Content != "env" || gotModel != "gpt-4o-mini" || gotAuth != "Bearer env-key" {
		t.Fatalf("response=%q model=%q auth=%q", out.Content, gotModel, gotAuth)
	}
}

func TestNewChatModelForFeatureWithFallbackErrors(t *testing.T) {
	st := chatModelTestStore(t)
	t.Setenv("SENTIA_LLM_BASE", "")
	t.Setenv("SENTIA_LLM_KEY", "")
	t.Setenv("SENTIA_LLM_MODEL", "")
	if _, err := NewChatModelForFeatureWithFallback(st, llm.FeatureChat, llm.FromEnv()); !errors.Is(err, llm.ErrUnavailable) {
		t.Fatalf("no registry and no env = %v, want ErrUnavailable", err)
	}
	if _, err := NewChatModelForFeatureWithFallback(st, llm.FeatureChat, nil); !errors.Is(err, llm.ErrUnavailable) {
		t.Fatalf("nil fallback = %v, want ErrUnavailable", err)
	}
}
