package scvembed

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/projanvil/langchain-golang/core/language"
	"github.com/projanvil/langchain-golang/core/messages"
	"github.com/projanvil/langchain-golang/core/runnables"
	"github.com/projanvil/langchain-golang/core/schema"
	coretools "github.com/projanvil/langchain-golang/core/tools"
	"github.com/projanvil/scv/engine/supervisor"

	"sentia/internal/scvrun"
)

// scriptModel is the offline ChatModel double (the perception test
// pattern): Invoke pops one scripted response; BindTools returns itself.
type scriptModel struct {
	mu      sync.Mutex
	replies []messages.Message
	idx     int
}

func (m *scriptModel) Invoke(_ context.Context, _ []messages.Message, _ ...runnables.Option) (messages.Message, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.idx >= len(m.replies) {
		return messages.Message{}, errors.New("scriptModel: no more responses")
	}
	r := m.replies[m.idx]
	m.idx++
	return r, nil
}

func (m *scriptModel) Batch(ctx context.Context, inputs [][]messages.Message, opts ...runnables.Option) ([]messages.Message, error) {
	out := make([]messages.Message, len(inputs))
	for i, in := range inputs {
		var err error
		if out[i], err = m.Invoke(ctx, in, opts...); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (m *scriptModel) Stream(ctx context.Context, input []messages.Message, opts ...runnables.Option) (runnables.Stream[messages.Message], error) {
	resp, err := m.Invoke(ctx, input, opts...)
	if err != nil {
		return nil, err
	}
	return runnables.NewSliceStream([]messages.Message{resp}), nil
}

func (m *scriptModel) InputSchema() schema.Schema  { return schema.Object(map[string]schema.Schema{}) }
func (m *scriptModel) OutputSchema() schema.Schema { return schema.Object(map[string]schema.Schema{}) }
func (m *scriptModel) BindTools(_ []coretools.Tool) (language.ChatModel, error) {
	return m, nil
}
func (m *scriptModel) Capabilities() language.ChatModelCapabilities {
	return language.ChatModelCapabilities{ToolCalling: true}
}

func okModel() func() (language.ChatModel, error) {
	return func() (language.ChatModel, error) { return &scriptModel{}, nil }
}

func failModel() func() (language.ChatModel, error) {
	return func() (language.ChatModel, error) { return nil, errors.New("llm.base is empty") }
}

// runtimeHome writes the perceive.py sentinel Active probes for.
func runtimeHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, "perception"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "perception", "perceive.py"), []byte("#!/usr/bin/env python3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return home
}

func TestActiveMatrix(t *testing.T) {
	home := runtimeHome(t)
	cases := []struct {
		name string
		r    *Runner
		want bool
	}{
		{"nil runner", nil, false},
		{"no model fn", New(Deps{Home: home}), false},
		{"model error", New(Deps{Home: home, NewModel: failModel()}), false},
		{"runtime missing", New(Deps{Home: t.TempDir(), NewModel: okModel()}), false},
		{"ready", New(Deps{Home: home, NewModel: okModel()}), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.r.Active(); got != tc.want {
				t.Fatalf("Active() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestNewDefaults(t *testing.T) {
	r := New(Deps{}) // nil Root, zero Timeout
	if r.deps.Root == nil {
		t.Fatal("Root must default to Background")
	}
	if r.deps.Timeout != defaultWallClock {
		t.Fatalf("Timeout = %v, want %v", r.deps.Timeout, defaultWallClock)
	}
	if r.inflight == nil {
		t.Fatal("inflight map must be initialized")
	}
}

func TestConvertEvent(t *testing.T) {
	in := supervisor.Event{
		ID: "j1", Seq: 7, TS: time.Unix(1700000000, 0), Type: "stage_failed", Stage: "generating",
		Detail: map[string]any{"doc": "readme"},
		Error:  &supervisor.EventError{Code: "DOCGEN_FAILED", Message: "boom", Retryable: true, LogTail: "tail"},
	}
	out := convertEvent(in)
	if out.ID != "j1" || out.Seq != 7 || !out.TS.Equal(in.TS) || out.Type != "stage_failed" || out.Stage != "generating" {
		t.Fatalf("scalar fields not copied: %+v", out)
	}
	if out.Detail["doc"] != "readme" {
		t.Fatalf("detail not copied: %+v", out.Detail)
	}
	if out.Error == nil || out.Error.Code != "DOCGEN_FAILED" || out.Error.Message != "boom" || !out.Error.Retryable || out.Error.LogTail != "tail" {
		t.Fatalf("error payload not copied: %+v", out.Error)
	}
	// nil error stays nil (the success vocabulary).
	if got := convertEvent(supervisor.Event{ID: "j1"}); got.Error != nil {
		t.Fatalf("nil error must stay nil, got %+v", got.Error)
	}
}

func TestResultObserve(t *testing.T) {
	res := &Result{}
	res.observe(scvrun.Event{Type: "stage_started", ID: "j1", Stage: "checking"})
	res.observe(scvrun.Event{Type: "stage_finished", Stage: "checking"})
	res.observe(scvrun.Event{Type: "degraded", Detail: map[string]any{"reason": "uv-missing"}})
	res.observe(scvrun.Event{Type: "job_result", ID: "j1", Stage: "done", Detail: map[string]any{
		"analysis_dir": "/a", "perception_status": "ok",
	}})
	if res.JobID != "j1" || res.State != "done" || res.Skipped {
		t.Fatalf("job_result not observed: %+v", res)
	}
	if len(res.Stages) != 1 || res.Stages[0] != "checking" {
		t.Fatalf("stages = %v", res.Stages)
	}
	if len(res.Degraded) != 1 || res.Degraded[0] != "uv-missing" {
		t.Fatalf("degraded = %v", res.Degraded)
	}
	if res.AnalysisDir != "/a" || res.PerceptionStatus != "ok" {
		t.Fatalf("detail not observed: %+v", res)
	}

	skip := &Result{}
	skip.observe(scvrun.Event{Type: "job_result", Stage: "skipped", Detail: map[string]any{"reason": "commit-unchanged"}})
	if !skip.Skipped || skip.SkippedReason != "commit-unchanged" {
		t.Fatalf("skip not observed: %+v", skip)
	}

	fail := &Result{}
	fail.observe(scvrun.Event{Type: "job_result", Stage: "failed", Error: &scvrun.EventError{Code: "DOCGEN_FAILED"}})
	if fail.PerceptionStatus != "DOCGEN_FAILED" {
		t.Fatalf("error code must surface as PerceptionStatus, got %q", fail.PerceptionStatus)
	}
}

func TestMapFailure(t *testing.T) {
	evErr := &scvrun.EventError{Code: "DOCGEN_FAILED", Message: "m", LogTail: "t"}
	cases := []struct {
		name     string
		code     string
		timedOut bool
		evErr    *scvrun.EventError
		waitErr  error
		want     error
	}{
		{"docgen failed", "DOCGEN_FAILED", false, evErr, errors.New("w"), ErrDocGenFailed},
		{"stage timeout", "STAGE_TIMEOUT", false, nil, errors.New("w"), ErrStageTimeout},
		{"env incomplete", "ENV_INCOMPLETE", false, nil, errors.New("w"), scvrun.ErrEnvIncomplete},
		{"workflow locked", "WORKFLOW_LOCKED", false, nil, errors.New("w"), scvrun.ErrLocked},
		{"version incompatible", "VERSION_INCOMPATIBLE", false, nil, errors.New("w"), scvrun.ErrVersionIncompatible},
		{"cancelled code", "CANCELLED", false, nil, errors.New("w"), scvrun.ErrCancelled},
		{"unknown code", "ANALYZER_FAILED", false, nil, errors.New("w"), scvrun.ErrRunFailed},
		{"wall clock", "", true, nil, errors.New("w"), scvrun.ErrTimeout},
		{"ctx canceled", "", false, nil, context.Canceled, scvrun.ErrCancelled},
		{"bare failure", "", false, nil, nil, scvrun.ErrRunFailed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := mapFailure(tc.code, tc.timedOut, tc.evErr, tc.waitErr)
			if !errors.Is(err, tc.want) {
				t.Fatalf("mapFailure = %v, want wrap of %v", err, tc.want)
			}
		})
	}
	// The engine's wire code and log tail ride in the unknown-code text.
	err := mapFailure("ANALYZER_FAILED", false, &scvrun.EventError{Code: "ANALYZER_FAILED", Message: "m2", LogTail: "t2"}, errors.New("w"))
	if want := `engine code "ANALYZER_FAILED"`; !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "t2") {
		t.Fatalf("unknown-code message must keep the wire code and log tail: %v", err)
	}
}

func TestNewDocAgentInvoke(t *testing.T) {
	model := &scriptModel{replies: []messages.Message{messages.AI("# README\nbody")}}
	agent, err := NewDocAgent(model)
	if err != nil {
		t.Fatalf("NewDocAgent: %v", err)
	}
	out, err := agent.Invoke(context.Background(), []messages.Message{messages.Human("write the readme")})
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	if len(out) == 0 {
		t.Fatal("no messages returned")
	}
	last := out[len(out)-1]
	if text := messages.Text(last); text != "# README\nbody" {
		t.Fatalf("last assistant message = %q", text)
	}
}

// scriptHandle is the scripted JobHandle double: Events serves one batch
// per call (the pump's incremental polling), Wait optionally blocks
// until Cancel (the wall-clock path).
type scriptHandle struct {
	mu      sync.Mutex
	batches [][]supervisor.Event
	waitRes *supervisor.RunResult
	waitErr error
	block   chan struct{}
	cancels int
}

func (h *scriptHandle) Events(_ context.Context, since int) ([]supervisor.Event, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	_ = since
	if len(h.batches) == 0 {
		return nil, nil
	}
	b := h.batches[0]
	h.batches = h.batches[1:]
	return b, nil
}

func (h *scriptHandle) Wait(ctx context.Context) (*supervisor.RunResult, error) {
	if h.block != nil {
		select {
		case <-h.block:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return h.waitRes, h.waitErr
}

func (h *scriptHandle) Cancel(_ context.Context) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.cancels++
	if h.block != nil {
		close(h.block)
	}
	return nil
}

// newScriptRunner wires a Runner whose engine seam is fully scripted.
func newScriptRunner(t *testing.T, h *scriptHandle) *Runner {
	t.Helper()
	r := New(Deps{Home: runtimeHome(t), NewModel: okModel()})
	r.startRunField = func(context.Context, supervisor.AgentInvoker, string, string, bool, string) (jobHandleOps, error) {
		return h, nil
	}
	return r
}

func TestRunScriptedSuccess(t *testing.T) {
	h := &scriptHandle{
		batches: [][]supervisor.Event{
			{{ID: "j1", Seq: 1, Type: "stage_started", Stage: "checking"}},
			{
				{ID: "j1", Seq: 2, Type: "stage_finished", Stage: "checking"},
				{ID: "j1", Seq: 3, Type: "job_result", Stage: "done", Detail: map[string]any{
					"analysis_dir": "/analysis/r1", "perception_status": "ok",
				}},
			},
		},
		waitRes: &supervisor.RunResult{OutputDir: "/analysis/r1", Docs: []string{"/analysis/r1/README.md"}},
	}
	r := newScriptRunner(t, h)

	var seen []scvrun.Event
	res, err := r.Run(context.Background(), "/src", "r1", false, "zh", func(ev scvrun.Event) { seen = append(seen, ev) })
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.State != "done" || res.JobID != "j1" || res.AnalysisDir != "/analysis/r1" {
		t.Fatalf("result = %+v", res)
	}
	if len(res.Docs) != 1 || res.Docs[0] != "/analysis/r1/README.md" {
		t.Fatalf("docs = %v", res.Docs)
	}
	if res.Lang != "zh" {
		t.Fatalf("lang = %q", res.Lang)
	}
	// Every scripted event fed exactly once across pump + final drain.
	if len(seen) != 3 {
		t.Fatalf("events fed = %d (%+v), want 3", len(seen), seen)
	}
	seqs := []int{seen[0].Seq, seen[1].Seq, seen[2].Seq}
	if seqs[0] != 1 || seqs[1] != 2 || seqs[2] != 3 {
		t.Fatalf("event order = %v", seqs)
	}
}

func TestRunLockedGuard(t *testing.T) {
	block := make(chan struct{})
	h := &scriptHandle{
		block:   block,
		waitErr: errors.New("cancelled"),
	}
	r := newScriptRunner(t, h)
	done := make(chan error, 1)
	go func() {
		_, err := r.Run(context.Background(), "/src", "r1", false, "zh", nil)
		done <- err
	}()
	// The first run holds the project slot until block closes.
	deadline := time.Now().Add(2 * time.Second)
	for {
		r.mu.Lock()
		held := r.inflight["r1"]
		r.mu.Unlock()
		if held || time.Now().After(deadline) {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if _, err := r.Run(context.Background(), "/src", "r1", false, "zh", nil); !errors.Is(err, scvrun.ErrLocked) {
		t.Fatalf("second Run err = %v, want ErrLocked", err)
	}
	close(block)
	if err := <-done; err == nil {
		t.Fatal("first Run should surface its scripted failure")
	}
	// Slot released: a new run starts (fresh handle).
	if !r.acquire("r1") {
		t.Fatal("project slot must be free after Run returns")
	}
	r.release("r1")
}

func TestRunWallClockTimeout(t *testing.T) {
	h := &scriptHandle{block: make(chan struct{}), waitErr: errors.New("run cancelled")}
	r := newScriptRunner(t, h)
	r.deps.Timeout = 30 * time.Millisecond

	_, err := r.Run(context.Background(), "/src", "r1", false, "zh", nil)
	if !errors.Is(err, scvrun.ErrTimeout) {
		t.Fatalf("Run err = %v, want ErrTimeout", err)
	}
	h.mu.Lock()
	cancels := h.cancels
	h.mu.Unlock()
	if cancels == 0 {
		t.Fatal("wall clock must Cancel the handle")
	}
}

func TestRunWaitErrorWithEventCode(t *testing.T) {
	h := &scriptHandle{
		batches: [][]supervisor.Event{
			{{ID: "j1", Seq: 1, Type: "job_result", Stage: "failed", Error: &supervisor.EventError{
				Code: "DOCGEN_FAILED", Message: "model refused", LogTail: "tail",
			}}},
		},
		waitErr: errors.New("docgen: model refused"),
	}
	r := newScriptRunner(t, h)
	res, err := r.Run(context.Background(), "/src", "r1", false, "en", nil)
	if !errors.Is(err, ErrDocGenFailed) {
		t.Fatalf("Run err = %v, want ErrDocGenFailed", err)
	}
	if res == nil || res.State != "failed" || res.PerceptionStatus != "DOCGEN_FAILED" {
		t.Fatalf("partial result = %+v", res)
	}
}

func TestRunStartSeamError(t *testing.T) {
	r := New(Deps{Home: runtimeHome(t), NewModel: okModel()})
	r.startRunField = func(context.Context, supervisor.AgentInvoker, string, string, bool, string) (jobHandleOps, error) {
		return nil, errors.New("supervisor: agent doc generator: no perception root discovered")
	}
	_, err := r.Run(context.Background(), "/src", "r1", false, "zh", nil)
	// Seam errors pass through verbatim (the default seam wraps them in
	// sentinels); the sentinel-wrapping itself is pinned by the opt-in
	// engine integration test.
	if err == nil || !strings.Contains(err.Error(), "no perception root") {
		t.Fatalf("Run err = %v, want passthrough of seam error", err)
	}
}

func TestRunModelFailure(t *testing.T) {
	r := New(Deps{Home: runtimeHome(t), NewModel: failModel()})
	_, err := r.Run(context.Background(), "/src", "r1", false, "zh", nil)
	if !errors.Is(err, scvrun.ErrEnvIncomplete) {
		t.Fatalf("Run err = %v, want ErrEnvIncomplete", err)
	}
}

func TestRunNilRunner(t *testing.T) {
	var r *Runner
	if _, err := r.Run(context.Background(), "/src", "r1", false, "zh", nil); !errors.Is(err, scvrun.ErrUnavailable) {
		t.Fatalf("nil Runner err = %v, want ErrUnavailable", err)
	}
}
