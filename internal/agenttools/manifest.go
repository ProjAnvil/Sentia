// Package agenttools is the single-source tool manifest of the chat agent layer
// (agent-tools spec 2026-11-21, option D): every platform operation the agent may
// perform is declared here once — JSON schema, required RBAC action and its scope,
// risk tier (which drives the HITL confirmation policy and the MCP annotations),
// the audit verb, and the handler that calls the store/service layer directly with
// the acting user as principal. Two projections consume the same registry:
//
//  1. the in-process chat agent (internal/chatbot builds coretools.Tool values with
//     authorization + audit + the write budget baked in, wrapped by the HITL
//     interrupt middleware for RiskWrite entries);
//  2. the /mcp surface (internal/server/mcpserver.go projects RiskReadonly entries
//     as MCP tools with annotations).
//
// Tool boundaries follow Anthropic's "writing effective tools for agents": workflow-
// oriented composite tools (plan_workflow_run, guide_approval), search over listing,
// model-ready responses (keys + titles, never bare ids), and actionable error text
// returned as results — a tool never throws.
package agenttools

import (
	"context"
	"fmt"

	"github.com/ProjAnvil/kbcli/engine"
	"github.com/projanvil/langchain-golang/core/schema"

	"sentia/internal/graph"
	"sentia/internal/model"
	"sentia/internal/store"
)

// Risk is the side-effect tier of an entry. RiskReadonly tools run without
// confirmation; RiskWrite tools pause on the HITL interrupt middleware before
// executing (approve/reject), and are never projected to /mcp in v1 (external
// clients have no confirmation surface — the draft-upsert precedent is the only
// acceptable external write shape and none of the v1 writes are draft-shaped).
type Risk string

const (
	RiskReadonly Risk = "readonly"
	RiskWrite    Risk = "write"
)

// ActionScope says how the entry's RBAC action is decided.
type ActionScope string

const (
	// ScopeGlobal: the action is decided by the global matrix only (require()).
	ScopeGlobal ActionScope = "global"
	// ScopeProject: the action may also come from the project overlay; the project id
	// is resolved from the args via the ProjectArg field (feature_key / project_key
	// style args are resolved by the handler before the check).
	ScopeProject ActionScope = "project"
)

// Entry is one manifest declaration.
type Entry struct {
	Name        string
	Description string
	Action      string      // RBAC action; empty = no extra check beyond chat:use (group-filtered retrieval)
	Scope       ActionScope // how Action is decided (ScopeGlobal default)
	ProjectArg  string      // args field carrying the project id for ScopeProject ("" = none)
	Risk        Risk
	AuditVerb   string // audit action for successful writes ("" = no audit row)
	Schema      schema.Schema
	Run         func(ctx context.Context, d *Deps, args map[string]any) (Result, error)
}

// Result is what a tool returns: Content is the model-facing text (kept compact and
// actionable — errors are results, never exceptions), Card is the optional structured
// payload the chat UI renders (entity cards, permission guidance, run previews).
type Result struct {
	Content string `json:"content"`
	Card    any    `json:"card,omitempty"`
	// Denied marks an RBAC refusal (drives the red tool row and mirrors the
	// guard's own denial path; set by denyResult and the request-write precheck).
	Denied bool `json:"-"`
}

// EntityCard links to a created/read entity (card-as-entry point, shareable ?focus= URLs).
type EntityCard struct {
	Kind  string `json:"kind"` // feature | defect | run | …
	Key   string `json:"key"`  // human key (F0001…), "" when the entity has none
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

// PermissionCard is the "who can approve / who holds the action" guidance payload.
type PermissionCard struct {
	Kind    string              `json:"kind"` // "permission"
	Action  string              `json:"action"`
	Project string              `json:"project"` // project key, "" when not project-bound
	Granted bool                `json:"granted"` // does the acting user hold it
	Holders []store.WhoCanEntry `json:"holders,omitempty"`
	Hint    string              `json:"hint,omitempty"` // model-written next-step sentence
}

// Deps carries the per-turn runtime into every handler. User is the acting principal
// (the chat session owner); every store access the handler makes is on their behalf.
type Deps struct {
	St        *store.Store
	User      *model.User
	Graph     *graph.Graph
	SessionID int64
	RequestID string
	// KickRun starts a freshly created workflow run (wired from the server's engine;
	// nil = no-op, tests leave it nil).
	KickRun func(ctx context.Context, runID int64) error
	// WritesLeft is the remaining write budget of the turn (PM red line: <=10 write
	// executions per turn). The builder decrements it after each confirmed write.
	WritesLeft *int
	// Events is the live SSE surface (nullable): policy-allow inline executions
	// emit their own tool_start/tool_end through it, same as graph-run tools.
	Events Events
	// KB is the injected retrieval seam (nil = actionable tool failure).
	KB KBSearcher
	// ProjectID selects the knowledge bases searched in this turn. Zero means
	// no project was selected; the handler fails rather than guessing.
	ProjectID int64
	// StorageRoot is the effective storage root of this turn (storage.dataDir wins).
	StorageRoot string
	SCVHome     string // <startup DataDir>/scv, independent of StorageRoot
	// Language is an engine.Lang value ("zh" or "en") from the chat request's locale.
	Language string
	// Ledger keeps evidence numbers stable across searches in one turn.
	Ledger *engine.Ledger
}

// Events is the SSE emission surface the tool builder reports through.
type Events interface {
	ToolStart(name string, args map[string]any)
	ToolEnd(name string, res Result, denied bool)
}

// Registry returns the full manifest. Pure data + stateless handlers; per-turn state
// arrives via Deps. Order is the system-prompt tool inventory order.
func Registry() []Entry {
	all := append(readEntries(), append(kbEntries(), append(fileEntries(), append(writeEntries(), append(workflowEntries(), approvalEntries()...)...)...)...)...)
	return append(all, confirmEntries()...)
}

// denyResult renders a permission denial as an actionable tool result: what is missing,
// plus who holds it (the same WhoCan lane data the PermissionCard shows).
func denyResult(d *Deps, action string, projectID int64) Result {
	res := Result{Denied: true, Content: fmt.Sprintf("PERMISSION_DENIED: this operation requires %q and the current user does not hold it. Do not retry; tell the user which permission is missing.", action)}
	card := PermissionCard{Kind: "permission", Action: action, Granted: false}
	if projectID > 0 {
		card.Holders = d.St.WhoCan(action, projectID, 5)
		if len(card.Holders) > 0 {
			names := ""
			for i, h := range card.Holders {
				if i > 0 {
					names += ", "
				}
				names += h.Name
			}
			res.Content += fmt.Sprintf(" Users who hold it in this project: %s. Suggest the user contact one of them.", names)
		}
	}
	res.Card = card
	return res
}

// resolveProjectID derives the project id for a ScopeProject entry: the explicit
// project arg wins; otherwise feature/defect args are resolved to their project.
// Returns 0 when nothing resolves (the authz check then fails closed).
func resolveProjectID(d *Deps, args map[string]any) int64 {
	if v, ok := args["project_id"].(float64); ok && v > 0 {
		return int64(v)
	}
	if k, _ := args["project_key"].(string); k != "" {
		if p, err := d.St.ProjectByKey(k); err == nil {
			return p.ID
		}
		return 0
	}
	if k, _ := args["feature_key"].(string); k != "" {
		if f, err := d.St.FeatureByKey(k); err == nil {
			return f.ProjectID
		}
		return 0
	}
	if v, ok := args["feature_id"].(float64); ok && v > 0 {
		return d.St.ProjectOfFeature(int64(v))
	}
	return 0
}

// authorize decides the entry's action for the acting user. Fail-closed: no user,
// no action, or an unresolvable project means denial (mirrors the handler guard
// semantics — require / requireProject — never wider).
func authorize(d *Deps, e Entry, args map[string]any) bool {
	if d == nil || d.User == nil {
		return false
	}
	if e.Action == "" {
		return true
	}
	if e.Scope == ScopeProject {
		return d.St.AllowedWithProject(d.User, e.Action, resolveProjectID(d, args))
	}
	return d.St.Allowed(d.User, e.Action)
}

// AuthorizeFor is the exported single decision used by the chat runner's HITL
// pre-check (pause only when the acting user could perform the entry).
func AuthorizeFor(d *Deps, e Entry, args map[string]any) bool {
	return authorize(d, e, args)
}
