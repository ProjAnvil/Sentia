// workflow_watchers.go: read-only followers of a workflow run and their node comments.
// Participants are derived from records the workflow already writes: the start audit,
// gate decision audits, and node assignees. No new RBAC action is introduced here.
package store

import (
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"sentia/internal/model"
)

// RunWatcher is one follower with resolved names for display.
type RunWatcher struct {
	UserID      int64     `json:"user_id"`
	UserName    string    `json:"user_name"`
	AddedBy     int64     `json:"added_by"`
	AddedByName string    `json:"added_by_name"`
	CreatedAt   time.Time `json:"created_at"`
}

// WatchedRun is the list projection: enough to see the run changed, nothing actionable.
type WatchedRun struct {
	RunID       int64     `json:"run_id"`
	RunKey      string    `json:"run_key"`
	FeatureID   int64     `json:"feature_id"`
	FeatureKey  string    `json:"feature_key"`
	FeatureName string    `json:"feature_name"`
	Status      string    `json:"status"`
	CurrentNode string    `json:"current_node"`
	UpdatedAt   time.Time `json:"updated_at"`
	Role        string    `json:"role"` // watcher | participant
}

// RunChangeEvent is one recorded workflow change.
type RunChangeEvent struct {
	ID       int64     `json:"id"`
	Action   string    `json:"action"`
	UserName string    `json:"user_name"`
	Detail   string    `json:"detail"`
	Ts       time.Time `json:"ts"`
}

// runChangeActions is the whitelist of audit actions exposed as workflow changes.
// Node output payloads, artifacts, and documents are never part of this projection.
var runChangeActions = []string{
	"workflow.start", "workflow.pause", "workflow.resume", "workflow.rerun", "workflow.branch",
	"gate.approve", "gate.reject", "gate.assign",
	"workflow.watcher.add", "workflow.watcher.remove", "workflow.node.comment",
}

// AddRunWatcher adds one follower. Returns false when the row already exists.
func (s *Store) AddRunWatcher(runID, userID, addedBy int64) (bool, error) {
	if _, err := s.GetRun(runID); err != nil {
		return false, err
	}
	if _, err := s.GetUser(userID); err != nil {
		return false, err
	}
	row := &model.WorkflowRunWatcher{RunID: runID, UserID: userID, AddedBy: addedBy, CreatedAt: Now()}
	res := s.db.Clauses(clause.OnConflict{DoNothing: true}).Create(row)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

// RemoveRunWatcher removes one follower. Returns false when no row existed.
func (s *Store) RemoveRunWatcher(runID, userID int64) (bool, error) {
	res := s.db.Where("run_id = ? AND user_id = ?", runID, userID).Delete(&model.WorkflowRunWatcher{})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

// ListRunWatchers lists followers with names resolved through users.
func (s *Store) ListRunWatchers(runID int64) ([]RunWatcher, error) {
	out := []RunWatcher{}
	err := s.db.Table(model.TableAppFlowRunWatchers+" AS w").
		Select("w.user_id, COALESCE(u.name, '') AS user_name, w.added_by, " +
			"COALESCE(a.name, '') AS added_by_name, w.created_at").
		Joins("LEFT JOIN " + model.TableSysAuthUsers + " u ON u.id = w.user_id").
		Joins("LEFT JOIN " + model.TableSysAuthUsers + " a ON a.id = w.added_by").
		Where("w.run_id = ?", runID).Order("w.created_at ASC, w.id ASC").Scan(&out).Error
	return out, err
}

// IsRunWatcher reports whether userID follows the run.
func (s *Store) IsRunWatcher(runID, userID int64) bool {
	var n int64
	s.db.Model(&model.WorkflowRunWatcher{}).Where("run_id = ? AND user_id = ?", runID, userID).Count(&n)
	return n > 0
}

// RunParticipantIDs returns the users who may manage a run's followers:
// the initiator (start audit, with a name fallback), gate decision makers,
// and users assigned to a node. Sysadmins are handled by the caller.
func (s *Store) RunParticipantIDs(runID int64) ([]int64, error) {
	seen := map[int64]bool{}
	add := func(ids []int64) {
		for _, id := range ids {
			if id > 0 {
				seen[id] = true
			}
		}
	}
	var actors []int64
	if err := s.db.Table(model.TableSysCoreAuditLogs).
		Where("entity_type = ? AND entity_id = ? AND action IN ? AND user_id > 0",
			"workflow_run", runID, []string{"workflow.start", "gate.approve", "gate.reject", "gate.assign"}).
		Distinct().Pluck("user_id", &actors).Error; err != nil {
		return nil, err
	}
	add(actors)
	var assignees []int64
	if err := s.db.Table(model.TableAppFlowNodes).
		Where("run_id = ? AND assignee_id > 0", runID).
		Distinct().Pluck("assignee_id", &assignees).Error; err != nil {
		return nil, err
	}
	add(assignees)
	if len(seen) == 0 {
		// Legacy runs without a start audit: resolve the recorded initiator name once.
		run, err := s.GetRun(runID)
		if err == nil && strings.TrimSpace(run.CreatedBy) != "" {
			var id int64
			s.db.Table(model.TableSysAuthUsers).Where("name = ?", run.CreatedBy).Limit(1).Pluck("id", &id)
			if id > 0 {
				seen[id] = true
			}
		}
	}
	out := make([]int64, 0, len(seen))
	for id := range seen {
		out = append(out, id)
	}
	return out, nil
}

// IsRunParticipant reports whether userID is a participant of this run.
func (s *Store) IsRunParticipant(runID, userID int64) bool {
	ids, err := s.RunParticipantIDs(runID)
	if err != nil {
		return false
	}
	for _, id := range ids {
		if id == userID {
			return true
		}
	}
	return false
}

// HasWorkflowWatchAccess reports whether the user follows or participates in any run.
// Used only to reveal the watched-workflows menu; it grants no action.
func (s *Store) HasWorkflowWatchAccess(userID int64) bool {
	var n int64
	s.db.Model(&model.WorkflowRunWatcher{}).Where("user_id = ?", userID).Count(&n)
	if n > 0 {
		return true
	}
	s.db.Table(model.TableSysCoreAuditLogs).
		Where("entity_type = ? AND action IN ? AND user_id = ?",
			"workflow_run", []string{"workflow.start", "gate.approve", "gate.reject", "gate.assign"}, userID).
		Count(&n)
	if n > 0 {
		return true
	}
	s.db.Table(model.TableAppFlowNodes).Where("assignee_id = ?", userID).Count(&n)
	return n > 0
}

// ListWatchedRuns returns runs where the user is a follower or a participant,
// newest change first. Project-scoped filtering is intentionally absent: the
// watcher relation itself is the access grant, bounded to this narrow projection.
func (s *Store) ListWatchedRuns(userID int64) ([]WatchedRun, error) {
	watchIDs := []int64{}
	if err := s.db.Model(&model.WorkflowRunWatcher{}).Where("user_id = ?", userID).
		Pluck("run_id", &watchIDs).Error; err != nil {
		return nil, err
	}
	partIDs := []int64{}
	if err := s.db.Table(model.TableSysCoreAuditLogs).
		Where("entity_type = ? AND action IN ? AND user_id = ?",
			"workflow_run", []string{"workflow.start", "gate.approve", "gate.reject", "gate.assign"}, userID).
		Distinct().Pluck("entity_id", &partIDs).Error; err != nil {
		return nil, err
	}
	assignIDs := []int64{}
	if err := s.db.Table(model.TableAppFlowNodes).Where("assignee_id = ?", userID).
		Distinct().Pluck("run_id", &assignIDs).Error; err != nil {
		return nil, err
	}
	watched := map[int64]bool{}
	for _, id := range watchIDs {
		watched[id] = true
	}
	roles := map[int64]string{}
	for _, id := range append(partIDs, assignIDs...) {
		if _, ok := roles[id]; !ok {
			roles[id] = "participant"
		}
	}
	for id := range watched {
		roles[id] = "watcher"
	}
	ids := make([]int64, 0, len(roles))
	for id := range roles {
		ids = append(ids, id)
	}
	out := []WatchedRun{}
	if len(ids) == 0 {
		return out, nil
	}
	if err := s.db.Table(model.TableAppFlowRuns+" AS r").
		Select("r.id AS run_id, r.key AS run_key, r.feature_id, COALESCE(f.key, '') AS feature_key, " +
			"COALESCE(f.title, '') AS feature_name, r.status, r.current_node, r.updated_at").
		Joins("LEFT JOIN " + model.TableAppFlowFeatures + " f ON f.id = r.feature_id").
		Where("r.id IN ?", ids).Order("r.updated_at DESC, r.id DESC").Scan(&out).Error; err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Role = roles[out[i].RunID]
	}
	return out, nil
}

// RunChangeEvents returns the audited changes of one run, oldest first.
func (s *Store) RunChangeEvents(runID int64) ([]RunChangeEvent, error) {
	out := []RunChangeEvent{}
	err := s.db.Table(model.TableSysCoreAuditLogs).
		Select("id, action, user_name, detail, ts").
		Where("entity_type = ? AND entity_id = ? AND action IN ?", "workflow_run", runID, runChangeActions).
		Order("ts ASC, id ASC").Scan(&out).Error
	return out, err
}

// NodeCommentAllowed reports whether a node detail exposes a comment thread.
// Pending nodes hold no detail yet; output-bearing nodes do.
func NodeCommentAllowed(status string) bool {
	switch status {
	case "pending", "":
		return false
	default:
		return true
	}
}

// ListRunNodeComments lists one node's thread, oldest first.
func (s *Store) ListRunNodeComments(runID int64, nodeID string) ([]model.WorkflowNodeComment, error) {
	out := []model.WorkflowNodeComment{}
	err := s.db.Where("run_id = ? AND node_id = ?", runID, nodeID).
		Order("created_at ASC, id ASC").Find(&out).Error
	return out, err
}

// CreateRunNodeComment stores one comment. The caller checks node access first.
func (s *Store) CreateRunNodeComment(c *model.WorkflowNodeComment) error {
	if c == nil || c.RunID <= 0 || c.NodeID == "" {
		return gorm.ErrInvalidData
	}
	return s.db.Create(c).Error
}
