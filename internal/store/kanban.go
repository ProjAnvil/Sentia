// Role boards project business stages without changing underlying workflow states.
package store

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"gorm.io/gorm"
)

type KanbanCardMeta struct {
	ProjectKey   string `json:"project_key,omitempty"`
	FeatureKey   string `json:"feature_key,omitempty"`
	FeatureTitle string `json:"feature_title,omitempty"`
	RepoName     string `json:"repo_name,omitempty"`
	Badge        string `json:"badge,omitempty"`
	SRKey        string `json:"sr_key,omitempty"`
	RejectReason string `json:"reject_reason,omitempty"`
	Environment  string `json:"environment,omitempty"`
	Total        int    `json:"total,omitempty"`
	Passed       int    `json:"passed,omitempty"`
	Failed       int    `json:"failed,omitempty"`
	Blocked      bool   `json:"blocked,omitempty"`
}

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

const KanbanColumnLimit = 200

func (s *Store) boardFeatures(projectIDs []int64, all bool, mineName string) *gorm.DB {
	q := s.db.Table("app_flow_features AS f").
		Joins("JOIN app_org_projects p ON p.id = f.project_id")
	if !all {
		q = q.Where("f.project_id IN ?", projectIDs)
	}
	if mineName != "" {
		q = q.Where("f.created_by = ?", mineName)
	}
	return q
}

func pmColumn(state string) string {
	switch state {
	case "specified", "planned", "implementing":
		return "development"
	case "in_test":
		return "testing"
	case "accepted":
		return "acceptance"
	case "released", "archived":
		return "released"
	default:
		return "not_started"
	}
}

// One card per feature, including drafts not yet split into requirements.
func (s *Store) KanbanPMBoard(projectIDs []int64, all bool, mineName string) ([]KanbanCard, error) {
	var rows []struct {
		ID                                       int64
		Key, Title, State, CreatedBy, ProjectKey string
		Environment                              string
		UpdatedAt                                time.Time
	}
	err := s.boardFeatures(projectIDs, all, mineName).
		Select(`f.id, f.key, f.title, f.state, f.created_by, f.updated_at, p.key AS project_key,
			(SELECT n.acceptance_env FROM app_flow_runs w JOIN app_flow_nodes n ON n.run_id=w.id AND n.node_id='B7'
			 WHERE w.feature_id=f.id AND w.current_node='B7' AND w.status='waiting_gate' AND n.status='waiting_gate'
			 ORDER BY w.updated_at DESC, w.id DESC LIMIT 1) AS environment`).
		Order("f.updated_at DESC, f.id DESC").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	var progress []struct {
		FeatureID        int64
		Total, Completed int
	}
	err = s.boardFeatures(projectIDs, all, mineName).
		Joins("JOIN app_flow_system_requirements sr ON sr.feature_id=f.id").
		Joins(latestDeliveryJoin).
		Select("f.id AS feature_id, COUNT(*) AS total, SUM(" + deliveryCompleteSQL + ") AS completed").
		Group("f.id").Scan(&progress).Error
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]KanbanCardMeta, len(progress))
	for _, p := range progress {
		byID[p.FeatureID] = KanbanCardMeta{Total: p.Total, Passed: p.Completed}
	}
	out := make([]KanbanCard, 0, len(rows))
	for _, r := range rows {
		meta := byID[r.ID]
		meta.ProjectKey, meta.FeatureKey = r.ProjectKey, r.Key
		column := pmColumn(r.State)
		if r.State == "in_test" && r.Environment != "" {
			column, meta.Environment = "acceptance", r.Environment
		}
		if r.State == "accepted" {
			meta.Badge = "awaiting_release"
		}
		out = append(out, KanbanCard{
			Key: r.Key, ID: r.ID, Title: r.Title, ColumnID: column,
			Route:     "/projects/" + r.ProjectKey + "/features/" + r.Key,
			UpdatedAt: r.UpdatedAt, Assignee: r.CreatedBy,
			Meta: meta,
		})
	}
	return out, nil
}

func devColumn(it SysReqListItem) string {
	if it.DeliveryComplete {
		return "done"
	}
	if it.LatestPipelineID != 0 {
		return "development"
	}
	return "design"
}

func (s *Store) KanbanDevBoard(projectIDs []int64, all bool, mineID int64) ([]KanbanCard, error) {
	list, err := s.ListSystemRequirementsGlobal(projectIDs, all, "spec")
	if err != nil {
		return nil, err
	}
	out := make([]KanbanCard, 0, len(list))
	for _, it := range list {
		if mineID != 0 && it.AssigneeID != mineID {
			continue
		}
		out = append(out, KanbanCard{
			Key: it.Key, ID: it.ID, Title: it.Title, ColumnID: devColumn(it),
			Route:      "/projects/" + it.ProjectKey + "/features/" + it.FeatureKey + "?tab=spec&sr=" + it.Key,
			AssigneeID: it.AssigneeID, Assignee: it.Assignee, UpdatedAt: it.UpdatedAt,
			Meta: KanbanCardMeta{
				ProjectKey: it.ProjectKey, FeatureKey: it.FeatureKey, FeatureTitle: it.FeatureTitle,
				RepoName: it.RepoName, Badge: it.LatestPipelineStatus, SRKey: it.Key,
			},
		})
	}
	return out, nil
}

// QA can pick up one delivered shard while the rest of its feature is still in development.
func (s *Store) KanbanTestBoard(projectIDs []int64, all bool, mineID int64) ([]KanbanCard, error) {
	list, err := s.ListSystemRequirementsGlobal(projectIDs, all, "spec")
	if err != nil {
		return nil, err
	}
	type summary struct {
		ShardID               int64
		Total, Passed, Failed int
		Regression, Blocked   bool
		TesterID              int64
		Tester                string
	}
	var rows []summary
	err = s.boardFeatures(projectIDs, all, "").
		Joins("JOIN app_flow_system_requirements sr ON sr.feature_id=f.id").
		Joins(`LEFT JOIN app_quality_test_cases tc ON tc.system_requirement_id=sr.id AND tc.feature_id=f.id`).
		Joins(`LEFT JOIN app_flow_nodes gate ON gate.node_id='B6' AND gate.run_id=(
			SELECT w.id FROM app_flow_runs w WHERE w.feature_id=f.id ORDER BY w.updated_at DESC, w.id DESC LIMIT 1)`).
		Joins("LEFT JOIN sys_auth_users u ON u.id=gate.assignee_id").
		Select(`sr.id AS shard_id, COUNT(tc.id) AS total,
			COUNT(CASE WHEN tc.result='pass' THEN 1 END) AS passed,
			COUNT(CASE WHEN tc.result='fail' THEN 1 END) AS failed,
			MAX(EXISTS(SELECT 1 FROM app_quality_defects d WHERE d.feature_id=f.id AND d.test_case_id=tc.id AND d.status='fixed')) AS regression,
			MAX(EXISTS(SELECT 1 FROM app_quality_defects d WHERE d.feature_id=f.id AND d.test_case_id=tc.id AND d.status NOT IN ('verified','wont_fix'))) AS blocked,
			COALESCE(u.id,0) AS tester_id, COALESCE(u.name,'') AS tester`).
		Group("sr.id").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]summary, len(rows))
	for _, r := range rows {
		byID[r.ShardID] = r
	}
	out := make([]KanbanCard, 0, len(list))
	for _, sr := range list {
		r := byID[sr.ID]
		if !sr.DeliveryComplete || (mineID != 0 && mineID != r.TesterID) {
			continue
		}
		stage := "pending"
		switch {
		case r.Regression:
			stage = "regression"
		case r.Total > 0 && r.Passed == r.Total && !r.Blocked:
			stage = "passed"
		case r.Passed+r.Failed > 0 || r.Blocked:
			stage = "testing"
		}
		out = append(out, KanbanCard{
			ID: sr.ID, Key: sr.Key, Title: sr.Title, ColumnID: stage, UpdatedAt: sr.UpdatedAt,
			Route:      fmt.Sprintf("/test-cases?system_requirement_id=%d", sr.ID),
			AssigneeID: r.TesterID, Assignee: r.Tester,
			Meta: KanbanCardMeta{ProjectKey: sr.ProjectKey, FeatureKey: sr.FeatureKey, FeatureTitle: sr.FeatureTitle,
				SRKey: sr.Key, RepoName: sr.RepoName, Total: r.Total, Passed: r.Passed, Failed: r.Failed, Blocked: r.Blocked},
		})
	}
	return out, nil
}

func qaColumn(status string) string {
	switch status {
	case "in_progress":
		return "fixing"
	case "fixed":
		return "verification"
	case "verified", "wont_fix":
		return "closed"
	default:
		return "open" // Rejected defects return to the reporter.
	}
}

func (s *Store) KanbanQABoard(projectIDs []int64, all bool, mineName string, mineID int64) ([]KanbanCard, error) {
	var rows []struct {
		ID, AssigneeID                                       int64
		Key, Title, Status, Severity, Assignee, RejectReason string
		FeatureKey, FeatureTitle, ProjectKey                 string
		UpdatedAt                                            time.Time
	}
	q := s.boardFeatures(projectIDs, all, "").
		Joins("JOIN app_quality_defects d ON d.feature_id = f.id").
		Joins("LEFT JOIN sys_auth_users u ON u.id = d.assignee_id").
		Select(`d.id, d.key, d.title, d.status, d.severity, d.assignee_id, COALESCE(u.name, '') AS assignee, d.reject_reason,
			d.updated_at, f.key AS feature_key, f.title AS feature_title, p.key AS project_key`).
		Order("d.updated_at DESC, d.id DESC")
	if mineName != "" || mineID != 0 {
		q = q.Where("d.created_by = ? OR d.assignee_id = ?", mineName, mineID)
	}
	if err := q.Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]KanbanCard, 0, len(rows))
	for _, r := range rows {
		out = append(out, KanbanCard{
			Key: r.Key, ID: r.ID, Title: r.Title, ColumnID: qaColumn(r.Status),
			Route:      "/projects/" + r.ProjectKey + "/defects/" + r.Key,
			AssigneeID: r.AssigneeID, Assignee: r.Assignee, UpdatedAt: r.UpdatedAt,
			Meta: KanbanCardMeta{
				ProjectKey: r.ProjectKey, FeatureKey: r.FeatureKey, FeatureTitle: r.FeatureTitle,
				Badge: r.Severity, RejectReason: r.RejectReason,
			},
		})
	}
	return out, nil
}

// Releases have no separate owner; "mine" follows the parent feature creator.
func (s *Store) KanbanOpsBoard(projectIDs []int64, all bool, mineName string) ([]KanbanCard, error) {
	var rows []struct {
		ID                                              int64
		Key, Version, ProductionStatus, WebhookStatus   string
		FeatureKey, FeatureTitle, ProjectKey, CreatedBy string
		CreatedAt                                       time.Time
	}
	err := s.boardFeatures(projectIDs, all, mineName).
		Joins("JOIN app_flow_releases r ON r.feature_id = f.id").
		Select(`r.id, r.key, r.version, r.production_status, r.webhook_status, r.created_at,
			f.key AS feature_key, f.title AS feature_title, f.created_by, p.key AS project_key`).
		Order("r.created_at DESC, r.id DESC").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]KanbanCard, 0, len(rows))
	for _, r := range rows {
		column := r.ProductionStatus
		if column == "" {
			column = "preparing"
		} else if column == "pending" {
			column = "pending_release"
		}
		out = append(out, KanbanCard{
			Key: r.Key, ID: r.ID, Title: r.FeatureTitle, ColumnID: column,
			Route:    "/releases?release=" + url.QueryEscape(r.Key),
			Assignee: r.CreatedBy, UpdatedAt: r.CreatedAt,
			Meta: KanbanCardMeta{ProjectKey: r.ProjectKey, FeatureKey: r.FeatureKey, Badge: r.Version, Blocked: strings.HasPrefix(r.WebhookStatus, "failed:")},
		})
	}
	return out, nil
}

// TruncateKanbanColumns caps each aggregated stage independently.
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
