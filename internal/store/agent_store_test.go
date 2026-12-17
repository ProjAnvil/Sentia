// agent_store_test.go: tests for the pipeline/event/plugin store methods and the spec snapshot source (SPEC-AE T3).
package store

import (
	"reflect"
	"errors"
	"strconv"
	"testing"
	"time"

	"sentia/internal/model"
)

// mustPipeline creates one pipeline (with its task row); the status is caller-specified.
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

// TestAppendEventSeqMonotonic: seq is monotonic within a pipeline: 1,2,3 in the same pipeline; each pipeline starts from 1;
// ListEventsAfter(2) returns only the 3rd event.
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
		t.Fatalf("seq should start from 1 per pipeline, got %d", seq)
	}

	evts, err := s.ListEventsAfter(p1.ID, 2, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(evts) != 1 || evts[0].Seq != 3 || evts[0].Channel != "agent" {
		t.Fatalf("ListEventsAfter(2) should return only the third event, got %+v", evts)
	}

	limited, err := s.ListEventsAfter(p1.ID, 0, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(limited) != 2 || limited[0].Seq != 1 || limited[1].Seq != 2 {
		t.Fatalf("limit=2 should return seq 1,2, got %+v", limited)
	}
}

// TestClaimPipelineOnce: two claims each get one row (id ascending); the third claim finds no candidate and returns (nil, nil).
func TestClaimPipelineOnce(t *testing.T) {
	s := openAgentStore(t)
	p1 := mustPipeline(t, s, "queued")
	p2 := mustPipeline(t, s, "queued")
	mustPipeline(t, s, "success") // Non-queued rows do not participate in claiming

	first, err := s.ClaimPipeline("runner-1")
	if err != nil {
		t.Fatal(err)
	}
	if first == nil || first.ID != p1.ID {
		t.Fatalf("first claim should get the smallest id %d, got %+v", p1.ID, first)
	}
	if first.Status != "dispatching" || first.StartedAt.IsZero() {
		t.Fatalf("after claim, should be dispatching with a nonzero started_at: %+v", first)
	}

	second, err := s.ClaimPipeline("runner-2")
	if err != nil {
		t.Fatal(err)
	}
	if second == nil || second.ID != p2.ID {
		t.Fatalf("second claim should get %d, got %+v", p2.ID, second)
	}

	third, err := s.ClaimPipeline("runner-1")
	if err != nil {
		t.Fatal(err)
	}
	if third != nil {
		t.Fatalf("no candidates should return nil, got %+v", third)
	}
}

// TestPipelineLifecycleStatus happy path: queued→dispatching→coding→testing→reporting
// →waiting_review→ReviewPipeline(true)→success with a non-zero finished_at;
// empty-string fields are not overwritten (stage preserved, Error not mistakenly written).
func TestPipelineLifecycleStatus(t *testing.T) {
	s := openAgentStore(t)
	db := s.DB()
	p := mustPipeline(t, s, "queued")
	if p.CreatedAt.IsZero() {
		t.Fatal("CreatePipeline should write created_at")
	}
	var taskN int64
	db.Model(&model.AgentPipelineTask{}).Where("pipeline_id = ?", p.ID).Count(&taskN)
	if taskN != 1 {
		t.Fatalf("CreatePipeline should create the task row too, got %d rows", taskN)
	}

	claimed, err := s.ClaimPipeline("runner-1")
	if err != nil {
		t.Fatal(err)
	}
	if claimed == nil || claimed.ID != p.ID {
		t.Fatalf("claim should get this pipeline, got %+v", claimed)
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

	// Empty string does not overwrite: stage stays reporting, error stays empty
	if err := s.UpdatePipelineStatus(p.ID, "waiting_review", "", ""); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetPipeline(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "waiting_review" || got.Stage != "reporting" || got.Error != "" {
		t.Fatalf("after waiting_review, status/stage/error mismatch: %+v", got)
	}
	if got.SessionID != "sess-9" || got.HeartbeatAt.IsZero() {
		t.Fatalf("session/heartbeat not persisted: %+v", got)
	}
	if got.TestReport != `{"pass":1}` || got.DiffStat == "" || got.Pushed || !got.PushPending {
		t.Fatalf("SavePipelineResult did not persist: %+v", got)
	}
	if err := s.MarkPipelinePushed(p.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := s.GetPipeline(p.ID); err != nil || !got.Pushed || got.PushPending {
		t.Fatalf("MarkPipelinePushed did not persist: %+v %v", got, err)
	}

	// Review approved: success + review fields + finished_at
	if err := s.ReviewPipeline(p.ID, true, "LGTM", "alice"); err != nil {
		t.Fatalf("ReviewPipeline(approve): %v", err)
	}
	got, err = s.GetPipeline(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "success" || got.FinishedAt.IsZero() {
		t.Fatalf("approval should be success with a nonzero finished_at: %+v", got)
	}
	if got.ReviewComment != "LGTM" || got.ReviewBy != "alice" {
		t.Fatalf("review fields not persisted: %+v", got)
	}
	// Reviewing again after leaving waiting_review should error
	if err := s.ReviewPipeline(p.ID, false, "重审", "bob"); err == nil {
		t.Fatal("a second review of a non-waiting_review run should fail")
	}

	// Rejection path: waiting_review → rejected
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
		t.Fatalf("rejection should be rejected + finished_at + review fields: %+v", got2)
	}
}

// TestPipelinePauseResumeCancel: pause is allowed only while running, resume returns to queued, cancel enters a terminal state and cannot repeat.
func TestPipelinePauseResumeCancel(t *testing.T) {
	s := openAgentStore(t)

	p := mustPipeline(t, s, "queued")
	if _, err := s.ClaimPipeline("runner-1"); err != nil {
		t.Fatal(err)
	}
	queued := mustPipeline(t, s, "queued")
	if err := s.PausePipeline(queued.ID); err == nil {
		t.Fatal("a queued state cannot be paused")
	}

	if err := s.PausePipeline(p.ID); err != nil {
		t.Fatalf("a running run should allow pause: %v", err)
	}
	got, err := s.GetPipeline(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "paused" {
		t.Fatalf("after pause, status = %q, want paused", got.Status)
	}
	if err := s.PausePipeline(p.ID); err == nil {
		t.Fatal("a paused state cannot be paused again")
	}

	if err := s.ResumePipelineToQueued(p.ID); err != nil {
		t.Fatalf("resume: %v", err)
	}
	got, _ = s.GetPipeline(p.ID)
	if got.Status != "queued" {
		t.Fatalf("after resume, status = %q, want queued", got.Status)
	}
	if err := s.ResumePipelineToQueued(p.ID); err == nil {
		t.Fatal("a non-paused state cannot be resumed")
	}

	again, err := s.ClaimPipeline("runner-1")
	if err != nil {
		t.Fatal(err)
	}
	if again == nil || again.ID != p.ID {
		t.Fatalf("after resume, the pipeline should be claimable again, got %+v", again)
	}
	if err := s.CancelPipeline(p.ID); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	got, _ = s.GetPipeline(p.ID)
	if got.Status != "cancelled" || got.FinishedAt.IsZero() {
		t.Fatalf("cancel should be cancelled + finished_at: %+v", got)
	}
	if err := s.CancelPipeline(p.ID); err == nil {
		t.Fatal("a terminal state cannot be cancelled again")
	}
}

// TestPipelineRetrySessionSemantics (T13 ruling): the retry/resume guard is relaxed to failed —
// paused→queued keeps session_id (CLI session resumes), failed→queued clears session_id
// (fresh execution), while success and other statuses are still rejected.
func TestPipelineRetrySessionSemantics(t *testing.T) {
	s := openAgentStore(t)

	// paused: resume/retry keeps session_id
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
		t.Fatalf("after paused resume, state should be queued/dispatching: %+v", got)
	}
	if got.SessionID != "sess-paused" {
		t.Fatalf("paused resume should keep session_id, got %q", got.SessionID)
	}

	// failed: retry clears session_id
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
		t.Fatalf("after failed retry, state should be queued/dispatching: %+v", got)
	}
	if got.SessionID != "" {
		t.Fatalf("failed retry should clear session_id, got %q", got.SessionID)
	}

	// success: still rejected
	ps := mustPipeline(t, s, "success")
	if err := s.ResumePipelineToQueued(ps.ID); err == nil {
		t.Fatal("a success state cannot be resumed or retried")
	}
}

// TestPipelineRetryClearsResidual (C1 final review, store side): failed→retry clears the last
// failure's error and finished_at residuals along with session_id — otherwise the dashboard's
// failed_today would still count the old finished_at as today's failure and the list would misreport the error text.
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
		t.Fatalf("before retry, failed_today = %d (err %v), want 1", failedToday, err)
	}

	if err := s.ResumePipelineToQueued(p.ID); err != nil {
		t.Fatalf("failed retry: %v", err)
	}
	got, err := s.GetPipeline(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "queued" || got.Stage != "dispatching" {
		t.Fatalf("after retry, state should be queued/dispatching: %+v", got)
	}
	if got.SessionID != "" {
		t.Errorf("after retry, SessionID = %q, want cleared", got.SessionID)
	}
	if got.Error != "" {
		t.Errorf("after retry, Error = %q, want cleared", got.Error)
	}
	if !got.FinishedAt.IsZero() {
		t.Errorf("after retry, FinishedAt = %v, want cleared (NULL)", got.FinishedAt)
	}
	if _, _, failedToday, _, err := s.PipelineSummaries(); err != nil || failedToday != 0 {
		t.Fatalf("after retry, failed_today = %d (err %v), want 0", failedToday, err)
	}
}

// TestStalePausePipelines (I2 final review) heartbeat-timeout sweep: running-state rows among the four values whose heartbeat_at
// is earlier than the threshold are batch-converted to paused and the affected row count returned; fresh-heartbeat running rows,
// zero-value heartbeats (old data / never started), and queued/paused/terminal are all left untouched.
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
	stale1 := mk("coding", old)                 // Hit
	stale2 := mk("dispatching", old)            // Hit
	freshRun := mk("testing", time.Now().UTC()) // Fresh heartbeat, untouched
	zeroHB := mk("reporting", time.Time{})      // Zero-value heartbeat (old data), untouched
	pausedP := mk("paused", old)                // Already paused, untouched
	failedP := mk("failed", old)                // Terminal state, untouched
	queuedP := mustPipeline(t, s, "queued")     // queued, untouched

	// The HTTP poller uses local time, while the runner persists UTC heartbeats.
	cutoff := time.Now().In(time.FixedZone("UTC+8", 8*60*60)).Add(-90 * time.Second)
	n := s.StalePausePipelines(cutoff)
	if n != 2 {
		t.Fatalf("StalePausePipelines = %d, want 2", n)
	}
	for _, id := range []int64{stale1.ID, stale2.ID} {
		got, err := s.GetPipeline(id)
		if err != nil {
			t.Fatal(err)
		}
		if got.Status != "paused" {
			t.Errorf("pipeline %d should be swept to paused, got %q", id, got.Status)
		}
	}
	for _, id := range []int64{freshRun.ID, zeroHB.ID, queuedP.ID, pausedP.ID, failedP.ID} {
		got, err := s.GetPipeline(id)
		if err != nil {
			t.Fatal(err)
		}
		if got.Status == "paused" && id != pausedP.ID {
			t.Errorf("pipeline %d should not be swept, got %q", id, got.Status)
		}
	}
	// Idempotent: running it again yields no new hits.
	if n := s.StalePausePipelines(time.Now().UTC().Add(-90 * time.Second)); n != 0 {
		t.Errorf("a repeated sweep should have no new hits, got %d", n)
	}
}

// TestHasActivePipelineForRepo (I3 final review): mutual-exclusion decision for pipelines running on the same repo: queued and the four
// running values count as active (with multiple active rows the newest is returned); waiting_review/paused/terminal do not
// (a paused pipeline's context is resumed by the original pipeline via resume and does not block new creation); excludeID excludes itself;
// other repos are unaffected.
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
	// repo 7: non-active rows (waiting_review/paused/failed) + two active rows (coding early, queued newest).
	mk(7, "waiting_review")
	mk(7, "paused")
	mk(7, "failed")
	activeOld := mk(7, "coding")
	activeNew := mk(7, "queued")
	// repo 8: terminal states only.
	mk(8, "success")

	got, err := s.HasActivePipelineForRepo(7, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.ID != activeNew.ID {
		t.Fatalf("should return the latest active row #%d for repo 7, got %+v", activeNew.ID, got)
	}
	got, err = s.HasActivePipelineForRepo(7, activeNew.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.ID != activeOld.ID {
		t.Fatalf("after excluding #%d, should fall back to #%d, got %+v", activeNew.ID, activeOld.ID, got)
	}
	got, err = s.HasActivePipelineForRepo(8, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got != nil {
		t.Fatalf("repo 8 has no active pipeline, got %+v", got)
	}
	if _, err := s.HasActivePipelineForRepo(999, 0); err != nil {
		t.Fatalf("query for a missing repo should return (nil,nil), got %v", err)
	}
}

// TestPipelineSummariesCounts aggregation definition: running = dispatching/coding/testing/reporting,
// waiting_review awaits review, failed_today/done_today are counted by the day's (UTC) finished_at.
func TestPipelineSummariesCounts(t *testing.T) {
	s := openAgentStore(t)
	db := s.DB()

	// running ×2 (dispatching + coding)
	dispatching := mustPipeline(t, s, "queued")
	claimed, err := s.ClaimPipeline("runner-1")
	if err != nil {
		t.Fatal(err)
	}
	if claimed == nil || claimed.ID != dispatching.ID || claimed.Status != "dispatching" {
		t.Fatalf("claim should get the smallest id and set dispatching: %+v", claimed)
	}
	coding := mustPipeline(t, s, "queued")
	if err := s.UpdatePipelineStatus(coding.ID, "coding", "coding", ""); err != nil {
		t.Fatal(err)
	}
	// Awaiting review ×1
	waiting := mustPipeline(t, s, "queued")
	if err := s.UpdatePipelineStatus(waiting.ID, "waiting_review", "", ""); err != nil {
		t.Fatal(err)
	}
	// Today's failed ×1 (non-empty error written + finished_at)
	failed := mustPipeline(t, s, "queued")
	if err := s.UpdatePipelineStatus(failed.ID, "failed", "", "boom"); err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetPipeline(failed.ID)
	if got.Error != "boom" || got.FinishedAt.IsZero() {
		t.Fatalf("failed should write error + finished_at: %+v", got)
	}
	// Today's success ×1 (via review)
	done := mustPipeline(t, s, "queued")
	if err := s.UpdatePipelineStatus(done.ID, "waiting_review", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.ReviewPipeline(done.ID, true, "ok", "alice"); err != nil {
		t.Fatal(err)
	}
	// A past-day success (must not count into done_today)
	old := mustPipeline(t, s, "queued")
	if err := s.UpdatePipelineStatus(old.ID, "waiting_review", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.ReviewPipeline(old.ID, true, "ok", "alice"); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`UPDATE app_agent_pipelines SET finished_at = '2020-01-02 03:04:05' WHERE id = ?`, old.ID).Error; err != nil {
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
		t.Fatalf("ListPipelines(3) should limit to 3 rows, got %d", len(list))
	}
	full, err := s.ListPipelines(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(full) != 6 {
		t.Fatalf("ListPipelines(0) should default to all 6 rows, got %d", len(full))
	}
	big, err := s.ListPipelines(9999, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(big) != 6 {
		t.Fatalf("ListPipelines(9999) should clamp to the cap instead of resetting to the default, got %d", len(big))
	}
	for i := 1; i < len(full); i++ {
		if full[i-1].ID < full[i].ID {
			t.Fatalf("ListPipelines should order by id DESC: %+v", full)
		}
	}
	if _, err := s.GetPipeline(9999); err == nil {
		t.Fatal("GetPipeline on a missing row should fail")
	}
}

// TestPipelineGuardStaleStatus conditional-update guard: a status mismatch is rejected (the error carries the current status) with zero writes.
func TestPipelineGuardStaleStatus(t *testing.T) {
	s := openAgentStore(t)
	p := mustPipeline(t, s, "queued") // Not waiting_review, not running, not paused

	if err := s.ReviewPipeline(p.ID, true, "x", "y"); err == nil || !errors.Is(err, ErrPipelineStateInvalid) {
		t.Fatalf("Review guard should reject and explain the state mismatch, got %v", err)
	}
	if err := s.PausePipeline(p.ID); err == nil || !errors.Is(err, ErrPipelineStateInvalid) {
		t.Fatalf("Pause guard should reject and explain the state mismatch, got %v", err)
	}
	if err := s.ResumePipelineToQueued(p.ID); err == nil || !errors.Is(err, ErrPipelineStateInvalid) {
		t.Fatalf("Resume guard should reject and explain the state mismatch, got %v", err)
	}
	got, err := s.GetPipeline(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "queued" || got.FinishedAt.IsZero() == false || got.ReviewBy != "" || got.Stage != "dispatching" {
		t.Fatalf("after a guard rejection there should be no writes: %+v", got)
	}
	if err := s.ReviewPipeline(9999, true, "x", "y"); err == nil {
		t.Fatal("review of a missing pipeline should fail")
	}
}

// TestPluginStoreCRUD: registry and plugin list: idempotent upsert, toggle, enabled filter, delete.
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
		t.Fatal("CreateRegistry should write created_at")
	}
	regs, err := s.ListRegistries()
	if err != nil {
		t.Fatal(err)
	}
	if len(regs) != 2 {
		t.Fatalf("ListRegistries = %d rows, want 2", len(regs))
	}
	if err := s.DeleteRegistry(r1.ID); err != nil {
		t.Fatal(err)
	}
	if regs, _ = s.ListRegistries(); len(regs) != 1 {
		t.Fatalf("after delete, 1 row should remain, got %d", len(regs))
	}

	p1 := &model.PluginItem{Name: "sentia-doc", RegistryID: r2.ID, SourceType: "git",
		Version: "v1", Rev: "abc1", Enabled: true, InstalledBy: "admin"}
	if err := s.UpsertPlugin(p1); err != nil {
		t.Fatal(err)
	}
	if p1.ID == 0 || p1.CreatedAt.IsZero() {
		t.Fatalf("a new plugin should have id/created_at filled: %+v", p1)
	}
	p2 := &model.PluginItem{Name: "sentia-doc", RegistryID: r2.ID, SourceType: "git",
		Version: "v2", Rev: "abc2", Enabled: true, InstalledBy: "admin"}
	if err := s.UpsertPlugin(p2); err != nil {
		t.Fatal(err)
	}
	if p2.ID != p1.ID {
		t.Fatalf("same-name upsert should reuse the row: %d vs %d", p2.ID, p1.ID)
	}
	items, err := s.ListPlugins()
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Version != "v2" || items[0].Rev != "abc2" {
		t.Fatalf("after upsert should bump version/rev: %+v", items)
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
		t.Fatalf("EnabledPlugins should contain only enabled items: %+v", enabled)
	}
	if err := s.TogglePlugin(p1.ID, false); err != nil {
		t.Fatal(err)
	}
	if enabled, _ = s.EnabledPlugins(); len(enabled) != 0 {
		t.Fatalf("after toggle off there should be no enabled items, got %+v", enabled)
	}
	if err := s.DeletePlugin(p1.ID); err != nil {
		t.Fatal(err)
	}
	if items, _ = s.ListPlugins(); len(items) != 1 || items[0].Name != "other" {
		t.Fatalf("after delete, only other should remain: %+v", items)
	}
}

// TestGetSpecVersion spec snapshot source: fetch the original text and doc status per version (legacy NULL group); shard-dimension
// positioning (version numbers overlapping across shards of the same feature) is covered in spec_shards_test.go; the latest plan reuses the existing LatestPlan.
func TestGetSpecVersion(t *testing.T) {
	s := openAgentStore(t)
	db := s.DB()
	// specs/plans are raw tables (store.go rawTables); the test DB is built by hand (including the P1 shard columns).
	if err := db.Exec(`CREATE TABLE IF NOT EXISTS app_flow_specs (
	  id INTEGER PRIMARY KEY AUTOINCREMENT,
	  feature_id INTEGER NOT NULL,
	  system_requirement_id INTEGER,
	  content TEXT NOT NULL,
	  version INTEGER NOT NULL,
	  status TEXT NOT NULL DEFAULT 'reviewing',
	  created_at TEXT NOT NULL)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`CREATE TABLE IF NOT EXISTS app_flow_plans (
	  id INTEGER PRIMARY KEY AUTOINCREMENT,
	  feature_id INTEGER NOT NULL,
	  system_requirement_id INTEGER,
	  content TEXT NOT NULL,
	  version INTEGER NOT NULL,
	  status TEXT NOT NULL DEFAULT 'reviewing',
	  created_at TEXT NOT NULL)`).Error; err != nil {
		t.Fatal(err)
	}
	specRows := []struct {
		fid     int64
		version int
		status  string
	}{
		{1, 1, "final"}, {1, 2, "reviewing"}, {2, 1, "reviewing"},
	}
	for _, r := range specRows {
		if err := db.Exec(`INSERT INTO app_flow_specs(feature_id, content, version, status, created_at) VALUES(?,?,?,?,?)`,
			r.fid, "spec-f"+strconv.FormatInt(r.fid, 10)+"-v"+strconv.Itoa(r.version),
			r.version, r.status, Now()).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Exec(`INSERT INTO app_flow_plans(feature_id, content, version, status, created_at) VALUES(1,?,?,?,?)`,
		"plan-v1", 1, "final", Now()).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO app_flow_plans(feature_id, content, version, status, created_at) VALUES(1,?,?,?,?)`,
		"plan-v2", 2, "reviewing", Now()).Error; err != nil {
		t.Fatal(err)
	}

	content, status, err := s.GetSpecVersion(1, 0, 2)
	if err != nil {
		t.Fatal(err)
	}
	if content != "spec-f1-v2" || status != "reviewing" {
		t.Fatalf("GetSpecVersion(1,0,2) = (%q,%q), want (spec-f1-v2,reviewing)", content, status)
	}
	content, status, err = s.GetSpecVersion(1, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	if content != "spec-f1-v1" || status != "final" {
		t.Fatalf("GetSpecVersion(1,0,1) = (%q,%q), want (spec-f1-v1,final)", content, status)
	}
	if _, _, err := s.GetSpecVersion(1, 0, 9); err == nil {
		t.Fatal("a missing version must error")
	}

	// Plan snapshot source: LatestPlan already exists (entities.go); the assertions here confirm the semantics satisfy snapshot needs.
	plan, err := s.LatestPlan(1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if plan != "plan-v2" {
		t.Fatalf("LatestPlan = %q, want plan-v2", plan)
	}
}

// TestTerminalPipelineIDsBefore: the worktree-retention sweep query — only TERMINAL
// pipelines with finished_at before the cutoff are listed, ascending, capped.
func TestTerminalPipelineIDsBefore(t *testing.T) {
	s := openAgentStore(t)
	old := time.Now().UTC().AddDate(0, 0, -10)
	mk := func(status string, finished *time.Time) *model.AgentPipeline {
		p := mustPipeline(t, s, "queued")
		if err := s.db.Model(&model.AgentPipeline{}).Where("id = ?", p.ID).
			Updates(map[string]any{"status": status, "finished_at": finished}).Error; err != nil {
			t.Fatal(err)
		}
		return p
	}
	swept := mk("success", &old)
	mk("failed", &old)
	mk("success", nil)                      // no finished_at → excluded
	mk("waiting_review", &old)              // non-terminal → excluded
	mk("coding", nil)                       // live → excluded
	mk("cancelled", &old)

	ids, err := s.TerminalPipelineIDsBefore(time.Now().UTC().AddDate(0, 0, -7), 100)
	if err != nil {
		t.Fatal(err)
	}
	want := []int64{swept.ID, swept.ID + 1, swept.ID + 5}
	if !reflect.DeepEqual(ids, want) {
		t.Fatalf("TerminalPipelineIDsBefore = %v, want %v", ids, want)
	}
	// limit cap applies
	one, err := s.TerminalPipelineIDsBefore(time.Now().UTC(), 1)
	if err != nil || len(one) != 1 {
		t.Fatalf("limit cap: ids=%v err=%v", one, err)
	}
}
