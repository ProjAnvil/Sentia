// middleware.go: the Task 9 event-recording middleware — implements the agents
// AfterModelHook / WrapToolCallHook (collected duck-typed via WithAgentMiddleware),
// writing every model call and tool call to the audit event table (entity_type=perception,
// action=perception.model_call / perception.tool_call / perception.done,
// detail carries a payload digest). Call counts feed the closing summary (RunPerception writes the done event).
// Task 11 adds the draft-id sink: design_upsert_draft tool RESULTS (ToolMessages) are parsed back
// into {kind,id} and aggregated, feeding the "drafts" field of RunPerception's summary.
package perception

import (
	"context"
	"encoding/json"
	"fmt"
	"sentia/internal/textutil"
	"strings"
	"sync"

	"github.com/projanvil/langchain-golang/core/messages"
	"github.com/projanvil/langchain-golang/langchain/agents/middleware"

	"sentia/internal/store"
)

// Event action constants (written to audit_logs.action, keyed by kind).
const (
	EventModelCall = "perception.model_call"
	EventToolCall  = "perception.tool_call"
	EventDone      = "perception.done"
)

// Draft-sink tool matchers. Tools are reached through namespace prefixes (partners/mcp gives the
// in-process agent the sentia_sentia_ double prefix; the HTTP /mcp surface exposes the
// single-prefixed name), so matching is suffix-contains. Both draft-producing tools carry the
// same {kind, id} payload. Near-miss names (design_list_drafts, repo_read_file, ...) must not match.
const (
	designUpsertToolSuffix        = "design_upsert_draft"
	designCreateVersionToolSuffix = "design_create_version"
)

func isDesignDraftTool(name string) bool {
	return strings.Contains(name, designUpsertToolSuffix) ||
		strings.Contains(name, designCreateVersionToolSuffix)
}

// eventRecorder: the event middleware (AfterModel + WrapToolCall hooks) plus the draft-id sink.
type eventRecorder struct {
	st     *store.Store
	taskID int64
	// onEvent mirrors the audit events to the governed run's event stream. Nil
	// when RunPerception is called without an execgov supervisor (unit tests).
	onEvent func(channel, message string, data map[string]any)

	mu         sync.Mutex
	modelCalls int
	toolCalls  int
	drafts     map[string][]int64 // draft ids attributed by design_upsert_draft results, keyed by kind
}

func newEventRecorder(st *store.Store, taskID int64) *eventRecorder {
	return &eventRecorder{st: st, taskID: taskID, drafts: map[string][]int64{}}
}

// emit fans one perception event out to the governed run (progress heartbeat +
// event stream). Kept as a no-op when the caller did not wire a supervisor.
func (r *eventRecorder) emit(channel, message string, data map[string]any) {
	if r.onEvent != nil {
		r.onEvent(channel, message, data)
	}
}

// AfterModel records one event per model call: tool_calls count of the last AI message plus a content digest.
func (r *eventRecorder) AfterModel(_ context.Context, state map[string]any) (map[string]any, error) {
	r.mu.Lock()
	r.modelCalls++
	turn := r.modelCalls
	r.mu.Unlock()
	detail := fmt.Sprintf("turn=%d", turn)
	if msgs, ok := state["messages"].([]messages.Message); ok && len(msgs) > 0 {
		last := msgs[len(msgs)-1]
		detail = fmt.Sprintf("turn=%d tool_calls=%d content=%q",
			turn, len(last.ToolCalls), textutil.Truncate(messages.Text(last), 120))
	}
	r.st.Audit(0, "perception", EventModelCall, "perception", r.taskID, detail)
	r.emit("model", detail, map[string]any{"turn": turn})
	return nil, nil
}

// WrapToolCall records one event before each tool call (tool name + argument digest), then runs the
// handler and — for design_upsert_draft — sinks {kind,id} out of the returned ToolMessage (the
// tool result JSON carries {action, kind, id}). Handler errors propagate and sink nothing.
func (r *eventRecorder) WrapToolCall(ctx context.Context, request middleware.ToolCallRequest, handler middleware.ToolHandler) (messages.Message, error) {
	args, _ := json.Marshal(request.ToolCall.Args)
	r.st.Audit(0, "perception", EventToolCall, "perception", r.taskID,
		fmt.Sprintf("tool=%s args=%s", request.ToolCall.Name, textutil.Truncate(string(args), 200)))
	r.emit("tool", "tool="+request.ToolCall.Name,
		map[string]any{"tool": request.ToolCall.Name, "args": textutil.Truncate(string(args), 200)})
	r.mu.Lock()
	r.toolCalls++
	r.mu.Unlock()
	msg, err := handler(ctx, request)
	if err != nil {
		return msg, err
	}
	r.collectDraft(request.ToolCall.Name, msg)
	return msg, nil
}

// collectDraft attributes one design draft id from a design_upsert_draft ToolMessage. Strict
// attribution: only well-formed {kind, id>0} JSON payloads count — id=0 means
// nothing was written, plain-text payloads (error results) are ignored, as are
// non-tool messages and other tools' results.
func (r *eventRecorder) collectDraft(toolName string, msg messages.Message) {
	if !isDesignDraftTool(toolName) || msg.Role != messages.RoleTool {
		return
	}
	var out struct {
		Kind string `json:"kind"`
		ID   int64  `json:"id"`
	}
	if err := json.Unmarshal([]byte(msg.Content), &out); err != nil || out.Kind == "" || out.ID <= 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, existing := range r.drafts[out.Kind] {
		if existing == out.ID { // created-then-replaced reuses the id: dedupe
			return
		}
	}
	r.drafts[out.Kind] = append(r.drafts[out.Kind], out.ID)
}

// snapshot returns the call counts and a copy of the attributed draft ids (for the closing
// done-event summary and RunPerception's result JSON).
func (r *eventRecorder) snapshot() (modelCalls, toolCalls int, drafts map[string][]int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	drafts = make(map[string][]int64, len(r.drafts))
	for kind, ids := range r.drafts {
		drafts[kind] = append([]int64(nil), ids...)
	}
	return r.modelCalls, r.toolCalls, drafts
}
