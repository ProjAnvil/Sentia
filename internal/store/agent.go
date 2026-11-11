// Package store：agent 执行流水线/事件流/插件清单与 spec 快照源（SPEC-AE T3）。
package store

import (
	"errors"
	"fmt"
	"log"
	"time"

	"gorm.io/gorm"
	"sentia/internal/model"
)

// pipelineRunningStatuses 运行中的活跃态（汇总口径 + 可暂停态）。
var pipelineRunningStatuses = []string{"dispatching", "coding", "testing", "reporting"}

// pipelineTerminalStatuses 终态集合（进入即写 finished_at；Cancel 的守卫排除集）。
var pipelineTerminalStatuses = []string{"success", "failed", "cancelled", "rejected"}

// pipelineTerminal 是否终态（进入即写 finished_at）。
func pipelineTerminal(status string) bool {
	for _, st := range pipelineTerminalStatuses {
		if st == status {
			return true
		}
	}
	return false
}

// State-machine guard sentinels (spec 8-P1.2): plain errors so this package
// stays free of errcode imports; server startup binds them to domain codes
// via errcode.RegisterSentinel, and guards wrap them with %w to carry detail.
var (
	// ErrPipelineStateInvalid marks a pipeline conditional-update guard
	// failure (RowsAffected==0 with the row present but in the wrong status).
	ErrPipelineStateInvalid = errors.New("pipeline state mismatch")
	// ErrSpecVersionNotFound marks a missing spec version lookup.
	ErrSpecVersionNotFound = errors.New("spec version not found")
	// ErrSpecNotFrozen marks a shard that has no frozen spec to reference.
	ErrSpecNotFrozen = errors.New("shard has no frozen spec")
)

// pipelineGuardErr 条件更新守卫失败（RowsAffected==0，即不存在或状态不符）时，
// 读取当前状态构造明确错误；并发下的最终裁决以 UPDATE 的 WHERE 为准，
// 此处读库仅用于报错文案，不参与守卫。
func (s *Store) pipelineGuardErr(id int64, expect string) error {
	p, err := s.GetPipeline(id)
	if err != nil {
		return err // 不存在（ErrNotFound）
	}
	return fmt.Errorf("pipeline %d status is %s, %s: %w", id, p.Status, expect, ErrPipelineStateInvalid)
}

// CreatePipeline 建流水线并连同 task 行一起写入（P0 一管道一任务），事务。
func (s *Store) CreatePipeline(p *model.AgentPipeline) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if p.Status == "" {
			p.Status = "queued"
		}
		if p.Stage == "" {
			p.Stage = "dispatching"
		}
		p.CreatedAt = Now()
		if err := tx.Create(p).Error; err != nil {
			return err
		}
		if p.RepoID <= 0 {
			return nil
		}
		return tx.Create(&model.AgentPipelineTask{
			PipelineID: p.ID, RepoID: p.RepoID, SystemRequirementID: p.SystemRequirementID,
			BranchName: p.BranchName, DispatchStatus: "pending",
		}).Error
	})
}

// GetPipeline 按 id 取流水线。
func (s *Store) GetPipeline(id int64) (*model.AgentPipeline, error) {
	var p model.AgentPipeline
	if err := s.db.First(&p, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	s.fillPipelineRepoNames([]*model.AgentPipeline{&p})
	return &p, nil
}

// fillPipelineRepoNames 批量回填 RepoName 计算列（活查 repos.name：repo 改名后
// 各处显示即时跟随，全站挂靠默认以 repo.name 呈现）。
func (s *Store) fillPipelineRepoNames(list []*model.AgentPipeline) {
	ids := map[int64]bool{}
	for _, p := range list {
		if p.RepoID > 0 {
			ids[p.RepoID] = true
		}
	}
	if len(ids) == 0 {
		return
	}
	keys := make([]int64, 0, len(ids))
	for id := range ids {
		keys = append(keys, id)
	}
	names := []struct {
		ID   int64
		Name string
	}{}
	if err := s.db.Table("repos").Select("id, name").Where("id IN ?", keys).Scan(&names).Error; err != nil {
		return
	}
	byID := map[int64]string{}
	for _, n := range names {
		byID[n.ID] = n.Name
	}
	for _, p := range list {
		p.RepoName = byID[p.RepoID]
	}
}

// ListPipelines 按 id 倒序取流水线；limit<=0 默认 100，>500 收敛到 500；
// projectID>0 经 feature join 按项目过滤（规格 §4.1：0/缺省 = 全部）。
func (s *Store) ListPipelines(limit int, projectID int64) ([]model.AgentPipeline, error) {
	if limit <= 0 {
		limit = 100
	} else if limit > 500 {
		limit = 500
	}
	q := s.db.Order("id DESC").Limit(limit)
	if projectID > 0 {
		q = q.Where("feature_id IN (?)",
			s.db.Model(&model.Feature{}).Select("id").Where("project_id = ?", projectID))
	}
	out := []model.AgentPipeline{}
	if err := q.Find(&out).Error; err != nil {
		return out, err
	}
	ptrs := make([]*model.AgentPipeline, len(out))
	for i := range out {
		ptrs[i] = &out[i]
	}
	s.fillPipelineRepoNames(ptrs)
	return out, nil
}

// PipelineSummaries 看板汇总：运行中（dispatching/coding/testing/reporting）、
// 等审、今日失败、今日完成。今日按 UTC 日（与 Now() 同源），依据 finished_at。
func (s *Store) PipelineSummaries() (running, waitingReview, failedToday, doneToday int64, err error) {
	if err = s.db.Model(&model.AgentPipeline{}).
		Where("status IN ?", pipelineRunningStatuses).Count(&running).Error; err != nil {
		return
	}
	if err = s.db.Model(&model.AgentPipeline{}).
		Where("status = ?", "waiting_review").Count(&waitingReview).Error; err != nil {
		return
	}
	day := Now().Format("2006-01-02")
	if err = s.db.Model(&model.AgentPipeline{}).
		Where("status = ? AND date(finished_at) = ?", "failed", day).Count(&failedToday).Error; err != nil {
		return
	}
	err = s.db.Model(&model.AgentPipeline{}).
		Where("status = ? AND date(finished_at) = ?", "success", day).Count(&doneToday).Error
	return
}

// ClaimPipeline 原子认领一条 queued 流水线：单语句条件 UPDATE（含子查询选队头）
// 置 dispatching + started_at/heartbeat_at，事务包裹保证 SQLite 下并发安全；
// 无候选（影响行数 0）返回 (nil, nil)。
// P0 单执行器：runnerID 暂不落列（实体无 runner 字段，多执行器路由为 P1，SPEC-AE §4.1），
// 仅保留签名占位。
func (s *Store) ClaimPipeline(runnerID string) (*model.AgentPipeline, error) {
	var claimed model.AgentPipeline
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var id int64
		if err := tx.Raw(`UPDATE agent_pipelines
			SET status='dispatching', stage='dispatching', started_at=?, heartbeat_at=?
			WHERE id = (SELECT id FROM agent_pipelines WHERE status='queued' ORDER BY id LIMIT 1)
			RETURNING id`, Now(), Now()).Scan(&id).Error; err != nil {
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

// UpdatePipelineStatus 更新状态/阶段/错误；空串字段不覆盖；进入终态时写 finished_at。
func (s *Store) UpdatePipelineStatus(id int64, status, stage, errMsg string) error {
	updates := map[string]any{}
	if status != "" {
		updates["status"] = status
	}
	if stage != "" {
		updates["stage"] = stage
	}
	if errMsg != "" {
		updates["error"] = errMsg
	}
	if pipelineTerminal(status) {
		updates["finished_at"] = Now()
	}
	if len(updates) == 0 {
		return nil
	}
	return s.db.Model(&model.AgentPipeline{}).Where("id = ?", id).Updates(updates).Error
}

// SetPipelineSession 记录 CLI 会话 id（pause/resume 恢复用）。
func (s *Store) SetPipelineSession(id int64, sessionID string) error {
	return s.db.Model(&model.AgentPipeline{}).Where("id = ?", id).
		Update("session_id", sessionID).Error
}

// TouchPipelineHeartbeat 刷新心跳时间（90s 无心跳由 runner 侧转 paused）。
func (s *Store) TouchPipelineHeartbeat(id int64) error {
	return s.db.Model(&model.AgentPipeline{}).Where("id = ?", id).
		Update("heartbeat_at", Now()).Error
}

// StalePausePipelines 心跳超时自愈：运行态（dispatching/coding/testing/
// reporting）且 heartbeat_at 早于 olderThan 的流水线批量置 paused（runner
// 崩溃后无人接管——resume/retry 守卫只认 paused|failed，不 sweep 会永久卡
// 运行态）。heartbeat_at 为零值（旧数据/从未起跳）的行排除。返回受影响
// 行数；错误仅记日志——调用方是列表/详情入口的顺带 sweep，不阻断读路径。
func (s *Store) StalePausePipelines(olderThan time.Time) int64 {
	res := s.db.Model(&model.AgentPipeline{}).
		Where("status IN ?", pipelineRunningStatuses).
		Where("heartbeat_at IS NOT NULL AND heartbeat_at != ?", time.Time{}).
		Where("heartbeat_at < ?", olderThan).
		Updates(map[string]any{"status": "paused"})
	if res.Error != nil {
		log.Printf("[store] StalePausePipelines(olderThan=%s): %v", olderThan.Format(time.RFC3339), res.Error)
		return 0
	}
	return res.RowsAffected
}

// HasActivePipelineForRepo 同 repo 运行中互斥（SPEC-AE §4.1「同一 repo 同时
// 至多一条运行中流水线」）：返回该 repo 上排队/运行中的流水线（最新一条），
// 无冲突返回 nil；excludeID 排除自身（0 = 不排除）。paused 不算——用户显式
// 暂停的现场不等同在跑，resume 走原流水线。
func (s *Store) HasActivePipelineForRepo(repoID, excludeID int64) (*model.AgentPipeline, error) {
	q := s.db.Where("repo_id = ? AND status IN ?", repoID,
		append([]string{"queued"}, pipelineRunningStatuses...))
	if excludeID > 0 {
		q = q.Where("id != ?", excludeID)
	}
	var p model.AgentPipeline
	err := q.Order("id DESC").First(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// SavePipelineResult 回填测试报告 / diff 统计 / 是否已推送。
func (s *Store) SavePipelineResult(id int64, testReport, diffStat string, pushed bool) error {
	return s.db.Model(&model.AgentPipeline{}).Where("id = ?", id).
		Updates(map[string]any{
			"test_report": testReport, "diff_stat": diffStat, "pushed": pushed,
		}).Error
}

// ReviewPipeline 人工审核：仅 waiting_review 可审（waiting_review 由 runner 先行设置）；
// approve→success，驳回→rejected；写 review_comment/review_by/finished_at。
// 前置校验并入 UPDATE 的 WHERE（条件更新原子化，防并发改状态穿过校验）。
func (s *Store) ReviewPipeline(id int64, approve bool, comment, by string) error {
	status := "rejected"
	if approve {
		status = "success"
	}
	res := s.db.Model(&model.AgentPipeline{}).
		Where("id = ? AND status = ?", id, "waiting_review").
		Updates(map[string]any{
			"status": status, "review_comment": comment, "review_by": by, "finished_at": Now(),
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return s.pipelineGuardErr(id, "only waiting_review can be reviewed")
	}
	return nil
}

// PausePipeline 暂停：仅运行中（dispatching/coding/testing/reporting）可；
// 前置校验并入 UPDATE 的 WHERE（条件更新原子化）。
func (s *Store) PausePipeline(id int64) error {
	res := s.db.Model(&model.AgentPipeline{}).
		Where("id = ? AND status IN ?", id, pipelineRunningStatuses).
		Updates(map[string]any{"status": "paused"})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return s.pipelineGuardErr(id, "only running (dispatching/coding/testing/reporting) can be paused")
	}
	return nil
}

// ResumePipelineToQueued 恢复/重试：paused→queued（保留 session_id，CLI 会话
// 续跑）或 failed→queued（重试为全新执行，session_id 清空，失败会话不恢复）；
// 前置校验并入各 UPDATE 的 WHERE（条件更新原子化），两分支状态集互斥、顺序
// 执行无竞态窗口。
func (s *Store) ResumePipelineToQueued(id int64) error {
	res := s.db.Model(&model.AgentPipeline{}).
		Where("id = ? AND status = ?", id, "paused").
		Updates(map[string]any{"status": "queued", "stage": "dispatching"})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected > 0 {
		return nil
	}
	res = s.db.Model(&model.AgentPipeline{}).
		Where("id = ? AND status = ?", id, "failed").
		Updates(map[string]any{
			"status": "queued", "stage": "dispatching", "session_id": "",
			// 清掉上次失败的残留：error 置空（map 更新写零值）；
			// finished_at 归 NULL（date(finished_at) 对 NULL 返回 NULL，
			// 不再命中 failed_today 的日期匹配，与查询口径兼容）。
			"error": "", "finished_at": gorm.Expr("NULL"),
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return s.pipelineGuardErr(id, "only paused/failed can be resumed or retried")
	}
	return nil
}

// CancelPipeline 终止：非终态→cancelled（不可恢复）+ finished_at；
// 前置校验并入 UPDATE 的 WHERE（条件更新原子化）。
func (s *Store) CancelPipeline(id int64) error {
	res := s.db.Model(&model.AgentPipeline{}).
		Where("id = ? AND status NOT IN ?", id, pipelineTerminalStatuses).
		Updates(map[string]any{"status": "cancelled", "finished_at": Now()})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return s.pipelineGuardErr(id, "terminal status, cannot cancel")
	}
	return nil
}

// AppendEvent 追加流水线事件：同事务内取管道内 max(seq)+1 再插入，
// 唯一性由复合唯一索引 idx_pipeline_seq 兜底。
func (s *Store) AppendEvent(pipelineID int64, channel, payload string) (int64, error) {
	var seq int64
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var maxSeq int64
		if err := tx.Model(&model.AgentPipelineEvent{}).
			Where("pipeline_id = ?", pipelineID).
			Select("COALESCE(MAX(seq), 0)").Scan(&maxSeq).Error; err != nil {
			return err
		}
		seq = maxSeq + 1
		return tx.Create(&model.AgentPipelineEvent{
			PipelineID: pipelineID, Seq: seq, Channel: channel,
			Payload: payload, CreatedAt: Now(),
		}).Error
	})
	return seq, err
}

// ListEventsAfter 取管道内 seq 大于 afterSeq 的事件（升序）；limit>0 时限条数。
func (s *Store) ListEventsAfter(pipelineID, afterSeq int64, limit int) ([]model.AgentPipelineEvent, error) {
	q := s.db.Where("pipeline_id = ? AND seq > ?", pipelineID, afterSeq).Order("seq")
	if limit > 0 {
		q = q.Limit(limit)
	}
	out := []model.AgentPipelineEvent{}
	return out, q.Find(&out).Error
}

// ---------- 插件（E-5：marketplace 源白名单 + 版本 pin 清单） ----------

// ListRegistries 全部插件注册表条目。
func (s *Store) ListRegistries() ([]model.PluginRegistry, error) {
	out := []model.PluginRegistry{}
	return out, s.db.Order("id DESC").Find(&out).Error
}

// CreateRegistry 登记插件源。
func (s *Store) CreateRegistry(r *model.PluginRegistry) error {
	r.CreatedAt = Now()
	return s.db.Create(r).Error
}

// DeleteRegistry 删除插件源登记。
func (s *Store) DeleteRegistry(id int64) error {
	return s.db.Delete(&model.PluginRegistry{}, id).Error
}

// ListPlugins 全部已安装插件（含禁用，配置台用）。
func (s *Store) ListPlugins() ([]model.PluginItem, error) {
	out := []model.PluginItem{}
	return out, s.db.Order("id DESC").Find(&out).Error
}

// GetPlugin 按 id 取插件清单项；不存在返回 ErrNotFound。
func (s *Store) GetPlugin(id int64) (*model.PluginItem, error) {
	var p model.PluginItem
	if err := s.db.First(&p, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &p, nil
}

// GetPluginByName 按插件名取清单项（安装幂等定位，与 UpsertPlugin 同口径）；
// 不存在返回 ErrNotFound。
func (s *Store) GetPluginByName(name string) (*model.PluginItem, error) {
	var p model.PluginItem
	if err := s.db.Where("name = ?", name).First(&p).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &p, nil
}

// UpsertPlugin 幂等写插件清单：有 ID 按主键，否则按 name 定位；存在则更新，否则新建。
func (s *Store) UpsertPlugin(p *model.PluginItem) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		q := tx.Model(&model.PluginItem{})
		if p.ID > 0 {
			q = q.Where("id = ?", p.ID)
		} else {
			q = q.Where("name = ?", p.Name)
		}
		var existing model.PluginItem
		err := q.First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			p.CreatedAt = Now()
			p.UpdatedAt = Now()
			return tx.Create(p).Error
		}
		if err != nil {
			return err
		}
		p.ID = existing.ID
		p.CreatedAt = existing.CreatedAt
		p.UpdatedAt = Now()
		return tx.Save(p).Error
	})
}

// TogglePlugin 启用/禁用插件。
func (s *Store) TogglePlugin(id int64, enabled bool) error {
	return s.db.Model(&model.PluginItem{}).Where("id = ?", id).
		Updates(map[string]any{"enabled": enabled, "updated_at": Now()}).Error
}

// DeletePlugin 卸载插件。
func (s *Store) DeletePlugin(id int64) error {
	return s.db.Delete(&model.PluginItem{}, id).Error
}

// EnabledPlugins 启用中的插件（agent 运行环境装配清单）。
func (s *Store) EnabledPlugins() ([]model.PluginItem, error) {
	out := []model.PluginItem{}
	return out, s.db.Where("enabled = ?", true).Order("id").Find(&out).Error
}

// ---------- spec/plan 快照源（raw 表） ----------

// GetSpecVersion 按版本取 spec 原文与冻结位（下发时冻结快照用）。
// systemRequirementID>0 取该分片的版本（version 分片内递增后同 feature 各分片
// 版本号会重合，必须带分片维度定位）；0 取 legacy NULL 组（存量库行为不变）。
// 最新 plan 快照复用既有 LatestPlan（entities.go）。
func (s *Store) GetSpecVersion(featureID, systemRequirementID int64, version int) (content string, frozen bool, err error) {
	var row struct {
		Content string
		Frozen  int
	}
	q := s.db.Table("specs").Select("content, frozen").
		Where("feature_id = ? AND version = ?", featureID, version)
	if systemRequirementID > 0 {
		q = q.Where("system_requirement_id = ?", systemRequirementID)
	} else {
		q = q.Where("system_requirement_id IS NULL")
	}
	err = q.Limit(1).Scan(&row).Error
	if err != nil {
		return "", false, err
	}
	if row.Content == "" {
		return "", false, ErrSpecVersionNotFound
	}
	return row.Content, row.Frozen == 1, nil
}

// LatestFrozenSpecShard 取系统需求分片最新冻结版 spec（流水线分片引用用；
// 规格 §9.4 g：AgentPipeline 快照改引用该 repo 下系统需求的冻结分片）。
// 无冻结分片时报错（引导先过 B4 gate）。
func (s *Store) LatestFrozenSpecShard(featureID, systemRequirementID int64) (content string, version int, err error) {
	var row struct {
		Content string
		Version int
	}
	err = s.db.Table("specs").Select("content, version").
		Where("feature_id = ? AND system_requirement_id = ? AND frozen = 1", featureID, systemRequirementID).
		Order("version DESC").Limit(1).Scan(&row).Error
	if err != nil {
		return "", 0, err
	}
	if row.Version == 0 {
		return "", 0, ErrSpecNotFrozen
	}
	return row.Content, row.Version, nil
}

// ---------- feature 产物（T9 回填：测试报告等 key-value 产物） ----------

// SetFeatureArtifact 写 feature 级产物（key-value，如 test_report）：
// 同 (feature_id, key) 覆盖更新（幂等）。表为 raw 手动建表
// （store.go rawTables，与 specs 同款模式）。
func (s *Store) SetFeatureArtifact(featureID int64, key, content string) error {
	return s.db.Exec(`INSERT INTO artifacts(feature_id, key, content, updated_at)
		VALUES(?,?,?,?)
		ON CONFLICT(feature_id, key) DO UPDATE SET content=excluded.content, updated_at=excluded.updated_at`,
		featureID, key, content, Now()).Error
}
