// executor.go defines the execution-layer abstractions: ExecInput/ExecResult/Executor interface,
// the executor registry (Executors/FindExecutor), and the FakeExecutor for tests.
// The Claude CLI executor implementation lives in claude.go.
package agent

import (
	"context"
	"fmt"
	"strings"
	"sync"
)

// ExecInput is the complete input of one agent execution. Ctx carries the cancellation signal and the pipeline
// identity (WithPipelineID — the executor registers its Interrupt cancel function by it); OnEvent bridges the
// in-flight message stream out: assistant text/tool calls -> "agent", system messages ->
// "system".
type ExecInput struct {
	Ctx             context.Context
	Worktree        string // CWD (the task worktree, task branch already checked out)
	SystemPrompt    string // product of the spec template assembly (full spec + plan + repo API context)
	UserPrompt      string // task instruction: implement per the plan, commit to the current branch
	Plugins         []MaterializedPlugin
	BudgetUSD       float64 // 0 = executor falls back to the setting (default 5)
	MaxTurns        int     // default 200
	ResumeSessionID string  // non-empty = resume the session
	ReviewRunID     int64   // non-zero = post-approval review run; anchors defect drafts
	OnEvent         func(channel, text string, data map[string]any)
	// OnSession returns the first CLI session ID to the caller the moment it arrives (the T7 runner
	// persists it before Run even finishes — a resume after pause-during-run keeps the session);
	// may be nil. Executors guarantee a single callback (the first message carrying session_id).
	OnSession func(sessionID string)
}

// ExecResult is the outcome of one successful execution: session ID (for resuming) and the final reply text.
type ExecResult struct {
	SessionID      string
	FinalText      string
	TotalCostUSD   float64
	NumTurns       int
	DurationMS     int
	StopReason     string
	TerminalReason string
	Usage          map[string]any
}

// Executor is a usable agent executor (e.g. the claude CLI).
type Executor interface {
	// Name returns the registry name (e.g. "claude").
	Name() string
	// Available probes executor usability: false + reason (CLI missing / version too old).
	Available() (bool, string)
	// Run executes the task inside in.Worktree; the message stream is bridged out via in.OnEvent.
	Run(in ExecInput) (ExecResult, error)
	// Interrupt is the pause hook for the runner: cancels the in-flight Run of a pipelineID.
	// In the claude implementation, v1 simply cancels the context.
	Interrupt(pipelineID int64)
}

// Registry. An empty registry falls back to the built-in claude executor (all-default
// settings); wiring (server / the agent command) can RegisterExecutor an instance reading store settings.
var (
	executorsMu sync.RWMutex
	executors   []Executor
)

// RegisterExecutor adds an executor to the registry (called at wiring time; nil ignored).
// Settings carried in ExecInput come from construction-time closures, so distinct settings
// sources should register their own instances; FindExecutor takes the first of a name.
func RegisterExecutor(ex Executor) {
	if ex == nil {
		return
	}
	executorsMu.Lock()
	defer executorsMu.Unlock()
	executors = append(executors, ex)
}

// Executors returns a snapshot of the registry. v1 is claude only; with no explicit
// registration it returns a default-settings claude executor (cli_path=claude, budget 5).
func Executors() []Executor {
	executorsMu.RLock()
	list := make([]Executor, len(executors))
	copy(list, executors)
	executorsMu.RUnlock()
	if len(list) > 0 {
		return list
	}
	return []Executor{NewClaudeExecutor(nil)}
}

// FindExecutor looks up an executor by name; a miss is an error (the error lists available names).
func FindExecutor(name string) (Executor, error) {
	list := Executors()
	for _, ex := range list {
		if ex.Name() == name {
			return ex, nil
		}
	}
	names := make([]string, 0, len(list))
	for _, ex := range list {
		names = append(names, ex.Name())
	}
	return nil, fmt.Errorf("executor %q not registered (available: %s)", name, strings.Join(names, ", "))
}

// agentCtxKey is the unexported context key type of this package, avoiding collisions with others.
type agentCtxKey int

const pipelineIDKey agentCtxKey = iota

// WithPipelineID puts the pipeline ID into ctx. Executor.Run uses it to register its
// cancel function in the Interrupt table; without it Run does not register (Interrupt finds no
// target, no-op). Callers (the T7 runner) should inject it before starting Run.
func WithPipelineID(ctx context.Context, id int64) context.Context {
	return context.WithValue(ctx, pipelineIDKey, id)
}

// PipelineIDFromContext extracts the pipeline ID put in by WithPipelineID.
func PipelineIDFromContext(ctx context.Context) (int64, bool) {
	if ctx == nil {
		return 0, false
	}
	id, ok := ctx.Value(pipelineIDKey).(int64)
	return id, ok
}

// FakeExecEvent is one event in a FakeExecutor script.
type FakeExecEvent struct {
	Channel string
	Text    string
	Data    map[string]any
}

// FakeExecutor is the test fake executor: Run emits OnEvents in scripted order, returns a configurable
// result/error, and records received ExecInputs and Interrupt calls. Implements the Executor
// interface (test double — never use in production).
type FakeExecutor struct {
	FakeName      string          // Name(); empty -> "fake"
	Events        []FakeExecEvent // OnEvents emitted in order during Run
	Result        ExecResult      // Run's return value
	Err           error           // non-nil makes Run fail
	UnavailReason string          // non-empty -> Available()=(false, reason)
	Inputs        []ExecInput     // records the input of every Run
	Interrupts    []int64         // records the pipelineIDs of Interrupt calls
}

func (f *FakeExecutor) Name() string {
	if f.FakeName != "" {
		return f.FakeName
	}
	return "fake"
}

func (f *FakeExecutor) Available() (bool, string) {
	return f.UnavailReason == "", f.UnavailReason
}

func (f *FakeExecutor) Run(in ExecInput) (ExecResult, error) {
	f.Inputs = append(f.Inputs, in)
	// Fire the session callback right at the start of Run (mimicking how the first claude message carries session_id immediately).
	if in.OnSession != nil && f.Result.SessionID != "" {
		in.OnSession(f.Result.SessionID)
	}
	for _, ev := range f.Events {
		if in.OnEvent != nil {
			in.OnEvent(ev.Channel, ev.Text, ev.Data)
		}
	}
	return f.Result, f.Err
}

func (f *FakeExecutor) Interrupt(pipelineID int64) {
	f.Interrupts = append(f.Interrupts, pipelineID)
}
