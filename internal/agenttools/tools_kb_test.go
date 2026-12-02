// tools_kb_test.go: manifest contract of the single kbcli tool. kbcli owns the
// retrieval; Sentia owns the agent loop and the two file tools.
package agenttools

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ProjAnvil/kbcli/engine"
	"github.com/projanvil/langchain-golang/core/schema"

	"sentia/internal/model"
	"sentia/internal/store"
)

func TestKBCLIManifestEntry(t *testing.T) {
	var found []Entry
	for _, e := range Registry() {
		if strings.HasPrefix(e.Name, "kbcli_") {
			found = append(found, e)
		}
	}
	if len(found) != 1 || found[0].Name != "kbcli_search" {
		t.Fatalf("registry must expose exactly one kbcli tool named kbcli_search, got %d entries: %+v", len(found), found)
	}
	e := found[0]
	if e.Risk != RiskReadonly {
		t.Errorf("kbcli_search risk = %q, want %q", e.Risk, RiskReadonly)
	}
	if e.Action != "feature:read" {
		t.Errorf("kbcli_search action = %q, want %q", e.Action, "feature:read")
	}
	required, ok := e.Schema["required"].([]string)
	if !ok || len(required) != 1 || required[0] != "query" {
		t.Fatalf("kbcli_search required args = %v, want exactly [query]", e.Schema["required"])
	}
	props, ok := e.Schema["properties"].(map[string]any)
	if !ok || len(props) != 1 {
		t.Fatalf("kbcli_search properties = %v, want exactly one property", e.Schema["properties"])
	}
	query, ok := props["query"].(schema.Schema)
	if !ok || query["type"] != "string" {
		t.Fatalf("kbcli_search query property = %v, want a string schema", props["query"])
	}
	const wantDesc = "Use the user's original words or a self-contained rewrite"
	if desc, _ := query["description"].(string); !strings.Contains(desc, wantDesc) {
		t.Errorf("kbcli_search query description = %q, want it to contain %q", desc, wantDesc)
	}
}

// fakeKBSearcher records the handler's call and returns a scripted outcome.
type fakeKBSearcher struct {
	result  KBSearchResult
	err     error
	project int64
	session int64
	query   string
	lang    string
	calls   int
}

func (f *fakeKBSearcher) Search(_ context.Context, projectID, sessionID int64, query, language string) (KBSearchResult, error) {
	f.project, f.session, f.query, f.lang, f.calls = projectID, sessionID, query, language, f.calls+1
	return f.result, f.err
}

func kbHit(kb, path, source, title, heading, text string, start, end, rank int) engine.Hit {
	return engine.Hit{
		KB: kb, ChunkID: kb + "-" + path, Path: path, Source: source,
		Title: title, Heading: heading, Text: text,
		Lines: engine.LineRange{Start: start, End: end}, Rank: rank,
	}
}

func TestKBCLIHandlerRendersOneGlobalList(t *testing.T) {
	fake := &fakeKBSearcher{result: KBSearchResult{
		Outcome: engine.SearchOutcome{
			Hits: []engine.Hit{
				kbHit("docs", "/root/kb/docs/a.md", "a.md", "Alpha", "Retry policy", "Use exponential backoff", 10, 20, 1),
				kbHit("base-7", "/root/analysis/b.md", "repo/b.md", "Beta", "Limits", "Three attempts total", 3, 9, 2),
			},
			KBs: []engine.IndexInfo{
				{KB: "docs", BuiltAt: time.Unix(1000, 0), StaleFields: []string{"embedder"}},
				{KB: "base-7", BuiltAt: time.Unix(2000, 0)},
			},
			Stages: []engine.StageReport{{Name: engine.StageRetrieval, Ran: "hybrid"}},
		},
		Stages: []engine.StageReport{{Name: engine.StageRetrieval, Ran: "hybrid"}},
	}}
	d := &Deps{KB: fake, ProjectID: 7, SessionID: 9, Language: "en"}
	res, err := entry(t, "kbcli_search").Run(context.Background(), d, map[string]any{"query": "retry policy"})
	if err != nil {
		t.Fatal(err)
	}
	if fake.calls != 1 || fake.project != 7 || fake.session != 9 || fake.query != "retry policy" || fake.lang != "en" {
		t.Fatalf("searcher call = %+v, want one call with (7, 9, retry policy, en)", fake)
	}
	for _, want := range []string{"[1]", "[2]", "docs", "base-7", "/root/kb/docs/a.md", "10-20", "Retry policy", "exponential backoff", "/root/analysis/b.md"} {
		if !strings.Contains(res.Content, want) {
			t.Errorf("result content missing %q: %s", want, res.Content)
		}
	}
	if strings.Index(res.Content, "[1]") > strings.Index(res.Content, "[2]") {
		t.Fatalf("hits must stay in kbcli's global rank order: %s", res.Content)
	}
	card, ok := res.Card.(KBSearchCard)
	if !ok {
		t.Fatalf("result card = %T, want KBSearchCard", res.Card)
	}
	if card.Kind != "kb_search" || len(card.Evidence) != 2 || len(card.Stages) != 1 || len(card.Indexes) != 2 {
		t.Fatalf("card mismatch: %+v", card)
	}
	if card.Evidence[0]["kb"] != "docs" || card.Evidence[1]["kb"] != "base-7" {
		t.Fatalf("evidence must keep kb ids and global order: %+v", card.Evidence)
	}
	if card.Indexes[0]["stale"] != true {
		t.Fatalf("stale index must be marked: %+v", card.Indexes[0])
	}
}

func TestKBCLIHandlerLedgerNumbersStayStableAcrossSearches(t *testing.T) {
	first := &fakeKBSearcher{result: KBSearchResult{Outcome: engine.SearchOutcome{
		Hits: []engine.Hit{kbHit("docs", "/p/a.md", "a.md", "A", "", "first", 1, 2, 1)},
	}}}
	second := &fakeKBSearcher{result: KBSearchResult{Outcome: engine.SearchOutcome{
		Hits: []engine.Hit{
			kbHit("base-1", "/p/c.md", "c.md", "C", "", "third", 1, 2, 1),
			kbHit("docs", "/p/a.md", "a.md", "A", "", "first again", 3, 4, 2),
		},
	}}}
	e := entry(t, "kbcli_search")
	ledger := engine.NewLedger()
	d := &Deps{KB: first, ProjectID: 1, Language: "zh", Ledger: ledger}
	res1, err := e.Run(context.Background(), d, map[string]any{"query": "first question"})
	if err != nil {
		t.Fatal(err)
	}
	d.KB = second
	res2, err := e.Run(context.Background(), d, map[string]any{"query": "follow-up"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res1.Content, "[1]") {
		t.Fatalf("first search content = %q, want [1]", res1.Content)
	}
	if !strings.Contains(res2.Content, "[2]") || !strings.Contains(res2.Content, "[1]") {
		t.Fatalf("second search content = %q, want [2] then the stable [1]", res2.Content)
	}
	card := res2.Card.(KBSearchCard)
	if card.Evidence[0]["number"] != 2 || card.Evidence[1]["number"] != 1 {
		t.Fatalf("evidence numbers = %+v, want [2, 1]", card.Evidence)
	}
}

func TestKBCLIHandlerEngineErrorHasNoEvidence(t *testing.T) {
	fake := &fakeKBSearcher{
		result: KBSearchResult{Stages: []engine.StageReport{{Name: engine.StageIndex, Ran: "refused"}}},
		err:    errors.New("engine: INDEX_NOT_FOUND"),
	}
	res, err := entry(t, "kbcli_search").Run(context.Background(),
		&Deps{KB: fake, ProjectID: 3, Language: "zh"}, map[string]any{"query": "x"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Content, "KB_ENGINE_UNAVAILABLE") {
		t.Fatalf("engine error content = %q, want an actionable KB_ENGINE_UNAVAILABLE message", res.Content)
	}
	if res.Card == nil {
		t.Fatal("a failed search still reports the stages that ran")
	}
	card := res.Card.(KBSearchCard)
	if len(card.Evidence) != 0 || len(card.Indexes) != 0 || len(card.Stages) != 1 {
		t.Fatalf("failed search card = %+v, want stages only", card)
	}
}

func TestKBCLIHandlerWritesKBSearchAudit(t *testing.T) {
	st, user := fixture(t)
	fake := &fakeKBSearcher{result: KBSearchResult{
		Outcome: engine.SearchOutcome{Hits: []engine.Hit{
			kbHit("docs", "/p/a.md", "a.md", "A", "", "first", 1, 2, 1),
			kbHit("base-1", "/p/b.md", "b.md", "B", "", "second", 3, 4, 2),
		}},
		Stages: []engine.StageReport{{Name: engine.StageRetrieval, Configured: "hybrid", Ran: "hybrid"}},
	}}
	d := &Deps{St: st, User: user, KB: fake, ProjectID: 7, SessionID: 9,
		RequestID: "req-kb-audit", Language: "en"}
	if _, err := entry(t, "kbcli_search").Run(context.Background(), d, map[string]any{"query": "retry policy"}); err != nil {
		t.Fatal(err)
	}

	logs, err := st.ListAudit(store.AuditFilter{EntityType: "kb"})
	if err != nil {
		t.Fatal(err)
	}
	var found *model.AuditLog
	for i := range logs {
		if logs[i].Action == "chat.kb_search" {
			found = &logs[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("audit actions = %v, want chat.kb_search", logs)
	}
	for _, want := range []string{"project=7", "session=9", "result=ok", "hits=2",
		"retrieval", "configured=hybrid", "ran=hybrid"} {
		if !strings.Contains(found.Detail, want) {
			t.Errorf("audit detail %q missing %q", found.Detail, want)
		}
	}
	if found.Via != "agent" || found.RequestID != "req-kb-audit" || found.UserID != user.ID {
		t.Fatalf("audit row = %+v, want the acting user on the agent channel with the request id", found)
	}
}

func TestKBCLIHandlerAuditsFailedSearch(t *testing.T) {
	st, user := fixture(t)
	fake := &fakeKBSearcher{
		result: KBSearchResult{Stages: []engine.StageReport{{
			Name: engine.StageIndex, Ran: "refused", Err: &engine.Error{Code: engine.CodeInvalidArgument},
		}}},
		err: errors.New("engine: INDEX_NOT_FOUND"),
	}
	d := &Deps{St: st, User: user, KB: fake, ProjectID: 3, SessionID: 4}
	if _, err := entry(t, "kbcli_search").Run(context.Background(), d, map[string]any{"query": "x"}); err != nil {
		t.Fatal(err)
	}
	logs, err := st.ListAudit(store.AuditFilter{EntityType: "kb"})
	if err != nil {
		t.Fatal(err)
	}
	var detail string
	for _, entry := range logs {
		if entry.Action == "chat.kb_search" {
			detail = entry.Detail
		}
	}
	for _, want := range []string{"project=3", "session=4", "result=failed", "hits=0", "INVALID_ARGUMENT"} {
		if !strings.Contains(detail, want) {
			t.Errorf("failed-search audit detail %q missing %q", detail, want)
		}
	}
}

func TestKBCLIHandlerRequiresProjectSelection(t *testing.T) {
	fake := &fakeKBSearcher{}
	res, _ := entry(t, "kbcli_search").Run(context.Background(),
		&Deps{KB: fake, Language: "zh"}, map[string]any{"query": "x"})
	if !strings.Contains(res.Content, "SELECT_PROJECT") || fake.calls != 0 {
		t.Fatalf("zero project content = %q calls=%d, want actionable guidance and no search", res.Content, fake.calls)
	}
}
