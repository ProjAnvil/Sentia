// helpers.go: host-side helpers to read/group Knot tables (used by the dashboard, graph, workflow, demo).
package knotapi

import (
	"fmt"

	knotmodels "github.com/ProjAnvil/knot/models"
	"gorm.io/gorm"
)

// APIItem is the lightweight API view callers need (no parameter tree).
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

// ListAPIs lists Knot APIs (with group names). A non-empty groupName filters by group —
// the old A3 repo dimension maps to "group name = repo name".
// When the knot tables are not yet created (first-startup graph build precedes engine table creation), treat as no APIs and return empty.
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
	// after JOINing the group table the order column is ambiguous; qualify the sort field with the main table explicitly.
	t := knotmodels.API{}.TableName()
	return scanAPIs(q.Order(t + ".group_id, " + t + ".`order`, " + t + ".id"))
}

// ListAPIsByGroupIDs lists APIs by a set of group IDs (the repo dimension queries via the repo_groups
// association table, ADR 0003). Empty ids or missing knot tables (first-startup window) return empty.
func ListAPIsByGroupIDs(db *gorm.DB, groupIDs []uint) ([]APIItem, error) {
	if len(groupIDs) == 0 || !db.Migrator().HasTable(knotmodels.API{}.TableName()) {
		return []APIItem{}, nil
	}
	t := knotmodels.API{}.TableName()
	q := db.Model(&knotmodels.API{}).Preload("Group").
		Where(t+".group_id IN ?", groupIDs)
	return scanAPIs(q.Order(t + ".group_id, " + t + ".`order`, " + t + ".id"))
}

// CountGroupsByIDs counts how many of the group IDs really exist (for PUT /repos/:id/groups validation);
// returns 0 when the knot tables are absent (the caller passes empty lists on its own).
func CountGroupsByIDs(db *gorm.DB, groupIDs []uint) int64 {
	if len(groupIDs) == 0 || !db.Migrator().HasTable(knotmodels.Group{}.TableName()) {
		return 0
	}
	var n int64
	_ = db.Model(&knotmodels.Group{}).Where("id IN ?", groupIDs).Count(&n).Error
	return n
}

// SearchAPIs fuzzy-searches name/endpoint/note (aligned with the old global search behavior, Limit 50).
func SearchAPIs(db *gorm.DB, keyword string) ([]APIItem, error) {
	like := "%" + keyword + "%"
	q := db.Model(&knotmodels.API{}).Preload("Group").
		Where("name LIKE ? OR endpoint LIKE ? OR note LIKE ?", like, like, like).
		Order("name").Limit(50)
	return scanAPIs(q)
}

// CountAPIs counts the total number of APIs (dashboard api_count).
func CountAPIs(db *gorm.DB) (int64, error) {
	var n int64
	err := db.Model(&knotmodels.API{}).Count(&n).Error
	return n, err
}

// GetOrCreateGroup fetches a group by unique name, creating it when absent (Order placed after the existing groups).
func GetOrCreateGroup(db *gorm.DB, name string) (knotmodels.Group, error) {
	// Find instead of First: the group most likely does not exist; Find returns no error on empty results and produces no not-found log.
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
		// unique-index race backstop: re-query once on a concurrent group create.
		var exist knotmodels.Group
		if err2 := db.Where("name = ?", name).Limit(1).Find(&exist).Error; err2 == nil && exist.ID != 0 {
			return exist, nil
		}
		return g, err
	}
	return g, nil
}

// scanAPIs runs the query and converts to the lightweight view.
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
