// defect_drafts.go: the human-gated lane for post-approval review findings.
// A review agent writes one DefectDraft per topic; each draft carries an
// array of evidence items (file:line + rule_id + snippet) across multiple
// files. Only a human call to ConfirmDefectDraft turns a draft into a formal
// defect. Nothing here writes the pipeline row or the feature state.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"sentia/internal/model"
)

// Draft statuses. A draft never enters the Defect state machine.
const (
	DraftStatusDraft     = "draft"
	DraftStatusConfirmed = "confirmed"
	DraftStatusRejected  = "rejected"
)

// Review statuses. A rejected review records its reason and never rolls back
// the already committed pipeline success.
const (
	ReviewStatusQueued   = "queued"
	ReviewStatusRunning  = "running"
	ReviewStatusPassed   = "passed"
	ReviewStatusRejected = "rejected"
	ReviewStatusFailed   = "failed"
)

// CreateReviewRun inserts one review dispatch.
func (s *Store) CreateReviewRun(r *model.ReviewRun) error {
	r.CreatedAt = Now()
	return s.db.Create(r).Error
}

// UpdateReviewRun advances a review run's status and verdict reason.
func (s *Store) UpdateReviewRun(id int64, status, reason string) error {
	updates := map[string]any{"status": status}
	if reason != "" {
		updates["verdict_reason"] = reason
	}
	if status == ReviewStatusPassed || status == ReviewStatusRejected || status == ReviewStatusFailed {
		updates["finished_at"] = Now()
	}
	return s.db.Model(&model.ReviewRun{}).Where("id = ?", id).Updates(updates).Error
}

// GetReviewRun fetches one review run (ErrNotFound when missing).
func (s *Store) GetReviewRun(id int64) (*model.ReviewRun, error) {
	var r model.ReviewRun
	if err := s.db.Where("id = ?", id).First(&r).Error; err != nil {
		return nil, err
	}
	return &r, nil
}

// CreateDefectDraft registers one topic found by a review agent. It is
// idempotent on (review_run_id, title): a repeat report merges its evidence
// items into the existing draft instead of creating a second row. The
// evidence JSON must decode to a non-empty array; unverified findings are
// rejected so they never reach the human confirmation queue.
func (s *Store) CreateDefectDraft(reviewRunID, pipelineID int64, title, severity, description, evidenceJSON string) (int64, bool, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return 0, false, fmt.Errorf("defect draft: title must not be empty")
	}
	switch severity {
	case "blocker", "major", "minor":
	case "":
		severity = "major"
	default:
		return 0, false, fmt.Errorf("defect draft: severity %q must be blocker | major | minor", severity)
	}
	items, err := decodeEvidence(evidenceJSON)
	if err != nil {
		return 0, false, err
	}
	if len(items) == 0 {
		return 0, false, fmt.Errorf("defect draft: evidence must contain at least one item (unverified findings are rejected)")
	}
	run, err := s.GetReviewRun(reviewRunID)
	if err != nil {
		return 0, false, fmt.Errorf("defect draft: review run %d: %w", reviewRunID, err)
	}

	var existing model.DefectDraft
	err = s.db.Where("review_run_id = ? AND title = ?", reviewRunID, title).First(&existing).Error
	if err == nil {
		merged := mergeEvidence(existing.Evidence, items)
		if merged != existing.Evidence {
			if err := s.db.Model(&model.DefectDraft{}).Where("id = ?", existing.ID).
				Updates(map[string]any{"evidence": merged, "updated_at": Now()}).Error; err != nil {
				return 0, false, fmt.Errorf("defect draft: merge evidence: %w", err)
			}
		}
		return existing.ID, false, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, false, fmt.Errorf("defect draft: lookup: %w", err)
	}

	d := &model.DefectDraft{
		ReviewRunID: reviewRunID, PipelineID: pipelineID,
		RepoID: run.RepoID, FeatureID: run.FeatureID,
		BaseSHA: run.BaseSHA, HeadSHA: run.HeadSHA,
		Title: title, Severity: severity, Description: description,
		Evidence: evidenceJSON, Status: DraftStatusDraft,
		CreatedAt: Now(), UpdatedAt: Now(),
	}
	if err := s.db.Create(d).Error; err != nil {
		return 0, false, fmt.Errorf("defect draft: create: %w", err)
	}
	return d.ID, true, nil
}

// ListDefectDrafts returns drafts matching the optional filters, newest first.
func (s *Store) ListDefectDrafts(status string, reviewRunID, pipelineID int64) ([]model.DefectDraft, error) {
	q := s.db.Model(&model.DefectDraft{})
	if status != "" {
		q = q.Where("status = ?", status)
	}
	if reviewRunID > 0 {
		q = q.Where("review_run_id = ?", reviewRunID)
	}
	if pipelineID > 0 {
		q = q.Where("pipeline_id = ?", pipelineID)
	}
	var out []model.DefectDraft
	if err := q.Order("created_at DESC, id DESC").Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

// ListDefectDraftsScoped narrows drafts to the caller's project scope.
func (s *Store) ListDefectDraftsScoped(status string, reviewRunID, pipelineID int64, projectIDs []int64, all bool) ([]model.DefectDraft, error) {
	if !all && len(projectIDs) == 0 {
		return []model.DefectDraft{}, nil
	}
	q := s.db.Model(&model.DefectDraft{})
	if status != "" {
		q = q.Where("status = ?", status)
	}
	if reviewRunID > 0 {
		q = q.Where("review_run_id = ?", reviewRunID)
	}
	if pipelineID > 0 {
		q = q.Where("pipeline_id = ?", pipelineID)
	}
	if !all {
		sub := s.db.Model(&model.Feature{}).Select("id").Where("project_id IN ?", projectIDs)
		q = q.Where("feature_id IN (?)", sub)
	}
	var out []model.DefectDraft
	if err := q.Order("created_at DESC, id DESC").Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

// GetDefectDraft fetches one draft (ErrNotFound when missing).
func (s *Store) GetDefectDraft(id int64) (*model.DefectDraft, error) {
	var d model.DefectDraft
	if err := s.db.Where("id = ?", id).First(&d).Error; err != nil {
		return nil, err
	}
	return &d, nil
}

// ConfirmDefectDraft is the human gate. It turns one draft into a formal
// defect with Source=review and stamps the creation event with the human
// actor. The draft keeps its own row for traceability. Returns the new
// defect key (DF0001-style).
func (s *Store) ConfirmDefectDraft(id int64, by string) (string, error) {
	d, err := s.GetDefectDraft(id)
	if err != nil {
		return "", fmt.Errorf("confirm draft: %w", err)
	}
	if d.Status != DraftStatusDraft {
		return "", fmt.Errorf("confirm draft: only a draft can be confirmed, status is %q", d.Status)
	}
	defect := &model.Defect{
		Title: d.Title, Severity: d.Severity, Status: "open", Source: "review",
		FeatureID: d.FeatureID, RepoID: d.RepoID,
		Description: d.Description, Steps: evidenceSteps(d.Evidence),
		PipelineRunID: d.PipelineID, TestCaseID: 0,
		CreatedBy: by, CreatedAt: Now(), UpdatedAt: Now(),
	}
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(defect).Error; err != nil {
			return err
		}
		if err := tx.Create(&model.DefectEvent{
			DefectID: defect.ID, FromStatus: "", ToStatus: "open", Actor: by, At: Now(),
		}).Error; err != nil {
			return err
		}
		return tx.Model(&model.DefectDraft{}).Where("id = ?", id).
			Updates(map[string]any{
				"status": DraftStatusConfirmed, "confirmed_by": by,
				"defect_id": defect.ID, "updated_at": Now(),
			}).Error
	}); err != nil {
		return "", fmt.Errorf("confirm draft: %w", err)
	}
	return defect.Key, nil
}

// RejectDefectDraft records a human decision not to file the defect.
func (s *Store) RejectDefectDraft(id int64, by string) error {
	d, err := s.GetDefectDraft(id)
	if err != nil {
		return fmt.Errorf("reject draft: %w", err)
	}
	if d.Status != DraftStatusDraft {
		return fmt.Errorf("reject draft: only a draft can be rejected, status is %q", d.Status)
	}
	return s.db.Model(&model.DefectDraft{}).Where("id = ?", id).
		Updates(map[string]any{
			"status": DraftStatusRejected, "confirmed_by": by, "updated_at": Now(),
		}).Error
}

// decodeEvidence validates the JSON array shape of the evidence column.
func decodeEvidence(raw string) ([]model.DefectEvidenceItem, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var items []model.DefectEvidenceItem
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return nil, fmt.Errorf("defect draft: evidence is not a JSON array: %w", err)
	}
	out := make([]model.DefectEvidenceItem, 0, len(items))
	for _, it := range items {
		if strings.TrimSpace(it.FileLine) == "" {
			return nil, fmt.Errorf("defect draft: every evidence item needs file_line")
		}
		out = append(out, it)
	}
	return out, nil
}

// evidenceSteps renders the evidence array as readable reproduction/location
// steps for the formal defect's Steps column.
func evidenceSteps(raw string) string {
	items, err := decodeEvidence(raw)
	if err != nil {
		return ""
	}
	var b strings.Builder
	for i, it := range items {
		fmt.Fprintf(&b, "%d. %s (%s)\n", i+1, it.FileLine, it.RuleID)
		if strings.TrimSpace(it.Snippet) != "" {
			fmt.Fprintf(&b, "   %s\n", it.Snippet)
		}
	}
	return b.String()
}

// mergeEvidence unions two evidence arrays keyed on (file_line, rule_id).
// It returns the original string unchanged when nothing new arrived, so an
// idempotent replay does not touch updated_at.
func mergeEvidence(existing string, incoming []model.DefectEvidenceItem) string {
	old, err := decodeEvidence(existing)
	if err != nil {
		old = nil
	}
	seen := make(map[string]bool, len(old)+len(incoming))
	out := make([]model.DefectEvidenceItem, 0, len(old)+len(incoming))
	for _, it := range append(old, incoming...) {
		key := it.FileLine + "|" + it.RuleID
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, it)
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return existing
	}
	return string(raw)
}
