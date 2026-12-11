// defects.go: defect entities (sidebar IA spec §11) — manual CRUD plus the state machine with
// a per-transition event log, the P1 pipeline-failure auto-linkage (dedup upsert keyed on
// pipeline_run_id + test_case_id, see UpsertAutoDefect), and coding-agent reports
// (see CreateAgentDefect). The three sources never share a dedup key space.
package store

import (
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"sentia/internal/model"
)

// ErrDefectStateInvalid is the defect state-machine guard sentinel, bound to
// errcode.DEFECT_STATE_INVALID at server startup (same shape as ErrFeatureStateInvalid).
var ErrDefectStateInvalid = errors.New("illegal defect state transition")

// systemActor is the actor stamped on auto-linkage rows/events: it matches SystemPrincipal().Name
// (the uname=system audit precedent) — the auto linkage has no human operator.
const systemActor = "system"

// CreateDefect inserts a manually filed defect: status starts at open and source is manual.
// Automatic sources (pipeline test failures, coding-agent reports, confirmed
// review drafts) use their own store methods so they never enter this manual path.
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
	AssigneeName string `gorm:"column:assignee_name"`
}

func (r defectRow) toDefect() model.Defect {
	r.Defect.FeatureTitle = r.FeatureTitle
	r.Defect.RepoName = r.RepoName
	r.Defect.Assignee = r.AssigneeName
	return r.Defect
}

// GetDefect fetches one defect (ErrNotFound when missing) with feature-title and repo-name projections.
func (s *Store) GetDefect(id int64) (*model.Defect, error) {
	var row defectRow
	err := s.db.Table("app_quality_defects AS d").
		Select("d.*, f.title AS feature_title, COALESCE(r.name, '') AS repo_name, COALESCE(au.name, '') AS assignee_name").
		Joins("LEFT JOIN app_flow_features f ON f.id = d.feature_id").
		Joins("LEFT JOIN app_material_repos r ON r.id = d.repo_id").
		Joins("LEFT JOIN sys_auth_users au ON au.id = d.assignee_id").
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

// defectListQuery builds the shared defects list projection (feature-title and
// repo-name backfills, the same columns GetDefect selects) over the aliased
// defects table.
func (s *Store) defectListQuery() *gorm.DB {
	return s.db.Table("app_quality_defects AS d").
		Select("d.*, f.title AS feature_title, COALESCE(r.name, '') AS repo_name, COALESCE(au.name, '') AS assignee_name").
		Joins("LEFT JOIN app_flow_features f ON f.id = d.feature_id").
		Joins("LEFT JOIN app_material_repos r ON r.id = d.repo_id").
		Joins("LEFT JOIN sys_auth_users au ON au.id = d.assignee_id")
}

// applyDefectListScope adds the row filters shared by the count and page
// halves of the paginated read (and the legacy list): the existing
// status/severity/feature_id filters, the project scope through the feature
// join, and the title q LIKE. An empty projectIDs slice means "no project
// filter"; callers representing an empty RBAC union must short-circuit BEFORE
// reaching here (see ListDefectsPageScoped).
func applyDefectListScope(db *gorm.DB, status, severity string, featureID int64, projectIDs []int64, search string) *gorm.DB {
	if status != "" {
		db = db.Where("d.status = ?", status)
	}
	if severity != "" {
		db = db.Where("d.severity = ?", severity)
	}
	if featureID > 0 {
		db = db.Where("d.feature_id = ?", featureID)
	}
	if len(projectIDs) > 0 {
		// WHERE on the LEFT JOINed feature column keeps only rows with a matching project.
		db = db.Where("f.project_id IN ?", projectIDs)
	}
	if search != "" {
		like := "%" + likeEscape(search) + "%"
		db = db.Where(`d.title LIKE ? ESCAPE '\'`, like)
	}
	return db
}

// defectProjectIDs normalizes the single-project filter shape of ListDefects
// into the shared scope's slice convention (0/absent = no filter).
func defectProjectIDs(projectID int64) []int64 {
	if projectID > 0 {
		return []int64{projectID}
	}
	return nil
}

// ListDefects lists defects with optional status/severity/feature filters; projectID>0 narrows
// by project through the feature join (same semantics as /features and ListTestCases). Newest first.
// Legacy full read for the bare-array /defects shape; the paginated counterpart is ListDefectsPage.
func (s *Store) ListDefects(status, severity string, featureID, projectID int64) ([]model.Defect, error) {
	rows := []defectRow{}
	err := applyDefectListScope(s.defectListQuery(), status, severity, featureID, defectProjectIDs(projectID), "").
		Order("d.id DESC").Scan(&rows).Error
	out := make([]model.Defect, len(rows))
	for i := range rows {
		out[i] = rows[i].toDefect()
	}
	return out, err
}

// ListDefectsPage is the paginated /defects read side (scale-readiness spec
// D1/§3): the same rows and filters as ListDefects plus the title q LIKE,
// fixed updated_at DESC ordering (id DESC tiebreak) and a separate COUNT under
// the identical WHERE. projectID 0 = all projects.
func (s *Store) ListDefectsPage(status, severity string, featureID, projectID int64, q string, page, size int) ([]model.Defect, int64, error) {
	return s.listDefectsPage(status, severity, featureID, defectProjectIDs(projectID), q, page, size)
}

// ListDefectsPageScoped is the RBAC variant for regular users: the union of
// their member projects (DR4 parity with the legacy per-project loop in
// handleDefects). An empty slice yields an empty page — never the unfiltered
// set; a nil slice is deliberately treated the same as empty for safety.
func (s *Store) ListDefectsPageScoped(status, severity string, featureID int64, projectIDs []int64, q string, page, size int) ([]model.Defect, int64, error) {
	if len(projectIDs) == 0 {
		return []model.Defect{}, 0, nil
	}
	return s.listDefectsPage(status, severity, featureID, projectIDs, q, page, size)
}

// listDefectsPage is the shared core of the two paginated reads: one COUNT
// (features join included — the project scope filters through it) plus the
// LIMIT/OFFSET page over the identical WHERE, ordered updated_at DESC.
func (s *Store) listDefectsPage(status, severity string, featureID int64, projectIDs []int64, search string, page, size int) ([]model.Defect, int64, error) {
	pq := PageQuery{Page: page, Size: size}.Normalize()

	var total int64
	if err := applyDefectListScope(
		s.db.Table("app_quality_defects AS d").Joins("LEFT JOIN app_flow_features f ON f.id = d.feature_id"),
		status, severity, featureID, projectIDs, search).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	rows := []defectRow{}
	err := applyDefectListScope(s.defectListQuery(), status, severity, featureID, projectIDs, search).
		Order("d.updated_at DESC, d.id DESC").
		Limit(pq.Size).Offset(pq.Offset()).
		Scan(&rows).Error
	out := make([]model.Defect, len(rows))
	for i := range rows {
		out[i] = rows[i].toDefect()
	}
	return out, total, err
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
	// Scope the lookup to this source: agent-reported defects share the
	// pipeline_run_id column but must never absorb a test-failure upsert.
	q := s.db.Model(&model.Defect{}).Where("pipeline_run_id = ? AND source = ?", runID, "pipeline")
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

// agentActor is the actor stamped on defects reported by the coding agent. It
// is distinct from systemActor (test-failure auto-linkage) and from human
// usernames, so the defect timeline shows who raised the finding.
const agentActor = "sentia-agent"

// CreateAgentDefect registers a defect reported by the coding agent through
// its host tool. The dispatch identity anchors the row to the pipeline's
// feature and repo. Source=agent keeps it out of the manual and pipeline
// (test-failure) lanes. Reports are idempotent per (pipeline, title): an
// agent loop calling the tool twice for one finding must not spam the
// backlog. Returns the human key (DF0001-style).
func (s *Store) CreateAgentDefect(pipelineID int64, title, severity, description, steps, expected, preconditions string) (string, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return "", fmt.Errorf("agent defect: title must not be empty")
	}
	switch severity {
	case "blocker", "major", "minor":
	case "":
		severity = "major"
	default:
		return "", fmt.Errorf("agent defect: severity %q must be blocker | major | minor", severity)
	}
	p, err := s.GetPipeline(pipelineID)
	if err != nil {
		return "", fmt.Errorf("agent defect: pipeline %d: %w", pipelineID, err)
	}

	// Idempotency: one report per (dispatch, title).
	var existing model.Defect
	err = s.db.Model(&model.Defect{}).
		Where("pipeline_run_id = ? AND source = ? AND title = ?", pipelineID, "agent", title).
		First(&existing).Error
	if err == nil {
		return existing.Key, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return "", fmt.Errorf("agent defect: lookup: %w", err)
	}

	d := &model.Defect{
		Title: title, Severity: severity, Status: "open", Source: "agent",
		FeatureID: p.FeatureID, RepoID: p.RepoID,
		Description: description, Preconditions: preconditions, Steps: steps, Expected: expected,
		PipelineRunID: pipelineID, TestCaseID: 0, CreatedBy: agentActor,
		CreatedAt: Now(), UpdatedAt: Now(),
	}
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(d).Error; err != nil {
			return err
		}
		return tx.Create(&model.DefectEvent{
			DefectID: d.ID, FromStatus: "", ToStatus: "open", Actor: agentActor, At: Now(),
		}).Error
	}); err != nil {
		return "", fmt.Errorf("agent defect: create: %w", err)
	}
	return d.Key, nil
}

// ---------- 2026-11-19 lifecycle: assignment, rejection, collaboration comments ----------

// SetDefectAssignee writes the lifecycle owner marker keyed by user id (2026-11-19 ruling);
// it never changes defect status. 0 clears the marker.
func (s *Store) SetDefectAssignee(id int64, assigneeID int64) error {
	res := s.db.Model(&model.Defect{}).Where("id = ?", id).
		Updates(map[string]any{"assignee_id": assigneeID, "updated_at": Now()})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// RejectDefect transitions to rejected with the mandatory refusal reason: the status write, the
// persisted reason, and the history event land in one transaction (TransitionDefect shape).
func (s *Store) RejectDefect(id int64, reason, byUser string, userID int64) error {
	d, err := s.GetDefect(id)
	if err != nil {
		return err
	}
	if !model.CanTransitionDefect(d.Status, "rejected") {
		return fmt.Errorf("defect state %s does not allow rejected: %w", d.Status, ErrDefectStateInvalid)
	}
	from := d.Status
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.Defect{}).Where("id = ?", id).
			Updates(map[string]any{"status": "rejected", "reject_reason": reason, "updated_at": Now()}).Error; err != nil {
			return err
		}
		return tx.Create(&model.DefectEvent{
			DefectID: id, FromStatus: from, ToStatus: "rejected", Actor: byUser, Note: reason, At: Now(),
		}).Error
	})
	if err != nil {
		return err
	}
	s.Audit(userID, byUser, "defect.reject", "defect", id, reason)
	return nil
}

// CreateDefectComment appends one collaboration comment (author = commenter name; attachments
// is the pre-built JSON array or empty).
func (s *Store) CreateDefectComment(c *model.DefectComment) error {
	c.CreatedAt, c.UpdatedAt = Now(), Now()
	return s.db.Create(c).Error
}

// ListDefectComments returns a defect's collaboration thread, oldest first.
func (s *Store) ListDefectComments(defectID int64) ([]model.DefectComment, error) {
	out := []model.DefectComment{}
	err := s.db.Where("defect_id = ?", defectID).Order("id").Find(&out).Error
	return out, err
}

// GetDefectComment fetches one comment by id.
func (s *Store) GetDefectComment(id int64) (*model.DefectComment, error) {
	var c model.DefectComment
	if err := s.db.First(&c, id).Error; err != nil {
		return nil, err
	}
	return &c, nil
}

// UpdateDefectComment edits a comment's body (author edit; Edited flips on and stays on).
func (s *Store) UpdateDefectComment(id int64, body string) error {
	res := s.db.Model(&model.DefectComment{}).Where("id = ?", id).
		Updates(map[string]any{"body": body, "edited": true, "updated_at": Now()})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}
