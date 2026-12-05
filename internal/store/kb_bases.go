package store

import (
	"path/filepath"

	"sentia/internal/model"
)

// KBStatusNotBuilt is the initial state of a newly registered index row. A row
// with no status at all means the same thing to search: no published index.
const KBStatusNotBuilt = "not_built"

// realKBRoot resolves a configured knowledge-base directory to its real path.
// A directory owned by two projects must produce the same index key even when
// one side reaches it through a symlink. A path that does not exist yet still
// gets its absolute spelling so the caller can create it later.
func realKBRoot(root string) string {
	abs, err := filepath.Abs(root)
	if err != nil {
		return filepath.Clean(root)
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved
	}
	return abs
}

// GetOrCreateKBIndex returns the single index row of a directory. The first
// caller owns the configuration (kind and root_project_id); later callers only
// reuse the row, so a shared directory keeps one .kbvec and one owner.
func (s *Store) GetOrCreateKBIndex(rootPath string, rootProjectID int64, kind string) (model.KBIndex, error) {
	root := realKBRoot(rootPath)
	row := model.KBIndex{}
	err := s.db.Where("root_path = ?", root).
		Attrs(model.KBIndex{Kind: kind, RootProjectID: rootProjectID, RootPath: root, Status: KBStatusNotBuilt}).
		FirstOrCreate(&row).Error
	return row, err
}

// AddKBBase adds a directory to one project. A directory another project has
// already added reuses that project's index row and keeps its config owner.
func (s *Store) AddKBBase(projectID int64, name, root, origin string, addedBy int64) (model.KBBase, error) {
	index, err := s.GetOrCreateKBIndex(root, projectID, "user")
	if err != nil {
		return model.KBBase{}, err
	}
	base := model.KBBase{
		ProjectID: projectID,
		IndexID:   index.ID,
		Name:      name,
		Origin:    origin,
		AddedBy:   addedBy,
		AddedAt:   Now(),
	}
	if err := s.db.Create(&base).Error; err != nil {
		return model.KBBase{}, err
	}
	return base, nil
}

// ListProjectKBBases returns only the bases added to one project, in id order.
func (s *Store) ListProjectKBBases(projectID int64) ([]model.KBBase, error) {
	var rows []model.KBBase
	if err := s.db.Where("project_id = ?", projectID).Order("id").Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// GetKBBase returns one base scoped to its project; another project's id reads
// as not found.
func (s *Store) GetKBBase(projectID, id int64) (model.KBBase, error) {
	var row model.KBBase
	if err := s.db.Where("project_id = ? AND id = ?", projectID, id).First(&row).Error; err != nil {
		return model.KBBase{}, err
	}
	return row, nil
}

// GetKBBaseByName returns one project's base with the exact display name.
// ErrNotFound when the project has no such base.
func (s *Store) GetKBBaseByName(projectID int64, name string) (model.KBBase, error) {
	var row model.KBBase
	if err := s.db.Where("project_id = ? AND name = ?", projectID, name).First(&row).Error; err != nil {
		return model.KBBase{}, err
	}
	return row, nil
}

// RemoveKBBase removes one project's reference. The shared index row is kept:
// other projects may still use it, and a later re-add by the same or another
// project must find the same configuration.
func (s *Store) RemoveKBBase(projectID, id int64) error {
	res := s.db.Where("project_id = ? AND id = ?", projectID, id).Delete(&model.KBBase{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}
