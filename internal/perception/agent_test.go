// agent_test.go: offline full-flow tests for the Task 9 perception agent — a scriptedModel test double (after the
// langchain-golang examples/mcp-tools pattern); MCP tools connect through partners/mcp InProcess
// to the same *mcpserver.MCPServer instance embedded in the server (one instance, two faces: the write tools and the
// HTTP /mcp surface share handlers). External test package (perception_test) to bypass
// the server → perception wiring dependency cycle.
package perception_test

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/projanvil/langchain-golang/core/language"
	"github.com/projanvil/langchain-golang/core/messages"
	"github.com/projanvil/langchain-golang/core/runnables"
	"github.com/projanvil/langchain-golang/core/schema"
	coretools "github.com/projanvil/langchain-golang/core/tools"

	"sentia/internal/model"
	"sentia/internal/perception"
	"sentia/internal/server"
	"sentia/internal/store"
)

// scriptedModel: an offline ChatModel test double; BindTools returns itself (ToolCalling capability
// declared as true). Responses pop from the sequence one at a time; exhaustion is an error.
type scriptedModel struct {
	mu        sync.Mutex
	responses []messages.Message
	idx       int
}

func (m *scriptedModel) Invoke(_ context.Context, _ []messages.Message, _ ...runnables.Option) (messages.Message, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.idx >= len(m.responses) {
		return messages.Message{}, errors.New("scriptedModel: no more responses")
	}
	resp := m.responses[m.idx]
	m.idx++
	return resp, nil
}

func (m *scriptedModel) Batch(ctx context.Context, inputs [][]messages.Message, opts ...runnables.Option) ([]messages.Message, error) {
	out := make([]messages.Message, len(inputs))
	for i, in := range inputs {
		var err error
		out[i], err = m.Invoke(ctx, in, opts...)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (m *scriptedModel) Stream(ctx context.Context, input []messages.Message, opts ...runnables.Option) (runnables.Stream[messages.Message], error) {
	resp, err := m.Invoke(ctx, input, opts...)
	if err != nil {
		return nil, err
	}
	return runnables.NewSliceStream([]messages.Message{resp}), nil
}

func (m *scriptedModel) InputSchema() schema.Schema { return schema.Object(map[string]schema.Schema{}) }
func (m *scriptedModel) OutputSchema() schema.Schema {
	return schema.Object(map[string]schema.Schema{})
}
func (m *scriptedModel) BindTools(_ []coretools.Tool) (language.ChatModel, error) {
	return m, nil
}

func (m *scriptedModel) Capabilities() language.ChatModelCapabilities {
	return language.ChatModelCapabilities{ToolCalling: true}
}

// scriptToolCall constructs a "model requests a tool call" response turn.
func scriptToolCall(id, name string, args map[string]any) messages.Message {
	return messages.Message{
		Role:      messages.RoleAI,
		ToolCalls: []messages.ToolCall{{ID: id, Name: name, Args: args}},
	}
}

// openPerceptionStore builds a temp DB (OpenPlain; vec0 unusable in the test binary).
func openPerceptionStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.OpenPlain(t.TempDir()+"/perception.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// newDeps assembles Deps: the MCP server takes server.Server's embedded instance (the same object as the HTTP /mcp
// surface), the model injects the scriptedModel, and Principal injects the system principal (in-process
// write-side entity:write decision, spec §5.1 — same wiring as server.Run).
func newDeps(t *testing.T, st *store.Store, m language.ChatModel) perception.Deps {
	t.Helper()
	srv := &server.Server{St: st, DataDir: t.TempDir()}
	return perception.Deps{
		St:        st,
		MCPServer: srv.MCPServer(),
		Principal: store.SystemPrincipal(),
		NewModel: func() (language.ChatModel, error) {
			return m, nil
		},
	}
}

// perceptionRepo creates a project + repo (the write-side tool validates repo existence and the project overlay, so real rows are required).
func perceptionRepo(t *testing.T, st *store.Store) int64 {
	t.Helper()
	p := &model.Project{Name: "perception-proj"}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	r := &model.Repo{ProjectID: p.ID, Name: "perception-svc", URL: t.TempDir()}
	if err := st.CreateRepo(r, ""); err != nil {
		t.Fatal(err)
	}
	return r.ID
}

// countAuditEvents counts audit events with entity_type=perception + the given action.
func countAuditEvents(t *testing.T, st *store.Store, taskID int64, action string) int {
	t.Helper()
	logs, err := st.ListAudit(store.AuditFilter{EntityType: "perception", EntityID: taskID})
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, l := range logs {
		if l.Action == action {
			n++
		}
	}
	return n
}

// TestRunPerceptionDraftAndEvents full flow: script [list_files] → [read_file] →
// [design_upsert_draft] → [finish]. Asserts the draft is persisted (status=draft source=ai),
// 3 tool-call events + ≥3 model-call events + 1 done event, and the write tool leaving an
// mcp.tool audit through the same MCP instance. Deps injects the system principal (same wiring as server.Run) — the write
// tool's entity:write decision passes through the InProcess ctx.
func TestRunPerceptionDraftAndEvents(t *testing.T) {
	st := openPerceptionStore(t)
	repoID := perceptionRepo(t, st)
	m := &scriptedModel{responses: []messages.Message{
		scriptToolCall("c1", "sentia_sentia_repo_list_files", map[string]any{"repo_id": repoID}),
		scriptToolCall("c2", "sentia_sentia_repo_read_file", map[string]any{"repo_id": repoID, "path": "main.go"}),
		scriptToolCall("c3", "sentia_sentia_design_upsert_draft", map[string]any{
			"kind":        "enum",
			"repo_id":     repoID,
			"code":        "OrderStatus",
			"name":        "订单状态",
			"description": "订单状态枚举",
			"values_json": `[{"value":0,"label":"待支付"},{"value":1,"label":"已支付"}]`,
		}),
		messages.AI("感知完成：产出 1 个枚举设计草稿（OrderStatus）。"),
	}}
	task := &model.PerceptionTask{ID: 7, RepoID: repoID, Kinds: "enum"}

	if _, err := perception.RunPerception(context.Background(), task, newDeps(t, st, m)); err != nil {
		t.Fatalf("RunPerception: %v", err)
	}

	// Draft persisted: status=draft, source=ai, content from the tool parameters.
	list, err := st.ListDesigns(store.DesignKindEnum, repoID)
	if err != nil {
		t.Fatal(err)
	}
	rows := list.([]model.EnumDesign)
	if len(rows) != 1 {
		t.Fatalf("should create 1 enum draft, got %d", len(rows))
	}
	r := rows[0]
	if r.Status != "draft" || r.Source != "ai" {
		t.Fatalf("draft should be status=draft source=ai, got %q/%q", r.Status, r.Source)
	}
	if r.Code != "OrderStatus" || r.Name != "订单状态" || !strings.Contains(r.ValuesJSON, "待支付") {
		t.Fatalf("draft content mismatch: %+v", r)
	}

	// Event table (entity_type=perception): 3 tool calls, ≥3 model calls, 1 finalization.
	if n := countAuditEvents(t, st, 7, "perception.tool_call"); n != 3 {
		t.Errorf("tool call events should be 3, got %d", n)
	}
	if n := countAuditEvents(t, st, 7, "perception.model_call"); n < 3 {
		t.Errorf("model call events should be >= 3, got %d", n)
	}
	if n := countAuditEvents(t, st, 7, "perception.done"); n != 1 {
		t.Errorf("done event should be 1, got %d", n)
	}

	// One MCP instance, two faces: write-tool calls also leave an mcp.tool audit (same path as the HTTP surface).
	mcpLogs, err := st.ListAudit(store.AuditFilter{EntityType: "repo", EntityID: repoID})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, l := range mcpLogs {
		if l.Action == "mcp.tool" && strings.Contains(l.Detail, "sentia_design_upsert_draft") {
			found = true
		}
	}
	if !found {
		t.Errorf("write tools should leave an mcp.tool audit through the MCP instance: %+v", mcpLogs)
	}
}

// TestRunPerceptionWriteRequiresPrincipal fail-closed: when Deps does not inject a Principal
// (= no explicitly authorized principal) the write tool is denied (tool-level error; the task itself does not fail — the model receives
// the error result and continues finalizing), and no draft is persisted.
func TestRunPerceptionWriteRequiresPrincipal(t *testing.T) {
	st := openPerceptionStore(t)
	repoID := perceptionRepo(t, st)
	m := &scriptedModel{responses: []messages.Message{
		scriptToolCall("c1", "sentia_sentia_design_upsert_draft", map[string]any{
			"kind":    "enum",
			"repo_id": repoID,
			"code":    "NoPrincipal",
			"name":    "无主体枚举",
		}),
		messages.AI("写工具被拒，感知结束。"),
	}}
	task := &model.PerceptionTask{ID: 11, RepoID: repoID, Kinds: "enum"}

	deps := newDeps(t, st, m)
	deps.Principal = nil
	if _, err := perception.RunPerception(context.Background(), task, deps); err != nil {
		t.Fatalf("without a body, the task should not fail (tool rejection is not task failure): %v", err)
	}
	if list, err := st.ListDesigns(store.DesignKindEnum, repoID); err == nil && len(list.([]model.EnumDesign)) != 0 {
		t.Fatalf("without a body, no draft should be created: %+v", list)
	}
}

// TestRunPerceptionRecursionLimit a never-converging script: errors out within the recursion limit,
// no crash, no half-done state (no draft persisted).
func TestRunPerceptionRecursionLimit(t *testing.T) {
	st := openPerceptionStore(t)
	loop := make([]messages.Message, 0, 10)
	for i := range 10 {
		loop = append(loop, scriptToolCall("c"+strconv.Itoa(i), "sentia_sentia_repo_list_files", map[string]any{"repo_id": 42}))
	}
	deps := newDeps(t, st, &scriptedModel{responses: loop})
	deps.RecursionLimit = 4
	task := &model.PerceptionTask{ID: 8, RepoID: 42, Kinds: "enum"}

	_, err := perception.RunPerception(context.Background(), task, deps)
	if err == nil {
		t.Fatal("an over-limit sequence should fail, got nil")
	}
	if list, err := st.ListDesigns(store.DesignKindEnum, 42); err == nil && len(list.([]model.EnumDesign)) != 0 {
		t.Errorf("an over-limit failure should not create a draft: %+v", list)
	}
}

// TestRunPerceptionModelUnavailable LLM not configured/construction failed: errors immediately within the task
// (no degradation). Coded assertions (spec §6.3): the model construction error is wrapped and passed through via
// RunPerception %w — errors.Is verifies the wrapping chain, replacing err.Error() text assertions.
func TestRunPerceptionModelUnavailable(t *testing.T) {
	st := openPerceptionStore(t)
	srv := &server.Server{St: st, DataDir: t.TempDir()}
	modelErr := errors.New("llm model unavailable")
	deps := perception.Deps{
		St:        st,
		MCPServer: srv.MCPServer(),
		NewModel: func() (language.ChatModel, error) {
			return nil, modelErr
		},
	}
	_, err := perception.RunPerception(context.Background(), &model.PerceptionTask{ID: 9, RepoID: 42, Kinds: "enum"}, deps)
	if err == nil || !errors.Is(err, modelErr) {
		t.Fatalf("an unavailable model should fail (wrap the model construction error), got %v", err)
	}
}
