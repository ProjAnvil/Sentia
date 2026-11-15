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
		t.Fatalf("首次入队: %v", err)
	}
	if id1 == 0 {
		t.Fatal("首次入队应返回非零 task id")
	}
	if _, err := s.EnqueuePerception(1, []string{"enum"}); !errors.Is(err, store.ErrPerceptionRunning) {
		t.Fatalf("同 repo queued 态二次入队 = %v, want ErrPerceptionRunning", err)
	}
	task, err := s.ClaimNextPerception()
	if err != nil || task == nil {
		t.Fatalf("认领: task=%v err=%v", task, err)
	}
	if _, err := s.EnqueuePerception(1, []string{"enum"}); !errors.Is(err, store.ErrPerceptionRunning) {
		t.Fatalf("同 repo running 态二次入队 = %v, want ErrPerceptionRunning", err)
	}
	if _, err := s.EnqueuePerception(2, []string{"redis_key"}); err != nil {
		t.Fatalf("不同 repo 入队应放行: %v", err)
	}
	if _, err := s.EnqueuePerception(3, nil); err == nil {
		t.Fatal("空 kinds 应报错")
	}
	if _, err := s.EnqueuePerception(3, []string{"enum", "bogus"}); err == nil {
		t.Fatal("非法 kind 应报错")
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
			t.Fatalf("#%d 入队: %v", i, err)
		}
		task, err := s.ClaimNextPerception()
		if err != nil || task == nil {
			t.Fatalf("#%d 认领: task=%v err=%v", i, task, err)
		}
		if task.ID != id {
			t.Fatalf("#%d 认领了 id=%d, want 本轮入队 id=%d（上轮残留泄漏）", i, task.ID, id)
		}
		if err := s.FinishPerception(task.ID, "result", failed); err != nil {
			t.Fatalf("#%d 收尾: %v", i, err)
		}
		if _, err := s.EnqueuePerception(repo, []string{"enum"}); err != nil {
			t.Fatalf("终态(failed=%v)后同 repo 重新入队应放行: %v", failed, err)
		}
		// Drain the tasks enqueued this round so the next round starts from an empty queue.
		left, err := s.ClaimNextPerception()
		if err != nil || left == nil {
			t.Fatalf("#%d 排空: task=%v err=%v", i, left, err)
		}
		if err := s.FinishPerception(left.ID, "result", true); err != nil {
			t.Fatalf("#%d 排空收尾: %v", i, err)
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
			t.Fatalf("入队 repo %d: %v", repo, err)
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
				t.Errorf("并发认领: %v", err)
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
		t.Fatalf("并发认领到 %d 条, want 2（互斥失败或遗漏）: %v", len(claimed), claimed)
	}
	sort.Slice(enqueued, func(i, j int) bool { return enqueued[i] < enqueued[j] })
	sort.Slice(claimed, func(i, j int) bool { return claimed[i] < claimed[j] })
	for i := range claimed {
		if claimed[i] != enqueued[i] {
			t.Fatalf("认领结果 %v 与入队 %v 不一致（重复认领同一行）", claimed, enqueued)
		}
	}
	if task, err := s.ClaimNextPerception(); err != nil || task != nil {
		t.Fatalf("空队列认领 = (%v, %v), want (nil, nil)", task, err)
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
		t.Fatalf("认领: task=%v err=%v", task, err)
	}
	if task.Status != "running" {
		t.Fatalf("认领后 status = %q, want running", task.Status)
	}
	if task.StartedAt.IsZero() {
		t.Fatal("认领后 started_at 应置位")
	}
	if err := s.FinishPerception(task.ID, `{"enums":2}`, false); err != nil {
		t.Fatal(err)
	}
	got, err := s.LatestPerception(1)
	if err != nil {
		t.Fatalf("LatestPerception: %v", err)
	}
	if got.Status != "done" || got.Result != `{"enums":2}` || got.FinishedAt.IsZero() {
		t.Fatalf("done 落库错误: status=%q result=%q finished_at=%v", got.Status, got.Result, got.FinishedAt)
	}
	// failed: the error message goes into Result.
	if _, err := s.EnqueuePerception(2, []string{"database"}); err != nil {
		t.Fatal(err)
	}
	t2, err := s.ClaimNextPerception()
	if err != nil || t2 == nil {
		t.Fatalf("认领 #2: task=%v err=%v", t2, err)
	}
	if err := s.FinishPerception(t2.ID, "agent exploded", true); err != nil {
		t.Fatal(err)
	}
	got2, err := s.LatestPerception(2)
	if err != nil {
		t.Fatal(err)
	}
	if got2.Status != "failed" || got2.Result != "agent exploded" || got2.FinishedAt.IsZero() {
		t.Fatalf("failed 落库错误: status=%q result=%q", got2.Status, got2.Result)
	}
	// After done, re-enqueue the same repo → LatestPerception returns the newer one.
	newID, err := s.EnqueuePerception(1, []string{"enum"})
	if err != nil {
		t.Fatalf("done 后重新入队: %v", err)
	}
	got3, err := s.LatestPerception(1)
	if err != nil {
		t.Fatal(err)
	}
	if got3.ID != newID || got3.Status != "queued" {
		t.Fatalf("LatestPerception 应取最新: id=%d status=%q, want id=%d status=queued",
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
		t.Fatalf("认领 #1: task=%v err=%v", first, err)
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
		t.Fatalf("认领 #2: task=%v err=%v（应认领 repo2）", claimed, err)
	}

	n, err := s.FailStalePerceptions()
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("清扫应影响 2 行（running+queued）, got %d", n)
	}
	for _, repo := range []int64{2, 3} {
		got, err := s.LatestPerception(repo)
		if err != nil {
			t.Fatalf("LatestPerception(%d): %v", repo, err)
		}
		if got.Status != "failed" || got.Result != "进程重启中断" || got.FinishedAt.IsZero() {
			t.Fatalf("repo %d 残留应置 failed（进程重启中断）: status=%q result=%q finished_at=%v",
				repo, got.Status, got.Result, got.FinishedAt)
		}
	}
	done, err := s.LatestPerception(1)
	if err != nil {
		t.Fatal(err)
	}
	if done.Status != "done" || done.Result != "ok" {
		t.Fatalf("done 行不应被清扫: status=%q result=%q", done.Status, done.Result)
	}
	// Idempotent: 0 rows when nothing is stale.
	if n, err := s.FailStalePerceptions(); err != nil || n != 0 {
		t.Fatalf("二次清扫应 0 行, got n=%d err=%v", n, err)
	}
	// After the sweep the same repo can enqueue again (the 409 lock is lifted).
	if _, err := s.EnqueuePerception(2, []string{"enum"}); err != nil {
		t.Fatalf("清扫后 repo2 重新入队应放行: %v", err)
	}
}

// TestStartConsumer consumer-goroutine full flow (fake run): claim → run →
// FinishPerception (done + the run's result JSON persisted on success / failed + message on
// error — the Task 11 run contract); exits after ctx cancel.
func TestStartConsumer(t *testing.T) {
	s := openQueueStore(t)
	for _, repo := range []int64{1, 2, 3} {
		if _, err := s.EnqueuePerception(repo, []string{"enum"}); err != nil {
			t.Fatalf("入队 repo %d: %v", repo, err)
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
			t.Fatal("消费超时：任务未被 run 处理")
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
			t.Fatalf("终态落库超时: done=%d failed=%d, want 2/1", doneCnt, failedCnt)
		}
		time.Sleep(10 * time.Millisecond)
	}
	got, err := s.LatestPerception(3)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "failed" || got.Result != "agent exploded" {
		t.Fatalf("失败任务落库: status=%q result=%q", got.Status, got.Result)
	}
	// Success path: the run's returned result JSON is persisted verbatim (Task 11).
	for _, repo := range []int64{1, 2} {
		okTask, err := s.LatestPerception(repo)
		if err != nil {
			t.Fatal(err)
		}
		want := fmt.Sprintf(`{"task_id":%d,"drafts":{"enum":[%d]}}`, okTask.ID, 100+okTask.ID)
		if okTask.Status != "done" || okTask.Result != want {
			t.Fatalf("成功任务应落 run 返回的 result JSON: repo=%d status=%q result=%q want=%q",
				repo, okTask.Status, okTask.Result, want)
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("consumer 未随 ctx 取消退出")
	}
}

// TestStartConsumerNilRun unwired guard: with run == nil it exits directly without starting a goroutine.
func TestStartConsumerNilRun(t *testing.T) {
	s := openQueueStore(t)
	select {
	case <-StartConsumer(context.Background(), s, nil):
	case <-time.After(time.Second):
		t.Fatal("run == nil 应立即退出")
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
			t.Fatal("消费超时")
		}
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		got, err := s.LatestPerception(1)
		if err == nil && got.Status == "failed" {
			if !strings.Contains(got.Result, "panic") || !strings.Contains(got.Result, "exploded") {
				t.Fatalf("failed result 应含 panic 信息, got %q", got.Result)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("panic 任务未落 failed: %+v (err=%v)", got, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got, _ := s.LatestPerception(2); got == nil || got.Status != "done" {
		t.Fatalf("panic 后队列应继续消费 repo 2: %+v", got)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("consumer 未随 ctx 取消退出")
	}
}
