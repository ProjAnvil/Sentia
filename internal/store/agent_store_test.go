// agent_store_test.go：流水线/事件/插件 store 方法与 spec 快照源（SPEC-AE T3）的测试。
package store

import (
	"errors"
	"strconv"
	"testing"
	"time"

	"sentia/internal/model"
)

// mustPipeline 建一条流水线（含 task 行），状态由调用方指定。
func mustPipeline(t *testing.T, s *Store, status string) *model.AgentPipeline {
	t.Helper()
	p := &model.AgentPipeline{
		FeatureID: 1, RepoID: 1, SpecVersion: 1,
		SpecSnapshot: "spec-全文", PlanSnapshot: "plan-全文", PluginSnapshot: "[]",
		BaseBranch: "main", BranchName: "sentia/feature-1-0", Executor: "claude",
		Status: status, Stage: "dispatching", CreatedBy: "tester",
	}
	if err := s.CreatePipeline(p); err != nil {
		t.Fatalf("CreatePipeline: %v", err)
	}
	return p
}

// TestAppendEventSeqMonotonic seq 管道内单调：同管道 1,2,3；跨管道各自从 1 起；
// ListEventsAfter(2) 只回第 3 条。
func TestAppendEventSeqMonotonic(t *testing.T) {
	s := openAgentStore(t)
	p1 := mustPipeline(t, s, "queued")
	p2 := mustPipeline(t, s, "queued")

	for i, want := range []int64{1, 2, 3} {
		seq, err := s.AppendEvent(p1.ID, "agent", `{"text":"step"}`)
		if err != nil {
			t.Fatalf("AppendEvent #%d: %v", i+1, err)
		}
		if seq != want {
			t.Fatalf("AppendEvent #%d seq = %d, want %d", i+1, seq, want)
		}
	}
	seq, err := s.AppendEvent(p2.ID, "system", "{}")
	if err != nil {
		t.Fatal(err)
	}
	if seq != 1 {
		t.Fatalf("跨管道 seq 应各自从 1 起, got %d", seq)
	}

	evts, err := s.ListEventsAfter(p1.ID, 2, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(evts) != 1 || evts[0].Seq != 3 || evts[0].Channel != "agent" {
		t.Fatalf("ListEventsAfter(2) 应只回第 3 条, got %+v", evts)
	}

	limited, err := s.ListEventsAfter(p1.ID, 0, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(limited) != 2 || limited[0].Seq != 1 || limited[1].Seq != 2 {
		t.Fatalf("limit=2 应回 seq 1,2, got %+v", limited)
	}
}

// TestClaimPipelineOnce 两次认领各得一条（id 升序），第三次无候选返回 (nil, nil)。
func TestClaimPipelineOnce(t *testing.T) {
	s := openAgentStore(t)
	p1 := mustPipeline(t, s, "queued")
	p2 := mustPipeline(t, s, "queued")
	mustPipeline(t, s, "success") // 非 queued 不参与认领

	first, err := s.ClaimPipeline("runner-1")
	if err != nil {
		t.Fatal(err)
	}
	if first == nil || first.ID != p1.ID {
		t.Fatalf("首次认领应得最小 id %d, got %+v", p1.ID, first)
	}
	if first.Status != "dispatching" || first.StartedAt.IsZero() {
		t.Fatalf("认领后应 dispatching 且 started_at 非零: %+v", first)
	}

	second, err := s.ClaimPipeline("runner-2")
	if err != nil {
		t.Fatal(err)
	}
	if second == nil || second.ID != p2.ID {
		t.Fatalf("第二次认领应得 %d, got %+v", p2.ID, second)
	}

	third, err := s.ClaimPipeline("runner-1")
	if err != nil {
		t.Fatal(err)
	}
	if third != nil {
		t.Fatalf("无候选应返回 nil, got %+v", third)
	}
}

// TestPipelineLifecycleStatus happy path：queued→dispatching→coding→testing→reporting
// →waiting_review→ReviewPipeline(true)→success 且 finished_at 非零；
// 空串字段不覆盖（stage 保留、Error 不误写）。
func TestPipelineLifecycleStatus(t *testing.T) {
	s := openAgentStore(t)
	db := s.DB()
	p := mustPipeline(t, s, "queued")
	if p.CreatedAt.IsZero() {
		t.Fatal("CreatePipeline 应写 created_at")
	}
	var taskN int64
	db.Model(&model.AgentPipelineTask{}).Where("pipeline_id = ?", p.ID).Count(&taskN)
	if taskN != 1 {
		t.Fatalf("CreatePipeline 应连同 task 行一起建, got %d 行", taskN)
	}

	claimed, err := s.ClaimPipeline("runner-1")
	if err != nil {
		t.Fatal(err)
	}
	if claimed == nil || claimed.ID != p.ID {
		t.Fatalf("认领应得本条流水线, got %+v", claimed)
	}

	for _, st := range []string{"coding", "testing", "reporting"} {
		if err := s.UpdatePipelineStatus(p.ID, st, st, ""); err != nil {
			t.Fatalf("UpdatePipelineStatus(%s): %v", st, err)
		}
	}
	if err := s.SetPipelineSession(p.ID, "sess-9"); err != nil {
		t.Fatal(err)
	}
	if err := s.TouchPipelineHeartbeat(p.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.SavePipelineResult(p.ID, `{"pass":1}`, `[{"path":"a.go","add":1,"del":0}]`, true); err != nil {
		t.Fatal(err)
	}

	// 空串不覆盖：stage 保持 reporting，error 保持空
	if err := s.UpdatePipelineStatus(p.ID, "waiting_review", "", ""); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetPipeline(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "waiting_review" || got.Stage != "reporting" || got.Error != "" {
		t.Fatalf("waiting_review 后 status/stage/error 不符: %+v", got)
	}
	if got.SessionID != "sess-9" || got.HeartbeatAt.IsZero() {
		t.Fatalf("session/heartbeat 未落库: %+v", got)
	}
	if got.TestReport != `{"pass":1}` || got.DiffStat == "" || !got.Pushed {
		t.Fatalf("SavePipelineResult 未落库: %+v", got)
	}

	// 审核通过：success + review 字段 + finished_at
	if err := s.ReviewPipeline(p.ID, true, "LGTM", "alice"); err != nil {
		t.Fatalf("ReviewPipeline(approve): %v", err)
	}
	got, err = s.GetPipeline(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "success" || got.FinishedAt.IsZero() {
		t.Fatalf("审核通过应 success 且 finished_at 非零: %+v", got)
	}
	if got.ReviewComment != "LGTM" || got.ReviewBy != "alice" {
		t.Fatalf("review 字段未落库: %+v", got)
	}
	// 已离开 waiting_review 再审核应报错
	if err := s.ReviewPipeline(p.ID, false, "重审", "bob"); err == nil {
		t.Fatal("非 waiting_review 再审核应报错")
	}

	// 驳回路径：waiting_review → rejected
	p2 := mustPipeline(t, s, "queued")
	if err := s.UpdatePipelineStatus(p2.ID, "waiting_review", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.ReviewPipeline(p2.ID, false, "方案不对", "bob"); err != nil {
		t.Fatal(err)
	}
	got2, err := s.GetPipeline(p2.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got2.Status != "rejected" || got2.FinishedAt.IsZero() || got2.ReviewBy != "bob" {
		t.Fatalf("驳回应 rejected + finished_at + review 字段: %+v", got2)
	}
}

// TestPipelinePauseResumeCancel 暂停仅运行态可、resume 回 queued、取消进终态且不可重复。
func TestPipelinePauseResumeCancel(t *testing.T) {
	s := openAgentStore(t)

	p := mustPipeline(t, s, "queued")
	if _, err := s.ClaimPipeline("runner-1"); err != nil {
		t.Fatal(err)
	}
	queued := mustPipeline(t, s, "queued")
	if err := s.PausePipeline(queued.ID); err == nil {
		t.Fatal("queued 态不可暂停")
	}

	if err := s.PausePipeline(p.ID); err != nil {
		t.Fatalf("运行中应可暂停: %v", err)
	}
	got, err := s.GetPipeline(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "paused" {
		t.Fatalf("暂停后 status = %q, want paused", got.Status)
	}
	if err := s.PausePipeline(p.ID); err == nil {
		t.Fatal("paused 态不可再暂停")
	}

	if err := s.ResumePipelineToQueued(p.ID); err != nil {
		t.Fatalf("resume: %v", err)
	}
	got, _ = s.GetPipeline(p.ID)
	if got.Status != "queued" {
		t.Fatalf("resume 后 status = %q, want queued", got.Status)
	}
	if err := s.ResumePipelineToQueued(p.ID); err == nil {
		t.Fatal("非 paused 态不可 resume")
	}

	again, err := s.ClaimPipeline("runner-1")
	if err != nil {
		t.Fatal(err)
	}
	if again == nil || again.ID != p.ID {
		t.Fatalf("resume 后应可再次认领, got %+v", again)
	}
	if err := s.CancelPipeline(p.ID); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	got, _ = s.GetPipeline(p.ID)
	if got.Status != "cancelled" || got.FinishedAt.IsZero() {
		t.Fatalf("取消应 cancelled + finished_at: %+v", got)
	}
	if err := s.CancelPipeline(p.ID); err == nil {
		t.Fatal("终态不可再取消")
	}
}

// TestPipelineRetrySessionSemantics T13 裁决：retry/resume 守卫放宽到 failed——
// paused→queued 保留 session_id（CLI 会话续跑），failed→queued 清空 session_id
// （全新执行），success 等其余状态仍被拒。
func TestPipelineRetrySessionSemantics(t *testing.T) {
	s := openAgentStore(t)

	// paused：resume/retry 保留 session_id
	pp := mustPipeline(t, s, "queued")
	if _, err := s.ClaimPipeline("runner-1"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetPipelineSession(pp.ID, "sess-paused"); err != nil {
		t.Fatal(err)
	}
	if err := s.PausePipeline(pp.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.ResumePipelineToQueued(pp.ID); err != nil {
		t.Fatalf("paused resume: %v", err)
	}
	got, err := s.GetPipeline(pp.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "queued" || got.Stage != "dispatching" {
		t.Fatalf("paused resume 后应 queued/dispatching: %+v", got)
	}
	if got.SessionID != "sess-paused" {
		t.Fatalf("paused resume 应保留 session_id, got %q", got.SessionID)
	}

	// failed：retry 清空 session_id
	pf := mustPipeline(t, s, "queued")
	if err := s.UpdatePipelineStatus(pf.ID, "failed", "coding", "boom"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetPipelineSession(pf.ID, "sess-failed"); err != nil {
		t.Fatal(err)
	}
	if err := s.ResumePipelineToQueued(pf.ID); err != nil {
		t.Fatalf("failed retry: %v", err)
	}
	got, err = s.GetPipeline(pf.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "queued" || got.Stage != "dispatching" {
		t.Fatalf("failed retry 后应 queued/dispatching: %+v", got)
	}
	if got.SessionID != "" {
		t.Fatalf("failed retry 应清空 session_id, got %q", got.SessionID)
	}

	// success：仍被拒
	ps := mustPipeline(t, s, "success")
	if err := s.ResumePipelineToQueued(ps.ID); err == nil {
		t.Fatal("success 态不可 resume/retry")
	}
}

// TestPipelineRetryClearsResidual（C1 终审 store 侧）：failed→retry 在清空
// session_id 的同时清掉上次失败的 error 与 finished_at 残留——否则看板
// failed_today 仍按旧 finished_at 计入当日失败、列表误报错误文案。
func TestPipelineRetryClearsResidual(t *testing.T) {
	s := openAgentStore(t)
	p := mustPipeline(t, s, "queued")
	if err := s.UpdatePipelineStatus(p.ID, "failed", "coding", "boom"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetPipelineSession(p.ID, "sess-old"); err != nil {
		t.Fatal(err)
	}
	if _, _, failedToday, _, err := s.PipelineSummaries(); err != nil || failedToday != 1 {
		t.Fatalf("retry 前 failed_today = %d (err %v), want 1", failedToday, err)
	}

	if err := s.ResumePipelineToQueued(p.ID); err != nil {
		t.Fatalf("failed retry: %v", err)
	}
	got, err := s.GetPipeline(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "queued" || got.Stage != "dispatching" {
		t.Fatalf("retry 后应 queued/dispatching: %+v", got)
	}
	if got.SessionID != "" {
		t.Errorf("retry 后 SessionID = %q, want 清空", got.SessionID)
	}
	if got.Error != "" {
		t.Errorf("retry 后 Error = %q, want 清空", got.Error)
	}
	if !got.FinishedAt.IsZero() {
		t.Errorf("retry 后 FinishedAt = %v, want 清空(NULL)", got.FinishedAt)
	}
	if _, _, failedToday, _, err := s.PipelineSummaries(); err != nil || failedToday != 0 {
		t.Fatalf("retry 后 failed_today = %d (err %v), want 0", failedToday, err)
	}
}

// TestStalePausePipelines（I2 终审）心跳超时 sweep：运行态四值且 heartbeat_at
// 早于阈值的行批量转 paused 并返回受影响行数；心跳新鲜的运行态、零值心跳
// （旧数据/从未起跳）、queued/paused/终态均不动。
func TestStalePausePipelines(t *testing.T) {
	s := openAgentStore(t)
	db := s.DB()
	mk := func(status string, hb time.Time) *model.AgentPipeline {
		p := mustPipeline(t, s, "queued")
		if err := db.Model(&model.AgentPipeline{}).Where("id = ?", p.ID).
			Updates(map[string]any{"status": status, "heartbeat_at": hb}).Error; err != nil {
			t.Fatal(err)
		}
		return p
	}
	old := time.Now().UTC().Add(-10 * time.Minute)
	stale1 := mk("coding", old)                          // 命中
	stale2 := mk("dispatching", old)                     // 命中
	freshRun := mk("testing", time.Now().UTC())          // 心跳新鲜,不动
	zeroHB := mk("reporting", time.Time{})               // 零值心跳(旧数据),不动
	pausedP := mk("paused", old)                         // 已暂停,不动
	failedP := mk("failed", old)                         // 终态,不动
	queuedP := mustPipeline(t, s, "queued")              // queued,不动

	n := s.StalePausePipelines(time.Now().UTC().Add(-90 * time.Second))
	if n != 2 {
		t.Fatalf("StalePausePipelines = %d, want 2", n)
	}
	for _, id := range []int64{stale1.ID, stale2.ID} {
		got, err := s.GetPipeline(id)
		if err != nil {
			t.Fatal(err)
		}
		if got.Status != "paused" {
			t.Errorf("流水线 %d 应被 sweep 为 paused, got %q", id, got.Status)
		}
	}
	for _, id := range []int64{freshRun.ID, zeroHB.ID, queuedP.ID, pausedP.ID, failedP.ID} {
		got, err := s.GetPipeline(id)
		if err != nil {
			t.Fatal(err)
		}
		if got.Status == "paused" && id != pausedP.ID {
			t.Errorf("流水线 %d 不应被 sweep, got %q", id, got.Status)
		}
	}
	// 幂等：再跑一遍无新命中。
	if n := s.StalePausePipelines(time.Now().UTC().Add(-90 * time.Second)); n != 0 {
		t.Errorf("重复 sweep 应无新命中, got %d", n)
	}
}

// TestHasActivePipelineForRepo（I3 终审）同 repo 运行中互斥判定：queued 与
// 运行态四值算活跃（多活跃时返回最新一条），waiting_review/paused/终态不算
// （paused 的现场由 resume 原流水线接续，不阻塞新建）；excludeID 排除自身；
// 其他 repo 不受影响。
func TestHasActivePipelineForRepo(t *testing.T) {
	s := openAgentStore(t)
	db := s.DB()
	mk := func(repoID int64, status string) *model.AgentPipeline {
		p := mustPipeline(t, s, "queued")
		if err := db.Model(&model.AgentPipeline{}).Where("id = ?", p.ID).
			Updates(map[string]any{"repo_id": repoID, "status": status}).Error; err != nil {
			t.Fatal(err)
		}
		return p
	}
	// repo 7：非活跃（waiting_review/paused/failed）+ 两条活跃（coding 早、queued 新）。
	mk(7, "waiting_review")
	mk(7, "paused")
	mk(7, "failed")
	activeOld := mk(7, "coding")
	activeNew := mk(7, "queued")
	// repo 8：仅终态。
	mk(8, "success")

	got, err := s.HasActivePipelineForRepo(7, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.ID != activeNew.ID {
		t.Fatalf("应返回 repo 7 最新活跃条 #%d, got %+v", activeNew.ID, got)
	}
	got, err = s.HasActivePipelineForRepo(7, activeNew.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.ID != activeOld.ID {
		t.Fatalf("exclude #%d 后应回落到 #%d, got %+v", activeNew.ID, activeOld.ID, got)
	}
	got, err = s.HasActivePipelineForRepo(8, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got != nil {
		t.Fatalf("repo 8 无活跃流水线, got %+v", got)
	}
	if _, err := s.HasActivePipelineForRepo(999, 0); err != nil {
		t.Fatalf("不存在 repo 查询应返回 (nil,nil), got %v", err)
	}
}

// TestPipelineSummariesCounts 汇总口径：running=dispatching/coding/testing/reporting、
// waiting_review 等审、failed_today/done_today 按当日（UTC）finished_at。
func TestPipelineSummariesCounts(t *testing.T) {
	s := openAgentStore(t)
	db := s.DB()

	// running ×2（dispatching + coding）
	dispatching := mustPipeline(t, s, "queued")
	claimed, err := s.ClaimPipeline("runner-1")
	if err != nil {
		t.Fatal(err)
	}
	if claimed == nil || claimed.ID != dispatching.ID || claimed.Status != "dispatching" {
		t.Fatalf("认领应得最小 id 且置 dispatching: %+v", claimed)
	}
	coding := mustPipeline(t, s, "queued")
	if err := s.UpdatePipelineStatus(coding.ID, "coding", "coding", ""); err != nil {
		t.Fatal(err)
	}
	// 等审 ×1
	waiting := mustPipeline(t, s, "queued")
	if err := s.UpdatePipelineStatus(waiting.ID, "waiting_review", "", ""); err != nil {
		t.Fatal(err)
	}
	// 今日 failed ×1（error 非空写入 + finished_at）
	failed := mustPipeline(t, s, "queued")
	if err := s.UpdatePipelineStatus(failed.ID, "failed", "", "boom"); err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetPipeline(failed.ID)
	if got.Error != "boom" || got.FinishedAt.IsZero() {
		t.Fatalf("failed 应写 error + finished_at: %+v", got)
	}
	// 今日 success ×1（走审核）
	done := mustPipeline(t, s, "queued")
	if err := s.UpdatePipelineStatus(done.ID, "waiting_review", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.ReviewPipeline(done.ID, true, "ok", "alice"); err != nil {
		t.Fatal(err)
	}
	// 往日 success（不应计入 done_today）
	old := mustPipeline(t, s, "queued")
	if err := s.UpdatePipelineStatus(old.ID, "waiting_review", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.ReviewPipeline(old.ID, true, "ok", "alice"); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`UPDATE agent_pipelines SET finished_at = '2020-01-02 03:04:05' WHERE id = ?`, old.ID).Error; err != nil {
		t.Fatal(err)
	}

	running, waitingReview, failedToday, doneToday, err := s.PipelineSummaries()
	if err != nil {
		t.Fatal(err)
	}
	if running != 2 || waitingReview != 1 || failedToday != 1 || doneToday != 1 {
		t.Fatalf("summaries = (%d,%d,%d,%d), want (2,1,1,1)",
			running, waitingReview, failedToday, doneToday)
	}

	list, err := s.ListPipelines(3, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 {
		t.Fatalf("ListPipelines(3) 应限 3 条, got %d", len(list))
	}
	full, err := s.ListPipelines(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(full) != 6 {
		t.Fatalf("ListPipelines(0) 默认应回全部 6 条, got %d", len(full))
	}
	big, err := s.ListPipelines(9999, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(big) != 6 {
		t.Fatalf("ListPipelines(9999) 应 clamp 到上限而非重置默认, got %d", len(big))
	}
	for i := 1; i < len(full); i++ {
		if full[i-1].ID < full[i].ID {
			t.Fatalf("ListPipelines 应按 id DESC: %+v", full)
		}
	}
	if _, err := s.GetPipeline(9999); err == nil {
		t.Fatal("GetPipeline 不存在应报错")
	}
}

// TestPipelineGuardStaleStatus 条件更新守卫：状态不符时拒绝（错误含当前状态）且零写入。
func TestPipelineGuardStaleStatus(t *testing.T) {
	s := openAgentStore(t)
	p := mustPipeline(t, s, "queued") // 非 waiting_review、非运行中、非 paused

	if err := s.ReviewPipeline(p.ID, true, "x", "y"); err == nil || !errors.Is(err, ErrPipelineStateInvalid) {
		t.Fatalf("Review 守卫应拒绝并说明状态不符, got %v", err)
	}
	if err := s.PausePipeline(p.ID); err == nil || !errors.Is(err, ErrPipelineStateInvalid) {
		t.Fatalf("Pause 守卫应拒绝并说明状态不符, got %v", err)
	}
	if err := s.ResumePipelineToQueued(p.ID); err == nil || !errors.Is(err, ErrPipelineStateInvalid) {
		t.Fatalf("Resume 守卫应拒绝并说明状态不符, got %v", err)
	}
	got, err := s.GetPipeline(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "queued" || got.FinishedAt.IsZero() == false || got.ReviewBy != "" || got.Stage != "dispatching" {
		t.Fatalf("守卫拒绝后不应有任何写入: %+v", got)
	}
	if err := s.ReviewPipeline(9999, true, "x", "y"); err == nil {
		t.Fatal("不存在的流水线审核应报错")
	}
}

// TestPluginStoreCRUD 注册表与插件清单：upsert 幂等、toggle、enabled 过滤、删除。
func TestPluginStoreCRUD(t *testing.T) {
	s := openAgentStore(t)

	r1 := &model.PluginRegistry{Name: "official", GitURL: "https://example.com/r/official", AddedBy: "admin"}
	r2 := &model.PluginRegistry{Name: "mirror", GitURL: "https://example.com/r/mirror", AddedBy: "admin"}
	if err := s.CreateRegistry(r1); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateRegistry(r2); err != nil {
		t.Fatal(err)
	}
	if r1.CreatedAt.IsZero() {
		t.Fatal("CreateRegistry 应写 created_at")
	}
	regs, err := s.ListRegistries()
	if err != nil {
		t.Fatal(err)
	}
	if len(regs) != 2 {
		t.Fatalf("ListRegistries = %d 条, want 2", len(regs))
	}
	if err := s.DeleteRegistry(r1.ID); err != nil {
		t.Fatal(err)
	}
	if regs, _ = s.ListRegistries(); len(regs) != 1 {
		t.Fatalf("删除后应剩 1 条, got %d", len(regs))
	}

	p1 := &model.PluginItem{Name: "sentia-doc", RegistryID: r2.ID, SourceType: "git",
		Version: "v1", Rev: "abc1", Enabled: true, InstalledBy: "admin"}
	if err := s.UpsertPlugin(p1); err != nil {
		t.Fatal(err)
	}
	if p1.ID == 0 || p1.CreatedAt.IsZero() {
		t.Fatalf("新建插件应回填 id/created_at: %+v", p1)
	}
	p2 := &model.PluginItem{Name: "sentia-doc", RegistryID: r2.ID, SourceType: "git",
		Version: "v2", Rev: "abc2", Enabled: true, InstalledBy: "admin"}
	if err := s.UpsertPlugin(p2); err != nil {
		t.Fatal(err)
	}
	if p2.ID != p1.ID {
		t.Fatalf("同名 upsert 应复用行: %d vs %d", p2.ID, p1.ID)
	}
	items, err := s.ListPlugins()
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Version != "v2" || items[0].Rev != "abc2" {
		t.Fatalf("upsert 后应更新版本/rev: %+v", items)
	}

	if err := s.UpsertPlugin(&model.PluginItem{Name: "other", SourceType: "local",
		Version: "v1", Enabled: false, InstalledBy: "admin"}); err != nil {
		t.Fatal(err)
	}
	enabled, err := s.EnabledPlugins()
	if err != nil {
		t.Fatal(err)
	}
	if len(enabled) != 1 || enabled[0].Name != "sentia-doc" {
		t.Fatalf("EnabledPlugins 应只含启用项: %+v", enabled)
	}
	if err := s.TogglePlugin(p1.ID, false); err != nil {
		t.Fatal(err)
	}
	if enabled, _ = s.EnabledPlugins(); len(enabled) != 0 {
		t.Fatalf("toggle 关闭后应无启用项, got %+v", enabled)
	}
	if err := s.DeletePlugin(p1.ID); err != nil {
		t.Fatal(err)
	}
	if items, _ = s.ListPlugins(); len(items) != 1 || items[0].Name != "other" {
		t.Fatalf("删除后应剩 other: %+v", items)
	}
}

// TestGetSpecVersion spec 快照源：按版本取原文与冻结位（legacy NULL 组）；分片
// 维度定位（同 feature 各分片版本号重合）见 spec_shards_test.go；最新 plan 复用既有 LatestPlan。
func TestGetSpecVersion(t *testing.T) {
	s := openAgentStore(t)
	db := s.DB()
	// specs/plans 是 raw 表（store.go rawTables），测试库手工建（含 P1 分片列）。
	if err := db.Exec(`CREATE TABLE IF NOT EXISTS specs (
	  id INTEGER PRIMARY KEY AUTOINCREMENT,
	  feature_id INTEGER NOT NULL,
	  system_requirement_id INTEGER,
	  content TEXT NOT NULL,
	  version INTEGER NOT NULL,
	  frozen INTEGER NOT NULL DEFAULT 0,
	  created_at TEXT NOT NULL)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`CREATE TABLE IF NOT EXISTS plans (
	  id INTEGER PRIMARY KEY AUTOINCREMENT,
	  feature_id INTEGER NOT NULL,
	  system_requirement_id INTEGER,
	  content TEXT NOT NULL,
	  version INTEGER NOT NULL,
	  created_at TEXT NOT NULL)`).Error; err != nil {
		t.Fatal(err)
	}
	specRows := []struct {
		fid     int64
		version int
		frozen  bool
	}{
		{1, 1, true}, {1, 2, false}, {2, 1, false},
	}
	for _, r := range specRows {
		if err := db.Exec(`INSERT INTO specs(feature_id, content, version, frozen, created_at) VALUES(?,?,?,?,?)`,
			r.fid, "spec-f"+strconv.FormatInt(r.fid, 10)+"-v"+strconv.Itoa(r.version),
			r.version, r.frozen, Now()).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Exec(`INSERT INTO plans(feature_id, content, version, created_at) VALUES(1,?,?,?)`,
		"plan-v1", 1, Now()).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO plans(feature_id, content, version, created_at) VALUES(1,?,?,?)`,
		"plan-v2", 2, Now()).Error; err != nil {
		t.Fatal(err)
	}

	content, frozen, err := s.GetSpecVersion(1, 0, 2)
	if err != nil {
		t.Fatal(err)
	}
	if content != "spec-f1-v2" || frozen {
		t.Fatalf("GetSpecVersion(1,0,2) = (%q,%v), want (spec-f1-v2,false)", content, frozen)
	}
	content, frozen, err = s.GetSpecVersion(1, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	if content != "spec-f1-v1" || !frozen {
		t.Fatalf("GetSpecVersion(1,0,1) = (%q,%v), want (spec-f1-v1,true)", content, frozen)
	}
	if _, _, err := s.GetSpecVersion(1, 0, 9); err == nil {
		t.Fatal("不存在的版本应报错")
	}

	// 计划快照源：LatestPlan 已存在（entities.go），此处断言语义满足快照需要。
	plan, err := s.LatestPlan(1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if plan != "plan-v2" {
		t.Fatalf("LatestPlan = %q, want plan-v2", plan)
	}
}
