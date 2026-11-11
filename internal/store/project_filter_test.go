// project_filter_test.go：project 切换器的后端过滤（规格 §4.1）——
// Repos/Releases/TestCases/Pipelines 四个列表 projectID>0 严格过滤，0/缺省 = 全部。
package store

import (
	"testing"

	"sentia/internal/model"
)

// TestListReposProjectFilter ListRepos 补 project_id 过滤参数；未关联项目
// （project_id=0）的 repo 在「全部」视图可见（LEFT JOIN，badge 补挂入口依赖），
// 选定具体项目时严格过滤不可见。
func TestListReposProjectFilter(t *testing.T) {
	s := openMaterialStore(t)
	p1, p2 := matProject(t, s, "p1"), matProject(t, s, "p2")
	matRepo(t, s, p1, "order-svc")
	matRepo(t, s, p2, "stock-svc")
	orphan := &model.Repo{Name: "orphan-svc"} // 未关联项目
	if err := s.CreateRepo(orphan, ""); err != nil {
		t.Fatal(err)
	}

	all, err := s.ListRepos(0)
	if err != nil || len(all) != 3 {
		t.Fatalf("projectID=0 应返回全部（含未关联）: %d %v", len(all), err)
	}
	var orphanSeen bool
	for _, r := range all {
		if r.ID == orphan.ID {
			orphanSeen = true
			if r.ProjectName != "" {
				t.Fatalf("未关联 repo 的 project_name 应为空: %q", r.ProjectName)
			}
		}
	}
	if !orphanSeen {
		t.Fatal("未关联项目的 repo 应在「全部」视图可见")
	}
	got, err := s.ListRepos(p1.ID)
	if err != nil || len(got) != 1 || got[0].Name != "order-svc" {
		t.Fatalf("按 p1 过滤不符: %+v %v", got, err)
	}
	for _, r := range got {
		if r.ID == orphan.ID {
			t.Fatal("未关联 repo 在选定项目视图应严格过滤不可见")
		}
	}
	if got, _ = s.ListRepos(9999); len(got) != 0 {
		t.Fatalf("不存在的项目应严格过滤为空: %d", len(got))
	}
}

// TestListReleasesProjectFilter 发布单经 feature join 按项目过滤。
func TestListReleasesProjectFilter(t *testing.T) {
	s := openMaterialStore(t)
	p1, p2 := matProject(t, s, "p1"), matProject(t, s, "p2")
	f1, f2 := matFeature(t, s, p1, "F1", 0), matFeature(t, s, p2, "F2", 0)
	if err := s.CreateRelease(&model.Release{FeatureID: f1.ID, Version: "v1"}); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateRelease(&model.Release{FeatureID: f2.ID, Version: "v1"}); err != nil {
		t.Fatal(err)
	}

	all, err := s.ListReleases(0, 0)
	if err != nil || len(all) != 2 {
		t.Fatalf("缺省应返回全部: %d %v", len(all), err)
	}
	got, err := s.ListReleases(0, p2.ID)
	if err != nil || len(got) != 1 || got[0].FeatureID != f2.ID {
		t.Fatalf("按 p2 过滤不符: %+v %v", got, err)
	}
	// feature_id 与 project_id 组合：交集语义
	if got, err = s.ListReleases(f1.ID, p2.ID); err != nil || len(got) != 0 {
		t.Fatalf("组合过滤应为空: %+v %v", got, err)
	}
}

// TestListTestCasesProjectFilter 用例经 feature join 按项目过滤。
func TestListTestCasesProjectFilter(t *testing.T) {
	s := openMaterialStore(t)
	p1, p2 := matProject(t, s, "p1"), matProject(t, s, "p2")
	f1, f2 := matFeature(t, s, p1, "F1", 0), matFeature(t, s, p2, "F2", 0)
	if err := s.CreateTestCase(&model.TestCase{FeatureID: f1.ID, Title: "tc1"}); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateTestCase(&model.TestCase{FeatureID: f2.ID, Title: "tc2"}); err != nil {
		t.Fatal(err)
	}

	all, err := s.ListTestCases(0, 0)
	if err != nil || len(all) != 2 {
		t.Fatalf("缺省应返回全部: %d %v", len(all), err)
	}
	got, err := s.ListTestCases(0, p1.ID)
	if err != nil || len(got) != 1 || got[0].Title != "tc1" {
		t.Fatalf("按 p1 过滤不符: %+v %v", got, err)
	}
	if got, err = s.ListTestCases(f2.ID, 0); err != nil || len(got) != 1 || got[0].Title != "tc2" {
		t.Fatalf("按 feature 过滤不符: %+v %v", got, err)
	}
}

// TestListPipelinesProjectFilter 流水线经 feature join 按项目过滤，与 limit 共存。
func TestListPipelinesProjectFilter(t *testing.T) {
	s := openMaterialStore(t)
	p1, p2 := matProject(t, s, "p1"), matProject(t, s, "p2")
	f1, f2 := matFeature(t, s, p1, "F1", 0), matFeature(t, s, p2, "F2", 0)
	for _, f := range []*model.Feature{f1, f2, f1} {
		if err := s.DB().Create(&model.AgentPipeline{FeatureID: f.ID, Status: "queued"}).Error; err != nil {
			t.Fatal(err)
		}
	}

	all, err := s.ListPipelines(0, 0)
	if err != nil || len(all) != 3 {
		t.Fatalf("缺省应返回全部: %d %v", len(all), err)
	}
	got, err := s.ListPipelines(0, p1.ID)
	if err != nil || len(got) != 2 {
		t.Fatalf("按 p1 过滤应 2 条: %d %v", len(got), err)
	}
	for _, pi := range got {
		if pi.FeatureID != f1.ID {
			t.Fatalf("过滤结果不应混入他项目流水线: %+v", pi)
		}
	}
	if got, err = s.ListPipelines(1, p1.ID); err != nil || len(got) != 1 {
		t.Fatalf("limit 与 project 过滤应共存: %d %v", len(got), err)
	}
}
