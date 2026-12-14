// system_requirements.go: system requirement entities (material-linkage spec §9.3) — a business
// requirement (feature) landed onto a single microservice (repo). The source PRD item is nullable;
// one (requirement, repo) may have several rows. P0 covers entity CRUD and the default split; B4 sharding specs by it is P1 (§9.4).
package store

import (
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"sentia/internal/model"
)

func (s *Store) CreateSystemRequirement(sr *model.SystemRequirement) error {
	sr.CreatedAt = Now()
	sr.UpdatedAt = Now()
	return s.inKBTx(func(tx *gorm.DB) error {
		res := tx.Create(sr)
		return recordKBChangeForResult(tx, res, "sr", sr.ID, sr.FeatureID, featureProjectID(tx, sr.FeatureID))
	})
}

// UpdateSystemRequirement updates a system requirement (attached repo / source item / title / description / ordering).
func (s *Store) UpdateSystemRequirement(sr *model.SystemRequirement) error {
	return s.inKBTx(func(tx *gorm.DB) error {
		res := tx.Model(&model.SystemRequirement{}).Where("id = ?", sr.ID).
			Updates(map[string]any{
				"repo_id": sr.RepoID, "requirement_id": sr.RequirementID,
				"title": sr.Title, "description": sr.Description, "sort_order": sr.SortOrder,
				"manual_delivery_pipeline_id": gorm.Expr("CASE WHEN repo_id = ? THEN manual_delivery_pipeline_id END", sr.RepoID),
				"updated_at":                  Now(),
			})
		return recordKBChangeForResult(tx, res, "sr", sr.ID, sr.FeatureID, featureProjectID(tx, sr.FeatureID))
	})
}

func (s *Store) DeleteSystemRequirement(id int64) error {
	return s.inKBTx(func(tx *gorm.DB) error {
		featureID := shardFeatureID(tx, id)
		res := tx.Delete(&model.SystemRequirement{}, id)
		return recordKBChangeForResult(tx, res, "sr", id, featureID, featureProjectID(tx, featureID))
	})
}

// shardFeatureID resolves a system requirement's feature for outbox rows.
func shardFeatureID(tx *gorm.DB, id int64) int64 {
	var found []int64
	_ = tx.Model(&model.SystemRequirement{}).Where("id = ?", id).Pluck("feature_id", &found).Error
	if len(found) == 0 {
		return 0
	}
	return found[0]
}

// GetSystemRequirement fetches one by ID (ErrNotFound when missing).
func (s *Store) GetSystemRequirement(id int64) (*model.SystemRequirement, error) {
	var sr model.SystemRequirement
	if err := s.db.First(&sr, id).Error; err != nil {
		return nil, err
	}
	return &sr, nil
}

// All delivery consumers use the same latest attempt, including retries and multiple shards on one repo.
const latestDeliveryJoin = `LEFT JOIN app_agent_pipelines ap ON ap.id = (
	SELECT MAX(pipeline.id) FROM app_agent_pipelines pipeline
	WHERE pipeline.system_requirement_id = sr.id AND pipeline.feature_id = sr.feature_id AND pipeline.repo_id = sr.repo_id)`

const deliveryCompleteSQL = `(COALESCE(ap.status, '') = 'success' OR COALESCE(sr.manual_delivery_pipeline_id, -1) = COALESCE(ap.id, 0))`

var errDeliveryPending = fmt.Errorf("complete all system requirements before testing: %w", ErrFeatureStateInvalid)

func checkDelivery(tx *gorm.DB, featureID int64) error {
	var pending int64
	if err := tx.Table("app_flow_system_requirements AS sr").Joins(latestDeliveryJoin).
		Where("sr.feature_id = ? AND NOT "+deliveryCompleteSQL, featureID).Count(&pending).Error; err != nil {
		return err
	}
	if pending > 0 {
		return errDeliveryPending
	}
	return nil
}

// Completing one shard is valid even while its siblings are pending.
func advanceAfterDelivery(tx *gorm.DB, featureID int64, by string, userID int64) error {
	err := advanceFeatureTx(tx, featureID, "in_test", by, userID)
	if errors.Is(err, errDeliveryPending) {
		return nil
	}
	return err
}

func (s *Store) CompleteSystemRequirement(id int64, by string, userID int64) error {
	return s.inKBTx(func(tx *gorm.DB) error {
		var row struct {
			FeatureID  int64
			State      string
			PipelineID int64
			Status     string
			Complete   bool
		}
		if err := tx.Table("app_flow_system_requirements AS sr").
			Select("sr.feature_id, f.state, COALESCE(ap.id, 0) AS pipeline_id, COALESCE(ap.status, '') AS status, "+deliveryCompleteSQL+" AS complete").
			Joins("JOIN app_flow_features f ON f.id = sr.feature_id").Joins(latestDeliveryJoin).
			Where("sr.id = ?", id).Take(&row).Error; err != nil {
			return err
		}
		if row.Complete {
			return nil
		}
		if row.State != "planned" && row.State != "implementing" && row.State != "in_test" {
			return fmt.Errorf("manual delivery requires planned, implementing or in_test: %w", ErrFeatureStateInvalid)
		}
		if row.PipelineID != 0 && !pipelineTerminal(row.Status) {
			return fmt.Errorf("finish or cancel the current pipeline first: %w", ErrPipelineStateInvalid)
		}
		res := tx.Model(&model.SystemRequirement{}).Where("id = ?", id).
			Updates(map[string]any{"manual_delivery_pipeline_id": row.PipelineID, "updated_at": Now()})
		if err := recordKBChangeForResult(tx, res, "sr", id, row.FeatureID, featureProjectID(tx, row.FeatureID)); err != nil {
			return err
		}
		(&Store{db: tx}).Audit(userID, by, "system_requirement.complete", "system_requirement", id, fmt.Sprintf("pipeline=%d", row.PipelineID))
		return advanceAfterDelivery(tx, row.FeatureID, by, userID)
	})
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
		Complete         bool   `gorm:"column:complete"`
		PipelineStatus   string `gorm:"column:pipeline_status"`
	}
	rows := []srRow{}
	err := s.db.Table("app_flow_system_requirements AS sr").
		Select("sr.*, r.name AS repo_name, q.title AS requirement_title, au.name AS assignee_name, "+deliveryCompleteSQL+" AS complete, COALESCE(ap.status, '') AS pipeline_status").
		Joins(latestDeliveryJoin).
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
		rows[i].SystemRequirement.DeliveryComplete = rows[i].Complete
		rows[i].SystemRequirement.LatestPipelineStatus = rows[i].PipelineStatus
		out[i] = rows[i].SystemRequirement
	}
	return out, err
}

// SysReqListItem is one row of the global system-requirements/tasks lists (2026-11-20 concept
// unification: a system requirement IS its spec document, tasks are the plan documents): the
// system requirement plus feature/repo projections and the latest version of the page's doc
// kind — version number, reviewing|final status and the doc-side updated_at. Implementation-page
// extensions: assignee + the latest pipeline (id/status).
type SysReqListItem struct {
	ID                   int64     `json:"id"`
	Key                  string    `json:"key"`
	FeatureID            int64     `json:"feature_id"`
	FeatureKey           string    `json:"feature_key"`
	FeatureTitle         string    `json:"feature_title"`
	FeatureState         string    `json:"feature_state"`
	ProjectID            int64     `json:"project_id"`
	ProjectKey           string    `json:"project_key"`
	RepoID               int64     `json:"repo_id"`
	RepoName             string    `json:"repo_name"`
	Title                string    `json:"title"`
	RequirementID        int64     `json:"requirement_id"`
	RequirementKey       string    `json:"requirement_key"`
	RequirementTitle     string    `json:"requirement_title"`
	AssigneeID           int64     `json:"assignee_id"`
	Assignee             string    `json:"assignee"`
	LatestPipelineID     int64     `json:"latest_pipeline_id"`
	LatestPipelineStatus string    `json:"latest_pipeline_status"`
	DeliveryComplete     bool      `json:"delivery_complete"`
	LatestVersion        int64     `json:"latest_version"` // latest doc version of the page kind (0 = no doc yet)
	LatestStatus         string    `json:"latest_status"`  // "" | reviewing | final
	HasSpec              bool      `json:"has_spec"`       // any spec version exists (kanban dev board)
	HasPlan              bool      `json:"has_plan"`       // any plan version exists (kanban dev board)
	UpdatedAt            time.Time `json:"updated_at"`     // latest doc created_at, falls back to sr.updated_at
}

// ListSystemRequirementsGlobal lists system requirements across features for the
// /system-requirements (spec) and /tasks (plan) pages: joins features (project filter + title)
// and repos (name), LEFT JOINs the source requirement (0 = technical requirement, empty title),
// and carries correlated subqueries for the latest version of the given doc kind plus the
// implementation-page projections (assignee, latest pipeline id/status). kind=DocPlan keeps
// only system requirements that have at least one plan version. all=false narrows to the given
// project ids (empty slice = none).
func (s *Store) ListSystemRequirementsGlobal(projectIDs []int64, all bool, kind string) ([]SysReqListItem, error) {
	docTable := "app_flow_specs"
	if kind == "plan" {
		docTable = "app_flow_plans"
	}
	latestID := fmt.Sprintf("(SELECT MAX(d2.id) FROM %s d2 WHERE d2.system_requirement_id = sr.id)", docTable)
	q := s.db.Table("app_flow_system_requirements AS sr").
		Select(`sr.id, sr.key, sr.feature_id, f.key AS feature_key, f.title AS feature_title, f.state AS feature_state, f.project_id, p.key AS project_key,
		  sr.repo_id, r.name AS repo_name, sr.title, sr.requirement_id,
		  COALESCE(q.key, '') AS requirement_key, COALESCE(q.title, '') AS requirement_title,
		  sr.assignee_id AS assignee_id, COALESCE(au.name, '') AS assignee,
		  COALESCE(ap.id, 0) AS latest_pipeline_id, COALESCE(ap.status, '') AS latest_pipeline_status,
		  ` + deliveryCompleteSQL + ` AS delivery_complete,
		  COALESCE((SELECT d.version FROM ` + docTable + ` d WHERE d.id = ` + latestID + `), 0) AS latest_version,
		  COALESCE((SELECT d.status FROM ` + docTable + ` d WHERE d.id = ` + latestID + `), '') AS latest_status,
		  EXISTS (SELECT 1 FROM app_flow_specs sp WHERE sp.system_requirement_id = sr.id) AS has_spec,
		  EXISTS (SELECT 1 FROM app_flow_plans pl WHERE pl.system_requirement_id = sr.id) AS has_plan,
		  COALESCE((SELECT d.created_at FROM ` + docTable + ` d WHERE d.id = ` + latestID + `), sr.updated_at) AS updated_at`).
		Joins("JOIN app_flow_features f ON f.id = sr.feature_id").
		Joins("JOIN app_org_projects p ON p.id = f.project_id").
		Joins(latestDeliveryJoin).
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
	if kind == "plan" {
		q = q.Where("EXISTS (SELECT 1 FROM app_flow_plans d WHERE d.system_requirement_id = sr.id)")
	}
	out := []SysReqListItem{}
	err := q.Scan(&out).Error
	return out, err
}

// SetShardAssignee writes the implementation-owner marker on a system-requirement shard
// (implementation page, 2026-11-19): keyed by user id (display names resolve at read time);
// an ownership marker only — it never changes shard/spec state. 0 clears the marker.
func (s *Store) SetShardAssignee(id int64, assigneeID int64) error {
	return s.inKBTx(func(tx *gorm.DB) error {
		featureID := shardFeatureID(tx, id)
		res := tx.Model(&model.SystemRequirement{}).
			Where("id = ?", id).
			Updates(map[string]any{"assignee_id": assigneeID, "updated_at": Now()})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrNotFound
		}
		return recordKBChange(tx, "sr", id, featureID, featureProjectID(tx, featureID))
	})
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
	err = s.inKBTx(func(tx *gorm.DB) error {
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
		if created == 0 {
			return nil
		}
		return recordKBChange(tx, "sr", featureID, featureID, featureProjectID(tx, featureID))
	})
	if err != nil {
		return 0, err
	}
	return created, nil
}
