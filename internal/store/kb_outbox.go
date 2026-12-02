package store

import (
	"errors"
	"strconv"
	"time"

	"sentia/internal/model"
)

// KBChangeClaimTTL bounds an in-flight claim. A process that dies after
// claiming but before acknowledging leaves rows invisible until the claim
// expires, at which point the next poll can re-claim them.
const KBChangeClaimTTL = 5 * time.Minute

// ListPendingKBChanges returns unprocessed outbox rows, at most limit of them.
// Rows with the same (project, scope, entity_id) collapse to the newest one
// before the limit is applied, so a feature changed ten times is polled once.
// The result is ordered by ascending id for deterministic processing. This is
// the global view used for diagnostics; syncs use the claimed project query.
func (s *Store) ListPendingKBChanges(limit int) ([]KBChange, error) {
	var rows []KBChange
	if err := s.db.Where("processed_at IS NULL").Order("id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	return newestKBChanges(rows, limit), nil
}

// ClaimPendingKBChanges atomically claims at most limit pending rows of one
// project. A claim is exclusive until released or until KBChangeClaimTTL
// expires, so the observer, a manual sync and the poll never process the same
// row twice. Unattributed legacy rows (project_id < 0) are never claimed.
func (s *Store) ClaimPendingKBChanges(projectID int64, limit int) ([]KBChange, error) {
	if projectID <= 0 {
		return nil, nil
	}
	for attempt := 0; attempt < 4; attempt++ {
		cutoff := Now().Add(-KBChangeClaimTTL)
		var rows []KBChange
		if err := s.db.Where(`processed_at IS NULL AND project_id = ? AND (claimed_at IS NULL OR claimed_at < ?)`,
			projectID, cutoff).Order("id DESC").Find(&rows).Error; err != nil {
			return nil, err
		}
		selected := newestKBChanges(rows, limit)
		if len(selected) == 0 {
			return nil, nil
		}
		ids := make([]int64, 0, len(selected))
		for _, row := range selected {
			ids = append(ids, row.ID)
		}
		now := Now()
		res := s.db.Model(&model.KBChange{}).
			Where(`id IN ? AND processed_at IS NULL AND (claimed_at IS NULL OR claimed_at < ?)`, ids, cutoff).
			Update("claimed_at", now)
		if res.Error != nil {
			return nil, res.Error
		}
		if int(res.RowsAffected) == len(selected) {
			for i := range selected {
				selected[i].ClaimedAt = &now
			}
			return selected, nil
		}
		// Another writer claimed a subset between our read and update. Retry
		// against the rows still available instead of returning rows we do
		// not own.
	}
	return nil, errors.New("kb changes claim contended; retry the sync")
}

// ReleaseKBChangeClaims makes claimed rows immediately available again. It is
// called when materialization or indexing failed, so a retry need not wait for
// the claim TTL.
func (s *Store) ReleaseKBChangeClaims(ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	return s.db.Model(&model.KBChange{}).
		Where("id IN ? AND processed_at IS NULL", ids).
		Update("claimed_at", nil).Error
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

// newestKBChanges keeps the newest row per entity, reverses the descending
// query into processing order and applies the limit after deduplication.
func newestKBChanges(rows []KBChange, limit int) []KBChange {
	seen := make(map[string]bool, len(rows))
	newest := make([]KBChange, 0, len(rows))
	for _, row := range rows {
		key := strconv.FormatInt(row.ProjectID, 10) + "\x00" + row.Scope + "\x00" + strconv.FormatInt(row.EntityID, 10)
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
	return newest
}
