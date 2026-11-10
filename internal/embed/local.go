// Package embed 提供可插拔文本向量化。
// LocalEmbedder 是零依赖默认实现：字符 n-gram 哈希 + 词频加权 + L2 归一化。
// 不依赖外部模型即可工作（D6：模型是质量放大器，不是功能开关）。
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

// Embed 把文本编码为定长向量。
func (e *LocalEmbedder) Embed(text string) ([]float32, error) {
	v := make([]float32, e.dim)
	text = strings.ToLower(text)
	// 词级 uni-gram + 字符 3-gram 混合，兼顾语义与字面匹配。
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
	// L2 归一化。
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
