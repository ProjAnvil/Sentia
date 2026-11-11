// agent_state_test.go：agent 执行流水线实体迁移与 feature 状态机（SPEC-AE T2）的 store 层测试。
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

// openAgentStore 建临时库并 AutoMigrate agent 层新表及测试前置表。
// 注：不走 store.Open —— 测试二进制里 go-sqlite3/embed 的 init 会用无 vec0 的
// 标准 WASM 覆盖 sqlite-vec 绑定注入的二进制，migrate 的 vec0 虚表会失败
// （与 repo_groups_test.go 手工建库同理）。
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
		&model.PluginRegistry{}, &model.PluginItem{}); err != nil {
		t.Fatal(err)
	}
	return &Store{db: db}
}

// mustFeature 建前置 project + feature，并把状态置为 want。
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

// TestCanTransitionSkip 状态机改为下标比较：支持跳过 implementing（planned→in_test），
// 回退与未知状态仍非法。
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

// TestAdvanceNoop AdvanceFeature 对当前状态==目标状态的调用幂等：返回 nil 且不写审计。
func TestAdvanceNoop(t *testing.T) {
	s := openAgentStore(t)
	f := mustFeature(t, s, "noop-feature", "planned")

	if err := s.AdvanceFeature(f.ID, "planned", "dev", 1); err != nil {
		t.Fatalf("AdvanceFeature 同状态应幂等返回 nil, got %v", err)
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
			t.Errorf("幂等推进不应写审计, got %+v", l)
		}
	}
}

// TestMigrateAgentTables migrate 后 5 张 agent 层新表各插一行并读回。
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
		t.Errorf("agent_pipelines 读回不一致: %+v", gotPipe)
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
		t.Errorf("agent_pipeline_tasks 读回不一致: %+v", gotTask)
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
		t.Errorf("agent_pipeline_events 读回不一致: %+v", gotEvt)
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
		t.Errorf("plugin_registries 读回不一致: %+v", gotReg)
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
		t.Errorf("plugin_items 读回不一致: %+v", gotItem)
	}
}

// TestAgentPipelineEventSeqPerPipeline seq 唯一性是管道内的（spec §6：管道内单调）：
// 两个管道各自插 seq=1 均成功，同一管道重复 seq=1 违反唯一约束。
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
			t.Fatalf("管道 %d 插入 seq=1 应成功: %v", p.ID, err)
		}
	}

	if err := db.Create(&model.AgentPipelineEvent{
		PipelineID: p1.ID, Seq: 1, Channel: "system", Payload: "{}",
	}).Error; err == nil {
		t.Fatal("同一管道重复 seq=1 应违反唯一约束")
	}
}

// TestPipelineRepoNameLiveRename RepoName 计算列活查 repos.name：Get/List 回填、
// repo 改名后列表即时跟随（全站挂靠默认以 repo.name 呈现）。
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
		t.Fatalf("GetPipeline 应回填 repo_name: %+v", got.RepoName)
	}

	// rename 后（PUT /repos/:id 全量更新走 UpdateRepo）列表即时跟随
	repo.Name = "订单服务"
	if err := s.UpdateRepo(repo, ""); err != nil {
		t.Fatal(err)
	}
	list, err := s.ListPipelines(10, 0)
	if err != nil || len(list) != 1 {
		t.Fatalf("ListPipelines: %v %+v", err, list)
	}
	if list[0].RepoName != "订单服务" {
		t.Fatalf("repo 改名后列表应即时跟随: %q", list[0].RepoName)
	}
}

// dbMigrateReposForAgent 补建 repos 表（openAgentStore 的迁移清单默认不含）。
func dbMigrateReposForAgent(t *testing.T, s *Store) error {
	t.Helper()
	return s.DB().AutoMigrate(&model.Repo{})
}
