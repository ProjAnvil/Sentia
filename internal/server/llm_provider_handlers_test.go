// llm_provider_handlers_test.go: full-stack tests for the admin provider
// registry API (2026-12-05 provider-registry spec §3.5) — routes, RBAC, key
// masking, global switch, feature bindings, delete guards and connection test.
package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/model"
	"sentia/internal/secrets"
	"sentia/internal/store"
)

func llmProviderTestApp(t *testing.T) (*Server, *store.Store, *fiber.App, string, string) {
	t.Helper()
	s, st, app, admin := designTestApp(t)
	vault, err := secrets.New(s.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	st.SetVault(vault)
	member, err := st.CreateUser("provider-member@test.local", "provider-member", "pass123", false, nil, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	memberToken, err := st.CreateSession(member.ID)
	if err != nil {
		t.Fatal(err)
	}
	return s, st, app, admin, memberToken
}

func newLLMProviderPayload(name, baseURL, key string) map[string]any {
	return map[string]any{"name": name, "base_url": baseURL, "key": key, "model": "gpt-test"}
}

func llmProviderParse(t *testing.T, raw string) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatalf("parse %q: %v", raw, err)
	}
	return out
}

func llmProviderCreate(t *testing.T, app *fiber.App, token, name string) string {
	t.Helper()
	code, raw := designReq(t, app, token, "POST", "/api/llm-providers",
		newLLMProviderPayload(name, "https://"+name+".test/v1", "sk-"+name+"-secret"))
	if code != fiber.StatusOK {
		t.Fatalf("create %s = %d %s", name, code, raw)
	}
	out := llmProviderParse(t, raw)
	id, _ := out["id"].(string)
	if id == "" || out["key_set"] != true {
		t.Fatalf("create response = %s, want id and key_set=true", raw)
	}
	if strings.Contains(raw, "sk-"+name+"-secret") {
		t.Fatalf("create response leaks the plaintext key: %s", raw)
	}
	return id
}

func TestLLMProviderAdminOnly(t *testing.T) {
	_, _, app, _, member := llmProviderTestApp(t)
	cases := []struct {
		method, path string
		body         any
	}{
		{"GET", "/api/llm-providers", nil},
		{"POST", "/api/llm-providers", newLLMProviderPayload("one", "https://one.test/v1", "k")},
		{"PUT", "/api/llm-providers/p1", newLLMProviderPayload("one", "https://one.test/v1", "k")},
		{"DELETE", "/api/llm-providers/p1", nil},
		{"PUT", "/api/llm-providers/p1/global", nil},
		{"DELETE", "/api/llm-providers/p1/global", nil},
		{"PUT", "/api/llm-providers/bindings/spec", map[string]any{"provider_id": "p1"}},
		{"DELETE", "/api/llm-providers/bindings/spec", nil},
		{"POST", "/api/llm-providers/test", map[string]any{"base_url": "https://one.test/v1", "model": "m", "key": "k"}},
	}
	for _, tc := range cases {
		code, raw := designReq(t, app, member, tc.method, tc.path, tc.body)
		if code != fiber.StatusForbidden {
			t.Fatalf("%s %s as member = %d %s, want 403", tc.method, tc.path, code, raw)
		}
	}
}

func TestLLMProviderCRUDAPI(t *testing.T) {
	_, _, app, admin, _ := llmProviderTestApp(t)
	id := llmProviderCreate(t, app, admin, "primary")

	code, raw := designReq(t, app, admin, "GET", "/api/llm-providers", nil)
	if code != fiber.StatusOK || !strings.Contains(raw, "key_set") || strings.Contains(raw, "sk-primary-secret") {
		t.Fatalf("list = %d %s", code, raw)
	}
	list := llmProviderParse(t, raw)
	providers, _ := list["providers"].([]any)
	if len(providers) != 1 {
		t.Fatalf("list providers = %v, want 1 entry", providers)
	}
	view, _ := providers[0].(map[string]any)
	if view["id"] != id || view["name"] != "primary" || view["model"] != "gpt-test" || view["key_set"] != true {
		t.Fatalf("provider view = %v", view)
	}

	code, raw = designReq(t, app, admin, "PUT", "/api/llm-providers/"+id,
		map[string]any{"name": "primary-renamed", "base_url": "https://renamed.test/v1", "key": "", "model": "gpt-new"})
	if code != fiber.StatusOK || !strings.Contains(raw, "key_set") || strings.Contains(raw, "sk-primary-secret") {
		t.Fatalf("update = %d %s", code, raw)
	}
	updated := llmProviderParse(t, raw)
	if updated["name"] != "primary-renamed" || updated["model"] != "gpt-new" || updated["key_set"] != true {
		t.Fatalf("updated view = %s", raw)
	}
}

func TestLLMProviderGlobalAndBindingsAPI(t *testing.T) {
	_, _, app, admin, _ := llmProviderTestApp(t)
	globalID := llmProviderCreate(t, app, admin, "global-one")
	boundID := llmProviderCreate(t, app, admin, "bound-two")

	code, raw := designReq(t, app, admin, "PUT", "/api/llm-providers/"+globalID+"/global", nil)
	if code != fiber.StatusOK {
		t.Fatalf("set global = %d %s", code, raw)
	}
	code, raw = designReq(t, app, admin, "PUT", "/api/llm-providers/bindings/spec", map[string]any{"provider_id": boundID})
	if code != fiber.StatusOK {
		t.Fatalf("bind spec = %d %s", code, raw)
	}
	code, raw = designReq(t, app, admin, "GET", "/api/llm-providers", nil)
	if code != fiber.StatusOK {
		t.Fatalf("list = %d %s", code, raw)
	}
	list := llmProviderParse(t, raw)
	if list["global_id"] != globalID {
		t.Fatalf("global_id = %v, want %s", list["global_id"], globalID)
	}
	bindings, _ := list["bindings"].(map[string]any)
	if bindings["spec"] != boundID {
		t.Fatalf("bindings = %v, want spec=%s", bindings, boundID)
	}
	if _, ok := bindings["chat"]; ok {
		t.Fatalf("unbound feature must be absent from bindings: %v", bindings)
	}

	code, raw = designReq(t, app, admin, "DELETE", "/api/llm-providers/bindings/spec", nil)
	if code != fiber.StatusOK {
		t.Fatalf("clear binding = %d %s", code, raw)
	}
	code, raw = designReq(t, app, admin, "GET", "/api/llm-providers", nil)
	list = llmProviderParse(t, raw)
	bindings, _ = list["bindings"].(map[string]any)
	if code != fiber.StatusOK || len(bindings) != 0 {
		t.Fatalf("bindings after clear = %v (%d)", bindings, code)
	}
}

func TestLLMProviderClearGlobalAPI(t *testing.T) {
	_, st, app, admin, _ := llmProviderTestApp(t)
	id := llmProviderCreate(t, app, admin, "global-one")

	code, raw := designReq(t, app, admin, "PUT", "/api/llm-providers/"+id+"/global", nil)
	if code != fiber.StatusOK {
		t.Fatalf("set global = %d %s", code, raw)
	}
	code, raw = designReq(t, app, admin, "DELETE", "/api/llm-providers/"+id+"/global", nil)
	if code != fiber.StatusOK {
		t.Fatalf("clear global = %d %s", code, raw)
	}
	if out := llmProviderParse(t, raw); out["ok"] != true {
		t.Fatalf("clear global response = %s", raw)
	}
	if _, err := st.GlobalLLMProvider(); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("global after clear = %v, want ErrNotFound", err)
	}

	// Once unglobal'd the provider can be deleted, which is why the e2e cleanup needs this route.
	code, raw = designReq(t, app, admin, "DELETE", "/api/llm-providers/"+id, nil)
	if code != fiber.StatusOK {
		t.Fatalf("delete after clear global = %d %s", code, raw)
	}

	code, raw = designReq(t, app, admin, "DELETE", "/api/llm-providers/missing/global", nil)
	if code != fiber.StatusNotFound {
		t.Fatalf("clear global on missing provider = %d %s, want 404", code, raw)
	}
}

func TestLLMProviderValidationAPI(t *testing.T) {
	_, _, app, admin, _ := llmProviderTestApp(t)
	cases := []struct {
		name string
		body map[string]any
	}{
		{"empty name", newLLMProviderPayload("", "https://a.test/v1", "k")},
		{"empty model", map[string]any{"name": "a", "base_url": "https://a.test/v1", "key": "k", "model": ""}},
		{"bad url", newLLMProviderPayload("a", "ftp://a.test/v1", "k")},
		{"missing key", newLLMProviderPayload("a", "https://a.test/v1", "")},
	}
	for _, tc := range cases {
		code, raw := designReq(t, app, admin, "POST", "/api/llm-providers", tc.body)
		if code != fiber.StatusBadRequest {
			t.Fatalf("create with %s = %d %s, want 400", tc.name, code, raw)
		}
	}
	id := llmProviderCreate(t, app, admin, "primary")
	code, raw := designReq(t, app, admin, "POST", "/api/llm-providers",
		newLLMProviderPayload("primary", "https://other.test/v1", "k"))
	if code != fiber.StatusConflict {
		t.Fatalf("duplicate name = %d %s, want 409", code, raw)
	}
	code, raw = designReq(t, app, admin, "PUT", "/api/llm-providers/bindings/unknown-feature",
		map[string]any{"provider_id": id})
	if code != fiber.StatusBadRequest {
		t.Fatalf("unknown feature bind = %d %s, want 400", code, raw)
	}
	code, raw = designReq(t, app, admin, "PUT", "/api/llm-providers/bindings/spec",
		map[string]any{"provider_id": "missing"})
	if code != fiber.StatusNotFound {
		t.Fatalf("unknown provider bind = %d %s, want 404", code, raw)
	}
	code, raw = designReq(t, app, admin, "PUT", "/api/llm-providers/missing/global", nil)
	if code != fiber.StatusNotFound {
		t.Fatalf("set global on missing provider = %d %s, want 404", code, raw)
	}
}

func TestLLMProviderDeleteGuardsAPI(t *testing.T) {
	_, _, app, admin, _ := llmProviderTestApp(t)
	globalID := llmProviderCreate(t, app, admin, "global-one")
	boundID := llmProviderCreate(t, app, admin, "bound-two")
	code, raw := designReq(t, app, admin, "PUT", "/api/llm-providers/"+globalID+"/global", nil)
	if code != fiber.StatusOK {
		t.Fatalf("set global = %d %s", code, raw)
	}
	code, raw = designReq(t, app, admin, "DELETE", "/api/llm-providers/"+globalID, nil)
	if code != fiber.StatusConflict {
		t.Fatalf("delete global = %d %s, want 409", code, raw)
	}
	code, raw = designReq(t, app, admin, "PUT", "/api/llm-providers/bindings/spec", map[string]any{"provider_id": boundID})
	if code != fiber.StatusOK {
		t.Fatalf("bind = %d %s", code, raw)
	}
	code, raw = designReq(t, app, admin, "DELETE", "/api/llm-providers/"+boundID, nil)
	if code != fiber.StatusConflict {
		t.Fatalf("delete bound = %d %s, want 409", code, raw)
	}
	code, raw = designReq(t, app, admin, "DELETE", "/api/llm-providers/bindings/spec", nil)
	if code != fiber.StatusOK {
		t.Fatalf("clear binding = %d %s", code, raw)
	}
	code, raw = designReq(t, app, admin, "DELETE", "/api/llm-providers/"+boundID, nil)
	if code != fiber.StatusOK {
		t.Fatalf("delete unbound = %d %s", code, raw)
	}
}

func TestLLMProviderTestConnection(t *testing.T) {
	_, _, app, admin, _ := llmProviderTestApp(t)
	var auth string
	var body map[string]any
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"ok"}}]}`)
	}))
	defer upstream.Close()

	code, raw := designReq(t, app, admin, "POST", "/api/llm-providers/test",
		map[string]any{"base_url": upstream.URL, "key": "sk-inline", "model": "gpt-test"})
	if code != fiber.StatusOK || !strings.Contains(raw, "ok") {
		t.Fatalf("inline test = %d %s", code, raw)
	}
	if auth != "Bearer sk-inline" || body["model"] != "gpt-test" {
		t.Fatalf("upstream received auth=%q model=%v", auth, body["model"])
	}

	id := llmProviderCreate(t, app, admin, "via-id")
	code, raw = designReq(t, app, admin, "PUT", "/api/llm-providers/"+id,
		map[string]any{"name": "via-id", "base_url": upstream.URL, "key": "sk-stored", "model": "gpt-test"})
	if code != fiber.StatusOK {
		t.Fatalf("update provider = %d %s", code, raw)
	}
	code, raw = designReq(t, app, admin, "POST", "/api/llm-providers/test", map[string]any{"provider_id": id})
	if code != fiber.StatusOK {
		t.Fatalf("provider-id test = %d %s", code, raw)
	}
	if auth != "Bearer sk-stored" {
		t.Fatalf("provider-id test used auth %q, want stored key", auth)
	}
	code, raw = designReq(t, app, admin, "POST", "/api/llm-providers/test",
		map[string]any{"base_url": "ftp://bad.test", "key": "k", "model": "m"})
	if code != fiber.StatusBadRequest {
		t.Fatalf("invalid URL test = %d %s, want 400", code, raw)
	}
}
