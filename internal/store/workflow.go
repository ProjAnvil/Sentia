// Package store: workflow 运行与节点持久化、gate 决策（B 层）。GORM 实现。
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
	"sentia/internal/model"
)

// templateKinds run 记录模板版本 pin 的四个 kind（A6-4）。
var templateKinds = []string{"spec", "plan", "testcase", "release"}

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

// defaultTemplatePins 各 kind 当前生效的默认模板 pin（无可用模板的 kind 省略）。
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

// RunTemplatePins 解析 run 冻结的模板版本 pin（A6-4）；无记录/解析失败返回空
// map（调用方回退 DefaultTemplate，与老数据行为一致）。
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

// SetRunTemplatePins 覆盖 run 的模板版本 pin（start run 时显式指定版本用）。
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

// CreateRun 创建 workflow 主干或从 gate 分叉的分支。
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
			// 分支继承父 run 已完成节点的快照。
			if err := tx.Exec(`INSERT INTO workflow_nodes(run_id,node_id,step,title,status,input_json,output_json,snapshot_version,gate_role,gate_comment,error,updated_at)
			  SELECT ?,node_id,step,title,status,input_json,output_json,snapshot_version,gate_role,gate_comment,error,updated_at FROM workflow_nodes WHERE run_id=?`,
				run.ID, branchOf).Error; err != nil {
				return err
			}
			var cur string
			tx.Raw(`SELECT current_node FROM workflow_runs WHERE id = ?`, branchOf).Scan(&cur)
			run.CurrentNode = cur
			if err := tx.Model(run).Update("current_node", cur).Error; err != nil {
				return err
			}
		}
		// A6-4：run 创建即冻结所用模板版本（可回溯"当时用了哪个版本"）；
		// 分支 run 继承父 run 的 pin（分叉沿用同一套模板基线）。
		tv := ""
		if branchOf > 0 {
			tx.Raw(`SELECT template_versions FROM workflow_runs WHERE id = ?`, branchOf).Scan(&tv)
		} else if b, err := json.Marshal(s.defaultTemplatePins()); err == nil {
			tv = string(b)
		}
		if tv != "" {
			if err := tx.Exec(`UPDATE workflow_runs SET template_versions=? WHERE id=?`, tv, run.ID).Error; err != nil {
				return err
			}
			run.TemplateVersions = tv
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
	err := s.db.Table("workflow_runs AS w").
		Select("w.*, f.title AS feature_title").
		Joins("JOIN features f ON f.id = w.feature_id").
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
	err := s.db.Table("workflow_runs AS w").
		Select("w.*, f.title AS feature_title").
		Joins("JOIN features f ON f.id = w.feature_id").
		Where("w.feature_id = ?", featureID).
		Order("w.id DESC").Scan(&out).Error
	return out, err
}

func (s *Store) ListRunNodes(runID int64) ([]model.WorkflowNode, error) {
	out := []model.WorkflowNode{}
	return out, s.db.Where("run_id = ?", runID).Order("step").Find(&out).Error
}

func (s *Store) GetNode(runID int64, nodeID string) (*model.WorkflowNode, error) {
	var n model.WorkflowNode
	if err := s.db.Where("run_id = ? AND node_id = ?", runID, nodeID).First(&n).Error; err != nil {
		return nil, err
	}
	return &n, nil
}

// SetNodeStatus 更新节点状态并 bump 快照版本，返回新版本号。
func (s *Store) SetNodeStatus(runID int64, nodeID, status, outputJSON, errMsg string) (int, error) {
	var ver int
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Raw(`SELECT snapshot_version FROM workflow_nodes WHERE run_id = ? AND node_id = ?`, runID, nodeID).
			Scan(&ver).Error; err != nil {
			return err
		}
		ver++
		if outputJSON == "" {
			outputJSON = "{}"
		}
		return tx.Exec(`UPDATE workflow_nodes SET status=?, output_json=?, snapshot_version=?, error=?, updated_at=? WHERE run_id=? AND node_id=?`,
			status, outputJSON, ver, errMsg, Now(), runID, nodeID).Error
	})
	return ver, err
}

func (s *Store) SetNodeInput(runID int64, nodeID, inputJSON string) error {
	return s.db.Exec(`UPDATE workflow_nodes SET input_json=?, updated_at=? WHERE run_id=? AND node_id=?`,
		inputJSON, Now(), runID, nodeID).Error
}

func (s *Store) SetRunStatus(runID int64, status, currentNode string) error {
	return s.db.Model(&model.WorkflowRun{}).Where("id = ?", runID).
		Updates(map[string]any{"status": status, "current_node": currentNode, "updated_at": Now()}).Error
}

// PauseRun 主动暂停（B-12，与 POST /runs/:id/resume 对称）：仅
// running/waiting_gate 可暂停，前置校验并入 UPDATE 的 WHERE（条件更新原子化）。
// 节点状态不动——恢复后从原 gate/断点继续。终态/已暂停 → 明确报错。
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

// PendingGateRow 是 GET /gates/pending 的聚合行（Dashboard 待办）。
type PendingGateRow struct {
	RunID        int64     `gorm:"column:run_id"`
	NodeID       string    `gorm:"column:node_id"`
	Step         int       `gorm:"column:step"`
	Title        string    `gorm:"column:title"`
	GateRole     string    `gorm:"column:gate_role"`
	FeatureID    int64     `gorm:"column:feature_id"`
	FeatureTitle string    `gorm:"column:feature_title"`
	UpdatedAt    time.Time `gorm:"column:updated_at"`
}

// ListPendingGateNodes 聚合全部等待中的 gate：节点 status=waiting_gate 且 run
// 处于 waiting_gate（用户主动暂停的 run 不进待办）；按等待时长降序（最久
// 等待在前）。repo 挂靠与等待时长由调用方（handler）补充。
func (s *Store) ListPendingGateNodes() ([]PendingGateRow, error) {
	out := []PendingGateRow{}
	err := s.db.Table("workflow_nodes AS n").
		Select("n.run_id, n.node_id, n.step, n.title, n.gate_role, n.updated_at, w.feature_id, f.title AS feature_title").
		Joins("JOIN workflow_runs w ON w.id = n.run_id").
		Joins("JOIN features f ON f.id = w.feature_id").
		Where("n.status = ? AND w.status = ?", "waiting_gate", "waiting_gate").
		Order("n.updated_at ASC").Scan(&out).Error
	return out, err
}

// DecideGate 处理 gate 确认/驳回。
// 驳回不是失败：节点标记 rejected，run 标记 rejected，历史快照保留。
// rejectTarget 非空时记录驳回目标步（如 B6），恢复时从目标步重跑。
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
		if err := s.db.Exec(`UPDATE workflow_nodes SET status='done', gate_comment=?, updated_at=? WHERE run_id=? AND node_id=?`,
			comment, Now(), runID, nodeID).Error; err != nil {
			return err
		}
		if err := s.SetRunStatus(runID, "running", nodeID); err != nil {
			return err
		}
		s.Audit(userID, userName, "gate.approve", "workflow_run", runID, fmt.Sprintf("%s 通过: %s", nodeID, comment))
		return nil
	}
	if err := s.db.Exec(`UPDATE workflow_nodes SET status='rejected', gate_comment=?, reject_target=?, updated_at=? WHERE run_id=? AND node_id=?`,
		comment, rejectTarget, Now(), runID, nodeID).Error; err != nil {
		return err
	}
	if err := s.SetRunStatus(runID, "rejected", nodeID); err != nil {
		return err
	}
	s.Audit(userID, userName, "gate.reject", "workflow_run", runID, fmt.Sprintf("%s 驳回: %s", nodeID, comment))
	return nil
}

// ResetRejectedToTarget 若 run 中存在「带驳回目标步」的 rejected 节点，
// 把目标步到被驳回节点之间（含两端）的所有节点重置为 pending 并清除标记。
// 目标编码支持分片扩展（规格 §9.4 c："B4:SR123"），分片后缀由调用方在清除
// 标记前经 PendingRejectTarget 取走，这里只按节点部分回跳。返回是否发生了重置。
func (s *Store) ResetRejectedToTarget(runID int64) (bool, error) {
	var rej struct {
		NodeID  string `gorm:"column:node_id"`
		Target  string `gorm:"column:reject_target"`
		RejStep int    `gorm:"column:step"`
	}
	err := s.db.Table("workflow_nodes").
		Select("node_id, reject_target, step").
		Where("run_id = ? AND status = 'rejected' AND reject_target != ''", runID).
		Order("step").Limit(1).Scan(&rej).Error
	if err != nil || rej.Target == "" {
		return false, err
	}
	tgtNode, _ := model.ParseRejectTarget(rej.Target)
	var tgtStep int
	if err := s.db.Table("workflow_nodes").
		Select("step").Where("run_id = ? AND node_id = ?", runID, tgtNode).
		Scan(&tgtStep).Error; err != nil || tgtStep == 0 {
		// 目标步不存在：清除标记，退化为重跑本节点。
		_ = s.db.Exec(`UPDATE workflow_nodes SET reject_target='' WHERE run_id=? AND node_id=?`, runID, rej.NodeID)
		return false, nil
	}
	if err := s.db.Exec(`UPDATE workflow_nodes SET status='pending', output_json='{}', error=''
		WHERE run_id=? AND step >= ? AND step <= ?`, runID, tgtStep, rej.RejStep).Error; err != nil {
		return false, err
	}
	_ = s.db.Exec(`UPDATE workflow_nodes SET reject_target='' WHERE run_id=? AND node_id=?`, runID, rej.NodeID)
	return true, nil
}

// PendingRejectTarget 取 run 中最早一条带驳回目标步的 rejected 节点
//（nodeID = 被驳回节点，target = 原始编码，可能含分片后缀）；无则 ok=false。
// Engine.Resume 在 ResetRejectedToTarget 清除标记前读取，用于 B4 分片驳回
// 焦点透传（规格 §9.4 c）。
func (s *Store) PendingRejectTarget(runID int64) (nodeID, target string, ok bool) {
	var rej struct {
		NodeID string `gorm:"column:node_id"`
		Target string `gorm:"column:reject_target"`
	}
	err := s.db.Table("workflow_nodes").
		Select("node_id, reject_target").
		Where("run_id = ? AND status = 'rejected' AND reject_target != ''", runID).
		Order("step").Limit(1).Scan(&rej).Error
	return rej.NodeID, rej.Target, err == nil && rej.Target != ""
}

// BranchFromGate 从指定 gate 分叉出新分支（并行方案对比）。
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

// NextPendingNode 找到 run 中第一个 pending/rejected 节点。
func (s *Store) NextPendingNode(runID int64) (string, bool) {
	var nodeID string
	err := s.db.Raw(`SELECT node_id FROM workflow_nodes WHERE run_id=? AND status IN ('pending','rejected') ORDER BY step LIMIT 1`, runID).
		Scan(&nodeID).Error
	return nodeID, err == nil && nodeID != ""
}

var _ = errors.New
