// feature_repos_test.go: store-layer tests for the PRD↔repo one-hop association (spec §9.2) and the sprint
// microservice derivation aggregate (spec §9.1/§4.8). The hand-built DB rationale is the same as repo_groups_test.go:
// the vec0 virtual-table migration is unusable in the test binary, so store.Open is not used.
package store

import (
	"testing"

	_ "github.com/ncruces/go-sqlite3/driver" // Register the sqlite3 driver
	_ "github.com/ncruces/go-sqlite3/embed"  // Embed the SQLite WASM binary
	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"sentia/internal/model"
)

// openMaterialStore builds a temp DB: it covers the tables involved in the material-association v2 tests
// (ListRepos's computed-column subqueries depend on app_material_repo_files / databases_, so they are built as well).
func openMaterialStore(t *testing.T) *Store {
	t.Helper()
	db, err := gorm.Open(gormlite.Open(t.TempDir()+"/material.db"), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Project{}, &model.Sprint{}, &model.Feature{}, &model.User{},
		&model.Repo{}, &model.RepoFile{}, &model.RepoGroup{}, &model.Database{},
		&model.Requirement{}, &model.RequirementRepo{},
		&model.FeatureRepo{}, &model.SystemRequirement{},
		&model.Release{}, &model.TestCase{}, &model.AgentPipeline{},
		&model.Defect{}, &model.DefectEvent{},
		&model.PRDDocument{}); err != nil {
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
	// Insert a single row directly (not via ReplaceRequirements: it clears and rebuilds the whole feature, invalidating previously returned entry IDs)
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

// TestFeatureReposSetListReplace: full replace + dedup + clear + attachment idempotency (spec §9.2).
func TestFeatureReposSetListReplace(t *testing.T) {
	s := openMaterialStore(t)
	p := matProject(t, s, "proj")
	r1, r2, r3 := matRepo(t, s, p, "order-svc"), matRepo(t, s, p, "stock-svc"), matRepo(t, s, p, "pay-svc")
	f1 := matFeature(t, s, p, "下单优化", 0)

	// Contains duplicate IDs; should dedup + sort by repo_id
	if err := s.SetFeatureRepos(f1.ID, []int64{r3.ID, r1.ID, r1.ID}); err != nil {
		t.Fatal(err)
	}
	if got := s.ListFeatureRepos(f1.ID); !idsEqual(got, []int64{r1.ID, r3.ID}) {
		t.Fatalf("去重+排序不符: %v", got)
	}

	// Full replace: r1/r3 out, r2 in
	if err := s.SetFeatureRepos(f1.ID, []int64{r2.ID}); err != nil {
		t.Fatal(err)
	}
	if got := s.ListFeatureRepos(f1.ID); !idsEqual(got, []int64{r2.ID}) {
		t.Fatalf("替换后关联不符: %v", got)
	}

	// Attachment idempotency: resubmitting the same set changes nothing
	if err := s.SetFeatureRepos(f1.ID, []int64{r1.ID, r2.ID}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetFeatureRepos(f1.ID, []int64{r1.ID, r2.ID}); err != nil {
		t.Fatal(err)
	}
	if got := s.ListFeatureRepos(f1.ID); !idsEqual(got, []int64{r1.ID, r2.ID}) {
		t.Fatalf("幂等提交后关联不符: %v", got)
	}

	// Empty list = clearing the declaration
	if err := s.SetFeatureRepos(f1.ID, nil); err != nil {
		t.Fatal(err)
	}
	if got := s.ListFeatureRepos(f1.ID); len(got) != 0 {
		t.Fatalf("空列表应清空声明: %v", got)
	}
}

// TestSetRequirementReposMergesFeatureRepos spec §9.2: the B2 attachment write point automatically
// merges into app_flow_feature_repos, only adding, never removing (attachment shrink/clear does not delete declarations back); repeated attachments are idempotent.
func TestSetRequirementReposMergesFeatureRepos(t *testing.T) {
	s := openMaterialStore(t)
	p := matProject(t, s, "proj")
	r1, r2, r3 := matRepo(t, s, p, "order-svc"), matRepo(t, s, p, "stock-svc"), matRepo(t, s, p, "pay-svc")
	f1 := matFeature(t, s, p, "下单优化", 0)
	q1, q2 := matRequirement(t, s, f1, "下单"), matRequirement(t, s, f1, "支付")

	// B2 attaches q1 → r1/r2: the declaration is merged automatically
	matAttach(t, s, q1, r1.ID, r2.ID)
	if got := s.ListFeatureRepos(f1.ID); !idsEqual(got, []int64{r1.ID, r2.ID}) {
		t.Fatalf("B2 挂靠应并入 feature_repos: %v", got)
	}

	// B2 re-attach shrunk (r2 rejected): the declaration only grows, never shrinks
	matAttach(t, s, q1, r1.ID)
	if got := s.ListFeatureRepos(f1.ID); !idsEqual(got, []int64{r1.ID, r2.ID}) {
		t.Fatalf("声明只增不减，缩减挂靠不应回删: %v", got)
	}

	// Another entry attaches the new repo r3: merging continues
	matAttach(t, s, q2, r3.ID)
	if got := s.ListFeatureRepos(f1.ID); !idsEqual(got, []int64{r1.ID, r2.ID, r3.ID}) {
		t.Fatalf("新挂靠应继续并入: %v", got)
	}

	// Attachment cleared: the declaration is unchanged; re-attaching the same set creates no duplicate rows (idempotent)
	matAttach(t, s, q1)
	if got := s.ListFeatureRepos(f1.ID); !idsEqual(got, []int64{r1.ID, r2.ID, r3.ID}) {
		t.Fatalf("挂靠清空不应动声明: %v", got)
	}
	matAttach(t, s, q1, r1.ID, r2.ID)
	if got := s.ListFeatureRepos(f1.ID); !idsEqual(got, []int64{r1.ID, r2.ID, r3.ID}) {
		t.Fatalf("重复挂靠应幂等（无重复行）: %v", got)
	}
}

// TestDeleteFeatureAndRepoCascade deletion cascades: feature deleted → declarations/system requirements cleared;
// repo deleted → that repo's declaration rows and system requirements cleared, other repos' rows untouched.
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

	// Repo cascade: r1's associations and system requirements deleted, the r2 side preserved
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

// TestDeleteFeatureDefectCascade sidebar IA §14.5 orphan rule: deleting a feature removes its
// defects and their defect_events (events go through a defect-id subselect — they carry no
// feature_id), while the feature's test_cases REMAIN (ledger ruling: execution evidence outlives
// the feature) and another feature's defects/events stay untouched.
func TestDeleteFeatureDefectCascade(t *testing.T) {
	s := openMaterialStore(t)
	p := matProject(t, s, "proj")
	f1, f2 := matFeature(t, s, p, "F1", 0), matFeature(t, s, p, "F2", 0)

	d1 := &model.Defect{Title: "F1 defect", Severity: "major", FeatureID: f1.ID}
	if err := s.CreateDefect(d1); err != nil {
		t.Fatal(err)
	}
	d2 := &model.Defect{Title: "F2 defect", Severity: "minor", FeatureID: f2.ID}
	if err := s.CreateDefect(d2); err != nil {
		t.Fatal(err)
	}
	// Event rows are inserted directly (TransitionDefect would also write audits, a table
	// this fixture does not migrate).
	for _, d := range []*model.Defect{d1, d2} {
		if err := s.DB().Create(&model.DefectEvent{
			DefectID: d.ID, FromStatus: "open", ToStatus: "in_progress", Actor: "t", At: Now(),
		}).Error; err != nil {
			t.Fatal(err)
		}
	}
	tc := &model.TestCase{FeatureID: f1.ID, Title: "F1 case", CreatedAt: Now()}
	if err := s.DB().Create(tc).Error; err != nil {
		t.Fatal(err)
	}

	if err := s.DeleteFeature(f1.ID); err != nil {
		t.Fatal(err)
	}

	var n int64
	if err := s.DB().Model(&model.Defect{}).Where("feature_id = ?", f1.ID).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("删 feature 后缺陷应级联删除, got %d", n)
	}
	if err := s.DB().Model(&model.DefectEvent{}).Where("defect_id = ?", d1.ID).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("删 feature 后缺陷事件应随缺陷删除, got %d", n)
	}
	if err := s.DB().Model(&model.Feature{}).Where("id = ?", f1.ID).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("feature 本体应删除, got %d", n)
	}

	// Ledger ruling: the deleted feature's test cases REMAIN.
	if err := s.DB().Model(&model.TestCase{}).Where("id = ?", tc.ID).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("test_cases 不级联(台账裁决), got %d", n)
	}

	// Isolation: the other feature's defect + event survive.
	if err := s.DB().Model(&model.Defect{}).Where("id = ?", d2.ID).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("他 feature 的缺陷不应误删, got %d", n)
	}
	if err := s.DB().Model(&model.DefectEvent{}).Where("defect_id = ?", d2.ID).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("他 feature 的缺陷事件不应误删, got %d", n)
	}
}

// TestSprintServices derivation aggregate (spec §9.1/§4.8): via feature →
// (feature_repos declarations ∪ requirement_repos entry attachments) → deduped repos, without persisting a table.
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
	f3 := matFeature(t, s, p, "圈外", 0) // Not in this sprint

	// f1: PRD-level declaration r1; entry attachment r2
	if err := s.SetFeatureRepos(f1.ID, []int64{r1.ID}); err != nil {
		t.Fatal(err)
	}
	q1, q2, q3 := matRequirement(t, s, f1, "创建订单"), matRequirement(t, s, f2, "扣减库存"), matRequirement(t, s, f3, "圈外条目")
	matAttach(t, s, q1, r2.ID)
	matAttach(t, s, q2, r2.ID)
	matAttach(t, s, q3, r3.ID) // r3 is only reachable via an out-of-scope feature; it must not appear

	// Releases: f1 two orders, f2 one order, f3 five (not counted)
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
	// Ascending by repo id: r1 (declaration only), r2 (entry-derived only)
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

	// An empty sprint (no features) safely returns an empty slice
	empty, err := s.SprintServices(9999)
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("空 sprint 应返回非 nil 空切片: %v %v", empty, err)
	}
}
