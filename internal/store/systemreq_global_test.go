// systemreq_global_test.go: store-layer tests for the global system-requirements/tasks lists
// (2026-11-20 concept unification: one row per system requirement carrying its spec/plan
// document's latest version + reviewing|final status) — feature/repo/item projections, the
// per-kind doc columns (latest_version, latest_status, has_spec, has_plan, updated_at
// fallback), the kind=plan filter (only shards having plans), and the member-project scoping
// branches (empty set short-circuits).
package store

import (
	"testing"

	"sentia/internal/model"
)

// openSysReqGlobalStore extends openMaterialStore with the raw-SQL specs/plans tables (same
// DDL as store.Open; AutoMigrate cannot model them) and agent_pipeline_tasks (CreatePipeline
// writes a task row per repo-carrying pipeline) — the doc columns are correlated subqueries
// on app_flow_specs/app_flow_plans.
func openSysReqGlobalStore(t *testing.T) *Store {
	t.Helper()
	s := openMaterialStore(t)
	if err := s.DB().AutoMigrate(&model.AgentPipelineTask{}); err != nil {
		t.Fatal(err)
	}
	if err := s.DB().Exec(`CREATE TABLE IF NOT EXISTS app_flow_specs (
	  id INTEGER PRIMARY KEY AUTOINCREMENT,
	  feature_id INTEGER NOT NULL,
	  system_requirement_id INTEGER,
	  content TEXT NOT NULL,
	  version INTEGER NOT NULL,
	  status TEXT NOT NULL DEFAULT 'reviewing',
	  created_at TEXT NOT NULL)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.DB().Exec(`CREATE TABLE IF NOT EXISTS app_flow_plans (
	  id INTEGER PRIMARY KEY AUTOINCREMENT,
	  feature_id INTEGER NOT NULL,
	  system_requirement_id INTEGER,
	  content TEXT NOT NULL,
	  version INTEGER NOT NULL,
	  status TEXT NOT NULL DEFAULT 'reviewing',
	  created_at TEXT NOT NULL)`).Error; err != nil {
		t.Fatal(err)
	}
	return s
}

func TestHistoricalFeatureStateIsNotShardDelivery(t *testing.T) {
	s := openSysReqGlobalStore(t)
	p := matProject(t, s, "legacy")
	r := matRepo(t, s, p, "legacy-service")
	f := matFeature(t, s, p, "old manual flow", 0)
	if err := s.AdvanceFeature(f.ID, "in_test", "dev", 1); err != nil {
		t.Fatalf("unsharded flow should still work: %v", err)
	}
	sr := &model.SystemRequirement{FeatureID: f.ID, RepoID: r.ID, Title: "not dispatched"}
	if err := s.CreateSystemRequirement(sr); err != nil {
		t.Fatal(err)
	}
	rows, err := s.ListSystemRequirementsGlobal([]int64{p.ID}, false, "spec")
	if err != nil || len(rows) != 1 || rows[0].DeliveryComplete {
		t.Fatalf("parent state cannot imply delivery: %+v %v", rows, err)
	}
	if err := s.CompleteSystemRequirement(sr.ID, "dev", 1); err != nil {
		t.Fatal(err)
	}
	shards, err := s.ListSystemRequirements(f.ID)
	if err != nil || len(shards) != 1 || !shards[0].DeliveryComplete {
		t.Fatalf("expected explicit delivery: %+v %v", shards, err)
	}
}

// sysReqGlobalEnv: p1 holds f1 with q1 -> (sr1@r1 carrying a finalized v1 + reviewing v2 spec,
// one final plan and one running pipeline; sr2@r2 technical with a queued pipeline and no docs);
// p2 holds f2 with sr3@r3 — the cross-project row the member scoping must exclude.
type sysReqGlobalEnv struct {
	p1, p2        *model.Project
	f1, f2        *model.Feature
	r1, r2, r3    *model.Repo
	q1            *model.Requirement
	sr1, sr2, sr3 *model.SystemRequirement
}

func sysReqGlobalFixture(t *testing.T, s *Store) *sysReqGlobalEnv {
	t.Helper()
	p1 := matProject(t, s, "global-p1")
	p2 := matProject(t, s, "global-p2")
	r1 := matRepo(t, s, p1, "order-svc")
	r2 := matRepo(t, s, p1, "pay-svc")
	r3 := matRepo(t, s, p2, "stock-svc")
	f1 := matFeature(t, s, p1, "checkout tuning", 0)
	f2 := matFeature(t, s, p2, "stock taking", 0)
	q1 := matRequirement(t, s, f1, "realtime balance")

	sr1 := &model.SystemRequirement{FeatureID: f1.ID, RepoID: r1.ID, RequirementID: q1.ID,
		Title: "balance @ order-svc", SortOrder: 0}
	sr2 := &model.SystemRequirement{FeatureID: f1.ID, RepoID: r2.ID,
		Title: "idempotent consume @ pay-svc", SortOrder: 1}
	sr3 := &model.SystemRequirement{FeatureID: f2.ID, RepoID: r3.ID, Title: "stocktake @ stock-svc"}
	for _, sr := range []*model.SystemRequirement{sr1, sr2, sr3} {
		if err := s.CreateSystemRequirement(sr); err != nil {
			t.Fatal(err)
		}
	}
	// sr1: spec v1 finalized (human action) + v2 reviewing draft, one final plan.
	// sr2's pipeline is queued — LatestPipelineStatus still reports it, but the row's doc
	// columns stay zero/empty (no spec, no plan).
	if _, err := s.SaveSpec(f1.ID, sr1.ID, "spec v1"); err != nil {
		t.Fatal(err)
	}
	if err := s.FinalizeSpec(f1.ID, sr1.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveSpec(f1.ID, sr1.ID, "spec v2 draft"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SavePlan(f1.ID, sr1.ID, "plan v1"); err != nil {
		t.Fatal(err)
	}
	if err := s.FinalizePlan(f1.ID, sr1.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.CreatePipeline(&model.AgentPipeline{FeatureID: f1.ID, RepoID: r1.ID,
		SystemRequirementID: sr1.ID, BaseBranch: "main", BranchName: "sentia/f-1",
		Status: "coding", Stage: "coding"}); err != nil {
		t.Fatal(err)
	}
	if err := s.CreatePipeline(&model.AgentPipeline{FeatureID: f1.ID, RepoID: r2.ID,
		SystemRequirementID: sr2.ID, BaseBranch: "main", BranchName: "sentia/f-2",
		Status: "queued", Stage: "coding"}); err != nil {
		t.Fatal(err)
	}
	return &sysReqGlobalEnv{p1: p1, p2: p2, f1: f1, f2: f2, r1: r1, r2: r2, r3: r3,
		q1: q1, sr1: sr1, sr2: sr2, sr3: sr3}
}

// TestListSystemRequirementsGlobal: projections, per-kind doc columns, ordering (feature_id
// DESC, sort_order, id), the kind=plan filter, and the project-scoping branches.
func TestListSystemRequirementsGlobal(t *testing.T) {
	s := openSysReqGlobalStore(t)
	env := sysReqGlobalFixture(t, s)

	// all=true, kind=spec: every project, ordered f2 (newer feature first) then f1 by sort_order.
	rows, err := s.ListSystemRequirementsGlobal(nil, true, "spec")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("all rows = %d, want 3 (%+v)", len(rows), rows)
	}
	if ids := sysReqRowIDs(rows); !equalInt64s(ids, []int64{env.sr3.ID, env.sr1.ID, env.sr2.ID}) {
		t.Fatalf("all order = %v", ids)
	}
	sr1, sr2 := rows[1], rows[2]
	if sr1.FeatureTitle != env.f1.Title || sr1.RepoName != env.r1.Name || sr1.RequirementTitle != env.q1.Title {
		t.Fatalf("sr1 projections: %+v", sr1)
	}
	// Doc columns (spec kind): latest = the reviewing v2 draft; both docs exist.
	if sr1.LatestVersion != 2 || sr1.LatestStatus != "reviewing" {
		t.Fatalf("sr1 latest spec = v%d/%q, want 2/reviewing", sr1.LatestVersion, sr1.LatestStatus)
	}
	if !sr1.HasSpec || !sr1.HasPlan {
		t.Fatalf("sr1 has_spec/has_plan = %v/%v, want true/true", sr1.HasSpec, sr1.HasPlan)
	}
	// Implementation-page projections survive: the latest pipeline (id/status).
	if sr1.LatestPipelineID == 0 || sr1.LatestPipelineStatus != "coding" {
		t.Fatalf("sr1 latest pipeline = %d/%q, want nonzero/coding", sr1.LatestPipelineID, sr1.LatestPipelineStatus)
	}
	if sr1.UpdatedAt.IsZero() {
		t.Fatalf("sr1 updated_at must resolve (doc created_at fallback), got zero")
	}
	if sr2.RequirementTitle != "" {
		t.Fatalf("technical shard requirement_title = %q, want empty", sr2.RequirementTitle)
	}
	if sr2.LatestVersion != 0 || sr2.LatestStatus != "" || sr2.HasSpec || sr2.HasPlan {
		t.Fatalf("doc-less sr2 doc columns = v%d/%q has_spec=%v has_plan=%v, want 0/\"/false/false",
			sr2.LatestVersion, sr2.LatestStatus, sr2.HasSpec, sr2.HasPlan)
	}
	if sr2.LatestPipelineStatus != "queued" {
		t.Fatalf("sr2 latest pipeline status = %q, want queued", sr2.LatestPipelineStatus)
	}

	// kind=plan keeps only system requirements that have plan versions; the doc columns then
	// describe the plan document (sr1's plan: v1 final).
	rows, err = s.ListSystemRequirementsGlobal(nil, true, "plan")
	if err != nil {
		t.Fatal(err)
	}
	if ids := sysReqRowIDs(rows); !equalInt64s(ids, []int64{env.sr1.ID}) {
		t.Fatalf("plan-kind rows = %v, want [%d]", ids, env.sr1.ID)
	}
	if rows[0].LatestVersion != 1 || rows[0].LatestStatus != "final" {
		t.Fatalf("sr1 latest plan = v%d/%q, want 1/final", rows[0].LatestVersion, rows[0].LatestStatus)
	}
	if !rows[0].HasSpec || !rows[0].HasPlan {
		t.Fatalf("plan-kind has_spec/has_plan flags must still describe the shard: %+v", rows[0])
	}

	// A shard with only a reviewing plan: kind=plan includes it (existence, not status).
	if _, err := s.SavePlan(env.f2.ID, env.sr3.ID, "plan sr3"); err != nil {
		t.Fatal(err)
	}
	rows, err = s.ListSystemRequirementsGlobal(nil, true, "plan")
	if err != nil {
		t.Fatal(err)
	}
	if ids := sysReqRowIDs(rows); !equalInt64s(ids, []int64{env.sr3.ID, env.sr1.ID}) {
		t.Fatalf("plan-kind rows after sr3 plan = %v, want [sr3 sr1] (feature_id DESC)", ids)
	}
	if rows[0].LatestStatus != "reviewing" {
		t.Fatalf("sr3 latest plan status = %q, want reviewing", rows[0].LatestStatus)
	}

	// Member scoping: empty id set short-circuits to an empty list.
	rows, err = s.ListSystemRequirementsGlobal(nil, false, "spec")
	if err != nil || len(rows) != 0 {
		t.Fatalf("empty member set = %d rows (%v)", len(rows), err)
	}
	rows, err = s.ListSystemRequirementsGlobal([]int64{env.p1.ID}, false, "spec")
	if err != nil {
		t.Fatal(err)
	}
	if ids := sysReqRowIDs(rows); !equalInt64s(ids, []int64{env.sr1.ID, env.sr2.ID}) {
		t.Fatalf("p1 scope = %v", ids)
	}
	rows, err = s.ListSystemRequirementsGlobal([]int64{env.p2.ID}, false, "spec")
	if err != nil {
		t.Fatal(err)
	}
	if ids := sysReqRowIDs(rows); !equalInt64s(ids, []int64{env.sr3.ID}) {
		t.Fatalf("p2 scope = %v", ids)
	}
	// Union of both member projects covers everything.
	rows, err = s.ListSystemRequirementsGlobal([]int64{env.p1.ID, env.p2.ID}, false, "spec")
	if err != nil || len(rows) != 3 {
		t.Fatalf("union scope = %d rows (%v)", len(rows), err)
	}
	// Scoping applies to the plan kind too (empty set = no rows).
	rows, err = s.ListSystemRequirementsGlobal(nil, false, "plan")
	if err != nil || len(rows) != 0 {
		t.Fatalf("empty member set (plan kind) = %d rows (%v)", len(rows), err)
	}
}

func sysReqRowIDs(rows []SysReqListItem) []int64 {
	out := make([]int64, len(rows))
	for i, r := range rows {
		out[i] = r.ID
	}
	return out
}
