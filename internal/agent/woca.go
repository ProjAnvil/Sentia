// woca.go implements the in-process woca engine executor for the coding
// runtime. It replaces the Claude CLI as the default while the Claude SDK
// executor stays registered as the fallback. The engine lives inside the
// sentia-agent process; the API server never assembles it.
package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/projanvil/langchain-golang/core/language"
	"github.com/projanvil/woca/engine"
	"github.com/projanvil/woca/engine/config"
	"github.com/projanvil/woca/engine/permissions"
	wocaplugins "github.com/projanvil/woca/engine/plugins"
	wocatools "github.com/projanvil/woca/engine/tools"
)

// wocaSession is the narrow surface Run needs. It keeps the executor
// testable without a real model or graph.
type wocaSession interface {
	ID() string
	Ask(ctx context.Context, prompt string, opts ...engine.TurnOption) (<-chan engine.Event, error)
	Transcript() []engine.Message
	CancelTurn()
	Close() error
}

// WocaExecutor drives one coding task through engine v0.4.0.
type WocaExecutor struct {
	// NewModel builds the host ChatModel per run. The provider registry
	// stays the single source of model credentials.
	NewModel func() (language.ChatModel, error)
	// ModelProfile labels that model for the engine's explicit-model
	// contract (v0.4.0). The strings are informational: the host owns the
	// instance. An empty profile keeps the engine's defaults and never
	// blocks a run. Never populate APIKey here.
	ModelProfile func() engine.ModelSpec
	// newSession is the assembly seam. Tests inject a fake session.
	newSession func(ctx context.Context, spec engine.AgentSpec, extra ...engine.Option) (wocaSession, error)
	// branchOf resolves the task branch for the Bash guard. Tests inject
	// a stub so no git worktree is needed.
	branchOf func(worktree string) (string, error)
	// TranscriptDir persists one transcript per pipeline so a paused/resumed
	// run can seed a fresh engine with WithTranscript. Empty disables it.
	TranscriptDir string
	// DefectSink registers the defect-report host tool when non-nil. The
	// executor omits the tool unless both a sink and a pipeline identity
	// exist, so every report is anchored to one dispatch.
	DefectSink DefectSink
	// DefectDraftSink registers the topic-level draft host tool for review
	// runs. It is never set on a coding run.
	DefectDraftSink DefectDraftSink
	// ReviewMode switches the permission posture to read-only and allows
	// only the draft tool to write to the platform. The repository stays
	// read-only; the main branch is never written.
	ReviewMode bool

	mu     sync.Mutex
	active map[int64]wocaSession
}

// ExecutorTranscriptDir is the shared location of per-pipeline executor
// transcripts. It sits outside the git worktrees so it never enters a diff.
func ExecutorTranscriptDir(dataDir string) string {
	return filepath.Join(dataDir, "agent", "transcripts")
}

// NewWocaExecutor builds a woca executor. newModel must not be nil in
// production; a nil factory makes Run fail before any work starts.
func NewWocaExecutor(newModel func() (language.ChatModel, error), transcriptDir string) *WocaExecutor {
	return &WocaExecutor{
		NewModel:      newModel,
		TranscriptDir: transcriptDir,
		newSession:    buildWocaSession,
		branchOf:      currentBranch,
		active:        make(map[int64]wocaSession),
	}
}

// Name implements Executor.
func (e *WocaExecutor) Name() string { return "woca" }

// Available implements Executor. A pure Go engine needs no CLI probe.
func (e *WocaExecutor) Available() (bool, string) { return true, "" }

// wocaEngineSession owns both the session and its engine assembly.
type wocaEngineSession struct {
	session *engine.Session
	engine  *engine.Engine
}

func (s *wocaEngineSession) ID() string { return s.session.ID() }
func (s *wocaEngineSession) Ask(ctx context.Context, prompt string, opts ...engine.TurnOption) (<-chan engine.Event, error) {
	return s.session.Ask(ctx, prompt, opts...)
}
func (s *wocaEngineSession) Transcript() []engine.Message { return s.session.Transcript() }
func (s *wocaEngineSession) CancelTurn()                  { s.session.CancelTurn() }
func (s *wocaEngineSession) Close() error {
	err := s.session.Close()
	_ = s.engine.Close()
	return err
}

// buildWocaSession assembles the engine once per run. WithoutHostImports
// keeps the runner from reading ~/.woca and ~/.claude state.
func buildWocaSession(ctx context.Context, spec engine.AgentSpec, extra ...engine.Option) (wocaSession, error) {
	opts := append(spec.Compile(),
		engine.WithStreamDeltas(),
		engine.WithoutHostImports(),
	)
	opts = append(opts, extra...)
	eng, err := engine.New(ctx, opts...)
	if err != nil {
		return nil, err
	}
	sess, err := eng.Session(ctx)
	if err != nil {
		_ = eng.Close()
		return nil, err
	}
	return &wocaEngineSession{session: sess, engine: eng}, nil
}

// wocaBashGuard reuses the Claude executor's command policy. It denies
// git pushes off the task branch and cloud-metadata fetches.
type wocaBashGuard struct{ task string }

func (g wocaBashGuard) Name() string { return "sentia-bash-guard" }

func (g wocaBashGuard) BeforeTool(_ context.Context, call engine.ToolCallInfo) engine.ToolDecision {
	if !strings.EqualFold(call.Name, "Bash") {
		return engine.AllowTool()
	}
	cmd, _ := call.Args["command"].(string)
	if strings.TrimSpace(cmd) == "" {
		return engine.AllowTool()
	}
	for _, seg := range splitCommand(cmd) {
		if reason := inspectSegment(seg, g.task); reason != "" {
			return engine.DenyTool(reason)
		}
	}
	return engine.AllowTool()
}

func (g wocaBashGuard) AfterTool(_ context.Context, _ engine.ToolCallInfo, _ engine.ToolResultInfo) engine.ToolPostDecision {
	return engine.ToolPostDecision{}
}

// wocaMCPSpecs maps materialized plugin directories onto woca MCP specs.
// Skills and hooks from those plugins still load through woca's own
// plugin root; MCP servers are explicit so no host state is imported.
func wocaMCPSpecs(plugins []MaterializedPlugin) []string {
	out := make([]string, 0)
	for _, p := range plugins {
		if p.Path == "" {
			continue
		}
		pl, err := wocaplugins.LoadPlugin(p.Path)
		if err != nil {
			continue
		}
		out = append(out, pl.MCPSpecs...)
	}
	return out
}

// wocaEventSink bridges host-emitted engine events onto the pipeline log.
type wocaEventSink struct {
	emit func(channel, text string, data map[string]any)
}

func (s wocaEventSink) Emit(typ string, data any) error {
	if s.emit == nil || typ == "" {
		return nil
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	s.emit(typ, string(raw), nil)
	return nil
}

// Run implements Executor. It streams engine events onto OnEvent and
// returns the terminal result envelope as ExecResult.
func (e *WocaExecutor) Run(in ExecInput) (ExecResult, error) {
	if in.Ctx == nil {
		in.Ctx = context.Background()
	}
	if in.Worktree == "" {
		return ExecResult{}, fmt.Errorf("ExecInput.Worktree is empty, refusing to execute")
	}
	if e.NewModel == nil {
		return ExecResult{}, fmt.Errorf("woca executor has no chat model factory")
	}
	model, err := e.NewModel()
	if err != nil {
		return ExecResult{}, fmt.Errorf("woca model assembly failed: %w", err)
	}
	modelSpec := engine.ModelSpec{Model: model}
	if e.ModelProfile != nil {
		profile := e.ModelProfile()
		modelSpec.Name = profile.Name
		modelSpec.Provider = profile.Provider
		modelSpec.BaseURL = profile.BaseURL
		modelSpec.FallbackModel = profile.FallbackModel
	}

	branchOf := e.branchOf
	if branchOf == nil {
		branchOf = currentBranch
	}
	taskBranch, err := branchOf(in.Worktree)
	if err != nil {
		return ExecResult{}, fmt.Errorf("failed to resolve worktree current branch: %w", err)
	}

	// Resolve the dispatch identity before assembling the spec: the defect
	// host tool binds it into its sink at assembly time.
	pipelineID, hasPipeline := PipelineIDFromContext(in.Ctx)

	maxTurns := in.MaxTurns
	if maxTurns <= 0 {
		maxTurns = defaultAgentMaxTurns
	}
	toolDecls := []engine.ToolDecl{engine.UseBuiltin()}
	// CatWrite declares a side-effecting tool; ModeAcceptEdits auto-allows it,
	// which is what an unattended coding run needs. Without a sink or a
	// pipeline identity the tool is omitted entirely.
	if e.DefectSink != nil && hasPipeline {
		toolDecls = append(toolDecls, engine.HostTool(buildDefectTool(e.DefectSink, pipelineID), wocatools.CatWrite))
	}
	// Review runs expose only the draft host tool. ReviewRunID comes from
	// ExecInput, so a coding run can never register it by accident.
	if e.DefectDraftSink != nil && in.ReviewRunID > 0 {
		toolDecls = append(toolDecls, engine.HostTool(buildDefectDraftTool(e.DefectDraftSink, in.ReviewRunID), wocatools.CatWrite))
	}
	perm := engine.PermissionSpec{Mode: config.ModeAcceptEdits}
	if e.ReviewMode {
		// v0.4.0 lets a declared CatWrite host tool through readOnly when the
		// host names it in an explicit allow rule. Builtin Write/Edit stay denied.
		perm = engine.PermissionSpec{
			Mode:  config.ModeReadOnly,
			Rules: permissions.Rules{Allow: []string{defectDraftToolName}},
		}
	}
	spec := engine.AgentSpec{
		Name:       "sentia-agent",
		Model:      modelSpec,
		Prompt:     engine.StaticPrompt(in.SystemPrompt),
		Tools:      toolDecls,
		Permission: perm,
		Limits:     engine.LimitsSpec{MaxTurns: maxTurns},
		Memory:     engine.MemorySpec{Disabled: true},
		Workdir:    in.Worktree,
		MCPServers: wocaMCPSpecs(in.Plugins),
		Plugins:    []engine.Plugin{wocaBashGuard{task: normalizeBranch(taskBranch)}},
	}

	var extra []engine.Option
	if in.ResumeSessionID != "" {
		extra = append(extra, engine.WithThreadID(in.ResumeSessionID))
		// WithThreadID rekeys the session but does NOT restore its history.
		// Seed the exported transcript so a resumed run continues instead of
		// replaying the whole plan from scratch.
		if msgs, ok := wocaLoadTranscript(e.TranscriptDir, pipelineID); ok {
			extra = append(extra, engine.WithTranscript(msgs))
		}
	}
	sess, err := e.newSession(in.Ctx, spec, extra...)
	if err != nil {
		return ExecResult{}, fmt.Errorf("woca engine assembly failed: %w", err)
	}
	defer sess.Close()

	// Export before Close: a pause/cancel leaves a partial transcript that
	// the next dispatch must resume from. Deferred LIFO puts this ahead of
	// sess.Close() and behind unregisterSession.
	if hasPipeline {
		defer func() { wocaSaveTranscript(e.TranscriptDir, pipelineID, sess.Transcript()) }()
		e.registerSession(pipelineID, sess)
		defer e.unregisterSession(pipelineID)
	}
	if in.OnSession != nil {
		in.OnSession(sess.ID())
	}

	ctx := engine.WithEventSink(in.Ctx, wocaEventSink{emit: in.OnEvent})
	events, err := sess.Ask(ctx, in.UserPrompt)
	if err != nil {
		return ExecResult{}, err
	}

	start := time.Now()
	res := ExecResult{
		SessionID:  sess.ID(),
		StopReason: "end_turn",
	}
	for ev := range events {
		switch ev.Type {
		case engine.EventModelDelta, engine.EventReasoningDelta:
			if ev.Delta != nil {
				wocaEmit(in, "agent", ev.Delta.Text, map[string]any{"type": string(ev.Type), "run_id": ev.Delta.RunID})
			}
		case engine.EventAssistant:
			if ev.Message != nil {
				wocaEmit(in, "agent", ev.Message.Content, map[string]any{"type": "assistant"})
			}
		case engine.EventUser:
			if ev.Message != nil {
				wocaEmit(in, "agent", ev.Message.Content, map[string]any{"type": "tool_result", "tool_call_id": ev.Message.ToolCallID})
			}
		case engine.EventToolStart, engine.EventToolEnd:
			wocaEmitTool(in, ev)
		case engine.EventCustom:
			if ev.Custom != nil {
				wocaEmit(in, ev.Custom.Type, string(ev.Custom.Data), nil)
			}
		case engine.EventInterrupt:
			wocaEmit(in, "system", "engine paused on interrupt", map[string]any{"type": "interrupt"})
		case engine.EventResult:
			if ev.Result == nil {
				continue
			}
			r := ev.Result
			res.FinalText = r.Text
			res.NumTurns = r.NumTurns
			res.Usage = map[string]any{
				"requests":          r.Usage.Requests,
				"input_tokens":      r.Usage.InputTokens,
				"output_tokens":     r.Usage.OutputTokens,
				"total_tokens":      r.Usage.TotalTokens,
				"cache_read_tokens": r.Usage.CacheReadTokens,
			}
			if r.CostUSD != nil {
				res.TotalCostUSD = *r.CostUSD
			}
			if r.IsError || r.Subtype == "error" {
				res.StopReason = "error"
				res.TerminalReason = r.ErrorText
				return res, fmt.Errorf("woca engine run failed: %s", r.ErrorText)
			}
			res.TerminalReason = "completed"
		}
	}
	res.DurationMS = int(time.Since(start).Milliseconds())
	return res, nil
}

func wocaEmit(in ExecInput, channel, text string, data map[string]any) {
	if in.OnEvent != nil {
		in.OnEvent(channel, text, data)
	}
}

func wocaEmitTool(in ExecInput, ev engine.Event) {
	if ev.Tool == nil {
		return
	}
	t := ev.Tool
	wocaEmit(in, "agent", t.Name, map[string]any{
		"type":        string(ev.Type),
		"call_id":     t.CallID,
		"name":        t.Name,
		"args":        t.Args,
		"denied":      t.Denied,
		"result":      t.Result,
		"error":       t.Err,
		"duration_ms": t.DurationMS,
	})
}

// Interrupt implements Executor. It cancels only the active turn so the
// session and its transcript stay usable for a later resume.
func (e *WocaExecutor) Interrupt(pipelineID int64) {
	e.mu.Lock()
	sess := e.active[pipelineID]
	e.mu.Unlock()
	if sess != nil {
		sess.CancelTurn()
	}
}

func (e *WocaExecutor) registerSession(id int64, sess wocaSession) {
	e.mu.Lock()
	if e.active == nil {
		e.active = make(map[int64]wocaSession)
	}
	e.active[id] = sess
	e.mu.Unlock()
}

func (e *WocaExecutor) unregisterSession(id int64) {
	e.mu.Lock()
	delete(e.active, id)
	e.mu.Unlock()
}

func (e *WocaExecutor) hasActiveSession(id int64) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.active[id] != nil
}

// ---------- Transcript persistence (pause/resume) ----------

func wocaTranscriptPath(dir string, pipelineID int64) string {
	return filepath.Join(dir, strconv.FormatInt(pipelineID, 10)+".json")
}

// wocaLoadTranscript reads a prior run's transcript. A missing or corrupt
// file is not fatal: the run simply starts with a fresh history.
func wocaLoadTranscript(dir string, pipelineID int64) ([]engine.Message, bool) {
	if dir == "" || pipelineID <= 0 {
		return nil, false
	}
	raw, err := os.ReadFile(wocaTranscriptPath(dir, pipelineID))
	if err != nil {
		return nil, false
	}
	var msgs []engine.Message
	if err := json.Unmarshal(raw, &msgs); err != nil || len(msgs) == 0 {
		return nil, false
	}
	return msgs, true
}

// wocaSaveTranscript writes the accumulated transcript. An empty transcript
// never overwrites a prior one, so an early failure cannot destroy resume
// state. Write errors are non-fatal: resume degrades to a fresh session.
func wocaSaveTranscript(dir string, pipelineID int64, msgs []engine.Message) {
	if dir == "" || pipelineID <= 0 || len(msgs) == 0 {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	raw, err := json.Marshal(msgs)
	if err != nil {
		return
	}
	_ = os.WriteFile(wocaTranscriptPath(dir, pipelineID), raw, 0o600)
}
