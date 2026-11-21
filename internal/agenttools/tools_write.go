// tools_write.go: the low-risk write entries (S1). Every one is RiskWrite — the HITL
// interrupt middleware pauses the run for approve/reject BEFORE the handler executes
// (internal/chatbot wires HITLConfig), the guard layer re-checks RBAC and decrements
// the per-turn write budget, and the audit row lands with Via=agent.
package agenttools

import (
	"context"
	"fmt"
	"strings"

	"github.com/projanvil/langchain-golang/core/schema"

	"sentia/internal/model"
)

func writeEntries() []Entry {
	return []Entry{
		{
			Name:        "sentia_create_feature",
			Description: "Create a feature draft in a project (requires feature:write; asks the user for confirmation first). Returns the new feature key, e.g. F0012.",
			Action:      "feature:write",
			Scope:       ScopeProject,
			ProjectArg:  "project_id",
			Risk:        RiskWrite,
			AuditVerb:   "agent.feature.create",
			Schema: schema.Object(map[string]schema.Schema{
				"project_key": schema.String("project key, e.g. P0001 (alternative to project_id)"),
				"title":       schema.String("feature title (required, non-empty)"),
				"description": schema.String("one-paragraph description of the feature"),
			}, "title"),
			Run: runCreateFeature,
		},
		{
			Name:        "sentia_create_defect",
			Description: "Register a defect (requires defect:write; asks the user for confirmation first). Anchor it to a feature when known. Returns the defect key, e.g. DF0007.",
			Action:      "defect:write",
			Scope:       ScopeProject,
			ProjectArg:  "project_id",
			Risk:        RiskWrite,
			AuditVerb:   "agent.defect.create",
			Schema: schema.Object(map[string]schema.Schema{
				"title":       schema.String("defect title (required, non-empty)"),
				"severity":    schema.String("blocker | major | minor (default minor)"),
				"feature_key": schema.String("feature key the defect belongs to, e.g. F0007 (optional but recommended)"),
				"description": schema.String("what went wrong"),
				"steps":       schema.String("reproduction steps, one per line"),
				"expected":    schema.String("expected behavior"),
			}, "title"),
			Run: runCreateDefect,
		},
	}
}

func runCreateFeature(_ context.Context, d *Deps, args map[string]any) (Result, error) {
	title := strings.TrimSpace(argString(args, "title"))
	if title == "" {
		return Result{Content: "title must not be empty"}, nil
	}
	projectID := resolveProjectID(d, args)
	if projectID == 0 {
		return Result{Content: "a target project is required: pass project_key (e.g. P0001) or project_id; use sentia_search_entities or ask the user when unclear"}, nil
	}
	f := &model.Feature{
		ProjectID: projectID, Title: title, State: "draft",
		Description: argString(args, "description"), CreatedBy: d.User.Name,
	}
	if err := d.St.CreateFeature(f); err != nil {
		return Result{Content: "feature creation failed: " + err.Error()}, nil
	}
	return Result{
		Content: fmt.Sprintf("feature created: %s %s (state draft, project P%04d). Tell the user they can open it from the card.", f.Key, f.Title, projectID),
		Card:    EntityCard{Kind: "feature", Key: f.Key, ID: f.ID, Title: f.Title},
	}, nil
}

func runCreateDefect(_ context.Context, d *Deps, args map[string]any) (Result, error) {
	title := strings.TrimSpace(argString(args, "title"))
	if title == "" {
		return Result{Content: "title must not be empty"}, nil
	}
	severity := argString(args, "severity")
	switch severity {
	case "blocker", "major", "minor":
	case "":
		severity = "minor"
	default:
		return Result{Content: "severity must be blocker | major | minor"}, nil
	}
	defect := &model.Defect{
		Title: title, Severity: severity, Status: "open", Source: "manual",
		Description: argString(args, "description"),
		Steps:       argString(args, "steps"),
		Expected:    argString(args, "expected"),
		CreatedBy:   d.User.Name,
	}
	if fk := strings.TrimSpace(argString(args, "feature_key")); fk != "" {
		f, err := d.St.FeatureByKey(fk)
		if err != nil {
			return Result{Content: fmt.Sprintf("feature %s not found; register the defect without the anchor or check the key", fk)}, nil
		}
		defect.FeatureID = f.ID
	}
	if err := d.St.CreateDefect(defect); err != nil {
		return Result{Content: "defect creation failed: " + err.Error()}, nil
	}
	return Result{
		Content: fmt.Sprintf("defect created: %s %s (severity %s, status open). Tell the user they can open it from the card.", defect.Key, defect.Title, severity),
		Card:    EntityCard{Kind: "defect", Key: defect.Key, ID: defect.ID, Title: defect.Title},
	}, nil
}
