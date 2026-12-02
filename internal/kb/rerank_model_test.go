package kb

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/projanvil/langchain-golang/core/language"
	"github.com/projanvil/langchain-golang/core/messages"
	"github.com/projanvil/langchain-golang/core/runnables"
	"github.com/projanvil/langchain-golang/core/schema"
	coretools "github.com/projanvil/langchain-golang/core/tools"
)

const rerankSystemMarker = "Rank the numbered passages"

// scriptedRerankModel answers kbcli's LLM rerank prompt with a host-supplied
// ordering, and records every call so a test can count rerank stages. Every
// other model stage answers PASS: the tests in this file isolate reranking.
type scriptedRerankModel struct {
	mu    sync.Mutex
	calls []string
	rank  func(query string, passages []string) []int
}

func (m *scriptedRerankModel) Invoke(_ context.Context, input []messages.Message, _ ...runnables.Option) (messages.Message, error) {
	system, user := "", ""
	if len(input) > 0 {
		system = input[0].Content
		user = input[len(input)-1].Content
	}
	m.mu.Lock()
	m.calls = append(m.calls, user)
	m.mu.Unlock()
	if !strings.Contains(system, rerankSystemMarker) {
		return messages.AI("PASS"), nil
	}
	query, passages := parseRerankPrompt(user)
	order := m.rank(query, passages)
	parts := make([]string, 0, len(order))
	for _, n := range order {
		parts = append(parts, strconv.Itoa(n))
	}
	return messages.AI(strings.Join(parts, ",")), nil
}

func (m *scriptedRerankModel) rerankCalls() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.calls)
}

func (m *scriptedRerankModel) Batch(ctx context.Context, inputs [][]messages.Message, opts ...runnables.Option) ([]messages.Message, error) {
	out := make([]messages.Message, 0, len(inputs))
	for _, input := range inputs {
		msg, err := m.Invoke(ctx, input, opts...)
		if err != nil {
			return nil, err
		}
		out = append(out, msg)
	}
	return out, nil
}

func (m *scriptedRerankModel) Stream(ctx context.Context, input []messages.Message, opts ...runnables.Option) (runnables.Stream[messages.Message], error) {
	msg, err := m.Invoke(ctx, input, opts...)
	if err != nil {
		return nil, err
	}
	return runnables.NewSliceStream([]messages.Message{msg}), nil
}

func (*scriptedRerankModel) InputSchema() schema.Schema  { return nil }
func (*scriptedRerankModel) OutputSchema() schema.Schema { return nil }
func (m *scriptedRerankModel) BindTools([]coretools.Tool) (language.ChatModel, error) {
	return m, nil
}
func (*scriptedRerankModel) Capabilities() language.ChatModelCapabilities {
	return language.ChatModelCapabilities{}
}

// parseRerankPrompt reads the question and numbered passages from the engine's
// LLM rerank prompt. It keeps the test's ranking independent of the engine's
// internal hit identifiers: only the visible passage text is used.
func parseRerankPrompt(user string) (string, []string) {
	lines := strings.Split(user, "\n")
	query := ""
	passages := []string{}
	inPassages := false
	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, "Question: "):
			query = strings.TrimPrefix(line, "Question: ")
		case line == "Passages:":
			inPassages = true
		case inPassages:
			n, text, ok := strings.Cut(line, ": ")
			if !ok {
				continue
			}
			if _, err := strconv.Atoi(n); err != nil {
				continue
			}
			passages = append(passages, text)
		}
	}
	return query, passages
}

// overlapRerank reorders passages by how many query words they contain. It is
// independent of the labeled expected source: the script only sees the text a
// real reranker would see in the engine prompt.
func overlapRerank(query string, passages []string) []int {
	words := strings.Fields(strings.ToLower(query))
	scored := make([]struct{ idx, score int }, len(passages))
	for i, passage := range passages {
		lower := strings.ToLower(passage)
		score := 0
		for _, word := range words {
			if strings.Contains(lower, word) {
				score++
			}
		}
		scored[i] = struct{ idx, score int }{idx: i + 1, score: score}
	}
	sort.SliceStable(scored, func(i, j int) bool { return scored[i].score > scored[j].score })
	out := make([]int, 0, len(scored))
	for _, row := range scored {
		out = append(out, row.idx)
	}
	return out
}

// reverseRerank is a deterministic script that changes the retrieval order
// without looking at the expected answer of any labeled question.
func reverseRerank(_ string, passages []string) []int {
	out := make([]int, 0, len(passages))
	for n := len(passages); n > 0; n-- {
		out = append(out, n)
	}
	if len(out) == 0 {
		panic(fmt.Sprintf("scripted rerank got no passages from %q", passages))
	}
	return out
}
