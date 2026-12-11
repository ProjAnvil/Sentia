// defect_tool.go exposes defect registration as a woca engine host tool for
// the coding agent. It is deliberately separate from the chat-layer manifest
// (internal/agenttools): an unattended coding pipeline has no chat user, no
// HITL confirmation surface, and no per-turn write budget. Instead the runner
// binds the dispatch identity at assembly time and the sink writes on behalf
// of the pipeline itself.
package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/projanvil/langchain-golang/core/schema"
	coretools "github.com/projanvil/langchain-golang/core/tools"
)

// defectToolName is the tool name the model sees inside a coding run.
const defectToolName = "sentia_report_defect"

// DefectDraft is one defect report emitted by the coding agent.
type DefectDraft struct {
	Title         string
	Severity      string
	Description   string
	Steps         string
	Expected      string
	Preconditions string
}

// DefectSink persists one defect report for a pipeline and returns its human
// key (e.g. DF0007). A nil sink means the tool is not registered at all.
type DefectSink func(ctx context.Context, pipelineID int64, d DefectDraft) (string, error)

// DefectStore is the narrow store contract the recorder needs. *store.Store
// satisfies it implicitly, so the agent package never imports the store.
type DefectStore interface {
	CreateAgentDefect(pipelineID int64, title, severity, description, steps, expected, preconditions string) (string, error)
}

// NewDefectSink adapts a DefectStore into a DefectSink. A nil store yields a
// nil sink, which makes the executor omit the host tool.
func NewDefectSink(st DefectStore) DefectSink {
	if st == nil {
		return nil
	}
	return func(_ context.Context, pipelineID int64, d DefectDraft) (string, error) {
		return st.CreateAgentDefect(pipelineID, d.Title, d.Severity, d.Description, d.Steps, d.Expected, d.Preconditions)
	}
}

// defectToolSchema declares the model-facing arguments. All fields are
// strings: the engine forwards them verbatim and the store validates.
func defectToolSchema() schema.Schema {
	return schema.Object(map[string]schema.Schema{
		"title":         schema.String("short defect title (required, non-empty)"),
		"severity":      schema.String("blocker | major | minor (default major)"),
		"description":   schema.String("what is wrong and why it matters"),
		"steps":         schema.String("reproduction or detection steps, one per line"),
		"expected":      schema.String("expected behavior or invariant that is violated"),
		"preconditions": schema.String("environment, command output, or file:line evidence"),
	}, "title")
}

// buildDefectTool builds the woca host tool. pipelineID is bound at assembly
// time so the sink never depends on context propagation inside the engine.
// The tool never returns an error: failures become actionable text so one bad
// report cannot abort the coding turn (same rule as the chat-layer manifest).
func buildDefectTool(sink DefectSink, pipelineID int64) coretools.Tool {
	tool, err := coretools.NewFunc(
		defectToolName,
		"Register a defect discovered while implementing or reviewing this task. "+
			"Use it for a concrete bug, security vulnerability, data race, or concurrency flaw. "+
			"The defect is anchored to this pipeline's feature and repository. "+
			"Returns the defect key, e.g. DF0007. Do not report the same title twice in one run.",
		defectToolSchema(),
		func(ctx context.Context, args map[string]any) (coretools.Result, error) {
			d := DefectDraft{
				Title:         strings.TrimSpace(defectArg(args, "title")),
				Severity:      defectArg(args, "severity"),
				Description:   defectArg(args, "description"),
				Steps:         defectArg(args, "steps"),
				Expected:      defectArg(args, "expected"),
				Preconditions: defectArg(args, "preconditions"),
			}
			if d.Title == "" {
				return coretools.Result{Content: "title must not be empty: describe the defect in one short sentence and call this tool again."}, nil
			}
			if sink == nil {
				return coretools.Result{Content: "defect registration failed: no defect store is wired for this run. Continue the task and mention the finding in your final summary."}, nil
			}
			key, err := sink(ctx, pipelineID, d)
			if err != nil {
				return coretools.Result{Content: fmt.Sprintf("defect registration failed: %s. Do not retry the same title; continue the task and mention the finding in your final summary.", err)}, nil
			}
			return coretools.Result{Content: fmt.Sprintf("defect registered: %s %q (status open). Continue the task; do not register the same title again.", key, d.Title)}, nil
		},
	)
	if err != nil {
		// The schema is a compile-time constant; a malformed one is a
		// programming error, surfaced at first assembly rather than at call time.
		panic(fmt.Sprintf("agent: defect tool failed to build: %v", err))
	}
	return tool
}

// defectArg reads one string argument. Non-string values are ignored: the
// declared schema is string-only, so this is a defensive JSON-decode guard.
func defectArg(args map[string]any, key string) string {
	if v, ok := args[key].(string); ok {
		return v
	}
	return ""
}
