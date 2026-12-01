package store

import (
	"strconv"

	"sentia/internal/model"
)

// ListPendingKBChanges returns unprocessed outbox rows, at most limit of them.
// Rows with the same (scope, entity_id) collapse to the newest one before the
// limit is applied, so a feature changed ten times is polled once. The result
// is ordered by ascending id for deterministic processing.
func (s *Store) ListPendingKBChanges(limit int) ([]KBChange, error) {
	var rows []KBChange
	if err := s.db.Where("processed_at IS NULL").Order("id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(rows))
	newest := make([]KBChange, 0, len(rows))
	for _, row := range rows {
		key := row.Scope + "\x00" + strconv.FormatInt(row.EntityID, 10)
		if seen[key] {
			continue
		}
		seen[key] = true
		newest = append(newest, row)
	}
	for left, right := 0, len(newest)-1; left < right; left, right = left+1, right-1 {
		newest[left], newest[right] = newest[right], newest[left]
	}
	if limit > 0 && len(newest) > limit {
		newest = newest[:limit]
	}
	return newest, nil
}

// MarkKBChangesProcessed stamps the given outbox rows as handled. Failed syncs
// simply leave rows pending, so the next poll retries them.
func (s *Store) MarkKBChangesProcessed(ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	return s.db.Model(&model.KBChange{}).Where("id IN ?", ids).
		Update("processed_at", Now()).Error
}

// ClearKBChangesForFeature removes all outbox rows of a feature once its
// materialized folder is in sync. It is also used after a feature deletion.
func (s *Store) ClearKBChangesForFeature(featureID int64) error {
	return s.db.Where("feature_id = ?", featureID).Delete(&model.KBChange{}).Error
}
