package server

import (
	"fmt"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/model"
)

// TestReviewGateRequiresGateConfirmRole covers AC7: dispatching and approving a
// coding pipeline cannot be done with the same permission scope.
func TestReviewGateRequiresGateConfirmRole(t *testing.T) {
	_, st, app, admin := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	feat := &model.Feature{ProjectID: 0, Title: "review-gate", Description: "d"}
	p := &model.Project{Name: "review-gate-project"}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	feat.ProjectID = p.ID
	if err := st.CreateFeature(feat); err != nil {
		t.Fatal(err)
	}
	pl := &model.AgentPipeline{FeatureID: feat.ID, Status: "waiting_review"}
	if err := st.DB().Create(pl).Error; err != nil {
		t.Fatal(err)
	}
	mk := func(email, group string) *model.User {
		u, err := st.CreateUser(email, email, "pass123", false, []string{group}, model.CredentialStateNormal)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.SetProjectMember(p.ID, u.ID, "member"); err != nil {
			t.Fatal(err)
		}
		return u
	}
	developer := mk("review-developer@test.local", "development")
	if err := st.DB().Model(&model.AgentPipeline{}).Where("id = ?", pl.ID).
		Update("created_by", developer.Name).Error; err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/pipelines/%d/review", pl.ID)
	// The dispatcher cannot approve its own delivery.
	if code, raw := designReq(t, app, workflowSession(t, st, developer.ID), "POST", path,
		map[string]any{"approve": true}); code != fiber.StatusForbidden {
		t.Fatalf("developer review = %d %s, want 403", code, raw)
	}
	// architect has gate:confirm and is a project member.
	arch := mk("review-architect@test.local", "architect")
	if code, raw := designReq(t, app, workflowSession(t, st, arch.ID), "POST", path,
		map[string]any{"approve": true}); code != fiber.StatusOK {
		t.Fatalf("architect review = %d %s, want 200", code, raw)
	}
	got, err := st.GetPipeline(pl.ID)
	if err != nil || got.Status != "success" {
		t.Fatalf("pipeline status after approval = %+v %v", got, err)
	}
	_ = admin
}

// TestDispatchLedgerEndpoint covers AC4: the ledger is project-scoped and lists
// the stage -> agent identity for each dispatch.
func TestDispatchLedgerEndpoint(t *testing.T) {
	_, st, app, admin := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	p1 := &model.Project{Name: "ledger-p1"}
	p2 := &model.Project{Name: "ledger-p2"}
	if err := st.CreateProject(p1); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateProject(p2); err != nil {
		t.Fatal(err)
	}
	for _, d := range []*model.AgentDispatch{
		{Stage: "B4", AgentID: "docgen", ProjectID: p1.ID},
		{Stage: "B5.5", AgentID: "woca", ProjectID: p1.ID},
		{Stage: "B5.5", AgentID: "claude", ProjectID: p2.ID},
	} {
		if err := st.RecordDispatch(d); err != nil {
			t.Fatal(err)
		}
	}
	code, raw := designReq(t, app, admin, "GET", "/api/agent-dispatches", nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET /api/agent-dispatches = %d %s", code, raw)
	}
	rows := []map[string]any{}
	if err := jsonUnmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("ledger rows = %d, want 3", len(rows))
	}
	for _, r := range rows {
		if r["stage"] == "" || r["agent_id"] == "" {
			t.Fatalf("ledger row lacks stage/agent: %v", r)
		}
	}
}

// TestDepartmentGateRole covers AC10: a department node owning a gate role
// grants that role to its members.
func TestDepartmentGateRole(t *testing.T) {
	s, st, _, _ := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	u, err := st.CreateUser("dept-user@test.local", "dept-user", "pass123", false, nil, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	node := &model.OrgNode{Name: "Platform Department", Type: model.OrgNodeTypeDepartment,
		GateRole: "architect", ProjectIDs: "1,2"}
	if err := st.DB().Create(node).Error; err != nil {
		t.Fatal(err)
	}
	if s.gateRoleAllowed(u, "architect") {
		t.Fatal("gate role granted before department membership")
	}
	if err := st.DB().Create(&model.UserOrgNode{UserID: u.ID, NodeID: node.ID}).Error; err != nil {
		t.Fatal(err)
	}
	if !s.gateRoleAllowed(u, "architect") {
		t.Fatal("department node did not grant its gate role")
	}
	ids := st.DepartmentProjectIDs(u.ID)
	if len(ids) != 2 || ids[0] != 1 || ids[1] != 2 {
		t.Fatalf("department project ids = %v, want [1 2]", ids)
	}
}
