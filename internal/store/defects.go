// defects.go: defect entities (sidebar IA spec §11) — manual CRUD plus the state machine with
// a per-transition event log, and the P1 pipeline-failure auto-linkage (dedup upsert keyed on
// pipeline_run_id + test_case_id, see UpsertAutoDefect).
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

// systemActor is the actor stamped on auto-linkage rows/events: it matches SystemPrincipal().Name
// (the uname=system audit precedent) — the auto linkage has no human operator.
const systemActor = "system"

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

// UpsertAutoDefect is the P1 pipeline-failure auto-linkage (sidebar IA spec §11): a failing test case
// of a pipeline run dedup-upserts a defect keyed on (pipeline_run_id, test_case_id). caseID>0 references
// a test_cases row; runtime-discovered cases (parsed go-test names, no test_cases row) pass caseID=0 and
// dedup on the deterministic title instead — several distinct cases may fail within one run, so (run, 0)
// alone could not tell them apart. Rules:
//   - not found -> create (Source=pipeline, Severity=major default, Status=open, Feature/Repo from the
//     pipeline row, CreatedBy=system) plus a creation event ("" -> open, actor=system);
//   - found & verified -> reopen to open plus an event (actor=system): the case was believed fixed but
//     fails again. This is the spec §11 P1 auto-retrigger rule — deliberately NOT routed through
//     TransitionDefect, whose manual state machine has no verified -> open edge;
//   - found & open/in_progress/fixed -> no-op (dedup: the existing row already carries this failure);
//   - found & wont_fix -> no-op: wont_fix is a human terminal decision and is never auto-reopened.
//     Unlike verified ("thought fixed, failing again"), reopening it would override a human call.
//
// Idempotent on same-run replay: once the row exists in a non-verified status, replaying the run's
// results simply finds it and no-ops — no duplicate defects, no duplicate events. A replay that lands
// while the row is verified reopens it (one extra event); the replay right after that finds open and
// no-ops. Errors are returned to the caller (the runner logs them best-effort; linkage never fails a run).
func (s *Store) UpsertAutoDefect(runID, caseID int64, title, description, preconditions, steps, expected string) error {
	q := s.db.Model(&model.Defect{}).Where("pipeline_run_id = ?", runID)
	if caseID > 0 {
		q = q.Where("test_case_id = ?", caseID)
	} else {
		q = q.Where("test_case_id = 0 AND title = ?", title)
	}
	var existing model.Defect
	err := q.First(&existing).Error
	switch {
	case err == nil:
		if existing.Status != "verified" {
			// Dedup (open/in_progress/fixed) and the wont_fix human-terminal rule: leave the row untouched.
			return nil
		}
		return s.db.Transaction(func(tx *gorm.DB) error {
			if err := tx.Model(&model.Defect{}).Where("id = ?", existing.ID).
				Updates(map[string]any{"status": "open", "updated_at": Now()}).Error; err != nil {
				return err
			}
			return tx.Create(&model.DefectEvent{
				DefectID: existing.ID, FromStatus: "verified", ToStatus: "open",
				Actor: systemActor, At: Now(),
			}).Error
		})
	case errors.Is(err, gorm.ErrRecordNotFound):
		p, perr := s.GetPipeline(runID)
		if perr != nil {
			return fmt.Errorf("auto defect run %d case %d: %w", runID, caseID, perr)
		}
		d := &model.Defect{
			Title: title, Severity: "major", Status: "open", Source: "pipeline",
			FeatureID: p.FeatureID, RepoID: p.RepoID,
			Description: description, Preconditions: preconditions, Steps: steps, Expected: expected,
			PipelineRunID: runID, TestCaseID: caseID, CreatedBy: systemActor,
			CreatedAt: Now(), UpdatedAt: Now(),
		}
		return s.db.Transaction(func(tx *gorm.DB) error {
			if err := tx.Create(d).Error; err != nil {
				return err
			}
			return tx.Create(&model.DefectEvent{
				DefectID: d.ID, FromStatus: "", ToStatus: "open", Actor: systemActor, At: Now(),
			}).Error
		})
	default:
		return fmt.Errorf("auto defect lookup run %d case %d: %w", runID, caseID, err)
	}
}
