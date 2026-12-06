// agent_test.go: the agent-turn integration tests (v2 confirmation flow) — a
// scripted ChatModel drives the real CreateAgent graph with the readonly tool
// surface: a write REQUEST surfaces a confirmation payload without executing
// anything, approve executes exactly once with a Via=agent audit row and the
// follow-up turn wraps up, reject never executes, and an unauthorized request
// returns actionable guidance without a card.
package chatbot

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/ProjAnvil/kbcli/engine"
	"github.com/projanvil/langchain-golang/core/language"
	"github.com/projanvil/langchain-golang/core/messages"
	"github.com/projanvil/langchain-golang/core/runnables"
	"github.com/projanvil/langchain-golang/core/schema"
	coretools "github.com/projanvil/langchain-golang/core/tools"

	"sentia/internal/agenttools"
	"sentia/internal/embed"
	"sentia/internal/kb"
	"sentia/internal/model"
	"sentia/internal/store"
)

// scriptedModel pops queued AI messages per Invoke call (the fork's agent tests use
// the same shape); ToolCalls in a queued message drive the tool node.
type scriptedModel struct {
	calls atomic.Int32
	queue []messages.Message
}

var _ language.ChatModel = (*scriptedModel)(nil)

func (m *scriptedModel) Invoke(ctx context.Context, input []messages.Message, opts ...runnables.Option) (messages.Message, error) {
	i := int(m.calls.Add(1)) - 1
	if i >= len(m.queue) {
		return messages.AI("done"), nil
	}
	return m.queue[i], nil
}

func (m *scriptedModel) Batch(ctx context.Context, inputs [][]messages.Message, opts ...runnables.Option) ([]messages.Message, error) {
	out := make([]messages.Message, len(inputs))
	for i := range inputs {
		out[i], _ = m.Invoke(ctx, inputs[i], opts...)
	}
	return out, nil
}

func (m *scriptedModel) Stream(ctx context.Context, input []messages.Message, opts ...runnables.Option) (runnables.Stream[messages.Message], error) {
	msg, err := m.Invoke(ctx, input, opts...)
	if err != nil {
		return nil, err
	}
	return runnables.NewSliceStream([]messages.Message{msg}), nil
}

func (m *scriptedModel) InputSchema() schema.Schema  { return nil }
func (m *scriptedModel) OutputSchema() schema.Schema { return nil }
func (m *scriptedModel) BindTools(boundTools []coretools.Tool) (language.ChatModel, error) {
	return m, nil
}
func (m *scriptedModel) Capabilities() language.ChatModelCapabilities {
	return language.ChatModelCapabilities{ToolCalling: true}
}

// chunkedModel streams one answer as several model chunks so the SSE path is
// exercised with real incremental deltas instead of one assembled Invoke text.
type chunkedModel struct{ scriptedModel }

func (m *chunkedModel) Stream(ctx context.Context, input []messages.Message, opts ...runnables.Option) (runnables.Stream[messages.Message], error) {
	return runnables.NewSliceStream([]messages.Message{
		messages.AI("stream-"),
		messages.AI("ed answer"),
	}), nil
}

func (m *chunkedModel) Capabilities() language.ChatModelCapabilities {
	return language.ChatModelCapabilities{ToolCalling: true, Streaming: true}
}

func (m *chunkedModel) BindTools(boundTools []coretools.Tool) (language.ChatModel, error) {
	return m, nil
}

func TestEventsRecorderHandlesParallelToolCalls(t *testing.T) {
	rec := &eventsRecorder{}
	const calls = 64
	var wg sync.WaitGroup
	for i := 0; i < calls; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			name := fmt.Sprintf("tool_%d", i)
			rec.ToolStart(name, map[string]any{"i": i})
			rec.ToolEnd(name, agenttools.Result{Content: "ok"}, false)
		}(i)
	}
	wg.Wait()
	if len(rec.log) != calls*2 {
		t.Fatalf("recorded %d events, want %d", len(rec.log), calls*2)
	}
	if len(rec.started) != 0 {
		t.Fatalf("start-time map retained %d entries after parallel calls", len(rec.started))
	}
}

func TestCollectConfirmActionsDeduplicatesRepeatedToolEnds(t *testing.T) {
	createArgs := map[string]any{"title": "one write"}
	createCard := agenttools.ConfirmCardPayload{Kind: "confirm", Actions: []agenttools.ConfirmEntry{{
		Name: "sentia_create_feature", Args: createArgs, Summary: "create feature",
	}}}
	defectCard := agenttools.ConfirmCardPayload{Kind: "confirm", Actions: []agenttools.ConfirmEntry{{
		Name: "sentia_create_defect", Args: createArgs, Summary: "create defect",
	}}}
	log := []map[string]any{
		{"type": "tool_end", "card": createCard},
		{"type": "tool_end", "card": createCard},
		{"type": "tool_end", "card": defectCard},
	}

	got := collectConfirmActions(log)
	if len(got) != 2 {
		t.Fatalf("confirm actions = %+v, want two unique operations", got)
	}
	if got[0].Name != "sentia_create_feature" || got[1].Name != "sentia_create_defect" {
		t.Fatalf("confirm action order/names = %+v", got)
	}
}

func TestRunAgentTurnStreamsModelDeltas(t *testing.T) {
	b, _, u := agentFixture(t, &chunkedModel{})
	var deltas []string
	ev := &AgentEvents{OnDelta: func(text string) { deltas = append(deltas, text) }}

	ans, _, err := b.RunAgentTurn(context.Background(), u, 1, "stream an answer", "req-stream", ev)
	if err != nil {
		t.Fatal(err)
	}
	if len(deltas) < 2 {
		t.Fatalf("expected incremental SSE deltas, got %v", deltas)
	}
	if got := strings.Join(deltas, ""); !strings.Contains(got, "stream-ed answer") {
		t.Fatalf("streamed text = %q, want the chunked answer", got)
	}
	if ans.Text != "stream-ed answer" {
		t.Fatalf("assembled answer = %q, want stream-ed answer", ans.Text)
	}
}

// agentFixture builds a bot with a scripted model injected (bypassing the settings
// construction), a product-group user (feature:write granted by Seed), and a project
// the write tools can target (its human key is P0001 — first project in a fresh DB).
func agentFixture(t *testing.T, m language.ChatModel) (*Bot, *store.Store, *model.User) {
	t.Helper()
	b, st := botFixture(t)
	st.SetEmbedder(embed.NewLocal(64)) // prepare()'s vector retrieval needs an embedder
	b.NewModel = func() (language.ChatModel, error) { return m, nil }

	u, err := st.CreateUser("agent@example.com", "Agent User", "pw", false, []string{"product"}, "")
	if err != nil {
		t.Fatal(err)
	}
	proj := &model.Project{Name: "Agent Project", GroupName: "product"}
	if err := st.DB().Create(proj).Error; err != nil {
		t.Fatal(err)
	}
	if proj.Key != "P0001" {
		t.Fatalf("fixture project key = %q, want P0001", proj.Key)
	}
	return b, st, u
}

func toolCallMsg(name string, args map[string]any) messages.Message {
	return messages.Message{
		Role:      messages.RoleAI,
		ToolCalls: []messages.ToolCall{{ID: "call_1", Name: name, Args: args}},
	}
}

// requestWriteMsg is the model asking for a confirmed write through the readonly
// request tool (the only write path — RiskWrite entries are not graph tools).
func requestWriteMsg(operation string, args map[string]any) messages.Message {
	return toolCallMsg("sentia_request_write", map[string]any{"operation": operation, "args": args})
}

func TestAgentSystemPromptIncludesGroundingAndFileTools(t *testing.T) {
	b, _, u := agentFixture(t, &scriptedModel{})
	prompt := b.ForTurn(TurnContext{Language: "en"}).agentSystemPrompt(u)

	if !strings.Contains(prompt, engine.GroundingPrompt(engine.LangEn)) {
		t.Fatal("English system prompt must contain kbcli's grounding rules")
	}
	for _, want := range []string{
		"kbcli_search", "sentia_read_file", "sentia_grep",
		"[n]", "scv/repos/", "sentia_request_write", "PERMISSION_DENIED",
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("system prompt missing %q: %s", want, prompt)
		}
	}
	if strings.Contains(prompt, engine.GroundingPrompt(engine.LangZh)) {
		t.Fatal("an English turn must not append the Chinese grounding rules")
	}

	zhPrompt := b.ForTurn(TurnContext{Language: "zh"}).agentSystemPrompt(u)
	if !strings.Contains(zhPrompt, engine.GroundingPrompt(engine.LangZh)) {
		t.Fatal("Chinese system prompt must contain kbcli's grounding rules")
	}
	if !strings.Contains(zhPrompt, "sentia_request_write") {
		t.Fatal("the existing workflow instructions must remain in the Chinese prompt")
	}
}

func TestEventsRecorderPersistsKBStagesAndEvidence(t *testing.T) {
	var stages, evidence []map[string]any
	rec := &eventsRecorder{ev: &AgentEvents{
		OnKBStages: func(s []map[string]any) { stages = s },
		OnEvidence: func(e []map[string]any) { evidence = e },
	}}
	wantStages := []map[string]any{{"name": "retrieval", "ran": "hybrid"}}
	wantEvidence := []map[string]any{{"number": 1, "kb": "docs", "path": "/kb/a.md"}}
	rec.ToolEnd("kbcli_search", agenttools.Result{
		Content: "evidence",
		Card:    agenttools.KBSearchCard{Kind: "kb_search", Stages: wantStages, Evidence: wantEvidence},
	}, false)

	if len(stages) != 1 || stages[0]["ran"] != "hybrid" {
		t.Fatalf("stage callback = %+v, want the tool_end card stages", stages)
	}
	if len(evidence) != 1 || evidence[0]["kb"] != "docs" {
		t.Fatalf("evidence callback = %+v, want the tool_end card evidence", evidence)
	}
	var foundStages, foundEvidence bool
	for _, entry := range rec.log {
		if entry["type"] == "kb_stages" {
			foundStages = true
		}
		if entry["type"] == "citations" {
			foundEvidence = true
		}
	}
	if !foundStages || !foundEvidence {
		t.Fatalf("persisted event log = %+v, want stages and evidence entries", rec.log)
	}
}

func TestAgentWriteRequestApproveExecutesOnce(t *testing.T) {
	m := &scriptedModel{queue: []messages.Message{
		requestWriteMsg("sentia_create_feature", map[string]any{"project_key": "P0001", "title": "Chat-created feature"}),
		messages.AI("I will create it once you confirm."),
		// follow-up turn (after approve): the model wraps up
		messages.AI("created"),
	}}
	b, st, u := agentFixture(t, m)
	var confirmSeen *ConfirmPayload
	ev := &AgentEvents{OnConfirm: func(p ConfirmPayload) { cp := p; confirmSeen = &cp }}

	ans, log, err := b.RunAgentTurn(context.Background(), u, 1, "create a feature", "req-1", ev)
	if err != nil {
		t.Fatal(err)
	}
	if confirmSeen == nil || ans.Confirmation == nil {
		t.Fatalf("write request must surface a confirmation, got %+v", ans.Confirmation)
	}
	if len(ans.Confirmation.Actions) != 1 || ans.Confirmation.Actions[0].Name != "sentia_create_feature" {
		t.Fatalf("confirmation payload mismatch: %+v", ans.Confirmation.Actions)
	}
	// gatekeeper: nothing persisted before approval
	var n int64
	st.DB().Model(&model.Feature{}).Where("title = ?", "Chat-created feature").Count(&n)
	if n != 0 {
		t.Fatalf("feature must not exist before approval, found %d", n)
	}
	if len(log) == 0 {
		t.Fatal("the request turn must persist its event log")
	}

	ans2, log2, err := b.ResumeAgentTurn(context.Background(), u, 1, confirmSeen.ThreadID, "approve", "req-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = ans2
	st.DB().Model(&model.Feature{}).Where("title = ?", "Chat-created feature").Count(&n)
	if n != 1 {
		t.Fatalf("approved feature must exist exactly once, found %d", n)
	}
	if len(log2) < 3 { // decided + tool_start + tool_end
		t.Fatalf("resume log must carry decision + tool events, got %d", len(log2))
	}
	// the write carries the on-behalf-of audit shape
	var audits []model.AuditLog
	st.DB().Where("action = ? AND via = ?", "agent.feature.create", "agent").Find(&audits)
	if len(audits) != 1 {
		t.Fatalf("expected exactly one via=agent audit row, got %d", len(audits))
	}
	// the follow-up turn ran (third model call wraps up)
	if int(m.calls.Load()) != 3 {
		t.Fatalf("model must be called exactly 3 times (request, ack, wrap-up), got %d", m.calls.Load())
	}
}

func TestAgentWriteRequestRejectNeverExecutes(t *testing.T) {
	m := &scriptedModel{queue: []messages.Message{
		requestWriteMsg("sentia_create_feature", map[string]any{"project_key": "P0001", "title": "Rejected feature"}),
		messages.AI("awaiting"),
		messages.AI("cancelled"),
	}}
	b, st, u := agentFixture(t, m)

	ans, _, err := b.RunAgentTurn(context.Background(), u, 1, "create a feature", "req-2", nil)
	if err != nil || ans.Confirmation == nil {
		t.Fatalf("expected confirmation, ans=%+v err=%v", ans, err)
	}
	if _, _, err := b.ResumeAgentTurn(context.Background(), u, 1, ans.Confirmation.ThreadID, "reject", "req-2", nil); err != nil {
		t.Fatal(err)
	}
	var n int64
	st.DB().Model(&model.Feature{}).Where("title = ?", "Rejected feature").Count(&n)
	if n != 0 {
		t.Fatalf("rejected feature must never exist, found %d", n)
	}
}

func TestAgentReadonlyToolRunsDirectly(t *testing.T) {
	m := &scriptedModel{queue: []messages.Message{
		toolCallMsg("sentia_get_run_status", map[string]any{"feature_key": "F0001"}),
		messages.AI("no run yet"),
	}}
	b, st, u := agentFixture(t, m)
	feat := &model.Feature{ProjectID: 1, Title: "Target feature", State: "draft"}
	if err := st.CreateFeature(feat); err != nil {
		t.Fatal(err)
	}
	var toolEvents int
	ev := &AgentEvents{OnToolEnd: func(name string, res map[string]any, denied bool) { toolEvents++ }}

	ans, log, err := b.RunAgentTurn(context.Background(), u, 1, "where is my feature", "req-3", ev)
	if err != nil {
		t.Fatal(err)
	}
	if ans.Confirmation != nil {
		t.Fatal("readonly turns must never surface a confirmation")
	}
	if toolEvents != 1 {
		t.Fatalf("expected one tool_end event, got %d", toolEvents)
	}
	if len(log) != 2 { // tool_start + tool_end
		t.Fatalf("expected 2 persisted events, got %d", len(log))
	}
}

func TestAgentRbacDenialIsActionableResult(t *testing.T) {
	m := &scriptedModel{queue: []messages.Message{
		requestWriteMsg("sentia_create_feature", map[string]any{"project_key": "P0001", "title": "Should not create"}),
		messages.AI("denied"),
	}}
	b, st, _ := agentFixture(t, m)
	// operations group: feature:write is globally denied by Seed
	u, err := st.CreateUser("viewer@example.com", "Viewer", "pw", false, []string{"operations"}, "")
	if err != nil {
		t.Fatal(err)
	}

	var deniedSeen bool
	ev := &AgentEvents{OnToolEnd: func(name string, res map[string]any, denied bool) { deniedSeen = denied }}
	ans, _, err := b.RunAgentTurn(context.Background(), u, 1, "create a feature", "req-4", ev)
	if err != nil {
		t.Fatal(err)
	}
	if !deniedSeen {
		t.Fatal("expected a denied tool_end")
	}
	if ans.Confirmation != nil {
		t.Fatal("an unauthorized request must never surface a confirmation card")
	}
	var n int64
	st.DB().Model(&model.Feature{}).Where("title = ?", "Should not create").Count(&n)
	if n != 0 {
		t.Fatal("denied write must not create anything")
	}
	var audits []model.AuditLog
	st.DB().Where("action = ? AND via = ?", "rbac.denied", "agent").Find(&audits)
	if len(audits) != 1 {
		t.Fatalf("expected one rbac.denied via=agent audit row, got %d", len(audits))
	}
}

func TestAgentPolicyAllowExecutesInline(t *testing.T) {
	// Policy allow: the request turn executes the write inline — the model sees the
	// result as the tool result, no confirmation payload surfaces (spec §12).
	m := &scriptedModel{queue: []messages.Message{
		requestWriteMsg("sentia_create_feature", map[string]any{"project_key": "P0001", "title": "Auto-allowed"}),
		messages.AI("created"),
	}}
	b, st, u := agentFixture(t, m)
	if err := st.SetGlobalToolPolicy("sentia_create_feature", agenttools.PolicyAllow); err != nil {
		t.Fatal(err)
	}
	var toolEnds int
	ev := &AgentEvents{OnToolEnd: func(name string, res map[string]any, denied bool) { toolEnds++ }}

	ans, log, err := b.RunAgentTurn(context.Background(), u, 1, "create a feature", "req-5", ev)
	if err != nil {
		t.Fatal(err)
	}
	if ans.Confirmation != nil {
		t.Fatal("policy allow must not surface a confirmation")
	}
	var n int64
	st.DB().Model(&model.Feature{}).Where("title = ?", "Auto-allowed").Count(&n)
	if n != 1 {
		t.Fatalf("allow policy must execute inline, found %d features", n)
	}
	if toolEnds < 2 { // request_write + the executed write both emit tool_end
		t.Fatalf("expected request+execution tool events, got %d", toolEnds)
	}
	var audits int64
	st.DB().Model(&model.AuditLog{}).Where("action = ? AND via = ?", "agent.feature.create", "agent").Count(&audits)
	if audits != 1 {
		t.Fatalf("inline execution must audit exactly once, got %d", audits)
	}
	if len(log) < 4 { // request start/end + execution start/end
		t.Fatalf("event log must carry both tool rounds, got %d", len(log))
	}
}

func TestAgentPolicyDenyHidesWrite(t *testing.T) {
	m := &scriptedModel{queue: []messages.Message{
		requestWriteMsg("sentia_create_feature", map[string]any{"project_key": "P0001", "title": "Denied"}),
		messages.AI("not allowed"),
	}}
	b, st, u := agentFixture(t, m)
	if err := st.SetGlobalToolPolicy("sentia_create_feature", agenttools.PolicyDeny); err != nil {
		t.Fatal(err)
	}
	ans, _, err := b.RunAgentTurn(context.Background(), u, 1, "create a feature", "req-6", nil)
	if err != nil {
		t.Fatal(err)
	}
	if ans.Confirmation != nil {
		t.Fatal("denied write must not surface a confirmation")
	}
	var n int64
	st.DB().Model(&model.Feature{}).Where("title = ?", "Denied").Count(&n)
	if n != 0 {
		t.Fatal("denied write must not execute")
	}
}

// acceptanceSearchEngine records the request the real kb.Service builds so the
// A1 test can assert history and project scope without loading an engine.
type acceptanceSearchEngine struct {
	req     engine.SearchRequest
	outcome engine.SearchOutcome
}

func (f *acceptanceSearchEngine) Search(_ context.Context, req engine.SearchRequest) (engine.SearchOutcome, error) {
	f.req = req
	return f.outcome, nil
}

// TestA1RetryPolicyUsesSearchHistoryEvidenceAndCitation covers acceptance A1:
// the pronoun question reaches kbcli_search with the earlier turns as history,
// the agent opens the exact evidence file and the answer carries [1]. A2 is
// covered by the second turn in the same session.
func TestA1RetryPolicyUsesSearchHistoryEvidenceAndCitation(t *testing.T) {
	storage := t.TempDir()
	docs := filepath.Join(storage, "kb", "P0001", "docs")
	if err := os.MkdirAll(docs, 0o755); err != nil {
		t.Fatal(err)
	}
	evidence := filepath.Join(docs, "retry.md")
	if err := os.WriteFile(evidence, []byte("# Retry\nThe retry policy waits 200 milliseconds.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	m := &scriptedModel{queue: []messages.Message{
		toolCallMsg("kbcli_search", map[string]any{"query": "它用的什么重试策略？"}),
		toolCallMsg("sentia_read_file", map[string]any{"path": evidence, "offset": 0, "limit": 5}),
		messages.AI("The retry policy waits 200 milliseconds [1]."),
		toolCallMsg("sentia_plan_workflow_run", map[string]any{"feature_key": "F0001", "prd_text": "Draft the retry workflow"}),
		messages.AI("The workflow plan is ready."),
	}}
	b, st, u := agentFixture(t, m)
	eng := &acceptanceSearchEngine{outcome: engine.SearchOutcome{
		Hits: []engine.Hit{{
			KB: "docs", ChunkID: "c1", Path: evidence, Source: "retry.md",
			Lines: engine.LineRange{Start: 1, End: 2}, Text: "The retry policy waits 200 milliseconds.", Rank: 1,
		}},
		Stages: []engine.StageReport{{Name: engine.StageIndex}},
	}}
	svc := kb.NewService(st, eng, func(string) string { return filepath.Join(storage, "kb", "P0001") },
		func() (language.ChatModel, error) { return &scriptedModel{}, nil })
	// The acceptance engine has no real .kbvec; mark the docs index as built so
	// the new not-built skip does not suppress this seeded retrieval.
	docsIndex, err := st.GetOrCreateKBIndex(docs, 1, "docs")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.DB().Model(&model.KBIndex{}).Where("id = ?", docsIndex.ID).Update("status", kb.StatusReady).Error; err != nil {
		t.Fatal(err)
	}
	turn := b.ForTurn(TurnContext{ProjectID: 1, StorageRoot: storage, Language: "zh"})
	turn.KB = svc

	sess := model.ChatSession{}
	if err := st.DB().Create(&sess).Error; err != nil {
		t.Fatal(err)
	}
	if err := turn.AppendMessage(sess.ID, "user", "What is the retry policy for the payments service?"); err != nil {
		t.Fatal(err)
	}
	if err := turn.AppendMessage(sess.ID, "assistant", "It waits 200 milliseconds."); err != nil {
		t.Fatal(err)
	}

	feat := &model.Feature{ProjectID: 1, Title: "Workflow target", State: "draft"}
	if err := st.CreateFeature(feat); err != nil {
		t.Fatal(err)
	}
	if feat.Key != "F0001" {
		t.Fatalf("fixture feature key = %q, want F0001", feat.Key)
	}

	var evidenceSeen []map[string]any
	ev := &AgentEvents{OnEvidence: func(items []map[string]any) { evidenceSeen = items }}
	ans, log, err := turn.RunAgentTurn(context.Background(), u, sess.ID, "它用的什么重试策略？", "req-a1", ev)
	if err != nil {
		t.Fatal(err)
	}
	if eng.req.Query != "它用的什么重试策略？" {
		t.Fatalf("kbcli_search query = %q, want the user's original words for kbcli to rewrite", eng.req.Query)
	}
	var historyText string
	for _, h := range eng.req.History {
		historyText += h.Content + "\n"
	}
	if !strings.Contains(historyText, "payments service") || !strings.Contains(historyText, "200 milliseconds") {
		t.Fatalf("kbcli_search history = %q, want the earlier turns for pronoun resolution", historyText)
	}
	if len(eng.req.KBs) == 0 || eng.req.KBs[0].ID != "docs" {
		t.Fatalf("kbcli_search KB list = %+v, want the project docs KB", eng.req.KBs)
	}
	if !strings.Contains(ans.Text, "[1]") {
		t.Fatalf("answer %q must carry evidence number [1]", ans.Text)
	}
	var searched, read, readContent bool
	for _, entry := range log {
		name, _ := entry["name"].(string)
		if entry["type"] == "tool_start" && name == "kbcli_search" {
			searched = true
		}
		if entry["type"] == "tool_start" && name == "sentia_read_file" {
			read = true
		}
		if entry["type"] == "tool_end" && name == "sentia_read_file" {
			content, _ := entry["content"].(string)
			readContent = strings.Contains(content, "200 milliseconds")
		}
	}
	if !searched || !read || !readContent {
		t.Fatalf("event log = %+v, want kbcli_search then a successful evidence read", log)
	}
	if len(evidenceSeen) != 1 || evidenceSeen[0]["kb"] != "docs" || evidenceSeen[0]["path"] != evidence ||
		evidenceSeen[0]["lines"] != "1-2" {
		t.Fatalf("evidence payload = %+v, want a clickable docs citation with path and lines", evidenceSeen)
	}

	// A2: the next turn in the same session still reaches the existing workflow
	// tools after the kbcli evidence turn.
	ans2, log2, err := turn.RunAgentTurn(context.Background(), u, sess.ID, "起草一个工作流", "req-a2", nil)
	if err != nil {
		t.Fatal(err)
	}
	if ans2.Confirmation != nil {
		t.Fatal("a workflow preview turn must not surface a confirmation")
	}
	var planned bool
	for _, entry := range log2 {
		if entry["type"] == "tool_end" && entry["name"] == "sentia_plan_workflow_run" {
			content, _ := entry["content"].(string)
			if !strings.Contains(content, "plan for F0001") {
				t.Fatalf("workflow tool result = %q, want the existing workflow preview", content)
			}
			planned = true
		}
	}
	if !planned {
		t.Fatalf("event log = %+v, want the workflow planning tool to run", log2)
	}
}
