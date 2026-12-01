// rbac_v2_test.go: direct store-layer tests for RBAC v2 (spec 2026-11-11-rbac-menus-project-scope)
// — AllowedWithProject's relaxation-only semantics, IsSysAdmin, MemberProjectIDs,
// VisibleMenus' scope branches (global = purely global / project allows overlay), role normalization.
package store

import (
	"testing"

	_ "github.com/ncruces/go-sqlite3/driver"
	_ "github.com/ncruces/go-sqlite3/embed"
	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"sentia/internal/model"
)

func openRbacStore(t *testing.T) *Store {
	t.Helper()
	db, err := gorm.Open(gormlite.Open(t.TempDir()+"/rbac.db"), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.User{}, &model.Group{}, &model.UserGroup{}, &model.Session{},
		&model.Project{}, &model.ProjectMember{}, &model.RoleMatrixEntry{},
		&model.ProjectRoleMatrix{}, &model.MenuRegistry{}, &model.MenuVisibility{}, &model.Template{}, &Setting{}, &model.KBChange{}); err != nil {
		t.Fatal(err)
	}
	return &Store{db: db}
}

func rbacFixture(t *testing.T, s *Store) (admin, dev, arch, outsider *model.User, projID, otherID int64) {
	t.Helper()
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(s.Seed()) // Full matrix/overlay/menu seeds (the template seed has no side effects on the test DB)
	admin, _ = s.CreateUser("admin@x", "admin", "p", true, nil, model.CredentialStateNormal)
	dev, _ = s.CreateUser("dev@x", "dev", "p", false, []string{"development"}, model.CredentialStateNormal)
	arch, _ = s.CreateUser("arch@x", "arch", "p", false, []string{"architect"}, model.CredentialStateNormal)
	outsider, _ = s.CreateUser("out@x", "out", "p", false, []string{"testing"}, model.CredentialStateNormal)
	p := &model.Project{Name: "P1"}
	must(s.CreateProject(p))
	other := &model.Project{Name: "P2"}
	must(s.CreateProject(other))
	must(s.SetProjectMember(p.ID, dev.ID, "maintainer"))
	must(s.SetProjectMember(p.ID, arch.ID, "架构")) // Legacy free text → normalized
	return admin, dev, arch, outsider, p.ID, other.ID
}

func TestAllowedWithProjectWidenOnly(t *testing.T) {
	s := openRbacStore(t)
	admin, dev, arch, outsider, projID, otherID := rbacFixture(t, s)

	// admin passes everything
	if !s.AllowedWithProject(admin, "anything:write", 0) {
		t.Fatal("admin 应全通")
	}
	// dev's global entity:write=true (seed) → project-independent
	if !s.AllowedWithProject(dev, "entity:write", otherID) {
		t.Fatal("全局允许恒放行（DR2 只放宽）")
	}
	// dev's global org:write=false; maintainer overlay → allowed on own project, denied on others
	if !s.AllowedWithProject(dev, "org:write", projID) {
		t.Fatal("maintainer 叠加应放宽 org:write 到本项目")
	}
	if s.AllowedWithProject(dev, "org:write", otherID) {
		t.Fatal("非成员项目不得放行")
	}
	// Actions with neither global nor overlay permission: denied for anyone (except admin)
	if s.AllowedWithProject(dev, "llm:write", projID) {
		t.Fatal("叠加表无 llm:write，系统级动作不得经项目放宽")
	}
	// Non-member outsider: the overlay does not apply
	if s.AllowedWithProject(outsider, "org:write", projID) {
		t.Fatal("非成员不得借叠加")
	}
	// projectID=0: the overlay does not apply (no project context)
	if s.AllowedWithProject(arch, "org:write", 0) {
		t.Fatal("无项目上下文时叠加不生效")
	}
	_ = arch
}

func TestMemberProjectsAndSysAdmin(t *testing.T) {
	s := openRbacStore(t)
	admin, dev, arch, outsider, projID, _ := rbacFixture(t, s)
	if !s.IsSysAdmin(admin) {
		t.Fatal("admin 应为系统管理员")
	}
	if s.IsSysAdmin(dev) || s.IsSysAdmin(arch) || s.IsSysAdmin(outsider) {
		t.Fatal("demo 普通组均非系统管理员")
	}
	if got := s.MemberProjectIDs(dev.ID); len(got) != 1 || got[0] != projID {
		t.Fatalf("dev 成员项目不符: %v", got)
	}
	if got := s.MemberProjectIDs(outsider.ID); len(got) != 0 {
		t.Fatalf("outsider 无成员项目: %v", got)
	}
	// Free-text role normalization (the legacy Chinese architect role key → owner)
	if role := s.projectRoleOf(arch.ID, projID); role != "owner" {
		t.Fatalf("自由文本角色应归一为 owner: %q", role)
	}
}

func TestVisibleMenusScopeBranch(t *testing.T) {
	s := openRbacStore(t)
	if err := s.SeedMenuRegistryOnly(); err != nil {
		t.Fatal(err)
	}
	_, dev, arch, _, _, _ := rbacFixture(t, s)

	devMenus, err := s.VisibleMenus(dev)
	if err != nil {
		t.Fatal(err)
	}
	has := func(ms []model.MenuRegistry, key string) bool {
		for _, m := range ms {
			if m.Key == key {
				return true
			}
		}
		return false
	}
	// dev: global entity:write → project entity pages visible; system-level pages (LLM/plugins/organization/audit) hidden;
	// projects no longer visible — the maintainer org:write overlay stopped applying when projects/repos/databases
	// moved to the materials domain (sidebar IA spec §3: scope=global + material:write; dev denied per spec D4).
	if has(devMenus, "llm") || has(devMenus, "plugins") || has(devMenus, "org") || has(devMenus, "audit") {
		t.Fatalf("dev 不应见系统级设置页: %+v", devMenus)
	}
	// Read-only visibility ruling (2026-11-19): the materials rows dropped to feature:read — dev
	// now SEES all three read-only (page writes stay material:write-gated; D4's narrowing concern
	// moved from menu visibility to the write gates).
	for _, k := range []string{"projects", "repos", "databases"} {
		if !has(devMenus, k) {
			t.Fatalf("dev 应见物料菜单 %s（只读可见, 2026-11-19 裁决）: %+v", k, devMenus)
		}
	}
	// sidebar IA spec D2: dashboard disabled in the registry → invisible to everyone.
	// S6 (spec §4): pipelines joins it — the list page redirects to the tasks page (2026-11-20).
	if has(devMenus, "dashboard") || has(devMenus, "pipelines") {
		t.Fatalf("dashboard/pipelines 已下线（enabled=false, spec D2/§4）: %+v", devMenus)
	}
	for _, k := range []string{"sprints", "features", "system-requirements", "tasks", "test-cases", "releases", "chat", "workflows", "implementation", "apis", "probes", "knowledge-base"} {
		if !has(devMenus, k) {
			t.Fatalf("dev 应见 %s: %+v", k, devMenus)
		}
	}
	// Template management (2026-11-20 spec D2): the templates menu now rides
	// template:write — a plain development member no longer sees it (leads do).
	if has(devMenus, "templates") {
		t.Fatalf("dev 不应见 templates（template:write 收口, 2026-11-20）: %+v", devMenus)
	}
	// main.dev in-group ordering (2026-11-20 IA: system-requirements → tasks → implementation)
	devOrder := []string{"system-requirements", "tasks", "implementation"}
	last := -1
	for _, k := range devOrder {
		for _, m := range devMenus {
			if m.Key == k && m.Group == "main.dev" {
				if m.Sort <= last {
					t.Fatalf("main.dev 顺序不符: %s sort=%d (prev=%d)", k, m.Sort, last)
				}
				last = m.Sort
			}
		}
	}
	// arch: audit:read global ✓; llm/plugins hidden; repos visible read-only via feature:read
	// (2026-11-19 ruling — the old "owner overlay must not widen the global materials domain"
	// concern moved from menu visibility to the page-level material:write gates).
	archMenus, _ := s.VisibleMenus(arch)
	if !has(archMenus, "audit") || has(archMenus, "llm") || has(archMenus, "plugins") {
		t.Fatalf("arch 菜单不符（应见审计/不见大模型插件）: %+v", archMenus)
	}
	if !has(archMenus, "repos") {
		t.Fatalf("arch 应见 repos（只读可见, 2026-11-19 裁决）: %+v", archMenus)
	}
}

// TestMaterialWriteDomain: the materials domain action (sidebar IA spec §3/D4) —
// project_admin allowed, development denied (the D4 narrowing), admin allowed by bypass;
// the project_admin builtin group is seeded with the English display baseline.
func TestMaterialWriteDomain(t *testing.T) {
	s := openRbacStore(t)
	if err := s.Seed(); err != nil {
		t.Fatal(err)
	}
	padmin, err := s.CreateUser("padmin@x", "padmin", "p", false, []string{"project_admin"}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	dev, _ := s.CreateUser("dev2@x", "dev2", "p", false, []string{"development"}, model.CredentialStateNormal)
	admin, _ := s.CreateUser("root@x", "root", "p", true, nil, model.CredentialStateNormal)

	if !s.Allowed(padmin, "material:write") {
		t.Fatal("project_admin 应允许 material:write")
	}
	if s.Allowed(dev, "material:write") {
		t.Fatal("development 应拒绝 material:write（spec D4 有意收窄）")
	}
	if !s.Allowed(admin, "material:write") {
		t.Fatal("admin bypass 应允许 material:write")
	}
	// project_admin is a plain materials owner: it does not inherit the sysadmin-level actions
	if s.Allowed(padmin, "org:write") || s.Allowed(padmin, "matrix:write") {
		t.Fatal("project_admin 不应获得 org/matrix 系统级动作")
	}
	// builtin group seeded (English display baseline; zh name 项目管理 comes from the frontend dictionary, Task S4)
	var g model.Group
	if err := s.DB().Where("name = ?", "project_admin").First(&g).Error; err != nil {
		t.Fatalf("groups_ 缺 project_admin: %v", err)
	}
	if g.Display != "Project Admin" {
		t.Fatalf("project_admin display = %q, want %q", g.Display, "Project Admin")
	}
	// materials menus visible to project_admin, hidden from dev
	pMenus, _ := s.VisibleMenus(padmin)
	for _, k := range []string{"projects", "repos", "databases"} {
		found := false
		for _, m := range pMenus {
			if m.Key == k {
				found = true
			}
		}
		if !found {
			t.Fatalf("project_admin 应见物料菜单 %s: %+v", k, pMenus)
		}
	}
}

// TestKBWriteDomain: the kb:write action (kb-management spec 2026-11-13 §5) — the seven-row seed leaves it
// admin-only globally (development's former KB reach via entity:write=true is the intentional narrowing),
// while the owner/maintainer overlays widen it to their own projects; non-members and the no-project
// context (projectID=0) stay denied (AllowedWithProject then falls back to the global matrix alone).
func TestKBWriteDomain(t *testing.T) {
	s := openRbacStore(t)
	admin, dev, arch, outsider, projID, otherID := rbacFixture(t, s)

	// Seed rows (§5.1): admin=true, the other six roles=false.
	for role, want := range map[string]bool{
		"admin": true, "project_admin": false, "product": false, "development": false,
		"testing": false, "operations": false, "architect": false,
	} {
		var e model.RoleMatrixEntry
		if err := s.DB().Where("role = ? AND action = ?", role, "kb:write").First(&e).Error; err != nil {
			t.Fatalf("缺行 %s kb:write: %v", role, err)
		}
		if e.Allowed != want {
			t.Fatalf("%s kb:write 应为 %v（实际 %v）", role, want, e.Allowed)
		}
	}
	// Overlay rows (§5.2): owner/maintainer both carry kb:write=true.
	for _, role := range []string{"owner", "maintainer"} {
		var m model.ProjectRoleMatrix
		if err := s.DB().Where("project_role = ? AND action = ?", role, "kb:write").First(&m).Error; err != nil {
			t.Fatalf("overlay 缺行 %s kb:write: %v", role, err)
		}
		if !m.Allowed {
			t.Fatalf("overlay %s kb:write 应为 true", role)
		}
	}

	// Behavior: admin bypasses everything.
	if !s.AllowedWithProject(admin, "kb:write", 0) {
		t.Fatal("admin 应允许 kb:write")
	}
	// rbacFixture puts dev in P1 as maintainer and arch as owner — the overlay widens kb:write
	// to their own project only (dev keeps global kb:write=false, so projectID=0 stays denied).
	if !s.AllowedWithProject(dev, "kb:write", projID) {
		t.Fatal("maintainer 叠加应放宽 kb:write 到本项目")
	}
	if !s.AllowedWithProject(arch, "kb:write", projID) {
		t.Fatal("owner 叠加应放宽 kb:write 到本项目")
	}
	if s.AllowedWithProject(dev, "kb:write", otherID) {
		t.Fatal("非成员项目不得放行 kb:write")
	}
	if s.AllowedWithProject(dev, "kb:write", 0) {
		t.Fatal("无项目上下文时叠加不生效（全局 kb:write=false 应拒绝）")
	}
	// Non-member outsider cannot borrow the overlay.
	if s.AllowedWithProject(outsider, "kb:write", projID) {
		t.Fatal("非成员不得借叠加 kb:write")
	}
}

// TestSeedDevReadonlyByDefault: after Seed on a fresh DB, the development group is read-only on PRDs/test cases
// and KB writes (including the i18n English-key path: backfill must converge both the legacy Chinese keys and
// the new development keys; kb:write rides the same default-deny assertion, kb-management spec §5.1).
func TestSeedDevReadonlyByDefault(t *testing.T) {
	s := openRbacStore(t)
	if err := s.Seed(); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"prd:write", "testcase:write", "kb:write"} {
		var e model.RoleMatrixEntry
		if err := s.DB().Where("role = ? AND action = ?", "development", action).First(&e).Error; err != nil {
			t.Fatalf("缺行 %s: %v", action, err)
		}
		if e.Allowed {
			t.Fatalf("development %s 应为 false", action)
		}
	}
}
