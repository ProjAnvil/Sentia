// Package store: 设计物料 v2（Task 5）——enum / database / redis_key 三类
// 设计的通用 CRUD、草稿 upsert 与确认。draft 由 AI 感知经 UpsertDesignDraft
// 写入，人工 ConfirmDesign 定稿（图谱边回填钩子由 server 层触发）。
// 自然键：enum=(repo_id, code)、database=(repo_id, name)、redis_key=(repo_id, key_pattern)。
package store

import (
	"fmt"

	"sentia/internal/model"
)

// DesignKind 设计物料三类。
type DesignKind string

const (
	DesignKindEnum     DesignKind = "enum"
	DesignKindDatabase DesignKind = "database"
	DesignKindRedisKey DesignKind = "redis_key"
)

// UpsertDesignDraft 的动作语义（Task 6 REST / Task 9 MCP 写工具的返回契约）。
const (
	UpsertActionCreated          = "created"           // 新建草稿
	UpsertActionReplaced         = "replaced"          // 原地替换同键草稿（ID 不变）
	UpsertActionSkippedConfirmed = "skipped_confirmed" // 同键已确认，跳过不动
)

// 设计物料行状态与来源（redis_keys 存量行回填 confirmed/manual）。
const (
	designStatusDraft     = "draft"
	designStatusConfirmed = "confirmed"
	designSourceManual    = "manual"
)

// DesignStatusConfirmed 导出确认态字面量（server/graph 层判定 DEFINES 边用）。
const DesignStatusConfirmed = designStatusConfirmed

// designTable 三类设计对应的表名。
func (k DesignKind) table() (string, error) {
	switch k {
	case DesignKindEnum:
		return "enum_designs", nil
	case DesignKindDatabase:
		return "database_designs", nil
	case DesignKindRedisKey:
		return "redis_keys", nil
	default:
		return "", fmt.Errorf("store: unknown design kind %q", string(k))
	}
}

// UpsertDesignDraft 按自然键写入设计草稿（查询式 upsert，只动 status='draft'
// 的行）：同键已有 confirmed 行 → skipped_confirmed（原行不动）；同键已有
// draft 行 → 原地替换内容（replaced）；否则创建新草稿（created）。
// row 需为 *model.EnumDesign / *model.DatabaseDesign / *model.RedisKeyDesign
// 且与 kind 匹配，携带自然键与内容字段。
func (s *Store) UpsertDesignDraft(kind DesignKind, row any) (string, error) {
	switch kind {
	case DesignKindEnum:
		r, ok := row.(*model.EnumDesign)
		if !ok {
			return "", fmt.Errorf("store: %s requires *model.EnumDesign, got %T", kind, row)
		}
		confirmed, draftID, err := s.probeDesignDraft("enum_designs", map[string]any{"repo_id": r.RepoID, "code": r.Code})
		if err != nil {
			return "", err
		}
		if confirmed {
			return UpsertActionSkippedConfirmed, nil
		}
		if draftID > 0 {
			r.ID = draftID
			return UpsertActionReplaced, s.db.Model(&model.EnumDesign{}).Where("id = ?", draftID).Updates(map[string]any{
				"project_id": r.ProjectID, "name": r.Name, "description": r.Description,
				"values_json": r.ValuesJSON, "source": r.Source, "updated_at": Now(),
			}).Error
		}
		r.Status = designStatusDraft
		r.CreatedAt, r.UpdatedAt = Now(), Now()
		return UpsertActionCreated, s.db.Create(r).Error
	case DesignKindDatabase:
		r, ok := row.(*model.DatabaseDesign)
		if !ok {
			return "", fmt.Errorf("store: %s requires *model.DatabaseDesign, got %T", kind, row)
		}
		confirmed, draftID, err := s.probeDesignDraft("database_designs", map[string]any{"repo_id": r.RepoID, "name": r.Name})
		if err != nil {
			return "", err
		}
		if confirmed {
			return UpsertActionSkippedConfirmed, nil
		}
		if draftID > 0 {
			r.ID = draftID
			return UpsertActionReplaced, s.db.Model(&model.DatabaseDesign{}).Where("id = ?", draftID).Updates(map[string]any{
				"database_id": r.DatabaseID, "description": r.Description,
				"tables_json": r.TablesJSON, "source": r.Source, "updated_at": Now(),
			}).Error
		}
		r.Status = designStatusDraft
		r.CreatedAt, r.UpdatedAt = Now(), Now()
		return UpsertActionCreated, s.db.Create(r).Error
	case DesignKindRedisKey:
		r, ok := row.(*model.RedisKeyDesign)
		if !ok {
			return "", fmt.Errorf("store: %s requires *model.RedisKeyDesign, got %T", kind, row)
		}
		confirmed, draftID, err := s.probeDesignDraft("redis_keys", map[string]any{"repo_id": r.RepoID, "key_pattern": r.KeyPattern})
		if err != nil {
			return "", err
		}
		if confirmed {
			return UpsertActionSkippedConfirmed, nil
		}
		if draftID > 0 {
			r.ID = draftID
			return UpsertActionReplaced, s.db.Model(&model.RedisKeyDesign{}).Where("id = ?", draftID).Updates(map[string]any{
				"feature_id": r.FeatureID, "ttl": r.TTL, "value_struct": r.ValueStruct,
				"serialization": r.Serialization, "scenario": r.Scenario, "source": r.Source,
			}).Error
		}
		r.Status = designStatusDraft
		r.CreatedAt = Now()
		return UpsertActionCreated, s.db.Create(r).Error
	default:
		return "", fmt.Errorf("store: unknown design kind %q", string(kind))
	}
}

// probeDesignDraft 按自然键探测同键行：confirmed 行存在 → (true, 0)；
// 否则返回首个 draft 行 ID（无草稿 → 0）。redis_keys 存量重复行场景下
// 查询式判定依旧成立（重复旧行回填为 confirmed，同键草稿不再写入）。
func (s *Store) probeDesignDraft(table string, key map[string]any) (confirmed bool, draftID int64, err error) {
	var ids []int64
	if err = s.db.Table(table).Where(key).Where("status = ?", designStatusConfirmed).
		Pluck("id", &ids).Error; err != nil {
		return false, 0, err
	}
	if len(ids) > 0 {
		return true, 0, nil
	}
	ids = nil
	if err = s.db.Table(table).Where(key).Where("status = ?", designStatusDraft).
		Pluck("id", &ids).Error; err != nil {
		return false, 0, err
	}
	if len(ids) > 0 {
		return false, ids[0], nil
	}
	return false, 0, nil
}

// ListDesigns 按 repo 列出该类设计（id 倒序；repoID<=0 全量）。返回具体
// 类型切片：[]model.EnumDesign / []model.DatabaseDesign / []model.RedisKeyDesign
// （redis 类带 repo_name，与 ListRedisKeys 同构）。
func (s *Store) ListDesigns(kind DesignKind, repoID int64) (any, error) {
	switch kind {
	case DesignKindEnum:
		out := []model.EnumDesign{}
		q := s.db.Model(&model.EnumDesign{})
		if repoID > 0 {
			q = q.Where("repo_id = ?", repoID)
		}
		return out, q.Order("id DESC").Find(&out).Error
	case DesignKindDatabase:
		out := []model.DatabaseDesign{}
		q := s.db.Model(&model.DatabaseDesign{})
		if repoID > 0 {
			q = q.Where("repo_id = ?", repoID)
		}
		return out, q.Order("id DESC").Find(&out).Error
	case DesignKindRedisKey:
		return s.ListRedisKeys(repoID)
	default:
		return nil, fmt.Errorf("store: unknown design kind %q", string(kind))
	}
}

// GetDesign 按 id 取单个设计，返回 *model.EnumDesign /
// *model.DatabaseDesign / *model.RedisKeyDesign；不存在返回 ErrNotFound。
func (s *Store) GetDesign(kind DesignKind, id int64) (any, error) {
	switch kind {
	case DesignKindEnum:
		var r model.EnumDesign
		if err := s.db.First(&r, id).Error; err != nil {
			return nil, err
		}
		return &r, nil
	case DesignKindDatabase:
		var r model.DatabaseDesign
		if err := s.db.First(&r, id).Error; err != nil {
			return nil, err
		}
		return &r, nil
	case DesignKindRedisKey:
		var r model.RedisKeyDesign
		if err := s.db.First(&r, id).Error; err != nil {
			return nil, err
		}
		return &r, nil
	default:
		return nil, fmt.Errorf("store: unknown design kind %q", string(kind))
	}
}

// CreateDesign 人工新建设计：Status/Source 为空时默认 confirmed/manual
//（与 redis_keys 存量回填语义一致——人工录入即已确认）。
func (s *Store) CreateDesign(kind DesignKind, row any) error {
	switch kind {
	case DesignKindEnum:
		r, ok := row.(*model.EnumDesign)
		if !ok {
			return fmt.Errorf("store: %s requires *model.EnumDesign, got %T", kind, row)
		}
		if r.Status == "" {
			r.Status = designStatusConfirmed
		}
		if r.Source == "" {
			r.Source = designSourceManual
		}
		r.CreatedAt, r.UpdatedAt = Now(), Now()
		return s.db.Create(r).Error
	case DesignKindDatabase:
		r, ok := row.(*model.DatabaseDesign)
		if !ok {
			return fmt.Errorf("store: %s requires *model.DatabaseDesign, got %T", kind, row)
		}
		if r.Status == "" {
			r.Status = designStatusConfirmed
		}
		if r.Source == "" {
			r.Source = designSourceManual
		}
		r.CreatedAt, r.UpdatedAt = Now(), Now()
		return s.db.Create(r).Error
	case DesignKindRedisKey:
		r, ok := row.(*model.RedisKeyDesign)
		if !ok {
			return fmt.Errorf("store: %s requires *model.RedisKeyDesign, got %T", kind, row)
		}
		if r.Status == "" {
			r.Status = designStatusConfirmed
		}
		if r.Source == "" {
			r.Source = designSourceManual
		}
		r.CreatedAt = Now()
		return s.db.Create(r).Error
	default:
		return fmt.Errorf("store: unknown design kind %q", string(kind))
	}
}

// UpdateDesign 按 row.ID 更新内容字段（不动 status/source——状态流转走
// ConfirmDesign，source 记录创建来源）。RowsAffected==0 → ErrNotFound。
func (s *Store) UpdateDesign(kind DesignKind, row any) error {
	switch kind {
	case DesignKindEnum:
		r, ok := row.(*model.EnumDesign)
		if !ok {
			return fmt.Errorf("store: %s requires *model.EnumDesign, got %T", kind, row)
		}
		return s.updateDesignRow(kind, r.ID, map[string]any{
			"project_id": r.ProjectID, "name": r.Name, "description": r.Description,
			"values_json": r.ValuesJSON, "updated_at": Now(),
		})
	case DesignKindDatabase:
		r, ok := row.(*model.DatabaseDesign)
		if !ok {
			return fmt.Errorf("store: %s requires *model.DatabaseDesign, got %T", kind, row)
		}
		return s.updateDesignRow(kind, r.ID, map[string]any{
			"database_id": r.DatabaseID, "description": r.Description,
			"tables_json": r.TablesJSON, "updated_at": Now(),
		})
	case DesignKindRedisKey:
		r, ok := row.(*model.RedisKeyDesign)
		if !ok {
			return fmt.Errorf("store: %s requires *model.RedisKeyDesign, got %T", kind, row)
		}
		return s.updateDesignRow(kind, r.ID, map[string]any{
			"feature_id": r.FeatureID, "ttl": r.TTL, "value_struct": r.ValueStruct,
			"serialization": r.Serialization, "scenario": r.Scenario,
		})
	default:
		return fmt.Errorf("store: unknown design kind %q", string(kind))
	}
}

// updateDesignRow 统一按 id 落 Updates；目标行不存在 → ErrNotFound。
func (s *Store) updateDesignRow(kind DesignKind, id int64, updates map[string]any) error {
	table, err := kind.table()
	if err != nil {
		return err
	}
	res := s.db.Table(table).Where("id = ?", id).Updates(updates)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteDesign 按 id 删除该类设计。
func (s *Store) DeleteDesign(kind DesignKind, id int64) error {
	switch kind {
	case DesignKindEnum:
		return s.db.Delete(&model.EnumDesign{}, id).Error
	case DesignKindDatabase:
		return s.db.Delete(&model.DatabaseDesign{}, id).Error
	case DesignKindRedisKey:
		return s.db.Delete(&model.RedisKeyDesign{}, id).Error
	default:
		return fmt.Errorf("store: unknown design kind %q", string(kind))
	}
}

// ConfirmDesign 草稿 → confirmed（幂等；enum/database 同时落 updated_at，
// redis_keys 无该列仅落 status）。目标行不存在 → ErrNotFound。
func (s *Store) ConfirmDesign(kind DesignKind, id int64) error {
	table, err := kind.table()
	if err != nil {
		return err
	}
	q := fmt.Sprintf("UPDATE %s SET status = ?", table)
	args := []any{designStatusConfirmed}
	if kind != DesignKindRedisKey {
		q += ", updated_at = ?"
		args = append(args, Now())
	}
	q += " WHERE id = ?"
	args = append(args, id)
	res := s.db.Exec(q, args...)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}
