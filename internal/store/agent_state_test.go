// agent_state_test.go: store-layer tests for the agent pipeline entity migrations and the feature state machine (SPEC-AE T2).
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

// openAgentStore builds a temp DB and AutoMigrates the agent-layer new tables plus test prerequisite tables.
// Note: it does not go through store.Open — in the test binary, go-sqlite3/embed's init overwrites the sqlite-vec
// binding's injected binary with the standard WASM that lacks vec0, so the migration's vec0 virtual table
// would fail (same rationale as the hand-built DB in repo_groups_test.go).
func openAgentStore(t *testing.T) *Store {
	t.Helper()
	db, err := gorm.Open(gormlite.Open(t.TempDir()+"/agent.db"), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Project{}, &model.Feature{}, &model.Sprint{}, &model.AuditLog{},
		&model.AgentPipeline{}, &model.AgentPipelineTask{}, &model.AgentPipelineEvent{},
		&model.PluginRegistry{}, &model.PluginItem{}, &model.KBChange{}); err != nil {
		t.Fatal(err)
	}
	return &Store{db: db}
}

// mustFeature creates the prerequisite project + feature and sets the status to want.
func mustFeature(t *testing.T, s *Store, title, state string) *model.Feature {
	t.Helper()
	p := &model.Project{Name: "proj-" + title}
	if err := s.DB().Create(p).Error; err != nil {
		t.Fatal(err)
	}
	f := &model.Feature{ProjectID: p.ID, Title: title, CreatedBy: "tester"}
	if err := s.CreateFeature(f); err != nil {
		t.Fatal(err)
	}
	if state != "draft" {
		if err := s.DB().Model(&model.Feature{}).Where("id = ?", f.ID).
			Update("state", state).Error; err != nil {
			t.Fatal(err)
		}
	}
	return f
}

// TestCanTransitionSkip: the state machine now compares via indices: skipping implementing (planned→in_test) is allowed,
// while rollback and unknown statuses remain illegal.
func TestCanTransitionSkip(t *testing.T) {
	tests := []struct {
		name string
		from string
		to   string
		want bool
	}{
		{"planned 跳过 implementing 直达 in_test", "planned", "in_test", true},
		{"in_test 回退 planned 非法", "in_test", "planned", false},
		{"planned 前进 implementing 合法", "planned", "implementing", true},
		{"implementing 前进 in_test 合法", "implementing", "in_test", true},
		{"draft 一路前进 released 合法", "draft", "released", true},
		{"目标为未知状态非法", "planned", "bogus", false},
		{"来源为未知状态非法", "bogus", "released", false},
		{"同状态非法", "planned", "planned", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := model.CanTransition(tt.from, tt.to); got != tt.want {
				t.Errorf("CanTransition(%q, %q) = %v, want %v", tt.from, tt.to, got, tt.want)
			}
		})
	}
}

// TestAdvanceNoop: AdvanceFeature is idempotent when the current status == the target status: returns nil and writes no audit.
func TestAdvanceNoop(t *testing.T) {
	s := openAgentStore(t)
	f := mustFeature(t, s, "noop-feature", "planned")

	if err := s.AdvanceFeature(f.ID, "planned", "dev", 1); err != nil {
		t.Fatalf("AdvanceFeature with the same state should be idempotent and return nil, got %v", err)
	}

	got, err := s.GetFeature(f.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != "planned" {
		t.Fatalf("state = %q, want planned", got.State)
	}

	logs, err := s.ListAudit(AuditFilter{EntityType: "feature", EntityID: f.ID, Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range logs {
		if l.Action == "feature.state" {
			t.Errorf("an idempotent advance should not write an audit row, got %+v", l)
		}
	}
}

// TestMigrateAgentTables: after migrate, insert one row into each of the 5 agent-layer new tables and read them back.
func TestMigrateAgentTables(t *testing.T) {
	s := openAgentStore(t)
	db := s.DB()

	pipe := &model.AgentPipeline{
		FeatureID: 1, RepoID: 2, SpecVersion: 3,
		SpecSnapshot: "spec-全文", PlanSnapshot: "plan-全文", PluginSnapshot: `[{"name":"p","rev":"abc","path":"/p"}]`,
		BaseBranch: "main", BranchName: "sentiav/feature-1-1730000000",
		Executor: "claude", RepoHead: "deadbeef", SessionID: "sess-1",
		Status: "queued", Stage: "dispatching",
		BudgetUSD: 1.5, CreatedBy: "admin",
	}
	if err := db.Create(pipe).Error; err != nil {
		t.Fatalf("insert agent_pipelines: %v", err)
	}
	var gotPipe model.AgentPipeline
	if err := db.First(&gotPipe, pipe.ID).Error; err != nil {
		t.Fatalf("read back agent_pipelines: %v", err)
	}
	if gotPipe.BranchName != pipe.BranchName || gotPipe.SpecVersion != 3 ||
		gotPipe.SpecSnapshot != "spec-全文" || gotPipe.Executor != "claude" {
		t.Errorf("agent_pipelines read-back mismatch: %+v", gotPipe)
	}

	task := &model.AgentPipelineTask{PipelineID: pipe.ID, RepoID: 2, BranchName: pipe.BranchName, DispatchStatus: "pending"}
	if err := db.Create(task).Error; err != nil {
		t.Fatalf("insert agent_pipeline_tasks: %v", err)
	}
	var gotTask model.AgentPipelineTask
	if err := db.First(&gotTask, task.ID).Error; err != nil {
		t.Fatalf("read back agent_pipeline_tasks: %v", err)
	}
	if gotTask.PipelineID != pipe.ID || gotTask.DispatchStatus != "pending" {
		t.Errorf("agent_pipeline_tasks read-back mismatch: %+v", gotTask)
	}

	evt := &model.AgentPipelineEvent{PipelineID: pipe.ID, Seq: 1, Channel: "system", Payload: `{"text":"hi"}`}
	if err := db.Create(evt).Error; err != nil {
		t.Fatalf("insert agent_pipeline_events: %v", err)
	}
	var gotEvt model.AgentPipelineEvent
	if err := db.First(&gotEvt, evt.ID).Error; err != nil {
		t.Fatalf("read back agent_pipeline_events: %v", err)
	}
	if gotEvt.Seq != 1 || gotEvt.Channel != "system" {
		t.Errorf("agent_pipeline_events read-back mismatch: %+v", gotEvt)
	}

	reg := &model.PluginRegistry{Name: "official", GitURL: "https://example.com/regs/official", AddedBy: "admin"}
	if err := db.Create(reg).Error; err != nil {
		t.Fatalf("insert plugin_registries: %v", err)
	}
	var gotReg model.PluginRegistry
	if err := db.First(&gotReg, reg.ID).Error; err != nil {
		t.Fatalf("read back plugin_registries: %v", err)
	}
	if gotReg.Name != "official" || gotReg.GitURL == "" {
		t.Errorf("plugin_registries read-back mismatch: %+v", gotReg)
	}

	item := &model.PluginItem{Name: "p", RegistryID: reg.ID, SourceType: "git", Version: "v1", Rev: "abc",
		Enabled: true, InstalledBy: "admin", OriginRunID: 0}
	if err := db.Create(item).Error; err != nil {
		t.Fatalf("insert plugin_items: %v", err)
	}
	var gotItem model.PluginItem
	if err := db.First(&gotItem, item.ID).Error; err != nil {
		t.Fatalf("read back plugin_items: %v", err)
	}
	if gotItem.Name != "p" || gotItem.Rev != "abc" || !gotItem.Enabled || gotItem.UpdatedAt.IsZero() {
		t.Errorf("plugin_items read-back mismatch: %+v", gotItem)
	}
}

// TestAgentPipelineEventSeqPerPipeline: seq uniqueness is per-pipeline (spec §6: monotonic within a pipeline):
// two pipelines can each insert seq=1, while repeating seq=1 within the same pipeline violates the unique constraint.
func TestAgentPipelineEventSeqPerPipeline(t *testing.T) {
	s := openAgentStore(t)
	db := s.DB()

	p1 := &model.AgentPipeline{FeatureID: 1, RepoID: 1, Status: "queued"}
	p2 := &model.AgentPipeline{FeatureID: 2, RepoID: 1, Status: "queued"}
	if err := db.Create(p1).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(p2).Error; err != nil {
		t.Fatal(err)
	}

	for _, p := range []*model.AgentPipeline{p1, p2} {
		if err := db.Create(&model.AgentPipelineEvent{
			PipelineID: p.ID, Seq: 1, Channel: "system", Payload: "{}",
		}).Error; err != nil {
			t.Fatalf("pipeline %d insert seq=1 should succeed: %v", p.ID, err)
		}
	}

	if err := db.Create(&model.AgentPipelineEvent{
		PipelineID: p1.ID, Seq: 1, Channel: "system", Payload: "{}",
	}).Error; err == nil {
		t.Fatal("duplicate seq=1 in one pipeline should violate the unique constraint")
	}
}

// TestPipelineRepoNameLiveRename: the RepoName computed column queries repos.name live: Get/List backfill it, and
// the list follows immediately after a repo rename (site-wide attachment defaults to presenting repo.name).
func TestPipelineRepoNameLiveRename(t *testing.T) {
	s := openAgentStore(t)
	if err := dbMigrateReposForAgent(t, s); err != nil {
		t.Fatal(err)
	}
	f := mustFeature(t, s, "流水线命名", "implementing")
	repo := &model.Repo{ProjectID: f.ProjectID, Name: "order-svc", URL: "git@example:order.git"}
	if err := s.CreateRepo(repo, ""); err != nil {
		t.Fatal(err)
	}
	p := &model.AgentPipeline{FeatureID: f.ID, RepoID: repo.ID, Status: "queued", CreatedBy: "t"}
	if err := s.CreatePipeline(p); err != nil {
		t.Fatal(err)
	}

	got, err := s.GetPipeline(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.RepoName != "order-svc" {
		t.Fatalf("GetPipeline should fill repo_name: %+v", got.RepoName)
	}

	// After the rename (PUT /repos/:id full update goes through UpdateRepo) the list follows immediately
	repo.Name = "订单服务"
	if err := s.UpdateRepo(repo, ""); err != nil {
		t.Fatal(err)
	}
	list, err := s.ListPipelines(10, 0)
	if err != nil || len(list) != 1 {
		t.Fatalf("ListPipelines: %v %+v", err, list)
	}
	if list[0].RepoName != "订单服务" {
		t.Fatalf("list should follow a repo rename immediately: %q", list[0].RepoName)
	}
}

// dbMigrateReposForAgent additionally creates the repos table (openAgentStore's migration list does not include it by default).
func dbMigrateReposForAgent(t *testing.T, s *Store) error {
	t.Helper()
	return s.DB().AutoMigrate(&model.Repo{})
}
