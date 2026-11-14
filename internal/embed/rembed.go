package embed

import (
	"context"
	"fmt"

	"github.com/rostamlabs/rembed"
)

// RembedEmbedder runs a local neural embedding model in-process via rembed
// (pure Go, no cgo; weights are downloaded from the Hugging Face Hub on first
// load and cached). Experimental backend for the vector index — the local hash
// embedder stays the zero-dependency default (D6).
type RembedEmbedder struct {
	model *rembed.Embedder
	// prefix is the e5-family instruction prefix. The store.Embedder contract
	// embeds queries and documents through the same method, so the symmetric
	// "query: " on both sides is used (valid per e5 usage notes).
	prefix string
}

// NewRembed loads a model by Hugging Face id, local repo dir, or converted dir.
func NewRembed(ref string, opts ...rembed.Option) (*RembedEmbedder, error) {
	m, err := rembed.Load(ref, opts...)
	if err != nil {
		return nil, err
	}
	return &RembedEmbedder{model: m, prefix: "query: "}, nil
}

func (e *RembedEmbedder) Dim() int { return e.model.Dim() }

// Version identifies the embedding generation this embedder writes:
// "rembed:" + model ref (the ref as loaded; rembed normalizes away an
// "hf:" prefix). Phase-2 re-embed compares it against the EmbedderVer stamped
// on KnowledgeRecord rows to decide which vectors are stale.
func (e *RembedEmbedder) Version() string { return "rembed:" + e.model.Model() }

// Embed encodes text into a fixed-length vector.
func (e *RembedEmbedder) Embed(text string) ([]float32, error) {
	vecs, err := e.model.Embed(context.Background(), []string{e.prefix + text})
	if err != nil {
		return nil, err
	}
	if len(vecs) != 1 {
		return nil, fmt.Errorf("rembed: expected 1 vector, got %d", len(vecs))
	}
	return vecs[0], nil
}

func (e *RembedEmbedder) Close() error { return e.model.Close() }
