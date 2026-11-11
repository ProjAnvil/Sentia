// migrate.go：旧自研 A3 表（apis）→ Knot 表的一次性数据迁移；demo seed 复用同一映射。
package knotapi

import (
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"strings"

	knotmodels "github.com/ProjAnvil/knot/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"sentia/internal/model"
)

// LegacyAPIInput 是旧 A3 接口字段的写入形态（迁移与 demo seed 共用一条映射）。
type LegacyAPIInput struct {
	GroupName      string // Knot 分组名（迁移时 = repo 名）
	Name           string
	Method         string
	Endpoint       string
	Type           string // http | rpc，统一转大写，其余兜底 HTTP
	GroupPath      string // 旧层级分组（如 "支付/回调"）：Knot 无层级，并入 Note 首行
	Doc            string // 旧 DocMarkdown → Note 正文
	RequestSchema  string // JSON Schema 文本 → request 参数树
	ResponseSchema string // JSON Schema 文本 → response 参数树
	Example        string // 并入 Note 尾部「示例:」段
	Order          int
}

// legacyAPI 旧表 apis 的行结构（模型已删除，迁移期只读）。
type legacyAPI struct {
	ID             int64 `gorm:"primaryKey"`
	RepoID         int64
	Name           string
	Type           string
	GroupPath      string
	Method         string
	Path           string
	DocMarkdown    string
	RequestSchema  string
	ResponseSchema string
	Example        string
}

func (legacyAPI) TableName() string { return "apis" }

// ImportLegacyAPI 按统一映射把一条旧接口写入 Knot 表：分组 get-or-create、
// schema 转参数树（root 名 "body"，Order 递增）、Note 拼分组行/文档/示例段。
func ImportLegacyAPI(db *gorm.DB, in LegacyAPIInput) (*knotmodels.API, error) {
	g, err := GetOrCreateGroup(db, in.GroupName)
	if err != nil {
		return nil, fmt.Errorf("get group %s: %w", in.GroupName, err)
	}
	typ := strings.ToUpper(strings.TrimSpace(in.Type))
	if typ != "RPC" {
		typ = "HTTP" // 旧数据默认 http；非法值兜底
	}
	a := &knotmodels.API{
		GroupID:  g.ID,
		Name:     in.Name,
		Endpoint: in.Endpoint,
		Method:   strings.ToUpper(strings.TrimSpace(in.Method)),
		Type:     typ,
		Order:    in.Order,
		Note:     buildNote(in.GroupPath, in.Doc, in.Example),
	}
	if err := db.Create(a).Error; err != nil {
		return nil, fmt.Errorf("write API %s: %w", in.Name, err)
	}
	if err := saveSchemaParams(db, a.ID, "request", in.RequestSchema); err != nil {
		return nil, fmt.Errorf("API %s request params: %w", in.Name, err)
	}
	if err := saveSchemaParams(db, a.ID, "response", in.ResponseSchema); err != nil {
		return nil, fmt.Errorf("API %s response params: %w", in.Name, err)
	}
	return a, nil
}

// MigrateLegacyAPIs 把旧表 apis 数据迁移到 Knot 表（启动时调用）。幂等：
//   - 旧表不存在或为空 → 跳过；
//   - knot_apis 已有数据 → 跳过（避免与 Knot 侧已有数据混写）；
//   - 失败整体回滚，下次启动重试；旧表保留不删（惰性遗留表，后续人工清理）。
func MigrateLegacyAPIs(db *gorm.DB) error {
	if !db.Migrator().HasTable("apis") {
		return nil
	}
	var legacyN int64
	if err := db.Table("apis").Count(&legacyN).Error; err != nil {
		return fmt.Errorf("count legacy APIs: %w", err)
	}
	if legacyN == 0 {
		return nil
	}
	var knotN int64
	if err := db.Table(knotmodels.API{}.TableName()).Count(&knotN).Error; err != nil {
		return fmt.Errorf("count Knot APIs: %w", err)
	}
	if knotN > 0 {
		log.Printf("knotapi: Knot 表已有 %d 条接口，跳过旧表 apis 迁移", knotN)
		return nil
	}
	// RepoID → repo 名（分组名）；repo 已删的用 "repo-<id>" 占位，数据不丢。
	names := map[int64]string{}
	if db.Migrator().HasTable("repos") {
		rows := []struct {
			ID   int64
			Name string
		}{}
		if err := db.Table("repos").Select("id, name").Scan(&rows).Error; err != nil {
			return fmt.Errorf("read repos: %w", err)
		}
		for _, r := range rows {
			names[r.ID] = r.Name
		}
	}
	var legacy []legacyAPI
	if err := db.Table("apis").Order("id").Find(&legacy).Error; err != nil {
		return fmt.Errorf("read legacy APIs: %w", err)
	}
	groups := map[string]bool{}
	orders := map[string]int{} // 分组内 Order 递增
	err := db.Transaction(func(tx *gorm.DB) error {
		for _, l := range legacy {
			gname := names[l.RepoID]
			if gname == "" {
				gname = fmt.Sprintf("repo-%d", l.RepoID)
			}
			groups[gname] = true
			in := LegacyAPIInput{
				GroupName:      gname,
				Name:           l.Name,
				Method:         l.Method,
				Endpoint:       l.Path,
				Type:           l.Type,
				GroupPath:      l.GroupPath,
				Doc:            l.DocMarkdown,
				RequestSchema:  l.RequestSchema,
				ResponseSchema: l.ResponseSchema,
				Example:        l.Example,
				Order:          orders[gname],
			}
			orders[gname]++
			if _, err := ImportLegacyAPI(tx, in); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("migrate legacy APIs (%d total, rolled back): %w", len(legacy), err)
	}
	log.Printf("knotapi: 旧表 apis 迁移完成：%d 条接口 / %d 个分组（旧表保留，后续人工清理）",
		len(legacy), len(groups))
	return nil
}

// BackfillRepoGroups 一次性回填 repo_groups 关联（ADR 0003：升级前靠「分组名 = repo 名」
// 弱关联的存量库，关联表初始为空）。对每个 repo 找同名 knot_group，存在则补关联行：
//   - 幂等：先查已有对，只插缺失行；主键 (repo_id, group_id) 冲突时再兜底忽略；
//   - 已有显式关联不受影响（只补不删）；
//   - knot 表未建（首启窗口）或无 repo 时跳过。
// server.New 在 MigrateLegacyAPIs 之后调用。
func BackfillRepoGroups(db *gorm.DB) error {
	if !db.Migrator().HasTable("repos") || !db.Migrator().HasTable(knotmodels.Group{}.TableName()) {
		return nil
	}
	var repos []struct {
		ID   int64
		Name string
	}
	if err := db.Table("repos").Select("id, name").Find(&repos).Error; err != nil {
		return fmt.Errorf("read repos: %w", err)
	}
	if len(repos) == 0 {
		return nil
	}
	var groups []knotmodels.Group
	if err := db.Find(&groups).Error; err != nil {
		return fmt.Errorf("read Knot groups: %w", err)
	}
	groupIDByName := map[string]uint{}
	for _, g := range groups {
		groupIDByName[g.Name] = g.ID
	}
	var existing []model.RepoGroup
	if err := db.Find(&existing).Error; err != nil {
		return fmt.Errorf("read existing associations: %w", err)
	}
	seen := map[string]bool{}
	for _, x := range existing {
		seen[fmt.Sprintf("%d:%d", x.RepoID, x.GroupID)] = true
	}
	links := make([]model.RepoGroup, 0, len(repos))
	for _, r := range repos {
		gid, ok := groupIDByName[r.Name]
		if !ok || seen[fmt.Sprintf("%d:%d", r.ID, gid)] {
			continue
		}
		links = append(links, model.RepoGroup{RepoID: r.ID, GroupID: gid})
	}
	if len(links) == 0 {
		return nil
	}
	// 幂等兜底：并发/异常重复时主键冲突忽略
	if err := db.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(links, 200).Error; err != nil {
		return fmt.Errorf("backfill repo-group associations: %w", err)
	}
	log.Printf("knotapi: repo_groups 回填完成：补 %d 条同名关联", len(links))
	return nil
}

// buildNote 拼 Note：分组行（旧层级分组）+ 文档正文 + 尾部「示例:」段；全空返回 nil。
func buildNote(groupPath, doc, example string) *string {
	var b strings.Builder
	if gp := strings.TrimSpace(groupPath); gp != "" {
		fmt.Fprintf(&b, "分组: %s\n", gp)
	}
	if d := strings.TrimSpace(doc); d != "" {
		b.WriteString(d)
		b.WriteString("\n")
	}
	if e := strings.TrimSpace(example); e != "" {
		b.WriteString("\n示例:\n")
		b.WriteString(e)
	}
	s := strings.TrimSpace(b.String())
	if s == "" {
		return nil
	}
	return &s
}

// saveSchemaParams 把 JSON Schema 文本转参数树写入 knot_parameters（含 ParentID 关联）。
func saveSchemaParams(db *gorm.DB, apiID uint, paramType, schema string) error {
	nodes := schemaToParamNodes(schema)
	if len(nodes) == 0 {
		return nil
	}
	var walk func(parentID *uint, nodes []knotmodels.ParamNode) error
	walk = func(parentID *uint, nodes []knotmodels.ParamNode) error {
		for _, n := range nodes {
			p := knotmodels.Parameter{
				APIID: apiID, ParentID: parentID, Name: n.Name, Type: n.Type,
				Description: n.Description, Required: n.Required,
				ParamType: paramType, Order: n.Order,
			}
			if err := db.Create(&p).Error; err != nil {
				return fmt.Errorf("write param %s: %w", n.Name, err)
			}
			if len(n.Children) > 0 {
				if err := walk(&p.ID, n.Children); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk(nil, nodes)
}

// schemaToParamNodes 把 JSON Schema 文本转为参数节点树：根节点名 "body"；
// 解析失败时整段原文存进根节点 description（不丢数据）；空 / "{}" 返回 nil。
func schemaToParamNodes(raw string) []knotmodels.ParamNode {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "{}" {
		return nil
	}
	var sch map[string]any
	if err := json.Unmarshal([]byte(raw), &sch); err != nil {
		d := raw
		return []knotmodels.ParamNode{{Name: "body", Type: "object", Description: &d}}
	}
	return []knotmodels.ParamNode{schemaNode("body", 0, sch)}
}

// schemaNode 单个 schema 片段 → ParamNode；object 取 properties、array 取
// items.properties（或单个 item 元素节点）为子节点。
func schemaNode(name string, order int, sch map[string]any) knotmodels.ParamNode {
	n := knotmodels.ParamNode{
		Name: name, Type: schemaValueType(sch), Order: order,
		Children: []knotmodels.ParamNode{},
	}
	if desc, ok := sch["description"].(string); ok && strings.TrimSpace(desc) != "" {
		d := desc
		n.Description = &d
	}
	switch n.Type {
	case "object":
		n.Children = schemaProps(sch)
	case "array":
		if items, ok := sch["items"].(map[string]any); ok {
			if _, hasProps := items["properties"]; hasProps {
				n.Children = schemaProps(items) // 元素为对象：元素字段作子节点
			} else {
				n.Children = []knotmodels.ParamNode{schemaNode("item", 0, items)}
			}
		}
	}
	return n
}

// schemaProps 取 properties 子节点（required 标记来自同级 required 数组；
// map 无序，按名排序保证迁移结果稳定）。
func schemaProps(sch map[string]any) []knotmodels.ParamNode {
	props, ok := sch["properties"].(map[string]any)
	if !ok || len(props) == 0 {
		return []knotmodels.ParamNode{}
	}
	required := map[string]bool{}
	if req, ok := sch["required"].([]any); ok {
		for _, r := range req {
			if s, ok := r.(string); ok {
				required[s] = true
			}
		}
	}
	names := make([]string, 0, len(props))
	for name := range props {
		names = append(names, name)
	}
	sort.Strings(names)
	children := make([]knotmodels.ParamNode, 0, len(names))
	for i, name := range names {
		child, ok := props[name].(map[string]any)
		if !ok {
			continue
		}
		cn := schemaNode(name, i, child)
		cn.Required = required[name]
		children = append(children, cn)
	}
	return children
}

// schemaValueType JSON Schema type → Knot 参数类型；无 type 时按结构推断，未知兜底 string。
func schemaValueType(sch map[string]any) string {
	t, _ := sch["type"].(string)
	switch t {
	case "integer", "number":
		return "number"
	case "boolean":
		return "boolean"
	case "array":
		return "array"
	case "object":
		return "object"
	}
	if _, ok := sch["properties"]; ok {
		return "object"
	}
	if _, ok := sch["items"]; ok {
		return "array"
	}
	return "string"
}
