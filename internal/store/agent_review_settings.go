// Package store: the org-wide switch for automatic code defect review.
package store

const (
	// SettingAgentAutoReview is the system switch in sys_core_settings.
	SettingAgentAutoReview = "agent.auto_review"
	// AutoReviewOn and AutoReviewOff are the only stored values.
	AutoReviewOn  = "1"
	AutoReviewOff = "0"
	// DefaultAgentAutoReview is off: no review is requested unless an
	// administrator opts in.
	DefaultAgentAutoReview = AutoReviewOff
)

// ValidAutoReviewValue reports whether v can be stored. Empty clears the key.
func ValidAutoReviewValue(v string) bool {
	return v == "" || v == AutoReviewOn || v == AutoReviewOff
}

// AgentAutoReviewEnabled reads the switch. Unknown stored values read as off.
func (s *Store) AgentAutoReviewEnabled() bool {
	return s.GetSetting(SettingAgentAutoReview) == AutoReviewOn
}

// SetAgentAutoReview writes the switch as an explicit 0 or 1 row.
func (s *Store) SetAgentAutoReview(enabled bool) error {
	v := AutoReviewOff
	if enabled {
		v = AutoReviewOn
	}
	return s.SetSetting(SettingAgentAutoReview, v)
}
