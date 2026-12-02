// feature_repos.go: PRD (feature) <-> repo one-hop association (material-linkage spec §9.2, ADR 0003 style).
// Coexists with item-level requirement_repos: feature_repos is the PRD-level explicit declaration, grow-only —
// newly attached repos are merged automatically (see SetRequirementRepos); removal requires a manual full replacement.
package store

import (
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"sentia/internal/model"
)

// SetFeatureRepos fully replaces a feature's PRD-level microservice declarations (dedup, then delete+insert in a
// transaction; empty list = clear). Idempotent: resubmitting the same set changes nothing.
func (s *Store) SetFeatureRepos(featureID int64, repoIDs []int64) error {
	// dedup (duplicate rows would hit the unique constraint under the composite primary key)
	seen := make(map[int64]bool, len(repoIDs))
	uniq := make([]int64, 0, len(repoIDs))
	for _, id := range repoIDs {
		if !seen[id] {
			seen[id] = true
			uniq = append(uniq, id)
		}
	}
	return s.inKBTx(func(tx *gorm.DB) error {
		removed := tx.Where("feature_id = ?", featureID).Delete(&model.FeatureRepo{})
		if removed.Error != nil {
			return removed.Error
		}
		if len(uniq) == 0 {
			if removed.RowsAffected == 0 {
				return nil
			}
			return recordKBChange(tx, "feature", featureID, featureID, featureProjectID(tx, featureID))
		}
		rows := make([]model.FeatureRepo, len(uniq))
		for i, rid := range uniq {
			rows[i] = model.FeatureRepo{FeatureID: featureID, RepoID: rid}
		}
		res := tx.Create(&rows)
		return recordKBChangeForResult(tx, res, "feature", featureID, featureID, featureProjectID(tx, featureID))
	})
}

// ListFeatureRepos fetches a feature's PRD-level declared repo IDs (sorted by repo_id, stable results).
// Query failure (table missing, first-startup window) safely returns empty.
func (s *Store) ListFeatureRepos(featureID int64) []int64 {
	out := []int64{}
	_ = s.db.Model(&model.FeatureRepo{}).Where("feature_id = ?", featureID).
		Order("repo_id").Pluck("repo_id", &out).Error
	return out
}

// addFeatureRepos merges additions into the PRD-level declarations inside a transaction (conflicts ignored,
// idempotent): called at the requirement_repos write point of the B2 attachment (spec §9.2); never deletes existing declarations.
func addFeatureRepos(tx *gorm.DB, featureID int64, repoIDs []int64) error {
	rows := make([]model.FeatureRepo, 0, len(repoIDs))
	seen := make(map[int64]bool, len(repoIDs))
	for _, rid := range repoIDs {
		if rid == 0 || seen[rid] {
			continue
		}
		seen[rid] = true
		rows = append(rows, model.FeatureRepo{FeatureID: featureID, RepoID: rid})
	}
	if len(rows) == 0 {
		return nil
	}
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&rows).Error
}

// CountReposByIDs counts how many of the given repo IDs really exist (existence check before attachment/declaration writes).
func (s *Store) CountReposByIDs(ids []int64) int64 {
	if len(ids) == 0 {
		return 0
	}
	var n int64
	_ = s.db.Model(&model.Repo{}).Where("id IN ?", ids).Count(&n).Error
	return n
}
