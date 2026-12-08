// execgov.go: persistence for governed executions, their event streams, and
// the event sink consumed by internal/execgov.
package store

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"sort"
	"sync"
	"time"

	"gorm.io/gorm"

	"sentia/internal/execgov"
	"sentia/internal/model"
)

// Execgov permission actions. Grants are admin-issued and independent from the
// global role matrix so project admins can delegate inside their own projects.
const (
	ExecGovRead  = "execgov:read"
	ExecGovStop  = "execgov:stop"
	ExecGovGrant = "execgov:grant"
)

// ExecGovAllowed reports whether a user holds an execgov action through the
// admin-issued grant table. Global grants apply everywhere; project grants apply
// only to that project. admin is handled by the caller's normal bypass.
func (s *Store) ExecGovAllowed(u *model.User, action string, projectID int64) bool {
	if u == nil || u.ID == 0 || action == "" {
		return false
	}
	roles, err := s.GroupsOf(u.ID)
	if err != nil {
		return false
	}
	var n int64
	q := s.db.Model(&model.ExecGovGrant{}).
		Where("action = ?", action).
		Where("(user_id = ? OR (principal_type = ? AND principal_role IN ?))", u.ID, "role", roles).
		Where("project_id = 0 OR project_id = ?", projectID)
	if err := q.Count(&n).Error; err != nil {
		return false
	}
	return n > 0
}

// ExecGovAllowedAny mirrors ExecGovAllowed for a project-agnostic menu probe.
func (s *Store) ExecGovAllowedAny(u *model.User, action string) bool {
	if u == nil || u.ID == 0 {
		return false
	}
	roles, err := s.GroupsOf(u.ID)
	if err != nil {
		return false
	}
	var n int64
	q := s.db.Model(&model.ExecGovGrant{}).
		Where("action = ?", action).
		Where("(user_id = ? OR (principal_type = ? AND principal_role IN ?))", u.ID, "role", roles)
	if err := q.Count(&n).Error; err != nil {
		return false
	}
	return n > 0
}

// ExecGovGrantProjectIDs lists project ids where the user holds one action.
func (s *Store) ExecGovGrantProjectIDs(u *model.User, action string) ([]int64, error) {
	out := []int64{}
	if u == nil || u.ID == 0 {
		return out, nil
	}
	roles, err := s.GroupsOf(u.ID)
	if err != nil {
		return nil, err
	}
	err = s.db.Model(&model.ExecGovGrant{}).
		Where("action = ? AND project_id > 0", action).
		Where("(user_id = ? OR (principal_type = ? AND principal_role IN ?))", u.ID, "role", roles).
		Distinct().Pluck("project_id", &out).Error
	return out, err
}

// IsProjectAdminAny reports whether the user holds the platform project_admin
// role. It drives sidebar visibility and project-admin affordances without
// requiring the caller to know a project id.
func (s *Store) IsProjectAdminAny(u *model.User) bool {
	return s.IsProjectAdmin(u, 1)
}

// ExecGovVisibleProjectIDs lists project ids from explicit grants only.
// Project admins and global grant holders are handled by the caller because
// their visibility is broader than a finite grant list.
func (s *Store) ExecGovVisibleProjectIDs(u *model.User, action string) ([]int64, error) {
	granted, err := s.ExecGovGrantProjectIDs(u, action)
	if err != nil {
		return nil, err
	}
	sort.Slice(granted, func(i, j int) bool { return granted[i] < granted[j] })
	return granted, nil
}

// ListExecGovGrants returns the grant rows visible for one scope ("" = all).
func (s *Store) ListExecGovGrants(scope string, projectID int64) ([]model.ExecGovGrant, error) {
	q := s.db.Order("project_id, principal_type, principal_role, user_id, action")
	if scope != "" {
		q = q.Where("scope = ?", scope)
	}
	if projectID > 0 {
		q = q.Where("project_id = ?", projectID)
	}
	out := []model.ExecGovGrant{}
	return out, q.Find(&out).Error
}

// SetExecGovGrant upserts one allow grant; allowed=false removes the row.
func (s *Store) SetExecGovGrant(g model.ExecGovGrant) error {
	if g.Scope != "global" && g.Scope != "project" {
		return fmt.Errorf("invalid execgov grant scope %q", g.Scope)
	}
	if g.Scope == "global" {
		g.ProjectID = 0
	} else if g.ProjectID <= 0 {
		return fmt.Errorf("project scope requires project_id")
	}
	if g.PrincipalType != "role" && g.PrincipalType != "user" {
		return fmt.Errorf("invalid execgov grant principal %q", g.PrincipalType)
	}
	if g.PrincipalType == "role" && g.PrincipalRole == "" {
		return fmt.Errorf("role grant requires principal_role")
	}
	if g.PrincipalType == "user" && g.UserID <= 0 {
		return fmt.Errorf("user grant requires user_id")
	}
	if g.Action != ExecGovRead && g.Action != ExecGovStop {
		return fmt.Errorf("invalid execgov grant action %q", g.Action)
	}
	q := s.db.Where("scope = ? AND project_id = ? AND principal_type = ? AND action = ?",
		g.Scope, g.ProjectID, g.PrincipalType, g.Action)
	if g.PrincipalType == "role" {
		q = q.Where("principal_role = ?", g.PrincipalRole)
	} else {
		q = q.Where("user_id = ?", g.UserID)
	}
	if !g.Allowed {
		return q.Delete(&model.ExecGovGrant{}).Error
	}
	row := g
	row.ID = 0
	row.CreatedAt = Now()
	return q.Assign(row).FirstOrCreate(&row).Error
}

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

// FailStaleExecGovRuns closes governed runs left in "running" by a hard-crashed
// previous process. Handles live only in-process, so after a restart no
// supervisor can finalize them; without this sweep the Execution Overview
// would show them as permanently running. kind narrows the sweep to one
// execution family (perception tasks are swept alongside their queue rows at
// startup). Returns affected rows; idempotent.
func (s *Store) FailStaleExecGovRuns(kind, reason, errMsg string) (int64, error) {
	res := s.db.Model(&model.ExecGovRun{}).
		Where("kind = ? AND status = ?", kind, "running").
		Updates(map[string]any{
			"status":             "failed",
			"termination_reason": reason,
			"error":              errMsg,
			"finished_at":        Now(),
		})
	return res.RowsAffected, res.Error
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
