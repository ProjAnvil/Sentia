// system_requirements.go: system requirement entities (material-linkage spec §9.3) — a business
// requirement (feature) landed onto a single microservice (repo). The source PRD item is nullable;
// one (requirement, repo) may have several rows. P0 covers entity CRUD and the default split; B4 sharding specs by it is P1 (§9.4).
package store

import (
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"sentia/internal/model"
)

func (s *Store) CreateSystemRequirement(sr *model.SystemRequirement) error {
	sr.CreatedAt = Now()
	sr.UpdatedAt = Now()
	return s.db.Create(sr).Error
}

// UpdateSystemRequirement updates a system requirement (attached repo / source item / title / description / ordering).
func (s *Store) UpdateSystemRequirement(sr *model.SystemRequirement) error {
	return s.db.Model(&model.SystemRequirement{}).Where("id = ?", sr.ID).
		Updates(map[string]any{
			"repo_id": sr.RepoID, "requirement_id": sr.RequirementID,
			"title": sr.Title, "description": sr.Description, "sort_order": sr.SortOrder,
			"updated_at": Now(),
		}).Error
}

func (s *Store) DeleteSystemRequirement(id int64) error {
	return s.db.Delete(&model.SystemRequirement{}, id).Error
}

// GetSystemRequirement fetches one by ID (ErrNotFound when missing).
func (s *Store) GetSystemRequirement(id int64) (*model.SystemRequirement, error) {
	var sr model.SystemRequirement
	if err := s.db.First(&sr, id).Error; err != nil {
		return nil, err
	}
	return &sr, nil
}

// ListSystemRequirements fetches a feature's system requirements with repo-name and item-title projections
// (item title empty when RequirementID=0); sorted by sort_order, id — stable results.
// Projected fields carry gorm:"-"; Scan does not map them (same pitfall as ListRepos); backfilled via a row struct.
func (s *Store) ListSystemRequirements(featureID int64) ([]model.SystemRequirement, error) {
	type srRow struct {
		model.SystemRequirement
		RepoName         string `gorm:"column:repo_name"`
		RequirementTitle string `gorm:"column:requirement_title"`
		AssigneeName     string `gorm:"column:assignee_name"`
	}
	rows := []srRow{}
	err := s.db.Table("app_flow_system_requirements AS sr").
		Select("sr.*, r.name AS repo_name, q.title AS requirement_title, au.name AS assignee_name").
		Joins("JOIN app_material_repos r ON r.id = sr.repo_id").
		Joins("LEFT JOIN app_flow_requirements q ON q.id = sr.requirement_id").
		Joins("LEFT JOIN sys_auth_users au ON au.id = sr.assignee_id").
		Where("sr.feature_id = ?", featureID).
		Order("sr.sort_order, sr.id").Scan(&rows).Error
	out := make([]model.SystemRequirement, len(rows))
	for i := range rows {
		rows[i].SystemRequirement.RepoName = rows[i].RepoName
		rows[i].SystemRequirement.RequirementTitle = rows[i].RequirementTitle
		rows[i].SystemRequirement.Assignee = rows[i].AssigneeName
		out[i] = rows[i].SystemRequirement
	}
	return out, err
}

// SysReqListItem is one row of the global system-requirements list (sidebar IA spec §3/§5):
// the shard plus feature/repo projections, spec-version count and running-pipeline count.
// Implementation-page extensions (2026-11-19): assignee + the latest pipeline (id/status) and
// the latest spec version/frozen state — the 实现 page renders exactly these.
type SysReqListItem struct {
	ID                   int64     `json:"id"`
	Key                  string    `json:"key"`
	FeatureID            int64     `json:"feature_id"`
	FeatureKey           string    `json:"feature_key"`
	FeatureTitle         string    `json:"feature_title"`
	ProjectID            int64     `json:"project_id"`
	ProjectKey           string    `json:"project_key"`
	RepoID               int64     `json:"repo_id"`
	RepoName             string    `json:"repo_name"`
	Title                string    `json:"title"`
	RequirementID        int64     `json:"requirement_id"`
	RequirementKey       string    `json:"requirement_key"`
	RequirementTitle     string    `json:"requirement_title"`
	SpecVersionCount     int64     `json:"spec_version_count"`
	PlanVersionCount     int64     `json:"plan_version_count"`
	RunningPipelines     int64     `json:"running_pipelines"`
	AssigneeID           int64     `json:"assignee_id"`
	Assignee             string    `json:"assignee"`
	LatestPipelineID     int64     `json:"latest_pipeline_id"`
	LatestPipelineStatus string    `json:"latest_pipeline_status"`
	LatestSpecVersion    int64     `json:"latest_spec_version"`
	LatestSpecFrozen     bool      `json:"latest_spec_frozen"`
	UpdatedAt            time.Time `json:"updated_at"`
}

// sysReqRunningStatuses builds the SQL IN-list of running statuses for the running-pipeline
// count. Single source of truth: pipelineRunningStatuses (agent.go) — the same aggregate the
// kanban "running" summary uses (queued intentionally excluded: it has not started executing).
func sysReqRunningStatusSQL() string {
	quoted := make([]string, len(pipelineRunningStatuses))
	for i, s := range pipelineRunningStatuses {
		quoted[i] = "'" + s + "'"
	}
	return "(" + strings.Join(quoted, ",") + ")"
}

// ListSystemRequirementsGlobal lists system requirements across features for the new
// /system-requirements page (sidebar IA §3/§5): joins features (project filter + title) and
// repos (name), LEFT JOINs the source requirement (0 = technical requirement, empty title),
// and carries correlated subqueries — shard spec versions, running pipelines (status IN the
// running set), and the implementation-page projections (latest pipeline id/status, latest
// spec version/frozen). executionsOnly (view=executions) keeps only shards with
// running_pipelines > 0. all=false narrows to the given project ids (empty slice = none).
func (s *Store) ListSystemRequirementsGlobal(projectIDs []int64, all, executionsOnly bool) ([]SysReqListItem, error) {
	runningSQL := "SELECT COUNT(*) FROM app_agent_pipelines ap WHERE ap.system_requirement_id = sr.id AND ap.status IN " + sysReqRunningStatusSQL()
	q := s.db.Table("app_flow_system_requirements AS sr").
		Select(`sr.id, sr.key, sr.feature_id, f.key AS feature_key, f.title AS feature_title, f.project_id, p.key AS project_key,
		  sr.repo_id, r.name AS repo_name, sr.title, sr.requirement_id,
		  COALESCE(q.key, '') AS requirement_key, COALESCE(q.title, '') AS requirement_title,
		  (SELECT COUNT(*) FROM app_flow_specs sp WHERE sp.system_requirement_id = sr.id) AS spec_version_count,
		  (SELECT COUNT(*) FROM app_flow_plans pl WHERE pl.system_requirement_id = sr.id) AS plan_version_count,
		  (` + runningSQL + `) AS running_pipelines,
		  sr.assignee_id AS assignee_id, COALESCE(au.name, '') AS assignee,
		  COALESCE((SELECT ap.id FROM app_agent_pipelines ap WHERE ap.system_requirement_id = sr.id ORDER BY ap.id DESC LIMIT 1), 0) AS latest_pipeline_id,
		  COALESCE((SELECT ap.status FROM app_agent_pipelines ap WHERE ap.system_requirement_id = sr.id ORDER BY ap.id DESC LIMIT 1), '') AS latest_pipeline_status,
		  COALESCE((SELECT sp.version FROM app_flow_specs sp WHERE sp.id = (SELECT MAX(sp2.id) FROM app_flow_specs sp2 WHERE sp2.system_requirement_id = sr.id)), 0) AS latest_spec_version,
		  COALESCE((SELECT sp.frozen FROM app_flow_specs sp WHERE sp.id = (SELECT MAX(sp2.id) FROM app_flow_specs sp2 WHERE sp2.system_requirement_id = sr.id)), 0) AS latest_spec_frozen,
		  sr.updated_at`).
		Joins("JOIN app_flow_features f ON f.id = sr.feature_id").
		Joins("JOIN app_org_projects p ON p.id = f.project_id").
		Joins("JOIN app_material_repos r ON r.id = sr.repo_id").
		Joins("LEFT JOIN app_flow_requirements q ON q.id = sr.requirement_id").
		Joins("LEFT JOIN sys_auth_users au ON au.id = sr.assignee_id").
		Order("sr.feature_id DESC, sr.sort_order, sr.id")
	if !all {
		if len(projectIDs) == 0 {
			return []SysReqListItem{}, nil
		}
		q = q.Where("f.project_id IN ?", projectIDs)
	}
	if executionsOnly {
		q = q.Where("(" + runningSQL + ") > 0")
	}
	out := []SysReqListItem{}
	err := q.Scan(&out).Error
	return out, err
}

// SetShardAssignee writes the implementation-owner marker on a system-requirement shard
// (implementation page, 2026-11-19): keyed by user id (display names resolve at read time);
// an ownership marker only — it never changes shard/spec state. 0 clears the marker.
func (s *Store) SetShardAssignee(id int64, assigneeID int64) error {
	res := s.db.Model(&model.SystemRequirement{}).
		Where("id = ?", id).
		Updates(map[string]any{"assignee_id": assigneeID, "updated_at": Now()})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// GenerateDefaultSystemRequirements: one-click default split (spec §9.3) — the feature's
// requirement_repos rows expand 1:1 into system requirements (title = item title @ repo name, description
// inherited from the item). Idempotent: an existing (requirement, repo) expansion is not recreated; returns the newly created count.
func (s *Store) GenerateDefaultSystemRequirements(featureID int64, createdBy string) (int, error) {
	// requirement x repo combinations of the feature (item-level attachments are the default-split input)
	type comboRow struct {
		RequirementID    int64  `gorm:"column:requirement_id"`
		RepoID           int64  `gorm:"column:repo_id"`
		RequirementTitle string `gorm:"column:requirement_title"`
		Description      string `gorm:"column:description"`
		RepoName         string `gorm:"column:repo_name"`
	}
	combos := []comboRow{}
	err := s.db.Table("app_flow_requirement_repos AS rr").
		Select("rr.requirement_id, rr.repo_id, q.title AS requirement_title, q.description, r.name AS repo_name").
		Joins("JOIN app_flow_requirements q ON q.id = rr.requirement_id").
		Joins("JOIN app_material_repos r ON r.id = rr.repo_id").
		Where("q.feature_id = ?", featureID).
		Order("rr.requirement_id, rr.repo_id").Scan(&combos).Error
	if err != nil {
		return 0, err
	}
	if len(combos) == 0 {
		return 0, nil // empty attachment = nothing to generate (spec §9.8: guide back to B2, no silent heuristics)
	}
	// existing (requirement, repo) expansions (including manually split rows: any row of the same combination counts as expanded)
	type existRow struct {
		RequirementID int64 `gorm:"column:requirement_id"`
		RepoID        int64 `gorm:"column:repo_id"`
	}
	exists := []existRow{}
	if err := s.db.Model(&model.SystemRequirement{}).
		Select("requirement_id, repo_id").
		Where("feature_id = ? AND requirement_id > 0", featureID).Scan(&exists).Error; err != nil {
		return 0, err
	}
	seen := make(map[[2]int64]bool, len(exists))
	for _, e := range exists {
		seen[[2]int64{e.RequirementID, e.RepoID}] = true
	}

	created := 0
	err = s.db.Transaction(func(tx *gorm.DB) error {
		for i, c := range combos {
			if seen[[2]int64{c.RequirementID, c.RepoID}] {
				continue
			}
			sr := &model.SystemRequirement{
				FeatureID:     featureID,
				RepoID:        c.RepoID,
				RequirementID: c.RequirementID,
				Title:         fmt.Sprintf("%s @ %s", c.RequirementTitle, c.RepoName),
				Description:   c.Description,
				SortOrder:     i,
				CreatedBy:     createdBy,
			}
			if err := tx.Create(sr).Error; err != nil {
				return err
			}
			created++
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return created, nil
}
