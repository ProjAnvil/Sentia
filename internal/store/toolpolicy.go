// toolpolicy.go: the override CRUD behind the chat agent's permission config
// (agent-tools spec §12). Pure storage — effective-policy resolution (risk-tier
// defaults) lives in internal/agenttools next to the manifest.
package store

import (
	"sentia/internal/model"
)

// SetToolPolicy upserts one user override; policy "" removes the override (the
// manifest default applies again).
func (s *Store) SetToolPolicy(userID int64, tool, policy string) error {
	if policy == "" {
		return s.db.Where("user_id = ? AND tool = ?", userID, tool).
			Delete(&model.AgentToolPolicy{}).Error
	}
	row := model.AgentToolPolicy{UserID: userID, Tool: tool, Policy: policy, UpdatedAt: Now()}
	return s.db.Where(model.AgentToolPolicy{UserID: userID, Tool: tool}).
		Assign(row).FirstOrCreate(&row).Error
}

// ToolPolicyOverrides lists the user's overrides (tool → policy).
func (s *Store) ToolPolicyOverrides(userID int64) (map[string]string, error) {
	var rows []model.AgentToolPolicy
	if err := s.db.Where("user_id = ?", userID).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		out[r.Tool] = r.Policy
	}
	return out, nil
}
