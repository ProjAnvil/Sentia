// runner_test.go: tests for the Runner orchestration core (SPEC-AE T7). All use FakeExecutor +
// a temp SQLite fake store (fakeRunStore, method semantics mirroring the internal/store production implementation) +
// a local git fixture (bare remote + cloned working copy, reusing worktree_test.go).
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	_ "github.com/ncruces/go-sqlite3/driver" // Register the sqlite3 driver
	_ "github.com/ncruces/go-sqlite3/embed"  // Embed the SQLite WASM binary
	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"sentia/internal/model"
	"sentia/internal/secrets"
)

// ---------- Fake store: DB-backed test implementation of RunStore ----------

// fakeRunStore implements RunStore on a temp SQLite, method semantics mirroring the internal/store production
// implementation (ClaimPipeline uses the same atomic conditional UPDATE...RETURNING, UpdatePipelineStatus
// writes finished_at on terminal states, AppendEvent does max(seq)+1 within the pipeline). store.Open is unusable in the
// test binary due to the vec0 migration and Store fields are unexported, so runner dependencies are injected via the RunStore interface.
type fakeRunStore struct {
	db *gorm.DB

	// ops records the relative order of key write operations ("session:<id>" / "event:<channel>"),
	// for timing assertions like "the session is persisted before Run returns" (read after runOne returns, no concurrency).
	ops []string
	// When pauseBeforeStatus is non-empty: after that status's state update is persisted, flip the pipeline to
	// paused (simulating the API's PausePipeline landing exactly after the runner advanced to that stage,
	// one-shot trigger). Covers the reporting-window race "after the last ctx perception point".
	pauseBeforeStatus string
	// settings backs GetSetting (the effective storage-root resolution reads storage.dataDir).
	settings map[string]string
}

// op appends one ordering record.
func (f *fakeRunStore) op(s string) {
	f.ops = append(f.ops, s)
}

// openRunnerStore builds a temp DB and AutoMigrates the tables the runner touches; WAL + busy_timeout
// support TestClaimRace's concurrent claims.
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
		&model.AgentPipelineEvent{}, &model.PluginItem{}, &model.PluginRegistry{},
		&model.Defect{}, &model.DefectEvent{}); err != nil {
		t.Fatal(err)
	}
	return &fakeRunStore{db: db, settings: map[string]string{}}
}

// fakeTerminal: the terminal-status set (consistent with store.pipelineTerminalStatuses).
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
		if err := tx.Raw(`UPDATE app_agent_pipelines
			SET status='dispatching', stage='dispatching', started_at=?, heartbeat_at=?
			WHERE id = (SELECT id FROM app_agent_pipelines WHERE status='queued' ORDER BY id LIMIT 1)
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
		f.pauseBeforeStatus = "" // one-shot trigger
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

// UpsertAutoDefect mirrors the production store semantics (dedup key, create/verified-reopen/no-op rules)
// so runner-level linkage assertions run against the same behavior; see store.UpsertAutoDefect for the rules.
func (f *fakeRunStore) UpsertAutoDefect(runID, caseID int64, title, description, preconditions, steps, expected string) error {
	now := time.Now().UTC()
	q := f.db.Model(&model.Defect{}).Where("pipeline_run_id = ?", runID)
	if caseID > 0 {
		q = q.Where("test_case_id = ?", caseID)
	} else {
		q = q.Where("test_case_id = 0 AND title = ?", title)
	}
	var existing model.Defect
	err := q.First(&existing).Error
	switch {
	case err == nil:
		if existing.Status != "verified" {
			return nil
		}
		return f.db.Transaction(func(tx *gorm.DB) error {
			if err := tx.Model(&model.Defect{}).Where("id = ?", existing.ID).
				Updates(map[string]any{"status": "open", "updated_at": now}).Error; err != nil {
				return err
			}
			return tx.Create(&model.DefectEvent{
				DefectID: existing.ID, FromStatus: "verified", ToStatus: "open", Actor: "system", At: now,
			}).Error
		})
	case errors.Is(err, gorm.ErrRecordNotFound):
		var p model.AgentPipeline
		if err := f.db.First(&p, runID).Error; err != nil {
			return err
		}
		d := &model.Defect{
			Title: title, Severity: "major", Status: "open", Source: "pipeline",
			FeatureID: p.FeatureID, RepoID: p.RepoID,
			Description: description, Preconditions: preconditions, Steps: steps, Expected: expected,
			PipelineRunID: runID, TestCaseID: caseID, CreatedBy: "system",
			CreatedAt: now, UpdatedAt: now,
		}
		return f.db.Transaction(func(tx *gorm.DB) error {
			if err := tx.Create(d).Error; err != nil {
				return err
			}
			return tx.Create(&model.DefectEvent{
				DefectID: d.ID, FromStatus: "", ToStatus: "open", Actor: "system", At: now,
			}).Error
		})
	default:
		return err
	}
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

// settings is the fake's settings surface (RunStore.GetSetting): an in-memory map, empty
// string when unset — mirroring store.GetSetting's plain read semantics.
func (f *fakeRunStore) GetSetting(key string) string {
	return f.settings[key]
}

func (f *fakeRunStore) TerminalPipelineIDsBefore(cutoff time.Time, limit int) ([]int64, error) {
	ids := []int64{}
	err := f.db.Model(&model.AgentPipeline{}).
		Where("status IN ? AND finished_at < ?", []string{"success", "failed", "cancelled", "rejected"}, cutoff).
		Order("id").Limit(limit).Pluck("id", &ids).Error
	return ids, err
}

// ---------- Test environment assembly ----------

// runnerEnv aggregates the runner test environment: fake store + git fixture + FakeExecutor + Runner.
type runnerEnv struct {
	st      *fakeRunStore
	fx      *gitFixture
	fake    *FakeExecutor
	r       *Runner
	dataDir string
	base    string // the fixture working copy's current branch (used as the pipeline BaseBranch)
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

// mustRepo inserts a repo record and returns it.
func (e *runnerEnv) mustRepo(t *testing.T, url string) *model.Repo {
	t.Helper()
	repo := &model.Repo{ProjectID: 1, Name: "fixture", URL: url, DefaultBranch: e.base}
	if err := e.st.db.Create(repo).Error; err != nil {
		t.Fatal(err)
	}
	return repo
}

// mustPipeline inserts a queued pipeline (snapshot fields complete) and returns it.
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

// events returns all pipeline events (ascending).
func (e *runnerEnv) events(t *testing.T, pipelineID int64) []model.AgentPipelineEvent {
	t.Helper()
	out := []model.AgentPipelineEvent{}
	if err := e.st.db.Where("pipeline_id = ?", pipelineID).Order("seq").Find(&out).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

// eventTexts decodes the events' payloads ({"text":...,"data":...}) into texts, filtered by channel
// (empty channel = all).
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

// hasText reports whether any entry in texts contains sub.
func hasText(texts []string, sub string) bool {
	for _, s := range texts {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// dispatchReuseCount counts the events on the dispatch channel marked worktree_reused=true
// (C1: when re-dispatch reuses an existing worktree the runner sets the flag in the snapshot-dispatch event).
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

// ---------- Tests ----------

// TestRunnerHappyPath: remote fixture repo (.git-suffixed bare) → runOne completes the whole flow,
// status reaches waiting_review, session recorded, DiffStat non-empty containing snapshot files, branch pushed,
// correct executor input, events covering all channels and ordered by stage.
func TestRunnerHappyPath(t *testing.T) {
	e := newRunnerEnv(t)
	repo := e.mustRepo(t, e.fx.remote) // bare remote path, .git suffix → treated as remote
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

	// The bare remote has received the task branch.
	runTestGit(t, e.fx.remote, "rev-parse", "--verify", "refs/heads/"+p.BranchName)

	// The repo has been cloned and local_path written back.
	repo2, err := e.st.GetRepo(repo.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantClone := filepath.Join(e.dataDir, "repos", strconv.FormatInt(repo.ID, 10))
	if repo2.LocalPath != wantClone {
		t.Errorf("repo.LocalPath = %q, want %q", repo2.LocalPath, wantClone)
	}

	// Executor input: worktree path, prompt content, no plugins, budget passed through, non-resumed session.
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
	// Snapshot files written into the worktree and committed.
	for _, f := range []string{"sentia/spec-v3.md", "sentia/plan.md"} {
		if _, err := os.Stat(filepath.Join(in.Worktree, f)); err != nil {
			t.Errorf("worktree 缺 %s: %v", f, err)
		}
	}

	// Session persisted immediately (T7 review Important-3): executor Run persists via OnSession the moment it
	// starts, earlier than any agent event (bridged out by OnEvent during Run), i.e. earlier than Run returns.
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

	// Events: all channels present, seq consecutively increasing from 1 within the pipeline, ordered by stage.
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
	// Stage ordering: first dispatch event < first agent event < test event < finalizing system event.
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

// TestClaimRace: 5 goroutines concurrently ClaimPipeline; the single queued pipeline is claimed exactly once.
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

// TestRunOnce: single-round semantics of --once mode — an empty store returns false; with queued present it claims and
// executes exactly one then returns true (the rest stay queued, not consumed as a queue), and the execution result is
// consistent with the Loop path (local repo → waiting_review).
func TestRunOnce(t *testing.T) {
	e := newRunnerEnv(t)
	repo := e.mustRepo(t, e.fx.work) // local-path repo, no push needed
	ctx := context.Background()

	// Empty store: no tasks, false.
	if e.r.RunOnce(ctx) {
		t.Fatal("空库 RunOnce 应返回 false")
	}

	// Two queued: a single round consumes only the first; the second stays queued.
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

	// Run one more round each: consumes the second, then idles with false.
	if !e.r.RunOnce(ctx) {
		t.Fatal("第二条 queued 应被认领")
	}
	if e.r.RunOnce(ctx) {
		t.Fatal("消费完毕后 RunOnce 应返回 false")
	}
}

// TestRunnerLocalRepoNoPush: a local-path repo (not a remote URL) → no push (Pushed=false)
// but the flow completes to waiting_review, and local_path is not written back.
func TestRunnerLocalRepoNoPush(t *testing.T) {
	e := newRunnerEnv(t)
	repo := e.mustRepo(t, e.fx.work) // local working-copy path, no .git suffix → local repo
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

	// The user repo's local git config is not rewritten (T7 review Important-2): identity goes
	// through per-invocation -c injection at commit time; a linked worktree's git config never lands in the shared config.
	for _, cfg := range [][2]string{{"user.name", "Sentia Test"}, {"user.email", "test@sentia.local"}} {
		got := strings.TrimSpace(runTestGit(t, e.fx.work, "config", "--local", cfg[0]))
		if got != cfg[1] {
			t.Errorf("用户 repo %s 被改写为 %q, want 保持 %q", cfg[0], got, cfg[1])
		}
	}
	// The snapshot commit's author is exactly the sentia-agent identity injected at the command level.
	wtDir := filepath.Join(e.dataDir, "agent", "worktrees", strconv.FormatInt(p.ID, 10))
	for _, who := range [][2]string{{"--format=%an", "sentia-agent"}, {"--format=%ae", "agent@sentia.local"}} {
		got := strings.TrimSpace(runTestGit(t, wtDir, "log", "-1", who[0]))
		if got != who[1] {
			t.Errorf("快照提交作者(%s)= %q, want %q", who[0], got, who[1])
		}
	}
}

// TestRunnerPauseDuringReporting: when pause lands inside the reporting window (after RunTests,
// before the waiting_review terminal-state write), the runner re-checks the status before the terminal write — it does not overwrite the API-written
// paused, emits a system event and exits with interrupted semantics (the push/stats already completed in the earlier
// reporting phase are preserved).
func TestRunnerPauseDuringReporting(t *testing.T) {
	e := newRunnerEnv(t)
	repo := e.mustRepo(t, e.fx.remote)
	p := e.mustPipeline(t, repo.ID)
	// At the instant the runner advances to reporting, simulate the API concurrently setting the pipeline to paused.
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

// TestRunnerExecutorError: the Fake executor errors → status failed, Error non-empty with the cause,
// a system event records the error, and the executor was called exactly once.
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

// TestRunnerUnavailableExecutor: executor unavailable → fails immediately after claiming (cause goes into
// Error), no worktree created, Run never called.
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

// TestRunnerResumeReusesWorktree (C1 final review): runs to coding then is set to paused →
// resume (paused→queued) → the next runOne successfully reuses the existing worktree directory — previously
// AddWorktree errored outright on an existing directory, so re-dispatch always blew up. Assertions: the directory survives throughout, both rounds'
// executor inputs share the same Worktree, the second round's dispatch event is marked worktree_reused,
// and the final status is waiting_review.
func TestRunnerResumeReusesWorktree(t *testing.T) {
	e := newRunnerEnv(t)
	repo := e.mustRepo(t, e.fx.remote)
	p := e.mustPipeline(t, repo.ID)
	// At the instant the runner advances to coding, simulate the API flipping the pipeline to paused.
	e.st.pauseBeforeStatus = "coding"

	// Round 1: dispatching builds the worktree normally; paused mid-coding; exits with
	// interrupted semantics (nil error, does not overwrite paused).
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

	// resume: paused→queued (mirroring store.ResumePipelineToQueued, session kept).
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

	// Round 2: the worktree directory already exists → reused (no AddWorktree, no baseline checkout),
	// snapshot rewrite is idempotent, and the full flow completes.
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
	// resume session: round 2 carries round 1's recorded session_id.
	if got.SessionID == "" {
		t.Error("resume 轮 SessionID 为空（应续跑会话）")
	}
	if n := dispatchReuseCount(t, e, p.ID); n != 1 {
		t.Errorf("第二轮 dispatch 应恰有一条 worktree_reused 事件, got %d", n)
	}
}

// TestRunnerRetryAfterCodingFailure (C1 final review): coding fails → failed (worktree
// kept, ADR 0005 semantics) → retry (failed→queued, fresh execution) → the re-run succeeds reusing the same
// worktree directory. Previously AddWorktree errored on an existing directory, so retry always blew up.
func TestRunnerRetryAfterCodingFailure(t *testing.T) {
	e := newRunnerEnv(t)
	e.fake.Err = fmt.Errorf("cli 进程崩溃")
	repo := e.mustRepo(t, e.fx.remote)
	p := e.mustPipeline(t, repo.ID)

	// Round 1: the executor errors in the coding stage → failed, worktree kept.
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

	// retry: failed→queued (mirroring store.ResumePipelineToQueued: clears session,
	// clears error/finished_at residuals); after the executor recovers, re-run.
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
	// The bare remote has received the task branch (the re-run's push path works).
	runTestGit(t, e.fx.remote, "rev-parse", "--verify", "refs/heads/"+p.BranchName)
}

// TestLinkAutoDefects: the testing-stage linkage hook upserts one defect per failing case (pass/skip
// ignored), dedups on same-run replay, reopens a verified defect, and never panics on a nil report —
// asserted through the fake store's defects/defect_events rows (production semantics mirrored there).
func TestLinkAutoDefects(t *testing.T) {
	st := openRunnerStore(t)
	p := &model.AgentPipeline{
		FeatureID: 42, RepoID: 7, SpecVersion: 1, SpecSnapshot: "s", PlanSnapshot: "p",
		PluginSnapshot: "[]", BaseBranch: "main", BranchName: "b", Executor: "fake",
		Status: "testing", Stage: "testing", CreatedBy: "tester",
	}
	if err := st.db.Create(p).Error; err != nil {
		t.Fatal(err)
	}
	r := &Runner{St: st}
	report := &TestReport{Cmd: "go test ./... -json", Cases: []TestCase{
		{Name: "TestA", Result: "fail", Duration: "1s"},
		{Name: "TestB", Result: "pass", Duration: "0.1s"},
		{Name: "TestC", Result: "skip", Duration: "0s"},
		{Name: "TestD", Result: "fail", Duration: "2s"},
	}}

	r.linkAutoDefects(p, report)
	defects := []model.Defect{}
	if err := st.db.Order("id").Find(&defects).Error; err != nil {
		t.Fatal(err)
	}
	if len(defects) != 2 {
		t.Fatalf("2 个失败用例应各建 1 条缺陷, got %d", len(defects))
	}
	for _, d := range defects {
		if d.Source != "pipeline" || d.Severity != "major" || d.Status != "open" || d.CreatedBy != "system" {
			t.Fatalf("自动缺陷默认字段错误: %+v", d)
		}
		if d.FeatureID != 42 || d.RepoID != 7 || d.PipelineRunID != p.ID {
			t.Fatalf("feature/repo/run 投影错误: %+v", d)
		}
	}
	if defects[0].Title != "[自动] 用例 TestA 失败" || defects[1].Title != "[自动] 用例 TestD 失败" {
		t.Fatalf("标题应取自用例名: %q / %q", defects[0].Title, defects[1].Title)
	}

	// Summary event counts only successful upserts: both failing cases linked -> exactly one
	// test-channel event carrying the count.
	sumEvs := []model.AgentPipelineEvent{}
	if err := st.db.Where("pipeline_id = ? AND channel = ?", p.ID, "test").
		Order("seq").Find(&sumEvs).Error; err != nil {
		t.Fatal(err)
	}
	if len(sumEvs) != 1 || !strings.Contains(sumEvs[0].Payload, "已自动联动缺陷 2 条") {
		t.Fatalf("联动汇总事件应恰一条且计数为成功数: %+v", sumEvs)
	}

	// Same-run replay: no new rows, no new events.
	r.linkAutoDefects(p, report)
	var n int64
	if err := st.db.Model(&model.Defect{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("同 run 重放不应新建缺陷, got %d", n)
	}

	// A verified defect of the same case is reopened by the next fail.
	if err := st.db.Model(&model.Defect{}).Where("id = ?", defects[0].ID).
		Update("status", "verified").Error; err != nil {
		t.Fatal(err)
	}
	r.linkAutoDefects(p, report)
	var reopened model.Defect
	if err := st.db.First(&reopened, defects[0].ID).Error; err != nil {
		t.Fatal(err)
	}
	if reopened.Status != "open" {
		t.Fatalf("verified 重开失败: %q", reopened.Status)
	}
	evs := []model.DefectEvent{}
	if err := st.db.Where("defect_id = ?", defects[0].ID).Order("id").Find(&evs).Error; err != nil {
		t.Fatal(err)
	}
	if len(evs) != 2 || evs[1].FromStatus != "verified" || evs[1].ToStatus != "open" || evs[1].Actor != "system" {
		t.Fatalf("重开事件错误: %+v", evs)
	}

	// Nil report (no test command path handled upstream) must not panic.
	r.linkAutoDefects(p, nil)
}

// TestLinkAutoDefectsFailureNoSummaryEvent: the summary event counts only successful upserts —
// when every linkage errors (here: the pipeline row is gone, so UpsertAutoDefect's create path
// cannot resolve the run), no defects land and no test-channel event is emitted.
func TestLinkAutoDefectsFailureNoSummaryEvent(t *testing.T) {
	st := openRunnerStore(t)
	p := &model.AgentPipeline{
		FeatureID: 42, RepoID: 7, SpecVersion: 1, SpecSnapshot: "s", PlanSnapshot: "p",
		PluginSnapshot: "[]", BaseBranch: "main", BranchName: "b", Executor: "fake",
		Status: "testing", Stage: "testing", CreatedBy: "tester",
	}
	if err := st.db.Create(p).Error; err != nil {
		t.Fatal(err)
	}
	// Remove the run row: every UpsertAutoDefect now fails its pipeline lookup.
	if err := st.db.Delete(&model.AgentPipeline{}, p.ID).Error; err != nil {
		t.Fatal(err)
	}
	r := &Runner{St: st}
	r.linkAutoDefects(p, &TestReport{Cmd: "go test ./... -json", Cases: []TestCase{
		{Name: "TestX", Result: "fail", Duration: "1s"},
		{Name: "TestY", Result: "fail", Duration: "1s"},
	}})
	var n int64
	if err := st.db.Model(&model.Defect{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("联动全部失败不应落数据, got %d", n)
	}
	if err := st.db.Model(&model.AgentPipelineEvent{}).
		Where("pipeline_id = ? AND channel = ?", p.ID, "test").Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("零成功联动不应发汇总事件, got %d", n)
	}
}

// TestSnapshotFilesEmitsOnChange: the heartbeat's workbench snapshot — a changed live
// change-set count emits exactly one system "files" event; an unchanged count emits
// nothing; a missing worktree reports -1 (keeps the last known count).
func TestSnapshotFilesEmitsOnChange(t *testing.T) {
	env := newRunnerEnv(t)
	p := &model.AgentPipeline{ID: 5, BaseBranch: env.base}

	// No worktree yet → -1, no events.
	last := -1
	if got := env.r.snapshotFiles(p, &last); got != -1 {
		t.Fatalf("snapshotFiles without worktree = %d, want -1", got)
	}
	if evs := eventTexts(env.events(t, p.ID), "system"); len(evs) != 0 {
		t.Fatalf("no worktree should emit nothing, got %v", evs)
	}

	// Real worktree with one uncommitted file → count 1, one event.
	dest := WorktreePath(env.dataDir, p.ID)
	if _, err := AddWorktree(env.fx.work, "sentia/wt-snap", dest); err != nil {
		t.Fatalf("AddWorktree: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dest, "new.go"), []byte("a\nb\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := env.r.snapshotFiles(p, &last); got != 1 {
		t.Fatalf("snapshotFiles = %d, want 1", got)
	}
	if evs := eventTexts(env.events(t, p.ID), "system"); len(evs) != 1 || evs[0] != "files" {
		t.Fatalf("want one system files event, got %v", evs)
	}

	// Unchanged count → no second event.
	if got := env.r.snapshotFiles(p, &last); got != 1 {
		t.Fatalf("second snapshotFiles = %d, want 1", got)
	}
	if evs := eventTexts(env.events(t, p.ID), "system"); len(evs) != 1 {
		t.Fatalf("unchanged count must not re-emit, got %d events", len(evs))
	}
}

// TestSweepWorktrees: terminal pipelines past the retention window lose their worktrees;
// recent-terminal and live ones keep theirs; retention 0 disables the sweep entirely.
func TestSweepWorktrees(t *testing.T) {
	env := newRunnerEnv(t)
	old := time.Now().UTC().AddDate(0, 0, -20) // past the default 14-day retention
	recent := time.Now().UTC().AddDate(0, 0, -1)
	mk := func(id int64, status string, finished *time.Time) {
		p := &model.AgentPipeline{ID: id, FeatureID: 1, RepoID: 1, BaseBranch: env.base,
			BranchName: fmt.Sprintf("sentia/wt-%d", id), Executor: "fake", Status: status}
		if finished != nil {
			p.FinishedAt = *finished
		}
		if err := env.st.db.Create(p).Error; err != nil {
			t.Fatal(err)
		}
		dest := WorktreePath(env.dataDir, id)
		if _, err := AddWorktree(env.fx.work, p.BranchName, dest); err != nil {
			t.Fatalf("AddWorktree %d: %v", id, err)
		}
	}
	mk(1, "success", &old)   // past retention → swept
	mk(2, "failed", &recent) // inside retention → kept
	mk(3, "coding", nil)     // live → never touched

	// Executor transcripts (woca pause/resume state) share the same retention.
	transcriptDir := ExecutorTranscriptDir(env.dataDir)
	if err := os.MkdirAll(transcriptDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{1, 2, 3} {
		if err := os.WriteFile(wocaTranscriptPath(transcriptDir, id), []byte("[]"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	env.r.sweepWorktrees()

	assertDir := func(id int64, want bool) {
		_, err := os.Stat(WorktreePath(env.dataDir, id))
		if want && err != nil {
			t.Fatalf("worktree %d should exist: %v", id, err)
		}
		if !want && err == nil {
			t.Fatalf("worktree %d should be swept", id)
		}
	}
	assertDir(1, false)
	assertDir(2, true)
	assertDir(3, true)

	assertTranscript := func(id int64, want bool) {
		_, err := os.Stat(wocaTranscriptPath(transcriptDir, id))
		if want && err != nil {
			t.Fatalf("transcript %d should exist: %v", id, err)
		}
		if !want && err == nil {
			t.Fatalf("transcript %d should be swept", id)
		}
	}
	assertTranscript(1, false)
	assertTranscript(2, true)
	assertTranscript(3, true)

	// retention 0 → nothing is ever removed (manual-inspection mode)
	env.st.settings["agent.worktree_retention_days"] = "0"
	mk(4, "cancelled", &old)
	env.r.sweepWorktrees()
	assertDir(4, true)
}
