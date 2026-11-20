// agent_test.go: the agent-turn integration tests — a scripted ChatModel drives the
// real CreateAgent graph with the manifest tools, asserting the HITL contract end to
// end: a RiskWrite call pauses (the tool body never runs), approve resumes and executes
// exactly once with a Via=agent audit row, reject never executes, readonly tools run
// without interruption, and an RBAC denial surfaces as an actionable result plus a
// rbac.denied audit row.
package chatbot

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/projanvil/langchain-golang/core/language"
	"github.com/projanvil/langchain-golang/core/messages"
	coretools "github.com/projanvil/langchain-golang/core/tools"
	"github.com/projanvil/langchain-golang/core/schema"
	"github.com/projanvil/langchain-golang/core/runnables"

	"sentia/internal/embed"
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

// agentFixture builds a bot with a scripted model injected (bypassing the settings
// construction), a product-group user (feature:write granted by Seed), and a project
// the write tools can target (its human key is P0001 — first project in a fresh DB).
func agentFixture(t *testing.T, m *scriptedModel) (*Bot, *store.Store, *model.User) {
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

func TestAgentWriteToolPausesThenApproveExecutesOnce(t *testing.T) {
	m := &scriptedModel{queue: []messages.Message{
		toolCallMsg("sentia_create_feature", map[string]any{"project_key": "P0001", "title": "Chat-created feature"}),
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
		t.Fatalf("write tool must pause on confirmation, got %+v", ans.Confirmation)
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

	ans2, log2, err := b.ResumeAgentTurn(context.Background(), u, 1, confirmSeen.ThreadID, "approve", "req-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = ans2
	st.DB().Model(&model.Feature{}).Where("title = ?", "Chat-created feature").Count(&n)
	if n != 1 {
		t.Fatalf("approved feature must exist exactly once, found %d", n)
	}
	if int(m.calls.Load()) != 2 {
		t.Fatalf("model must be called exactly twice (tool call + wrap-up), got %d", m.calls.Load())
	}
	// the write carries the on-behalf-of audit shape
	var audits []model.AuditLog
	st.DB().Where("action = ? AND via = ?", "agent.feature.create", "agent").Find(&audits)
	if len(audits) != 1 {
		t.Fatalf("expected exactly one via=agent audit row, got %d", len(audits))
	}
	if len(log) == 0 || len(log2) == 0 {
		t.Fatal("both turns must persist event logs")
	}
}

func TestAgentWriteToolRejectNeverExecutes(t *testing.T) {
	m := &scriptedModel{queue: []messages.Message{
		toolCallMsg("sentia_create_feature", map[string]any{"project_key": "P0001", "title": "Rejected feature"}),
		messages.AI("cancelled"),
	}}
	b, st, u := agentFixture(t, m)

	ans, _, err := b.RunAgentTurn(context.Background(), u, 1, "create a feature", "req-2", nil)
	if err != nil || ans.Confirmation == nil {
		t.Fatalf("expected pause, ans=%+v err=%v", ans, err)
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
		t.Fatal("readonly tools must never pause")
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
		toolCallMsg("sentia_create_feature", map[string]any{"project_key": "P0001", "title": "Should not create"}),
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
		t.Fatal("denied call must not pause for confirmation — it never reaches the gate")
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

func TestAgentSaverSharedAcrossTurns(t *testing.T) {
	b, _ := botFixture(t)
	if b.saver == nil {
		t.Fatal("bot must carry one shared MemorySaver for cross-request resume")
	}
}
