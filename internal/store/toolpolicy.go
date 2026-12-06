// toolpolicy.go: the org-wide chat tool policy stored by administrators in
// Settings → Chat Settings. A single row per tool (user_id=0) is the baseline
// for every chat:use member; absent rows fall back to the manifest risk tier.
package store

import (
	"sentia/internal/model"
)

// GlobalToolPolicyUserID is the sentinel owner of the organization baseline.
const GlobalToolPolicyUserID int64 = 0

// SetGlobalToolPolicy upserts one baseline policy; policy "" removes it so the
// manifest default applies again.
func (s *Store) SetGlobalToolPolicy(tool, policy string) error {
	if policy == "" {
		return s.db.Where("user_id = ? AND tool = ?", GlobalToolPolicyUserID, tool).
			Delete(&model.AgentToolPolicy{}).Error
	}
	row := model.AgentToolPolicy{UserID: GlobalToolPolicyUserID, Tool: tool, Policy: policy, UpdatedAt: Now()}
	return s.db.Where(model.AgentToolPolicy{UserID: GlobalToolPolicyUserID, Tool: tool}).
		Assign(row).FirstOrCreate(&row).Error
}

// GlobalToolPolicyOverrides lists the baseline overrides (tool → policy).
func (s *Store) GlobalToolPolicyOverrides() (map[string]string, error) {
	var rows []model.AgentToolPolicy
	if err := s.db.Where("user_id = ?", GlobalToolPolicyUserID).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		out[r.Tool] = r.Policy
	}
	return out, nil
}
