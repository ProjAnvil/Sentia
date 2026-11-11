// system_requirements.go：系统需求实体（物料关联规格 §9.3）——业务需求(feature)
// 落到单个微服务(repo)上的需求单元。溯源可空的 PRD 条目；同一 (requirement, repo)
// 可多条。P0 只做实体 CRUD 与默认拆分；B4 按它分片生成 spec 是 P1（§9.4）。
package store

import (
	"fmt"

	"gorm.io/gorm"

	"sentia/internal/model"
)

func (s *Store) CreateSystemRequirement(sr *model.SystemRequirement) error {
	sr.CreatedAt = Now()
	sr.UpdatedAt = Now()
	return s.db.Create(sr).Error
}

// UpdateSystemRequirement 更新系统需求（改挂 repo / 溯源条目 / 标题 / 描述 / 排序）。
func (s *Store) UpdateSystemRequirement(sr *model.SystemRequirement) error {
	return s.db.Model(&model.SystemRequirement{}).Where("id = ?", sr.ID).
		Updates(map[string]any{
			"repo_id": sr.RepoID, "requirement_id": sr.RequirementID,
			"title": sr.Title, "description": sr.Description, "sort_order": sr.SortOrder,
			"updated_at": Now(),
		}).Error
}

func (s *Store) DeleteSystemRequirement(id int64) error {
	return s.db.Delete(&model.SystemRequirement{}, id).Error
}

// GetSystemRequirement 按 ID 取单条（不存在返回 ErrNotFound）。
func (s *Store) GetSystemRequirement(id int64) (*model.SystemRequirement, error) {
	var sr model.SystemRequirement
	if err := s.db.First(&sr, id).Error; err != nil {
		return nil, err
	}
	return &sr, nil
}

// ListSystemRequirements 按 feature 取系统需求，带 repo 名与条目标题投影
// （RequirementID=0 时条目标题为空）；按 sort_order, id 排序，结果稳定。
// 投影字段带 gorm:"-"，Scan 不映射（与 ListRepos 同坑），经行结构回填。
func (s *Store) ListSystemRequirements(featureID int64) ([]model.SystemRequirement, error) {
	type srRow struct {
		model.SystemRequirement
		RepoName         string `gorm:"column:repo_name"`
		RequirementTitle string `gorm:"column:requirement_title"`
	}
	rows := []srRow{}
	err := s.db.Table("system_requirements AS sr").
		Select("sr.*, r.name AS repo_name, q.title AS requirement_title").
		Joins("JOIN repos r ON r.id = sr.repo_id").
		Joins("LEFT JOIN requirements q ON q.id = sr.requirement_id").
		Where("sr.feature_id = ?", featureID).
		Order("sr.sort_order, sr.id").Scan(&rows).Error
	out := make([]model.SystemRequirement, len(rows))
	for i := range rows {
		rows[i].SystemRequirement.RepoName = rows[i].RepoName
		rows[i].SystemRequirement.RequirementTitle = rows[i].RequirementTitle
		out[i] = rows[i].SystemRequirement
	}
	return out, err
}

// GenerateDefaultSystemRequirements 一键默认拆分（规格 §9.3）：feature 的
// requirement_repos 逐行 1:1 展开成系统需求（标题 = 条目标题 @ repo 名，描述
// 继承条目）。幂等：已存在同 (requirement, repo) 展开不重复建；返回本次新建数。
func (s *Store) GenerateDefaultSystemRequirements(featureID int64, createdBy string) (int, error) {
	// feature 的 requirement × repo 组合（条目级挂靠为默认拆分输入）
	type comboRow struct {
		RequirementID    int64  `gorm:"column:requirement_id"`
		RepoID           int64  `gorm:"column:repo_id"`
		RequirementTitle string `gorm:"column:requirement_title"`
		Description      string `gorm:"column:description"`
		RepoName         string `gorm:"column:repo_name"`
	}
	combos := []comboRow{}
	err := s.db.Table("requirement_repos AS rr").
		Select("rr.requirement_id, rr.repo_id, q.title AS requirement_title, q.description, r.name AS repo_name").
		Joins("JOIN requirements q ON q.id = rr.requirement_id").
		Joins("JOIN repos r ON r.id = rr.repo_id").
		Where("q.feature_id = ?", featureID).
		Order("rr.requirement_id, rr.repo_id").Scan(&combos).Error
	if err != nil {
		return 0, err
	}
	if len(combos) == 0 {
		return 0, nil // 空挂靠 = 无可生成（规格 §9.8：引导回 B2，不静默补启发式）
	}
	// 已存在的 (requirement, repo) 展开组合（含人工拆分的行：同组合任一条即视为已展开）
	type existRow struct {
		RequirementID int64 `gorm:"column:requirement_id"`
		RepoID        int64 `gorm:"column:repo_id"`
	}
	exists := []existRow{}
	if err := s.db.Model(&model.SystemRequirement{}).
		Select("requirement_id, repo_id").
		Where("feature_id = ? AND requirement_id > 0", featureID).Scan(&exists).Error; err != nil {
		return 0, err
	}
	seen := make(map[[2]int64]bool, len(exists))
	for _, e := range exists {
		seen[[2]int64{e.RequirementID, e.RepoID}] = true
	}

	created := 0
	err = s.db.Transaction(func(tx *gorm.DB) error {
		for i, c := range combos {
			if seen[[2]int64{c.RequirementID, c.RepoID}] {
				continue
			}
			sr := &model.SystemRequirement{
				FeatureID:     featureID,
				RepoID:        c.RepoID,
				RequirementID: c.RequirementID,
				Title:         fmt.Sprintf("%s @ %s", c.RequirementTitle, c.RepoName),
				Description:   c.Description,
				SortOrder:     i,
				CreatedBy:     createdBy,
			}
			if err := tx.Create(sr).Error; err != nil {
				return err
			}
			created++
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return created, nil
}
