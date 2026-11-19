// engine_prd_test.go: B1 batching rulings (PRD multiformat spec §6) — shardPRDAtH2
// cuts only oversized input at H2 boundaries and hard-splits heading-less overflow;
// parseOnePRD keeps LLM-else-rule per document via the rule fallback path.
package workflow

import (
	"strings"
	"testing"

	
)

func TestShardPRDAtH2UnderBudgetWhole(t *testing.T) {
	small := "# A\n\n正文"
	if got := shardPRDAtH2(small, 600); len(got) != 1 || got[0] != small {
		t.Fatalf("under-budget input must stay whole, got %v", got)
	}
}

func TestShardPRDAtH2SplitsAtHeadings(t *testing.T) {
	var b strings.Builder
	b.WriteString("## 甲\n" + strings.Repeat("甲内容。", 20000) + "\n") // 80k runes > budget
	b.WriteString("## 乙\n" + strings.Repeat("乙内容。", 100))
	shards := shardPRDAtH2(b.String(), prdShardRunes)
	if len(shards) < 2 {
		t.Fatalf("oversized doc must shard, got %d", len(shards))
	}
	for i, sh := range shards {
		if l := len([]rune(sh)); l > prdShardRunes+2 {
			t.Errorf("shard %d over budget: %d runes", i, l)
		}
	}
	// The oversized H1-style section hard-splits mid-content (continuation shards carry
	// no heading by design); the tail section must still open at its own H2 boundary.
	if !strings.Contains(shards[len(shards)-1], "乙内容") {
		t.Fatal("tail section lost")
	}
}

// TestParseOnePRDRuleFallback covers the no-LLM degradation at document granularity:
// every shard reaches ruleParsePRD and the items merge (uploaded docs go through this
// path whenever the LLM is unavailable — same contract as the pre-batching engine).
func TestParseOnePRDRuleFallback(t *testing.T) {
	e, _ := newEngine(t) // noop LLM -> rule path
	doc := "## 登录\n- 手机号验证码登录\n\n## 支付\n- 余额支付\n- 票据支付"
	items := e.parseOnePRD(t.Context(), 0, doc)
	if len(items) < 2 {
		t.Fatalf("rule fallback must itemize both sections, got %d: %+v", len(items), items)
	}
	joined := ""
	for _, it := range items {
		joined += it.Title + it.Description
	}
	for _, want := range []string{"登录", "支付"} {
		if !strings.Contains(joined, want) {
			t.Errorf("section %q missing from items", want)
		}
	}
}
