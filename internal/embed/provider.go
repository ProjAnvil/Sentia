package embed

import (
	"fmt"

	"sentia/internal/store"
)

// Embedder provider names accepted by NewForProvider (config wiring uses these
// strings; the registry is the single place that maps them to constructors).
const (
	ProviderLocal  = "local"
	ProviderRembed = "rembed"
)

// DefaultRembedRef is the model NewForProvider(ProviderRembed, "") loads:
// the multilingual e5-small encoder — multilingual coverage matching Sentia's
// mixed-language knowledge base at 384-dim (store.EmbedDim, so it drops into
// the existing vec0 table without re-indexing).
const DefaultRembedRef = "intfloat/multilingual-e5-small"

// NewForProvider builds the store.Embedder named by provider.
//
// Version identity (knowledge-archive spec): the local hash embedder's
// generation is store.LocalEmbedderVersion — declared in store to keep the
// embed -> store dependency one-way — while RembedEmbedder self-identifies via
// Version() = "rembed:<model ref>". Phase-2 re-embed compares these against
// the EmbedderVer stamped on KnowledgeRecord rows.
func NewForProvider(provider, modelRef string) (store.Embedder, error) {
	switch provider {
	case ProviderLocal:
		return NewLocal(store.EmbedDim), nil
	case ProviderRembed:
		ref := modelRef
		if ref == "" {
			ref = DefaultRembedRef
		}
		// Load errors (missing dir, unsupported id, network) propagate as-is:
		// they already carry the "rembed:" prefix and the offending ref.
		return NewRembed(ref)
	default:
		return nil, fmt.Errorf("embed: unknown embedder provider %q (want %q or %q)", provider, ProviderLocal, ProviderRembed)
	}
}
