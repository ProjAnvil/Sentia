// defects.go: defect entities (sidebar IA spec §11) — manual CRUD plus the state machine with
// a per-transition event log. The P1 pipeline-failure auto-creation (dedup upsert on
// pipeline_run_id + test_case_id) is deliberately out of scope; the trace columns already
// exist on the model so it lands later without a migration.
package store

import (
	"errors"
	"fmt"

	"gorm.io/gorm"

	"sentia/internal/model"
)

// ErrDefectStateInvalid is the defect state-machine guard sentinel, bound to
// errcode.DEFECT_STATE_INVALID at server startup (same shape as ErrFeatureStateInvalid).
var ErrDefectStateInvalid = errors.New("illegal defect state transition")

// CreateDefect inserts a manually filed defect: status starts at open and source is manual
// (the only MVP source; P1 pipelines will create their own rows with source=pipeline).
func (s *Store) CreateDefect(d *model.Defect) error {
	d.Status = "open"
	d.Source = "manual"
	d.CreatedAt = Now()
	d.UpdatedAt = Now()
	return s.db.Create(d).Error
}

// UpdateDefect updates the editable fields (PUT full-replace semantics like test cases);
// status changes go through TransitionDefect, never here.
func (s *Store) UpdateDefect(d *model.Defect) error {
	return s.db.Model(&model.Defect{}).Where("id = ?", d.ID).
		Updates(map[string]any{
			"title": d.Title, "severity": d.Severity, "feature_id": d.FeatureID, "repo_id": d.RepoID,
			"description": d.Description, "preconditions": d.Preconditions,
			"steps": d.Steps, "expected": d.Expected, "updated_at": Now(),
		}).Error
}

// defectRow backfills the feature/repo projections (list columns + detail-page chips);
// projected fields carry gorm:"-", Scan does not map them (same approach as ListTestCases).
type defectRow struct {
	model.Defect
	FeatureTitle string `gorm:"column:feature_title"`
	RepoName     string `gorm:"column:repo_name"`
}

func (r defectRow) toDefect() model.Defect {
	r.Defect.FeatureTitle = r.FeatureTitle
	r.Defect.RepoName = r.RepoName
	return r.Defect
}

// GetDefect fetches one defect (ErrNotFound when missing) with feature-title and repo-name projections.
func (s *Store) GetDefect(id int64) (*model.Defect, error) {
	var row defectRow
	err := s.db.Table("defects AS d").
		Select("d.*, f.title AS feature_title, COALESCE(r.name, '') AS repo_name").
		Joins("LEFT JOIN features f ON f.id = d.feature_id").
		Joins("LEFT JOIN repos r ON r.id = d.repo_id").
		Where("d.id = ?", id).Scan(&row).Error
	if err != nil {
		return nil, err
	}
	if row.ID == 0 {
		return nil, ErrNotFound
	}
	d := row.toDefect()
	return &d, nil
}

// ListDefects lists defects with optional status/severity/feature filters; projectID>0 narrows
// by project through the feature join (same semantics as /features and ListTestCases). Newest first.
func (s *Store) ListDefects(status, severity string, featureID, projectID int64) ([]model.Defect, error) {
	rows := []defectRow{}
	q := s.db.Table("defects AS d").
		Select("d.*, f.title AS feature_title, COALESCE(r.name, '') AS repo_name").
		Joins("LEFT JOIN features f ON f.id = d.feature_id").
		Joins("LEFT JOIN repos r ON r.id = d.repo_id")
	if status != "" {
		q = q.Where("d.status = ?", status)
	}
	if severity != "" {
		q = q.Where("d.severity = ?", severity)
	}
	if featureID > 0 {
		q = q.Where("d.feature_id = ?", featureID)
	}
	if projectID > 0 {
		// WHERE on the LEFT JOINed feature column keeps only rows with a matching project.
		q = q.Where("f.project_id = ?", projectID)
	}
	err := q.Order("d.id DESC").Scan(&rows).Error
	out := make([]model.Defect, len(rows))
	for i := range rows {
		out[i] = rows[i].toDefect()
	}
	return out, err
}

// TransitionDefect moves a defect along the state machine (sidebar IA spec §11): legal edges
// are declared by model.CanTransitionDefect. The admin-only wont_fix -> open reopen is a legal
// edge guarded in the HTTP layer (a permission decision -> PERM_DENIED), not a state error.
// Every applied transition appends a defect_events row and an audit entry; from == to is an
// idempotent no-op (no event, no audit). Illegal edges wrap ErrDefectStateInvalid with from/to context.
func (s *Store) TransitionDefect(id int64, to, byUser string, userID int64) error {
	d, err := s.GetDefect(id)
	if err != nil {
		return err
	}
	if d.Status == to {
		return nil
	}
	if !model.CanTransitionDefect(d.Status, to) {
		s.Audit(userID, byUser, "defect.state.rejected", "defect", id,
			fmt.Sprintf("illegal transition %s -> %s", d.Status, to))
		return fmt.Errorf("defect state %s does not allow %s: %w", d.Status, to, ErrDefectStateInvalid)
	}
	from := d.Status
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.Defect{}).Where("id = ?", id).
			Updates(map[string]any{"status": to, "updated_at": Now()}).Error; err != nil {
			return err
		}
		return tx.Create(&model.DefectEvent{
			DefectID: id, FromStatus: from, ToStatus: to, Actor: byUser, At: Now(),
		}).Error
	})
	if err != nil {
		return err
	}
	s.Audit(userID, byUser, "defect.state", "defect", id, fmt.Sprintf("%s -> %s", from, to))
	return nil
}

// ListDefectEvents returns the status history of a defect, oldest first (detail-page list).
func (s *Store) ListDefectEvents(defectID int64) ([]model.DefectEvent, error) {
	out := []model.DefectEvent{}
	err := s.db.Where("defect_id = ?", defectID).Order("id").Find(&out).Error
	return out, err
}
