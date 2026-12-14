package server

import (
	"encoding/json/v2"
	"fmt"
	"testing"

	"sentia/internal/model"
	"sentia/internal/workflow"
)

func TestReleaseProductionAPI(t *testing.T) {
	server, st, app, admin := designTestApp(t)
	server.Engine = workflow.New(st, nil)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	run := workflowsRunFixture(t, st, "release", "B8")
	if err := st.AdvanceFeature(run.FeatureID, "accepted", "qa", 1); err != nil {
		t.Fatal(err)
	}
	rel := &model.Release{FeatureID: run.FeatureID, Version: "v1"}
	if err := st.CreateRelease(rel); err != nil {
		t.Fatal(err)
	}
	if err := st.SetNodeInput(run.ID, "B8", fmt.Sprintf(`{"release_id":%d}`, rel.ID)); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/releases/%d", rel.ID)
	request := func(token, method, suffix string, data any, expected int) {
		t.Helper()
		if code, raw := designReq(t, app, token, method, path+suffix, data); code != expected {
			t.Fatalf("%s %s: got %d, want %d: %s", method, suffix, code, expected, raw)
		}
	}
	draft := model.ReleaseChecklist{"window": {Text: "Sun 12:00 UTC"}}
	request(admin, "PUT", "", map[string]any{"checklist": draft, "production_status": "released"}, 200)
	request(admin, "POST", "/archive", nil, 400)
	if r, err := st.LatestRelease(run.FeatureID); err != nil || r.ProductionStatus != "" || r.Checklist["window"] != draft["window"] {
		t.Fatalf("draft did not persist independently: %+v %v", r, err)
	}
	for _, k := range model.ReleaseKeys {
		draft[k] = model.ReleaseItem{Blank: true}
	}
	u, err := st.CreateUser("qa@example.com", "QA", "pass123", false, []string{"testing"}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	f, err := st.GetFeature(run.FeatureID)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetProjectMember(f.ProjectID, u.ID, "member"); err != nil {
		t.Fatal(err)
	}
	operator, err := st.CreateUser("ops@example.com", "Ops", "pass123", false, []string{"operations"}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetProjectMember(f.ProjectID, operator.ID, "member"); err != nil {
		t.Fatal(err)
	}
	ops, err := st.CreateSession(operator.ID)
	if err != nil {
		t.Fatal(err)
	}
	request(ops, "PUT", "", map[string]any{"checklist": draft}, 200)
	code, raw := designReq(t, app, ops, "GET", path, nil)
	var detail struct {
		WaitingRunID int64 `json:"waiting_run_id"`
	}
	if code != 200 || json.Unmarshal([]byte(raw), &detail) != nil || detail.WaitingRunID != run.ID {
		t.Fatalf("release missing B8 approval action: %d %s", code, raw)
	}
	if code, raw := designReq(t, app, ops, "POST", fmt.Sprintf("/api/runs/%d/nodes/B8/approve", run.ID), nil); code != 200 {
		t.Fatalf("operations approval failed: %d %s", code, raw)
	}
	request(admin, "PUT", "", map[string]any{"checklist": draft}, 400)
	qa, err := st.CreateSession(u.ID)
	if err != nil {
		t.Fatal(err)
	}
	start := map[string]string{"status": "deploying"}
	finish := map[string]string{"status": "released"}
	historical := &model.Release{FeatureID: run.FeatureID, Version: "v0", Status: "archived", WebhookStatus: "delivered"}
	if err := st.CreateRelease(historical); err != nil {
		t.Fatal(err)
	}
	if code, raw := designReq(t, app, ops, "POST", fmt.Sprintf("/api/releases/%d/production", historical.ID), start); code != 409 {
		t.Fatalf("historical archive accepted: %d %s", code, raw)
	}
	request(qa, "POST", "/production", start, 403)
	request(admin, "POST", "/production", finish, 409)
	request(ops, "POST", "/production", start, 200)
	request(admin, "POST", "/production", start, 409)
	late := &model.SystemRequirement{FeatureID: run.FeatureID, Title: "late shard"}
	if err := st.CreateSystemRequirement(late); err != nil {
		t.Fatal(err)
	}
	request(ops, "POST", "/production", finish, 409)
	if r, _ := st.ReleaseForRun(run.ID); r.ReleasedAt != nil || r.ProductionStatus != "deploying" {
		t.Fatalf("undelivered shard did not block production: %+v", r)
	}
	if err := st.DeleteSystemRequirement(late.ID); err != nil {
		t.Fatal(err)
	}
	request(ops, "POST", "/production", finish, 200)
}
