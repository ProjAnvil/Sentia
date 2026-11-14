// kb_aggregate_store_test.go: store-layer tests for the /kb repo-grouped aggregate (sidebar IA
// spec §5) — only doc-carrying repos appear, docs are grouped per repo and kind-sorted, the
// admin view's optional project filter narrows, and the member-view branches (empty id set
// short-circuits, otherwise the member-project union).
package store

import (
	"testing"

	"sentia/internal/model"
)

// openKBStore extends openMaterialStore with kb_docs (SaveKBDoc/ListKBDocs need it).
func openKBStore(t *testing.T) *Store {
	t.Helper()
	s := openMaterialStore(t)
	if err := s.DB().AutoMigrate(&model.KBDoc{}); err != nil {
		t.Fatal(err)
	}
	return s
}

// kbAggEnv: p1 has alpha-svc (README+SUMMARY) and a bare beta-svc; p2 has gamma-svc
// (ARCHITECTURE) — beta must never appear, gamma proves cross-project scoping.
type kbAggEnv struct {
	p1, p2      *model.Project
	alpha, beta *model.Repo
	gamma       *model.Repo
}

func kbAggFixture(t *testing.T, s *Store) *kbAggEnv {
	t.Helper()
	p1 := matProject(t, s, "kb-p1")
	p2 := matProject(t, s, "kb-p2")
	alpha := matRepo(t, s, p1, "alpha-svc")
	beta := matRepo(t, s, p1, "beta-svc")
	gamma := matRepo(t, s, p2, "gamma-svc")
	for _, kd := range []struct {
		repo       int64
		kind, body string
	}{
		{alpha.ID, "SUMMARY", "# summary"},
		{alpha.ID, "README", "# readme"},
		{gamma.ID, "ARCHITECTURE", "# arch"},
	} {
		if err := s.SaveKBDoc(kd.repo, kd.kind, kd.body); err != nil {
			t.Fatal(err)
		}
	}
	return &kbAggEnv{p1: p1, p2: p2, alpha: alpha, beta: beta, gamma: gamma}
}

// kbShape returns the repo ids and, per repo, the doc kinds — enough to assert grouping and
// ordering without duplicating content fields.
func kbShape(groups []KBRepoDocs) ([]int64, [][]string) {
	ids := make([]int64, len(groups))
	kinds := make([][]string, len(groups))
	for i, g := range groups {
		ids[i] = g.RepoID
		k := make([]string, len(g.Docs))
		for j, d := range g.Docs {
			k[j] = d.Kind
		}
		kinds[i] = k
	}
	return ids, kinds
}

func TestListKBAggregate(t *testing.T) {
	s := openKBStore(t)
	env := kbAggFixture(t, s)

	// Admin view without a project filter: every doc-carrying repo, ordered by name, docs by kind.
	groups, err := s.ListKBAggregate(nil, true, 0)
	if err != nil {
		t.Fatal(err)
	}
	ids, kinds := kbShape(groups)
	if !equalInt64s(ids, []int64{env.alpha.ID, env.gamma.ID}) {
		t.Fatalf("all view repos = %v (beta-svc must be absent)", ids)
	}
	if len(kinds[0]) != 2 || kinds[0][0] != "README" || kinds[0][1] != "SUMMARY" {
		t.Fatalf("alpha docs not kind-sorted: %v", kinds[0])
	}
	if groups[0].RepoName != "alpha-svc" || groups[0].Docs[0].Content != "# readme" {
		t.Fatalf("alpha projection: %+v", groups[0])
	}

	// Admin view narrowed to p1: only alpha.
	groups, err = s.ListKBAggregate(nil, true, env.p1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if ids, _ := kbShape(groups); !equalInt64s(ids, []int64{env.alpha.ID}) {
		t.Fatalf("admin p1 filter = %v", ids)
	}

	// Member view with no projects: empty, not an error (avoids project probing).
	groups, err = s.ListKBAggregate(nil, false, 0)
	if err != nil || len(groups) != 0 {
		t.Fatalf("member empty set = %d groups (%v)", len(groups), err)
	}

	// Member of p1 only: alpha, not gamma.
	groups, err = s.ListKBAggregate([]int64{env.p1.ID}, false, 0)
	if err != nil {
		t.Fatal(err)
	}
	if ids, _ := kbShape(groups); !equalInt64s(ids, []int64{env.alpha.ID}) {
		t.Fatalf("member p1 = %v", ids)
	}
	// Member of p2 only: gamma.
	groups, err = s.ListKBAggregate([]int64{env.p2.ID}, false, 0)
	if err != nil {
		t.Fatal(err)
	}
	if ids, _ := kbShape(groups); !equalInt64s(ids, []int64{env.gamma.ID}) {
		t.Fatalf("member p2 = %v", ids)
	}
}
