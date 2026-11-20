// comments.go: store-layer CRUD for forum-style doc comments (2026-11-20 ruling) — the
// generic thread under feature/spec/plan details. Mirrors the DefectComment contract:
// oldest-first listing, author-or-admin edits, nothing physically deleted.
package store

import (
	"sentia/internal/model"
)

// CreateDocComment inserts one comment row.
func (s *Store) CreateDocComment(cm *model.DocComment) error {
	cm.CreatedAt = Now()
	cm.UpdatedAt = Now()
	return s.db.Create(cm).Error
}

// ListDocComments returns one entity's thread, oldest first (forum reading order).
func (s *Store) ListDocComments(entityType string, entityID int64) ([]model.DocComment, error) {
	out := []model.DocComment{}
	err := s.db.Where("entity_type = ? AND entity_id = ?", entityType, entityID).
		Order("id").Find(&out).Error
	return out, err
}

// GetDocComment fetches one by ID.
func (s *Store) GetDocComment(id int64) (*model.DocComment, error) {
	var cm model.DocComment
	if err := s.db.First(&cm, id).Error; err != nil {
		return nil, err
	}
	return &cm, nil
}

// UpdateDocComment rewrites the body and flips the Edited marker.
func (s *Store) UpdateDocComment(id int64, body string) error {
	return s.db.Model(&model.DocComment{}).Where("id = ?", id).
		Updates(map[string]any{"body": body, "edited": true, "updated_at": Now()}).Error
}
