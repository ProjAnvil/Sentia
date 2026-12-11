// defect_tool_test.go: TDD coverage for the coding-agent defect-report host
// tool. It proves the tool contract, the sink adaptation, and that the woca
// executor only exposes the tool when a sink and a pipeline identity exist.
package agent

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/projanvil/langchain-golang/core/language"
	"github.com/projanvil/woca/engine"
	wocatools "github.com/projanvil/woca/engine/tools"
)

// captureSpecExecutor injects a fake session and exposes the assembled AgentSpec.
func captureSpecExecutor(s wocaSession) (*WocaExecutor, *engine.AgentSpec) {
	var captured engine.AgentSpec
	ex := &WocaExecutor{
		NewModel: func() (language.ChatModel, error) { return nil, nil },
		newSession: func(_ context.Context, spec engine.AgentSpec, _ ...engine.Option) (wocaSession, error) {
			captured = spec
			return s, nil
		},
		branchOf: func(string) (string, error) { return "feature/F0001", nil },
	}
	return ex, &captured
}

func defectResultSession() *fakeWocaSession {
	return &fakeWocaSession{
		id: "sess-defect",
		events: []engine.Event{
			{Type: engine.EventResult, Result: &engine.Result{Subtype: "success"}},
		},
	}
}

func TestBuildDefectToolMetadata(t *testing.T) {
	tool := buildDefectTool(func(context.Context, int64, DefectDraft) (string, error) {
		return "", nil
	}, 1)
	if tool.Name() != defectToolName {
		t.Fatalf("Name() = %q, want %q", tool.Name(), defectToolName)
	}
	if strings.TrimSpace(tool.Description()) == "" {
		t.Fatal("Description() must not be empty: the model needs to know when to report a defect")
	}
}

func TestBuildDefectToolReportsDefect(t *testing.T) {
	var gotPID int64
	var gotDraft DefectDraft
	sink := func(_ context.Context, pid int64, d DefectDraft) (string, error) {
		gotPID, gotDraft = pid, d
		return "DF0007", nil
	}
	tool := buildDefectTool(sink, 77)
	res, err := tool.Invoke(context.Background(), map[string]any{
		"title":         "race in cache",
		"severity":      "major",
		"description":   "unsynchronized map write",
		"steps":         "1. go test -race ./...",
		"expected":      "no data race",
		"preconditions": "go1.24, feature/F0001",
	})
	if err != nil {
		t.Fatalf("Invoke returned an error: %v; a tool must return actionable text instead", err)
	}
	if gotPID != 77 {
		t.Fatalf("sink pipelineID = %d, want 77", gotPID)
	}
	if gotDraft.Title != "race in cache" || gotDraft.Severity != "major" ||
		gotDraft.Description != "unsynchronized map write" || gotDraft.Steps != "1. go test -race ./..." ||
		gotDraft.Expected != "no data race" || gotDraft.Preconditions != "go1.24, feature/F0001" {
		t.Fatalf("draft not forwarded: %+v", gotDraft)
	}
	if !strings.Contains(res.Content, "DF0007") {
		t.Fatalf("result must carry the defect key, got %q", res.Content)
	}
}

func TestBuildDefectToolRejectsEmptyTitle(t *testing.T) {
	called := false
	sink := func(context.Context, int64, DefectDraft) (string, error) {
		called = true
		return "", nil
	}
	res, err := buildDefectTool(sink, 5).Invoke(context.Background(), map[string]any{"title": "   "})
	if err != nil {
		t.Fatalf("Invoke returned an error: %v", err)
	}
	if called {
		t.Fatal("an empty title must not reach the sink")
	}
	if !strings.Contains(strings.ToLower(res.Content), "title") {
		t.Fatalf("result must explain the missing title, got %q", res.Content)
	}
}

func TestBuildDefectToolSinkFailureIsActionable(t *testing.T) {
	sink := func(context.Context, int64, DefectDraft) (string, error) {
		return "", errors.New("db down")
	}
	res, err := buildDefectTool(sink, 5).Invoke(context.Background(), map[string]any{"title": "x"})
	if err != nil {
		t.Fatalf("a sink failure must not abort the agent turn, got error: %v", err)
	}
	if !strings.Contains(res.Content, "db down") || !strings.Contains(strings.ToLower(res.Content), "failed") {
		t.Fatalf("result must surface the failure as text, got %q", res.Content)
	}
}

func TestWocaExecutorRegistersDefectHostTool(t *testing.T) {
	ex, spec := captureSpecExecutor(defectResultSession())
	ex.DefectSink = func(context.Context, int64, DefectDraft) (string, error) { return "DF0001", nil }

	if _, err := ex.Run(ExecInput{
		Ctx:      WithPipelineID(context.Background(), 42),
		Worktree: "/tmp/wt",
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(spec.Tools) != 2 {
		t.Fatalf("Tools len = %d, want 2 (builtin layer + defect host tool)", len(spec.Tools))
	}
	if spec.Tools[0].BuiltinName != "*" {
		t.Fatalf("builtin layer lost: first decl = %+v", spec.Tools[0])
	}
	host := spec.Tools[1]
	if host.Tool == nil || host.Tool.Name() != defectToolName {
		t.Fatalf("second decl is not the defect host tool: %+v", host)
	}
	if host.Category != wocatools.CatWrite {
		t.Fatalf("host tool category = %v, want CatWrite (side-effecting write)", host.Category)
	}
}

func TestWocaExecutorOmitsDefectToolWithoutSink(t *testing.T) {
	ex, spec := captureSpecExecutor(defectResultSession())
	if _, err := ex.Run(ExecInput{
		Ctx:      WithPipelineID(context.Background(), 42),
		Worktree: "/tmp/wt",
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(spec.Tools) != 1 {
		t.Fatalf("Tools len = %d, want 1 when no sink is wired", len(spec.Tools))
	}
}

func TestWocaExecutorOmitsDefectToolWithoutPipeline(t *testing.T) {
	ex, spec := captureSpecExecutor(defectResultSession())
	ex.DefectSink = func(context.Context, int64, DefectDraft) (string, error) { return "DF0001", nil }
	if _, err := ex.Run(ExecInput{
		Ctx:      context.Background(),
		Worktree: "/tmp/wt",
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(spec.Tools) != 1 {
		t.Fatalf("Tools len = %d, want 1 when the defect cannot be anchored to a pipeline", len(spec.Tools))
	}
}

// stubDefectStore records the arguments NewDefectSink forwards.
type stubDefectStore struct {
	pipelineID                                                   int64
	title, severity, description, steps, expected, preconditions string
}

func (s *stubDefectStore) CreateAgentDefect(pid int64, title, severity, description, steps, expected, preconditions string) (string, error) {
	s.pipelineID = pid
	s.title, s.severity, s.description = title, severity, description
	s.steps, s.expected, s.preconditions = steps, expected, preconditions
	return "DF0009", nil
}

func TestNewDefectSinkAdaptsStore(t *testing.T) {
	stub := &stubDefectStore{}
	key, err := NewDefectSink(stub)(context.Background(), 9, DefectDraft{
		Title: "t", Severity: "minor", Description: "d", Steps: "s", Expected: "e", Preconditions: "p",
	})
	if err != nil {
		t.Fatalf("NewDefectSink: %v", err)
	}
	if key != "DF0009" {
		t.Fatalf("key = %q, want DF0009", key)
	}
	if stub.pipelineID != 9 || stub.title != "t" || stub.severity != "minor" ||
		stub.description != "d" || stub.steps != "s" || stub.expected != "e" || stub.preconditions != "p" {
		t.Fatalf("arguments not forwarded: %+v", stub)
	}
}
