package kbremote

import (
	"strings"
	"testing"
	"time"

	"github.com/ProjAnvil/kbcli/engine"
	"github.com/ProjAnvil/kbcli/engine/embed"

	"sentia/internal/store"
)

func sampleConfig() Config {
	cfg := DefaultConfig()
	cfg.Embed.Enabled = true
	cfg.Embed.BaseURL = "https://embed.example.com"
	cfg.Embed.Model = "text-embedding-3-small"
	cfg.Embed.Dim = 1024
	cfg.Rerank.Enabled = true
	cfg.Rerank.BaseURL = "https://rerank.example.com"
	cfg.Rerank.Model = "bge-reranker-v2"
	return cfg
}

func TestDefaultConfigDisablesRemote(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.Embed.Enabled || cfg.Rerank.Enabled {
		t.Fatalf("defaults must keep remote models off: %+v", cfg)
	}
	opts := engine.Options{}
	cfg.ApplyToOptions(&opts, Secrets{})
	if opts.RemoteEmbedders != nil || opts.CurrentEmbedder.Provider != "" {
		t.Fatalf("disabled config injected descriptors: %+v", opts)
	}
	q := engine.QueryOptions{}
	cfg.ApplyToQuery(&q, Secrets{})
	if q.RerankBaseURL != "" || q.RerankAPIKey != "" {
		t.Fatalf("disabled config injected rerank transport: %+v", q)
	}
}

func TestValidate(t *testing.T) {
	good := sampleConfig()
	if err := good.Validate(Secrets{EmbedAPIKey: "k"}); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
	cases := []struct {
		name   string
		mutate func(*Config)
		key    string
	}{
		{"missing key", func(c *Config) {}, ""},
		{"bad url", func(c *Config) { c.Embed.BaseURL = "ftp://host" }, "k"},
		{"url credentials", func(c *Config) { c.Embed.BaseURL = "https://u:p@host" }, "k"},
		{"zero dim", func(c *Config) { c.Embed.Dim = 0 }, "k"},
		{"bad domain", func(c *Config) { c.Embed.Domain = "v1#evil" }, "k"},
		{"bad embed dialect", func(c *Config) { c.Embed.Dialect = "cohere_v2" }, "k"},
		{"bad timeout", func(c *Config) { c.Embed.TimeoutSeconds = 0 }, "k"},
		{"credential ref", func(c *Config) { c.Embed.Model = "sk-abcdef" }, "k"},
		{"bad rerank dialect", func(c *Config) { c.Rerank.Dialect = "openai" }, "k"},
		{"empty rerank model", func(c *Config) { c.Rerank.Model = "" }, "k"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := sampleConfig()
			tc.mutate(&cfg)
			if err := cfg.Validate(Secrets{EmbedAPIKey: tc.key}); err == nil {
				t.Fatalf("invalid config accepted: %+v", cfg)
			}
		})
	}
	// A self-hosted dialect may run without a key.
	tei := sampleConfig()
	tei.Embed.Dialect = "tei"
	if err := tei.Validate(Secrets{}); err != nil {
		t.Fatalf("tei without a key rejected: %v", err)
	}
}

func TestApplyToOptions(t *testing.T) {
	cfg := sampleConfig()
	sec := Secrets{EmbedAPIKey: "embed-secret"}
	opts := engine.Options{}
	cfg.ApplyToOptions(&opts, sec)

	d := cfg.EmbedDescriptor(sec)
	wantVersion := "remote:text-embedding-3-small#d1024#v1"
	if d.Version() != wantVersion {
		t.Fatalf("Version() = %q, want %q", d.Version(), wantVersion)
	}
	if opts.CurrentEmbedder.Provider != embed.ProviderRemote || opts.CurrentEmbedder.Version() != wantVersion {
		t.Fatalf("CurrentEmbedder = %+v", opts.CurrentEmbedder)
	}
	for _, key := range []string{d.Ref, wantVersion} {
		entry, ok := opts.RemoteEmbedders[key]
		if !ok {
			t.Fatalf("RemoteEmbedders[%q] missing", key)
		}
		if entry.APIKey != "embed-secret" || entry.BaseURL != "https://embed.example.com" {
			t.Fatalf("registry entry lost transport: %+v", entry)
		}
	}
	if opts.CurrentEmbedder.Timeout != 30*time.Second {
		t.Fatalf("timeout = %s, want 30s", opts.CurrentEmbedder.Timeout)
	}
}

func TestApplyToQuery(t *testing.T) {
	cfg := sampleConfig()
	sec := Secrets{RerankAPIKey: "rerank-secret"}
	q := engine.QueryOptions{RerankModel: "old-local-model"}
	cfg.ApplyToQuery(&q, sec)
	if q.RerankBaseURL != "https://rerank.example.com" || q.RerankAPIKey != "rerank-secret" {
		t.Fatalf("transport not injected: %+v", q)
	}
	if q.RerankDialect != "cohere_v1" || q.RerankTimeout != 15*time.Second {
		t.Fatalf("dialect/timeout not injected: %+v", q)
	}
	if q.RerankModel != "bge-reranker-v2" {
		t.Fatalf("RerankModel = %q, want the remote model", q.RerankModel)
	}
	// The project catalog stays the switch that turns reranking on.
	if q.RerankEnabled || q.RerankType != "" {
		t.Fatalf("ApplyToQuery must not force the rerank switch: %+v", q)
	}
}

func TestPutLoadRoundTrip(t *testing.T) {
	st, err := store.OpenPlain(t.TempDir()+"/remote.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	cfg := sampleConfig()
	sec := Secrets{EmbedAPIKey: "embed-secret", RerankAPIKey: "rerank-secret"}
	if err := Put(st, cfg, sec); err != nil {
		t.Fatalf("Put: %v", err)
	}
	got, gotSec := Load(st)
	if got.Embed.Model != cfg.Embed.Model || got.Embed.Dim != cfg.Embed.Dim || !got.Embed.Enabled {
		t.Fatalf("embed config round trip: %+v", got.Embed)
	}
	if !got.Embed.APIKeySet || !got.Rerank.APIKeySet {
		t.Fatalf("api_key_set lost: %+v", got)
	}
	if gotSec.EmbedAPIKey != sec.EmbedAPIKey || gotSec.RerankAPIKey != sec.RerankAPIKey {
		t.Fatalf("keys round trip: %+v", gotSec)
	}
	// The persisted blob must not carry either key.
	raw := st.GetSetting(SettingConfig)
	if strings.Contains(raw, sec.EmbedAPIKey) || strings.Contains(raw, sec.RerankAPIKey) {
		t.Fatalf("config blob leaked a key: %s", raw)
	}
	if err := Put(st, DefaultConfig(), Secrets{}); err != nil {
		t.Fatalf("clear: %v", err)
	}
	cleared, clearedSec := Load(st)
	if cleared.Embed.APIKeySet || cleared.Rerank.APIKeySet || clearedSec.EmbedAPIKey != "" {
		t.Fatalf("keys not cleared: %+v %+v", cleared, clearedSec)
	}
}

func TestLoadToleratesMalformedBlob(t *testing.T) {
	st, err := store.OpenPlain(t.TempDir()+"/remote.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	if err := st.SetSetting(SettingConfig, "{not json"); err != nil {
		t.Fatal(err)
	}
	cfg, _ := Load(st)
	if cfg.Embed.Enabled || cfg.Rerank.Enabled {
		t.Fatalf("malformed blob must degrade to defaults: %+v", cfg)
	}
}
