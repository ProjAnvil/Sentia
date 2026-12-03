// migrate.go: one-time data migration from the legacy homegrown A3 table (apis) to Knot tables; the demo seed reuses the same mapping.
package knotapi

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	knotmodels "github.com/ProjAnvil/knot/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"sentia/internal/logx"
	"sentia/internal/model"
)

// LegacyAPIInput is the write shape of the legacy A3 API fields (migration and demo seed share one mapping).
type LegacyAPIInput struct {
	GroupName      string // Knot group name (= repo name during migration)
	Name           string
	Method         string
	Endpoint       string
	Type           string // http | rpc, uniformly uppercased; anything else falls back to HTTP
	GroupPath      string // legacy hierarchical group (e.g. "payments/callbacks"): Knot has no hierarchy, folded into the first Note line
	Doc            string // legacy DocMarkdown -> Note body
	RequestSchema  string // JSON Schema text -> request parameter tree
	ResponseSchema string // JSON Schema text -> response parameter tree
	Example        string // folded into a trailing "Example:" section of the Note
	Order          int
}

// legacyAPI is the row struct of the old apis table (model deleted; read-only during migration).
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

// ImportLegacyAPI writes one legacy API into the Knot tables via the unified mapping: group get-or-create,
// schema-to-parameter-tree (root name "body", Order incrementing), Note assembling the group line/doc/example sections.
func ImportLegacyAPI(db *gorm.DB, in LegacyAPIInput) (*knotmodels.API, error) {
	g, err := GetOrCreateGroup(db, in.GroupName)
	if err != nil {
		return nil, fmt.Errorf("get group %s: %w", in.GroupName, err)
	}
	typ := strings.ToUpper(strings.TrimSpace(in.Type))
	if typ != "RPC" {
		typ = "HTTP" // legacy data defaults to http; invalid values fall back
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

// MigrateLegacyAPIs migrates the legacy apis table into Knot tables (called at startup). Idempotent:
//   - legacy table missing or empty -> skip;
//   - knot_apis already has data -> skip (avoid mixing with existing Knot-side data);
//   - failure rolls back wholesale and retries next startup; the legacy table is kept (dormant, for later manual cleanup).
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
		logx.Component(logx.ComponentMigration).Info(fmt.Sprintf("knotapi: Knot tables already hold %d APIs, skipping legacy apis-table migration", knotN))
		return nil
	}
	// RepoID -> repo name (group name); deleted repos get a "repo-<id>" placeholder so no data is lost.
	names := map[int64]string{}
	if db.Migrator().HasTable(model.TableAppMaterialRepos) {
		rows := []struct {
			ID   int64
			Name string
		}{}
		if err := db.Table("app_material_repos").Select("id, name").Scan(&rows).Error; err != nil {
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
	orders := map[string]int{} // per-group incrementing Order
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
	logx.Component(logx.ComponentMigration).Info(fmt.Sprintf("knotapi: legacy apis-table migration complete: %d APIs / %d groups (legacy table kept for later manual cleanup)",
		len(legacy), len(groups)))
	return nil
}

// BackfillRepoGroups: one-time backfill of repo_groups associations (ADR 0003: in databases from before the upgrade relying on the
// "group name = repo name" weak link, the association table starts empty). For each repo, find the same-named knot_group and add the association row:
//   - idempotent: query existing pairs first, insert only missing rows; a primary-key (repo_id, group_id) conflict is ignored as a backstop;
//   - existing explicit associations are untouched (add-only, never delete);
//   - skip when the knot tables are absent (first-startup window) or there are no repos.
//
// server.New calls it after MigrateLegacyAPIs.
func BackfillRepoGroups(db *gorm.DB) error {
	if !db.Migrator().HasTable(model.TableAppMaterialRepos) || !db.Migrator().HasTable(knotmodels.Group{}.TableName()) {
		return nil
	}
	var repos []struct {
		ID   int64
		Name string
	}
	if err := db.Table("app_material_repos").Select("id, name").Find(&repos).Error; err != nil {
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
	// idempotency backstop: ignore primary-key conflicts on concurrent/anomalous duplicates
	if err := db.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(links, 200).Error; err != nil {
		return fmt.Errorf("backfill repo-group associations: %w", err)
	}
	logx.Component(logx.ComponentMigration).Info(fmt.Sprintf("knotapi: repo_groups backfill complete: added %d same-name links", len(links)))
	return nil
}

// buildNote assembles the Note: group line (legacy hierarchical group) + doc body + trailing "Example:" section; all-empty returns nil.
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

// saveSchemaParams converts JSON Schema text into a parameter tree written to knot_parameters (with ParentID linkage).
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

// schemaToParamNodes converts JSON Schema text into a parameter-node tree: root node named "body";
// parse failure stores the whole raw text in the root node's description (no data loss); empty / "{}" returns nil.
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

// schemaNode: one schema fragment -> ParamNode; objects take properties, arrays take
// items.properties (or a single item-element node) as children.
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
				n.Children = schemaProps(items) // element is an object: element fields become child nodes
			} else {
				n.Children = []knotmodels.ParamNode{schemaNode("item", 0, items)}
			}
		}
	}
	return n
}

// schemaProps takes the properties child nodes (required flags come from the sibling required array;
// maps are unordered, sorted by name for stable migration results).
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

// schemaValueType: JSON Schema type -> Knot parameter type; infers by structure when type is absent; unknown falls back to string.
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
