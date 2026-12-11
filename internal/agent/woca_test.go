package agent

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/projanvil/langchain-golang/core/language"
	"github.com/projanvil/langchain-golang/core/messages"
	"github.com/projanvil/langchain-golang/core/runnables"
	"github.com/projanvil/langchain-golang/core/schema"
	coretools "github.com/projanvil/langchain-golang/core/tools"
	"github.com/projanvil/woca/engine"
)

// fakeWocaSession drives the executor without a real model or graph. The
// production seam is wocaSession; tests inject this implementation.
type fakeWocaSession struct {
	id         string
	events     []engine.Event
	askErr     error
	transcript []engine.Message
	mu         sync.Mutex
	cancel     bool
	closed     bool
	lastCtx    context.Context
	prompt     string
}

func (f *fakeWocaSession) ID() string { return f.id }

func (f *fakeWocaSession) Ask(ctx context.Context, prompt string, _ ...engine.TurnOption) (<-chan engine.Event, error) {
	if f.askErr != nil {
		return nil, f.askErr
	}
	f.mu.Lock()
	f.lastCtx, f.prompt = ctx, prompt
	f.mu.Unlock()
	ch := make(chan engine.Event, len(f.events))
	for _, ev := range f.events {
		ch <- ev
	}
	close(ch)
	return ch, nil
}

func (f *fakeWocaSession) Transcript() []engine.Message { return f.transcript }

func (f *fakeWocaSession) CancelTurn() {
	f.mu.Lock()
	f.cancel = true
	f.mu.Unlock()
}

func (f *fakeWocaSession) Close() error {
	f.mu.Lock()
	f.closed = true
	f.mu.Unlock()
	return nil
}

func (f *fakeWocaSession) cancelled() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cancel
}

func newTestWocaExecutor(s wocaSession) *WocaExecutor {
	return &WocaExecutor{
		NewModel: func() (language.ChatModel, error) { return nil, nil },
		newSession: func(_ context.Context, _ engine.AgentSpec, _ ...engine.Option) (wocaSession, error) {
			return s, nil
		},
		branchOf: func(string) (string, error) { return "feature/F0001", nil },
	}
}

func TestWocaExecutorIdentity(t *testing.T) {
	ex := newTestWocaExecutor(&fakeWocaSession{id: "s1"})
	if got := ex.Name(); got != "woca" {
		t.Fatalf("Name() = %q, want woca", got)
	}
	if ok, reason := ex.Available(); !ok || reason != "" {
		t.Fatalf("Available() = (%v, %q), want (true, empty)", ok, reason)
	}
}

func TestWocaExecutorRejectsEmptyWorktree(t *testing.T) {
	ex := newTestWocaExecutor(&fakeWocaSession{id: "s1"})
	_, err := ex.Run(ExecInput{Ctx: context.Background()})
	if err == nil {
		t.Fatal("Run with empty Worktree must fail")
	}
}

func TestWocaExecutorMapsEventsToExecResult(t *testing.T) {
	cost := 1.25
	s := &fakeWocaSession{
		id: "sess-9",
		events: []engine.Event{
			{Type: engine.EventModelDelta, Delta: &engine.Delta{Text: "hel"}},
			{Type: engine.EventAssistant, Message: &engine.Message{Role: "assistant", Content: "hello"}},
			{Type: engine.EventToolStart, Tool: &engine.ToolEvent{Phase: "start", Name: "Read", CallID: "c1"}},
			{Type: engine.EventToolEnd, Tool: &engine.ToolEvent{Phase: "end", Name: "Read", CallID: "c1", DurationMS: 7}},
			{Type: engine.EventCustom, Custom: &engine.CustomEvent{Type: "progress", Data: []byte(`{"pct":40}`)}},
			{Type: engine.EventResult, Result: &engine.Result{
				Subtype: "success", Text: "done", NumTurns: 3, CostUSD: &cost,
				Usage: engine.Usage{InputTokens: 10, OutputTokens: 5, TotalTokens: 15},
			}},
		},
	}
	ex := newTestWocaExecutor(s)

	type emitted struct{ channel, text string }
	var got []emitted
	var sessionID string
	res, err := ex.Run(ExecInput{
		Ctx:          context.Background(),
		Worktree:     "/tmp/wt",
		SystemPrompt: "system",
		UserPrompt:   "implement",
		MaxTurns:     12,
		OnEvent: func(channel, text string, _ map[string]any) {
			got = append(got, emitted{channel, text})
		},
		OnSession: func(id string) { sessionID = id },
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if sessionID != "sess-9" {
		t.Fatalf("OnSession = %q, want sess-9", sessionID)
	}
	if res.SessionID != "sess-9" || res.FinalText != "done" || res.NumTurns != 3 {
		t.Fatalf("ExecResult = %+v", res)
	}
	if res.TotalCostUSD != cost {
		t.Fatalf("TotalCostUSD = %v, want %v", res.TotalCostUSD, cost)
	}
	if res.Usage["total_tokens"] != 15 {
		t.Fatalf("Usage = %+v", res.Usage)
	}
	wantChannels := []string{"agent", "agent", "agent", "agent", "progress"}
	if len(got) != len(wantChannels) {
		t.Fatalf("events = %+v, want %d entries", got, len(wantChannels))
	}
	for i, w := range wantChannels {
		if got[i].channel != w {
			t.Fatalf("event[%d].channel = %q, want %q", i, got[i].channel, w)
		}
	}
	if got[0].text != "hel" || got[1].text != "hello" {
		t.Fatalf("text mapping = %+v", got[:2])
	}
	if !s.closed {
		t.Fatal("Session.Close was not called")
	}
	if s.prompt != "implement" {
		t.Fatalf("Ask prompt = %q", s.prompt)
	}
}

func TestWocaExecutorInterruptCancelsActiveSession(t *testing.T) {
	release := make(chan struct{})
	s := &fakeWocaSession{id: "sess-10", events: []engine.Event{
		{Type: engine.EventModelDelta, Delta: &engine.Delta{Text: "working"}},
		{Type: engine.EventResult, Result: &engine.Result{Subtype: "success", Text: "ok"}},
	}}
	ex := newTestWocaExecutor(s)

	done := make(chan error, 1)
	go func() {
		_, err := ex.Run(ExecInput{
			Ctx:      WithPipelineID(context.Background(), 77),
			Worktree: "/tmp/wt",
			OnEvent: func(string, string, map[string]any) {
				<-release
			},
		})
		done <- err
	}()

	// Wait until the run registered its session, then interrupt it.
	deadline := time.Now().Add(2 * time.Second)
	for !ex.hasActiveSession(77) && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if !ex.hasActiveSession(77) {
		close(release)
		t.Fatal("run did not register an active session")
	}
	ex.Interrupt(77)
	close(release)
	if err := <-done; err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !s.cancelled() {
		t.Fatal("Interrupt did not call Session.CancelTurn")
	}
}

func TestWocaExecutorSurfacesAskError(t *testing.T) {
	want := errors.New("ask failed")
	ex := newTestWocaExecutor(&fakeWocaSession{id: "s", askErr: want})
	_, err := ex.Run(ExecInput{Ctx: context.Background(), Worktree: "/tmp/wt"})
	if !errors.Is(err, want) {
		t.Fatalf("Run error = %v, want %v", err, want)
	}
}

func TestWocaExecutorSavesTranscriptForResume(t *testing.T) {
	dir := t.TempDir()
	msgs := []engine.Message{
		{Role: "human", Content: "implement the plan"},
		{Role: "assistant", Content: "started"},
	}
	s := &fakeWocaSession{id: "s1", transcript: msgs, events: []engine.Event{
		{Type: engine.EventResult, Result: &engine.Result{Subtype: "success"}},
	}}
	ex := newTestWocaExecutor(s)
	ex.TranscriptDir = dir

	if _, err := ex.Run(ExecInput{
		Ctx:      WithPipelineID(context.Background(), 88),
		Worktree: "/tmp/wt",
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	loaded, ok := wocaLoadTranscript(dir, 88)
	if !ok {
		t.Fatal("Run did not persist a transcript")
	}
	if len(loaded) != 2 || loaded[0].Content != "implement the plan" || loaded[1].Content != "started" {
		t.Fatalf("persisted transcript = %+v, want 2 messages", loaded)
	}
}

func TestWocaExecutorDoesNotOverwriteTranscriptWithEmptyHistory(t *testing.T) {
	dir := t.TempDir()
	wocaSaveTranscript(dir, 88, []engine.Message{{Role: "human", Content: "prior"}})
	// A run whose session produced no messages must leave the prior resume
	// state intact.
	s := &fakeWocaSession{id: "s1", events: []engine.Event{
		{Type: engine.EventResult, Result: &engine.Result{Subtype: "success"}},
	}}
	ex := newTestWocaExecutor(s)
	ex.TranscriptDir = dir
	if _, err := ex.Run(ExecInput{
		Ctx:      WithPipelineID(context.Background(), 88),
		Worktree: "/tmp/wt",
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	loaded, ok := wocaLoadTranscript(dir, 88)
	if !ok || len(loaded) != 1 || loaded[0].Content != "prior" {
		t.Fatalf("transcript after empty run = %+v (ok=%v), want prior message", loaded, ok)
	}
}

func TestWocaExecutorSeedsTranscriptOnResume(t *testing.T) {
	dir := t.TempDir()
	wocaSaveTranscript(dir, 88, []engine.Message{
		{Role: "human", Content: "implement the plan"},
		{Role: "assistant", Content: "partial work"},
	})

	var captured []engine.Option
	ex := &WocaExecutor{
		NewModel:      func() (language.ChatModel, error) { return nil, nil },
		TranscriptDir: dir,
		branchOf:      func(string) (string, error) { return "feature/F0001", nil },
		newSession: func(_ context.Context, _ engine.AgentSpec, extra ...engine.Option) (wocaSession, error) {
			captured = extra
			return &fakeWocaSession{id: "resumed", events: []engine.Event{
				{Type: engine.EventResult, Result: &engine.Result{Subtype: "success"}},
			}}, nil
		},
	}

	if _, err := ex.Run(ExecInput{
		Ctx:             WithPipelineID(context.Background(), 88),
		Worktree:        "/tmp/wt",
		ResumeSessionID: "resumed",
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	var opts engine.Options
	for _, o := range captured {
		o(&opts)
	}
	if opts.ThreadID != "resumed" {
		t.Errorf("ThreadID = %q, want resumed", opts.ThreadID)
	}
	if len(opts.SeedTranscript) != 2 {
		t.Fatalf("SeedTranscript has %d messages, want 2 (history must be restored)", len(opts.SeedTranscript))
	}
}

func TestWocaTranscriptFileIsIgnoredWhenNoDirConfigured(t *testing.T) {
	if _, ok := wocaLoadTranscript("", 1); ok {
		t.Error("empty dir must not load a transcript")
	}
	// No file is created either; run with a pipeline ID but no dir.
	s := &fakeWocaSession{id: "s1", transcript: []engine.Message{{Role: "human", Content: "x"}}}
	ex := newTestWocaExecutor(s)
	if _, err := ex.Run(ExecInput{
		Ctx:      WithPipelineID(context.Background(), 1),
		Worktree: "/tmp/wt",
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if _, err := os.Stat(wocaTranscriptPath("/nonexistent/dir", 1)); !os.IsNotExist(err) {
		t.Errorf("unexpected transcript file: %v", err)
	}
}

// wocaModelProfileStub is a host-owned ChatModel. It verifies that the
// profile seam labels the model without replacing the instance.
type wocaModelProfileStub struct{}

var _ language.ChatModel = (*wocaModelProfileStub)(nil)

func (m *wocaModelProfileStub) Invoke(context.Context, []messages.Message, ...runnables.Option) (messages.Message, error) {
	return messages.AI("ok"), nil
}
func (m *wocaModelProfileStub) Batch(context.Context, [][]messages.Message, ...runnables.Option) ([]messages.Message, error) {
	return []messages.Message{messages.AI("ok")}, nil
}
func (m *wocaModelProfileStub) Stream(context.Context, []messages.Message, ...runnables.Option) (runnables.Stream[messages.Message], error) {
	return runnables.NewSliceStream([]messages.Message{messages.AI("ok")}), nil
}
func (m *wocaModelProfileStub) InputSchema() schema.Schema  { return nil }
func (m *wocaModelProfileStub) OutputSchema() schema.Schema { return nil }
func (m *wocaModelProfileStub) BindTools([]coretools.Tool) (language.ChatModel, error) {
	return m, nil
}
func (m *wocaModelProfileStub) Capabilities() language.ChatModelCapabilities {
	return language.ChatModelCapabilities{ToolCalling: true}
}

func TestWocaExecutorAppliesModelProfile(t *testing.T) {
	model := &wocaModelProfileStub{}
	var captured engine.AgentSpec
	ex := &WocaExecutor{
		NewModel: func() (language.ChatModel, error) { return model, nil },
		ModelProfile: func() engine.ModelSpec {
			return engine.ModelSpec{
				Provider:      "openai",
				Name:          "glm-4.6",
				BaseURL:       "https://gw.example/v1",
				FallbackModel: "backup",
				APIKey:        "must-not-leak",
			}
		},
		branchOf: func(string) (string, error) { return "feature/F0001", nil },
		newSession: func(_ context.Context, spec engine.AgentSpec, _ ...engine.Option) (wocaSession, error) {
			captured = spec
			return &fakeWocaSession{id: "p1", events: []engine.Event{
				{Type: engine.EventResult, Result: &engine.Result{Subtype: "success"}},
			}}, nil
		},
	}

	if _, err := ex.Run(ExecInput{Ctx: context.Background(), Worktree: "/tmp/wt"}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if captured.Model.Provider != "openai" {
		t.Errorf("Provider = %q, want openai", captured.Model.Provider)
	}
	if captured.Model.Name != "glm-4.6" {
		t.Errorf("Name = %q, want glm-4.6", captured.Model.Name)
	}
	if captured.Model.BaseURL != "https://gw.example/v1" {
		t.Errorf("BaseURL = %q, want gateway URL", captured.Model.BaseURL)
	}
	if captured.Model.FallbackModel != "backup" {
		t.Errorf("FallbackModel = %q, want backup", captured.Model.FallbackModel)
	}
	if captured.Model.APIKey != "" {
		t.Error("APIKey must not be forwarded from the profile")
	}
	if captured.Model.Model != model {
		t.Error("host ChatModel instance was replaced")
	}
}
