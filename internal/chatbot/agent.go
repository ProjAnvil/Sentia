// agent.go: the tool-calling chat agent (agent-tools spec 2026-11-21, v2 confirmation
// flow). When the LLM is configured, the turn runs on langchain-golang's CreateAgent
// with the manifest's READONLY tools plus sentia_request_write: a write never executes
// inside the graph. The model requests it; the turn ends with a ConfirmCard; the
// user's decision arrives on the same /api/chat surface; approve executes the entry
// via agenttools.RunGuarded server-side and a follow-up turn (seeded with the request
// transcript + tool results) lets the model wrap up. No graph checkpointer, no pause
// state: pending confirmations live in ChatMessage.Events, so they survive restarts
// by construction (the v1 fork-HITL+checkpointer design hit an unsolvable resume
// interaction and was replaced wholesale — see the spec's §11 note).
//
// Driving uses Agent.StreamEvents: per-token model_delta frames go straight to
// the SSE surface, while the tool wrapper emits live tool events and the
// terminal StreamEnd state yields the final persisted answer.
package chatbot

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/ProjAnvil/kbcli/engine"
	"github.com/projanvil/langchain-golang/core/language"
	"github.com/projanvil/langchain-golang/core/messages"
	coretools "github.com/projanvil/langchain-golang/core/tools"
	"github.com/projanvil/langchain-golang/langchain/agents"
	"log/slog"

	"sentia/internal/agenttools"
	"sentia/internal/kb"
	"sentia/internal/llm"
	"sentia/internal/logx"
	"sentia/internal/model"
	"sentia/internal/perception"
)

// agentRecursionLimit bounds one agent turn (request + wrap-up; writes do not
// execute in-graph, so the write-budget headroom is unnecessary).
const agentRecursionLimit = 16

// AgentEvents is the SSE emission surface of one agent turn. All callbacks are
// invoked synchronously during the run; nil fields are skipped.
type AgentEvents struct {
	OnDelta     func(text string)
	OnToolStart func(name string, args map[string]any)
	OnToolEnd   func(name string, res map[string]any, denied bool)
	// OnConfirm fires when the turn ended with pending write requests: the UI
	// shows the ConfirmCard; the user's decision resumes via ResumeAgentTurn.
	OnConfirm func(payload ConfirmPayload)
	// OnKBStages carries the stage reports of a kbcli search (the tool_end card
	// already carries them to the SSE surface; no new event name is introduced).
	OnKBStages func(stages []map[string]any)
	// OnEvidence carries kbcli evidence through the existing citations event.
	OnEvidence func(evidence []map[string]any)
}

// ConfirmPayload is the card payload plus the confirmation id the decision
// answers. The JSON field keeps the v1 name (thread_id) so the frontend contract
// is unchanged.
type ConfirmPayload struct {
	ThreadID string          `json:"thread_id"`
	Actions  []ConfirmAction `json:"actions"`
}

// ConfirmAction is one pending write awaiting a human decision.
type ConfirmAction struct {
	Name    string         `json:"name"`
	Args    map[string]any `json:"args"`
	Summary string         `json:"summary"`
}

// pendingTurn carries the request-turn transcript so the follow-up turn can seed
// the model with full context. Process-memory only: after a restart the follow-up
// degrades to a synthetic summary message (the confirmation itself stays
// answerable from ChatMessage.Events; only the wrap-up loses verbatim context).
type pendingTurn struct {
	Question  string
	Actions   []ConfirmAction
	UserID    int64
	SessionID int64
}

// eventsRecorder adapts AgentEvents to the agenttools.Events interface and accumulates
// the persisted event log (ChatMessage.Events) of the turn.
type eventsRecorder struct {
	ev  *AgentEvents
	log []map[string]any
	// ToolNode executes parallel calls in goroutines. Protect both the log slice
	// and the start-time map; the callbacks run outside the lock.
	mu sync.Mutex
	// started tracks per-call start times for the telemetry log lines (leftover #4).
	started map[string]time.Time
}

func (r *eventsRecorder) ToolStart(name string, args map[string]any) {
	r.mu.Lock()
	if r.started == nil {
		r.started = map[string]time.Time{}
	}
	r.started[name] = time.Now()
	r.log = append(r.log, map[string]any{"type": "tool_start", "name": name, "args": args})
	r.mu.Unlock()
	if r.ev != nil && r.ev.OnToolStart != nil {
		r.ev.OnToolStart(name, args)
	}
}

func (r *eventsRecorder) ToolEnd(name string, res agenttools.Result, denied bool) {
	var startedAt time.Time
	var seen bool
	r.mu.Lock()
	if t0, ok := r.started[name]; ok {
		startedAt = t0
		seen = true
		delete(r.started, name)
	}
	entry := map[string]any{"type": "tool_end", "name": name, "denied": denied, "content": res.Content}
	if res.Card != nil {
		entry["card"] = res.Card
	}
	r.log = append(r.log, entry)
	card, hasKB := res.Card.(agenttools.KBSearchCard)
	if hasKB && card.Kind == "kb_search" {
		// Stage reports and evidence stay in the tool_end card above and are
		// also recorded as their own log entries for the history view.
		if len(card.Stages) > 0 {
			r.log = append(r.log, map[string]any{"type": "kb_stages", "tool": name, "stages": card.Stages})
		}
		if len(card.Evidence) > 0 {
			r.log = append(r.log, map[string]any{"type": "citations", "tool": name, "citations": card.Evidence})
		}
	}
	r.mu.Unlock()

	if seen {
		// Per-tool telemetry (agent-tools leftover #4): duration + denial shape in the
		// structured log; Anthropic's monitoring loop reads these to retune schemas.
		logx.Component(logx.ComponentChatbot).Info("agent.tool",
			slog.String("tool", name),
			slog.Int64("ms", time.Since(startedAt).Milliseconds()),
			slog.Bool("denied", denied))
	}
	if hasKB && card.Kind == "kb_search" && r.ev != nil {
		if len(card.Stages) > 0 && r.ev.OnKBStages != nil {
			r.ev.OnKBStages(card.Stages)
		}
		if len(card.Evidence) > 0 && r.ev.OnEvidence != nil {
			r.ev.OnEvidence(card.Evidence)
		}
	}
	if r.ev != nil && r.ev.OnToolEnd != nil {
		payload := map[string]any{"content": res.Content, "denied": denied}
		if res.Card != nil {
			payload["card"] = res.Card
		}
		r.ev.OnToolEnd(name, payload, denied)
	}
}

// agentRunner assembles everything one turn needs.
type agentRunner struct {
	agent *agents.Agent
	deps  *agenttools.Deps
	rec   *eventsRecorder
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
		KB: b.KB, ProjectID: b.turn.ProjectID, StorageRoot: b.turn.StorageRoot, SCVHome: b.turn.SCVHome, Language: b.turn.Language,
		Ledger: kb.LedgerForSession(sessionID),
	}
	rec := &eventsRecorder{ev: ev}
	toolList := agenttools.BuildTools(agenttools.Registry(), deps, rec)
	toolList = append(toolList, b.legacyRetrievalTools(u)...)

	agent, err := agents.CreateAgent(chatModel, toolList,
		agents.WithAgentSystemPrompt(b.agentSystemPrompt(u)),
		agents.WithAgentRecursionLimit(agentRecursionLimit),
	)
	if err != nil {
		return nil, err
	}
	return &agentRunner{agent: agent, deps: deps, rec: rec}, nil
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

// streamAgent drains CreateAgent's event stream: model_delta chunks are the
// real SSE payload, tool lifecycle comes from the tool wrapper (already wired
// into rec), and StreamEnd carries the final graph state used for persistence.
func streamAgent(ctx context.Context, a *agents.Agent, msgs []messages.Message, ev *AgentEvents) (map[string]any, error) {
	s, err := a.StreamEvents(ctx, msgs)
	if err != nil {
		return nil, err
	}
	defer s.Close()

	var values map[string]any
	for {
		event, ok, err := s.Next(ctx)
		if err != nil {
			return nil, err
		}
		if !ok {
			break
		}
		switch event.Type {
		case agents.StreamModelDelta:
			if event.Text != "" && ev != nil && ev.OnDelta != nil {
				ev.OnDelta(event.Text)
			}
		case agents.StreamEnd:
			if event.Err != nil {
				return values, event.Err
			}
			values = event.State
		}
	}
	if values == nil {
		return nil, fmt.Errorf("agent stream ended without a final state")
	}
	return values, nil
}

// agentSystemPrompt: the group persona + tool conduct rules.
func (b *Bot) agentSystemPrompt(u *model.User) string {
	var sb strings.Builder
	sb.WriteString(groupPrompt(u.ActiveGroup))
	sb.WriteString(`
You can call tools to read and operate the platform on the user's behalf.
Rules:
- Read tools run freely; use them instead of guessing ids (entities carry keys like F0007 / DF0012).
- Writes NEVER execute directly: call sentia_request_write with the operation name and its args. A confirmation card is shown to the user; say so and stop. After their decision you receive the result in a follow-up message and wrap up.
- Never claim a write happened before its result reaches you.
- If a tool returns PERMISSION_DENIED or REQUEST_REJECTED, do not retry: call sentia_guide_approval, tell the user who holds the permission (name + role), and suggest contacting them.
- Answer in the user's language; keep the [n] citation marks when you use the provided material context.
`)
	// kbcli owns the grounding rules; Sentia only adds how its own tools are
	// used to verify the evidence. The workflow above stays byte-identical.
	lang := engine.LangZh
	if b.turn.Language == string(engine.LangEn) {
		lang = engine.LangEn
	}
	sb.WriteString("\n\n")
	sb.WriteString(engine.GroundingPrompt(lang))
	sb.WriteString(`
Sentia evidence workflow:
- Call kbcli_search first for questions about project material; it returns one ranked evidence list with [n] numbers.
- Use sentia_read_file to open the exact evidence lines before quoting them.
- Use sentia_grep for identifiers and symbols in the allowed knowledge bases.
- [n] in your answer maps to the evidence number from kbcli_search.
- When SCV analysis evidence needs real source, inspect <DataDir>/scv/repos/<repo>/ with sentia_grep and sentia_read_file.
`)
	return sb.String()
}

// pendingStore tracks request-turns awaiting a decision (confirmation id → transcript).
var pendingStore = struct {
	sync.Mutex
	m map[string]pendingTurn
}{m: map[string]pendingTurn{}}

// RunAgentTurn executes one full agent turn. When the model requested writes, the
// Answer carries the Confirmation payload and the transcript is parked for resume.
func (b *Bot) RunAgentTurn(ctx context.Context, u *model.User, sessionID int64, question, requestID string, ev *AgentEvents) (*Answer, []map[string]any, error) {
	r, err := b.buildRunner(ev, u, sessionID, requestID)
	if err != nil {
		return nil, nil, err
	}
	prompt := b.agentUserPrompt(ctx, u, sessionID, question)
	values, err := streamAgent(ctx, r.agent, []messages.Message{messages.Human(prompt)}, ev)
	if err != nil {
		return nil, nil, err
	}
	ans := &Answer{Degraded: false, Intent: "agent"}
	ans.Text = lastAIText(values)

	// Collect the write requests the model issued (the request tool's cards).
	// Streaming tool nodes can repeat a call while events settle; one unique
	// operation must still produce exactly one pending confirmation.
	confirms := collectConfirmActions(r.rec.log)
	if len(confirms) > 0 {
		id := fmt.Sprintf("cf-%d-%d", sessionID, time.Now().UnixNano())
		payload := ConfirmPayload{ThreadID: id, Actions: confirms}
		ans.Confirmation = &payload
		r.rec.log = append(r.rec.log, map[string]any{"type": "confirmation_request", "confirmation": payload})
		if ev != nil && ev.OnConfirm != nil {
			ev.OnConfirm(payload)
		}
		pendingStore.Lock()
		pendingStore.m[id] = pendingTurn{Question: question, Actions: confirms, UserID: u.ID, SessionID: sessionID}
		pendingStore.Unlock()
	}
	return ans, r.rec.log, nil
}

// ResumeAgentTurn applies the user's decision: approve executes every requested
// write through RunGuarded (live tool events), then a follow-up turn seeded with
// the request transcript + decision results lets the model wrap up. reject skips
// execution and seeds the refusal. The follow-up's events append to the same
// logical assistant message in the caller.
func (b *Bot) ResumeAgentTurn(ctx context.Context, u *model.User, sessionID int64, confirmID, decision, requestID string, ev *AgentEvents) (*Answer, []map[string]any, error) {
	if decision != "approve" && decision != "reject" {
		return nil, nil, fmt.Errorf("decision must be approve or reject")
	}
	pendingStore.Lock()
	pending, ok := pendingStore.m[confirmID]
	if ok && pending.UserID == u.ID && pending.SessionID == sessionID {
		delete(pendingStore.m, confirmID)
	} else {
		ok = false
	}
	pendingStore.Unlock()
	if !ok {
		// Unknown id, restart, or a turn owned by another user/session: refuse
		// the decision instead of consuming someone else's pending writes.
		return nil, nil, fmt.Errorf("confirmation is not owned by this session")
	}

	log := []map[string]any{{"type": "confirmation_decided", "thread_id": confirmID, "decision": decision}}

	// Execute (approve) with live tool events through the same recorder.
	rec := &eventsRecorder{ev: ev}
	seed := []string{}
	for _, a := range pending.Actions {
		entry := registryEntry(a.Name)
		if entry == nil {
			continue
		}
		if decision == "approve" {
			writes := agenttools.WriteBudget
			deps := &agenttools.Deps{St: b.St, User: u, Graph: b.G, SessionID: sessionID,
				RequestID: requestID, KickRun: b.KickRun, WritesLeft: &writes,
				KB: b.KB, ProjectID: b.turn.ProjectID, StorageRoot: b.turn.StorageRoot, SCVHome: b.turn.SCVHome, Language: b.turn.Language,
				Ledger: kb.LedgerForSession(sessionID)}
			res, denied := agenttools.RunGuarded(ctx, *entry, deps, a.Args)
			rec.ToolStart(a.Name, a.Args)
			rec.ToolEnd(a.Name, res, denied)
			seed = append(seed, fmt.Sprintf("%s(%s) → %s", a.Name, argsOneLine(a.Args), res.Content))
			continue
		}
		seed = append(seed, fmt.Sprintf("%s(%s) → REJECTED by the user; nothing was executed. Apologize and offer alternatives.", a.Name, argsOneLine(a.Args)))
	}
	log = append(log, rec.log...)

	// Follow-up turn: seed the transcript so the model continues with full context.
	r, err := b.buildRunner(ev, u, sessionID, requestID)
	if err != nil {
		// Executions already happened and are in the log; the wrap-up degrades.
		return &Answer{Degraded: false, Intent: "agent"}, log, nil //nolint:nilerr
	}
	var seedMsgs []messages.Message
	if pending.Question != "" {
		seedMsgs = append(seedMsgs, messages.Human(pending.Question))
	}
	verdict := "approved"
	if decision == "reject" {
		verdict = "rejected"
	}
	body := fmt.Sprintf("The user %s the pending operations. Results:\n%s\n\nWrap up for the user now: report what happened (use the entity keys from the results) and suggest the next step. Do not call sentia_request_write again for these operations.",
		verdict, strings.Join(seed, "\n"))
	seedMsgs = append(seedMsgs, messages.Human(body))
	values, err := streamAgent(ctx, r.agent, seedMsgs, ev)
	if err != nil {
		// The wrap-up model call failed; the executed results must not be lost.
		return &Answer{Degraded: false, Intent: "agent"}, log, nil //nolint:nilerr
	}
	ans := &Answer{Degraded: false, Intent: "agent"}
	ans.Text = lastAIText(values)
	return ans, log, nil
}

func registryEntry(name string) *agenttools.Entry {
	for _, e := range agenttools.Registry() {
		if e.Name == name {
			return &e
		}
	}
	return nil
}

func argsOneLine(args map[string]any) string {
	bb, _ := json.Marshal(args)
	return string(bb)
}

// collectConfirmActions folds request_write cards into a unique action list.
// The same (tool, args) pair repeated in the event log must not become two
// pending operations or execute the same write twice after approval.
func collectConfirmActions(log []map[string]any) []ConfirmAction {
	out := []ConfirmAction{}
	seen := map[string]bool{}
	for _, e := range log {
		if e["type"] != "tool_end" {
			continue
		}
		card, ok := e["card"].(agenttools.ConfirmCardPayload)
		if !ok || card.Kind != "confirm" {
			continue
		}
		for _, a := range card.Actions {
			key := a.Name + "|" + argsOneLine(a.Args)
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, ConfirmAction{Name: a.Name, Args: a.Args, Summary: a.Summary})
		}
	}
	return out
}

// agentUserPrompt carries the retrieval context + memory + the question (one message).
func (b *Bot) agentUserPrompt(ctx context.Context, u *model.User, sessionID int64, question string) string {
	// Small talk must not be seeded with unrelated KB hits: the handler skips the
	// citations event for the same question, and the prompt has to agree with it.
	if !RequiresRetrieval(question) {
		return question
	}
	citations, _, err := b.prepare(u, question, sessionID)
	if err == nil && len(citations) > 0 {
		memory, _ := b.memorySummary(sessionID)
		return fmt.Sprintf("会话摘要：%s\n\n相关物料：\n%s\n\n用户问题：%s", memory, b.buildContext(citations, memory), question)
	}
	return question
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
// current provider registry (the handler picks the agent vs plain path on this).
func (b *Bot) AgentModelReady() bool {
	_, err := b.resolveModel()
	return err == nil
}

// resolveModel prefers the test-injected factory over the registry-first construction.
func (b *Bot) resolveModel() (language.ChatModel, error) {
	if b.NewModel != nil {
		return b.NewModel()
	}
	return perception.NewChatModelForFeatureWithFallback(b.St, llm.FeatureChat, b.LLM)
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
