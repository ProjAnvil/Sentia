// agent.go: the tool-calling chat agent (agent-tools spec 2026-11-21). When the LLM is
// configured, the turn runs on langchain-golang's CreateReactAgent instead of the plain
// streaming path: manifest tools (internal/agenttools) act on the user's behalf under
// the RBAC of their session, the HITL interrupt middleware pauses RiskWrite calls for
// approve/reject (the ConfirmCard in the UI), and one MemorySaver instance carries the
// paused thread across the two HTTP requests (ask → confirm). The plain path stays the
// degradation: no LLM or no model construction → StreamAsk behavior is unchanged.
//
// Driving uses InvokeWithStateOptions + Resume (NOT Agent.StreamEvents): the streaming
// entry point takes no graph.Options, so it cannot pair with the checkpointer the
// interrupt semantics require. Text granularity is therefore one delta per model call —
// emitted from the AfterModel hook while the (synchronous) invoke runs; tool events
// fire live from the tool wrapper.
package chatbot

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/projanvil/langchain-golang/core/language"
	"github.com/projanvil/langchain-golang/core/messages"
	coretools "github.com/projanvil/langchain-golang/core/tools"
	"github.com/projanvil/langchain-golang/langchain/agents"
	"github.com/projanvil/langchain-golang/langchain/agents/middleware"
	graphpkg "github.com/projanvil/langchain-golang/langgraph/graph"
	"github.com/projanvil/langchain-golang/langgraph/types"

	"sentia/internal/agenttools"
	"sentia/internal/model"
	"sentia/internal/perception"
	"sentia/internal/store"
)

// agentRecursionLimit bounds one agent turn (write budget 10 + read look-arounds).
const agentRecursionLimit = 24

// AgentEvents is the SSE emission surface of one agent turn. All callbacks are
// invoked synchronously during the run; nil fields are skipped.
type AgentEvents struct {
	OnDelta     func(text string)
	OnToolStart func(name string, args map[string]any)
	OnToolEnd   func(name string, res map[string]any, denied bool)
	// OnConfirm fires when the run paused on the HITL interrupt: the UI shows the
	// ConfirmCard; the user's decision resumes via ResumeAgentTurn.
	OnConfirm func(payload ConfirmPayload)
}

// ConfirmPayload is the decoded HITLRequest plus the thread the run paused on.
type ConfirmPayload struct {
	ThreadID string          `json:"thread_id"`
	Actions  []ConfirmAction `json:"actions"`
}

// ConfirmAction is one pending tool call awaiting a human decision.
type ConfirmAction struct {
	Name    string         `json:"name"`
	Args    map[string]any `json:"args"`
	Summary string         `json:"summary"`
}

// eventsRecorder adapts AgentEvents to the agenttools.Events interface and accumulates
// the persisted event log (ChatMessage.Events) of the turn.
type eventsRecorder struct {
	ev  *AgentEvents
	log []map[string]any
}

func (r *eventsRecorder) ToolStart(name string, args map[string]any) {
	r.log = append(r.log, map[string]any{"type": "tool_start", "name": name, "args": args})
	if r.ev != nil && r.ev.OnToolStart != nil {
		r.ev.OnToolStart(name, args)
	}
}

func (r *eventsRecorder) ToolEnd(name string, res agenttools.Result, denied bool) {
	entry := map[string]any{"type": "tool_end", "name": name, "denied": denied, "content": res.Content}
	if res.Card != nil {
		entry["card"] = res.Card
	}
	r.log = append(r.log, entry)
	if r.ev != nil && r.ev.OnToolEnd != nil {
		payload := map[string]any{"content": res.Content, "denied": denied}
		if res.Card != nil {
			payload["card"] = res.Card
		}
		r.ev.OnToolEnd(name, payload, denied)
	}
}

// newAgentModel builds the function-calling ChatModel from sys_core_settings by
// reusing the perception package's canonical constructor (llm.base / llm.model /
// llm.key) — one settings page drives every agent surface.
func newAgentModel(st *store.Store) (language.ChatModel, error) {
	return perception.NewChatModel(st)
}

// resolveModel prefers the test-injected factory over the settings construction.
func (b *Bot) resolveModel() (language.ChatModel, error) {
	if b.NewModel != nil {
		return b.NewModel()
	}
	return newAgentModel(b.St)
}

// agentRunner assembles everything one turn needs.
type agentRunner struct {
	agent *agents.Agent
	deps  *agenttools.Deps
	rec   *eventsRecorder
	ev    *AgentEvents
}

func (b *Bot) buildRunner(ev *AgentEvents, u *model.User, sessionID int64, requestID string) (*agentRunner, error) {
	chatModel, err := b.resolveModel()
	if err != nil {
		return nil, err
	}
	writes := agenttools.WriteBudget
	deps := &agenttools.Deps{
		St: b.St, User: u, Graph: b.G, SessionID: sessionID, RequestID: requestID,
		KickRun: b.KickRun, WritesLeft: &writes,
	}
	rec := &eventsRecorder{ev: ev}
	entries := agenttools.Registry()
	toolList := agenttools.BuildTools(entries, deps, rec)
	toolList = append(toolList, b.legacyRetrievalTools(u)...)

	// The interrupt pauses a write ONLY when the acting user could actually perform
	// it: a pre-check of the entry's RBAC action (When). A user without the
	// permission never sees a confirmation card — the tool runs and returns the
	// actionable PERMISSION_DENIED guidance instead (denial before consent, so the
	// card is never a bait).
	byName := map[string]agenttools.Entry{}
	for _, e := range entries {
		byName[e.Name] = e
	}
	interruptOn := map[string]middleware.InterruptConfig{}
	for name, cfg := range agenttools.HITLConfig(entries) {
		cfg := cfg
		entry := byName[name]
		interruptOn[name] = middleware.InterruptConfig{
			AllowedDecisions: toDecisionTypes(cfg.AllowedDecisions),
			Description:      cfg.Description,
			When: func(req middleware.ToolCallRequest) bool {
				return agenttools.AuthorizeFor(deps, entry, req.ToolCall.Args)
			},
		}
	}

	agent, err := agents.CreateAgent(chatModel, toolList,
		agents.WithAgentSystemPrompt(b.agentSystemPrompt(u)),
		agents.WithAgentCheckpointer(b.saver),
		agents.WithAgentRecursionLimit(agentRecursionLimit),
		agents.WithAgentMiddleware(middleware.NewInterruptHumanInTheLoopMiddleware(interruptOn)),
		agents.WithAgentMiddleware(afterModelTap{ev: ev}),
	)
	if err != nil {
		return nil, err
	}
	return &agentRunner{agent: agent, deps: deps, rec: rec, ev: ev}, nil
}

func toDecisionTypes(in []string) []middleware.DecisionType {
	out := make([]middleware.DecisionType, 0, len(in))
	for _, s := range in {
		out = append(out, middleware.DecisionType(s))
	}
	return out
}

// afterModelTap emits the assembled text of each model call as one delta chunk
// (AfterModelHook shape; the run itself is synchronous).
type afterModelTap struct{ ev *AgentEvents }

func (t afterModelTap) AfterModel(ctx context.Context, state map[string]any) (map[string]any, error) {
	if t.ev == nil || t.ev.OnDelta == nil {
		return nil, nil
	}
	msgs, _ := state["messages"].([]messages.Message)
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == messages.RoleAI {
			if text := aiText(msgs[i]); text != "" {
				t.ev.OnDelta(text)
			}
			break
		}
	}
	return nil, nil
}

func aiText(m messages.Message) string {
	if m.Content != "" {
		return m.Content
	}
	var sb strings.Builder
	for _, b := range m.ContentBlocks {
		if t, ok := b.(messages.TextBlock); ok {
			sb.WriteString(t.Text)
		}
	}
	return sb.String()
}

// agentSystemPrompt: the group persona + tool conduct rules + retrieval context.
func (b *Bot) agentSystemPrompt(u *model.User) string {
	var sb strings.Builder
	sb.WriteString(groupPrompt(u.ActiveGroup))
	sb.WriteString(`
You can call tools to read and operate the platform on the user's behalf.
Rules:
- Read tools run freely; use them instead of guessing ids (entities carry keys like F0007 / DF0012).
- Write tools pause for the user's confirmation automatically — before calling one, state plainly what you are about to create and why, then call the tool. Never claim a write is done before its tool result says so.
- If a tool returns PERMISSION_DENIED, do not retry it: call sentia_guide_approval, tell the user who holds the permission (name + role), and suggest contacting them.
- Answer in the user's language; keep the [n] citation marks when you use the provided material context.
`)
	return sb.String()
}

// RunAgentTurn executes one full agent turn. Returns the Answer (with Confirmation set
// when the run paused) and the persisted-event log for ChatMessage.Events.
func (b *Bot) RunAgentTurn(ctx context.Context, u *model.User, sessionID int64, question, requestID string, ev *AgentEvents) (*Answer, []map[string]any, error) {
	r, err := b.buildRunner(ev, u, sessionID, requestID)
	if err != nil {
		return nil, nil, err
	}
	thread := fmt.Sprintf("chat-%d-%d", sessionID, time.Now().UnixNano())
	prompt := b.agentUserPrompt(ctx, u, sessionID, question)
	values, interrupts, err := r.agent.InvokeWithStateOptions(ctx,
		[]messages.Message{messages.Human(prompt)}, graphpkg.Options{ThreadID: thread})
	if err != nil {
		return nil, nil, err
	}
	ans := &Answer{Degraded: false, Intent: "agent"}
	if len(interrupts) > 0 {
		payload := decodeConfirm(thread, interrupts)
		ans.Confirmation = &payload
		r.rec.log = append(r.rec.log, map[string]any{"type": "confirmation_request", "confirmation": payload})
		if ev != nil && ev.OnConfirm != nil {
			ev.OnConfirm(payload)
		}
		ans.Text = lastAIText(values)
		return ans, r.rec.log, nil
	}
	ans.Text = lastAIText(values)
	return ans, r.rec.log, nil
}

// ResumeAgentTurn continues a paused thread with the user's decision ("approve"|"reject").
// The turn's events append to the SAME logical assistant message in the caller.
func (b *Bot) ResumeAgentTurn(ctx context.Context, u *model.User, sessionID int64, thread, decision, requestID string, ev *AgentEvents) (*Answer, []map[string]any, error) {
	r, err := b.buildRunner(ev, u, sessionID, requestID)
	if err != nil {
		return nil, nil, err
	}
	dt := middleware.DecisionType(decision)
	if dt != middleware.DecisionApprove && dt != middleware.DecisionReject {
		return nil, nil, fmt.Errorf("decision must be approve or reject")
	}
	r.rec.log = append(r.rec.log, map[string]any{"type": "confirmation_decided", "thread_id": thread, "decision": decision})
	values, interrupts, err := r.agent.Resume(ctx, graphpkg.Options{
		ThreadID: thread,
		Resume:   middleware.HITLResponse{Decisions: []middleware.Decision{{Type: dt}}},
	})
	if err != nil {
		return nil, nil, err
	}
	ans := &Answer{Degraded: false, Intent: "agent"}
	if len(interrupts) > 0 {
		payload := decodeConfirm(thread, interrupts)
		ans.Confirmation = &payload
		r.rec.log = append(r.rec.log, map[string]any{"type": "confirmation_request", "confirmation": payload})
		if ev != nil && ev.OnConfirm != nil {
			ev.OnConfirm(payload)
		}
	}
	ans.Text = lastAIText(values)
	return ans, r.rec.log, nil
}

// agentUserPrompt carries the retrieval context + memory + the question (one message).
func (b *Bot) agentUserPrompt(ctx context.Context, u *model.User, sessionID int64, question string) string {
	citations, _, err := b.prepare(u, question, sessionID)
	if err == nil && len(citations) > 0 {
		memory, _ := b.memorySummary(sessionID)
		return fmt.Sprintf("会话摘要：%s\n\n相关物料：\n%s\n\n用户问题：%s", memory, b.buildContext(citations, memory), question)
	}
	return question
}

func decodeConfirm(thread string, interrupts []types.Interrupt) ConfirmPayload {
	payload := ConfirmPayload{ThreadID: thread}
	for _, intr := range interrupts {
		req, err := middleware.HITLRequestFromInterrupt(intr)
		if err != nil {
			continue
		}
		for _, a := range req.ActionRequests {
			payload.Actions = append(payload.Actions, ConfirmAction{
				Name: a.Name, Args: a.Args,
				Summary: strings.TrimSpace(strings.TrimPrefix(a.Description, "Tool execution requires approval")),
			})
		}
	}
	return payload
}

func lastAIText(values map[string]any) string {
	msgs, _ := values["messages"].([]messages.Message)
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == messages.RoleAI {
			return aiText(msgs[i])
		}
	}
	return ""
}

// AgentModelReady reports whether a function-calling ChatModel can be built from the
// current settings (the handler picks the agent vs plain path on this).
func (b *Bot) AgentModelReady() bool {
	_, err := newAgentModel(b.St)
	return err == nil
}

// PrepareMeta exposes the retrieval prep for the handler's citations event.
func (b *Bot) PrepareMeta(u *model.User, question string, sessionID int64) ([]model.Citation, []string, error) {
	return b.prepare(u, question, sessionID)
}

// MemorySummaryText exposes the session summary read for the handler.
func (b *Bot) MemorySummaryText(sessionID int64) (string, error) {
	return b.memorySummary(sessionID)
}

// AppendMessage / AppendMessageEvents expose persistence for the handler.
func (b *Bot) AppendMessage(sessionID int64, role, content string) error {
	return b.appendMessage(sessionID, role, content)
}

func (b *Bot) AppendMessageEvents(sessionID int64, role, content, events string) error {
	return b.appendMessageEvents(sessionID, role, content, events)
}

// legacyRetrievalTools ports the two chat-local retrieval tools (material_lookup,
// impact_analysis) onto the agent's tool interface. They stay chat-local (group-filtered
// retrieval is not a platform operation; /mcp exposes its own KB reads) instead of
// entering the agenttools manifest.
func (b *Bot) legacyRetrievalTools(u *model.User) []coretools.Tool {
	old := b.agentTools(u)
	out := make([]coretools.Tool, 0, len(old))
	for _, t := range old {
		t := t
		tool, err := coretools.NewFunc(t.Name, t.Description, t.Parameters, func(ctx context.Context, args map[string]any) (coretools.Result, error) {
			raw, err := json.Marshal(args)
			if err != nil {
				return coretools.Result{Content: "argument encoding failed"}, nil
			}
			content, err := t.Run(ctx, string(raw))
			if err != nil {
				content = "tool failed: " + err.Error()
			}
			return coretools.Result{Content: content}, nil
		})
		if err != nil {
			continue
		}
		out = append(out, tool)
	}
	return out
}
