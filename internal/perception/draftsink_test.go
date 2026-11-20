// draftsink_test.go: Task 11 draft-id sink, full-flow side — RunPerception's returned result JSON
// carries "drafts":{kind:[ids]} collected from design_upsert_draft tool results (ids match the
// persisted draft rows), and the consumer's new run contract persists that JSON into
// perception_tasks.result (the source BatchView reads draft_ids from). External package
// (perception_test) to reuse the scriptedModel/newDeps helpers from agent_test.go.
package perception_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/projanvil/langchain-golang/core/messages"

	"sentia/internal/model"
	"sentia/internal/perception"
	"sentia/internal/store"
)

// runResult decodes RunPerception's returned summary JSON.
type runResult struct {
	TaskID     int64              `json:"task_id"`
	ModelCalls int                `json:"model_calls"`
	ToolCalls  int                `json:"tool_calls"`
	Drafts     map[string][]int64 `json:"drafts"`
}

// TestRunPerceptionResultCarriesDraftIDs: two design_upsert_draft calls (enum + database) sink
// their returned ids into the result summary, strictly matching the persisted draft rows.
func TestRunPerceptionResultCarriesDraftIDs(t *testing.T) {
	st := openPerceptionStore(t)
	repoID := perceptionRepo(t, st)
	m := &scriptedModel{responses: []messages.Message{
		scriptToolCall("c1", "sentia_sentia_design_upsert_draft", map[string]any{
			"kind": "enum", "repo_id": repoID, "code": "OrderStatus", "name": "订单状态",
			"values_json": `[{"value":0,"label":"待支付"}]`,
		}),
		scriptToolCall("c2", "sentia_sentia_design_upsert_draft", map[string]any{
			"kind": "database", "repo_id": repoID, "name": "订单库", "description": "订单库表结构",
		}),
		messages.AI("感知完成：产出枚举与数据库设计草稿。"),
	}}
	task := &model.PerceptionTask{ID: 21, RepoID: repoID, Kinds: "enum,database"}

	result, err := perception.RunPerception(context.Background(), task, newDeps(t, st, m))
	if err != nil {
		t.Fatalf("RunPerception: %v", err)
	}
	var sum runResult
	if err := json.Unmarshal([]byte(result), &sum); err != nil {
		t.Fatalf("result is not JSON: %q (%v)", result, err)
	}
	if sum.TaskID != 21 || sum.ToolCalls != 2 || sum.ModelCalls < 3 {
		t.Fatalf("summary counts wrong: %+v", sum)
	}

	enumList, err := st.ListDesigns(store.DesignKindEnum, repoID)
	if err != nil {
		t.Fatal(err)
	}
	enums := enumList.([]model.EnumDesign)
	dbList, err := st.ListDesigns(store.DesignKindDatabase, repoID)
	if err != nil {
		t.Fatal(err)
	}
	dbs := dbList.([]model.DatabaseDesign)
	if len(enums) != 1 || len(dbs) != 1 {
		t.Fatalf("persisted rows: enums=%d dbs=%d, want 1/1", len(enums), len(dbs))
	}
	if ids := sum.Drafts["enum"]; len(ids) != 1 || ids[0] != enums[0].ID {
		t.Fatalf("drafts[enum] = %v, want [%d] (the persisted row id)", ids, enums[0].ID)
	}
	if ids := sum.Drafts["database"]; len(ids) != 1 || ids[0] != dbs[0].ID {
		t.Fatalf("drafts[database] = %v, want [%d]", ids, dbs[0].ID)
	}
}

// TestConsumerPersistsRunResult: the Task 11 run contract end to end — a run func returning
// (resultJSON, error) has its JSON persisted verbatim into app_material_perception_tasks.result on success.
func TestConsumerPersistsRunResult(t *testing.T) {
	st := openPerceptionStore(t)
	repoID := perceptionRepo(t, st)
	taskID, err := st.EnqueuePerception(repoID, []string{"enum"})
	if err != nil {
		t.Fatal(err)
	}
	m := &scriptedModel{responses: []messages.Message{
		scriptToolCall("c1", "sentia_sentia_design_upsert_draft", map[string]any{
			"kind": "enum", "repo_id": repoID, "code": "SinkStatus", "name": "回集枚举",
		}),
		messages.AI("完成。"),
	}}
	deps := newDeps(t, st, m)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := perception.StartConsumer(ctx, st, func(ctx context.Context, task *model.PerceptionTask) (string, error) {
		return perception.RunPerception(ctx, task, deps)
	})
	deadline := time.Now().Add(10 * time.Second)
	for {
		got, err := st.LatestPerception(repoID)
		if err == nil && got.Status == "done" {
			if got.ID != taskID {
				t.Fatalf("finalized task id = %d, want %d", got.ID, taskID)
			}
			var sum runResult
			if err := json.Unmarshal([]byte(got.Result), &sum); err != nil {
				t.Fatalf("persisted result is not JSON: %q (%v)", got.Result, err)
			}
			list, err := st.ListDesigns(store.DesignKindEnum, repoID)
			if err != nil {
				t.Fatal(err)
			}
			rows := list.([]model.EnumDesign)
			if len(rows) != 1 {
				t.Fatalf("persisted enum drafts = %d, want 1", len(rows))
			}
			if ids := sum.Drafts["enum"]; len(ids) != 1 || ids[0] != rows[0].ID {
				t.Fatalf("persisted drafts[enum] = %v, want [%d]", ids, rows[0].ID)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("task not finalized within deadline: %+v (err=%v)", got, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("consumer did not exit after ctx cancel")
	}
}
