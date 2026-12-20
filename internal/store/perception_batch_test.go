// perception_batch_test.go: store-layer tests for Task 11 batch orchestration — batch enqueueing
// with the per-repo re-entry guard, append-retry aggregation into the original batch (BatchView
// counts distinct repos, first-run drafts survive the retry), the partial_failed derived state
// after the startup sweep, and draft-id filtering (only rows still status='draft' at query time).
// Reuses openDesignsStore/designsRepo from designs_test.go (same package).
package store

import (
	"errors"
	"fmt"
	"testing"

	"sentia/internal/model"
)

// batchDraft creates one enum draft row for the repo and returns its id (real rows so BatchView's
// still-draft filtering resolves them).
func batchDraft(t *testing.T, s *Store, repoID int64, code string) int64 {
	t.Helper()
	id, outcome, err := s.UpsertDesignDraft(DesignKindEnum, &model.EnumDesign{
		RepoID: repoID, Code: code, Name: code, Source: "ai",
	})
	if err != nil || outcome != UpsertActionCreated || id <= 0 {
		t.Fatalf("batchDraft(%s) = (%d, %q, %v), want created with id>0", code, id, outcome, err)
	}
	return id
}

// drainBatch claims every queued task in id order and finalizes it done with resultJSON
// (the consumer's claim→FinishPerception cycle, driven synchronously for tests).
func drainBatch(t *testing.T, s *Store, resultFor func(task *model.PerceptionTask) string) {
	t.Helper()
	for {
		task, err := s.ClaimNextPerception()
		if err != nil {
			t.Fatal(err)
		}
		if task == nil {
			return
		}
		if err := s.FinishPerception(task.ID, resultFor(task), false); err != nil {
			t.Fatal(err)
		}
	}
}

// TestEnqueuePerceptionBatchNewAndGuard: a fresh batch accepts free repos, skips repos with a
// queued/running row (reason "running"), stamps batch_id+kinds on the rows; single-repo
// EnqueuePerception keeps batch_id 0 (standalone); input validation (empty repo list, unknown
// kind, duplicate repo in one call, append into a nonexistent batch).
func TestEnqueuePerceptionBatchNewAndGuard(t *testing.T) {
	s := openDesignsStore(t)
	r1 := designsRepo(t, s, "batch-a")
	r2 := designsRepo(t, s, "batch-b")
	r3 := designsRepo(t, s, "batch-c")
	// r3 carries a queued standalone task: the re-entry guard must skip it inside the batch too.
	if _, err := s.EnqueuePerception(r3.ID, []string{"enum"}); err != nil {
		t.Fatal(err)
	}

	bid, accepted, skipped, err := s.EnqueuePerceptionBatch(
		[]int64{r1.ID, r2.ID, r3.ID}, []string{"enum", "redis_key"}, 0)
	if err != nil {
		t.Fatalf("EnqueuePerceptionBatch: %v", err)
	}
	if bid <= 0 {
		t.Fatalf("fresh batch should return a positive batch id, got %d", bid)
	}
	if len(accepted) != 2 || accepted[0] != r1.ID || accepted[1] != r2.ID {
		t.Fatalf("accepted = %v, want [%d %d]", accepted, r1.ID, r2.ID)
	}
	if len(skipped) != 1 || skipped[0].RepoID != r3.ID || skipped[0].Reason != "running" {
		t.Fatalf("skipped = %+v, want [{%d running}]", skipped, r3.ID)
	}
	// Rows carry batch_id and the comma-joined kinds.
	var rows []model.PerceptionTask
	if err := s.DB().Where("batch_id = ?", bid).Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].RepoID != r1.ID || rows[1].RepoID != r2.ID {
		t.Fatalf("batch rows = %+v, want r1+r2", rows)
	}
	for _, row := range rows {
		if row.Status != "queued" || row.Kinds != "enum,redis_key" {
			t.Fatalf("batch row should be queued with joined kinds: %+v", row)
		}
	}
	// The single-repo enqueue path stays standalone: batch_id 0.
	single, err := s.LatestPerception(r3.ID)
	if err != nil {
		t.Fatal(err)
	}
	if single.BatchID != 0 {
		t.Fatalf("single-repo task should keep batch_id 0, got %d", single.BatchID)
	}

	// Input validation.
	if _, _, _, err := s.EnqueuePerceptionBatch(nil, []string{"enum"}, 0); err == nil {
		t.Fatal("empty repoIDs should error")
	}
	if _, _, _, err := s.EnqueuePerceptionBatch([]int64{r1.ID}, nil, 0); err == nil {
		t.Fatal("empty kinds should error")
	}
	if _, _, _, err := s.EnqueuePerceptionBatch([]int64{r1.ID}, []string{"enum", "bogus"}, 0); err == nil {
		t.Fatal("unknown kind should error")
	}
	if _, _, _, err := s.EnqueuePerceptionBatch([]int64{r1.ID}, []string{"enum"}, 424242); !errors.Is(err, ErrNotFound) {
		t.Fatalf("append into a nonexistent batch should be ErrNotFound, got %v", err)
	}
	// A repo listed twice in one call: the first insert flips the guard, the second is skipped.
	r4 := designsRepo(t, s, "batch-d")
	bid2, accepted2, skipped2, err := s.EnqueuePerceptionBatch([]int64{r4.ID, r4.ID}, []string{"enum"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if bid2 <= 0 || len(accepted2) != 1 || len(skipped2) != 1 || skipped2[0].Reason != "running" {
		t.Fatalf("duplicate repo call: bid2=%d accepted=%v skipped=%+v", bid2, accepted2, skipped2)
	}
}

// TestEnqueuePerceptionBatchAppendRetryAggregation: batch of two repos both run to done with
// drafts; retrying one repo with the original batch id appends a new task row, and BatchView
// aggregates old and new members: total stays 2 (distinct repos), the retried repo shows the new
// queued task while keeping its first-run draft ids (the "confirm all" entry must not lose them).
func TestEnqueuePerceptionBatchAppendRetryAggregation(t *testing.T) {
	s := openDesignsStore(t)
	r1 := designsRepo(t, s, "agg-1")
	r2 := designsRepo(t, s, "agg-2")
	e1 := batchDraft(t, s, r1.ID, "FirstRunStatus")
	e2 := batchDraft(t, s, r2.ID, "SecondRepoStatus")

	bid, accepted, skipped, err := s.EnqueuePerceptionBatch([]int64{r1.ID, r2.ID}, []string{"enum"}, 0)
	if err != nil || len(accepted) != 2 || len(skipped) != 0 {
		t.Fatalf("batch enqueue = (%d, %v, %+v, %v)", bid, accepted, skipped, err)
	}
	drainBatch(t, s, func(task *model.PerceptionTask) string {
		id := e1
		if task.RepoID == r2.ID {
			id = e2
		}
		return fmt.Sprintf(`{"task_id":%d,"repo_id":%d,"drafts":{"enum":[%d]}}`, task.ID, task.RepoID, id)
	})

	// Append-retry: repo1's task is terminal, so a new member joins the ORIGINAL batch id.
	bid2, accepted2, skipped2, err := s.EnqueuePerceptionBatch([]int64{r1.ID}, []string{"enum"}, bid)
	if err != nil {
		t.Fatalf("append-retry: %v", err)
	}
	if bid2 != bid {
		t.Fatalf("append-retry should keep batch id %d, got %d", bid, bid2)
	}
	if len(accepted2) != 1 || accepted2[0] != r1.ID || len(skipped2) != 0 {
		t.Fatalf("append-retry accepted=%v skipped=%+v", accepted2, skipped2)
	}

	v, err := s.BatchView(bid)
	if err != nil {
		t.Fatalf("BatchView: %v", err)
	}
	// Distinct-repo aggregation: the retry's third task row does not inflate the total.
	if v.Total != 2 || len(v.Repos) != 2 {
		t.Fatalf("total = %d repos = %d, want 2/2 (old members kept)", v.Total, len(v.Repos))
	}
	if v.Repos[0].RepoID != r1.ID || v.Repos[1].RepoID != r2.ID {
		t.Fatalf("repos = %+v, want ordered [r1 r2]", v.Repos)
	}
	// Names join from the repos table.
	if v.Repos[0].Name != r1.Name || v.Repos[1].Name != r2.Name {
		t.Fatalf("repo names not joined: %+v", v.Repos)
	}
	// r1: latest task is the queued retry, but the first-run draft id survives.
	if v.Repos[0].Status != "queued" {
		t.Fatalf("retried repo status = %q, want queued", v.Repos[0].Status)
	}
	if ids := v.Repos[0].DraftIDs["enum"]; len(ids) != 1 || ids[0] != e1 {
		t.Fatalf("retry must keep first-run draft ids: got %v, want [%d]", ids, e1)
	}
	if v.Repos[0].Drafts["enum"] != 1 {
		t.Fatalf("draft count = %d, want 1", v.Repos[0].Drafts["enum"])
	}
	// r2: untouched member, still done with its own draft.
	if v.Repos[1].Status != "done" || v.Repos[1].TaskID == 0 {
		t.Fatalf("old member view = %+v", v.Repos[1])
	}
	if ids := v.Repos[1].DraftIDs["enum"]; len(ids) != 1 || ids[0] != e2 {
		t.Fatalf("old member drafts = %v, want [%d]", ids, e2)
	}
	// Batch still running (one queued member, nothing failed).
	if v.State != "running" {
		t.Fatalf("state = %q, want running", v.State)
	}
	if v.ByState["queued"] != 1 || v.ByState["done"] != 1 {
		t.Fatalf("by_state = %v, want queued=1 done=1", v.ByState)
	}
}

// TestBatchViewPartialFailedAfterSweep: a member swept to failed by the startup crash recovery
// (plain-text result "interrupted by process restart", not JSON) drives the batch into
// partial_failed; the defensive Result parse must treat the unmarshal failure as "no drafts",
// not an error. The all-failed batch lands in the same partial_failed family.
func TestBatchViewPartialFailedAfterSweep(t *testing.T) {
	s := openDesignsStore(t)
	r1 := designsRepo(t, s, "sweep-1")
	r2 := designsRepo(t, s, "sweep-2")
	e1 := batchDraft(t, s, r1.ID, "SweepStatus")

	bid, _, _, err := s.EnqueuePerceptionBatch([]int64{r1.ID, r2.ID}, []string{"enum"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	// r1 runs to done; r2 is claimed (running) when the process "crashes".
	first, err := s.ClaimNextPerception()
	if err != nil || first == nil || first.RepoID != r1.ID {
		t.Fatalf("claim #1: task=%v err=%v", first, err)
	}
	if err := s.FinishPerception(first.ID,
		fmt.Sprintf(`{"task_id":%d,"drafts":{"enum":[%d]}}`, first.ID, e1), false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ClaimNextPerception(); err != nil {
		t.Fatal(err)
	}
	if n, err := s.FailStalePerceptions(); err != nil || n != 1 {
		t.Fatalf("sweep = (%d, %v), want 1 swept", n, err)
	}

	v, err := s.BatchView(bid)
	if err != nil {
		t.Fatalf("BatchView after sweep: %v (plain-text failed Result must not error)", err)
	}
	if v.State != "partial_failed" {
		t.Fatalf("state = %q, want partial_failed", v.State)
	}
	if v.Total != 2 || v.ByState["done"] != 1 || v.ByState["failed"] != 1 {
		t.Fatalf("total=%d by_state=%v, want 2 {done:1 failed:1}", v.Total, v.ByState)
	}
	failed := v.Repos[1]
	if failed.RepoID != r2.ID || failed.Status != "failed" {
		t.Fatalf("swept member = %+v, want r2 failed", failed)
	}
	if failed.Error == "" {
		t.Fatal("failed member should surface its error text")
	}
	if len(failed.DraftIDs) != 0 || len(failed.Drafts) != 0 {
		t.Fatalf("plain-text failed Result must parse as no drafts: %+v", failed.DraftIDs)
	}
	done := v.Repos[0]
	if done.RepoID != r1.ID || done.Status != "done" || done.Error != "" {
		t.Fatalf("done member = %+v", done)
	}
	if ids := done.DraftIDs["enum"]; len(ids) != 1 || ids[0] != e1 {
		t.Fatalf("done member drafts = %v, want [%d]", ids, e1)
	}

	// All-failed batch: same partial_failed family.
	r3 := designsRepo(t, s, "sweep-3")
	r4 := designsRepo(t, s, "sweep-4")
	bid2, _, _, err := s.EnqueuePerceptionBatch([]int64{r3.ID, r4.ID}, []string{"enum"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ClaimNextPerception(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ClaimNextPerception(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.FailStalePerceptions(); err != nil {
		t.Fatal(err)
	}
	v2, err := s.BatchView(bid2)
	if err != nil {
		t.Fatal(err)
	}
	if v2.State != "partial_failed" || v2.ByState["failed"] != 2 {
		t.Fatalf("all-failed batch: state=%q by_state=%v, want partial_failed {failed:2}",
			v2.State, v2.ByState)
	}
}

// TestBatchViewDraftIDFiltering: draft_ids only surface ids that are STILL status='draft' at
// query time — confirmed and deleted rows drop out of the parsed Result ids, unknown ids never
// resolve; a nonexistent batch is ErrNotFound.
func TestBatchViewDraftIDFiltering(t *testing.T) {
	s := openDesignsStore(t)
	r1 := designsRepo(t, s, "filter-1")
	staysDraft := batchDraft(t, s, r1.ID, "StaysDraft")
	toConfirm := batchDraft(t, s, r1.ID, "ToConfirm")
	toDelete := batchDraft(t, s, r1.ID, "ToDelete")
	if err := s.ConfirmDesign(DesignKindEnum, toConfirm); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteDesign(DesignKindEnum, toDelete); err != nil {
		t.Fatal(err)
	}

	bid, _, _, err := s.EnqueuePerceptionBatch([]int64{r1.ID}, []string{"enum"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	drainBatch(t, s, func(task *model.PerceptionTask) string {
		return fmt.Sprintf(`{"task_id":%d,"drafts":{"enum":[%d,%d,%d,999999]}}`,
			task.ID, staysDraft, toConfirm, toDelete)
	})

	v, err := s.BatchView(bid)
	if err != nil {
		t.Fatal(err)
	}
	ids := v.Repos[0].DraftIDs["enum"]
	if len(ids) != 1 || ids[0] != staysDraft {
		t.Fatalf("draft_ids = %v, want only [%d] (confirmed/deleted/unknown dropped)", ids, staysDraft)
	}
	if v.Repos[0].Drafts["enum"] != 1 {
		t.Fatalf("drafts count = %d, want 1", v.Repos[0].Drafts["enum"])
	}
	if v.State != "done" || v.Total != 1 {
		t.Fatalf("state=%q total=%d, want done/1", v.State, v.Total)
	}

	if _, err := s.BatchView(424242); !errors.Is(err, ErrNotFound) {
		t.Fatalf("nonexistent batch = %v, want ErrNotFound", err)
	}
}

// TestUpsertDesignDraftReturnsID: the Task 11 widened return — created returns the new row id,
// replaced returns the SAME in-place id, version_created returns the new version's draft row id
// (attributable to the perception run).
func TestUpsertDesignDraftReturnsID(t *testing.T) {
	s := openDesignsStore(t)
	repo := designsRepo(t, s, "id-svc")

	id1, outcome, err := s.UpsertDesignDraft(DesignKindEnum, &model.EnumDesign{
		RepoID: repo.ID, Code: "Status", Source: "ai",
	})
	if err != nil || outcome != UpsertActionCreated || id1 <= 0 {
		t.Fatalf("created = (%d, %q, %v), want id>0", id1, outcome, err)
	}
	id2, outcome, err := s.UpsertDesignDraft(DesignKindEnum, &model.EnumDesign{
		RepoID: repo.ID, Code: "Status", Description: "v2", Source: "ai",
	})
	if err != nil || outcome != UpsertActionReplaced || id2 != id1 {
		t.Fatalf("replaced = (%d, %q, %v), want same id %d", id2, outcome, err, id1)
	}
	if err := s.ConfirmDesign(DesignKindEnum, id1); err != nil {
		t.Fatal(err)
	}
	id3, outcome, err := s.UpsertDesignDraft(DesignKindEnum, &model.EnumDesign{
		RepoID: repo.ID, Code: "Status", Description: "v3", Source: "ai",
	})
	if err != nil || outcome != UpsertActionVersionCreated || id3 <= 0 || id3 == id1 {
		t.Fatalf("version_created = (%d, %q, %v), want a new attributable draft id", id3, outcome, err)
	}

	dbID, outcome, err := s.UpsertDesignDraft(DesignKindDatabase, &model.DatabaseDesign{
		RepoID: repo.ID, Name: "订单库", Source: "ai",
	})
	if err != nil || outcome != UpsertActionCreated || dbID <= 0 {
		t.Fatalf("database created = (%d, %q, %v)", dbID, outcome, err)
	}
	rkID, outcome, err := s.UpsertDesignDraft(DesignKindRedisKey, &model.RedisKeyDesign{
		RepoID: repo.ID, KeyPattern: "order:{id}", Source: "ai",
	})
	if err != nil || outcome != UpsertActionCreated || rkID <= 0 {
		t.Fatalf("redis_key created = (%d, %q, %v)", rkID, outcome, err)
	}
}
