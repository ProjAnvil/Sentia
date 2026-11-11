// feature_repos_test.go：PRD↔repo 一跳关联（规格 §9.2）与 sprint 微服务推导聚合
// （规格 §9.1/§4.8）的 store 层测试。手工建库理由同 repo_groups_test.go：
// 测试二进制里 vec0 虚表迁移不可用，不走 store.Open。
package store

import (
	"testing"

	_ "github.com/ncruces/go-sqlite3/driver" // 注册 sqlite3 驱动
	_ "github.com/ncruces/go-sqlite3/embed"  // 内嵌 SQLite WASM 二进制
	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"sentia/internal/model"
)

// openMaterialStore 建临时库：覆盖物料关联 v2 测试涉及的表
// （ListRepos 的计算列子查询依赖 repo_files / databases_，一并建齐）。
func openMaterialStore(t *testing.T) *Store {
	t.Helper()
	db, err := gorm.Open(gormlite.Open(t.TempDir()+"/material.db"), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Project{}, &model.Sprint{}, &model.Feature{},
		&model.Repo{}, &model.RepoFile{}, &model.RepoGroup{}, &model.Database{},
		&model.Requirement{}, &model.RequirementRepo{},
		&model.FeatureRepo{}, &model.SystemRequirement{},
		&model.Release{}, &model.TestCase{}, &model.AgentPipeline{}); err != nil {
		t.Fatal(err)
	}
	return &Store{db: db}
}

func matProject(t *testing.T, s *Store, name string) *model.Project {
	t.Helper()
	p := &model.Project{Name: name}
	if err := s.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	return p
}

func matRepo(t *testing.T, s *Store, p *model.Project, name string) *model.Repo {
	t.Helper()
	r := &model.Repo{ProjectID: p.ID, Name: name}
	if err := s.CreateRepo(r, ""); err != nil {
		t.Fatal(err)
	}
	return r
}

func matFeature(t *testing.T, s *Store, p *model.Project, title string, sprintID int64) *model.Feature {
	t.Helper()
	f := &model.Feature{ProjectID: p.ID, Title: title, IterationID: sprintID}
	if err := s.CreateFeature(f); err != nil {
		t.Fatal(err)
	}
	return f
}

func matRequirement(t *testing.T, s *Store, f *model.Feature, title string) *model.Requirement {
	t.Helper()
	// 直接建单条（不走 ReplaceRequirements：它会整 feature 清重建，令先前返回的条目 ID 失效）
	q := &model.Requirement{FeatureID: f.ID, Title: title, Description: title + " 描述", CreatedAt: Now()}
	if err := s.DB().Create(q).Error; err != nil {
		t.Fatal(err)
	}
	return q
}

func matAttach(t *testing.T, s *Store, req *model.Requirement, repoIDs ...int64) {
	t.Helper()
	repos := make([]model.RequirementRepo, 0, len(repoIDs))
	for _, rid := range repoIDs {
		repos = append(repos, model.RequirementRepo{RepoID: rid, Reason: "test"})
	}
	if err := s.SetRequirementRepos(req.ID, repos); err != nil {
		t.Fatal(err)
	}
}

func idsEqual(got, want []int64) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

// TestFeatureReposSetListReplace 全量替换 + 去重 + 清空 + 挂靠幂等（规格 §9.2）。
func TestFeatureReposSetListReplace(t *testing.T) {
	s := openMaterialStore(t)
	p := matProject(t, s, "proj")
	r1, r2, r3 := matRepo(t, s, p, "order-svc"), matRepo(t, s, p, "stock-svc"), matRepo(t, s, p, "pay-svc")
	f1 := matFeature(t, s, p, "下单优化", 0)

	// 含重复 ID，应去重 + 按 repo_id 排序
	if err := s.SetFeatureRepos(f1.ID, []int64{r3.ID, r1.ID, r1.ID}); err != nil {
		t.Fatal(err)
	}
	if got := s.ListFeatureRepos(f1.ID); !idsEqual(got, []int64{r1.ID, r3.ID}) {
		t.Fatalf("去重+排序不符: %v", got)
	}

	// 全量替换：r1/r3 出，r2 进
	if err := s.SetFeatureRepos(f1.ID, []int64{r2.ID}); err != nil {
		t.Fatal(err)
	}
	if got := s.ListFeatureRepos(f1.ID); !idsEqual(got, []int64{r2.ID}) {
		t.Fatalf("替换后关联不符: %v", got)
	}

	// 挂靠幂等：重复提交同一集合结果不变
	if err := s.SetFeatureRepos(f1.ID, []int64{r1.ID, r2.ID}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetFeatureRepos(f1.ID, []int64{r1.ID, r2.ID}); err != nil {
		t.Fatal(err)
	}
	if got := s.ListFeatureRepos(f1.ID); !idsEqual(got, []int64{r1.ID, r2.ID}) {
		t.Fatalf("幂等提交后关联不符: %v", got)
	}

	// 空列表 = 清空声明
	if err := s.SetFeatureRepos(f1.ID, nil); err != nil {
		t.Fatal(err)
	}
	if got := s.ListFeatureRepos(f1.ID); len(got) != 0 {
		t.Fatalf("空列表应清空声明: %v", got)
	}
}

// TestSetRequirementReposMergesFeatureRepos 规格 §9.2：B2 挂靠写入点同步自动
// 并入 feature_repos，只增不减（挂靠缩减/清空不回删声明），重复挂靠幂等。
func TestSetRequirementReposMergesFeatureRepos(t *testing.T) {
	s := openMaterialStore(t)
	p := matProject(t, s, "proj")
	r1, r2, r3 := matRepo(t, s, p, "order-svc"), matRepo(t, s, p, "stock-svc"), matRepo(t, s, p, "pay-svc")
	f1 := matFeature(t, s, p, "下单优化", 0)
	q1, q2 := matRequirement(t, s, f1, "下单"), matRequirement(t, s, f1, "支付")

	// B2 挂靠 q1 → r1/r2：声明自动并入
	matAttach(t, s, q1, r1.ID, r2.ID)
	if got := s.ListFeatureRepos(f1.ID); !idsEqual(got, []int64{r1.ID, r2.ID}) {
		t.Fatalf("B2 挂靠应并入 feature_repos: %v", got)
	}

	// B2 重挂缩减（r2 被拒）：声明只增不减
	matAttach(t, s, q1, r1.ID)
	if got := s.ListFeatureRepos(f1.ID); !idsEqual(got, []int64{r1.ID, r2.ID}) {
		t.Fatalf("声明只增不减，缩减挂靠不应回删: %v", got)
	}

	// 另一条目挂新 repo r3：继续并入
	matAttach(t, s, q2, r3.ID)
	if got := s.ListFeatureRepos(f1.ID); !idsEqual(got, []int64{r1.ID, r2.ID, r3.ID}) {
		t.Fatalf("新挂靠应继续并入: %v", got)
	}

	// 挂靠清空：声明不变；再次挂回同集合无重复行（幂等）
	matAttach(t, s, q1)
	if got := s.ListFeatureRepos(f1.ID); !idsEqual(got, []int64{r1.ID, r2.ID, r3.ID}) {
		t.Fatalf("挂靠清空不应动声明: %v", got)
	}
	matAttach(t, s, q1, r1.ID, r2.ID)
	if got := s.ListFeatureRepos(f1.ID); !idsEqual(got, []int64{r1.ID, r2.ID, r3.ID}) {
		t.Fatalf("重复挂靠应幂等（无重复行）: %v", got)
	}
}

// TestDeleteFeatureAndRepoCascade 删除级联：feature 删 → 声明/系统需求清；
// repo 删 → 该 repo 的声明行与系统需求清，其他 repo 的行不动。
func TestDeleteFeatureAndRepoCascade(t *testing.T) {
	s := openMaterialStore(t)
	p := matProject(t, s, "proj")
	r1, r2 := matRepo(t, s, p, "order-svc"), matRepo(t, s, p, "stock-svc")
	f1, f2 := matFeature(t, s, p, "F1", 0), matFeature(t, s, p, "F2", 0)
	if err := s.SetFeatureRepos(f1.ID, []int64{r1.ID, r2.ID}); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateSystemRequirement(&model.SystemRequirement{FeatureID: f1.ID, RepoID: r1.ID, Title: "sr"}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteFeature(f1.ID); err != nil {
		t.Fatal(err)
	}
	if got := s.ListFeatureRepos(f1.ID); len(got) != 0 {
		t.Fatalf("删 feature 后声明应清空: %v", got)
	}
	list, err := s.ListSystemRequirements(f1.ID)
	if err != nil || len(list) != 0 {
		t.Fatalf("删 feature 后系统需求应清空: %v %v", list, err)
	}

	// repo 级联：r1 的关联与系统需求删，r2 侧保留
	if err := s.SetFeatureRepos(f2.ID, []int64{r1.ID, r2.ID}); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateSystemRequirement(&model.SystemRequirement{FeatureID: f2.ID, RepoID: r1.ID, Title: "sr-r1"}); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateSystemRequirement(&model.SystemRequirement{FeatureID: f2.ID, RepoID: r2.ID, Title: "sr-r2"}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteRepo(r1.ID); err != nil {
		t.Fatal(err)
	}
	if got := s.ListFeatureRepos(f2.ID); !idsEqual(got, []int64{r2.ID}) {
		t.Fatalf("删 repo 后声明应只留 r2: %v", got)
	}
	list, err = s.ListSystemRequirements(f2.ID)
	if err != nil || len(list) != 1 || list[0].RepoID != r2.ID {
		t.Fatalf("删 repo 后系统需求应只留 r2 侧: %+v %v", list, err)
	}
}

// TestSprintServices 推导聚合（规格 §9.1/§4.8）：经 feature →
// (feature_repos 声明 ∪ requirement_repos 条目挂靠) → repo 去重，不落表。
func TestSprintServices(t *testing.T) {
	s := openMaterialStore(t)
	p := matProject(t, s, "proj")
	sp := &model.Sprint{ProjectID: p.ID, Name: "S1"}
	if err := s.CreateSprint(sp); err != nil {
		t.Fatal(err)
	}
	r1, r2, r3 := matRepo(t, s, p, "order-svc"), matRepo(t, s, p, "stock-svc"), matRepo(t, s, p, "pay-svc")
	f1 := matFeature(t, s, p, "下单", sp.ID)
	f2 := matFeature(t, s, p, "支付", sp.ID)
	f3 := matFeature(t, s, p, "圈外", 0) // 不在本 sprint

	// f1：PRD 级声明 r1；条目挂靠 r2
	if err := s.SetFeatureRepos(f1.ID, []int64{r1.ID}); err != nil {
		t.Fatal(err)
	}
	q1, q2, q3 := matRequirement(t, s, f1, "创建订单"), matRequirement(t, s, f2, "扣减库存"), matRequirement(t, s, f3, "圈外条目")
	matAttach(t, s, q1, r2.ID)
	matAttach(t, s, q2, r2.ID)
	matAttach(t, s, q3, r3.ID) // r3 只经圈外 feature，不应出现

	// 发布：f1 两单、f2 一单、f3 五单（不计入）
	for _, x := range []struct {
		f *model.Feature
		n int
	}{{f1, 2}, {f2, 1}, {f3, 5}} {
		for i := 0; i < x.n; i++ {
			if err := s.CreateRelease(&model.Release{FeatureID: x.f.ID, Version: "v1"}); err != nil {
				t.Fatal(err)
			}
		}
	}

	got, err := s.SprintServices(sp.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("应聚合出 2 个微服务（r3 圈外不计）, got %d: %+v", len(got), got)
	}
	// 按 repo id 升序：r1（仅声明）、r2（仅条目推导）
	if got[0].RepoID != r1.ID || got[0].RepoName != "order-svc" ||
		got[0].FeatureCount != 1 || got[0].RequirementCount != 0 || got[0].ReleaseCount != 2 {
		t.Fatalf("r1 聚合不符: %+v", got[0])
	}
	if len(got[0].FeatureTitles) != 1 || got[0].FeatureTitles[0] != "下单" {
		t.Fatalf("r1 feature 标题不符: %v", got[0].FeatureTitles)
	}
	if got[1].RepoID != r2.ID || got[1].FeatureCount != 2 || got[1].RequirementCount != 2 || got[1].ReleaseCount != 3 {
		t.Fatalf("r2 聚合不符: %+v", got[1])
	}
	if len(got[1].FeatureTitles) != 2 || got[1].FeatureTitles[0] != "下单" || got[1].FeatureTitles[1] != "支付" {
		t.Fatalf("r2 feature 标题不符: %v", got[1].FeatureTitles)
	}

	// 空 sprint（无 feature）安全返回空切片
	empty, err := s.SprintServices(9999)
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("空 sprint 应返回非 nil 空切片: %v %v", empty, err)
	}
}
