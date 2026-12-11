// project_filter_test.go: backend filtering for the project switcher (spec §4.1) —
// the four lists Repos/Releases/TestCases/Pipelines strictly filter on projectID>0; 0/default = all.
package store

import (
	"testing"

	"sentia/internal/model"
)

// TestListReposProjectFilter: ListRepos gains a project_id filter parameter; repos not attached to a project
// (project_id=0) are visible in the "all" view (LEFT JOIN, the badge attach entry depends on this),
// while selecting a specific project strictly filters them out.
func TestListReposProjectFilter(t *testing.T) {
	s := openMaterialStore(t)
	p1, p2 := matProject(t, s, "p1"), matProject(t, s, "p2")
	matRepo(t, s, p1, "order-svc")
	matRepo(t, s, p2, "stock-svc")
	orphan := &model.Repo{Name: "orphan-svc"} // Not attached to any project
	if err := s.CreateRepo(orphan, ""); err != nil {
		t.Fatal(err)
	}

	all, err := s.ListRepos(0)
	if err != nil || len(all) != 3 {
		t.Fatalf("projectID=0 should return all rows (including unlinked): %d %v", len(all), err)
	}
	var orphanSeen bool
	for _, r := range all {
		if r.ID == orphan.ID {
			orphanSeen = true
			if r.ProjectName != "" {
				t.Fatalf("project_name of an unlinked repo should be empty: %q", r.ProjectName)
			}
		}
	}
	if !orphanSeen {
		t.Fatal("a repo without a project should be visible in the All view")
	}
	got, err := s.ListRepos(p1.ID)
	if err != nil || len(got) != 1 || got[0].Name != "order-svc" {
		t.Fatalf("filter by p1 mismatch: %+v %v", got, err)
	}
	for _, r := range got {
		if r.ID == orphan.ID {
			t.Fatal("an unlinked repo should be strictly invisible in a selected project view")
		}
	}
	if got, _ = s.ListRepos(9999); len(got) != 0 {
		t.Fatalf("a missing project should be filtered strictly to empty: %d", len(got))
	}
}

// TestListReleasesProjectFilter: releases filter by project via the feature join.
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
		t.Fatalf("by default should return everything: %d %v", len(all), err)
	}
	got, err := s.ListReleases(0, p2.ID)
	if err != nil || len(got) != 1 || got[0].FeatureID != f2.ID {
		t.Fatalf("filter by p2 mismatch: %+v %v", got, err)
	}
	// feature_id combined with project_id: intersection semantics
	if got, err = s.ListReleases(f1.ID, p2.ID); err != nil || len(got) != 0 {
		t.Fatalf("combined filter should be empty: %+v %v", got, err)
	}
}

// TestListTestCasesProjectFilter: test cases filter by project via the feature join.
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
		t.Fatalf("by default should return everything: %d %v", len(all), err)
	}
	got, err := s.ListTestCases(0, p1.ID)
	if err != nil || len(got) != 1 || got[0].Title != "tc1" {
		t.Fatalf("filter by p1 mismatch: %+v %v", got, err)
	}
	if got, err = s.ListTestCases(f2.ID, 0); err != nil || len(got) != 1 || got[0].Title != "tc2" {
		t.Fatalf("filter by feature mismatch: %+v %v", got, err)
	}
}

// TestListPipelinesProjectFilter: pipelines filter by project via the feature join, coexisting with limit.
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
		t.Fatalf("by default should return everything: %d %v", len(all), err)
	}
	got, err := s.ListPipelines(0, p1.ID)
	if err != nil || len(got) != 2 {
		t.Fatalf("filter by p1 should return 2 rows: %d %v", len(got), err)
	}
	for _, pi := range got {
		if pi.FeatureID != f1.ID {
			t.Fatalf("filter result should not mix in pipelines from other projects: %+v", pi)
		}
	}
	if got, err = s.ListPipelines(1, p1.ID); err != nil || len(got) != 1 {
		t.Fatalf("limit and project filters should coexist: %d %v", len(got), err)
	}
}
