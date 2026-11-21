// tools_approval.go: the approval-guidance entry — the "who should the user ask"
// half of the flagship flow. Readonly: it never performs or forwards an approval
// (PM red line: the agent never approves on anyone's behalf); it names the holders
// so the model can guide the user to a human.
package agenttools

import (
	"context"
	"fmt"
	"strings"

	"github.com/projanvil/langchain-golang/core/schema"
)

func approvalEntries() []Entry {
	return []Entry{
		{
			Name:        "sentia_guide_approval",
			Description: "Find out who holds a permission or gate in a project and whether the current user does: pass the action (e.g. feature:write, defect:write, gate:confirm) and the project (key, or a feature key to derive it). Use it when an operation was denied or the user asks \"who can approve this\" — then guide the user to one of the named holders. Never claim you can approve yourself.",
			Action:      "feature:read",
			Risk:        RiskReadonly,
			Schema: schema.Object(map[string]schema.Schema{
				"action":      schema.String("the action to look up, e.g. feature:write | defect:write | gate:confirm"),
				"project_key": schema.String("project key, e.g. P0001 (alternative to feature_key)"),
				"feature_key": schema.String("feature key to derive the project from, e.g. F0007"),
			}, "action"),
			Run: runGuideApproval,
		},
	}
}

func runGuideApproval(_ context.Context, d *Deps, args map[string]any) (Result, error) {
	action := strings.TrimSpace(argString(args, "action"))
	if action == "" {
		return Result{Content: "action must not be empty (e.g. feature:write)"}, nil
	}
	projectID := resolveProjectID(d, args)
	if projectID == 0 {
		return Result{Content: "a project is required: pass project_key or feature_key"}, nil
	}
	granted := d.St.AllowedWithProject(d.User, action, projectID)
	holders := d.St.WhoCan(action, projectID, 5)

	pkey := argString(args, "project_key")
	if pkey == "" {
		if fk := argString(args, "feature_key"); fk != "" {
			if f, err := d.St.FeatureByKey(fk); err == nil {
				if p, perr := d.St.GetProject(f.ProjectID); perr == nil {
					pkey = p.Key
				}
			}
		}
	}

	card := PermissionCard{Kind: "permission", Action: action, Project: pkey, Granted: granted, Holders: holders}
	var sb strings.Builder
	if granted {
		fmt.Fprintf(&sb, "the current user already holds %s in this project", action)
	} else {
		fmt.Fprintf(&sb, "the current user does NOT hold %s in this project", action)
	}
	if len(holders) == 0 {
		sb.WriteString("; no project member holds it either — suggest contacting the project owner or a system administrator.")
	} else {
		sb.WriteString(". Holders: ")
		for i, h := range holders {
			if i > 0 {
				sb.WriteString(", ")
			}
			fmt.Fprintf(&sb, "%s (%s)", h.Name, h.Via)
		}
		sb.WriteString(". Guide the user to contact one of them; do not retry the denied operation.")
	}
	return Result{Content: sb.String(), Card: card}, nil
}
