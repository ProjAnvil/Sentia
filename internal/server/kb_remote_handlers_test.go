package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/model"
)

// fakeRemoteReconfigurer records engine replacements without opening one.
type fakeRemoteReconfigurer struct{ calls int }

func (f *fakeRemoteReconfigurer) Reconfigure() error {
	f.calls++
	return nil
}

func stubEmbedServer(t *testing.T, dim int) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/embeddings" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer embed-key" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var body struct {
			Input      []string `json:"input"`
			Dimensions int      `json:"dimensions"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Dimensions != dim {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		type item struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		}
		out := struct {
			Data []item `json:"data"`
		}{}
		for i := range body.Input {
			vec := make([]float32, dim)
			for j := range vec {
				vec[j] = float32(i+1) / float32(j+1)
			}
			out.Data = append(out.Data, item{Index: i, Embedding: vec})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	}))
}

func stubRerankServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rerank" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer rerank-key" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[{"index":0,"relevance_score":0.9},{"index":1,"relevance_score":0.1}]}`))
	}))
}

func remoteBody(embedURL, rerankURL string) map[string]any {
	return map[string]any{
		"embed": map[string]any{
			"enabled": true, "base_url": embedURL, "model": "remote-e5", "dim": 8,
			"domain": "v1", "dialect": "openai", "query_prefix": "", "document_prefix": "",
			"max_tokens": 0, "timeout_seconds": 30,
		},
		"rerank": map[string]any{
			"enabled": true, "base_url": rerankURL, "model": "bge-reranker",
			"dialect": "cohere_v1", "timeout_seconds": 15,
		},
		"embed_api_key":  "embed-key",
		"rerank_api_key": "rerank-key",
	}
}

func TestKBRemoteModelsGetAndPut(t *testing.T) {
	srv, st, app, admin := designTestApp(t)
	reconf := &fakeRemoteReconfigurer{}
	srv.KBRemote = reconf

	code, raw := designReq(t, app, admin, "GET", "/api/kb/remote/models", nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET = %d %s", code, raw)
	}
	if strings.Contains(raw, "embed-key") || strings.Contains(raw, "rerank-key") {
		t.Fatalf("empty view leaked a key: %s", raw)
	}
	var initial struct {
		Embed struct {
			Enabled   bool   `json:"enabled"`
			Dialect   string `json:"dialect"`
			APIKeySet bool   `json:"api_key_set"`
		} `json:"embed"`
		EmbedDialects  []string `json:"embed_dialects"`
		RerankDialects []string `json:"rerank_dialects"`
	}
	if err := json.Unmarshal([]byte(raw), &initial); err != nil {
		t.Fatalf("decode view: %v (%s)", err, raw)
	}
	if initial.Embed.Enabled || initial.Embed.APIKeySet {
		t.Fatalf("initial view is not empty: %+v", initial)
	}
	if len(initial.EmbedDialects) != 4 || len(initial.RerankDialects) != 4 {
		t.Fatalf("dialect lists missing: %+v", initial)
	}

	code, raw = designReq(t, app, admin, "PUT", "/api/kb/remote/models", remoteBody("https://embed.example.com", "https://rerank.example.com"))
	if code != fiber.StatusOK {
		t.Fatalf("PUT = %d %s", code, raw)
	}
	if strings.Contains(raw, "embed-key") || strings.Contains(raw, "rerank-key") {
		t.Fatalf("PUT view leaked a key: %s", raw)
	}
	var saved struct {
		Embed struct {
			APIKeySet bool `json:"api_key_set"`
		} `json:"embed"`
		Rerank struct {
			APIKeySet bool `json:"api_key_set"`
		} `json:"rerank"`
	}
	if err := json.Unmarshal([]byte(raw), &saved); err != nil {
		t.Fatalf("decode saved view: %v (%s)", err, raw)
	}
	if !saved.Embed.APIKeySet || !saved.Rerank.APIKeySet {
		t.Fatalf("api_key_set not reported: %+v", saved)
	}
	if reconf.calls != 1 {
		t.Fatalf("Reconfigure calls = %d, want 1", reconf.calls)
	}
	// The generic settings write must not become a bypass.
	code, raw = designReq(t, app, admin, "PUT", "/api/settings", map[string]any{"key": "kb.remote.config", "value": "{}"})
	if code == fiber.StatusOK {
		t.Fatalf("generic settings PUT accepted a kb.* key: %s", raw)
	}
	// An invalid dimension is rejected before anything is persisted.
	bad := remoteBody("https://embed.example.com", "https://rerank.example.com")
	bad["embed"].(map[string]any)["dim"] = 0
	code, _ = designReq(t, app, admin, "PUT", "/api/kb/remote/models", bad)
	if code != fiber.StatusBadRequest {
		t.Fatalf("invalid PUT = %d, want 400", code)
	}
	if reconf.calls != 1 {
		t.Fatalf("invalid PUT reconfigured the engine: calls = %d", reconf.calls)
	}
	_ = st
}

func TestKBRemoteProbeEmbedAndRerank(t *testing.T) {
	srv, _, app, admin := designTestApp(t)
	srv.KBRemote = &fakeRemoteReconfigurer{}
	embedSrv := stubEmbedServer(t, 8)
	defer embedSrv.Close()
	rerankSrv := stubRerankServer(t)
	defer rerankSrv.Close()

	code, raw := designReq(t, app, admin, "PUT", "/api/kb/remote/models", remoteBody(embedSrv.URL, rerankSrv.URL))
	if code != fiber.StatusOK {
		t.Fatalf("PUT = %d %s", code, raw)
	}

	code, raw = designReq(t, app, admin, "POST", "/api/kb/remote/probe", map[string]any{"kind": "embed"})
	if code != fiber.StatusOK {
		t.Fatalf("embed probe = %d %s", code, raw)
	}
	var embedResult struct {
		OK   bool   `json:"ok"`
		Kind string `json:"kind"`
		Dim  int    `json:"dim"`
	}
	if err := json.Unmarshal([]byte(raw), &embedResult); err != nil {
		t.Fatalf("decode embed probe: %v (%s)", err, raw)
	}
	if !embedResult.OK || embedResult.Kind != "embed" || embedResult.Dim != 8 {
		t.Fatalf("embed probe result = %+v", embedResult)
	}

	code, raw = designReq(t, app, admin, "POST", "/api/kb/remote/probe", map[string]any{"kind": "rerank"})
	if code != fiber.StatusOK {
		t.Fatalf("rerank probe = %d %s", code, raw)
	}
	var rerankResult struct {
		OK      bool   `json:"ok"`
		Kind    string `json:"kind"`
		Samples int    `json:"samples"`
	}
	if err := json.Unmarshal([]byte(raw), &rerankResult); err != nil {
		t.Fatalf("decode rerank probe: %v (%s)", err, raw)
	}
	if !rerankResult.OK || rerankResult.Kind != "rerank" || rerankResult.Samples != 2 {
		t.Fatalf("rerank probe result = %+v", rerankResult)
	}

	code, _ = designReq(t, app, admin, "POST", "/api/kb/remote/probe", map[string]any{"kind": "unknown"})
	if code != fiber.StatusBadRequest {
		t.Fatalf("unknown probe kind = %d, want 400", code)
	}
}

func TestKBRemoteModelsRequiresAdmin(t *testing.T) {
	srv, st, app, _ := designTestApp(t)
	srv.KBRemote = &fakeRemoteReconfigurer{}
	u, err := st.CreateUser("kb-remote-member@test.local", "member", "pass123", false, nil, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	token, err := st.CreateSession(u.ID)
	if err != nil {
		t.Fatal(err)
	}
	code, raw := designReq(t, app, token, "PUT", "/api/kb/remote/models", remoteBody("https://embed.example.com", "https://rerank.example.com"))
	if code == fiber.StatusOK {
		t.Fatalf("non-admin PUT accepted: %s", raw)
	}
	if srv.KBRemote.(*fakeRemoteReconfigurer).calls != 0 {
		t.Fatalf("non-admin PUT reconfigured the engine")
	}
}
