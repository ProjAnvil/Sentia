// repo_groups_test.go：repo ↔ Knot 分组关联（ADR 0003）的 store 层测试。
package store

import (
	"testing"

	knotmodels "github.com/ProjAnvil/knot/models"
	_ "github.com/ncruces/go-sqlite3/driver" // 注册 sqlite3 驱动
	_ "github.com/ncruces/go-sqlite3/embed"  // 内嵌 SQLite WASM 二进制
	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"sentia/internal/knotapi"
	"sentia/internal/model"
)

// openRepoGroupStore 建临时库：Sentia 表 AutoMigrate + knot_ 表由 knotapi.New 创建。
func openRepoGroupStore(t *testing.T) *Store {
	t.Helper()
	db, err := gorm.Open(gormlite.Open(t.TempDir()+"/rg.db"), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Project{}, &model.Repo{}, &model.RepoFile{},
		&model.Database{}, &model.RepoGroup{}, &model.FeatureRepo{}, &model.SystemRequirement{}); err != nil {
		t.Fatal(err)
	}
	if _, err := knotapi.New(db); err != nil {
		t.Fatal(err)
	}
	return &Store{db: db}
}

func mustGroup(t *testing.T, db *gorm.DB, name string) uint {
	t.Helper()
	g, err := knotapi.GetOrCreateGroup(db, name)
	if err != nil {
		t.Fatal(err)
	}
	return g.ID
}

func mustAPI(t *testing.T, db *gorm.DB, groupID uint, name string) {
	t.Helper()
	if err := db.Create(&knotmodels.API{GroupID: groupID, Name: name,
		Endpoint: "/" + name, Method: "GET", Type: "HTTP"}).Error; err != nil {
		t.Fatal(err)
	}
}

func TestRepoGroupSetListReplace(t *testing.T) {
	s := openRepoGroupStore(t)
	db := s.db
	g1, g2, g3 := mustGroup(t, db, "payment"), mustGroup(t, db, "core"), mustGroup(t, db, "risk")
	r1 := &model.Repo{ProjectID: 1, Name: "repo-1"}
	if err := s.CreateRepo(r1, ""); err != nil {
		t.Fatal(err)
	}

	if err := s.SetRepoGroups(r1.ID, []uint{g3, g1, g1}); err != nil { // 含重复 ID，应去重
		t.Fatal(err)
	}
	if got := s.ListRepoGroups(r1.ID); len(got) != 2 || got[0] != g1 || got[1] != g3 {
		t.Fatalf("去重+排序不符: %v", got)
	}
	if got := s.GroupRepos(g1); len(got) != 1 || got[0] != r1.ID {
		t.Fatalf("GroupRepos(g1) 不符: %v", got)
	}

	// 全量替换：g1/g3 出，g2 进
	if err := s.SetRepoGroups(r1.ID, []uint{g2}); err != nil {
		t.Fatal(err)
	}
	if got := s.ListRepoGroups(r1.ID); len(got) != 1 || got[0] != g2 {
		t.Fatalf("替换后关联不符: %v", got)
	}
	if got := s.GroupRepos(g1); len(got) != 0 {
		t.Fatalf("旧关联应被删除: %v", got)
	}

	// 空列表 = 清空
	if err := s.SetRepoGroups(r1.ID, nil); err != nil {
		t.Fatal(err)
	}
	if got := s.ListRepoGroups(r1.ID); len(got) != 0 {
		t.Fatalf("空列表应清空关联: %v", got)
	}
}

func TestCountAPIsByRepo(t *testing.T) {
	s := openRepoGroupStore(t)
	db := s.db
	g1, g2 := mustGroup(t, db, "payment"), mustGroup(t, db, "core")
	mustAPI(t, db, g1, "支付回调")
	mustAPI(t, db, g1, "创建支付单")
	mustAPI(t, db, g2, "查询余额")
	r1 := &model.Repo{ProjectID: 1, Name: "repo-1"}
	r2 := &model.Repo{ProjectID: 1, Name: "repo-2"}
	if err := s.CreateRepo(r1, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateRepo(r2, ""); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name   string
		repoID int64
		groups []uint
		want   int64
	}{
		{"关联两个分组", r1.ID, []uint{g1, g2}, 3},
		{"关联单分组", r1.ID, []uint{g1}, 2},
		{"无关联", r2.ID, nil, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := s.SetRepoGroups(tt.repoID, tt.groups); err != nil {
				t.Fatal(err)
			}
			if got := s.CountAPIsByRepo(tt.repoID); got != tt.want {
				t.Fatalf("CountAPIsByRepo(%d) = %d, want %d", tt.repoID, got, tt.want)
			}
		})
	}
}

// knot 表未建（首启窗口）时 CountAPIsByRepo 安全返回 0，不 panic 不报错。
func TestCountAPIsByRepoWithoutKnotTables(t *testing.T) {
	db, err := gorm.Open(gormlite.Open(t.TempDir()+"/noknot.db"), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Repo{}, &model.RepoGroup{}); err != nil {
		t.Fatal(err)
	}
	s := &Store{db: db}
	if got := s.CountAPIsByRepo(1); got != 0 {
		t.Fatalf("knot 表缺失时应返回 0，got %d", got)
	}
}

// 删除 repo 级联解除关联；Knot 侧分组/接口不动。
func TestDeleteRepoCascadesRepoGroups(t *testing.T) {
	s := openRepoGroupStore(t)
	db := s.db
	g1 := mustGroup(t, db, "payment")
	mustAPI(t, db, g1, "支付回调")
	r1 := &model.Repo{ProjectID: 1, Name: "repo-1"}
	if err := s.CreateRepo(r1, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRepoGroups(r1.ID, []uint{g1}); err != nil {
		t.Fatal(err)
	}

	if err := s.DeleteRepo(r1.ID); err != nil {
		t.Fatal(err)
	}
	if got := s.ListRepoGroups(r1.ID); len(got) != 0 {
		t.Fatalf("删 repo 后关联应清空: %v", got)
	}
	if got := s.GroupRepos(g1); len(got) != 0 {
		t.Fatalf("分组侧不应残留 repo: %v", got)
	}
	var apiN, grpN int64
	db.Table("knot_apis").Count(&apiN)
	db.Table("knot_groups").Count(&grpN)
	if apiN != 1 || grpN != 1 {
		t.Fatalf("Knot 数据不应被删: apis=%d groups=%d", apiN, grpN)
	}
}

// ListRepoGroupLinks 全量挂靠映射：设置页反查 groupId→repos 依赖此接口。
func TestListRepoGroupLinks(t *testing.T) {
	s := openRepoGroupStore(t)

	// 空库返回长度 0 的非 nil 切片（JSON 序列化为 [] 而非 null）
	if got := s.ListRepoGroupLinks(); got == nil || len(got) != 0 {
		t.Fatalf("空库应返回非 nil 空切片: %v", got)
	}

	db := s.db
	g1, g2 := mustGroup(t, db, "payment"), mustGroup(t, db, "core")
	r1 := &model.Repo{ProjectID: 1, Name: "repo-1"}
	r2 := &model.Repo{ProjectID: 1, Name: "repo-2"}
	if err := s.CreateRepo(r1, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateRepo(r2, ""); err != nil {
		t.Fatal(err)
	}
	// 2 repo × 2 分组，共 3 条关联
	if err := s.SetRepoGroups(r1.ID, []uint{g2, g1}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRepoGroups(r2.ID, []uint{g1}); err != nil {
		t.Fatal(err)
	}

	got := s.ListRepoGroupLinks()
	if len(got) != 3 {
		t.Fatalf("应返回 3 条关联, got %d: %+v", len(got), got)
	}
	// 按 repo_id, group_id 排序，结果稳定
	want := []model.RepoGroup{
		{RepoID: r1.ID, GroupID: g1},
		{RepoID: r1.ID, GroupID: g2},
		{RepoID: r2.ID, GroupID: g1},
	}
	for i, w := range want {
		if got[i] != w {
			t.Fatalf("第 %d 条不符: got %+v, want %+v", i, got[i], w)
		}
	}
}

// 终审 I-1：Knot 删分组后 repo_groups 残留死链；读侧（ListRepoGroups /
// ListRepoGroupLinks）过滤死行，前端全量 PUT 不再携带死 group_id 触发 400。
func TestRepoGroupsFilterDeadLinks(t *testing.T) {
	s := openRepoGroupStore(t)
	db := s.db
	g1, g2 := mustGroup(t, db, "payment"), mustGroup(t, db, "core")
	r1 := &model.Repo{ProjectID: 1, Name: "repo-1"}
	if err := s.CreateRepo(r1, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRepoGroups(r1.ID, []uint{g1, g2}); err != nil {
		t.Fatal(err)
	}

	// Knot 侧删除 g1 分组（repo_groups 残留死行）
	if err := db.Exec("DELETE FROM knot_groups WHERE id = ?", g1).Error; err != nil {
		t.Fatal(err)
	}

	if got := s.ListRepoGroups(r1.ID); len(got) != 1 || got[0] != g2 {
		t.Fatalf("ListRepoGroups 应只返回存活分组: %v", got)
	}
	for _, l := range s.ListRepoGroupLinks() {
		if l.GroupID == g1 {
			t.Fatalf("ListRepoGroupLinks 不应含死行: %+v", l)
		}
	}

	// 全量替换自愈：死链 repo 做一次 PUT（读侧已过滤的 ID 集合回写）后死行消失
	if err := s.SetRepoGroups(r1.ID, s.ListRepoGroups(r1.ID)); err != nil {
		t.Fatal(err)
	}
	var dead int64
	db.Model(&model.RepoGroup{}).Where("group_id = ?", g1).Count(&dead)
	if dead != 0 {
		t.Fatalf("PUT 后死行应被清除, 残留 %d 行", dead)
	}
}

// knot_groups 表未建（首启窗口）时读侧不加死链过滤，避免首启查询报错。
func TestRepoGroupsWithoutKnotGroupsTable(t *testing.T) {
	db, err := gorm.Open(gormlite.Open(t.TempDir()+"/noknot-groups.db"), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Repo{}, &model.RepoGroup{}); err != nil {
		t.Fatal(err)
	}
	s := &Store{db: db}
	if err := db.Create(&model.RepoGroup{RepoID: 1, GroupID: 42}).Error; err != nil {
		t.Fatal(err)
	}
	if got := s.ListRepoGroups(1); len(got) != 1 || got[0] != 42 {
		t.Fatalf("knot_groups 缺失时 ListRepoGroups 不应过滤: %v", got)
	}
	if got := s.ListRepoGroupLinks(); len(got) != 1 || got[0].GroupID != 42 {
		t.Fatalf("knot_groups 缺失时 ListRepoGroupLinks 不应过滤: %+v", got)
	}
}

// ListRepos 的计算列回填（存量 bug 修复）：project_name / file_count / api_count / db_count
// 均带 gorm:"-"，直接 Scan 恒空/恒 0；现经行结构回填真实值，api_count 走关联表。
func TestListReposComputedColumns(t *testing.T) {
	s := openRepoGroupStore(t)
	db := s.db
	p := &model.Project{Name: "proj"}
	if err := s.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	g1 := mustGroup(t, db, "payment")
	mustAPI(t, db, g1, "支付回调")
	mustAPI(t, db, g1, "创建支付单")
	r1 := &model.Repo{ProjectID: p.ID, Name: "repo-1"}
	if err := s.CreateRepo(r1, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRepoGroups(r1.ID, []uint{g1}); err != nil {
		t.Fatal(err)
	}
	files := []model.RepoFile{{RepoID: r1.ID, Path: "a.go", Size: 1}, {RepoID: r1.ID, Path: "b.go", Size: 2}}
	if err := s.ReplaceRepoFiles(r1.ID, files); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateDatabase(&model.Database{RepoID: r1.ID, Name: "db1", DBType: "sqlite"}, ""); err != nil {
		t.Fatal(err)
	}
	// 未关联分组的 repo：api_count 应为 0 而非误计
	r2 := &model.Repo{ProjectID: p.ID, Name: "repo-2"}
	if err := s.CreateRepo(r2, ""); err != nil {
		t.Fatal(err)
	}

	list, err := s.ListRepos(0)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]model.Repo{}
	for _, r := range list {
		byName[r.Name] = r
	}
	got := byName["repo-1"]
	if got.ProjectName != "proj" {
		t.Fatalf("project_name 未回填: %q", got.ProjectName)
	}
	if got.FileCount != 2 || got.DBCount != 1 {
		t.Fatalf("file_count/db_count 未回填: %d/%d", got.FileCount, got.DBCount)
	}
	if got.APICount != 2 {
		t.Fatalf("api_count 经关联表应为 2, got %d", got.APICount)
	}
	if got := byName["repo-2"]; got.APICount != 0 {
		t.Fatalf("未关联 repo 的 api_count 应为 0, got %d", got.APICount)
	}
}
