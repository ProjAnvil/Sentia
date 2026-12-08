// Package kbremote owns Sentia's host-side configuration for kbcli v0.7.0
// remote models. kbcli keeps transport values (base URL, API key, HTTP client)
// out of its settings catalog; the host supplies them through
// engine.Options.RemoteEmbedders, engine.Options.CurrentEmbedder and the
// Rerank* fields of engine.QueryOptions.
//
// The configuration is process-wide, not per project. Per-project settings
// still choose the model: embedder=remote plus embed_model for indexing, and
// rerank_enabled=on plus rerank_type=cross_encoder for querying.
package kbremote

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/ProjAnvil/kbcli/engine"
	"github.com/ProjAnvil/kbcli/engine/embed"

	"sentia/internal/store"
)

// Settings keys owned by this package. The kb.* prefix keeps the generic
// settings PUT from writing them: that endpoint rejects every kb.* key.
const (
	SettingConfig       = "kb.remote.config"
	SettingEmbedAPIKey  = "kb.remote.embed.api_key"
	SettingRerankAPIKey = "kb.remote.rerank.api_key"
)

// Dialects accepted by each remote component. openai is the embeddings wire
// shape that also sends a dimensions field; tei, infinity and ollama accept a
// self-hosted endpoint with no key.
var EmbedDialects = []string{"openai", "tei", "infinity", "ollama"}

// RerankDialects are the four wire shapes kbcli v0.7.0 implements.
var RerankDialects = []string{"cohere_v1", "cohere_v2", "tei", "infinity"}

var credentialOptionalEmbedDialects = map[string]bool{
	"tei": true, "infinity": true, "ollama": true,
}

var domainPattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// EmbedConfig describes one remote embeddings endpoint. APIKeySet reports
// whether a key is stored; the key itself never appears in a view.
type EmbedConfig struct {
	Enabled        bool   `json:"enabled"`
	BaseURL        string `json:"base_url"`
	Model          string `json:"model"`
	Dim            int    `json:"dim"`
	Domain         string `json:"domain"`
	Dialect        string `json:"dialect"`
	QueryPrefix    string `json:"query_prefix"`
	DocumentPrefix string `json:"document_prefix"`
	MaxTokens      int    `json:"max_tokens"`
	TimeoutSeconds int    `json:"timeout_seconds"`
	APIKeySet      bool   `json:"api_key_set"`
}

// RerankConfig describes one remote rerank endpoint.
type RerankConfig struct {
	Enabled        bool   `json:"enabled"`
	BaseURL        string `json:"base_url"`
	Model          string `json:"model"`
	Dialect        string `json:"dialect"`
	TimeoutSeconds int    `json:"timeout_seconds"`
	APIKeySet      bool   `json:"api_key_set"`
}

// Config is the persisted, secret-free view. A disabled component injects no
// transport values, so local models keep working unchanged.
type Config struct {
	Embed  EmbedConfig  `json:"embed"`
	Rerank RerankConfig `json:"rerank"`
}

// Secrets carries the two API keys. They are stored encrypted by the store and
// are never serialized into Config or an API response.
type Secrets struct {
	EmbedAPIKey  string
	RerankAPIKey string
}

// DefaultConfig returns the view of an unconfigured host.
func DefaultConfig() Config {
	return Config{
		Embed: EmbedConfig{
			Domain: "v1", Dialect: "openai", TimeoutSeconds: 30,
		},
		Rerank: RerankConfig{
			Dialect: "cohere_v1", TimeoutSeconds: 15,
		},
	}
}

// Load reads the configuration and the decrypted keys. A missing or malformed
// blob degrades to defaults instead of breaking every search and index call.
func Load(st *store.Store) (Config, Secrets) {
	cfg := DefaultConfig()
	if raw := strings.TrimSpace(st.GetSetting(SettingConfig)); raw != "" {
		var parsed Config
		if err := json.Unmarshal([]byte(raw), &parsed); err == nil {
			cfg = parsed
			cfg.fillDefaults()
		}
	}
	sec := Secrets{
		EmbedAPIKey:  st.GetSetting(SettingEmbedAPIKey),
		RerankAPIKey: st.GetSetting(SettingRerankAPIKey),
	}
	cfg.Embed.APIKeySet = sec.EmbedAPIKey != ""
	cfg.Rerank.APIKeySet = sec.RerankAPIKey != ""
	return cfg, sec
}

// fillDefaults restores a zero value to the default of that field, so a config
// written by an older host stays usable.
func (c *Config) fillDefaults() {
	d := DefaultConfig()
	if c.Embed.Domain == "" {
		c.Embed.Domain = d.Embed.Domain
	}
	if c.Embed.Dialect == "" {
		c.Embed.Dialect = d.Embed.Dialect
	}
	if c.Embed.TimeoutSeconds <= 0 {
		c.Embed.TimeoutSeconds = d.Embed.TimeoutSeconds
	}
	if c.Rerank.Dialect == "" {
		c.Rerank.Dialect = d.Rerank.Dialect
	}
	if c.Rerank.TimeoutSeconds <= 0 {
		c.Rerank.TimeoutSeconds = d.Rerank.TimeoutSeconds
	}
}

// Put writes the config blob and both keys. An empty key deletes its row.
func Put(st *store.Store, cfg Config, sec Secrets) error {
	cfg.fillDefaults()
	cfg.Embed.APIKeySet = sec.EmbedAPIKey != ""
	cfg.Rerank.APIKeySet = sec.RerankAPIKey != ""
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	if err := st.SetSetting(SettingConfig, string(raw)); err != nil {
		return err
	}
	if err := st.SetSetting(SettingEmbedAPIKey, sec.EmbedAPIKey); err != nil {
		return err
	}
	return st.SetSetting(SettingRerankAPIKey, sec.RerankAPIKey)
}

// Validate checks one proposed configuration. It runs before any row is
// written and before a probe opens a connection. It does not repair values:
// the caller normalizes older blobs on load, and a PUT must state every field.
func (c Config) Validate(sec Secrets) error {
	if err := c.Embed.validate(sec.EmbedAPIKey); err != nil {
		return fmt.Errorf("embed: %w", err)
	}
	if err := c.Rerank.validate(); err != nil {
		return fmt.Errorf("rerank: %w", err)
	}
	return nil
}

func (e EmbedConfig) validate(apiKey string) error {
	if !e.Enabled {
		return nil
	}
	if err := validateBaseURL(e.BaseURL); err != nil {
		return err
	}
	d := embed.Descriptor{Ref: e.Model}
	if err := d.ValidateRef(); err != nil {
		return err
	}
	if e.Dim <= 0 {
		return fmt.Errorf("dim must be positive")
	}
	if !domainPattern.MatchString(e.Domain) {
		return fmt.Errorf("domain %q must contain only letters, digits, dot, dash or underscore", e.Domain)
	}
	if !contains(EmbedDialects, e.Dialect) {
		return fmt.Errorf("dialect %q is not supported", e.Dialect)
	}
	if e.TimeoutSeconds < 1 || e.TimeoutSeconds > 600 {
		return fmt.Errorf("timeout_seconds must be between 1 and 600")
	}
	if e.MaxTokens < 0 {
		return fmt.Errorf("max_tokens must not be negative")
	}
	if apiKey == "" && !credentialOptionalEmbedDialects[strings.ToLower(e.Dialect)] {
		return fmt.Errorf("api_key is required for dialect %q", e.Dialect)
	}
	return nil
}

func (r RerankConfig) validate() error {
	if !r.Enabled {
		return nil
	}
	if err := validateBaseURL(r.BaseURL); err != nil {
		return err
	}
	if strings.TrimSpace(r.Model) == "" {
		return fmt.Errorf("model is empty")
	}
	if !contains(RerankDialects, r.Dialect) {
		return fmt.Errorf("dialect %q is not supported", r.Dialect)
	}
	if r.TimeoutSeconds < 1 || r.TimeoutSeconds > 600 {
		return fmt.Errorf("timeout_seconds must be between 1 and 600")
	}
	return nil
}

func validateBaseURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fmt.Errorf("base_url is empty")
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("base_url must be an http or https URL with a host")
	}
	if u.User != nil {
		return fmt.Errorf("base_url must not carry credentials")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("base_url must not carry a query or fragment")
	}
	return nil
}

func contains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

// EmbedDescriptor builds the complete descriptor kbcli needs. Transport
// values stay in memory only; they are never written to an index header.
func (c Config) EmbedDescriptor(sec Secrets) embed.Descriptor {
	return embed.Descriptor{
		Provider:       embed.ProviderRemote,
		Ref:            c.Embed.Model,
		Dim:            c.Embed.Dim,
		Domain:         c.Embed.Domain,
		QueryPrefix:    c.Embed.QueryPrefix,
		DocumentPrefix: c.Embed.DocumentPrefix,
		MaxTokens:      c.Embed.MaxTokens,
		Precision:      "fp32",
		Provision:      embed.ProvisionRemote,
		BaseURL:        strings.TrimRight(strings.TrimSpace(c.Embed.BaseURL), "/"),
		APIKey:         sec.EmbedAPIKey,
		Timeout:        time.Duration(c.Embed.TimeoutSeconds) * time.Second,
		Dialect:        c.Embed.Dialect,
	}
}

// ApplyToOptions registers the remote embedder with kbcli. The map is keyed by
// both the model ref and the full retrieval-domain key, so a search on an old
// index still resolves its descriptor. CurrentEmbedder is what a new Index
// builds with.
func (c Config) ApplyToOptions(opts *engine.Options, sec Secrets) {
	opts.RemoteEmbedders = nil
	opts.CurrentEmbedder = embed.Descriptor{}
	if !c.Embed.Enabled {
		return
	}
	d := c.EmbedDescriptor(sec)
	opts.RemoteEmbedders = map[string]embed.Descriptor{
		d.Ref:       d,
		d.Version(): d,
	}
	opts.CurrentEmbedder = d
}

// ApplyToQuery injects the host-owned rerank transport into one project's
// query options. It never forces rerank_enabled or rerank_type: the project's
// catalog settings stay the single switch that turns reranking on.
func (c Config) ApplyToQuery(q *engine.QueryOptions, sec Secrets) {
	if !c.Rerank.Enabled {
		return
	}
	q.RerankBaseURL = strings.TrimRight(strings.TrimSpace(c.Rerank.BaseURL), "/")
	q.RerankAPIKey = sec.RerankAPIKey
	q.RerankDialect = c.Rerank.Dialect
	q.RerankTimeout = time.Duration(c.Rerank.TimeoutSeconds) * time.Second
	if strings.TrimSpace(c.Rerank.Model) != "" {
		q.RerankModel = strings.TrimSpace(c.Rerank.Model)
	}
}

// ProbeOptions builds the engine.Options and QueryOptions an engine.Probe call
// needs, from the same configuration the live engine uses.
func (c Config) ProbeOptions(sec Secrets) (engine.Options, engine.QueryOptions) {
	opts := engine.Options{}
	c.ApplyToOptions(&opts, sec)
	q := engine.QueryOptions{}
	c.ApplyToQuery(&q, sec)
	return opts, q
}
