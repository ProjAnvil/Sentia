// tools_workflow.go: the flagship composite tools (S2) — Anthropic's "consolidate the
// workflow, not the API" rule applied: plan_workflow_run assembles the whole preview
// (feature resolution + PRD source + what will be created) without writing anything;
// start_workflow_run performs the confirmed execution (PRD document + run + engine kick),
// one tool call where a REST wrapper would need three.
package agenttools

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/projanvil/langchain-golang/core/schema"

	"sentia/internal/model"
	"sentia/internal/store"
)

func workflowEntries() []Entry {
	return []Entry{
		{
			Name:        "sentia_plan_workflow_run",
			Description: "Assemble the preview of a workflow run for a feature WITHOUT writing anything: resolves the feature, reads the attached PRD source (a chat attachment id or inline text), and reports what a confirmed start would create. Always call this before sentia_start_workflow_run so the user can review.",
			Action:      "feature:read",
			Risk:        RiskReadonly,
			Schema: schema.Object(map[string]schema.Schema{
				"feature_key":   schema.String("feature key, e.g. F0007 (required)"),
				"attachment_id": schema.Integer("id of a chat attachment carrying the PRD text (optional)"),
				"prd_text":      schema.String("inline PRD text when no attachment is used (optional)"),
			}, "feature_key"),
			Run: runPlanWorkflowRun,
		},
		{
			Name:        "sentia_start_workflow_run",
			Description: "Start a workflow run for a feature after the user confirms: registers the PRD text as the feature's PRD document (when provided) and creates run B1..B8. Requires feature:write. Always show the plan (sentia_plan_workflow_run) and let the user confirm first.",
			Action:      "feature:write",
			Scope:       ScopeProject,
			ProjectArg:  "project_id",
			Risk:        RiskWrite,
			AuditVerb:   "agent.workflow.start",
			Schema: schema.Object(map[string]schema.Schema{
				"feature_key":   schema.String("feature key, e.g. F0007 (required)"),
				"attachment_id": schema.Integer("id of a chat attachment carrying the PRD text (optional)"),
				"prd_text":      schema.String("inline PRD text when no attachment is used (optional)"),
			}, "feature_key"),
			Run: runStartWorkflowRun,
		},
	}
}

// prdSource resolves the PRD text for the run: the attachment wins, inline text is the
// fallback. Attachments are read through the store by id (uploaded via POST /api/chat/attachments).
func prdSource(d *Deps, args map[string]any) (string, string, bool) {
	if id := argInt(args, "attachment_id", 0); id > 0 {
		var att model.ChatAttachment
		if err := d.St.DB().First(&att, id).Error; err == nil && att.Text != "" {
			return att.Text, att.Name, true
		}
	}
	if t := strings.TrimSpace(argString(args, "prd_text")); t != "" {
		return t, "chat-prd.md", true
	}
	return "", "", false
}

func runPlanWorkflowRun(_ context.Context, d *Deps, args map[string]any) (Result, error) {
	key := strings.TrimSpace(argString(args, "feature_key"))
	if key == "" {
		return Result{Content: "feature_key must not be empty; use sentia_search_entities or ask the user"}, nil
	}
	f, err := d.St.FeatureByKey(key)
	if err != nil {
		return Result{Content: fmt.Sprintf("feature %s not found; check the key or create the feature first (sentia_create_feature)", key)}, nil
	}
	text, name, hasPRD := prdSource(d, args)
	preview := map[string]any{
		"kind":          "plan",
		"feature_key":   f.Key,
		"feature_title": f.Title,
		"feature_state": f.State,
		"prd_source":    "",
		"prd_chars":     0,
		"will_create":   "workflow run B1..B8 (template pins frozen at creation)",
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "plan for %s %s (state %s):", f.Key, f.Title, f.State)
	if hasPRD {
		preview["prd_source"] = name
		preview["prd_chars"] = len([]rune(text))
		fmt.Fprintf(&sb, " PRD %q (%d chars) will be registered as the feature's PRD document;", name, len([]rune(text)))
	} else {
		fmt.Fprintf(&sb, " no PRD source given (the run starts from the feature description alone);")
	}
	sb.WriteString(" a confirmed start creates run B1..B8 with the default template pins and kicks the engine.")
	// Permission precheck so the user learns BEFORE confirming that they cannot start.
	if !d.St.AllowedWithProject(d.User, "feature:write", f.ProjectID) {
		res := denyResult(d, "feature:write", f.ProjectID)
		res.Content = "PLAN_OK but the current user cannot start it — " + res.Content
		if card, ok := res.Card.(PermissionCard); ok {
			card.Hint = fmt.Sprintf("starting a run for %s requires feature:write", f.Key)
			res.Card = card
		}
		return res, nil
	}
	return Result{Content: sb.String(), Card: preview}, nil
}

func runStartWorkflowRun(ctx context.Context, d *Deps, args map[string]any) (Result, error) {
	key := strings.TrimSpace(argString(args, "feature_key"))
	if key == "" {
		return Result{Content: "feature_key must not be empty"}, nil
	}
	f, err := d.St.FeatureByKey(key)
	if err != nil {
		return Result{Content: fmt.Sprintf("feature %s not found; check the key", key)}, nil
	}

	if text, name, hasPRD := prdSource(d, args); hasPRD {
		sum := sha256.Sum256([]byte(text))
		sha := hex.EncodeToString(sum[:])
		if existing, herr := d.St.FindPRDDocByHash(f.ID, sha); herr != nil || existing == nil {
			doc := &model.PRDDocument{
				FeatureID: f.ID, OriginalName: name, Ext: ".md", MimeType: "text/markdown",
				Size: int64(len(text)), SHA256: sha, Source: "chat",
				Status: "ready", ParsedMarkdown: text,
				Chars: len([]rune(text)), CreatedBy: d.User.Name,
			}
			if err := d.St.CreatePRDDocument(doc); err != nil {
				return Result{Content: "PRD document registration failed: " + err.Error()}, nil
			}
			d.St.IndexEntity(store.ChunkSource{
				EntityType: "prd", EntityID: doc.ID,
				Title: "PRD: " + doc.OriginalName, Text: doc.ParsedMarkdown,
			})
		}
	}

	run, err := d.St.CreateRun(f.ID, 0, d.User.Name)
	if err != nil {
		return Result{Content: "workflow run creation failed: " + err.Error()}, nil
	}
	if d.KickRun != nil {
		if kerr := d.KickRun(ctx, run.ID); kerr != nil {
			return Result{
				Content: fmt.Sprintf("run %s created but the engine failed to start it: %s (it can be resumed from the workflow page)", run.Key, kerr.Error()),
				Card:    EntityCard{Kind: "run", Key: run.Key, ID: run.ID, Title: f.Title},
			}, nil
		}
	}
	return Result{
		Content: fmt.Sprintf("workflow run %s started for %s %s (current node B1). Tell the user they can follow it from the card or the workflows page.", run.Key, f.Key, f.Title),
		Card:    EntityCard{Kind: "run", Key: run.Key, ID: run.ID, Title: f.Title},
	}, nil
}
