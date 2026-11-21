// policy.go: the chat agent's permission-policy layer (agent-tools spec §12) —
// the single decision point every agent surface consults. Effective policy per
// (user, tool): the user's override if set, else the manifest risk-tier default
// (readonly → allow, write → ask). Semantics follow the industry approval-policy
// shape: ask = ConfirmCard, allow = execute inline (audited, budgeted, live tool
// events), deny = the tool leaves the model's surface entirely.
package agenttools

// Policy values.
const (
	PolicyAsk   = "ask"   // human confirmation before execution
	PolicyAllow = "allow" // execute inline, audited
	PolicyDeny  = "deny"  // hidden from the agent; direct calls are refused
)

// PolicyFor resolves the effective policy of one entry for the acting user.
func PolicyFor(d *Deps, e Entry) string {
	if d != nil && d.St != nil && d.User != nil && e.Name != "" {
		if overrides, err := d.St.ToolPolicyOverrides(d.User.ID); err == nil {
			if p, ok := overrides[e.Name]; ok {
				switch p {
				case PolicyAsk, PolicyAllow, PolicyDeny:
					return p
				}
			}
		}
	}
	return DefaultPolicy(e)
}

// DefaultPolicy is the risk-tier default: readonly tools run, writes ask.
func DefaultPolicy(e Entry) string {
	if e.Risk == RiskWrite {
		return PolicyAsk
	}
	return PolicyAllow
}

// PolicyEntry is the API/UI projection of one tool's policy state.
type PolicyEntry struct {
	Name         string `json:"name"`
	Description  string `json:"description"`
	Risk         Risk   `json:"risk"`
	Default      string `json:"default"`
	Override     string `json:"override,omitempty"` // "" = follows the default
	Effective    string `json:"effective"`
}
