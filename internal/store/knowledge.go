// knowledge.go: store-layer CRUD for the immutable knowledge archive (knowledge-archive spec §4.1).
// Records are append-only: re-archiving unchanged content dedupes on the (source_type, source_id,
// checksum) unique index, while new content versions append new rows. No FK — records outlive
// their feature as orphan archive.
package store

import (
	"errors"
	"fmt"

	"gorm.io/gorm"

	"sentia/internal/logx"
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

// FrozenSpecRow is one shard's latest frozen spec row (knowledge-archive spec §4.2);
// SystemRequirementID nil is the legacy feature-level NULL shard.
type FrozenSpecRow struct {
	ID                  int64
	SystemRequirementID *int64
	Content             string
	Version             int
}

// LatestFrozenSpecShards returns, for one feature, every shard's highest-version frozen spec row,
// the legacy NULL group included. Dedicated query on purpose (spec §4.1): LatestSpec(fid,0) is
// shard-agnostic and LatestFrozenSpecShard matches `system_requirement_id = ?`, which never hits
// NULL rows — only this NULL-safe per-shard max has the archive semantics.
func (s *Store) LatestFrozenSpecShards(featureID int64) ([]FrozenSpecRow, error) {
	out := []FrozenSpecRow{}
	err := s.db.Raw(`SELECT s.id, s.system_requirement_id, s.content, s.version
	  FROM specs s
	  WHERE s.feature_id = ?
	    AND s.frozen = 1
	    AND s.version = (SELECT MAX(s2.version) FROM specs s2
	      WHERE s2.feature_id = s.feature_id
	        AND s2.system_requirement_id IS s.system_requirement_id
	        AND s2.frozen = 1)
	  ORDER BY s.system_requirement_id IS NULL, s.system_requirement_id, s.id`, featureID).Scan(&out).Error
	return out, err
}

// IndexKnowledgeRecord writes one archive record into the vector index (entity_type "archive") and
// only on success backfills indexed_at (G4 core: a failed or absent index write must leave
// indexed_at NULL so the compensation sweep retries). Without an injected embedder it is a silent
// no-op returning nil — still no backfill, because nothing was indexed.
func (s *Store) IndexKnowledgeRecord(rec *model.KnowledgeRecord) error {
	if s.Embedder() == nil {
		return nil
	}
	if err := s.IndexEntity(ChunkSource{
		EntityType: "archive",
		EntityID:   rec.ID,
		Title:      rec.Title,
		Text:       rec.Content,
	}); err != nil {
		return err
	}
	now := Now()
	if err := s.db.Model(rec).Update("indexed_at", now).Error; err != nil {
		return err
	}
	rec.IndexedAt = &now
	return nil
}

// SweepPendingIndexRecords is the compensation scan: every knowledge record with indexed_at NULL
// goes through IndexKnowledgeRecord one by one. A single failure is logged and skipped so one bad
// row cannot block the rest; n counts only records actually indexed this pass.
func (s *Store) SweepPendingIndexRecords() (n int, err error) {
	if s.Embedder() == nil {
		return 0, nil // no embedder: nothing can be indexed, rows stay pending
	}
	pending := []model.KnowledgeRecord{}
	if err := s.db.Where("indexed_at IS NULL").Order("id").Find(&pending).Error; err != nil {
		return 0, err
	}
	for i := range pending {
		if err := s.IndexKnowledgeRecord(&pending[i]); err != nil {
			logx.L().Error(fmt.Sprintf("[store] SweepPendingIndexRecords: record %d: %v", pending[i].ID, err))
			continue
		}
		n++
	}
	return n, nil
}
