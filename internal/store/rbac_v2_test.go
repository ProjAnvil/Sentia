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
		&model.ProjectRoleMatrix{}, &model.MenuRegistry{}, &model.Template{}, &Setting{}); err != nil {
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
	admin, _ = s.CreateUser("admin@x", "admin", "p", true, nil)
	dev, _ = s.CreateUser("dev@x", "dev", "p", false, []string{"development"})
	arch, _ = s.CreateUser("arch@x", "arch", "p", false, []string{"architect"})
	outsider, _ = s.CreateUser("out@x", "out", "p", false, []string{"testing"})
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
	// projects(org:write) visible via the maintainer overlay
	if has(devMenus, "llm") || has(devMenus, "plugins") || has(devMenus, "org") || has(devMenus, "audit") {
		t.Fatalf("dev 不应见系统级设置页: %+v", devMenus)
	}
	for _, k := range []string{"dashboard", "features", "repos", "templates", "projects"} {
		if !has(devMenus, k) {
			t.Fatalf("dev 应见 %s: %+v", k, devMenus)
		}
	}
	// arch: audit:read global ✓; llm/plugins hidden; repos via owner overlay ✓
	archMenus, _ := s.VisibleMenus(arch)
	if !has(archMenus, "audit") || has(archMenus, "llm") || has(archMenus, "plugins") {
		t.Fatalf("arch 菜单不符（应见审计/不见大模型插件）: %+v", archMenus)
	}
}

// TestSeedDevReadonlyByDefault: after Seed on a fresh DB, the development group is read-only on PRDs/test cases (including the
// i18n English-key path: backfill must converge both the legacy Chinese keys and the new development keys).
func TestSeedDevReadonlyByDefault(t *testing.T) {
	s := openRbacStore(t)
	if err := s.Seed(); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"prd:write", "testcase:write"} {
		var e model.RoleMatrixEntry
		if err := s.DB().Where("role = ? AND action = ?", "development", action).First(&e).Error; err != nil {
			t.Fatalf("缺行 %s: %v", action, err)
		}
		if e.Allowed {
			t.Fatalf("development %s 应为 false", action)
		}
	}
}
