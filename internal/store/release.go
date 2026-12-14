package store

import (
	"fmt"

	"gorm.io/gorm"
	"sentia/internal/model"
)

func requireReleaseChange(res *gorm.DB) error {
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return fmt.Errorf("release or feature state changed: %w", ErrFeatureStateInvalid)
	}
	return nil
}

// ReleaseForRun resolves the artifact pinned to B8, not another run's more recent draft.
func (s *Store) ReleaseForRun(runID int64) (*model.Release, error) {
	var rel model.Release
	// execNode persists the generated artifact reference in input_json.
	err := s.db.Where(`(feature_id, id) IN (SELECT r.feature_id, n.input_json ->> 'release_id'
		FROM app_flow_runs r JOIN app_flow_nodes n ON n.run_id = r.id
		WHERE r.id = ? AND n.node_id = 'B8')`, runID).First(&rel).Error
	return &rel, err
}

func (s *Store) WaitingReleaseRun(rel *model.Release) (int64, error) {
	var runID int64
	err := s.db.Raw(`SELECT r.id FROM app_flow_runs r JOIN app_flow_nodes n ON n.run_id = r.id
		WHERE r.feature_id = ? AND r.current_node = 'B8' AND r.status = 'waiting_gate'
		AND n.node_id = 'B8' AND n.status = 'waiting_gate'
		AND json_valid(n.input_json) AND n.input_json ->> 'release_id' = ?
		ORDER BY r.id DESC LIMIT 1`, rel.FeatureID, rel.ID).Scan(&runID).Error
	return runID, err
}

// ApproveRelease locks the document and finishes the gate together. A failed
// validation rolls both writes back, leaving the draft and gate editable.
func (s *Store) ApproveRelease(runID int64, comment, userName string, userID int64) (*model.Release, error) {
	rel, err := s.ReleaseForRun(runID)
	if err != nil {
		return nil, err
	}
	err = s.inKBTx(func(tx *gorm.DB) error {
		res := tx.Model(&model.WorkflowNode{}).
			Where("run_id = ? AND node_id = 'B8' AND status = 'waiting_gate' AND input_json ->> 'release_id' = ?", runID, rel.ID).
			Updates(map[string]any{"status": "done", "gate_comment": comment, "updated_at": Now()})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrGateNotWaiting
		}
		res = tx.Model(&model.WorkflowRun{}).Where("id = ? AND status = 'waiting_gate' AND current_node = 'B8'", runID).
			Updates(map[string]any{"status": "done", "current_node": "", "updated_at": Now()})
		if err := requireReleaseChange(res); err != nil {
			return err
		}
		res = tx.Model(&model.Release{}).Where("id = ? AND production_status = ''", rel.ID).
			Updates(map[string]any{"status": "archived", "production_status": "pending"})
		if err := requireReleaseChange(res); err != nil {
			return err
		}
		if err := tx.First(rel, rel.ID).Error; err != nil {
			return err
		}
		if err := rel.Checklist.Validate(); err != nil {
			return err
		}
		return recordKBChange(tx, "release", rel.ID, rel.FeatureID, featureProjectID(tx, rel.FeatureID))
	})
	if err == nil {
		s.Audit(userID, userName, "gate.approve", "workflow_run", runID, "B8 通过: "+comment)
	}
	return rel, err
}

func (s *Store) ConfirmProduction(id int64, status, name string, userID int64) error {
	now := Now()
	var from string
	updates := map[string]any{"production_status": status}
	switch status {
	case "deploying":
		from = "pending"
		updates["started_by"], updates["started_at"] = name, now
	case "released":
		from = "deploying"
		updates["released_by"], updates["released_at"] = name, now
	default:
		return ErrFeatureStateInvalid
	}
	var rel model.Release
	err := s.inKBTx(func(tx *gorm.DB) error {
		res := tx.Model(&model.Release{}).
			Where("id = ? AND status = 'archived' AND production_status = ?", id, from).
			Where("feature_id IN (SELECT id FROM app_flow_features WHERE state = 'accepted')").
			Updates(updates)
		if err := requireReleaseChange(res); err != nil {
			return err
		}
		if err := tx.First(&rel, id).Error; err != nil {
			return err
		}
		if err := rel.Checklist.Validate(); err != nil {
			return err
		}
		fid := rel.FeatureID
		if err := checkDelivery(tx, fid); err != nil {
			return err
		}
		pid := featureProjectID(tx, fid)
		if status == "released" {
			if err := advanceFeatureTx(tx, fid, "released", name, userID); err != nil {
				return err
			}
		}
		return recordKBChange(tx, "release", id, fid, pid)
	})
	if err != nil {
		return err
	}
	s.Audit(userID, name, "release."+status, "release", id, rel.Version)
	return nil
}
