// Package perception 实现 AI 感知任务队列的进程内消费者（Task 8）。
// 表与防重入/认领/收尾在 store 层（perception_tasks），本包只做轮询消费；
// 真实执行体（agent run 函数）由 Task 9 接线——服务端启动暂不调用
// StartConsumer（当前无调用方，仅测试注入 fake run）。
package perception

import (
	"context"
	"log"
	"time"

	"sentia/internal/model"
	"sentia/internal/store"
)

// emptyPollInterval 空轮询间隔：队列无候选任务时的休眠步长（可被 ctx 取消打断）。
const emptyPollInterval = time.Second

// StartConsumer 启动单个消费 goroutine（v1 进程内单消费者）：轮询
// ClaimNextPerception，认领到任务即调 run，随后 FinishPerception 落终态
// （run 出错 → failed + 错误信息进 result）。run == nil 时直接返回不启动
// （未接线守卫）。ctx 取消后 goroutine 退出（在途任务的 run 收到同一 ctx，
// 收尾仍会执行——终态不悬空）；返回的 done channel 在退出时关闭，供测试
// 与 Task 9 等待用。
func StartConsumer(ctx context.Context, st *store.Store, run func(context.Context, *model.PerceptionTask) error) <-chan struct{} {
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
				log.Printf("perception: 认领失败: %v", err)
				sleepCtx(ctx, emptyPollInterval)
				continue
			}
			if task == nil {
				sleepCtx(ctx, emptyPollInterval)
				continue
			}
			runErr := run(ctx, task)
			result := ""
			if runErr != nil {
				result = runErr.Error()
			}
			if err := st.FinishPerception(task.ID, result, runErr != nil); err != nil {
				log.Printf("perception: 任务 %d 收尾失败: %v", task.ID, err)
			}
		}
	}()
	return done
}

// sleepCtx 可被 ctx 取消打断的休眠。
func sleepCtx(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}
