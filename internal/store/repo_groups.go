// repo_groups.go：repo ↔ Knot 分组关联（ADR 0003，Sentia 自维护）。
// 关联按 ID 存储，repo 改名不断链；Knot 数据不因关联变更被删改。
package store

import (
	"gorm.io/gorm"
	"sentia/internal/model"
)

// SetRepoGroups 全量替换 repo 的分组关联（去重后事务内先删后插；空列表 = 清空关联）。
func (s *Store) SetRepoGroups(repoID int64, groupIDs []uint) error {
	// 去重（复合主键下重复行会撞唯一约束）
	seen := make(map[uint]bool, len(groupIDs))
	uniq := make([]uint, 0, len(groupIDs))
	for _, id := range groupIDs {
		if !seen[id] {
			seen[id] = true
			uniq = append(uniq, id)
		}
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("repo_id = ?", repoID).Delete(&model.RepoGroup{}).Error; err != nil {
			return err
		}
		if len(uniq) == 0 {
			return nil
		}
		rows := make([]model.RepoGroup, len(uniq))
		for i, gid := range uniq {
			rows[i] = model.RepoGroup{RepoID: repoID, GroupID: gid}
		}
		return tx.Create(&rows).Error
	})
}

// ListRepoGroups 取 repo 关联的 Knot 分组 ID（按 group_id 排序，结果稳定）。
// knot_groups 已建时过滤 Knot 已删分组的死链（终审 I-1），避免全量 PUT 回写死 ID 触发 400。
func (s *Store) ListRepoGroups(repoID int64) []uint {
	out := []uint{}
	q := s.db.Model(&model.RepoGroup{}).Where("repo_id = ?", repoID)
	if s.db.Migrator().HasTable("knot_groups") {
		q = q.Where("group_id IN (SELECT id FROM knot_groups)")
	}
	// 查询失败（表缺失等首启窗口）安全返回空
	_ = q.Order("group_id").Pluck("group_id", &out).Error
	return out
}

// GroupRepos 取关联到某 Knot 分组的 repo ID 列表。
func (s *Store) GroupRepos(groupID uint) []int64 {
	out := []int64{}
	_ = s.db.Model(&model.RepoGroup{}).Where("group_id = ?", groupID).
		Order("repo_id").Pluck("repo_id", &out).Error
	return out
}

// ListRepoGroupLinks 取全量挂靠映射（按 repo_id, group_id 排序，结果稳定），
// 供设置页反查 groupId→repos；空表返回非 nil 空切片（JSON 序列化为 [] 而非 null）。
// knot_groups 已建时过滤 Knot 已删分组的死链（终审 I-1），与 ListRepoGroups 对称。
func (s *Store) ListRepoGroupLinks() []model.RepoGroup {
	links := []model.RepoGroup{}
	q := s.db.Order("repo_id, group_id")
	if s.db.Migrator().HasTable("knot_groups") {
		q = q.Where("group_id IN (SELECT id FROM knot_groups)")
	}
	// 查询失败（表缺失等首启窗口）安全返回空
	_ = q.Find(&links).Error
	return links
}

// CountAPIsByRepo 经关联表 join knot_apis 统计 repo 的接口数。
// knot 表可能未建（首启窗口），查询失败/表缺时安全返回 0。
func (s *Store) CountAPIsByRepo(repoID int64) int64 {
	// 表前缀 knot_ 见 internal/knotapi（ListRepos 同一约定）
	if !s.db.Migrator().HasTable("knot_apis") {
		return 0
	}
	var n int64
	if err := s.db.Table("knot_apis ka").
		Joins("JOIN repo_groups rg ON rg.group_id = ka.group_id").
		Where("rg.repo_id = ?", repoID).
		Count(&n).Error; err != nil {
		return 0
	}
	return n
}
