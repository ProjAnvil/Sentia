// Package store: PRD documents (2026-11-17 PRD multiformat upload spec §2).
// One row per uploaded source file; the original is on disk, the extraction product in
// ParsedMarkdown. Dedupe is per-feature sha256 (idempotent re-upload). AggregatePRDText
// feeds B1 map-reduce and the B4 intro fallback — deliberately WITHOUT a global rune cap
// (user ruling: the batch size, not a magic number, is the limit).
package store

import (
	"errors"
	"strings"

	"gorm.io/gorm"
	"sentia/internal/model"
)

// ErrPRDDocNotFound is the store-level sentinel for a missing prd_documents row
// (the server maps it to errcode.PRD_FILE_NOT_FOUND).
var ErrPRDDocNotFound = errors.New("prd document not found")

func (s *Store) CreatePRDDocument(d *model.PRDDocument) error {
	d.CreatedAt = Now()
	d.UpdatedAt = Now()
	return s.inKBTx(func(tx *gorm.DB) error {
		res := tx.Create(d)
		return recordKBChangeForResult(tx, res, "prd", d.ID, d.FeatureID, featureProjectID(tx, d.FeatureID))
	})
}

func (s *Store) GetPRDDocument(id int64) (*model.PRDDocument, error) {
	var d model.PRDDocument
	if err := s.db.First(&d, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrPRDDocNotFound
		}
		return nil, err
	}
	return &d, nil
}

// FindPRDDocByHash returns the per-feature sha256 dedupe hit (nil when absent).
func (s *Store) FindPRDDocByHash(featureID int64, sha string) (*model.PRDDocument, error) {
	var d model.PRDDocument
	err := s.db.Where("feature_id = ? AND sha256 = ?", featureID, sha).First(&d).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

// ListPRDDocuments returns a feature's documents in upload order (oldest first — the
// same order AggregatePRDText and B1 map-reduce consume them in).
func (s *Store) ListPRDDocuments(featureID int64) ([]model.PRDDocument, error) {
	var out []model.PRDDocument
	err := s.db.Where("feature_id = ?", featureID).Order("created_at ASC, id ASC").Find(&out).Error
	return out, err
}

// UpdatePRDDocument persists the mutable product/status columns (transcription appends
// and the parsing -> ready/failed transition ride this; deliberately a column list, not
// a struct save, so a racing reader never blanks CreatedBy/CreatedAt zero values).
func (s *Store) UpdatePRDDocument(d *model.PRDDocument) error {
	d.UpdatedAt = Now()
	return s.inKBTx(func(tx *gorm.DB) error {
		res := tx.Model(&model.PRDDocument{}).Where("id = ?", d.ID).Updates(map[string]any{
			"status":          d.Status,
			"parsed_markdown": d.ParsedMarkdown,
			"chars":           d.Chars,
			"tables":          d.Tables,
			"images":          d.Images,
			"images_done":     d.ImagesDone,
			"degraded":        d.Degraded,
			"updated_at":      d.UpdatedAt,
		})
		return recordKBChangeForResult(tx, res, "prd", d.ID, d.FeatureID, featureProjectID(tx, d.FeatureID))
	})
}

func (s *Store) DeletePRDDocument(id int64) error {
	return s.inKBTx(func(tx *gorm.DB) error {
		var found []struct {
			FeatureID int64 `gorm:"column:feature_id"`
		}
		if err := tx.Table("app_flow_prds").Select("feature_id").Where("id = ?", id).
			Scan(&found).Error; err != nil {
			return err
		}
		var featureID int64
		if len(found) > 0 {
			featureID = found[0].FeatureID
		}
		res := tx.Delete(&model.PRDDocument{}, id)
		return recordKBChangeForResult(tx, res, "prd", id, featureID, featureProjectID(tx, featureID))
	})
}

// AggregatePRDText concatenates every non-failed document's product in upload order,
// separated by blank lines. No truncation: the caller (B1 map-reduce / B4 intro) slices
// what it needs; the ruling is that batching, not a global cap, handles size.
func (s *Store) AggregatePRDText(featureID int64) string {
	docs, err := s.ListPRDDocuments(featureID)
	if err != nil {
		return ""
	}
	parts := make([]string, 0, len(docs))
	for _, d := range docs {
		if d.Status != "failed" && strings.TrimSpace(d.ParsedMarkdown) != "" {
			parts = append(parts, d.ParsedMarkdown)
		}
	}
	return strings.Join(parts, "\n\n")
}
