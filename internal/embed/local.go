// Package embed provides pluggable text vectorization.
// LocalEmbedder is the zero-dependency default: character n-gram hashing + term-frequency weighting + L2 normalization.
// Works without any external model (D6: the model is a quality amplifier, not a feature switch).
package embed

import (
	"hash/fnv"
	"math"
	"strings"
)

type LocalEmbedder struct {
	dim int
}

func NewLocal(dim int) *LocalEmbedder {
	if dim <= 0 {
		dim = 384
	}
	return &LocalEmbedder{dim: dim}
}

func (e *LocalEmbedder) Dim() int { return e.dim }

// Embed encodes text into a fixed-length vector.
func (e *LocalEmbedder) Embed(text string) ([]float32, error) {
	v := make([]float32, e.dim)
	text = strings.ToLower(text)
	// word-level uni-gram + character 3-gram blend, balancing semantics and literal matching.
	words := strings.FieldsFunc(text, func(r rune) bool {
		return !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9') && r < 128
	})
	for _, w := range words {
		e.add(v, "w:"+w, 1.0)
	}
	runes := []rune(text)
	for i := 0; i+3 <= len(runes); i++ {
		e.add(v, "c:"+string(runes[i:i+3]), 0.4)
	}
	// L2 normalization.
	var norm float64
	for _, x := range v {
		norm += float64(x) * float64(x)
	}
	norm = math.Sqrt(norm)
	if norm > 0 {
		for i := range v {
			v[i] = float32(float64(v[i]) / norm)
		}
	}
	return v, nil
}

func (e *LocalEmbedder) add(v []float32, key string, weight float64) {
	h := fnv.New64a()
	_, _ = h.Write([]byte(key))
	idx := int(h.Sum64() % uint64(e.dim))
	v[idx] += float32(weight)
}
