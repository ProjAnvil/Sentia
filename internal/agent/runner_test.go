// runner_test.go：Runner 编排核心的测试（SPEC-AE T7）。全部用 FakeExecutor +
// 临时 SQLite 假 store（fakeRunStore，方法语义镜像 internal/store 生产实现）+
// 本地 git fixture（bare 远端 + 已克隆工作副本，复用 worktree_test.go）。
package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	_ "github.com/ncruces/go-sqlite3/driver" // 注册 sqlite3 驱动
	_ "github.com/ncruces/go-sqlite3/embed"  // 内嵌 SQLite WASM 二进制
	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"sentia/internal/model"
	"sentia/internal/secrets"
)

// ---------- 假 store：RunStore 的 DB 支撑测试实现 ----------

// fakeRunStore 用临时 SQLite 实现 RunStore，方法语义镜像 internal/store生产
// 实现（ClaimPipeline 用同款原子条件 UPDATE...RETURNING，UpdatePipelineStatus
// 终态写 finished_at，AppendEvent 管道内 max(seq)+1）。store.Open 在测试二进制
// 因 vec0 迁移不可用、Store 字段不可导出，故 runner 依赖经 RunStore 接口注入。
type fakeRunStore struct {
	db *gorm.DB

	// ops 记录关键写操作的相对次序（"session:<id>" / "event:<channel>"），
	// 供"会话即时落库早于 Run 返回"类时序断言（runOne 返回后读取，无并发）。
	ops []string
	// pauseBeforeStatus 非空时：该 status 的状态更新落库后，把管道翻成
	// paused（模拟 API PausePipeline 恰好在 runner 推进到该阶段后落库，
	// 一次性触发）。覆盖"最后一次 ctx 感知点之后"的 reporting 窗口竞态。
	pauseBeforeStatus string
}

// op 追加一条操作次序记录。
func (f *fakeRunStore) op(s string) {
	f.ops = append(f.ops, s)
}

// openRunnerStore 建临时库并 AutoMigrate runner 涉及的表；WAL + busy_timeout
// 支撑 TestClaimRace 的并发认领。
func openRunnerStore(t *testing.T) *fakeRunStore {
	t.Helper()
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)",
		filepath.Join(t.TempDir(), "runner.db"))
	db, err := gorm.Open(gormlite.Open(dsn), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(4)
	}
	if err := db.AutoMigrate(&model.Repo{}, &model.AgentPipeline{}, &model.AgentPipelineTask{},
		&model.AgentPipelineEvent{}, &model.PluginItem{}, &model.PluginRegistry{}); err != nil {
		t.Fatal(err)
	}
	return &fakeRunStore{db: db}
}

// fakeTerminal Status 终态集合（与 store.pipelineTerminalStatuses 一致）。
func fakeTerminal(status string) bool {
	switch status {
	case "success", "failed", "cancelled", "rejected":
		return true
	}
	return false
}

func (f *fakeRunStore) ClaimPipeline(runnerID string) (*model.AgentPipeline, error) {
	var claimed model.AgentPipeline
	err := f.db.Transaction(func(tx *gorm.DB) error {
		var id int64
		if err := tx.Raw(`UPDATE agent_pipelines
			SET status='dispatching', stage='dispatching', started_at=?, heartbeat_at=?
			WHERE id = (SELECT id FROM agent_pipelines WHERE status='queued' ORDER BY id LIMIT 1)
			RETURNING id`, time.Now().UTC(), time.Now().UTC()).Scan(&id).Error; err != nil {
			return err
		}
		if id == 0 {
			return nil
		}
		return tx.First(&claimed, id).Error
	})
	if err != nil {
		return nil, err
	}
	if claimed.ID == 0 {
		return nil, nil
	}
	return &claimed, nil
}

func (f *fakeRunStore) GetPipeline(id int64) (*model.AgentPipeline, error) {
	var p model.AgentPipeline
	if err := f.db.First(&p, id).Error; err != nil {
		return nil, err
	}
	return &p, nil
}

func (f *fakeRunStore) UpdatePipelineStatus(id int64, status, stage, errMsg string) error {
	err := f.updatePipelineStatus(id, status, stage, errMsg)
	if err == nil && f.pauseBeforeStatus != "" && status == f.pauseBeforeStatus {
		f.pauseBeforeStatus = "" // 一次性触发
		return f.db.Model(&model.AgentPipeline{}).Where("id = ?", id).
			Update("status", "paused").Error
	}
	return err
}

func (f *fakeRunStore) updatePipelineStatus(id int64, status, stage, errMsg string) error {
	updates := map[string]any{}
	if status != "" {
		updates["status"] = status
	}
	if stage != "" {
		updates["stage"] = stage
	}
	if errMsg != "" {
		updates["error"] = errMsg
	}
	if fakeTerminal(status) {
		updates["finished_at"] = time.Now().UTC()
	}
	if len(updates) == 0 {
		return nil
	}
	return f.db.Model(&model.AgentPipeline{}).Where("id = ?", id).Updates(updates).Error
}

func (f *fakeRunStore) SetPipelineSession(id int64, sessionID string) error {
	f.op("session:" + sessionID)
	return f.db.Model(&model.AgentPipeline{}).Where("id = ?", id).
		Update("session_id", sessionID).Error
}

func (f *fakeRunStore) TouchPipelineHeartbeat(id int64) error {
	return f.db.Model(&model.AgentPipeline{}).Where("id = ?", id).
		Update("heartbeat_at", time.Now().UTC()).Error
}

func (f *fakeRunStore) SavePipelineResult(id int64, testReport, diffStat string, pushed bool) error {
	return f.db.Model(&model.AgentPipeline{}).Where("id = ?", id).
		Updates(map[string]any{
			"test_report": testReport, "diff_stat": diffStat, "pushed": pushed,
		}).Error
}

func (f *fakeRunStore) AppendEvent(pipelineID int64, channel, payload string) (int64, error) {
	f.op("event:" + channel)
	var seq int64
	err := f.db.Transaction(func(tx *gorm.DB) error {
		var maxSeq int64
		if err := tx.Model(&model.AgentPipelineEvent{}).
			Where("pipeline_id = ?", pipelineID).
			Select("COALESCE(MAX(seq), 0)").Scan(&maxSeq).Error; err != nil {
			return err
		}
		seq = maxSeq + 1
		return tx.Create(&model.AgentPipelineEvent{
			PipelineID: pipelineID, Seq: seq, Channel: channel,
			Payload: payload, CreatedAt: time.Now().UTC(),
		}).Error
	})
	return seq, err
}

func (f *fakeRunStore) GetRepo(id int64) (*model.Repo, error) {
	var r model.Repo
	if err := f.db.First(&r, id).Error; err != nil {
		return nil, err
	}
	return &r, nil
}

func (f *fakeRunStore) RepoTokenEnc(id int64) (string, error) {
	var r model.Repo
	if err := f.db.Select("token_enc").First(&r, id).Error; err != nil {
		return "", err
	}
	return r.TokenEnc, nil
}

func (f *fakeRunStore) UpdateRepoLocalPath(id int64, localPath string) error {
	return f.db.Model(&model.Repo{}).Where("id = ?", id).Update("local_path", localPath).Error
}

// ---------- 测试环境装配 ----------

// runnerEnv 聚合 runner 测试环境：假 store + git fixture + FakeExecutor + Runner。
type runnerEnv struct {
	st      *fakeRunStore
	fx      *gitFixture
	fake    *FakeExecutor
	r       *Runner
	dataDir string
	base    string // fixture 工作副本当前分支（管道 BaseBranch 用）
}

func newRunnerEnv(t *testing.T) *runnerEnv {
	t.Helper()
	fx := newGitFixture(t)
	st := openRunnerStore(t)
	vault, err := secrets.New(t.TempDir())
	if err != nil {
		t.Fatalf("secrets.New: %v", err)
	}
	dataDir := t.TempDir()
	fake := &FakeExecutor{Result: ExecResult{SessionID: "sess-1", FinalText: "已完成"}}
	return &runnerEnv{
		st: st, fx: fx, fake: fake,
		r:       NewRunner(st, fake, vault, dataDir),
		dataDir: dataDir,
		base:    strings.TrimSpace(runTestGit(t, fx.work, "symbolic-ref", "--short", "HEAD")),
	}
}

// mustRepo 插入一条 repo 记录并返回。
func (e *runnerEnv) mustRepo(t *testing.T, url string) *model.Repo {
	t.Helper()
	repo := &model.Repo{ProjectID: 1, Name: "fixture", URL: url, DefaultBranch: e.base}
	if err := e.st.db.Create(repo).Error; err != nil {
		t.Fatal(err)
	}
	return repo
}

// mustPipeline 插入一条 queued 管道（快照字段齐备）并返回。
func (e *runnerEnv) mustPipeline(t *testing.T, repoID int64) *model.AgentPipeline {
	t.Helper()
	p := &model.AgentPipeline{
		FeatureID:      42,
		RepoID:         repoID,
		SpecVersion:    3,
		SpecSnapshot:   "# Spec\n实现 X 功能",
		PlanSnapshot:   "# Plan\n1. 做 A\n2. 做 B",
		PluginSnapshot: "[]",
		BaseBranch:     e.base,
		BranchName:     BranchName(42),
		Executor:       "fake",
		Status:         "queued",
		Stage:          "dispatching",
		BudgetUSD:      1.5,
	}
	if err := e.st.db.Create(p).Error; err != nil {
		t.Fatal(err)
	}
	return p
}

// events 取管道全量事件（升序）。
func (e *runnerEnv) events(t *testing.T, pipelineID int64) []model.AgentPipelineEvent {
	t.Helper()
	out := []model.AgentPipelineEvent{}
	if err := e.st.db.Where("pipeline_id = ?", pipelineID).Order("seq").Find(&out).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

// eventTexts 把事件的 payload（{"text":...,"data":...}）解出文本，按 channel 过滤
// （channel 空串 = 全部）。
func eventTexts(evs []model.AgentPipelineEvent, channel string) []string {
	texts := []string{}
	for _, ev := range evs {
		if channel != "" && ev.Channel != channel {
			continue
		}
		var payload struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal([]byte(ev.Payload), &payload); err != nil {
			continue
		}
		texts = append(texts, payload.Text)
	}
	return texts
}

// hasText 报告 texts 中是否有包含 sub 的条目。
func hasText(texts []string, sub string) bool {
	for _, s := range texts {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// dispatchReuseCount 统计 dispatch 通道标记 worktree_reused=true 的事件条数
// （C1：重下发复用既有 worktree 时 runner 在快照下发事件里置位）。
func dispatchReuseCount(t *testing.T, e *runnerEnv, pipelineID int64) int {
	t.Helper()
	n := 0
	for _, ev := range e.events(t, pipelineID) {
		if ev.Channel != "dispatch" {
			continue
		}
		var pl struct {
			Data struct {
				WorktreeReused bool `json:"worktree_reused"`
			} `json:"data"`
		}
		if err := json.Unmarshal([]byte(ev.Payload), &pl); err == nil && pl.Data.WorktreeReused {
			n++
		}
	}
	return n
}

// ---------- 测试 ----------

// TestRunnerHappyPath：远端 fixture repo（.git 后缀 bare）→ runOne 全程走通，
// 状态到 waiting_review、会话已记、DiffStat 非空含快照文件、分支已推送、
// 执行器输入正确、事件覆盖各通道且按阶段有序。
func TestRunnerHappyPath(t *testing.T) {
	e := newRunnerEnv(t)
	repo := e.mustRepo(t, e.fx.remote) // bare 远端路径，.git 后缀 → 视为远端
	p := e.mustPipeline(t, repo.ID)
	e.fake.Events = []FakeExecEvent{
		{Channel: "agent", Text: "开始实施任务 1"},
		{Channel: "agent", Text: "已完成并提交"},
	}

	if err := e.r.runOne(context.Background(), p); err != nil {
		t.Fatalf("runOne: %v", err)
	}

	got, err := e.st.GetPipeline(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "waiting_review" {
		t.Errorf("Status = %q, want waiting_review", got.Status)
	}
	if got.SessionID != "sess-1" {
		t.Errorf("SessionID = %q, want sess-1", got.SessionID)
	}
	if !got.Pushed {
		t.Error("Pushed = false, want true（远端 fixture 应推送）")
	}
	if strings.TrimSpace(got.DiffStat) == "" {
		t.Error("DiffStat 为空")
	}
	var stats []FileStat
	if err := json.Unmarshal([]byte(got.DiffStat), &stats); err != nil {
		t.Fatalf("DiffStat 不是合法 JSON: %v", err)
	}
	byPath := map[string]bool{}
	for _, s := range stats {
		byPath[s.Path] = true
	}
	if !byPath["sentia/spec-v3.md"] || !byPath["sentia/plan.md"] {
		t.Errorf("DiffStat 缺快照文件: %+v", stats)
	}
	var tr TestReport
	if err := json.Unmarshal([]byte(got.TestReport), &tr); err != nil {
		t.Fatalf("TestReport 不是合法 JSON: %v", err)
	}
	if tr.Cmd != "" {
		t.Errorf("TestReport.Cmd = %q, want 空串（无测试命令，跳过）", tr.Cmd)
	}

	// 远端 bare 已收到任务分支。
	runTestGit(t, e.fx.remote, "rev-parse", "--verify", "refs/heads/"+p.BranchName)

	// repo 副本已克隆并回写 local_path。
	repo2, err := e.st.GetRepo(repo.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantClone := filepath.Join(e.dataDir, "repos", strconv.FormatInt(repo.ID, 10))
	if repo2.LocalPath != wantClone {
		t.Errorf("repo.LocalPath = %q, want %q", repo2.LocalPath, wantClone)
	}

	// 执行器输入：worktree 路径、prompt 内容、无插件、预算传递、非恢复会话。
	if len(e.fake.Inputs) != 1 {
		t.Fatalf("FakeExecutor.Run 调用 %d 次, want 1", len(e.fake.Inputs))
	}
	in := e.fake.Inputs[0]
	wantWt := filepath.Join(e.dataDir, "agent", "worktrees", strconv.FormatInt(p.ID, 10))
	if in.Worktree != wantWt {
		t.Errorf("ExecInput.Worktree = %q, want %q", in.Worktree, wantWt)
	}
	if !strings.Contains(in.SystemPrompt, "Sentia 派出的编码 agent") {
		t.Errorf("SystemPrompt 缺固定前言: %q", in.SystemPrompt)
	}
	if !strings.Contains(in.SystemPrompt, p.SpecSnapshot) || !strings.Contains(in.SystemPrompt, p.PlanSnapshot) {
		t.Errorf("SystemPrompt 缺 spec/plan 全文: %q", in.SystemPrompt)
	}
	if !strings.Contains(in.UserPrompt, "按 plan") || !strings.Contains(in.UserPrompt, "当前分支") {
		t.Errorf("UserPrompt 意外: %q", in.UserPrompt)
	}
	if len(in.Plugins) != 0 {
		t.Errorf("Plugins = %+v, want 空（PluginSnapshot 为 []）", in.Plugins)
	}
	if in.BudgetUSD != p.BudgetUSD {
		t.Errorf("BudgetUSD = %v, want %v", in.BudgetUSD, p.BudgetUSD)
	}
	if in.ResumeSessionID != "" {
		t.Errorf("ResumeSessionID = %q, want 空串（新管道）", in.ResumeSessionID)
	}
	// 快照文件已写入 worktree 并提交。
	for _, f := range []string{"sentia/spec-v3.md", "sentia/plan.md"} {
		if _, err := os.Stat(filepath.Join(in.Worktree, f)); err != nil {
			t.Errorf("worktree 缺 %s: %v", f, err)
		}
	}

	// 会话即时落库(T7 review Important-3):executor Run 开始即经 OnSession
	// 落库,早于任何 agent 事件(Run 期间 OnEvent 桥出的),即早于 Run 返回。
	var firstSession, firstAgentEvent = -1, -1
	for i, s := range e.st.ops {
		if strings.HasPrefix(s, "session:") && firstSession < 0 {
			firstSession = i
		}
		if s == "event:agent" && firstAgentEvent < 0 {
			firstAgentEvent = i
		}
	}
	if firstSession < 0 {
		t.Fatal("SetPipelineSession 未在 Run 期间被调用(OnSession 未接线)")
	}
	if firstAgentEvent >= 0 && firstSession > firstAgentEvent {
		t.Errorf("会话落库(op#%d)晚于首个 agent 事件(op#%d),want 早于", firstSession, firstAgentEvent)
	}

	// 事件：各通道齐备、seq 管道内从 1 连续递增、阶段有序。
	evs := e.events(t, p.ID)
	if len(evs) < 6 {
		t.Fatalf("事件数 %d, want >= 6: %+v", len(evs), evs)
	}
	for i, ev := range evs {
		if ev.Seq != int64(i+1) {
			t.Errorf("事件 %d seq = %d, want %d（管道内连续递增）", i, ev.Seq, i+1)
		}
	}
	if !hasText(eventTexts(evs, "dispatch"), p.BranchName) {
		t.Errorf("dispatch 通道缺分支信息: %+v", eventTexts(evs, "dispatch"))
	}
	agentTexts := eventTexts(evs, "agent")
	if !hasText(agentTexts, "开始实施任务 1") || !hasText(agentTexts, "已完成并提交") {
		t.Errorf("agent 通道缺 Fake 事件文本: %+v", agentTexts)
	}
	if !hasText(eventTexts(evs, "test"), "未探测到测试命令") {
		t.Errorf("test 通道缺跳过说明: %+v", eventTexts(evs, "test"))
	}
	if !hasText(eventTexts(evs, "system"), "等待人工审核") {
		t.Errorf("system 通道缺 reporting 收尾: %+v", eventTexts(evs, "system"))
	}
	// 阶段有序：首条 dispatch 事件 < 首条 agent 事件 < test 事件 < 收尾 system 事件。
	var firstDispatch, firstAgent, firstTest, lastSystem int64 = -1, -1, -1, -1
	for _, ev := range evs {
		switch ev.Channel {
		case "dispatch":
			if firstDispatch < 0 {
				firstDispatch = ev.Seq
			}
		case "agent":
			if firstAgent < 0 {
				firstAgent = ev.Seq
			}
		case "test":
			if firstTest < 0 {
				firstTest = ev.Seq
			}
		case "system":
			lastSystem = ev.Seq
		}
	}
	if !(firstDispatch < firstAgent && firstAgent < firstTest && firstTest < lastSystem) {
		t.Errorf("事件阶段乱序: dispatch=%d agent=%d test=%d system(last)=%d",
			firstDispatch, firstAgent, firstTest, lastSystem)
	}
}

// TestClaimRace：5 个 goroutine 并发 ClaimPipeline，同一 queued 管道恰被认领一次。
func TestClaimRace(t *testing.T) {
	st := openRunnerStore(t)
	p := &model.AgentPipeline{
		FeatureID: 7, RepoID: 1, SpecSnapshot: "s", PlanSnapshot: "p", PluginSnapshot: "[]",
		BaseBranch: "main", BranchName: BranchName(7), Executor: "fake",
		Status: "queued", Stage: "dispatching",
	}
	if err := st.db.Create(p).Error; err != nil {
		t.Fatal(err)
	}

	const n = 5
	results := make([]*model.AgentPipeline, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i], errs[i] = st.ClaimPipeline("runner-" + strconv.Itoa(i))
		}(i)
	}
	wg.Wait()

	claimed := 0
	for i := range results {
		if errs[i] != nil {
			t.Logf("goroutine %d 认领返回错误（并发竞争下允许）: %v", i, errs[i])
			continue
		}
		if results[i] != nil {
			claimed++
			if results[i].ID != p.ID {
				t.Errorf("goroutine %d 认领到管道 %d, want %d", i, results[i].ID, p.ID)
			}
			if results[i].Status != "dispatching" {
				t.Errorf("认领后状态 = %q, want dispatching", results[i].Status)
			}
		}
	}
	if claimed != 1 {
		t.Fatalf("并发认领成功 %d 次, want 恰好 1", claimed)
	}
	got, err := st.GetPipeline(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "dispatching" {
		t.Errorf("库内状态 = %q, want dispatching", got.Status)
	}
}

// TestRunOnce：--once 模式的单轮语义——空库返回 false；有 queued 时恰好
// 认领执行一条即返回 true（其余保持 queued，不排队消费），执行结果与
// Loop 路径一致（本地 repo → waiting_review）。
func TestRunOnce(t *testing.T) {
	e := newRunnerEnv(t)
	repo := e.mustRepo(t, e.fx.work) // 本地路径 repo，免推送
	ctx := context.Background()

	// 空库：无任务，false。
	if e.r.RunOnce(ctx) {
		t.Fatal("空库 RunOnce 应返回 false")
	}

	// 两条 queued：单轮只消费第一条，第二条保持 queued。
	p1 := e.mustPipeline(t, repo.ID)
	p2 := e.mustPipeline(t, repo.ID)
	if !e.r.RunOnce(ctx) {
		t.Fatal("有 queued 时 RunOnce 应返回 true")
	}
	got, err := e.st.GetPipeline(p1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "waiting_review" {
		t.Fatalf("p1 状态 = %q, want waiting_review", got.Status)
	}
	rest, err := e.st.GetPipeline(p2.ID)
	if err != nil {
		t.Fatal(err)
	}
	if rest.Status != "queued" {
		t.Fatalf("p2 状态 = %q, want queued（单轮不连续消费）", rest.Status)
	}

	// 再各跑一轮：消费第二条，之后空转 false。
	if !e.r.RunOnce(ctx) {
		t.Fatal("第二条 queued 应被认领")
	}
	if e.r.RunOnce(ctx) {
		t.Fatal("消费完毕后 RunOnce 应返回 false")
	}
}

// TestRunnerLocalRepoNoPush：本地路径 repo（非远端 URL）→ 不推送（Pushed=false）
// 但完整走到 waiting_review，且不回写 local_path。
func TestRunnerLocalRepoNoPush(t *testing.T) {
	e := newRunnerEnv(t)
	repo := e.mustRepo(t, e.fx.work) // 本地工作副本路径，无 .git 后缀 → 本地 repo
	p := e.mustPipeline(t, repo.ID)

	if err := e.r.runOne(context.Background(), p); err != nil {
		t.Fatalf("runOne: %v", err)
	}

	got, err := e.st.GetPipeline(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "waiting_review" {
		t.Errorf("Status = %q, want waiting_review", got.Status)
	}
	if got.Pushed {
		t.Error("Pushed = true, want false（本地 repo 跳过推送）")
	}
	if strings.TrimSpace(got.DiffStat) == "" {
		t.Error("DiffStat 为空")
	}
	repo2, err := e.st.GetRepo(repo.ID)
	if err != nil {
		t.Fatal(err)
	}
	if repo2.LocalPath != "" {
		t.Errorf("本地 repo 不应回写 local_path, got %q", repo2.LocalPath)
	}
	if !hasText(eventTexts(e.events(t, p.ID), "system"), "等待人工审核") {
		t.Error("system 通道缺 reporting 收尾事件")
	}

	// 用户仓库的本地 git 配置未被改写(T7 review Important-2):identity 走
	// 提交时 -c 命令级注入,linked worktree 的 git config 不落共享配置。
	for _, cfg := range [][2]string{{"user.name", "Sentia Test"}, {"user.email", "test@sentia.local"}} {
		got := strings.TrimSpace(runTestGit(t, e.fx.work, "config", "--local", cfg[0]))
		if got != cfg[1] {
			t.Errorf("用户 repo %s 被改写为 %q, want 保持 %q", cfg[0], got, cfg[1])
		}
	}
	// 快照提交的作者即命令级注入的 sentia-agent 身份。
	wtDir := filepath.Join(e.dataDir, "agent", "worktrees", strconv.FormatInt(p.ID, 10))
	for _, who := range [][2]string{{"--format=%an", "sentia-agent"}, {"--format=%ae", "agent@sentia.local"}} {
		got := strings.TrimSpace(runTestGit(t, wtDir, "log", "-1", who[0]))
		if got != who[1] {
			t.Errorf("快照提交作者(%s)= %q, want %q", who[0], got, who[1])
		}
	}
}

// TestRunnerPauseDuringReporting：pause 落在 reporting 窗口(RunTests 之后、
// waiting_review 终态写之前)时,runner 终态写前复查状态——不覆盖 API 已写
// 的 paused,发 system 事件后按 interrupted 语义退出(reporting 前段已完成的
// 推送/统计保留)。
func TestRunnerPauseDuringReporting(t *testing.T) {
	e := newRunnerEnv(t)
	repo := e.mustRepo(t, e.fx.remote)
	p := e.mustPipeline(t, repo.ID)
	// runner 推进到 reporting 的瞬间,模拟 API 并发把管道置 paused。
	e.st.pauseBeforeStatus = "reporting"

	if err := e.r.runOne(context.Background(), p); err != nil {
		t.Fatalf("runOne = %v, want nil(paused 退出按 interrupted 语义)", err)
	}

	got, err := e.st.GetPipeline(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "paused" {
		t.Errorf("Status = %q, want paused(waiting_review 不得覆盖 API 已写的暂停态)", got.Status)
	}
	if !got.Pushed || strings.TrimSpace(got.DiffStat) == "" {
		t.Errorf("reporting 前段结果丢失: Pushed=%v DiffStat=%q", got.Pushed, got.DiffStat)
	}
	if !hasText(eventTexts(e.events(t, p.ID), "system"), "暂停") {
		t.Error("system 通道缺中断说明事件")
	}
	if hasText(eventTexts(e.events(t, p.ID), "system"), "等待人工审核") {
		t.Error("paused 退出不应发 reporting 收尾事件")
	}
}

// TestRunnerExecutorError：Fake 执行器报错 → 状态 failed、Error 非空含原因、
// system 事件记录错误、执行器被调用过一次。
func TestRunnerExecutorError(t *testing.T) {
	e := newRunnerEnv(t)
	e.fake.Err = fmt.Errorf("cli 进程崩溃")
	repo := e.mustRepo(t, e.fx.remote)
	p := e.mustPipeline(t, repo.ID)

	if err := e.r.runOne(context.Background(), p); err == nil {
		t.Fatal("runOne = nil error, want 执行错误")
	}

	got, err := e.st.GetPipeline(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "failed" {
		t.Errorf("Status = %q, want failed", got.Status)
	}
	if got.Stage != "coding" {
		t.Errorf("Stage = %q, want coding（错误发生在 coding 阶段）", got.Stage)
	}
	if !strings.Contains(got.Error, "cli 进程崩溃") {
		t.Errorf("Error = %q, want 含执行器错误原因", got.Error)
	}
	if len(e.fake.Inputs) != 1 {
		t.Fatalf("FakeExecutor.Run 调用 %d 次, want 1", len(e.fake.Inputs))
	}
	if !hasText(eventTexts(e.events(t, p.ID), "system"), "cli 进程崩溃") {
		t.Error("system 通道缺错误事件")
	}
}

// TestRunnerUnavailableExecutor：执行器不可用 → 认领后立即 failed（原因进
// Error）、不创建 worktree、Run 从未被调用。
func TestRunnerUnavailableExecutor(t *testing.T) {
	e := newRunnerEnv(t)
	e.fake.UnavailReason = "claude CLI 不在 PATH"
	repo := e.mustRepo(t, e.fx.remote)
	p := e.mustPipeline(t, repo.ID)

	if err := e.r.runOne(context.Background(), p); err == nil {
		t.Fatal("runOne = nil error, want 执行器不可用错误")
	}

	got, err := e.st.GetPipeline(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "failed" {
		t.Errorf("Status = %q, want failed", got.Status)
	}
	if !strings.Contains(got.Error, "claude CLI 不在 PATH") {
		t.Errorf("Error = %q, want 含不可用原因", got.Error)
	}
	if len(e.fake.Inputs) != 0 {
		t.Errorf("FakeExecutor.Run 被调用 %d 次, want 0", len(e.fake.Inputs))
	}
	wtDir := filepath.Join(e.dataDir, "agent", "worktrees", strconv.FormatInt(p.ID, 10))
	if _, err := os.Stat(wtDir); !os.IsNotExist(err) {
		t.Errorf("不可用执行器不应创建 worktree: %v", err)
	}
	if !hasText(eventTexts(e.events(t, p.ID), "system"), "claude CLI 不在 PATH") {
		t.Error("system 通道缺不可用原因事件")
	}
}

// TestRunnerResumeReusesWorktree（C1 终审）：跑到 coding 后被置 paused →
// resume（paused→queued）→ 再 runOne 复用既有 worktree 目录成功——此前
// AddWorktree 对已存在目录直接报错，重下发必炸。断言：目录全程保留、两轮
// 执行器输入的 Worktree 相同、第二轮 dispatch 事件标记 worktree_reused、
// 最终 waiting_review。
func TestRunnerResumeReusesWorktree(t *testing.T) {
	e := newRunnerEnv(t)
	repo := e.mustRepo(t, e.fx.remote)
	p := e.mustPipeline(t, repo.ID)
	// runner 推进到 coding 的瞬间模拟 API 把管道翻成 paused。
	e.st.pauseBeforeStatus = "coding"

	// 第一轮：dispatching 正常建 worktree，coding 中途 paused，按
	// interrupted 语义退出（nil error，不覆盖 paused）。
	if err := e.r.runOne(context.Background(), p); err != nil {
		t.Fatalf("runOne #1 = %v, want nil（paused 退出按 interrupted 语义）", err)
	}
	got, err := e.st.GetPipeline(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "paused" {
		t.Fatalf("第一轮后 Status = %q, want paused", got.Status)
	}
	wtDir := filepath.Join(e.dataDir, "agent", "worktrees", strconv.FormatInt(p.ID, 10))
	if fi, serr := os.Stat(wtDir); serr != nil || !fi.IsDir() {
		t.Fatalf("paused 后 worktree 应保留: %v", serr)
	}
	if len(e.fake.Inputs) != 1 {
		t.Fatalf("第一轮 FakeExecutor.Run 调用 %d 次, want 1", len(e.fake.Inputs))
	}
	if n := dispatchReuseCount(t, e, p.ID); n != 0 {
		t.Errorf("首轮 dispatch 不应标记复用, got %d", n)
	}

	// resume：paused→queued（镜像 store.ResumePipelineToQueued，session 保留）。
	if err := e.st.db.Model(&model.AgentPipeline{}).Where("id = ?", p.ID).
		Updates(map[string]any{"status": "queued", "stage": "dispatching"}).Error; err != nil {
		t.Fatal(err)
	}
	p2, err := e.st.ClaimPipeline("runner-test")
	if err != nil {
		t.Fatal(err)
	}
	if p2 == nil || p2.ID != p.ID {
		t.Fatalf("resume 后应认领同一条管道, got %+v", p2)
	}

	// 第二轮：worktree 目录已存在 → 复用（不 AddWorktree、不检出基线），
	// 快照重写幂等，跑通全流程。
	if err := e.r.runOne(context.Background(), p2); err != nil {
		t.Fatalf("runOne #2（resume 复用 worktree）: %v", err)
	}
	got, err = e.st.GetPipeline(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "waiting_review" {
		t.Errorf("第二轮后 Status = %q, want waiting_review", got.Status)
	}
	if len(e.fake.Inputs) != 2 {
		t.Fatalf("FakeExecutor.Run 调用 %d 次, want 2", len(e.fake.Inputs))
	}
	for i, in := range e.fake.Inputs {
		if in.Worktree != wtDir {
			t.Errorf("第 %d 轮 ExecInput.Worktree = %q, want 复用 %q", i+1, in.Worktree, wtDir)
		}
	}
	// resume 会话：第二轮携带第一轮记录的 session_id。
	if got.SessionID == "" {
		t.Error("resume 轮 SessionID 为空（应续跑会话）")
	}
	if n := dispatchReuseCount(t, e, p.ID); n != 1 {
		t.Errorf("第二轮 dispatch 应恰有一条 worktree_reused 事件, got %d", n)
	}
}

// TestRunnerRetryAfterCodingFailure（C1 终审）：coding 失败 → failed（worktree
// 保留，ADR 0005 语义）→ retry（failed→queued，全新执行）→ 重跑成功复用同一
// worktree 目录。此前 AddWorktree 对已存在目录报错，retry 必炸。
func TestRunnerRetryAfterCodingFailure(t *testing.T) {
	e := newRunnerEnv(t)
	e.fake.Err = fmt.Errorf("cli 进程崩溃")
	repo := e.mustRepo(t, e.fx.remote)
	p := e.mustPipeline(t, repo.ID)

	// 第一轮：coding 阶段执行器报错 → failed，worktree 保留。
	if err := e.r.runOne(context.Background(), p); err == nil {
		t.Fatal("runOne #1 应返回执行错误")
	}
	got, err := e.st.GetPipeline(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "failed" || got.Stage != "coding" {
		t.Fatalf("第一轮后 = %s/%s, want failed/coding", got.Status, got.Stage)
	}
	wtDir := filepath.Join(e.dataDir, "agent", "worktrees", strconv.FormatInt(p.ID, 10))
	if fi, serr := os.Stat(wtDir); serr != nil || !fi.IsDir() {
		t.Fatalf("failed 后 worktree 应保留: %v", serr)
	}

	// retry：failed→queued（镜像 store.ResumePipelineToQueued：清 session、
	// 清 error/finished_at 残留），执行器恢复健康后重跑。
	e.fake.Err = nil
	if err := e.st.db.Model(&model.AgentPipeline{}).Where("id = ?", p.ID).
		Updates(map[string]any{"status": "queued", "stage": "dispatching", "session_id": ""}).Error; err != nil {
		t.Fatal(err)
	}
	p2, err := e.st.ClaimPipeline("runner-test")
	if err != nil || p2 == nil || p2.ID != p.ID {
		t.Fatalf("retry 后应认领同一条管道: %v %+v", err, p2)
	}
	if err := e.r.runOne(context.Background(), p2); err != nil {
		t.Fatalf("runOne #2（retry 复用 worktree）: %v", err)
	}
	got, err = e.st.GetPipeline(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "waiting_review" {
		t.Errorf("重跑后 Status = %q, want waiting_review", got.Status)
	}
	if !got.Pushed {
		t.Error("重跑后 Pushed = false, want true（远端 fixture 应推送）")
	}
	if len(e.fake.Inputs) != 2 || e.fake.Inputs[0].Worktree != wtDir || e.fake.Inputs[1].Worktree != wtDir {
		t.Errorf("两轮执行的 Worktree 应同为 %q: %+v", wtDir, e.fake.Inputs)
	}
	if n := dispatchReuseCount(t, e, p.ID); n != 1 {
		t.Errorf("retry 轮 dispatch 应恰有一条 worktree_reused 事件, got %d", n)
	}
	// 远端 bare 已收到任务分支（重跑的推送路径走通）。
	runTestGit(t, e.fx.remote, "rev-parse", "--verify", "refs/heads/"+p.BranchName)
}
