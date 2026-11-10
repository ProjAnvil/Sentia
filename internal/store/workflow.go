// Package store: workflow 运行与节点持久化、gate 决策（B 层）。GORM 实现。
package store

import (
	"errors"
	"fmt"

	"gorm.io/gorm"
	"sentia/internal/model"
)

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

// DecideGate 处理 gate 确认/驳回。
// 驳回不是失败：节点标记 rejected，run 标记 rejected，历史快照保留。
// rejectTarget 非空时记录驳回目标步（如 B6），恢复时从目标步重跑。
func (s *Store) DecideGate(runID int64, nodeID string, approve bool, comment, userName string, userID int64, rejectTarget string) error {
	node, err := s.GetNode(runID, nodeID)
	if err != nil {
		return err
	}
	if node.Status != "waiting_gate" {
		return fmt.Errorf("节点 %s 不在 gate 等待状态", nodeID)
	}
	if !approve && comment == "" {
		return fmt.Errorf("驳回必须填写意见")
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
// 返回是否发生了重置。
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
	var tgtStep int
	if err := s.db.Table("workflow_nodes").
		Select("step").Where("run_id = ? AND node_id = ?", runID, rej.Target).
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

// BranchFromGate 从指定 gate 分叉出新分支（并行方案对比）。
func (s *Store) BranchFromGate(runID int64, nodeID, createdBy string) (int64, error) {
	node, err := s.GetNode(runID, nodeID)
	if err != nil {
		return 0, err
	}
	if node.Status != "waiting_gate" && node.Status != "done" {
		return 0, fmt.Errorf("只能从 gate（waiting_gate/done）分叉")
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
