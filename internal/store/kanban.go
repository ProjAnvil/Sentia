// Group kanban boards (spec 2026-11-19-kanban-group-board): read-only projections of the
// three role lifecycles. PM board = business requirements staged by the feature's effective
// workflow run; Dev board = system-requirement shards staged by spec/plan/pipeline progress;
// QA board = defects staged by their own status machine. Cards carry the full jump route so
// the frontend never re-derives entity keys.
package store

import (
	"time"

	"sentia/internal/model"
)

// KanbanCardMeta carries the per-view extras rendered on the card body.
type KanbanCardMeta struct {
	ProjectKey   string `json:"project_key,omitempty"`
	FeatureKey   string `json:"feature_key,omitempty"`
	FeatureTitle string `json:"feature_title,omitempty"`
	RepoName     string `json:"repo_name,omitempty"`
	// Badge is the raw status projection the card foots: run status (pm), latest pipeline
	// status (dev) or severity (qa). The frontend maps it through its own dictionaries.
	Badge        string `json:"badge,omitempty"`
	RunKey       string `json:"run_key,omitempty"`
	SRKey        string `json:"sr_key,omitempty"`
	RejectReason string `json:"reject_reason,omitempty"`
}

// KanbanCard is one card of any board view (spec §3.3). ColumnID references the view's
// column id domain (spec §2); Route is a ready-to-push SPA path.
type KanbanCard struct {
	Key        string         `json:"key"`
	ID         int64          `json:"id"`
	Title      string         `json:"title"`
	ColumnID   string         `json:"column_id"`
	Route      string         `json:"route"`
	AssigneeID int64          `json:"assignee_id"`
	Assignee   string         `json:"assignee"`
	UpdatedAt  time.Time      `json:"updated_at"`
	Meta       KanbanCardMeta `json:"meta"`
}

// KanbanColumnLimit caps one column's card count (spec §3.2): boards are not paginated,
// the newest KanbanColumnLimit cards per column survive and the caller flags truncation.
const KanbanColumnLimit = 200

// PM board column ids (spec §2.1): workflow nodes B1..B8 plus the three aux columns.
const (
	KanbanPMColumnNoRun   = "no_run"
	KanbanPMColumnDone    = "done"
	KanbanPMColumnBlocked = "blocked"
)

// effectiveRun picks the run a feature's cards stage by (spec §2.1): active runs first
// (running / waiting_gate), trunk preference (branch_of=0) among the pool, latest wins.
// runs arrive ordered updated_at DESC, id DESC — later entries win recency ties.
func effectiveRun(runs []model.WorkflowRun) *model.WorkflowRun {
	var pool []model.WorkflowRun
	for _, r := range runs {
		if r.Status == "running" || r.Status == "waiting_gate" {
			pool = append(pool, r)
		}
	}
	if len(pool) == 0 {
		pool = runs
	}
	var pick *model.WorkflowRun
	for i := range pool {
		if pick == nil || (pick.BranchOf != 0 && pool[i].BranchOf == 0) {
			pick = &pool[i]
		}
	}
	return pick
}

// pmColumn maps a run to its PM column id (spec §2.1): waiting_gate stays on its B* column
// (the card badge marks "awaiting review"); done and the blocked trio map to aux columns.
func pmColumn(r *model.WorkflowRun) string {
	if r == nil {
		return KanbanPMColumnNoRun
	}
	switch r.Status {
	case "done":
		return KanbanPMColumnDone
	case "rejected", "paused", "failed":
		return KanbanPMColumnBlocked
	}
	return r.CurrentNode
}

// KanbanPMBoard lists business-requirement cards for the PM view. mineName filters to
// features created by that user (spec §4; name-string matching is the Q1 stopgap).
func (s *Store) KanbanPMBoard(projectIDs []int64, all bool, mineName string) ([]KanbanCard, error) {
	type pmRow struct {
		ID            int64     `gorm:"column:id"`
		Key           string    `gorm:"column:key"`
		Title         string    `gorm:"column:title"`
		FeatureID     int64     `gorm:"column:feature_id"`
		FeatureKey    string    `gorm:"column:feature_key"`
		FeatureTitle  string    `gorm:"column:feature_title"`
		FeatureOwner  string    `gorm:"column:feature_owner"`
		ProjectKey    string    `gorm:"column:project_key"`
		RequirementAt time.Time `gorm:"column:requirement_at"`
	}
	q := s.db.Table("app_flow_requirements AS q").
		Select(`q.id, q.key, q.title, q.feature_id, f.key AS feature_key, f.title AS feature_title,
		  f.created_by AS feature_owner, p.key AS project_key, q.created_at AS requirement_at`).
		Joins("JOIN app_flow_features f ON f.id = q.feature_id").
		Joins("JOIN app_org_projects p ON p.id = f.project_id").
		Order("q.feature_id DESC, q.id")
	if !all {
		if len(projectIDs) == 0 {
			return []KanbanCard{}, nil
		}
		q = q.Where("f.project_id IN ?", projectIDs)
	}
	if mineName != "" {
		q = q.Where("f.created_by = ?", mineName)
	}
	rows := []pmRow{}
	if err := q.Scan(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return []KanbanCard{}, nil
	}
	fids := make([]int64, 0, len(rows))
	seen := map[int64]bool{}
	for _, r := range rows {
		if !seen[r.FeatureID] {
			seen[r.FeatureID] = true
			fids = append(fids, r.FeatureID)
		}
	}
	var runs []model.WorkflowRun
	if err := s.db.Where("feature_id IN ?", fids).Order("updated_at DESC, id DESC").Find(&runs).Error; err != nil {
		return nil, err
	}
	runsByFeature := map[int64][]model.WorkflowRun{}
	for _, r := range runs {
		runsByFeature[r.FeatureID] = append(runsByFeature[r.FeatureID], r)
	}
	out := make([]KanbanCard, 0, len(rows))
	for _, r := range rows {
		run := effectiveRun(runsByFeature[r.FeatureID])
		card := KanbanCard{
			Key: r.Key, ID: r.ID, Title: r.Title, ColumnID: pmColumn(run),
			Route:     "/projects/" + r.ProjectKey + "/features/" + r.FeatureKey,
			UpdatedAt: r.RequirementAt,
			Meta: KanbanCardMeta{
				ProjectKey: r.ProjectKey, FeatureKey: r.FeatureKey, FeatureTitle: r.FeatureTitle,
			},
		}
		if run != nil {
			card.UpdatedAt = run.UpdatedAt
			card.Meta.Badge = run.Status
			card.Meta.RunKey = run.Key
		}
		out = append(out, card)
	}
	return out, nil
}

// Dev board column ids (spec §2.2): shard progress spec → plan → pipeline lifecycle.
const (
	KanbanDevColumnNoSpec        = "no_spec"
	KanbanDevColumnSpec          = "spec"
	KanbanDevColumnPlan          = "plan"
	KanbanDevColumnImplementing  = "implementing"
	KanbanDevColumnWaitingReview = "waiting_review"
	KanbanDevColumnSuccess       = "success"
	KanbanDevColumnFailed        = "failed"
)

// devColumn maps a shard row to its Dev column id (spec §2.2): pipeline presence wins over
// the plan stage once a pipeline exists (the pipeline is the execution of that plan).
func devColumn(it SysReqListItem) string {
	if it.SpecVersionCount == 0 {
		return KanbanDevColumnNoSpec
	}
	if it.LatestPipelineID == 0 {
		if it.PlanVersionCount == 0 {
			return KanbanDevColumnSpec
		}
		return KanbanDevColumnPlan
	}
	switch it.LatestPipelineStatus {
	case "success":
		return KanbanDevColumnSuccess
	case "waiting_review":
		return KanbanDevColumnWaitingReview
	case "failed", "cancelled", "rejected", "paused":
		return KanbanDevColumnFailed
	}
	return KanbanDevColumnImplementing // queued / dispatching / coding / testing / reporting
}

// KanbanDevBoard lists system-requirement shard cards for the Dev view (spec §2.2): the
// global shard list query plus the plan-version projection; route lands on the feature's
// spec tab with the shard focused. mineID filters to the shard's assignee (spec §4).
func (s *Store) KanbanDevBoard(projectIDs []int64, all bool, mineID int64) ([]KanbanCard, error) {
	list, err := s.ListSystemRequirementsGlobal(projectIDs, all, false)
	if err != nil {
		return nil, err
	}
	out := make([]KanbanCard, 0, len(list))
	for _, it := range list {
		if mineID != 0 && it.AssigneeID != mineID {
			continue
		}
		card := KanbanCard{
			Key: it.Key, ID: it.ID, Title: it.Title, ColumnID: devColumn(it),
			Route:      "/projects/" + it.ProjectKey + "/features/" + it.FeatureKey + "?tab=spec&sr=" + it.Key,
			AssigneeID: it.AssigneeID, Assignee: it.Assignee,
			UpdatedAt: it.UpdatedAt,
			Meta: KanbanCardMeta{
				ProjectKey: it.ProjectKey, FeatureKey: it.FeatureKey, FeatureTitle: it.FeatureTitle,
				RepoName: it.RepoName, Badge: it.LatestPipelineStatus, SRKey: it.Key,
			},
		}
		out = append(out, card)
	}
	return out, nil
}

// KanbanQABoard lists defect cards for the QA view (spec §2.3): columns map 1:1 to
// Defect.Status. mine matches the reporter (created_by, name) or the lifecycle owner
// (assignee_id) — rejected cards flow back to the reporter (spec §4).
func (s *Store) KanbanQABoard(projectIDs []int64, all bool, mineName string, mineID int64) ([]KanbanCard, error) {
	type qaRow struct {
		model.Defect
		FeatureKey string `gorm:"column:feature_key"`
		ProjectKey string `gorm:"column:project_key"`
	}
	q := s.db.Table("app_quality_defects AS d").
		Select(`d.*, f.key AS feature_key, p.key AS project_key`).
		Joins("JOIN app_flow_features f ON f.id = d.feature_id").
		Joins("JOIN app_org_projects p ON p.id = f.project_id").
		Where("d.feature_id > 0"). // defensive: unanchored defects are invisible (spec §6.7)
		Order("d.updated_at DESC, d.id DESC")
	if !all {
		if len(projectIDs) == 0 {
			return []KanbanCard{}, nil
		}
		q = q.Where("f.project_id IN ?", projectIDs)
	}
	if mineName != "" || mineID != 0 {
		q = q.Where("d.created_by = ? OR d.assignee_id = ?", mineName, mineID)
	}
	rows := []qaRow{}
	if err := q.Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]KanbanCard, 0, len(rows))
	for _, r := range rows {
		card := KanbanCard{
			Key: r.Key, ID: r.ID, Title: r.Title, ColumnID: r.Status,
			Route:      "/projects/" + r.ProjectKey + "/defects/" + r.Key,
			AssigneeID: r.AssigneeID, Assignee: r.Assignee,
			UpdatedAt: r.UpdatedAt,
			Meta: KanbanCardMeta{
				ProjectKey: r.ProjectKey, FeatureKey: r.FeatureKey, FeatureTitle: r.FeatureTitle,
				Badge: r.Severity, RejectReason: r.RejectReason,
			},
		}
		out = append(out, card)
	}
	return out, nil
}

// TruncateKanbanColumns keeps the newest KanbanColumnLimit cards per column and reports
// whether any column was cut (spec §6.10). input arrives newest-first per column.
func TruncateKanbanColumns(cards []KanbanCard) ([]KanbanCard, bool) {
	counts := map[string]int{}
	out := make([]KanbanCard, 0, len(cards))
	cut := false
	for _, c := range cards {
		counts[c.ColumnID]++
		if counts[c.ColumnID] > KanbanColumnLimit {
			cut = true
			continue
		}
		out = append(out, c)
	}
	return out, cut
}
