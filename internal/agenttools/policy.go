// policy.go: the chat agent's permission-policy layer — the single decision
// point every agent surface consults. Effective policy per tool is the admin
// baseline from Settings → Chat Settings if set, else the manifest risk-tier
// default (readonly → allow, write → ask). Semantics: ask = ConfirmCard,
// allow = execute inline (audited, budgeted, live tool events), deny = hidden
// from the model surface.
package agenttools

// Policy values.
const (
	PolicyAsk   = "ask"   // human confirmation before execution
	PolicyAllow = "allow" // execute inline, audited
	PolicyDeny  = "deny"  // hidden from the agent; direct calls are refused
)

// PolicyFor resolves the effective policy of one entry from the org baseline.
func PolicyFor(d *Deps, e Entry) string {
	if d != nil && d.St != nil && e.Name != "" {
		if overrides, err := d.St.GlobalToolPolicyOverrides(); err == nil {
		if p, ok := overrides[e.Name]; ok {
			switch p {
			case PolicyAsk, PolicyAllow, PolicyDeny:
				// Write tools always require a human confirmation card
				// (conformance spec D8): an org-wide allow override cannot
				// turn an agent write into an unattended execution.
				if e.Risk == RiskWrite && p == PolicyAllow {
					return PolicyAsk
				}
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
