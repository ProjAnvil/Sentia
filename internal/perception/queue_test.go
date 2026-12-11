// queue_test.go: tests for the perception_tasks queue (Task 8) — the re-entry guard
// (same repo queued/running → ErrPerceptionRunning; terminal states let through), claim exclusivity
// (two goroutines, single-statement conditional UPDATE), terminal-state/Result persistence, and the consumer
// goroutine full flow (fake run).
package perception

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"sentia/internal/model"
	"sentia/internal/store"
)

// openQueueStore builds a temp DB (store.OpenPlain full migration, including perception_tasks;
// vec0 unusable in the test binary, so not store.Open — same constraint as the store/server tests).
func openQueueStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.OpenPlain(t.TempDir()+"/perception.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// TestEnqueueDuplicate409 re-entry guard: same repo queued (not yet consumed) and running
// (claimed but not finalized) both reject a second enqueue; the handler maps ErrPerceptionRunning to 409;
// different repos are unaffected; empty or invalid kinds are rejected.
func TestEnqueueDuplicate409(t *testing.T) {
	s := openQueueStore(t)
	id1, err := s.EnqueuePerception(1, []string{"enum", "database"})
	if err != nil {
		t.Fatalf("first enqueue: %v", err)
	}
	if id1 == 0 {
		t.Fatal("first enqueue should return a nonzero task id")
	}
	if _, err := s.EnqueuePerception(1, []string{"enum"}); !errors.Is(err, store.ErrPerceptionRunning) {
		t.Fatalf("second enqueue for the same repo in queued = %v, want ErrPerceptionRunning", err)
	}
	task, err := s.ClaimNextPerception()
	if err != nil || task == nil {
		t.Fatalf("claim: task=%v err=%v", task, err)
	}
	if _, err := s.EnqueuePerception(1, []string{"enum"}); !errors.Is(err, store.ErrPerceptionRunning) {
		t.Fatalf("second enqueue for the same repo in running = %v, want ErrPerceptionRunning", err)
	}
	if _, err := s.EnqueuePerception(2, []string{"redis_key"}); err != nil {
		t.Fatalf("enqueue for a different repo should be allowed: %v", err)
	}
	if _, err := s.EnqueuePerception(3, nil); err == nil {
		t.Fatal("empty kinds should fail")
	}
	if _, err := s.EnqueuePerception(3, []string{"enum", "bogus"}); err == nil {
		t.Fatal("an illegal kind should fail")
	}
}

// TestEnqueueAfterTerminal: the 409 only targets queued/running: after done/failed terminal states,
// the same repo may enqueue again.
func TestEnqueueAfterTerminal(t *testing.T) {
	s := openQueueStore(t)
	for i, failed := range []bool{false, true} {
		repo := int64(10 + i)
		id, err := s.EnqueuePerception(repo, []string{"enum"})
		if err != nil {
			t.Fatalf("#%d enqueue: %v", i, err)
		}
		task, err := s.ClaimNextPerception()
		if err != nil || task == nil {
			t.Fatalf("#%d claim: task=%v err=%v", i, task, err)
		}
		if task.ID != id {
			t.Fatalf("#%d claimed id=%d, want id enqueued this round=%d (leftover leak from previous round)", i, task.ID, id)
		}
		if err := s.FinishPerception(task.ID, "result", failed); err != nil {
			t.Fatalf("#%d finalize: %v", i, err)
		}
		if _, err := s.EnqueuePerception(repo, []string{"enum"}); err != nil {
			t.Fatalf("after a terminal state (failed=%v), re-enqueue of the same repo should be allowed: %v", failed, err)
		}
		// Drain the tasks enqueued this round so the next round starts from an empty queue.
		left, err := s.ClaimNextPerception()
		if err != nil || left == nil {
			t.Fatalf("#%d drain: task=%v err=%v", i, left, err)
		}
		if err := s.FinishPerception(left.ID, "result", true); err != nil {
			t.Fatalf("#%d drain finalize: %v", i, err)
		}
	}
}

// TestClaimExclusive claim exclusivity: two queued tasks concurrently claimed by two goroutines,
// each gets one, no duplicates no omissions; an empty queue returns (nil, nil).
func TestClaimExclusive(t *testing.T) {
	s := openQueueStore(t)
	enqueued := []int64{}
	for _, repo := range []int64{1, 2} {
		id, err := s.EnqueuePerception(repo, []string{"enum"})
		if err != nil {
			t.Fatalf("enqueue repo %d: %v", repo, err)
		}
		enqueued = append(enqueued, id)
	}
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		claimed []int64
	)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			task, err := s.ClaimNextPerception()
			if err != nil {
				t.Errorf("concurrent claim: %v", err)
				return
			}
			if task == nil {
				return
			}
			mu.Lock()
			claimed = append(claimed, task.ID)
			mu.Unlock()
		}()
	}
	wg.Wait()
	if len(claimed) != 2 {
		t.Fatalf("concurrent claims got %d rows, want 2 (mutex failure or loss): %v", len(claimed), claimed)
	}
	sort.Slice(enqueued, func(i, j int) bool { return enqueued[i] < enqueued[j] })
	sort.Slice(claimed, func(i, j int) bool { return claimed[i] < claimed[j] })
	for i := range claimed {
		if claimed[i] != enqueued[i] {
			t.Fatalf("claim result %v differs from enqueued %v (same row claimed twice)", claimed, enqueued)
		}
	}
	if task, err := s.ClaimNextPerception(); err != nil || task != nil {
		t.Fatalf("claim on an empty queue = (%v, %v), want (nil, nil)", task, err)
	}
}

// TestFinish terminal-state persistence: claiming sets running + started_at; FinishPerception writes
// done/failed, result, finished_at; LatestPerception returns the newest row for the repo.
func TestFinish(t *testing.T) {
	s := openQueueStore(t)
	if _, err := s.EnqueuePerception(1, []string{"enum", "redis_key"}); err != nil {
		t.Fatal(err)
	}
	task, err := s.ClaimNextPerception()
	if err != nil || task == nil {
		t.Fatalf("claim: task=%v err=%v", task, err)
	}
	if task.Status != "running" {
		t.Fatalf("after claim, status = %q, want running", task.Status)
	}
	if task.StartedAt.IsZero() {
		t.Fatal("started_at should be set after claim")
	}
	if err := s.FinishPerception(task.ID, `{"enums":2}`, false); err != nil {
		t.Fatal(err)
	}
	got, err := s.LatestPerception(1)
	if err != nil {
		t.Fatalf("LatestPerception: %v", err)
	}
	if got.Status != "done" || got.Result != `{"enums":2}` || got.FinishedAt.IsZero() {
		t.Fatalf("done persist failure: status=%q result=%q finished_at=%v", got.Status, got.Result, got.FinishedAt)
	}
	// failed: the error message goes into Result.
	if _, err := s.EnqueuePerception(2, []string{"database"}); err != nil {
		t.Fatal(err)
	}
	t2, err := s.ClaimNextPerception()
	if err != nil || t2 == nil {
		t.Fatalf("claim #2: task=%v err=%v", t2, err)
	}
	if err := s.FinishPerception(t2.ID, "agent exploded", true); err != nil {
		t.Fatal(err)
	}
	got2, err := s.LatestPerception(2)
	if err != nil {
		t.Fatal(err)
	}
	if got2.Status != "failed" || got2.Result != "agent exploded" || got2.FinishedAt.IsZero() {
		t.Fatalf("failed persist failure: status=%q result=%q", got2.Status, got2.Result)
	}
	// After done, re-enqueue the same repo → LatestPerception returns the newer one.
	newID, err := s.EnqueuePerception(1, []string{"enum"})
	if err != nil {
		t.Fatalf("re-enqueue after done: %v", err)
	}
	got3, err := s.LatestPerception(1)
	if err != nil {
		t.Fatal(err)
	}
	if got3.ID != newID || got3.Status != "queued" {
		t.Fatalf("LatestPerception should pick the newest: id=%d status=%q, want id=%d status=queued",
			got3.ID, got3.Status, newID)
	}
}

// TestFailStalePerceptions startup sweep (crash recovery): queued and running leftovers are all
// set to failed (result fixed to the fixed Chinese process-restart message, finished_at set); the done terminal state is untouched;
// a second sweep affects 0 rows (idempotent). Corresponds to server.Run's wiring before StartConsumer.
func TestFailStalePerceptions(t *testing.T) {
	s := openQueueStore(t)
	// repo1: runs to done first (the sweep must not touch it).
	if _, err := s.EnqueuePerception(1, []string{"enum"}); err != nil {
		t.Fatal(err)
	}
	first, err := s.ClaimNextPerception()
	if err != nil || first == nil {
		t.Fatalf("claim #1: task=%v err=%v", first, err)
	}
	if err := s.FinishPerception(first.ID, "ok", false); err != nil {
		t.Fatal(err)
	}
	// repo2 → running leftover (claimed but never finalized = hard-crash scene); repo3 → queued leftover.
	if _, err := s.EnqueuePerception(2, []string{"enum"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.EnqueuePerception(3, []string{"redis_key"}); err != nil {
		t.Fatal(err)
	}
	claimed, err := s.ClaimNextPerception() // queue head is repo2 → running
	if err != nil || claimed == nil || claimed.RepoID != 2 {
		t.Fatalf("claim #2: task=%v err=%v (should claim repo2)", claimed, err)
	}

	n, err := s.FailStalePerceptions()
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("sweep should affect 2 rows (running+queued), got %d", n)
	}
	for _, repo := range []int64{2, 3} {
		got, err := s.LatestPerception(repo)
		if err != nil {
			t.Fatalf("LatestPerception(%d): %v", repo, err)
		}
		if got.Status != "failed" || got.Result != "进程重启中断" || got.FinishedAt.IsZero() {
			t.Fatalf("repo %d leftover should be set to failed (interrupted by process restart): status=%q result=%q finished_at=%v",
				repo, got.Status, got.Result, got.FinishedAt)
		}
	}
	done, err := s.LatestPerception(1)
	if err != nil {
		t.Fatal(err)
	}
	if done.Status != "done" || done.Result != "ok" {
		t.Fatalf("done rows should not be swept: status=%q result=%q", done.Status, done.Result)
	}
	// Idempotent: 0 rows when nothing is stale.
	if n, err := s.FailStalePerceptions(); err != nil || n != 0 {
		t.Fatalf("a second sweep should touch 0 rows, got n=%d err=%v", n, err)
	}
	// After the sweep the same repo can enqueue again (the 409 lock is lifted).
	if _, err := s.EnqueuePerception(2, []string{"enum"}); err != nil {
		t.Fatalf("after sweep, re-enqueue of repo2 should be allowed: %v", err)
	}
}

// TestStartConsumer consumer-goroutine full flow (fake run): claim → run →
// FinishPerception (done + the run's result JSON persisted on success / failed + message on
// error — the Task 11 run contract); exits after ctx cancel.
func TestStartConsumer(t *testing.T) {
	s := openQueueStore(t)
	for _, repo := range []int64{1, 2, 3} {
		if _, err := s.EnqueuePerception(repo, []string{"enum"}); err != nil {
			t.Fatalf("enqueue repo %d: %v", repo, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	processed := make(chan int64, 3)
	done := StartConsumer(ctx, s, func(_ context.Context, task *model.PerceptionTask) (string, error) {
		processed <- task.ID
		if task.RepoID == 3 {
			return "", errors.New("agent exploded")
		}
		return fmt.Sprintf(`{"task_id":%d,"drafts":{"enum":[%d]}}`, task.ID, 100+task.ID), nil
	})
	for range 3 {
		select {
		case <-processed:
		case <-time.After(5 * time.Second):
			t.Fatal("consume timed out: task was not handled by run")
		}
	}
	// Terminal state persisted (the consumer finalizes asynchronously; poll and wait).
	var doneCnt, failedCnt int64
	deadline := time.Now().Add(5 * time.Second)
	for {
		doneCnt, failedCnt = countByStatus(t, s, "done"), countByStatus(t, s, "failed")
		if doneCnt == 2 && failedCnt == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("terminal-state persist timeout: done=%d failed=%d, want 2/1", doneCnt, failedCnt)
		}
		time.Sleep(10 * time.Millisecond)
	}
	got, err := s.LatestPerception(3)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "failed" || got.Result != "agent exploded" {
		t.Fatalf("failed task persisted: status=%q result=%q", got.Status, got.Result)
	}
	// Success path: the run's returned result JSON is persisted verbatim (Task 11).
	for _, repo := range []int64{1, 2} {
		okTask, err := s.LatestPerception(repo)
		if err != nil {
			t.Fatal(err)
		}
		want := fmt.Sprintf(`{"task_id":%d,"drafts":{"enum":[%d]}}`, okTask.ID, 100+okTask.ID)
		if okTask.Status != "done" || okTask.Result != want {
			t.Fatalf("a successful task should persist the result JSON returned by run: repo=%d status=%q result=%q want=%q",
				repo, okTask.Status, okTask.Result, want)
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("consumer did not exit with ctx cancellation")
	}
}

// TestStartConsumerNilRun unwired guard: with run == nil it exits directly without starting a goroutine.
func TestStartConsumerNilRun(t *testing.T) {
	s := openQueueStore(t)
	select {
	case <-StartConsumer(context.Background(), s, nil):
	case <-time.After(time.Second):
		t.Fatal("run == nil should exit immediately")
	}
}

func countByStatus(t *testing.T, s *store.Store, status string) int64 {
	t.Helper()
	var n int64
	if err := s.DB().Model(&model.PerceptionTask{}).Where("status = ?", status).
		Count(&n).Error; err != nil {
		t.Fatalf("count %s: %v", status, err)
	}
	return n
}

// TestStartConsumerRecoversPanic: a run panic does not take down the consumer: the task lands failed
// (result carries the panic message) and the queue keeps consuming subsequent tasks.
func TestStartConsumerRecoversPanic(t *testing.T) {
	s := openQueueStore(t)
	for _, repo := range []int64{1, 2} {
		if _, err := s.EnqueuePerception(repo, []string{"enum"}); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	processed := make(chan int64, 2)
	done := StartConsumer(ctx, s, func(_ context.Context, task *model.PerceptionTask) (string, error) {
		processed <- task.ID
		if task.RepoID == 1 {
			panic("agent exploded catastrophically")
		}
		return "", nil
	})
	for range 2 {
		select {
		case <-processed:
		case <-time.After(5 * time.Second):
			t.Fatal("consume timed out")
		}
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		got, err := s.LatestPerception(1)
		if err == nil && got.Status == "failed" {
			if !strings.Contains(got.Result, "panic") || !strings.Contains(got.Result, "exploded") {
				t.Fatalf("failed result should contain panic info, got %q", got.Result)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("panic task did not land as failed: %+v (err=%v)", got, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got, _ := s.LatestPerception(2); got == nil || got.Status != "done" {
		t.Fatalf("after panic the queue should keep consuming repo 2: %+v", got)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("consumer did not exit with ctx cancellation")
	}
}
