// perceive_test.go：POST /api/repos/:id/perceive（Task 8）——202 入队
// {task_id}、同 repo queued 防重入 409、kinds 空/非法子集 400、终态后
// 重新入队 202、无会话 401。复用 designs_test.go 的 app/repo/req 助手。
package server

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func TestHandlePerceiveRepo(t *testing.T) {
	_, st, app, token := designTestApp(t)
	repoID := designRepo(t, st)
	path := fmt.Sprintf("/api/repos/%d/perceive", repoID)

	// 正常入队 → 202 + 非零 task_id。
	code, body := designReq(t, app, token, fiber.MethodPost, path,
		map[string]any{"kinds": []string{"enum", "database"}})
	if code != fiber.StatusAccepted {
		t.Fatalf("首次入队 status = %d, want 202; body=%s", code, body)
	}
	var resp struct {
		TaskID int64 `json:"task_id"`
	}
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatalf("解析响应: %v; body=%s", err, body)
	}
	if resp.TaskID == 0 {
		t.Fatalf("task_id 应非零; body=%s", body)
	}

	// 同 repo queued 态二次入队 → 409。
	if code, body = designReq(t, app, token, fiber.MethodPost, path,
		map[string]any{"kinds": []string{"enum"}}); code != fiber.StatusConflict {
		t.Fatalf("防重入 status = %d, want 409; body=%s", code, body)
	}

	// kinds 校验 → 400。
	for name, payload := range map[string]any{
		"空 kinds": map[string]any{"kinds": []string{}},
		"缺 kinds": map[string]any{},
		"非法 kind": map[string]any{"kinds": []string{"enum", "bogus"}},
	} {
		if code, body = designReq(t, app, token, fiber.MethodPost, path, payload); code != fiber.StatusBadRequest {
			t.Fatalf("%s status = %d, want 400; body=%s", name, code, body)
		}
	}

	// 任务终态后同 repo 可重新入队 → 202。
	task, err := st.ClaimNextPerception()
	if err != nil || task == nil {
		t.Fatalf("认领: task=%v err=%v", task, err)
	}
	if err := st.FinishPerception(task.ID, "", false); err != nil {
		t.Fatal(err)
	}
	if code, _ = designReq(t, app, token, fiber.MethodPost, path,
		map[string]any{"kinds": []string{"redis_key"}}); code != fiber.StatusAccepted {
		t.Fatalf("终态后重新入队 status = %d, want 202", code)
	}

	// 无会话 → 401。
	if code, _ = designReq(t, app, "", fiber.MethodPost, path,
		map[string]any{"kinds": []string{"enum"}}); code != fiber.StatusUnauthorized {
		t.Fatalf("无会话 status = %d, want 401", code)
	}
}

// TestHandleLatestPerception GET /api/repos/:id/perception/latest（Task 9
// 读侧，Task 10 UI 轮询）：入队后返回最近任务（id/status/kinds），无任务
// 404。
func TestHandleLatestPerception(t *testing.T) {
	_, st, app, token := designTestApp(t)
	repoID := designRepo(t, st)
	path := fmt.Sprintf("/api/repos/%d/perception/latest", repoID)

	// 无任务 → 404。
	if code, body := designReq(t, app, token, fiber.MethodGet, path, nil); code != fiber.StatusNotFound {
		t.Fatalf("无任务 status = %d, want 404; body=%s", code, body)
	}

	// 入队（Task 8 路由）→ 读到最近任务。
	if code, body := designReq(t, app, token, fiber.MethodPost,
		fmt.Sprintf("/api/repos/%d/perceive", repoID),
		map[string]any{"kinds": []string{"enum"}}); code != fiber.StatusAccepted {
		t.Fatalf("入队 status = %d, body=%s", code, body)
	}
	code, body := designReq(t, app, token, fiber.MethodGet, path, nil)
	if code != fiber.StatusOK {
		t.Fatalf("latest status = %d, want 200; body=%s", code, body)
	}
	var task struct {
		ID     int64  `json:"id"`
		Status string `json:"status"`
		Kinds  string `json:"kinds"`
	}
	if err := json.Unmarshal([]byte(body), &task); err != nil {
		t.Fatalf("解析响应: %v; body=%s", err, body)
	}
	if task.ID == 0 || task.Status != "queued" || task.Kinds != "enum" {
		t.Fatalf("最近任务不符: %+v; body=%s", task, body)
	}
}
