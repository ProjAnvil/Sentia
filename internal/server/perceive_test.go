// perceive_test.go: POST /api/repos/:id/perceive (Task 8) — 202 enqueues
// {task_id}, same-repo queued re-entry guard 409, kinds empty/invalid subset 400, re-enqueue
// after a terminal state 202, no session 401. Reuses the app/repo/req helpers from designs_test.go.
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

	// Normal enqueue → 202 + non-zero task_id.
	code, body := designReq(t, app, token, fiber.MethodPost, path,
		map[string]any{"kinds": []string{"enum", "database"}})
	if code != fiber.StatusAccepted {
		t.Fatalf("first enqueue status = %d, want 202; body=%s", code, body)
	}
	var resp struct {
		TaskID int64 `json:"task_id"`
	}
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatalf("parse response: %v; body=%s", err, body)
	}
	if resp.TaskID == 0 {
		t.Fatalf("task_id should be nonzero; body=%s", body)
	}

	// Second enqueue while the same repo is queued → 409.
	if code, body = designReq(t, app, token, fiber.MethodPost, path,
		map[string]any{"kinds": []string{"enum"}}); code != fiber.StatusConflict {
		t.Fatalf("reentry guard status = %d, want 409; body=%s", code, body)
	}

	// kinds validation → 400.
	for name, payload := range map[string]any{
		"空 kinds": map[string]any{"kinds": []string{}},
		"缺 kinds": map[string]any{},
		"非法 kind": map[string]any{"kinds": []string{"enum", "bogus"}},
	} {
		if code, body = designReq(t, app, token, fiber.MethodPost, path, payload); code != fiber.StatusBadRequest {
			t.Fatalf("%s status = %d, want 400; body=%s", name, code, body)
		}
	}

	// After the task reaches a terminal state the same repo can enqueue again → 202.
	task, err := st.ClaimNextPerception()
	if err != nil || task == nil {
		t.Fatalf("claim: task=%v err=%v", task, err)
	}
	if err := st.FinishPerception(task.ID, "", false); err != nil {
		t.Fatal(err)
	}
	if code, _ = designReq(t, app, token, fiber.MethodPost, path,
		map[string]any{"kinds": []string{"redis_key"}}); code != fiber.StatusAccepted {
		t.Fatalf("after a terminal state, re-enqueue status = %d, want 202", code)
	}

	// No session → 401.
	if code, _ = designReq(t, app, "", fiber.MethodPost, path,
		map[string]any{"kinds": []string{"enum"}}); code != fiber.StatusUnauthorized {
		t.Fatalf("no session status = %d, want 401", code)
	}
}

// TestHandleLatestPerception GET /api/repos/:id/perception/latest (Task 9
// read side, Task 10 UI polling): after enqueueing it returns the latest task (id/status/kinds); no task
// yields 404.
func TestHandleLatestPerception(t *testing.T) {
	_, st, app, token := designTestApp(t)
	repoID := designRepo(t, st)
	path := fmt.Sprintf("/api/repos/%d/perception/latest", repoID)

	// No task → 404.
	if code, body := designReq(t, app, token, fiber.MethodGet, path, nil); code != fiber.StatusNotFound {
		t.Fatalf("no task status = %d, want 404; body=%s", code, body)
	}

	// Enqueue (Task 8 route) → the latest task is readable.
	if code, body := designReq(t, app, token, fiber.MethodPost,
		fmt.Sprintf("/api/repos/%d/perceive", repoID),
		map[string]any{"kinds": []string{"enum"}}); code != fiber.StatusAccepted {
		t.Fatalf("enqueue status = %d, body=%s", code, body)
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
		t.Fatalf("parse response: %v; body=%s", err, body)
	}
	if task.ID == 0 || task.Status != "queued" || task.Kinds != "enum" {
		t.Fatalf("latest task mismatch: %+v; body=%s", task, body)
	}
}
