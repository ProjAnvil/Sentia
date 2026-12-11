// woca_assembly_test.go: real-engine smoke test. The fake sessions used by
// the executor tests never call AgentSpec.Compile, so this test proves the
// production tool plan (builtin layer + a CatWrite host tool) actually
// assembles under engine v0.3.0.
package agent

import (
	"context"
	"testing"

	"github.com/projanvil/woca/engine"
	"github.com/projanvil/woca/engine/config"
	wocatools "github.com/projanvil/woca/engine/tools"
)

func TestWocaDefectToolRealEngineAssembly(t *testing.T) {
	spec := engine.AgentSpec{
		Name:   "sentia-agent",
		Model:  engine.ModelSpec{Provider: "openai", Name: "probe-model"},
		Prompt: engine.StaticPrompt("system"),
		Tools: []engine.ToolDecl{
			engine.UseBuiltin(),
			engine.HostTool(buildDefectTool(func(context.Context, int64, DefectDraft) (string, error) {
				return "DF0001", nil
			}, 1), wocatools.CatWrite),
		},
		Permission: engine.PermissionSpec{Mode: config.ModeAcceptEdits},
		Limits:     engine.LimitsSpec{MaxTurns: 10},
		Memory:     engine.MemorySpec{Disabled: true},
		Workdir:    t.TempDir(),
	}
	sess, err := buildWocaSession(context.Background(), spec)
	if err != nil {
		t.Fatalf("real assembly failed: %v", err)
	}
	defer sess.Close()
	if sess.ID() == "" {
		t.Fatal("session ID is empty after real assembly")
	}
}
