// Package store: AI perception queue (Task 8) — enqueueing onto the perception_tasks table
// (re-entry guard), single-statement atomic claim, and terminal-state finalization. Independent of agent_pipelines
// (spec: the perception queue and execution pipelines never touch each other). The consumer goroutine lives in internal/perception.
package store

import (
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"sentia/internal/model"
)

// ErrPerceptionRunning: a queued/running perception task already exists for the repo (re-entry guard);
// the server layer maps it to 409.
var ErrPerceptionRunning = errors.New("store: perception already queued or running for this repo")

// Perception task statuses (values of model.PerceptionTask.Status).
const (
	perceptionStatusQueued  = "queued"
	perceptionStatusRunning = "running"
	perceptionStatusDone    = "done"
	perceptionStatusFailed  = "failed"
)

// EnqueuePerception enqueues one perception task; kinds stored comma-joined. A queued/running row
// for the same repo -> ErrPerceptionRunning. The re-entry guard is a single-statement
// INSERT..WHERE NOT EXISTS (atomic under SQLite's single writer; no check-then-insert
// race window); no new row (empty RETURNING) means the guard hit.
func (s *Store) EnqueuePerception(repoID int64, kinds []string) (int64, error) {
	if repoID <= 0 {
		return 0, fmt.Errorf("store: repoID must be positive, got %d", repoID)
	}
	if len(kinds) == 0 {
		return 0, errors.New("store: kinds must not be empty")
	}
	for _, k := range kinds {
		if _, err := DesignKind(k).table(); err != nil {
			return 0, fmt.Errorf("store: unknown perception kind %q", k)
		}
	}
	var id int64
	err := s.db.Raw(`INSERT INTO perception_tasks (repo_id, kinds, status, created_at)
		SELECT ?, ?, ?, ?
		WHERE NOT EXISTS (
			SELECT 1 FROM perception_tasks
			WHERE repo_id = ? AND status IN (?, ?))
		RETURNING id`,
		repoID, strings.Join(kinds, ","), perceptionStatusQueued, Now(),
		repoID, perceptionStatusQueued, perceptionStatusRunning).Scan(&id).Error
	if err != nil {
		return 0, err
	}
	if id == 0 {
		return 0, ErrPerceptionRunning
	}
	return id, nil
}

// ClaimNextPerception atomically claims one queued perception task: a single-statement conditional
// UPDATE (subquery picks the queue head) sets running + started_at, wrapped in a transaction for
// SQLite concurrency safety (isomorphic to ClaimPipeline but a separate table with no runner
// dimension — single consumer in v1); no candidate (0 rows affected) returns (nil, nil).
func (s *Store) ClaimNextPerception() (*model.PerceptionTask, error) {
	var claimed model.PerceptionTask
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var id int64
		if err := tx.Raw(`UPDATE perception_tasks
			SET status='running', started_at=?
			WHERE id = (SELECT id FROM perception_tasks WHERE status='queued' ORDER BY id LIMIT 1)
			RETURNING id`, Now()).Scan(&id).Error; err != nil {
			return err
		}
		if id == 0 {
			return nil // no candidate
		}
		return tx.First(&claimed, id).Error
	})
	if err != nil {
		return nil, err
	}
	if claimed.ID == 0 {
		return nil, nil
	}
	return &claimed, nil
}

// FinishPerception finalizes: err != nil -> failed (result carries the error), otherwise done
// (result carries the summary); finished_at written together.
func (s *Store) FinishPerception(id int64, result string, failed bool) error {
	status := perceptionStatusDone
	if failed {
		status = perceptionStatusFailed
	}
	return s.db.Model(&model.PerceptionTask{}).Where("id = ?", id).
		Updates(map[string]any{
			"status": status, "result": result, "finished_at": Now(),
		}).Error
}

// FailStalePerceptions startup sweep (crash recovery): all queued/running tasks are set to failed
// (result fixed to "interrupted by process restart", finished_at=Now). After a hard crash, running rows
// never finalize and EnqueuePerception's re-entry-guard NOT EXISTS would 409 that repo forever —
// server.Run calls this before StartConsumer. Returns affected rows (0 = no residue, idempotent).
func (s *Store) FailStalePerceptions() (int64, error) {
	res := s.db.Model(&model.PerceptionTask{}).
		Where("status IN ?", []string{perceptionStatusQueued, perceptionStatusRunning}).
		Updates(map[string]any{
			"status":      perceptionStatusFailed,
			"result":      "进程重启中断",
			"finished_at": Now(),
		})
	return res.RowsAffected, res.Error
}

// LatestPerception returns the repo's most recent perception task (first row id-descending);
// ErrNotFound when none. For Task 10 UI polling (routes belong to Task 9).
func (s *Store) LatestPerception(repoID int64) (*model.PerceptionTask, error) {
	var t model.PerceptionTask
	if err := s.db.Where("repo_id = ?", repoID).Order("id DESC").First(&t).Error; err != nil {
		return nil, err
	}
	return &t, nil
}
