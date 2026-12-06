// chatbot_test.go: the rule-based surfaces of the bot — intent classification priority,
// group persona prompts, the degraded (no-LLM) answer path and the impact gate. The LLM
// paths stay untested here (network-shaped); the rules are the availability guarantee.
package chatbot

import (
	"context"
	"strings"
	"testing"

	"sentia/internal/embed"
	"sentia/internal/graph"
	"sentia/internal/kb"
	"sentia/internal/llm"
	"sentia/internal/model"
	"sentia/internal/store"
)

func botFixture(t *testing.T) (*Bot, *store.Store) {
	t.Helper()
	st, err := store.OpenPlain(t.TempDir()+"/bot.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	g := graph.New(st, t.TempDir()+"/materials.vg")
	t.Cleanup(func() { g.Close() })
	return New(st, llm.FromEnv(), g), st
}

func TestUserMessageResetsCitationLedger(t *testing.T) {
	b, st := botFixture(t)
	st.SetEmbedder(embed.NewLocal(64))
	sessionID := int64(4242)
	before := kb.LedgerForSession(sessionID)
	if err := b.AppendMessage(sessionID, "user", "a new question"); err != nil {
		t.Fatal(err)
	}
	if after := kb.LedgerForSession(sessionID); after == before {
		t.Fatal("appending a user message must install a fresh citation ledger")
	}
}

func TestRequiresRetrievalSkipsSmallTalk(t *testing.T) {
	cases := []struct {
		question string
		want     bool
	}{
		{"你好", false},
		{"您好！", false},
		{"Hello", false},
		{"How are you?", false},
		{"谢谢", false},
		{"retry policy", true},
		{"你好，支付接口的进展怎么样？", true},
	}
	for _, c := range cases {
		if got := RequiresRetrieval(c.question); got != c.want {
			t.Errorf("RequiresRetrieval(%q) = %v, want %v", c.question, got, c.want)
		}
	}
}

func TestIntentRulePriority(t *testing.T) {
	b, _ := botFixture(t)
	cases := []struct {
		q, want string
	}{
		{"改了支付接口会影响什么", "impact_lookup"},   // impact outranks api_lookup
		{"转账功能现在什么进度", "feature_progress"}, //
		{"查一下余额接口", "api_lookup"},          // api outranks schema
		{"users 表的字段有哪些", "schema_lookup"}, //
		{"上个版本怎么回滚", "release_lookup"},     //
		{"用例覆盖了多少", "testcase_lookup"},     //
		{"你好", "general"},                  // no keyword → general
		{"API 大小写混合也能命中", "api_lookup"},    // lowercased matching
	}
	for _, c := range cases {
		if got := b.intent(c.q); got != c.want {
			t.Errorf("intent(%q) = %s, want %s", c.q, got, c.want)
		}
	}
}

func TestStreamAskSkipsRetrievalForSmallTalk(t *testing.T) {
	b, st := botFixture(t)
	st.SetEmbedder(embed.NewLocal(64))
	metaCalls := 0
	ans, err := b.StreamAsk(context.Background(), &model.User{ID: 1, ActiveGroup: "product"}, 0, "你好",
		func(string) error { return nil },
		func([]model.Citation, string) { metaCalls++ },
	)
	if err != nil {
		t.Fatal(err)
	}
	if metaCalls != 0 {
		t.Fatalf("small talk emitted %d retrieval meta events, want zero", metaCalls)
	}
	if len(ans.Citations) != 0 {
		t.Fatalf("small talk citations = %+v, want none", ans.Citations)
	}
}

func TestImpactOfGates(t *testing.T) {
	b, _ := botFixture(t)
	cite := model.Citation{EntityType: "api", EntityID: 7}
	// non-impact intent never traverses even with citations in hand
	if got := b.impactOf([]model.Citation{cite}, "api_lookup"); got != nil {
		t.Fatalf("non-impact intent must not traverse, got %+v", got)
	}
	// impact intent with a non-material citation type also stays put
	bad := model.Citation{EntityType: "audit", EntityID: 1}
	if got := b.impactOf([]model.Citation{bad}, "impact_lookup"); got != nil {
		t.Fatalf("non-material citation must not traverse, got %+v", got)
	}
	// no citations at all: nil
	if got := b.impactOf(nil, "impact_lookup"); got != nil {
		t.Fatalf("citationless impact must be nil, got %+v", got)
	}
}

func TestBuildContextBudgetAndNumbering(t *testing.T) {
	b, _ := botFixture(t)
	cites := []model.Citation{
		{Title: "Spec v1", EntityType: "spec", EntityID: 11, Excerpt: "片段一"},
		{Title: "Plan v1", EntityType: "plan", EntityID: 12, Excerpt: "片段二"},
	}
	ctx := b.buildContext(cites, "")
	if !strings.Contains(ctx, "[1] Spec v1（spec#11）") || !strings.Contains(ctx, "[2] Plan v1（plan#12）") {
		t.Fatalf("citations must be numbered with entity anchors, got:\n%s", ctx)
	}
	// Budget pressure: a long memory floors the budget at 1000 chars; entries beyond it
	// are cut with the truncation marker (two ~600-char excerpts cannot both fit).
	fat := []model.Citation{
		{Title: "Fat A", EntityType: "spec", EntityID: 21, Excerpt: strings.Repeat("a", 600)},
		{Title: "Fat B", EntityType: "spec", EntityID: 22, Excerpt: strings.Repeat("b", 600)},
	}
	cut := b.buildContext(fat, strings.Repeat("m", ContextBudgetChars))
	if !strings.Contains(cut, "超出上下文预算") {
		t.Fatalf("over-budget citations must be cut with the truncation marker, got tail %q", cut[max(0, len(cut)-80):])
	}
	if len(cut) > ContextBudgetChars+2000 { // budget floors at 1000 chars; the marker plus one entry may exceed the raw budget
		t.Fatalf("context must stay near budget, got %d chars", len(cut))
	}
}

func TestGroupPromptFallback(t *testing.T) {
	if got := groupPrompt("product"); got == "" || got == groupPrompt("no-such-group") {
		t.Fatal("a known group must get its persona, distinct from the fallback")
	}
	if !strings.Contains(groupPrompt("no-such-group"), "问答助手") {
		t.Fatalf("unknown group must fall back to the generic persona, got %q", groupPrompt("no-such-group"))
	}
}
