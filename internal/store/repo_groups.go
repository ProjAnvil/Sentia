// repo_groups.go: repo <-> Knot group associations (ADR 0003, maintained by Sentia).
// Associations are stored by ID, so repo renames never break them; Knot data is never deleted or mutated by association changes.
package store

import (
	"gorm.io/gorm"
	"sentia/internal/model"
)

// SetRepoGroups fully replaces a repo's group associations (dedup, then delete+insert in a transaction; empty list = clear).
func (s *Store) SetRepoGroups(repoID int64, groupIDs []uint) error {
	// dedup (duplicate rows would hit the unique constraint under the composite primary key)
	seen := make(map[uint]bool, len(groupIDs))
	uniq := make([]uint, 0, len(groupIDs))
	for _, id := range groupIDs {
		if !seen[id] {
			seen[id] = true
			uniq = append(uniq, id)
		}
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("repo_id = ?", repoID).Delete(&model.RepoGroup{}).Error; err != nil {
			return err
		}
		if len(uniq) == 0 {
			return nil
		}
		rows := make([]model.RepoGroup, len(uniq))
		for i, gid := range uniq {
			rows[i] = model.RepoGroup{RepoID: repoID, GroupID: gid}
		}
		return tx.Create(&rows).Error
	})
}

// ListRepoGroups fetches a repo's Knot group IDs (sorted by group_id, stable results).
// When knot_groups exists, dead links to groups deleted from Knot are filtered (final review I-1), so a full PUT of dead IDs cannot trigger 400.
func (s *Store) ListRepoGroups(repoID int64) []uint {
	out := []uint{}
	q := s.db.Model(&model.RepoGroup{}).Where("repo_id = ?", repoID)
	if s.db.Migrator().HasTable("knot_groups") {
		q = q.Where("group_id IN (SELECT id FROM knot_groups)")
	}
	// query failure (table missing, first-startup window) safely returns empty
	_ = q.Order("group_id").Pluck("group_id", &out).Error
	return out
}

// GroupRepos returns the repo IDs associated with a Knot group.
func (s *Store) GroupRepos(groupID uint) []int64 {
	out := []int64{}
	_ = s.db.Model(&model.RepoGroup{}).Where("group_id = ?", groupID).
		Order("repo_id").Pluck("repo_id", &out).Error
	return out
}

// ListRepoGroupLinks fetches the full attachment mapping (sorted by repo_id, group_id, stable results)
// for the settings page to resolve groupId->repos; an empty table returns a non-nil empty slice (JSON [] rather than null).
// When knot_groups exists, dead links to groups deleted from Knot are filtered (final review I-1), symmetric with ListRepoGroups.
func (s *Store) ListRepoGroupLinks() []model.RepoGroup {
	links := []model.RepoGroup{}
	q := s.db.Order("repo_id, group_id")
	if s.db.Migrator().HasTable("knot_groups") {
		q = q.Where("group_id IN (SELECT id FROM knot_groups)")
	}
	// query failure (table missing, first-startup window) safely returns empty
	_ = q.Find(&links).Error
	return links
}

// CountAPIsByRepo counts a repo's APIs by joining knot_apis through the association table.
// The knot tables may not exist yet (first-startup window); query failure / missing table safely returns 0.
func (s *Store) CountAPIsByRepo(repoID int64) int64 {
	// the knot_ table prefix, see internal/knotapi (same convention as ListRepos)
	if !s.db.Migrator().HasTable("knot_apis") {
		return 0
	}
	var n int64
	if err := s.db.Table("knot_apis ka").
		Joins("JOIN repo_groups rg ON rg.group_id = ka.group_id").
		Where("rg.repo_id = ?", repoID).
		Count(&n).Error; err != nil {
		return 0
	}
	return n
}
