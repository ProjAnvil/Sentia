// defect_draft_tool_test.go: TDD coverage for the review agent's
// topic-level draft tool and the review-mode permission posture.
package agent

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/projanvil/langchain-golang/core/schema"
	"github.com/projanvil/woca/engine"
	"github.com/projanvil/woca/engine/config"
	"github.com/projanvil/woca/engine/permissions"
	wocatools "github.com/projanvil/woca/engine/tools"
)

func TestBuildDefectDraftToolMetadata(t *testing.T) {
	tool := buildDefectDraftTool(func(context.Context, int64, DefectDraftReport) (int64, bool, error) {
		return 0, false, nil
	}, 1)
	if tool.Name() != defectDraftToolName {
		t.Fatalf("Name() = %q, want %q", tool.Name(), defectDraftToolName)
	}
	if strings.TrimSpace(tool.Description()) == "" {
		t.Fatal("Description() must not be empty")
	}
	props, ok := tool.ArgsSchema()["properties"].(map[string]any)
	if !ok {
		t.Fatal("ArgsSchema must carry properties")
	}
	if ev, ok := props["evidence"].(schema.Schema); !ok || ev["type"] != "array" {
		t.Fatalf("evidence must be an array schema, got %+v", props["evidence"])
	}
}

func TestBuildDefectDraftToolReportsTopic(t *testing.T) {
	var gotRun int64
	var got DefectDraftReport
	sink := func(_ context.Context, runID int64, r DefectDraftReport) (int64, bool, error) {
		gotRun, got = runID, r
		return 7, true, nil
	}
	res, err := buildDefectDraftTool(sink, 88).Invoke(context.Background(), map[string]any{
		"title":       "shared cache races across packages",
		"severity":    "major",
		"description": "three files mutate the same map",
		"evidence": []any{
			map[string]any{"file_line": "internal/agent/woca.go:125", "rule_id": "G404", "snippet": "map write"},
			map[string]any{"file_line": "internal/agent/runner.go:449", "rule_id": "llm:race"},
			map[string]any{"file_line": "internal/store/defects.go:244", "rule_id": "G404"},
		},
	})
	if err != nil {
		t.Fatalf("Invoke returned an error: %v", err)
	}
	if gotRun != 88 {
		t.Fatalf("sink reviewRunID = %d, want 88", gotRun)
	}
	if got.Title != "shared cache races across packages" || got.Severity != "major" || got.Description != "three files mutate the same map" {
		t.Fatalf("topic fields not forwarded: %+v", got)
	}
	if len(got.Evidence) != 3 || got.Evidence[0].FileLine != "internal/agent/woca.go:125" ||
		got.Evidence[1].RuleID != "llm:race" || got.Evidence[2].FileLine != "internal/store/defects.go:244" {
		t.Fatalf("evidence array not forwarded: %+v", got.Evidence)
	}
	if !strings.Contains(res.Content, "draft 7") {
		t.Fatalf("result must carry the draft id, got %q", res.Content)
	}
}

func TestBuildDefectDraftToolRejectsMissingInput(t *testing.T) {
	called := false
	sink := func(context.Context, int64, DefectDraftReport) (int64, bool, error) {
		called = true
		return 1, true, nil
	}
	tool := buildDefectDraftTool(sink, 5)
	for _, tc := range []struct {
		name string
		args map[string]any
		want string
	}{
		{name: "no title", args: map[string]any{"title": "  ", "evidence": []any{map[string]any{"file_line": "a.go:1"}}}, want: "title"},
		{name: "no evidence", args: map[string]any{"title": "t"}, want: "evidence"},
		{name: "empty evidence", args: map[string]any{"title": "t", "evidence": []any{}}, want: "evidence"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := tool.Invoke(context.Background(), tc.args)
			if err != nil {
				t.Fatalf("Invoke returned an error: %v", err)
			}
			if !strings.Contains(strings.ToLower(res.Content), tc.want) {
				t.Fatalf("result = %q, want %q explained", res.Content, tc.want)
			}
		})
	}
	if called {
		t.Fatal("invalid input must not reach the sink")
	}
}

func TestBuildDefectDraftToolSinkOutcomes(t *testing.T) {
	t.Run("failure is actionable", func(t *testing.T) {
		tool := buildDefectDraftTool(func(context.Context, int64, DefectDraftReport) (int64, bool, error) {
			return 0, false, errors.New("db down")
		}, 5)
		res, err := tool.Invoke(context.Background(), map[string]any{
			"title": "t", "evidence": []any{map[string]any{"file_line": "a.go:1"}},
		})
		if err != nil || !strings.Contains(res.Content, "db down") {
			t.Fatalf("failure must be text, got err=%v content=%q", err, res.Content)
		}
	})
	t.Run("merged evidence", func(t *testing.T) {
		tool := buildDefectDraftTool(func(context.Context, int64, DefectDraftReport) (int64, bool, error) {
			return 9, false, nil
		}, 5)
		res, err := tool.Invoke(context.Background(), map[string]any{
			"title": "t", "evidence": []any{map[string]any{"file_line": "a.go:1"}},
		})
		if err != nil || !strings.Contains(strings.ToLower(res.Content), "merged") {
			t.Fatalf("merged result = %q err=%v", res.Content, err)
		}
	})
}

type stubDefectDraftStore struct {
	runID, pipelineID                      int64
	title, severity, description, evidence string
}

func (s *stubDefectDraftStore) CreateDefectDraft(runID, pipelineID int64, title, severity, description, evidence string) (int64, bool, error) {
	s.runID, s.pipelineID = runID, pipelineID
	s.title, s.severity, s.description, s.evidence = title, severity, description, evidence
	return 3, true, nil
}

func TestNewDefectDraftSinkAdaptsStore(t *testing.T) {
	stub := &stubDefectDraftStore{}
	id, created, err := NewDefectDraftSink(stub, 42)(context.Background(), 9, DefectDraftReport{
		Title: "t", Severity: "minor", Description: "d",
		Evidence: []DefectEvidence{{FileLine: "a.go:1", RuleID: "G404"}},
	})
	if err != nil || !created || id != 3 {
		t.Fatalf("sink returned (%d, %v, %v)", id, created, err)
	}
	if stub.runID != 9 || stub.pipelineID != 42 || stub.title != "t" || stub.severity != "minor" || stub.description != "d" {
		t.Fatalf("arguments not forwarded: %+v", stub)
	}
	if !strings.Contains(stub.evidence, `"file_line":"a.go:1"`) || !strings.Contains(stub.evidence, `"rule_id":"G404"`) {
		t.Fatalf("evidence JSON must use snake_case keys, got %s", stub.evidence)
	}
}

func TestWocaExecutorRegistersDraftToolInReviewMode(t *testing.T) {
	ex, spec := captureSpecExecutor(defectResultSession())
	ex.DefectDraftSink = func(context.Context, int64, DefectDraftReport) (int64, bool, error) { return 1, true, nil }
	ex.ReviewMode = true
	if _, err := ex.Run(ExecInput{
		Ctx:         WithPipelineID(context.Background(), 42),
		Worktree:    "/tmp/wt",
		ReviewRunID: 88,
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if spec.Permission.Mode != config.ModeReadOnly {
		t.Fatalf("permission mode = %q, want readOnly", spec.Permission.Mode)
	}
	if len(spec.Permission.Rules.Allow) != 1 || spec.Permission.Rules.Allow[0] != defectDraftToolName {
		t.Fatalf("allow rules = %v, want [%s]", spec.Permission.Rules.Allow, defectDraftToolName)
	}
	var found bool
	for _, d := range spec.Tools {
		if d.Tool != nil && d.Tool.Name() == defectDraftToolName {
			found = true
			if d.Category != wocatools.CatWrite {
				t.Fatalf("draft tool category = %v, want CatWrite", d.Category)
			}
		}
	}
	if !found {
		t.Fatalf("draft host tool not registered: %+v", spec.Tools)
	}
}

func TestWocaExecutorOmitsDraftToolOnCodingRun(t *testing.T) {
	ex, spec := captureSpecExecutor(defectResultSession())
	ex.DefectDraftSink = func(context.Context, int64, DefectDraftReport) (int64, bool, error) { return 1, true, nil }
	if _, err := ex.Run(ExecInput{
		Ctx:      WithPipelineID(context.Background(), 42),
		Worktree: "/tmp/wt",
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(spec.Tools) != 1 {
		t.Fatalf("coding run registered %d tools, want 1", len(spec.Tools))
	}
	if spec.Permission.Mode != config.ModeAcceptEdits {
		t.Fatalf("coding run mode = %q, want acceptEdits", spec.Permission.Mode)
	}
}

func TestWocaDraftToolRealEngineAssembly(t *testing.T) {
	spec := engine.AgentSpec{
		Name:   "sentia-agent",
		Model:  engine.ModelSpec{Provider: "openai", Name: "probe-model"},
		Prompt: engine.StaticPrompt("system"),
		Tools: []engine.ToolDecl{
			engine.UseBuiltin(),
			engine.HostTool(buildDefectDraftTool(func(context.Context, int64, DefectDraftReport) (int64, bool, error) {
				return 1, true, nil
			}, 9), wocatools.CatWrite),
		},
		Permission: engine.PermissionSpec{
			Mode:  config.ModeReadOnly,
			Rules: permissions.Rules{Allow: []string{defectDraftToolName}},
		},
		Limits:  engine.LimitsSpec{MaxTurns: 10},
		Memory:  engine.MemorySpec{Disabled: true},
		Workdir: t.TempDir(),
	}
	sess, err := buildWocaSession(context.Background(), spec)
	if err != nil {
		t.Fatalf("real review-mode assembly failed: %v", err)
	}
	defer sess.Close()
}
