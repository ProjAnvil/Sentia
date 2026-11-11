// feature_repos.go：PRD(feature) ↔ repo 一跳关联（物料关联规格 §9.2，ADR 0003 风格）。
// 与条目级 requirement_repos 并存：feature_repos 是 PRD 级显式声明，只增不减——
// B2 挂靠新 repo 时自动并入（见 SetRequirementRepos），移除需手动全量替换。
package store

import (
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"sentia/internal/model"
)

// SetFeatureRepos 全量替换 feature 的 PRD 级微服务声明（去重后事务内先删后插；
// 空列表 = 清空声明）。幂等：重复提交同一集合结果不变。
func (s *Store) SetFeatureRepos(featureID int64, repoIDs []int64) error {
	// 去重（复合主键下重复行会撞唯一约束）
	seen := make(map[int64]bool, len(repoIDs))
	uniq := make([]int64, 0, len(repoIDs))
	for _, id := range repoIDs {
		if !seen[id] {
			seen[id] = true
			uniq = append(uniq, id)
		}
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("feature_id = ?", featureID).Delete(&model.FeatureRepo{}).Error; err != nil {
			return err
		}
		if len(uniq) == 0 {
			return nil
		}
		rows := make([]model.FeatureRepo, len(uniq))
		for i, rid := range uniq {
			rows[i] = model.FeatureRepo{FeatureID: featureID, RepoID: rid}
		}
		return tx.Create(&rows).Error
	})
}

// ListFeatureRepos 取 feature 的 PRD 级声明 repo ID（按 repo_id 排序，结果稳定）。
// 查询失败（表缺失等首启窗口）安全返回空。
func (s *Store) ListFeatureRepos(featureID int64) []int64 {
	out := []int64{}
	_ = s.db.Model(&model.FeatureRepo{}).Where("feature_id = ?", featureID).
		Order("repo_id").Pluck("repo_id", &out).Error
	return out
}

// addFeatureRepos 在事务内只增并入 PRD 级声明（冲突忽略，幂等）：
// B2 挂靠 requirement_repos 的写入点同步调用（规格 §9.2），绝不删除已有声明。
func addFeatureRepos(tx *gorm.DB, featureID int64, repoIDs []int64) error {
	rows := make([]model.FeatureRepo, 0, len(repoIDs))
	seen := make(map[int64]bool, len(repoIDs))
	for _, rid := range repoIDs {
		if rid == 0 || seen[rid] {
			continue
		}
		seen[rid] = true
		rows = append(rows, model.FeatureRepo{FeatureID: featureID, RepoID: rid})
	}
	if len(rows) == 0 {
		return nil
	}
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&rows).Error
}

// CountReposByIDs 统计 repo ID 集真实存在的行数（挂靠/声明写入前的存在性校验）。
func (s *Store) CountReposByIDs(ids []int64) int64 {
	if len(ids) == 0 {
		return 0
	}
	var n int64
	_ = s.db.Model(&model.Repo{}).Where("id IN ?", ids).Count(&n).Error
	return n
}
