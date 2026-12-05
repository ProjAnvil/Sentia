package chatbot

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"sentia/internal/embed"
	"sentia/internal/llm"
	"sentia/internal/model"
	"sentia/internal/secrets"
	"sentia/internal/store"
)

// TestAskUsesRegisteredProviderWithoutEnv pins the C1 regression: a normal
// registry deployment has no SENTIA_LLM_* env vars, so the chatbot provider must
// resolve the registered chat provider instead of degrading to rule-based text.
func TestAskUsesRegisteredProviderWithoutEnv(t *testing.T) {
	t.Setenv("SENTIA_LLM_BASE", "")
	t.Setenv("SENTIA_LLM_KEY", "")
	t.Setenv("SENTIA_LLM_MODEL", "")

	dir := t.TempDir()
	vault, err := secrets.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(dir+"/chat-registry.db", embed.NewLocal(384))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	st.SetVault(vault)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}

	var gotModel, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		gotModel, gotAuth = req.Model, r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"registry answer"}}]}`))
	}))
	defer srv.Close()

	p := model.LLMProvider{ID: "p-chat", Name: "chat", BaseURL: srv.URL, Model: "registry-model"}
	if err := st.CreateLLMProvider(&p, "registry-key"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetGlobalLLMProvider("p-chat"); err != nil {
		t.Fatal(err)
	}

	bot := New(st, llm.NewDescriptorProvider(st, llm.FeatureChat, llm.FromEnv()), nil)
	u, err := st.CreateUser("chat-registry@example.com", "Registry User", "pw", false,
		[]string{"product"}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	sessionID, err := bot.NewSession(u.ID, "registry session")
	if err != nil {
		t.Fatal(err)
	}

	ans, err := bot.Ask(context.Background(), u, sessionID, "hello")
	if err != nil {
		t.Fatal(err)
	}
	if ans.Degraded {
		t.Fatalf("registered chat provider must not degrade: %+v", ans)
	}
	if ans.Text != "registry answer" {
		t.Fatalf("answer = %q, want registry answer", ans.Text)
	}
	if gotModel != "registry-model" || gotAuth != "Bearer registry-key" {
		t.Fatalf("upstream request model=%q auth=%q", gotModel, gotAuth)
	}
}
