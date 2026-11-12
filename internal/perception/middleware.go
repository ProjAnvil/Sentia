// middleware.go: the Task 9 event-recording middleware — implements the agents
// AfterModelHook / WrapToolCallHook (collected duck-typed via WithAgentMiddleware),
// writing every model call and tool call to the audit event table (entity_type=perception,
// action=perception.model_call / perception.tool_call / perception.done,
// detail carries a payload digest). Call counts feed the closing summary (RunPerception writes the done event).
package perception

import (
	"context"
	"encoding/json"
	"fmt"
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

// eventRecorder: the event middleware (AfterModel + WrapToolCall hooks).
type eventRecorder struct {
	st     *store.Store
	taskID int64

	mu         sync.Mutex
	modelCalls int
	toolCalls  int
}

func newEventRecorder(st *store.Store, taskID int64) *eventRecorder {
	return &eventRecorder{st: st, taskID: taskID}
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
			turn, len(last.ToolCalls), truncateRunes(messages.Text(last), 120))
	}
	r.st.Audit(0, "perception", EventModelCall, "perception", r.taskID, detail)
	return nil, nil
}

// WrapToolCall records one event before each tool call (tool name + argument digest), passing the handler through.
func (r *eventRecorder) WrapToolCall(ctx context.Context, request middleware.ToolCallRequest, handler middleware.ToolHandler) (messages.Message, error) {
	args, _ := json.Marshal(request.ToolCall.Args)
	r.st.Audit(0, "perception", EventToolCall, "perception", r.taskID,
		fmt.Sprintf("tool=%s args=%s", request.ToolCall.Name, truncateRunes(string(args), 200)))
	r.mu.Lock()
	r.toolCalls++
	r.mu.Unlock()
	return handler(ctx, request)
}

// snapshot returns the call counts (for the closing done-event summary).
func (r *eventRecorder) snapshot() (modelCalls, toolCalls int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.modelCalls, r.toolCalls
}

// truncateRunes truncates by rune (Chinese-safe).
func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
