// menu_seed_ia_test.go: sidebar IA spec (2026-11-12) §2/§3 seed convergence tests.
// (a) SeedMenuRegistryOnly is idempotent and lands the regrouped value domain
//
//	(main.flow|main.design|main.kb|main.materials|settings.general|settings.ai|settings.env, dashboard disabled);
//
// (b) an existing database holding legacy main/settings-shaped rows converges on restart.
package store

import (
	"testing"

	"sentia/internal/model"
)

// wantMenuRow is the expected post-seed shape of one registry row.
type wantMenuRow struct {
	Group   string
	Scope   string
	Action  string
	Sort    int
	Enabled bool
}

// iaMenuWant is the authoritative registry (sidebar IA spec §2, S6 state): groups, in-group sorts,
// scopes and required actions. Labels stay the DB English baseline (zh names live in the frontend dictionary).
var iaMenuWant = map[string]wantMenuRow{
	// main.flow 研发流程 (spec §2 order): sprints → features → system-requirements → test-cases → defects → releases → chat.
	// S6: system-requirements lands at sort 3; pipelines disables (its list page redirects, spec §4).
	// T9 (spec §11): defects land at sort 5; releases/pipelines/chat shift to 6/7/8.
	"sprints":             {"main.flow", "project", "feature:read", 1, true},
	"features":            {"main.flow", "project", "feature:read", 2, true},
	"system-requirements": {"main.flow", "project", "feature:read", 3, true},
	"test-cases":          {"main.flow", "project", "feature:read", 4, true},
	"defects":             {"main.flow", "project", "feature:read", 5, true},
	"releases":            {"main.flow", "project", "feature:read", 6, true},
	"pipelines":           {"main.flow", "project", "feature:read", 7, false},
	"chat":                {"main.flow", "project", "chat:use", 8, true},
	// Workflows page (2026-11-15): the global B1-B8 run list after chat — feature:read, no new permission code.
	"workflows": {"main.flow", "project", "feature:read", 9, true},
	"apis":                {"main.design", "project", "feature:read", 1, true},
	"redis-keys":          {"main.design", "project", "feature:read", 2, true},
	"database-designs":    {"main.design", "project", "feature:read", 3, true},
	"enum-designs":        {"main.design", "project", "feature:read", 4, true},
	// S7 (spec §2/§5): 知识库 standalone top-level item between 设计管理 and 物料管理 (own main.kb group)
	"knowledge-base": {"main.kb", "project", "feature:read", 1, true},
	// main.materials (spec §3/D4): global scope + material:write (admin + project_admin)
	"projects":  {"main.materials", "global", "material:write", 1, true},
	"repos":     {"main.materials", "global", "material:write", 2, true},
	"databases": {"main.materials", "global", "material:write", 3, true},
	// settings.general (settings general tab spec 2026-11-13 §3): language preference, feature:read for everyone
	"general": {"settings.general", "global", "feature:read", 1, true},
	// settings.ai: llm → plugins → templates
	"llm":       {"settings.ai", "global", "llm:write", 1, true},
	"plugins":   {"settings.ai", "global", "plugin:write", 2, true},
	"templates": {"settings.ai", "project", "entity:write", 3, true},
	// settings.env 组织与环境: probes → org → audit
	"probes": {"settings.env", "project", "entity:write", 1, true},
	"org":    {"settings.env", "global", "org:write", 2, true},
	"audit":  {"settings.env", "global", "audit:read", 3, true},
	// dashboard disabled (spec D2): home page stays, nav entry goes
	"dashboard": {"main", "project", "feature:read", 1, false},
}

// assertRegistryRows loads all rows keyed by key and checks them against iaMenuWant.
func assertRegistryRows(t *testing.T, s *Store) {
	t.Helper()
	rows := []model.MenuRegistry{}
	if err := s.DB().Order("`group`, sort").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != len(iaMenuWant) {
		t.Fatalf("registry row count = %d, want %d", len(rows), len(iaMenuWant))
	}
	for _, r := range rows {
		w, ok := iaMenuWant[r.Key]
		if !ok {
			t.Errorf("unexpected registry key %q", r.Key)
			continue
		}
		if r.Group != w.Group || r.Scope != w.Scope || r.RequiredAction != w.Action ||
			r.Sort != w.Sort || r.Enabled != w.Enabled {
			t.Errorf("menu %s = {group:%s scope:%s action:%s sort:%d enabled:%v}, want {group:%s scope:%s action:%s sort:%d enabled:%v}",
				r.Key, r.Group, r.Scope, r.RequiredAction, r.Sort, r.Enabled,
				w.Group, w.Scope, w.Action, w.Sort, w.Enabled)
		}
	}
}

// TestSeedMenuRegistryIAIdempotent: fresh DB, seed twice — row count and every value stable (spec §13 幂等).
func TestSeedMenuRegistryIAIdempotent(t *testing.T) {
	s := openSeedStore(t)
	for i := 0; i < 2; i++ {
		if err := s.SeedMenuRegistryOnly(); err != nil {
			t.Fatalf("SeedMenuRegistryOnly #%d: %v", i+1, err)
		}
		assertRegistryRows(t, s)
	}
}

// TestSeedMenuRegistryConvergesLegacyRows: an existing database holding pre-IA rows (legacy main/settings
// groups, dashboard enabled, projects under org:write/project scope, entity:write repos) converges to the
// new shape after one SeedMenuRegistryOnly run — the upsert must update existing rows, not just create missing ones.
func TestSeedMenuRegistryConvergesLegacyRows(t *testing.T) {
	s := openSeedStore(t)
	legacy := []model.MenuRegistry{
		// old seed shape (store.go before the sidebar IA regrouping), representative sample incl. every changed field
		{Key: "dashboard", Label: "Dashboard", Group: "main", Scope: "project", RequiredAction: "feature:read", Sort: 1, Enabled: true},
		{Key: "features", Label: "Features", Group: "main", Scope: "project", RequiredAction: "feature:read", Sort: 2, Enabled: true},
		{Key: "apis", Label: "APIs", Group: "main", Scope: "project", RequiredAction: "feature:read", Sort: 4, Enabled: true},
		{Key: "enum-designs", Label: "Enum Designs", Group: "main", Scope: "project", RequiredAction: "feature:read", Sort: 6, Enabled: true},
		{Key: "database-designs", Label: "Database Designs", Group: "main", Scope: "project", RequiredAction: "feature:read", Sort: 7, Enabled: true},
		{Key: "sprints", Label: "Sprints", Group: "main", Scope: "project", RequiredAction: "feature:read", Sort: 9, Enabled: true},
		{Key: "chat", Label: "Chat", Group: "main", Scope: "project", RequiredAction: "chat:use", Sort: 11, Enabled: true},
		{Key: "llm", Label: "Model Settings", Group: "settings", Scope: "global", RequiredAction: "llm:write", Sort: 1, Enabled: true},
		{Key: "repos", Label: "Services & Repos", Group: "settings", Scope: "project", RequiredAction: "entity:write", Sort: 2, Enabled: true},
		{Key: "databases", Label: "Databases", Group: "settings", Scope: "project", RequiredAction: "entity:write", Sort: 3, Enabled: true},
		{Key: "probes", Label: "Probes", Group: "settings", Scope: "project", RequiredAction: "entity:write", Sort: 4, Enabled: true},
		{Key: "templates", Label: "Templates", Group: "settings", Scope: "project", RequiredAction: "entity:write", Sort: 5, Enabled: true},
		{Key: "plugins", Label: "Plugins", Group: "settings", Scope: "global", RequiredAction: "plugin:write", Sort: 6, Enabled: true},
		{Key: "org", Label: "Organization & Roles", Group: "settings", Scope: "global", RequiredAction: "org:write", Sort: 7, Enabled: true},
		{Key: "projects", Label: "Projects", Group: "settings", Scope: "project", RequiredAction: "org:write", Sort: 8, Enabled: true},
		{Key: "audit", Label: "Audit Log", Group: "settings", Scope: "global", RequiredAction: "audit:read", Sort: 9, Enabled: true},
		// rows the old seed lacked must be created too
	}
	for i := range legacy {
		if err := s.DB().Create(&legacy[i]).Error; err != nil {
			t.Fatalf("legacy row %s: %v", legacy[i].Key, err)
		}
	}
	if err := s.SeedMenuRegistryOnly(); err != nil {
		t.Fatal(err)
	}
	assertRegistryRows(t, s)
	// A second run after convergence keeps everything stable.
	if err := s.SeedMenuRegistryOnly(); err != nil {
		t.Fatal(err)
	}
	assertRegistryRows(t, s)
}
