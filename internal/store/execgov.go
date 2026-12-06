// execgov.go: persistence for governed executions, their event streams, and
// the event sink consumed by internal/execgov.
package store

import (
	"context"
	"encoding/json/v2"
	"sync"
	"time"

	"gorm.io/gorm"

	"sentia/internal/execgov"
	"sentia/internal/model"
)

// execGovEventMu serializes seq allocation inside this process. The composite
// unique index on (run_id, seq) is the durable backstop across processes.
var execGovEventMu sync.Mutex

// execGovEventPayload is the JSON stored in ExecGovEvent.Payload. All fields
// are written even when empty so UI consumers see a stable shape.
type execGovEventPayload struct {
	Type    string         `json:"type"`
	Channel string         `json:"channel"`
	Message string         `json:"message"`
	At      time.Time      `json:"at"`
	Data    map[string]any `json:"data"`
}

// CreateExecGovRun inserts one governed run row.
func (s *Store) CreateExecGovRun(run *model.ExecGovRun) error {
	return s.db.Create(run).Error
}

// TouchExecGovRunProgress refreshes the last-progress timestamp of a run.
func (s *Store) TouchExecGovRunProgress(id string) error {
	return s.db.Model(&model.ExecGovRun{}).Where("id = ?", id).
		Update("last_progress_at", Now()).Error
}

// FinishExecGovRun stores the terminal outcome of a run. Metadata is persisted
// as JSON; an empty map is stored when the caller supplies none.
func (s *Store) FinishExecGovRun(id, status, reason, errMsg string, metadata map[string]any, exitCode *int) error {
	if metadata == nil {
		metadata = map[string]any{}
	}
	raw, err := json.Marshal(metadata)
	if err != nil {
		return err
	}
	return s.db.Model(&model.ExecGovRun{}).Where("id = ?", id).Updates(map[string]any{
		"status":             status,
		"termination_reason": reason,
		"error":              errMsg,
		"metadata_json":      string(raw),
		"exit_code":          exitCode,
		"finished_at":        Now(),
	}).Error
}

// AppendExecGovEvent appends one event with seq = max(seq)+1 within the run.
// The write is transactional and the composite unique index rejects duplicates.
func (s *Store) AppendExecGovEvent(runID string, event execgov.Event) (int64, error) {
	payload, err := json.Marshal(execGovEventPayload{
		Type:    event.Type,
		Channel: event.Channel,
		Message: event.Message,
		At:      event.At,
		Data:    event.Data,
	})
	if err != nil {
		return 0, err
	}
	execGovEventMu.Lock()
	defer execGovEventMu.Unlock()
	var seq int64
	err = s.db.Transaction(func(tx *gorm.DB) error {
		var maxSeq int64
		if err := tx.Model(&model.ExecGovEvent{}).
			Where("run_id = ?", runID).
			Select("COALESCE(MAX(seq), 0)").Scan(&maxSeq).Error; err != nil {
			return err
		}
		seq = maxSeq + 1
		return tx.Create(&model.ExecGovEvent{
			RunID:     runID,
			Seq:       seq,
			Type:      event.Type,
			Channel:   event.Channel,
			Payload:   string(payload),
			CreatedAt: Now(),
		}).Error
	})
	return seq, err
}

// ListExecGovEventsAfter returns events with seq > after in ascending seq
// order; limit>0 caps the result count.
func (s *Store) ListExecGovEventsAfter(runID string, after int64, limit int) ([]model.ExecGovEvent, error) {
	q := s.db.Where("run_id = ? AND seq > ?", runID, after).Order("seq")
	if limit > 0 {
		q = q.Limit(limit)
	}
	out := []model.ExecGovEvent{}
	return out, q.Find(&out).Error
}

// ListExecGovRuns returns governed runs newest first. An empty kind means all
// kinds; limit>0 caps the result count.
func (s *Store) ListExecGovRuns(kind string, limit int) ([]model.ExecGovRun, error) {
	q := s.db.Order("started_at DESC")
	if kind != "" {
		q = q.Where("kind = ?", kind)
	}
	if limit > 0 {
		q = q.Limit(limit)
	}
	out := []model.ExecGovRun{}
	return out, q.Find(&out).Error
}

// ExecGovEventSink adapts the store to the execgov.EventSink interface.
type ExecGovEventSink struct {
	St *Store
}

var _ execgov.EventSink = (*ExecGovEventSink)(nil)

// AppendExecutionEvent implements execgov.EventSink. The context is accepted
// for interface compatibility; the store write uses its own database handle.
func (sink *ExecGovEventSink) AppendExecutionEvent(_ context.Context, runID string, event execgov.Event) error {
	if sink == nil || sink.St == nil {
		return nil
	}
	_, err := sink.St.AppendExecGovEvent(runID, event)
	return err
}
