// systemreq_global_test.go: store-layer tests for the global system-requirements aggregate
// (sidebar IA spec §3/§5) — the running-status SQL contract, feature/repo/item projections,
// the two correlated counts (spec versions, running pipelines with queued excluded), the
// view=executions filter, and the member-project scoping branches (empty set short-circuits).
package store

import (
	"testing"

	"sentia/internal/model"
)

// openSysReqGlobalStore extends openMaterialStore with the raw-SQL specs/plans tables (same
// DDL as store.Open; AutoMigrate cannot model them) and agent_pipeline_tasks (CreatePipeline
// writes a task row per repo-carrying pipeline) — the version counts are correlated subqueries
// on app_flow_specs (plan_version_count joined for the kanban dev board, 2026-11-19).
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
	  frozen INTEGER NOT NULL DEFAULT 0,
	  created_at TEXT NOT NULL)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.DB().Exec(`CREATE TABLE IF NOT EXISTS app_flow_plans (
	  id INTEGER PRIMARY KEY AUTOINCREMENT,
	  feature_id INTEGER NOT NULL,
	  system_requirement_id INTEGER,
	  content TEXT NOT NULL,
	  version INTEGER NOT NULL,
	  created_at TEXT NOT NULL)`).Error; err != nil {
		t.Fatal(err)
	}
	return s
}

// sysReqGlobalEnv: p1 holds f1 with q1 -> (sr1@r1 carrying 2 spec versions + 1 running pipeline,
// sr2@r2 technical with a queued pipeline); p2 holds f2 with sr3@r3 — the cross-project row the
// member scoping must exclude.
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
	f1 := matFeature(t, s, p1, "下单优化", 0)
	f2 := matFeature(t, s, p2, "库存盘点", 0)
	q1 := matRequirement(t, s, f1, "余额实时查询")

	sr1 := &model.SystemRequirement{FeatureID: f1.ID, RepoID: r1.ID, RequirementID: q1.ID,
		Title: "余额查询 @ order-svc", SortOrder: 0}
	sr2 := &model.SystemRequirement{FeatureID: f1.ID, RepoID: r2.ID,
		Title: "幂等消费 @ pay-svc", SortOrder: 1}
	sr3 := &model.SystemRequirement{FeatureID: f2.ID, RepoID: r3.ID, Title: "盘点任务 @ stock-svc"}
	for _, sr := range []*model.SystemRequirement{sr1, sr2, sr3} {
		if err := s.CreateSystemRequirement(sr); err != nil {
			t.Fatal(err)
		}
	}
	// sr1 carries two frozen spec versions; sr2's pipeline is queued — intentionally excluded
	// from the running set (it has not started executing).
	for i := 0; i < 2; i++ {
		if _, err := s.SaveSpec(f1.ID, sr1.ID, "spec body", true); err != nil {
			t.Fatal(err)
		}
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

// TestSysReqRunningStatusSQLContract: the IN-list mirrors pipelineRunningStatuses exactly — the
// literal is deliberate: both aggregates (kanban running summary and this list) must agree, so
// editing pipelineRunningStatuses must consciously update this expectation too.
func TestSysReqRunningStatusSQLContract(t *testing.T) {
	want := "('dispatching','coding','testing','reporting')"
	if got := sysReqRunningStatusSQL(); got != want {
		t.Fatalf("sysReqRunningStatusSQL() = %s, want %s", got, want)
	}
}

// TestListSystemRequirementsGlobal: projections, correlated counts, ordering (feature_id DESC,
// sort_order, id), the executions view, and the project-scoping branches.
func TestListSystemRequirementsGlobal(t *testing.T) {
	s := openSysReqGlobalStore(t)
	env := sysReqGlobalFixture(t, s)

	// all=true: every project, ordered f2 (newer feature first) then f1 by sort_order.
	rows, err := s.ListSystemRequirementsGlobal(nil, true, false)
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
	if sr1.SpecVersionCount != 2 {
		t.Fatalf("sr1 spec versions = %d, want 2", sr1.SpecVersionCount)
	}
	if sr1.RunningPipelines != 1 {
		t.Fatalf("sr1 running = %d, want 1", sr1.RunningPipelines)
	}
	if sr2.RequirementTitle != "" {
		t.Fatalf("technical shard requirement_title = %q, want empty", sr2.RequirementTitle)
	}
	if sr2.RunningPipelines != 0 || sr2.SpecVersionCount != 0 {
		t.Fatalf("sr2 counts = %+v (queued pipeline must not count as running)", sr2)
	}

	// view=executions keeps only shards with running pipelines.
	rows, err = s.ListSystemRequirementsGlobal(nil, true, true)
	if err != nil {
		t.Fatal(err)
	}
	if ids := sysReqRowIDs(rows); !equalInt64s(ids, []int64{env.sr1.ID}) {
		t.Fatalf("executions view = %v, want [%d]", ids, env.sr1.ID)
	}

	// Member scoping: empty id set short-circuits to an empty list.
	rows, err = s.ListSystemRequirementsGlobal(nil, false, false)
	if err != nil || len(rows) != 0 {
		t.Fatalf("empty member set = %d rows (%v)", len(rows), err)
	}
	rows, err = s.ListSystemRequirementsGlobal([]int64{env.p1.ID}, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if ids := sysReqRowIDs(rows); !equalInt64s(ids, []int64{env.sr1.ID, env.sr2.ID}) {
		t.Fatalf("p1 scope = %v", ids)
	}
	rows, err = s.ListSystemRequirementsGlobal([]int64{env.p2.ID}, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if ids := sysReqRowIDs(rows); !equalInt64s(ids, []int64{env.sr3.ID}) {
		t.Fatalf("p2 scope = %v", ids)
	}
	// Union of both member projects covers everything.
	rows, err = s.ListSystemRequirementsGlobal([]int64{env.p1.ID, env.p2.ID}, false, false)
	if err != nil || len(rows) != 3 {
		t.Fatalf("union scope = %d rows (%v)", len(rows), err)
	}
}

func sysReqRowIDs(rows []SysReqListItem) []int64 {
	out := make([]int64, len(rows))
	for i, r := range rows {
		out[i] = r.ID
	}
	return out
}
