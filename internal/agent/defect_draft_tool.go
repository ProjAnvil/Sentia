// defect_draft_tool.go exposes topic-level defect drafting as a woca host
// tool for the review agent. It is separate from defect_tool.go: the coding
// agent registers formal defects, the review agent only creates drafts that
// a human must confirm. One draft is one topic and carries an array of
// evidence items, so a finding can span multiple files and code ranges.
package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/projanvil/langchain-golang/core/schema"
	coretools "github.com/projanvil/langchain-golang/core/tools"
)

// defectDraftToolName is the tool name the model sees inside a review run.
const defectDraftToolName = "sentia_draft_defect"

// DefectEvidence is one scanner hit or code range supporting a draft.
type DefectEvidence struct {
	FileLine string `json:"file_line"`
	RuleID   string `json:"rule_id"`
	Snippet  string `json:"snippet"`
}

// DefectDraftReport is one topic found by the review agent.
type DefectDraftReport struct {
	Title       string
	Severity    string
	Description string
	Evidence    []DefectEvidence
}

// DefectDraftSink persists one draft and returns (id, created, error).
type DefectDraftSink func(ctx context.Context, reviewRunID int64, r DefectDraftReport) (int64, bool, error)

// DefectDraftStore is the narrow store contract the recorder needs.
// *store.Store satisfies it implicitly; the agent package never imports store.
type DefectDraftStore interface {
	CreateDefectDraft(reviewRunID, pipelineID int64, title, severity, description, evidenceJSON string) (int64, bool, error)
}

// NewDefectDraftSink adapts a DefectDraftStore into a DefectDraftSink.
// pipelineID is bound at wiring time so the tool needs only reviewRunID.
func NewDefectDraftSink(st DefectDraftStore, pipelineID int64) DefectDraftSink {
	if st == nil {
		return nil
	}
	return func(_ context.Context, reviewRunID int64, r DefectDraftReport) (int64, bool, error) {
		raw, err := json.Marshal(r.Evidence)
		if err != nil {
			return 0, false, err
		}
		return st.CreateDefectDraft(reviewRunID, pipelineID, r.Title, r.Severity, r.Description, string(raw))
	}
}

// defectDraftToolSchema declares the model-facing arguments. evidence is a
// JSON array of objects; the engine forwards it verbatim.
func defectDraftToolSchema() schema.Schema {
	return schema.Object(map[string]schema.Schema{
		"title":       schema.String("short topic title (required, non-empty); one topic per draft"),
		"severity":    schema.String("blocker | major | minor (default major)"),
		"description": schema.String("why this topic is a defect; link the affected files and code ranges"),
		"evidence": schema.Schema{
			"type":        "array",
			"description": "one or more evidence items across files (required, non-empty)",
			"items": schema.Object(map[string]schema.Schema{
				"file_line": schema.String("path:line, e.g. internal/agent/woca.go:125"),
				"rule_id":   schema.String("scanner rule, or llm:<category>"),
				"snippet":   schema.String("structured scanner output fragment"),
			}, "file_line"),
		},
		// Only title is schema-required: coretools.Func.Invoke rejects a missing
		// required field with an error before this tool's own handler runs.
		// Evidence stays optional in the schema so the handler can return
		// actionable text instead, preserving "a tool never throws".
	}, "title")
}

// buildDefectDraftTool builds the woca host tool. reviewRunID is bound at
// assembly time. The tool never returns an error: failures become actionable
// text so one bad report cannot abort the review turn.
func buildDefectDraftTool(sink DefectDraftSink, reviewRunID int64) coretools.Tool {
	tool, err := coretools.NewFunc(
		defectDraftToolName,
		"Create a defect DRAFT for one topic found during this review. "+
			"A topic can span multiple files and code ranges: put every supporting location in the evidence array. "+
			"A human confirms the draft before it becomes a formal defect. "+
			"Do not create a second draft for the same title in one run; repeat reports merge their evidence. "+
			"Do not report a finding without evidence.",
		defectDraftToolSchema(),
		func(ctx context.Context, args map[string]any) (coretools.Result, error) {
			r := DefectDraftReport{
				Title:       strings.TrimSpace(defectArg(args, "title")),
				Severity:    defectArg(args, "severity"),
				Description: defectArg(args, "description"),
				Evidence:    defectEvidenceArg(args),
			}
			if r.Title == "" {
				return coretools.Result{Content: "title must not be empty: name the topic in one short sentence and call this tool again."}, nil
			}
			if len(r.Evidence) == 0 {
				return coretools.Result{Content: "evidence must contain at least one item: add file_line and rule_id for each affected location, then call again. Unverified findings are rejected."}, nil
			}
			if sink == nil {
				return coretools.Result{Content: "defect draft failed: no draft store is wired for this run. Continue the review and mention the finding in your final summary."}, nil
			}
			id, created, err := sink(ctx, reviewRunID, r)
			if err != nil {
				return coretools.Result{Content: fmt.Sprintf("defect draft failed: %s. Do not retry the same title; continue the review and mention the finding in your final summary.", err)}, nil
			}
			if !created {
				return coretools.Result{Content: fmt.Sprintf("defect draft %d already exists for this topic; the new evidence was merged into it. Continue the review.", id)}, nil
			}
			return coretools.Result{Content: fmt.Sprintf("defect draft %d created for topic %q; a human must confirm it. Do not create a second draft for the same title.", id, r.Title)}, nil
		},
	)
	if err != nil {
		panic(fmt.Sprintf("agent: defect draft tool failed to build: %v", err))
	}
	return tool
}

// defectEvidenceArg reads the evidence array. Both decoded JSON shapes
// ([]any of maps) and directly injected []map[string]any are accepted.
func defectEvidenceArg(args map[string]any) []DefectEvidence {
	raw, ok := args["evidence"]
	if !ok || raw == nil {
		return nil
	}
	switch v := raw.(type) {
	case []any:
		out := make([]DefectEvidence, 0, len(v))
		for _, item := range v {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			out = append(out, evidenceFromMap(m))
		}
		return out
	case []map[string]any:
		out := make([]DefectEvidence, 0, len(v))
		for _, m := range v {
			out = append(out, evidenceFromMap(m))
		}
		return out
	case []DefectEvidence:
		return v
	default:
		return nil
	}
}

func evidenceFromMap(m map[string]any) DefectEvidence {
	str := func(key string) string {
		if v, ok := m[key].(string); ok {
			return v
		}
		return ""
	}
	return DefectEvidence{FileLine: str("file_line"), RuleID: str("rule_id"), Snippet: str("snippet")}
}
