// menu_seed_ia_test.go: sidebar IA spec (2026-11-12) §2/§3 seed convergence tests.
// (a) SeedMenuRegistryOnly is idempotent and lands the regrouped value domain
//
//	(main.* for the sidebar, settings.general|settings.ai.*|settings.feature.*|settings.system.*, dashboard disabled);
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

// iaMenuWant is the authoritative registry (2026-11-19 IA ruling): groups, in-group sorts,
// scopes and required actions. Labels stay the DB English baseline (zh names live in the frontend dictionary).
var iaMenuWant = map[string]wantMenuRow{
	// main.flagship: Q&A/workflow/board above every group, no category of their own.
	"chat":      {"main.flagship", "project", "chat:use", 1, true},
	"workflows": {"main.flagship", "project", "feature:read", 2, true},
	"kanban":    {"main.flagship", "project", "feature:read", 3, true},
	// main.product (product): release planning -> business requirements
	"sprints":  {"main.product", "project", "feature:read", 1, true},
	"features": {"main.product", "project", "feature:read", 2, true},
	// main.dev (development) (2026-11-20 concept unification): system requirements (spec docs) -> tasks (plan docs) -> implementation
	// (pipelines disabled rollback slot)
	"system-requirements": {"main.dev", "project", "feature:read", 1, true},
	"tasks":               {"main.dev", "project", "feature:read", 2, true},
	"implementation":      {"main.dev", "project", "feature:read", 4, true},
	"pipelines":           {"main.dev", "project", "feature:read", 5, false},
	// main.test (test): test cases -> defect management
	"test-cases": {"main.test", "project", "feature:read", 1, true},
	"defects":    {"main.test", "project", "feature:read", 2, true},
	// main.ops (operations): release records
	"releases":     {"main.ops", "project", "feature:read", 1, true},
	"execgov-runs":       {"main.flagship", "global", "execgov:read", 4, true},
	"watched-workflows": {"main.flagship", "global", "feature:read", 5, true},
	// main.meta (metadata): design block (design management) sorts 1-4, materials block (material management) sorts 5-8,
	// org block (org structure) sort 9: standalone /org page visible to exactly admin+project_admin
	// (material:write); writes stay page-gated on org:write (2026-11-21 org-menu ruling).
	"apis":             {"main.meta", "project", "feature:read", 1, true},
	"redis-keys":       {"main.meta", "project", "feature:read", 2, true},
	"database-designs": {"main.meta", "project", "feature:read", 3, true},
	"enum-designs":     {"main.meta", "project", "feature:read", 4, true},
	"projects":         {"main.meta", "global", "feature:read", 5, true},
	"repos":            {"main.meta", "global", "feature:read", 6, true},
	"databases":        {"main.meta", "global", "feature:read", 7, true},
	"knowledge-base":   {"main.meta", "project", "feature:read", 8, true},
	"org":              {"main.meta", "global", "material:write", 9, true},
	// settings.general: language preference + storage root, feature:read for everyone.
	"general": {"settings.general", "global", "feature:read", 1, true},
	// settings.ai: model settings → plugins.
	"llm":     {"settings.ai.model", "global", "llm:write", 1, true},
	"plugins": {"settings.ai.plugins", "global", "plugin:write", 2, true},
	// settings.feature: templates → knowledge base → document parsing → chat.
	"templates":        {"settings.feature.templates", "project", "template:write", 1, true},
	"kb-config":        {"settings.feature.knowledge", "global", "feature:read", 2, true},
	"document-parsing": {"settings.feature.document", "global", "llm:write", 3, true},
	"chat-settings":    {"settings.feature.chat", "global", "matrix:write", 4, true},
	// settings.system: environment probes → roles → audit → execution governance → self maintenance.
	"probes":            {"settings.system.environment", "project", "entity:write", 1, true},
	"permissions":       {"settings.system.access", "global", "matrix:write", 2, true},
	"audit":             {"settings.system.audit", "global", "audit:read", 3, true},
	"execgov":           {"settings.system.governance", "global", "matrix:write", 4, true},
	"index-maintenance": {"settings.system.maintenance", "global", "matrix:write", 5, true},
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

// TestSeedMenuRegistryIAIdempotent: fresh DB, seed twice; row count and every value stay stable (spec section 13 idempotency).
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
