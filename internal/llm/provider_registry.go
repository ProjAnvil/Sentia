package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"sentia/internal/model"
	"sentia/internal/store"
)

// ErrUnknownProviderFeature marks a feature ID outside the product-function catalog.
var ErrUnknownProviderFeature = errors.New("unknown LLM provider feature")

// ProviderRecord is the decrypted connection data resolved for one feature.
type ProviderRecord struct {
	ID      string
	BaseURL string
	Key     string
	Model   string
}

// ResolveProviderRecord reads the registry on every call: a feature binding wins
// over the global provider; no provider leaves the feature unavailable.
func ResolveProviderRecord(st *store.Store, featureID string) (ProviderRecord, error) {
	if !ValidProviderFeature(featureID) {
		return ProviderRecord{}, fmt.Errorf("%w: %s", ErrUnknownProviderFeature, featureID)
	}
	if st == nil {
		return ProviderRecord{}, fmt.Errorf("%w: store is nil", ErrUnavailable)
	}
	providerID, err := st.LLMProviderBinding(featureID)
	if err != nil {
		return ProviderRecord{}, err
	}
	var row model.LLMProvider
	if providerID != "" {
		row, err = st.GetLLMProvider(providerID)
	} else {
		row, err = st.GlobalLLMProvider()
	}
	if errors.Is(err, store.ErrNotFound) {
		return ProviderRecord{}, fmt.Errorf("%w: no provider for feature %s", ErrUnavailable, featureID)
	}
	if err != nil {
		return ProviderRecord{}, err
	}
	return providerRecordFromRow(st, row)
}

// ResolveProviderRecordByID reads one provider by id. It is used when persisted
// settings name a provider explicitly, outside the feature binding chain.
func ResolveProviderRecordByID(st *store.Store, providerID string) (ProviderRecord, error) {
	if st == nil {
		return ProviderRecord{}, fmt.Errorf("%w: store is nil", ErrUnavailable)
	}
	row, err := st.GetLLMProvider(providerID)
	if errors.Is(err, store.ErrNotFound) {
		return ProviderRecord{}, fmt.Errorf("%w: provider %s", ErrUnavailable, providerID)
	}
	if err != nil {
		return ProviderRecord{}, err
	}
	return providerRecordFromRow(st, row)
}

func providerRecordFromRow(st *store.Store, row model.LLMProvider) (ProviderRecord, error) {
	key, err := st.DecryptLLMProviderKey(row.APIKeyEnc)
	if err != nil {
		return ProviderRecord{}, err
	}
	return ProviderRecord{
		ID: row.ID, BaseURL: strings.TrimRight(row.BaseURL, "/"), Key: key, Model: row.Model,
	}, nil
}

// NewProviderFor builds a fresh OpenAI-compatible provider for one product function.
func NewProviderFor(st *store.Store, featureID string) (Provider, error) {
	rec, err := ResolveProviderRecord(st, featureID)
	if err != nil {
		return nil, err
	}
	return &maskedProvider{src: st, inner: &openAI{
		base: rec.BaseURL, key: rec.Key, model: rec.Model,
		client: &http.Client{Timeout: 120 * time.Second},
	}}, nil
}

// maskedProvider preserves the llm.mask egress rules on registry-backed providers.
type maskedProvider struct {
	src   SettingGetter
	inner Provider
}

func (p *maskedProvider) Available() bool { return p.inner.Available() }

func (p *maskedProvider) Complete(ctx context.Context, system, user string) (string, error) {
	return p.inner.Complete(ctx, maskOutbound(p.src, system), maskOutbound(p.src, user))
}

func (p *maskedProvider) Stream(ctx context.Context, system, user string) (<-chan string, <-chan error) {
	return p.inner.Stream(ctx, maskOutbound(p.src, system), maskOutbound(p.src, user))
}

func (p *maskedProvider) Structured(ctx context.Context, system, user string, schema map[string]any) (json.RawMessage, error) {
	return p.inner.Structured(ctx, maskOutbound(p.src, system), maskOutbound(p.src, user), schema)
}

func (p *maskedProvider) WithTools(ctx context.Context, system, user string, tools []Tool) (string, error) {
	return p.inner.WithTools(ctx, maskOutbound(p.src, system), maskOutbound(p.src, user), tools)
}

// NewDescriptorProvider returns a Provider that resolves the feature from the
// registry on every call. When the registry has no provider for the feature,
// it falls back to the given env provider, preserving env-only deployments.
func NewDescriptorProvider(st *store.Store, featureID string, fallback Provider) Provider {
	return &descriptorProvider{st: st, featureID: featureID, fallback: fallback}
}

// descriptorProvider never caches the resolved provider: runtime registry
// changes must take effect on the next call. Masking stays with the registry
// provider; the env fallback keeps its existing (unmasked) behavior.
type descriptorProvider struct {
	st        *store.Store
	featureID string
	fallback  Provider
}

func (p *descriptorProvider) current() Provider {
	if inner, err := NewProviderFor(p.st, p.featureID); err == nil {
		return inner
	}
	if p.fallback != nil {
		return p.fallback
	}
	return &noop{}
}

func (p *descriptorProvider) Available() bool { return p.current().Available() }

func (p *descriptorProvider) Complete(ctx context.Context, system, user string) (string, error) {
	return p.current().Complete(ctx, system, user)
}

func (p *descriptorProvider) Stream(ctx context.Context, system, user string) (<-chan string, <-chan error) {
	return p.current().Stream(ctx, system, user)
}

func (p *descriptorProvider) Structured(ctx context.Context, system, user string, schema map[string]any) (json.RawMessage, error) {
	return p.current().Structured(ctx, system, user, schema)
}

func (p *descriptorProvider) WithTools(ctx context.Context, system, user string, tools []Tool) (string, error) {
	return p.current().WithTools(ctx, system, user, tools)
}
