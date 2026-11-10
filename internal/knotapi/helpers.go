// helpers.go：宿主侧对 Knot 表的读取/建组 helper（dashboard、图谱、workflow、demo 用）。
package knotapi

import (
	"fmt"

	knotmodels "github.com/ProjAnvil/knot/models"
	"gorm.io/gorm"
)

// APIItem 是调用方所需的轻量接口视图（不含参数树）。
type APIItem struct {
	ID        uint    `json:"id"`
	Name      string  `json:"name"`
	Method    string  `json:"method"`
	Endpoint  string  `json:"endpoint"`
	Type      string  `json:"type"`
	Note      *string `json:"note"`
	GroupID   uint    `json:"group_id"`
	GroupName string  `json:"group_name"`
}

// ListAPIs 列出 Knot 接口（带分组名）。groupName 非空时按分组过滤——
// 旧 A3 的 repo 维度映射为「分组名 = repo 名」。
// knot 表尚未创建（首启时图谱构建早于引擎建表）时视为无接口，返回空。
func ListAPIs(db *gorm.DB, groupName string) ([]APIItem, error) {
	if !db.Migrator().HasTable(knotmodels.API{}.TableName()) {
		return []APIItem{}, nil
	}
	q := db.Model(&knotmodels.API{}).Preload("Group")
	if groupName != "" {
		q = q.Joins(fmt.Sprintf("JOIN %s g ON g.id = %s.group_id",
			knotmodels.Group{}.TableName(), knotmodels.API{}.TableName())).
			Where("g.name = ?", groupName)
	}
	// JOIN 分组表后 order 列名歧义，排序字段显式限定主表。
	t := knotmodels.API{}.TableName()
	return scanAPIs(q.Order(t + ".group_id, " + t + ".`order`, " + t + ".id"))
}

// ListAPIsByGroupIDs 按分组 ID 集合列出接口（repo 维度经 repo_groups 关联表查询，
// ADR 0003）。ids 为空或 knot 表未建（首启窗口）时返回空。
func ListAPIsByGroupIDs(db *gorm.DB, groupIDs []uint) ([]APIItem, error) {
	if len(groupIDs) == 0 || !db.Migrator().HasTable(knotmodels.API{}.TableName()) {
		return []APIItem{}, nil
	}
	t := knotmodels.API{}.TableName()
	q := db.Model(&knotmodels.API{}).Preload("Group").
		Where(t+".group_id IN ?", groupIDs)
	return scanAPIs(q.Order(t + ".group_id, " + t + ".`order`, " + t + ".id"))
}

// CountGroupsByIDs 统计分组 ID 中真实存在的个数（PUT /repos/:id/groups 校验用）；
// knot 表未建时返回 0（空列表调用方自行放行）。
func CountGroupsByIDs(db *gorm.DB, groupIDs []uint) int64 {
	if len(groupIDs) == 0 || !db.Migrator().HasTable(knotmodels.Group{}.TableName()) {
		return 0
	}
	var n int64
	_ = db.Model(&knotmodels.Group{}).Where("id IN ?", groupIDs).Count(&n).Error
	return n
}

// SearchAPIs 按 name/endpoint/note 模糊搜索（对齐旧全局搜索行为，Limit 50）。
func SearchAPIs(db *gorm.DB, keyword string) ([]APIItem, error) {
	like := "%" + keyword + "%"
	q := db.Model(&knotmodels.API{}).Preload("Group").
		Where("name LIKE ? OR endpoint LIKE ? OR note LIKE ?", like, like, like).
		Order("name").Limit(50)
	return scanAPIs(q)
}

// CountAPIs 统计接口总数（dashboard api_count）。
func CountAPIs(db *gorm.DB) (int64, error) {
	var n int64
	err := db.Model(&knotmodels.API{}).Count(&n).Error
	return n, err
}

// GetOrCreateGroup 按唯一名取分组，不存在则建（Order 排在现有分组末尾）。
func GetOrCreateGroup(db *gorm.DB, name string) (knotmodels.Group, error) {
	// 用 Find 而非 First：分组大概率不存在，Find 对空结果不报错、不产生 not found 日志。
	var g knotmodels.Group
	if err := db.Where("name = ?", name).Limit(1).Find(&g).Error; err != nil {
		return g, err
	}
	if g.ID != 0 {
		return g, nil
	}
	var n int64
	if err := db.Model(&knotmodels.Group{}).Count(&n).Error; err != nil {
		return g, err
	}
	g = knotmodels.Group{Name: name, Order: int(n)}
	if err := db.Create(&g).Error; err != nil {
		// 唯一索引竞争兜底：并发建组时再查一次。
		var exist knotmodels.Group
		if err2 := db.Where("name = ?", name).Limit(1).Find(&exist).Error; err2 == nil && exist.ID != 0 {
			return exist, nil
		}
		return g, err
	}
	return g, nil
}

// scanAPIs 执行查询并转轻量视图。
func scanAPIs(q *gorm.DB) ([]APIItem, error) {
	var apis []knotmodels.API
	if err := q.Find(&apis).Error; err != nil {
		return nil, err
	}
	out := make([]APIItem, 0, len(apis))
	for _, a := range apis {
		item := APIItem{
			ID: a.ID, Name: a.Name, Method: a.Method, Endpoint: a.Endpoint,
			Type: a.Type, Note: a.Note, GroupID: a.GroupID,
		}
		if a.Group != nil {
			item.GroupName = a.Group.Name
		}
		out = append(out, item)
	}
	return out, nil
}
