package store

import (
	"sentia/internal/model"
)

// RecordDispatch appends one stage -> agent dispatch row. It never blocks the
// caller's business logic: callers log the failure and continue.
func (s *Store) RecordDispatch(d *model.AgentDispatch) error {
	d.CreatedAt = Now()
	if d.Status == "" {
		d.Status = "dispatched"
	}
	if d.ProjectID <= 0 && d.FeatureID > 0 {
		if f, err := s.GetFeature(d.FeatureID); err == nil {
			d.ProjectID = f.ProjectID
		}
	}
	return s.db.Create(d).Error
}

// FinishDispatch marks one dispatch row done/failed.
func (s *Store) FinishDispatch(id int64, status string) {
	s.db.Model(&model.AgentDispatch{}).Where("id = ?", id).
		Updates(map[string]any{"status": status, "finished_at": Now()})
}

// ListAgentDispatches lists ledger rows inside the caller's project scope.
func (s *Store) ListAgentDispatches(stage, agentID string, runID int64, projectIDs []int64, all bool, limit int) ([]model.AgentDispatch, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	q := s.db.Model(&model.AgentDispatch{})
	if stage != "" {
		q = q.Where("stage = ?", stage)
	}
	if agentID != "" {
		q = q.Where("agent_id = ?", agentID)
	}
	if runID > 0 {
		q = q.Where("run_id = ?", runID)
	}
	if !all {
		if len(projectIDs) == 0 {
			return []model.AgentDispatch{}, nil
		}
		q = q.Where("project_id IN ?", projectIDs)
	}
	out := []model.AgentDispatch{}
	err := q.Order("id DESC").Limit(limit).Find(&out).Error
	return out, err
}
