// system_requirements.go: system requirement entities (material-linkage spec §9.3) — a business
// requirement (feature) landed onto a single microservice (repo). The source PRD item is nullable;
// one (requirement, repo) may have several rows. P0 covers entity CRUD and the default split; B4 sharding specs by it is P1 (§9.4).
package store

import (
	"fmt"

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
	}
	rows := []srRow{}
	err := s.db.Table("system_requirements AS sr").
		Select("sr.*, r.name AS repo_name, q.title AS requirement_title").
		Joins("JOIN repos r ON r.id = sr.repo_id").
		Joins("LEFT JOIN requirements q ON q.id = sr.requirement_id").
		Where("sr.feature_id = ?", featureID).
		Order("sr.sort_order, sr.id").Scan(&rows).Error
	out := make([]model.SystemRequirement, len(rows))
	for i := range rows {
		rows[i].SystemRequirement.RepoName = rows[i].RepoName
		rows[i].SystemRequirement.RequirementTitle = rows[i].RequirementTitle
		out[i] = rows[i].SystemRequirement
	}
	return out, err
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
	err := s.db.Table("requirement_repos AS rr").
		Select("rr.requirement_id, rr.repo_id, q.title AS requirement_title, q.description, r.name AS repo_name").
		Joins("JOIN requirements q ON q.id = rr.requirement_id").
		Joins("JOIN repos r ON r.id = rr.repo_id").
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
