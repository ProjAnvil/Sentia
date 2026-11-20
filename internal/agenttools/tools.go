// tools.go: the in-process projection — manifest entries become coretools.Tool values
// with authorization, audit, the per-turn write budget, and SSE event emission baked
// into the wrapper. The HITL interrupt middleware (internal/chatbot) gates RiskWrite
// entries BEFORE this wrapper's Run executes, so a tool body only ever runs after
// either being readonly or carrying an explicit human approval.
package agenttools

import (
	"context"
	"encoding/json"
	"fmt"

	coretools "github.com/projanvil/langchain-golang/core/tools"
)

// BuildTools projects the manifest entries into agent tools for one turn.
// events may be nil (tests); deps must carry the acting user.
func BuildTools(entries []Entry, d *Deps, events Events) []coretools.Tool {
	out := make([]coretools.Tool, 0, len(entries))
	for _, e := range entries {
		out = append(out, buildOne(e, d, events))
	}
	return out
}

func buildOne(e Entry, d *Deps, events Events) coretools.Tool {
	tool, err := coretools.NewFunc(e.Name, e.Description, e.Schema, func(ctx context.Context, args map[string]any) (coretools.Result, error) {
		if events != nil {
			events.ToolStart(e.Name, args)
		}
		res, denied := RunGuarded(ctx, e, d, args)
		if events != nil {
			events.ToolEnd(e.Name, res, denied)
		}
		// The tool result stays a result even on denial/limit — the model reads the
		// actionable text and guides the user instead of the run erroring out.
		payload := map[string]any{"content": res.Content}
		if res.Card != nil {
			payload["card"] = res.Card
		}
		return coretools.Result{Content: res.Content, Artifact: payload}, nil
	})
	if err != nil {
		// Manifest schemas are compile-time constants; a malformed one is a programming
		// error surfaced at startup, not at call time.
		panic(fmt.Sprintf("agenttools: entry %q failed to build: %v", e.Name, err))
	}
	return tool
}

// RunGuarded runs one entry through the shared choke point (authorize → write budget →
// handler → audit); the in-process BuildTools wrapper routes through it and the /mcp
// projection calls it directly. denied=true marks an RBAC refusal.
func RunGuarded(ctx context.Context, e Entry, d *Deps, args map[string]any) (res Result, denied bool) {
	return guardAndRun(ctx, e, d, args)
}

// guardAndRun is the single choke point every tool call passes through:
// authorize (fail-closed) → write budget → handler → audit.
func guardAndRun(ctx context.Context, e Entry, d *Deps, args map[string]any) (res Result, denied bool) {
	if !authorize(d, e, args) {
		if d.St != nil {
			d.St.AuditVia(userID(d), userName(d), "rbac.denied", "agent_tool", 0,
				fmt.Sprintf("tool=%s action=%s", e.Name, e.Action), "agent", d.RequestID)
		}
		return denyResult(d, e.Action, resolveProjectID(d, args)), true
	}
	if e.Risk == RiskWrite {
		if d.WritesLeft == nil || *d.WritesLeft <= 0 {
			return Result{Content: "WRITE_BUDGET_EXHAUSTED: this turn already performed its maximum number of write operations. Ask the user to send a new message to continue."}, false
		}
	}
	res, err := e.Run(ctx, d, args)
	if err != nil {
		// Handler errors degrade to actionable text too (validation, missing entities).
		return Result{Content: fmt.Sprintf("%s failed: %s. Check the arguments and guide the user.", e.Name, err.Error())}, false
	}
	if e.Risk == RiskWrite {
		if d.WritesLeft != nil {
			*d.WritesLeft--
		}
		if d.St != nil && e.AuditVerb != "" {
			detail, _ := json.Marshal(args)
			d.St.AuditVia(userID(d), userName(d), e.AuditVerb, "agent_tool", 0,
				fmt.Sprintf("session=%d args=%s", d.SessionID, detail), "agent", d.RequestID)
		}
	}
	return res, false
}

func userID(d *Deps) int64 {
	if d.User != nil {
		return d.User.ID
	}
	return 0
}

func userName(d *Deps) string {
	if d.User != nil {
		return d.User.Name
	}
	return ""
}

// HITLConfig builds the interrupt-middleware configuration from the manifest:
// every RiskWrite entry pauses for approve/reject before executing. RiskReadonly
// entries are absent from the map and therefore run without interruption.
func HITLConfig(entries []Entry) map[string]HitlInterruptConfig {
	cfg := map[string]HitlInterruptConfig{}
	for _, e := range entries {
		if e.Risk == RiskWrite {
			cfg[e.Name] = HitlInterruptConfig{
				AllowedDecisions: []string{"approve", "reject"},
				Description:      e.Description,
			}
		}
	}
	return cfg
}

// HitlInterruptConfig is the middleware-facing shape of one entry's confirmation
// policy (kept free of the langchain import so both projections can use it).
type HitlInterruptConfig struct {
	AllowedDecisions []string
	Description      string
}

// WriteBudget is the PM red line: at most 10 write-tool executions per turn.
const WriteBudget = 10
