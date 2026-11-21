// tools_confirm.go: the confirmation-request entry — the v2 write flow (2026-11-21
// revision). RiskWrite entries are never exposed to the model graph: the model asks
// through this READONLY tool, the turn ends with a ConfirmCard, and the server
// executes the real entry via RunGuarded only after the user approves. Pause/resume
// therefore needs no graph checkpointer at all — pending confirmations live in
// ChatMessage.Events and the resume is stateless (execute + seeded follow-up turn).
package agenttools

import (
	"context"
	"fmt"

	"github.com/projanvil/langchain-golang/core/schema"
)

// ConfirmCardPayload is the structured payload the chat UI renders as a ConfirmCard;
// chatbot turns it into the SSE confirmation_request event.
type ConfirmCardPayload struct {
	Kind    string         `json:"kind"` // "confirm"
	Actions []ConfirmEntry `json:"actions"`
}

// ConfirmEntry is one pending write: the manifest entry name and its arguments.
type ConfirmEntry struct {
	Name    string         `json:"name"`
	Args    map[string]any `json:"args"`
	Summary string         `json:"summary,omitempty"`
}

func confirmEntries() []Entry {
	return []Entry{
		{
			Name:        "sentia_request_write",
			Description: "Request a platform WRITE operation for the user's confirmation (the only way to perform writes). Pass the operation name (one of: " + writeEntryNames() + ") and its arguments. The system shows the user a confirmation card; after they approve, the operation executes and you receive its result in a follow-up. NEVER claim the operation succeeded before you see its result. If you have several writes to request, call this tool once per operation.",
			Action:      "",
			Risk:        RiskReadonly,
			Schema: schema.Object(map[string]schema.Schema{
				"operation": schema.String("the write operation name, e.g. sentia_create_feature"),
				"args":      schema.Schema{"type": "object", "description": "the write operation's arguments object, e.g. {\"project_key\":\"P0001\",\"title\":\"...\"}"},
			}, "operation"),
			Run: runRequestWrite,
		},
	}
}

// writeEntryNames lists the RiskWrite entries WITHOUT calling Registry (the
// confirm entry's description is built eagerly — Registry → confirmEntries →
// here must not recurse).
func writeEntryNames() string {
	names := ""
	for _, e := range append(writeEntries(), workflowEntries()...) {
		if e.Risk == RiskWrite {
			if names != "" {
				names += ", "
			}
			names += e.Name
		}
	}
	return names
}

func runRequestWrite(ctx context.Context, d *Deps, args map[string]any) (Result, error) {
	// args arrive schema-shaped: the nested object stays a map.
	operation, _ := args["operation"].(string)
	var entry *Entry
	for i, e := range Registry() {
		if e.Name == operation {
			entry = &Registry()[i]
			break
		}
	}
	if entry == nil || entry.Risk != RiskWrite {
		return Result{Content: fmt.Sprintf("unknown write operation %q — call sentia_request_write with one of the listed operations", operation)}, nil
	}
	inner, _ := args["args"].(map[string]any)
	if inner == nil {
		inner = map[string]any{}
	}
	// Policy gate (agent-tools spec §12): deny refuses outright; allow executes
	// inline right here (audited, budgeted, live tool events through d.Events);
	// ask (the write default) continues to the confirmation card below.
	switch PolicyFor(d, *entry) {
	case PolicyDeny:
		return Result{Content: fmt.Sprintf("DISABLED_BY_POLICY: %s is disabled in the user's chat permission settings — do not retry; tell the user they can re-enable it on the chat page", entry.Name)}, nil
	case PolicyAllow:
		if d.Events != nil {
			d.Events.ToolStart(entry.Name, inner)
		}
		res, denied := RunGuarded(ctx, *entry, d, inner)
		if d.Events != nil {
			d.Events.ToolEnd(entry.Name, res, denied)
		}
		res.Content = "EXECUTED (auto-allowed by policy): " + res.Content
		return res, nil
	}
	// RBAC pre-check: an unauthorized user must never be asked to confirm
	// (denial before consent — the card is never a bait).
	if !authorize(d, *entry, inner) {
		// Same denial semantics as the guard: audit rbac.denied via=agent.
		if d.St != nil {
			d.St.AuditVia(userID(d), userName(d), "rbac.denied", "agent_tool", 0,
				fmt.Sprintf("tool=%s action=%s", entry.Name, entry.Action), "agent", d.RequestID)
		}
		res := denyResult(d, entry.Action, resolveProjectID(d, inner))
		res.Content = "REQUEST_REJECTED: " + res.Content
		return res, nil
	}
	summary := entry.Description
	return Result{
		Content: fmt.Sprintf("CONFIRMATION_REQUIRED: %s — tell the user a confirmation card is shown and wait; you will receive the result after they decide.", entry.Name),
		Card: ConfirmCardPayload{Kind: "confirm", Actions: []ConfirmEntry{{
			Name: entry.Name, Args: inner, Summary: summary,
		}}},
	}, nil
}
