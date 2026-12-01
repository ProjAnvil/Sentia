// deps_test.go: the per-turn Deps contract — a tool call with no KB service or
// no selected project must degrade to actionable text, never panic.
package agenttools

import (
	"context"
	"strings"
	"testing"
)

func TestKBCLIEmptyDepsReturnsActionableFailure(t *testing.T) {
	e := entry(t, "kbcli_search")
	res, err := e.Run(context.Background(), &Deps{}, map[string]any{"query": "retry policy"})
	if err != nil {
		t.Fatalf("a missing service must be a tool result, not an error: %v", err)
	}
	if !strings.Contains(res.Content, "KB_ENGINE_UNAVAILABLE") {
		t.Fatalf("empty Deps content = %q, want an actionable KB_ENGINE_UNAVAILABLE message", res.Content)
	}
	if len(res.Content) < 80 {
		t.Fatalf("empty Deps content = %q, want an actionable explanation, not a bare code", res.Content)
	}
}
