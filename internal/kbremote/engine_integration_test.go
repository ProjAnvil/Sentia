package kbremote

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ProjAnvil/kbcli/engine"
	"github.com/ProjAnvil/kbcli/engine/embed"
)

// TestRemoteEmbeddingIndexesAndSearches proves the host configuration really
// drives kbcli: an index built with embedder=remote records a remote domain,
// and a later search resolves that domain back to the registered endpoint.
func TestRemoteEmbeddingIndexesAndSearches(t *testing.T) {
	const dim = 8
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/v1/embeddings" {
			http.NotFound(w, r)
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
		for i, text := range body.Input {
			vec := make([]float32, dim)
			for j := range vec {
				if strings.Contains(strings.ToLower(text), "alpha") {
					vec[j] = 1
				} else {
					vec[j] = float32(j+1) / 100
				}
			}
			out.Data = append(out.Data, item{Index: i, Embedding: vec})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	}))
	defer srv.Close()

	cfg := DefaultConfig()
	cfg.Embed.Enabled = true
	cfg.Embed.BaseURL = srv.URL
	cfg.Embed.Model = "remote-e5"
	cfg.Embed.Dim = dim
	sec := Secrets{EmbedAPIKey: "k"}

	opts := engine.Options{Workers: 1}
	cfg.ApplyToOptions(&opts, sec)
	e, err := engine.Open(opts)
	if err != nil {
		t.Fatalf("engine.Open: %v", err)
	}
	defer func() { _ = e.Close() }()

	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.md"), []byte("# Alpha\nSentia remote embedding integration.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	kb := engine.KB{ID: "remote-kb", Root: root, IndexPath: filepath.Join(root, ".kbvec")}
	indexOpts := engine.IndexOptions{
		Profile:    engine.ProfileCustom,
		Embedder:   embed.ProviderRemote,
		EmbedModel: cfg.Embed.Model,
	}
	info, err := e.Index(context.Background(), kb, indexOpts, nil)
	if err != nil {
		t.Fatalf("remote Index: %v", err)
	}
	if info.Chunks == 0 {
		t.Fatalf("remote Index produced no chunks: %+v", info)
	}
	if calls == 0 {
		t.Fatal("remote embeddings endpoint was never called during Index")
	}

	statuses, err := e.Status(context.Background(), []engine.KB{kb}, engine.StatusRequest{
		Profile:    engine.ProfileCustom,
		Embedder:   embed.ProviderRemote,
		EmbedModel: cfg.Embed.Model,
	})
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if len(statuses) != 1 || statuses[0].State != engine.KBReady {
		t.Fatalf("remote index status = %+v, want ready", statuses)
	}

	before := calls
	out, err := e.Search(context.Background(), engine.SearchRequest{
		KBs:     []engine.KB{kb},
		Query:   "alpha",
		Profile: engine.ProfileCustom,
		Options: engine.QueryOptions{
			RetrievalMethod:  "vector",
			IntentMode:       engine.IntentOff,
			CondenseEnabled:  engine.Bool(false),
			QueryTransform:   "none",
			QueryTranslation: "off",
			TopK:             3,
			CandidateK:       10,
		},
		Policy: engine.PolicyStrict,
	})
	if err != nil {
		t.Fatalf("remote Search: %v", err)
	}
	if len(out.Hits) == 0 {
		t.Fatalf("remote Search returned no hits: %+v", out)
	}
	if calls <= before {
		t.Fatal("remote embeddings endpoint was not called to encode the query")
	}
}
