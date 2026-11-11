// rbac_v2_test.go：RBAC v2（规格 2026-11-11-rbac-menus-project-scope）store 层
// 直测——AllowedWithProject 只放宽语义、IsSysAdmin、MemberProjectIDs、
// VisibleMenus 的 scope 分支（global 纯全局 / project 允许叠加）、角色归一。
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
	must(s.Seed()) // 完整矩阵/叠加/菜单种子（模板种子在测试库无副作用）
	admin, _ = s.CreateUser("admin@x", "admin", "p", true, nil)
	dev, _ = s.CreateUser("dev@x", "dev", "p", false, []string{"development"})
	arch, _ = s.CreateUser("arch@x", "arch", "p", false, []string{"architect"})
	outsider, _ = s.CreateUser("out@x", "out", "p", false, []string{"testing"})
	p := &model.Project{Name: "P1"}
	must(s.CreateProject(p))
	other := &model.Project{Name: "P2"}
	must(s.CreateProject(other))
	must(s.SetProjectMember(p.ID, dev.ID, "maintainer"))
	must(s.SetProjectMember(p.ID, arch.ID, "架构")) // 存量自由文本 → 归一
	return admin, dev, arch, outsider, p.ID, other.ID
}

func TestAllowedWithProjectWidenOnly(t *testing.T) {
	s := openRbacStore(t)
	admin, dev, arch, outsider, projID, otherID := rbacFixture(t, s)

	// admin 全通
	if !s.AllowedWithProject(admin, "anything:write", 0) {
		t.Fatal("admin 应全通")
	}
	// dev 全局 entity:write=true（seed）→ 与项目无关
	if !s.AllowedWithProject(dev, "entity:write", otherID) {
		t.Fatal("全局允许恒放行（DR2 只放宽）")
	}
	// dev 全局 org:write=false；maintainer 叠加 → 本项目放行，他项目拒绝
	if !s.AllowedWithProject(dev, "org:write", projID) {
		t.Fatal("maintainer 叠加应放宽 org:write 到本项目")
	}
	if s.AllowedWithProject(dev, "org:write", otherID) {
		t.Fatal("非成员项目不得放行")
	}
	// 全局与叠加全无的 action：任何人（除 admin）拒绝
	if s.AllowedWithProject(dev, "llm:write", projID) {
		t.Fatal("叠加表无 llm:write，系统级动作不得经项目放宽")
	}
	// 非成员 outsider：叠加不生效
	if s.AllowedWithProject(outsider, "org:write", projID) {
		t.Fatal("非成员不得借叠加")
	}
	// projectID=0：叠加不生效（无项目上下文）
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
	// 自由文本角色归一（'架构' → owner）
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
	// dev：全局 entity:write → 项目实体页可见；系统级页（大模型/插件/组织/审计）隐藏；
	// projects(org:write) 经 maintainer 叠加可见
	if has(devMenus, "llm") || has(devMenus, "plugins") || has(devMenus, "org") || has(devMenus, "audit") {
		t.Fatalf("dev 不应见系统级设置页: %+v", devMenus)
	}
	for _, k := range []string{"dashboard", "features", "repos", "templates", "projects"} {
		if !has(devMenus, k) {
			t.Fatalf("dev 应见 %s: %+v", k, devMenus)
		}
	}
	// arch：audit:read 全局 ✓；llm/plugins 隐藏；repos 经 owner 叠加 ✓
	archMenus, _ := s.VisibleMenus(arch)
	if !has(archMenus, "audit") || has(archMenus, "llm") || has(archMenus, "plugins") {
		t.Fatalf("arch 菜单不符（应见审计/不见大模型插件）: %+v", archMenus)
	}
}

// TestSeedDevReadonlyByDefault 新库 seed 后开发组对 PRD/用例只读（含 i18n 英文键
// 路径：backfill 需同时收敛中文旧键与 development 新键）。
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
