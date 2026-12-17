// Package store: workflow run and node persistence, gate decisions (layer B). GORM implementation.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"sentia/internal/model"
)

// templateKinds: the kinds whose template-version pins a run records (A6-4; requirement
// joined in the template-mgmt batch 2026-11-20 — B1's extraction prompt is template-driven).
var templateKinds = []string{"spec", "plan", "testcase", "release", "requirement"}

// Generation engines (template-mgmt spec 2026-11-20 §D4): spec/plan documents route
// either through the superpowers agent path or the custom-template render path.
const (
	GenEngineSuperpowers = "superpowers"
	GenEngineTemplate    = "template"
)

// genEngineSettingKeys: the settings keys backing each routable kind.
var genEngineSettingKeys = map[string]string{"spec": "gen.spec.engine", "plan": "gen.plan.engine"}

// GenEngineSetting resolves the LIVE engine for a kind: the settings value when it is a
// valid engine word, else the shipped default (superpowers). Invalid values never route
// anywhere else — the read side whitelists (spec §D4).
func (s *Store) GenEngineSetting(kind string) string {
	if key, ok := genEngineSettingKeys[kind]; ok {
		switch v := s.GetSetting(key); v {
		case GenEngineTemplate:
			return GenEngineTemplate
		case GenEngineSuperpowers:
			return GenEngineSuperpowers
		}
	}
	return GenEngineSuperpowers
}

// SetGenEngineSetting persists one engine toggle (values whitelisted by the caller/API too).
func (s *Store) SetGenEngineSetting(kind, engine string) error {
	key, ok := genEngineSettingKeys[kind]
	if !ok {
		return fmt.Errorf("kind %q has no generation engine", kind)
	}
	return s.SetSetting(key, engine)
}

// enginePinsJSON serializes the engine pin snapshot frozen at run creation.
func (s *Store) enginePinsJSON() string {
	pins := map[string]string{}
	for kind := range genEngineSettingKeys {
		pins[kind] = s.GenEngineSetting(kind)
	}
	b, err := json.Marshal(pins)
	if err != nil {
		return ""
	}
	return string(b)
}

// RunEngineOf resolves the engine a run uses for a kind: the pin frozen at creation
// (branch runs inherited it); missing/invalid pins fall back to the live setting
// (legacy runs predate the column — spec §D5).
func (s *Store) RunEngineOf(runID int64, kind string) string {
	run, err := s.GetRun(runID)
	if err == nil && run.Engines != "" {
		pins := map[string]string{}
		if json.Unmarshal([]byte(run.Engines), &pins) == nil {
			switch pins[kind] {
			case GenEngineTemplate:
				return GenEngineTemplate
			case GenEngineSuperpowers:
				return GenEngineSuperpowers
			}
		}
	}
	return s.GenEngineSetting(kind)
}

// State-machine guard sentinels (spec 8-P1.2): plain errors so this package
// stays free of errcode imports; server startup binds them to domain codes
// via errcode.RegisterSentinel, and guards wrap them with %w to carry detail.
var (
	// ErrRunStateInvalid marks a run status guard failure (e.g. pause on a
	// non-pausable run).
	ErrRunStateInvalid = errors.New("run state mismatch")
	// ErrGateNotWaiting marks gate decisions or forks attempted on a node
	// outside its expected gate state.
	ErrGateNotWaiting = errors.New("gate not waiting")
	// ErrGateReasonRequired marks a gate rejection without a comment.
	ErrGateReasonRequired = errors.New("rejection reason required")
)

// defaultTemplatePins: the currently effective default template pin per kind (kinds with no usable template omitted).
func (s *Store) defaultTemplatePins() map[string]model.TplPin {
	pins := map[string]model.TplPin{}
	for _, kind := range templateKinds {
		name, _, ver, err := s.DefaultTemplate(kind)
		if err != nil {
			continue
		}
		pins[kind] = model.TplPin{Name: name, Version: ver}
	}
	return pins
}

// RunTemplatePins parses the template-version pins frozen on a run (A6-4); missing record / parse failure returns an empty
// map (callers fall back to DefaultTemplate, matching legacy-data behavior).
func (s *Store) RunTemplatePins(runID int64) map[string]model.TplPin {
	run, err := s.GetRun(runID)
	if err != nil || run.TemplateVersions == "" {
		return map[string]model.TplPin{}
	}
	pins := map[string]model.TplPin{}
	if err := json.Unmarshal([]byte(run.TemplateVersions), &pins); err != nil {
		return map[string]model.TplPin{}
	}
	return pins
}

// SetRunTemplatePins overwrites a run's template-version pins (for explicitly pinned versions at run start).
func (s *Store) SetRunTemplatePins(runID int64, pins map[string]model.TplPin) error {
	if pins == nil {
		pins = map[string]model.TplPin{}
	}
	b, err := json.Marshal(pins)
	if err != nil {
		return err
	}
	return s.db.Model(&model.WorkflowRun{}).Where("id = ?", runID).
		Updates(map[string]any{"template_versions": string(b), "updated_at": Now()}).Error
}

// CreateRun creates a workflow trunk or a branch forked from a gate.
func (s *Store) CreateRun(featureID int64, branchOf int64, createdBy string) (*model.WorkflowRun, error) {
	run := &model.WorkflowRun{
		FeatureID: featureID, Status: "running", CurrentNode: "B1",
		BranchOf: branchOf, CreatedBy: createdBy, CreatedAt: Now(), UpdatedAt: Now(),
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(run).Error; err != nil {
			return err
		}
		if branchOf > 0 {
			// the branch inherits snapshots of the parent run's completed nodes.
			if err := tx.Exec(`INSERT INTO app_flow_nodes(run_id,node_id,step,title,status,input_json,output_json,snapshot_version,gate_role,gate_comment,error,updated_at)
			  SELECT ?,node_id,step,title,status,input_json,output_json,snapshot_version,gate_role,gate_comment,error,updated_at FROM app_flow_nodes WHERE run_id=?`,
				run.ID, branchOf).Error; err != nil {
				return err
			}
			var cur string
			tx.Raw(`SELECT current_node FROM app_flow_runs WHERE id = ?`, branchOf).Scan(&cur)
			run.CurrentNode = cur
			if err := tx.Model(run).Update("current_node", cur).Error; err != nil {
				return err
			}
		}
		// A6-4: a run freezes the template versions it uses at creation (traceable to "which version was in effect");
		// a branch run inherits the parent run's pins (the fork keeps the same template baseline).
		tv := ""
		if branchOf > 0 {
			tx.Raw(`SELECT template_versions FROM app_flow_runs WHERE id = ?`, branchOf).Scan(&tv)
		} else if b, err := json.Marshal(s.defaultTemplatePins()); err == nil {
			tv = string(b)
		}
		if tv != "" {
			if err := tx.Exec(`UPDATE app_flow_runs SET template_versions=? WHERE id=?`, tv, run.ID).Error; err != nil {
				return err
			}
			run.TemplateVersions = tv
		}
		// Template-mgmt spec 2026-11-20 §D5: freeze the spec/plan generation-engine pins the same
		// way (branch runs inherit the parent's pins so a fork keeps the engine baseline).
		if branchOf > 0 {
			tx.Raw(`SELECT engines FROM app_flow_runs WHERE id = ?`, branchOf).Scan(&run.Engines)
		} else {
			run.Engines = s.enginePinsJSON()
		}
		if run.Engines != "" {
			if err := tx.Exec(`UPDATE app_flow_runs SET engines=? WHERE id=?`, run.Engines, run.ID).Error; err != nil {
				return err
			}
		}
		for _, def := range model.WorkflowSteps {
			node := model.WorkflowNode{
				RunID: run.ID, NodeID: def.NodeID, Step: def.Step, Title: def.Title,
				Status: "pending", GateRole: def.GateRole, UpdatedAt: Now(),
			}
			if err := tx.Where(model.WorkflowNode{RunID: run.ID, NodeID: def.NodeID}).
				FirstOrCreate(&node).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return run, nil
}

func (s *Store) GetRun(id int64) (*model.WorkflowRun, error) {
	var run model.WorkflowRun
	err := s.db.Table("app_flow_runs AS w").
		Select("w.*, f.title AS feature_title").
		Joins("JOIN app_flow_features f ON f.id = w.feature_id").
		Where("w.id = ?", id).Scan(&run).Error
	if err != nil {
		return nil, err
	}
	if run.ID == 0 {
		return nil, ErrNotFound
	}
	return &run, nil
}

func (s *Store) ListRuns(featureID int64) ([]model.WorkflowRun, error) {
	out := []model.WorkflowRun{}
	err := s.db.Table("app_flow_runs AS w").
		Select("w.*, f.title AS feature_title").
		Joins("JOIN app_flow_features f ON f.id = w.feature_id").
		Where("w.feature_id = ?", featureID).
		Order("w.id DESC").Scan(&out).Error
	return out, err
}

// RunCurrentNode is the gate-facing aggregate of a run's current node
// (workflows page, 2026-11-15).
type RunCurrentNode struct {
	NodeID     string `json:"node_id"`
	Title      string `json:"title"`
	Status     string `json:"status"`
	GateRole   string `json:"gate_role"`
	AssigneeID int64  `json:"assignee_id"`
	Assignee   string `json:"assignee"` // display-name projection
}

// RunListRow is one row of the global run list (GET /api/runs, workflows page):
// the run summary (feature_name joined from app_flow_features.title, ListRuns style)
// plus the current node's aggregate. Current is nil when the run's current_node
// has no node row (defensive: CreateRun seeds all eight nodes).
type RunListRow struct {
	ID          int64           `json:"id"`
	Key         string          `json:"key"`
	FeatureID   int64           `json:"feature_id"`
	FeatureKey  string          `json:"feature_key"`
	FeatureName string          `json:"feature_name"`
	Status      string          `json:"status"`
	CurrentNode string          `json:"current_node"`
	BranchOf    int64           `json:"branch_of"`
	CreatedBy   string          `json:"created_by"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
	Current     *RunCurrentNode `json:"current"`
}

// runListFlatRow is the SQL projection of ListAllRuns: run summary columns
// plus the cur_* aliases of the LEFT JOINed current-node row.
type runListFlatRow struct {
	ID            int64     `gorm:"column:id"`
	Key           string    `gorm:"column:key"`
	FeatureID     int64     `gorm:"column:feature_id"`
	FeatureKey    string    `gorm:"column:feature_key"`
	FeatureName   string    `gorm:"column:feature_name"`
	Status        string    `gorm:"column:status"`
	CurrentNode   string    `gorm:"column:current_node"`
	BranchOf      int64     `gorm:"column:branch_of"`
	CreatedBy     string    `gorm:"column:created_by"`
	CreatedAt     time.Time `gorm:"column:created_at"`
	UpdatedAt     time.Time `gorm:"column:updated_at"`
	CurNodeID     string    `gorm:"column:cur_node_id"`
	CurTitle      string    `gorm:"column:cur_title"`
	CurStatus     string    `gorm:"column:cur_status"`
	CurGateRole   string    `gorm:"column:cur_gate_role"`
	CurAssigneeID int64     `gorm:"column:cur_assignee_id"`
	CurAssignee   string    `gorm:"column:cur_assignee"`
}

// ListAllRuns aggregates every run with its current node for the workflows
// page global list, ordered by run updated_at DESC (most recently active
// first). Only status="waiting_gate" filters; any other value (including the
// empty string) returns all runs — the caller's query string passes through.
// ListAllRunsScoped applies the caller's project scope (from Server.scopeProjectList)
// to the workflows-page run list. all=true keeps the org-wide view for sysadmins.
func (s *Store) ListAllRunsScoped(status string, projectIDs []int64, all bool) ([]RunListRow, error) {
	flat := []runListFlatRow{}
	q := s.db.Table("app_flow_runs AS w").
		Select(`w.id, w.key, w.feature_id, f.key AS feature_key, f.title AS feature_name,
			w.status, w.current_node,
			w.branch_of, w.created_by, w.created_at, w.updated_at,
			n.node_id AS cur_node_id, n.title AS cur_title, n.status AS cur_status,
			n.gate_role AS cur_gate_role, n.assignee_id AS cur_assignee_id, au.name AS cur_assignee`).
		Joins("JOIN app_flow_features f ON f.id = w.feature_id").
		Joins("LEFT JOIN app_flow_nodes n ON n.run_id = w.id AND n.node_id = w.current_node").
		Joins("LEFT JOIN sys_auth_users au ON au.id = n.assignee_id")
	if !all {
		if len(projectIDs) == 0 {
			return []RunListRow{}, nil
		}
		q = q.Where("f.project_id IN ?", projectIDs)
	}
	if status == "waiting_gate" {
		q = q.Where("w.status = ?", status)
	}
	if err := q.Order("w.updated_at DESC").Scan(&flat).Error; err != nil {
		return nil, err
	}
	out := make([]RunListRow, 0, len(flat))
	for _, r := range flat {
		row := RunListRow{
			ID: r.ID, Key: r.Key, FeatureID: r.FeatureID, FeatureKey: r.FeatureKey, FeatureName: r.FeatureName,
			Status: r.Status, CurrentNode: r.CurrentNode, BranchOf: r.BranchOf,
			CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		}
		if r.CurNodeID != "" {
			row.Current = &RunCurrentNode{
				NodeID: r.CurNodeID, Title: r.CurTitle, Status: r.CurStatus,
				GateRole: r.CurGateRole, AssigneeID: r.CurAssigneeID, Assignee: r.CurAssignee,
			}
		}
		out = append(out, row)
	}
	return out, nil
}

// ListAllRuns is the org-wide form, kept for callers that have no HTTP scope.
func (s *Store) ListAllRuns(status string) ([]RunListRow, error) {
	return s.ListAllRunsScoped(status, nil, true)
}

func (s *Store) ListRunNodes(runID int64) ([]model.WorkflowNode, error) {
	type nodeRow struct {
		model.WorkflowNode
		AssigneeName string `gorm:"column:assignee_name"`
	}
	rows := []nodeRow{}
	err := s.db.Table("app_flow_nodes AS n").
		Select("n.*, au.name AS assignee_name").
		Joins("LEFT JOIN sys_auth_users au ON au.id = n.assignee_id").
		Where("n.run_id = ?", runID).Order("n.step").Scan(&rows).Error
	out := make([]model.WorkflowNode, len(rows))
	for i := range rows {
		rows[i].WorkflowNode.Assignee = rows[i].AssigneeName
		out[i] = rows[i].WorkflowNode
	}
	return out, err
}

func (s *Store) GetNode(runID int64, nodeID string) (*model.WorkflowNode, error) {
	var n model.WorkflowNode
	if err := s.db.Where("run_id = ? AND node_id = ?", runID, nodeID).First(&n).Error; err != nil {
		return nil, err
	}
	return &n, nil
}

// SetNodeStatus updates node status and bumps the snapshot version atomically,
// returning the new version number.
//
// The increment lives inside the UPDATE rather than a SELECT-then-UPDATE
// transaction: SQLite rejects a read-to-write snapshot upgrade immediately
// with SQLITE_BUSY when another writer (for example the KB observer
// materializing a post-commit change) commits between the two statements, and
// busy_timeout does not apply to that upgrade. A single statement only needs
// the write lock, which busy_timeout does cover, so gate approval survives
// concurrent KB writes.
func (s *Store) SetNodeStatus(runID int64, nodeID, status, outputJSON, errMsg string) (int, error) {
	if outputJSON == "" {
		outputJSON = "{}"
	}
	var ver int
	err := s.db.Raw(`UPDATE app_flow_nodes SET status=?, output_json=?, acceptance_env='', snapshot_version=snapshot_version+1, error=?, updated_at=? WHERE run_id=? AND node_id=? RETURNING snapshot_version`,
		status, outputJSON, errMsg, Now(), runID, nodeID).Scan(&ver).Error
	return ver, err
}

func (s *Store) SetNodeInput(runID int64, nodeID, inputJSON string) error {
	return s.db.Exec(`UPDATE app_flow_nodes SET input_json=?, updated_at=? WHERE run_id=? AND node_id=?`,
		inputJSON, Now(), runID, nodeID).Error
}

// SetNodeAssignee writes the gate ownership marker (workflows page, 2026-11-15):
// assigneeID keys the target user (2026-11-19 ruling: relations reference the unique
// userId; display names resolve at read time); it never touches node/run status and does
// not gate approval. The waiting_gate pre-check is folded into the UPDATE's
// WHERE (atomic conditional update, mirroring PauseRun): a node that left the
// waiting state between read and write yields ErrGateNotWaiting; a missing node
// row yields ErrNotFound (via the GetNode fallback).
func (s *Store) SetNodeAssignee(runID int64, nodeID string, assigneeID int64) error {
	res := s.db.Model(&model.WorkflowNode{}).
		Where("run_id = ? AND node_id = ? AND status = ?", runID, nodeID, "waiting_gate").
		Updates(map[string]any{"assignee_id": assigneeID, "updated_at": Now()})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		node, err := s.GetNode(runID, nodeID)
		if err != nil {
			return err
		}
		return fmt.Errorf("node %s status is %s, assign requires waiting_gate: %w", nodeID, node.Status, ErrGateNotWaiting)
	}
	return nil
}

func (s *Store) SetRunStatus(runID int64, status, currentNode string) error {
	return s.db.Model(&model.WorkflowRun{}).Where("id = ?", runID).
		Updates(map[string]any{"status": status, "current_node": currentNode, "updated_at": Now()}).Error
}

// PauseRun actively pauses (B-12, symmetric with POST /runs/:id/resume): only
// running/waiting_gate may pause; the pre-check is folded into the UPDATE's WHERE (atomic conditional update).
// Node states are untouched — after resume, execution continues from the original gate/checkpoint. Terminal/already paused -> explicit error.
func (s *Store) PauseRun(runID int64) error {
	res := s.db.Model(&model.WorkflowRun{}).
		Where("id = ? AND status IN ?", runID, []string{"running", "waiting_gate"}).
		Updates(map[string]any{"status": "paused", "updated_at": Now()})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		run, err := s.GetRun(runID)
		if err != nil {
			return err
		}
		return fmt.Errorf("run %d status is %s, only running/waiting_gate can be paused: %w", runID, run.Status, ErrRunStateInvalid)
	}
	return nil
}

// PendingGateRow is the aggregate row of GET /gates/pending (Dashboard todo list).
type PendingGateRow struct {
	RunID        int64     `gorm:"column:run_id"`
	RunKey       string    `gorm:"column:run_key"`
	NodeID       string    `gorm:"column:node_id"`
	Step         int       `gorm:"column:step"`
	Title        string    `gorm:"column:title"`
	GateRole     string    `gorm:"column:gate_role"`
	FeatureID    int64     `gorm:"column:feature_id"`
	FeatureKey   string    `gorm:"column:feature_key"`
	FeatureTitle string    `gorm:"column:feature_title"`
	ProjectID    int64     `gorm:"column:project_id"`
	UpdatedAt    time.Time `gorm:"column:updated_at"`
}

// ListPendingGateNodes aggregates all waiting gates: node status=waiting_gate and the run
// is waiting_gate (runs actively paused by the user stay out of the todo); ordered by wait duration descending (longest
// wait first). Repo attachments and wait duration are filled in by the caller (handler).
func (s *Store) ListPendingGateNodes() ([]PendingGateRow, error) {
	return s.ListPendingGateNodesScoped(nil, true)
}

// ListPendingGateNodesScoped narrows the human todo queue to the caller's
// project scope. all=true keeps the org-wide view for sysadmins.
func (s *Store) ListPendingGateNodesScoped(projectIDs []int64, all bool) ([]PendingGateRow, error) {
	out := []PendingGateRow{}
	q := s.db.Table("app_flow_nodes AS n").
		Select("n.run_id, w.key AS run_key, n.node_id, n.step, n.title, n.gate_role, n.updated_at, w.feature_id, f.key AS feature_key, f.title AS feature_title, f.project_id").
		Joins("JOIN app_flow_runs w ON w.id = n.run_id").
		Joins("JOIN app_flow_features f ON f.id = w.feature_id").
		Where("n.status = ? AND w.status = ?", "waiting_gate", "waiting_gate").
		Order("n.updated_at ASC")
	if !all {
		if len(projectIDs) == 0 {
			return out, nil
		}
		q = q.Where("f.project_id IN ?", projectIDs)
	}
	err := q.Scan(&out).Error
	return out, err
}

// SubmitAcceptance records the environment for this execution of B7 only.
func (s *Store) SubmitAcceptance(runID int64, environment, userName string, userID int64) error {
	environment = strings.TrimSpace(environment)
	if environment == "" || len([]rune(environment)) > 128 {
		return errors.New("acceptance environment must contain 1–128 characters")
	}
	return s.inKBTx(func(tx *gorm.DB) error {
		res := tx.Exec(`UPDATE app_flow_nodes SET acceptance_env=?, updated_at=?
			WHERE run_id=? AND node_id='B7' AND status='waiting_gate' AND COALESCE(acceptance_env,'')=''
			AND EXISTS (SELECT 1 FROM app_flow_runs w JOIN app_flow_features f ON f.id=w.feature_id
				WHERE w.id=? AND w.status='waiting_gate' AND w.current_node='B7' AND f.state='in_test')`,
			environment, Now(), runID, runID)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return ErrGateNotWaiting
		}
		st := &Store{db: tx}
		run, err := st.GetRun(runID)
		if err != nil {
			return err
		}
		if err := checkDelivery(tx, run.FeatureID); err != nil {
			return err
		}
		st.Audit(userID, userName, "acceptance.submit", "workflow_run", runID, environment)
		return nil
	})
}

// ConfirmDeliveryGate keeps a blocked testing handoff retryable, including its node and audit trail.
func (s *Store) ConfirmDeliveryGate(runID int64, nodeID, comment, userName string, userID int64) error {
	return s.inKBTx(func(tx *gorm.DB) error {
		st := &Store{db: tx}
		if nodeID == "B7" {
			node, err := st.GetNode(runID, nodeID)
			if err != nil {
				return err
			}
			if node.AcceptanceEnv == "" {
				return errors.New("submit the acceptance environment before approving B7")
			}
		}
		if err := st.DecideGate(runID, nodeID, true, comment, userName, userID, ""); err != nil {
			return err
		}
		run, err := st.GetRun(runID)
		if err != nil {
			return err
		}
		// Completed reviews may already have moved the parent to in_test; a later shard
		// still needs its own delivery before the gate can be approved.
		if err := checkDelivery(tx, run.FeatureID); err != nil {
			return err
		}
		return advanceFeatureTx(tx, run.FeatureID, model.NodeAdvancesState[nodeID], userName, userID)
	})
}

// DecideGate handles gate approval/rejection.
// Rejection is not failure: the node is marked rejected, the run marked rejected, historical snapshots kept.
// A non-empty rejectTarget records the target step of the rejection (e.g. B6); resume re-runs from that step.
func (s *Store) DecideGate(runID int64, nodeID string, approve bool, comment, userName string, userID int64, rejectTarget string) error {
	node, err := s.GetNode(runID, nodeID)
	if err != nil {
		return err
	}
	if node.Status != "waiting_gate" {
		return fmt.Errorf("node %s not in gate-waiting state: %w", nodeID, ErrGateNotWaiting)
	}
	if !approve && comment == "" {
		return ErrGateReasonRequired
	}
	if approve {
		if err := s.db.Exec(`UPDATE app_flow_nodes SET status='done', gate_comment=?, updated_at=? WHERE run_id=? AND node_id=?`,
			comment, Now(), runID, nodeID).Error; err != nil {
			return err
		}
		if err := s.SetRunStatus(runID, "running", nodeID); err != nil {
			return err
		}
		s.Audit(userID, userName, "gate.approve", "workflow_run", runID, fmt.Sprintf("%s 通过: %s", nodeID, comment))
		return nil
	}
	if err := s.db.Exec(`UPDATE app_flow_nodes SET status='rejected', gate_comment=?, reject_target=?, updated_at=? WHERE run_id=? AND node_id=?`,
		comment, rejectTarget, Now(), runID, nodeID).Error; err != nil {
		return err
	}
	if err := s.SetRunStatus(runID, "rejected", nodeID); err != nil {
		return err
	}
	s.Audit(userID, userName, "gate.reject", "workflow_run", runID, fmt.Sprintf("%s 驳回: %s", nodeID, comment))
	return nil
}

// ResetRejectedToTarget: if the run holds a rejected node carrying a rejection target step,
// reset all nodes between the target and the rejected node (inclusive) to pending and clear the marker.
// The target encoding supports the shard extension (spec §9.4 c: "B4:SR123"); the caller takes the shard suffix
// via PendingRejectTarget before the marker is cleared — the back-jump here uses the node part only. Returns whether a reset happened.
func (s *Store) ResetRejectedToTarget(runID int64) (bool, error) {
	var rej struct {
		NodeID  string `gorm:"column:node_id"`
		Target  string `gorm:"column:reject_target"`
		RejStep int    `gorm:"column:step"`
	}
	err := s.db.Table("app_flow_nodes").
		Select("node_id, reject_target, step").
		Where("run_id = ? AND status = 'rejected' AND reject_target != ''", runID).
		Order("step").Limit(1).Scan(&rej).Error
	if err != nil || rej.Target == "" {
		return false, err
	}
	tgtNode, _ := model.ParseRejectTarget(rej.Target)
	var tgtStep int
	if err := s.db.Table("app_flow_nodes").
		Select("step").Where("run_id = ? AND node_id = ?", runID, tgtNode).
		Scan(&tgtStep).Error; err != nil || tgtStep == 0 {
		// target step missing: clear the marker and degrade to re-running this node.
		_ = s.db.Exec(`UPDATE app_flow_nodes SET reject_target='' WHERE run_id=? AND node_id=?`, runID, rej.NodeID)
		return false, nil
	}
	if err := s.db.Exec(`UPDATE app_flow_nodes SET status='pending', output_json='{}', acceptance_env='', error=''
		WHERE run_id=? AND step >= ? AND step <= ?`, runID, tgtStep, rej.RejStep).Error; err != nil {
		return false, err
	}
	_ = s.db.Exec(`UPDATE app_flow_nodes SET reject_target='' WHERE run_id=? AND node_id=?`, runID, rej.NodeID)
	return true, nil
}

// PendingRejectTarget fetches the earliest rejected node in the run that carries a rejection target
// (nodeID = rejected node, target = raw encoding, possibly with a shard suffix); ok=false when none.
// Engine.Resume reads it before ResetRejectedToTarget clears the marker, for B4 shard-rejection
// focus pass-through (spec §9.4 c).
func (s *Store) PendingRejectTarget(runID int64) (nodeID, target string, ok bool) {
	var rej struct {
		NodeID string `gorm:"column:node_id"`
		Target string `gorm:"column:reject_target"`
	}
	err := s.db.Table("app_flow_nodes").
		Select("node_id, reject_target").
		Where("run_id = ? AND status = 'rejected' AND reject_target != ''", runID).
		Order("step").Limit(1).Scan(&rej).Error
	return rej.NodeID, rej.Target, err == nil && rej.Target != ""
}

// BranchFromGate forks a new branch from the given gate (parallel option comparison).
func (s *Store) BranchFromGate(runID int64, nodeID, createdBy string) (int64, error) {
	node, err := s.GetNode(runID, nodeID)
	if err != nil {
		return 0, err
	}
	if node.Status != "waiting_gate" && node.Status != "done" {
		return 0, fmt.Errorf("fork only from gate (waiting_gate/done): %w", ErrGateNotWaiting)
	}
	run, err := s.GetRun(runID)
	if err != nil {
		return 0, err
	}
	newRun, err := s.CreateRun(run.FeatureID, runID, createdBy)
	if err != nil {
		return 0, err
	}
	return newRun.ID, nil
}

// NextPendingNode finds the first pending/rejected node in a run.
func (s *Store) NextPendingNode(runID int64) (string, bool) {
	var nodeID string
	err := s.db.Raw(`SELECT node_id FROM app_flow_nodes WHERE run_id=? AND status IN ('pending','rejected') ORDER BY step LIMIT 1`, runID).
		Scan(&nodeID).Error
	return nodeID, err == nil && nodeID != ""
}

var _ = errors.New
