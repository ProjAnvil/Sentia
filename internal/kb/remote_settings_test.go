package kb

import (
	"testing"

	"sentia/internal/kbremote"
	"sentia/internal/store"
)

// TestOptionsForProjectInjectsRemoteRerank proves the host-owned rerank
// transport reaches the typed query options the search path sends to kbcli.
func TestOptionsForProjectInjectsRemoteRerank(t *testing.T) {
	st, err := store.OpenPlain(t.TempDir()+"/remote-settings.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	cfg := kbremote.DefaultConfig()
	cfg.Rerank.Enabled = true
	cfg.Rerank.BaseURL = "https://rerank.example.com"
	cfg.Rerank.Model = "bge-reranker-v2"
	cfg.Rerank.Dialect = "cohere_v2"
	cfg.Rerank.TimeoutSeconds = 20
	sec := kbremote.Secrets{RerankAPIKey: "rerank-secret"}
	if err := kbremote.Put(st, cfg, sec); err != nil {
		t.Fatal(err)
	}

	_, q, issues, err := OptionsForProject(st, 1)
	if err != nil {
		t.Fatalf("OptionsForProject: %v", err)
	}
	if len(issues) != 0 {
		t.Fatalf("unexpected issues: %+v", issues)
	}
	if q.RerankBaseURL != cfg.Rerank.BaseURL || q.RerankAPIKey != sec.RerankAPIKey {
		t.Fatalf("rerank transport missing: %+v", q)
	}
	if q.RerankDialect != "cohere_v2" || q.RerankTimeout.Seconds() != 20 {
		t.Fatalf("rerank dialect/timeout missing: %+v", q)
	}
	if q.RerankModel != "bge-reranker-v2" {
		t.Fatalf("RerankModel = %q, want the remote model", q.RerankModel)
	}
	// The catalog remains the switch: injection must not turn reranking on.
	if q.RerankEnabled {
		t.Fatal("remote config forced rerank_enabled")
	}
	// Disabling removes the transport again.
	cfg.Rerank.Enabled = false
	if err := kbremote.Put(st, cfg, sec); err != nil {
		t.Fatal(err)
	}
	_, q, _, err = OptionsForProject(st, 1)
	if err != nil {
		t.Fatal(err)
	}
	if q.RerankBaseURL != "" || q.RerankAPIKey != "" {
		t.Fatalf("disabled rerank still injected: %+v", q)
	}
}
