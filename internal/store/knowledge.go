// knowledge.go: store-layer CRUD for the immutable knowledge archive (knowledge-archive spec §4.1).
// Records are append-only: re-archiving unchanged content dedupes on the (source_type, source_id,
// checksum) unique index, while new content versions append new rows. No FK — records outlive
// their feature as orphan archive.
package store

import (
	"errors"

	"gorm.io/gorm"

	"sentia/internal/model"
)

// SaveKnowledgeRecord inserts one archive record unless a row with the identical
// (source_type, source_id, checksum) triple already exists — re-freezing unchanged content is a
// no-op returning created=false (probe-then-insert, mirroring SaveKBDoc semantics; the three-column
// unique index is the concurrency backstop). Checksum is caller-computed hex(sha256(content)); the
// store never derives it.
func (s *Store) SaveKnowledgeRecord(rec *model.KnowledgeRecord) (bool, error) {
	var existing model.KnowledgeRecord
	err := s.db.Where("source_type = ? AND source_id = ? AND checksum = ?",
		rec.SourceType, rec.SourceID, rec.Checksum).First(&existing).Error
	if err == nil {
		return false, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return false, err
	}
	if rec.CreatedAt.IsZero() {
		rec.CreatedAt = Now()
	}
	if err := s.db.Create(rec).Error; err != nil {
		return false, err
	}
	return true, nil
}

// ListKnowledgeRecords returns one feature's archive timeline, newest first; identical timestamps
// fall back to id DESC (single-timeline UI contract, knowledge-archive spec §5.1).
func (s *Store) ListKnowledgeRecords(featureID int64) ([]model.KnowledgeRecord, error) {
	out := []model.KnowledgeRecord{}
	return out, s.db.Where("feature_id = ?", featureID).
		Order("created_at DESC, id DESC").Find(&out).Error
}

// ListKnowledgeRecordsBySource returns every archived version of one source identity (store-layer
// capability only — the frozen-history scenario is carried by version numbers in list titles, so
// it is not exposed over HTTP).
func (s *Store) ListKnowledgeRecordsBySource(sourceType string, sourceID int64) ([]model.KnowledgeRecord, error) {
	out := []model.KnowledgeRecord{}
	return out, s.db.Where("source_type = ? AND source_id = ?", sourceType, sourceID).
		Order("created_at DESC, id DESC").Find(&out).Error
}
