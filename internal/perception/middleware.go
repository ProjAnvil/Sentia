// middleware.go：Task 9 事件记录 middleware——实现 agents 的
// AfterModelHook / WrapToolCallHook（WithAgentMiddleware 鸭子类型收集），
// 把每次模型调用与工具调用写审计事件表（entity_type=perception，
// action=perception.model_call / perception.tool_call / perception.done，
// detail 载 payload 摘要）。调用计数供收尾摘要（RunPerception 写 done 事件）。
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

// 事件 action 常量（kind 维度写入 audit_logs.action）。
const (
	EventModelCall = "perception.model_call"
	EventToolCall  = "perception.tool_call"
	EventDone      = "perception.done"
)

// eventRecorder 事件 middleware（AfterModel + WrapToolCall 双钩子）。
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

// AfterModel 每次模型调用后记一条事件：末条 AI 消息的 tool_calls 数与内容摘要。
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

// WrapToolCall 每次工具调用前记一条事件（工具名 + 参数摘要），透传 handler。
func (r *eventRecorder) WrapToolCall(ctx context.Context, request middleware.ToolCallRequest, handler middleware.ToolHandler) (messages.Message, error) {
	args, _ := json.Marshal(request.ToolCall.Args)
	r.st.Audit(0, "perception", EventToolCall, "perception", r.taskID,
		fmt.Sprintf("tool=%s args=%s", request.ToolCall.Name, truncateRunes(string(args), 200)))
	r.mu.Lock()
	r.toolCalls++
	r.mu.Unlock()
	return handler(ctx, request)
}

// snapshot 返回调用计数（收尾 done 事件摘要用）。
func (r *eventRecorder) snapshot() (modelCalls, toolCalls int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.modelCalls, r.toolCalls
}

// truncateRunes 按 rune 截断（中文安全）。
func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
