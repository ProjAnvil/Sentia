// Package store: AI 感知队列（Task 8）——perception_tasks 表的入队
// （防重入）、单语句原子认领与终态收尾。独立于 agent_pipelines（规格：
// 感知队列与执行流水线互不触碰）。消费 goroutine 在 internal/perception。
package store

import (
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"sentia/internal/model"
)

// ErrPerceptionRunning 同 repo 已有 queued/running 感知任务（防重入），
// server 层映射 409。
var ErrPerceptionRunning = errors.New("store: perception already queued or running for this repo")

// 感知任务状态（model.PerceptionTask.Status 取值）。
const (
	perceptionStatusQueued  = "queued"
	perceptionStatusRunning = "running"
	perceptionStatusDone    = "done"
	perceptionStatusFailed  = "failed"
)

// EnqueuePerception 入队一次感知任务：kinds 逗号连接落库。同 repo 已有
// queued/running 行 → ErrPerceptionRunning。防重入用单语句
// INSERT..WHERE NOT EXISTS（SQLite 单写者下原子，无需 check-then-insert
// 的竞态窗口）；无新行（RETURNING 空）即防重入命中。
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

// ClaimNextPerception 原子认领一条 queued 感知任务：单语句条件 UPDATE
// （子查询选队头）置 running + started_at，事务包裹保证 SQLite 下并发安全
// （与 ClaimPipeline 同构，但表独立、无 runner 维度——单消费者 v1）；
// 无候选（影响行数 0）返回 (nil, nil)。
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
			return nil // 无候选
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

// FinishPerception 收尾：failed 置 failed（result 记错误信息），否则 done
// （result 记摘要）；finished_at 一并落库。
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

// FailStalePerceptions 启动清扫（崩溃恢复）：queued/running 全部置 failed
// （result 固定「进程重启中断」，finished_at=Now）。进程硬崩溃后 running 行
// 永不收尾，EnqueuePerception 的防重入 NOT EXISTS 会 409 封死该 repo——
// server.Run 在 StartConsumer 之前调用。返回影响行数（0 = 无残留，幂等）。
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

// LatestPerception 取 repo 最近一次感知任务（id 倒序第一条）；无任务返回
// ErrNotFound。Task 10 UI 轮询用（路由归属 Task 9）。
func (s *Store) LatestPerception(repoID int64) (*model.PerceptionTask, error) {
	var t model.PerceptionTask
	if err := s.db.Where("repo_id = ?", repoID).Order("id DESC").First(&t).Error; err != nil {
		return nil, err
	}
	return &t, nil
}
