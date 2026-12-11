// defect_drafts_test.go: HTTP contract for the human draft-confirmation gate.
package server

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/model"
)

func TestDefectDraftConfirmAPI(t *testing.T) {
	_, st, app, token := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	f := defectFixture(t, st)
	run := &model.ReviewRun{
		PipelineID: 0, FeatureID: f.ID, BaseSHA: "aaa", HeadSHA: "bbb",
		BaseRef: "refs/heads/main", Trigger: "post_approval",
		Status: "running", Executor: "woca",
	}
	if err := st.CreateReviewRun(run); err != nil {
		t.Fatal(err)
	}
	ev := `[{"file_line":"a.go:1","rule_id":"G404","snippet":"map write"},` +
		`{"file_line":"b.go:20","rule_id":"llm:race"}]`
	id, created, err := st.CreateDefectDraft(run.ID, 0, "race across packages", "major", "two files", ev)
	if err != nil || !created {
		t.Fatalf("CreateDefectDraft = (%d, %v, %v)", id, created, err)
	}

	code, raw := designReq(t, app, token, "POST", fmt.Sprintf("/api/defect-drafts/%d/confirm", id), nil)
	if code != fiber.StatusOK {
		t.Fatalf("confirm = %d %s", code, raw)
	}
	body := map[string]any{}
	if err := json.Unmarshal([]byte(raw), &body); err != nil {
		t.Fatal(err)
	}
	key, _ := body["defect_key"].(string)
	if key == "" {
		t.Fatalf("confirm response lacks defect_key: %s", raw)
	}
	list, err := st.ListDefects("", "", 0, 0)
	if err != nil || len(list) != 1 || list[0].Key != key {
		t.Fatalf("confirmed defect %q not found: %d rows, err=%v", key, len(list), err)
	}
	d := list[0]
	if d.Source != "review" || d.Status != "open" {
		t.Fatalf("confirmed defect source/status = %s/%s, want review/open", d.Source, d.Status)
	}

	code, raw = designReq(t, app, token, "GET", "/api/defect-drafts?status=confirmed", nil)
	if code != fiber.StatusOK {
		t.Fatalf("list = %d %s", code, raw)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0]["defect_id"] == float64(0) {
		t.Fatalf("confirmed draft list = %s, want one row with a defect_id", raw)
	}
}

func TestDefectDraftRejectAPI(t *testing.T) {
	_, st, app, token := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	f := defectFixture(t, st)
	run := &model.ReviewRun{FeatureID: f.ID, Status: "running", Executor: "woca"}
	if err := st.CreateReviewRun(run); err != nil {
		t.Fatal(err)
	}
	id, _, err := st.CreateDefectDraft(run.ID, 0, "noise", "minor", "", `[{"file_line":"a.go:1","rule_id":"G404"}]`)
	if err != nil {
		t.Fatal(err)
	}
	code, raw := designReq(t, app, token, "POST", fmt.Sprintf("/api/defect-drafts/%d/reject", id), nil)
	if code != fiber.StatusOK {
		t.Fatalf("reject = %d %s", code, raw)
	}
	list, err := st.ListDefects("", "", 0, 0)
	if err != nil || len(list) != 0 {
		t.Fatalf("reject created formal defects: %d rows, err=%v", len(list), err)
	}
}
