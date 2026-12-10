// Package store: system and project settings for the coding executor.
package store

import (
	"fmt"

	"gorm.io/gorm"

	"sentia/internal/model"
)

const (
	// SettingAgentExecutor is the system default stored in sys_core_settings.
	SettingAgentExecutor = "agent.executor"
	// AgentExecutorWoca is the default in-process engine.
	AgentExecutorWoca = "woca"
	// AgentExecutorClaude is the fallback CLI executor.
	AgentExecutorClaude = "claude"
	// DefaultAgentExecutor applies when no setting or override exists.
	DefaultAgentExecutor = AgentExecutorWoca
	// agentExecutorKey is the single key in app_agent_settings.
	agentExecutorKey = "executor"
)

// ValidAgentExecutor reports whether v names a registered executor.
func ValidAgentExecutor(v string) bool {
	return v == AgentExecutorWoca || v == AgentExecutorClaude
}

// AgentExecutorOptions lists the selectable executors in display order.
func AgentExecutorOptions() []string {
	return []string{AgentExecutorWoca, AgentExecutorClaude}
}

// AgentExecutorSystem returns the system default. Unknown stored values
// degrade to DefaultAgentExecutor so a bad row cannot disable dispatch.
func (s *Store) AgentExecutorSystem() string {
	v := s.GetSetting(SettingAgentExecutor)
	if !ValidAgentExecutor(v) {
		return DefaultAgentExecutor
	}
	return v
}

// AgentExecutorProject returns the project's override. Empty means the
// project follows the system default.
func (s *Store) AgentExecutorProject(projectID int64) (string, error) {
	if projectID <= 0 {
		return "", nil
	}
	var row model.AgentSetting
	err := s.db.Where("project_id = ? AND key = ?", projectID, agentExecutorKey).First(&row).Error
	if err == gorm.ErrRecordNotFound {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !ValidAgentExecutor(row.Value) {
		return "", nil
	}
	return row.Value, nil
}

// AgentExecutorForProject resolves the effective executor. Project override
// wins over the system default.
func (s *Store) AgentExecutorForProject(projectID int64) (value, source string, err error) {
	override, err := s.AgentExecutorProject(projectID)
	if err != nil {
		return "", "", err
	}
	if override != "" {
		return override, "project", nil
	}
	return s.AgentExecutorSystem(), "system", nil
}

// SetAgentExecutor writes one project's override. An empty value removes the
// row so the project follows the system default again.
func (s *Store) SetAgentExecutor(projectID int64, value string, updatedBy int64) error {
	if projectID <= 0 {
		return fmt.Errorf("invalid project id %d", projectID)
	}
	if value != "" && !ValidAgentExecutor(value) {
		return fmt.Errorf("invalid agent executor %q", value)
	}
	if value == "" {
		return s.db.Where("project_id = ? AND key = ?", projectID, agentExecutorKey).
			Delete(&model.AgentSetting{}).Error
	}
	row := model.AgentSetting{
		ProjectID: projectID,
		Key:       agentExecutorKey,
		Value:     value,
		UpdatedAt: Now(),
		UpdatedBy: updatedBy,
	}
	return s.db.Where("project_id = ? AND key = ?", projectID, agentExecutorKey).
		Assign(map[string]any{
			"value": row.Value, "updated_at": row.UpdatedAt, "updated_by": row.UpdatedBy,
		}).FirstOrCreate(&row).Error
}
