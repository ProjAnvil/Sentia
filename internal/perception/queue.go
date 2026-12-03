// Package perception implements the in-process consumer of the AI perception task queue (Task 8) and the
// perception agent executor (Task 9). The table plus re-entry guard/claim/finalization live in the store
// layer (perception_tasks); this package does the polling consumption + agent assembly; server startup
// wires StartConsumer in Server.Run (run = RunPerception).
package perception

import (
	"context"
	"fmt"
	"time"

	"sentia/internal/logx"
	"sentia/internal/model"
	"sentia/internal/store"
)

// emptyPollInterval: the sleep step when the queue has no candidate task (interruptible by ctx cancellation).
const emptyPollInterval = time.Second

// StartConsumer starts a single consumer goroutine (v1: one in-process consumer): it polls
// ClaimNextPerception, invokes run on a claimed task, then FinishPerception persists the terminal
// state and result. Task 11 run contract: run returns (resultJSON, err) — on success the returned
// JSON is persisted verbatim into app_material_perception_tasks.result (RunPerception's summary carries the
// attributed draft ids that BatchView reads back); a run error -> failed, the error message
// replaces the result. A nil run returns without starting (unwired guard). On ctx cancellation the
// goroutine exits (the in-flight task's run receives the same ctx, and finalization still runs —
// no dangling terminal state); the returned done channel closes on exit, for tests to wait on.
func StartConsumer(ctx context.Context, st *store.Store, run func(context.Context, *model.PerceptionTask) (string, error)) <-chan struct{} {
	done := make(chan struct{})
	if run == nil {
		close(done)
		return done
	}
	go func() {
		defer close(done)
		for {
			select {
			case <-ctx.Done():
				return
			default:
			}
			task, err := st.ClaimNextPerception()
			if err != nil {
				logx.Component(logx.ComponentPerception).Error(fmt.Sprintf("perception: claim failed: %v", err))
				sleepCtx(ctx, emptyPollInterval)
				continue
			}
			if task == nil {
				sleepCtx(ctx, emptyPollInterval)
				continue
			}
			result, runErr := runGuarded(ctx, task, run)
			if runErr != nil {
				result = runErr.Error()
			}
			if err := st.FinishPerception(task.ID, result, runErr != nil); err != nil {
				logx.Component(logx.ComponentPerception).Error(fmt.Sprintf("perception: task %d finalize failed: %v", task.ID, err))
			}
		}
	}()
	return done
}

// runGuarded wraps run with a recover (Task-8 review note): a run panic becomes an error -> task failed,
// instead of piercing the consumer goroutine / the process.
func runGuarded(ctx context.Context, task *model.PerceptionTask, run func(context.Context, *model.PerceptionTask) (string, error)) (result string, err error) {
	defer func() {
		if r := recover(); r != nil {
			result, err = "", fmt.Errorf("panic: %v", r)
		}
	}()
	return run(ctx, task)
}

// sleepCtx: a sleep interruptible by ctx cancellation.
func sleepCtx(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}
