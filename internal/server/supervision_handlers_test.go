// supervision_handlers_test.go: the human supervision inbox returns only work the caller
// can actually act on. Each category is filtered by the same permission its decision
// endpoint enforces (gate:confirm + role, entity:write, defect:write) and by project scope.
package server

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/model"
	"sentia/internal/store"
)

type supervisionInbox struct {
	Gates        []map[string]any `json:"gates"`
	Reviews      []map[string]any `json:"reviews"`
	Designs      []map[string]any `json:"designs"`
	DefectDrafts []map[string]any `json:"defect_drafts"`
	Counts       map[string]any   `json:"counts"`
}

func getSupervisionInbox(t *testing.T, app *fiber.App, token string) supervisionInbox {
	t.Helper()
	code, raw := designReq(t, app, token, "GET", "/api/supervision/pending", nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET /api/supervision/pending = %d %s", code, raw)
	}
	var out supervisionInbox
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatalf("decode inbox: %v (%s)", err, raw)
	}
	return out
}

// idsOf collects the numeric field under key from a decoded row slice.
func idsOf(rows []map[string]any, key string) map[int64]bool {
	out := map[int64]bool{}
	for _, r := range rows {
		if v, ok := r[key].(float64); ok {
			out[int64(v)] = true
		}
	}
	return out
}

func TestSupervisionPendingInboxFiltersByActionAndScope(t *testing.T) {
	_, st, app, admin := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	p1 := &model.Project{Key: "P1001", Name: "sup-p1"}
	p2 := &model.Project{Key: "P1002", Name: "sup-p2"}
	for _, p := range []*model.Project{p1, p2} {
		if err := st.CreateProject(p); err != nil {
			t.Fatal(err)
		}
	}
	r1 := &model.Repo{ProjectID: p1.ID, Name: "sup-r1", URL: t.TempDir()}
	r2 := &model.Repo{ProjectID: p2.ID, Name: "sup-r2", URL: t.TempDir()}
	for _, r := range []*model.Repo{r1, r2} {
		if err := st.CreateRepo(r, ""); err != nil {
			t.Fatal(err)
		}
	}
	f1 := &model.Feature{ProjectID: p1.ID, Title: "feat-p1", Description: "d"}
	f2 := &model.Feature{ProjectID: p2.ID, Title: "feat-p2", Description: "d"}
	for _, f := range []*model.Feature{f1, f2} {
		if err := st.CreateFeature(f); err != nil {
			t.Fatal(err)
		}
	}

	mk := func(email, group, role string, projID int64) *model.User {
		u, err := st.CreateUser(email, email, "pass123", false, []string{group}, model.CredentialStateNormal)
		if err != nil {
			t.Fatal(err)
		}
		if projID > 0 {
			if err := st.SetProjectMember(projID, u.ID, role); err != nil {
				t.Fatal(err)
			}
		}
		return u
	}
	dev1 := mk("sup-dev1@test.local", "development", "member", p1.ID)
	dev2 := mk("sup-dev2@test.local", "development", "member", p2.ID)
	prod := mk("sup-product@test.local", "product", "member", p1.ID)
	outsider := mk("sup-outsider@test.local", "development", "", 0)

	// Gates: waiting_gate node on a waiting_gate run, gate_role = development.
	mkGate := func(f *model.Feature, key string) {
		run := &model.WorkflowRun{Key: key, FeatureID: f.ID, Status: "waiting_gate", CurrentNode: "B3"}
		if err := st.DB().Create(run).Error; err != nil {
			t.Fatal(err)
		}
		node := &model.WorkflowNode{RunID: run.ID, NodeID: "B3", Step: 3, Title: "gate " + key, Status: "waiting_gate", GateRole: "development"}
		if err := st.DB().Create(node).Error; err != nil {
			t.Fatal(err)
		}
	}
	mkGate(f1, "WF9001")
	mkGate(f2, "WF9002")

	// Pipeline reviews: one dispatched by dev1 (own delivery, hidden from dev1), one by someone else.
	mkReview := func(f *model.Feature, createdBy string) int64 {
		pl := &model.AgentPipeline{FeatureID: f.ID, Status: "waiting_review", CreatedBy: createdBy}
		if err := st.DB().Create(pl).Error; err != nil {
			t.Fatal(err)
		}
		return pl.ID
	}
	reviewOwn := mkReview(f1, dev1.Name)
	reviewOther := mkReview(f1, "dispatcher@test.local")
	reviewP2 := mkReview(f2, "dispatcher@test.local")

	// Pending design versions: AI draft in each project.
	if _, _, err := st.UpsertDesignDraft(store.DesignKindEnum, &model.EnumDesign{
		RepoID: r1.ID, Code: "SupStatus", Name: "status", ValuesJSON: `[{"value":0}]`, Source: "ai",
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.UpsertDesignDraft(store.DesignKindEnum, &model.EnumDesign{
		RepoID: r2.ID, Code: "SupStatus2", Name: "status", ValuesJSON: `[{"value":0}]`, Source: "ai",
	}); err != nil {
		t.Fatal(err)
	}

	// Review-agent defect drafts: one per project.
	mkDraft := func(f *model.Feature, r *model.Repo, title string) {
		run := &model.ReviewRun{
			FeatureID: f.ID, RepoID: r.ID, BaseSHA: "aaa", HeadSHA: "bbb",
			BaseRef: "refs/heads/main", Trigger: "post_approval", Status: "running", Executor: "woca",
		}
		if err := st.CreateReviewRun(run); err != nil {
			t.Fatal(err)
		}
		id, created, err := st.CreateDefectDraft(run.ID, 0, title, "major", "d", `[{"file_line":"a.go:1"}]`)
		if err != nil || !created {
			t.Fatalf("CreateDefectDraft(%s) = (%d, %v, %v)", title, id, created, err)
		}
	}
	mkDraft(f1, r1, "draft-p1")
	mkDraft(f2, r2, "draft-p2")

	// dev1: sees p1 items it may act on; own delivery excluded (D6).
	in1 := getSupervisionInbox(t, app, workflowSession(t, st, dev1.ID))
	if len(in1.Gates) != 1 {
		t.Fatalf("dev1 gates = %d, want 1 (p1 only)", len(in1.Gates))
	}
	if got := idsOf(in1.Reviews, "pipeline_id"); len(got) != 1 || !got[reviewOther] || got[reviewOwn] {
		t.Fatalf("dev1 reviews = %v, want only non-self %d (own %d hidden)", got, reviewOther, reviewOwn)
	}
	if len(in1.Designs) != 1 || len(in1.DefectDrafts) != 1 {
		t.Fatalf("dev1 designs/defects = %d/%d, want 1/1", len(in1.Designs), len(in1.DefectDrafts))
	}
	if in1.Counts["total"] != float64(4) {
		t.Fatalf("dev1 counts = %v, want total 4", in1.Counts)
	}
	if in1.Designs[0]["registry_design_id"] == "" || in1.Designs[0]["kind"] != "enum" || in1.Designs[0]["status"] != "draft" {
		t.Fatalf("dev1 design row lacks DS key, kind, or draft status: %v", in1.Designs[0])
	}

	// dev2: member of p2 only, no p1 row leaks.
	in2 := getSupervisionInbox(t, app, workflowSession(t, st, dev2.ID))
	if len(in2.Gates) != 1 || len(in2.Reviews) != 1 || len(in2.Designs) != 1 || len(in2.DefectDrafts) != 1 {
		t.Fatalf("dev2 inbox sizes = %d/%d/%d/%d, want 1/1/1/1",
			len(in2.Gates), len(in2.Reviews), len(in2.Designs), len(in2.DefectDrafts))
	}
	if idsOf(in2.Reviews, "pipeline_id")[reviewOther] || idsOf(in2.Reviews, "pipeline_id")[reviewOwn] {
		t.Fatalf("dev2 sees a p1 review: %v", in2.Reviews)
	}
	if got := idsOf(in2.Reviews, "pipeline_id"); !got[reviewP2] {
		t.Fatalf("dev2 missing p2 review: %v", got)
	}

	// product member of p1: lacks entity:write, defect:write, and the development/architect gate role.
	inProd := getSupervisionInbox(t, app, workflowSession(t, st, prod.ID))
	if n := len(inProd.Gates) + len(inProd.Reviews) + len(inProd.Designs) + len(inProd.DefectDrafts); n != 0 {
		t.Fatalf("product member sees %d supervised items it cannot act on: %+v", n, inProd)
	}

	// development user with no project membership: empty inbox.
	inOut := getSupervisionInbox(t, app, workflowSession(t, st, outsider.ID))
	if n := len(inOut.Gates) + len(inOut.Reviews) + len(inOut.Designs) + len(inOut.DefectDrafts); n != 0 {
		t.Fatalf("non-member sees %d supervised items: %+v", n, inOut)
	}

	// admin: org-wide view.
	inAdmin := getSupervisionInbox(t, app, admin)
	if len(inAdmin.Gates) != 2 || len(inAdmin.Reviews) != 3 || len(inAdmin.Designs) != 2 || len(inAdmin.DefectDrafts) != 2 {
		t.Fatalf("admin inbox sizes = %d/%d/%d/%d, want 2/3/2/2",
			len(inAdmin.Gates), len(inAdmin.Reviews), len(inAdmin.Designs), len(inAdmin.DefectDrafts))
	}

	// The legacy gate queue keeps the same shape and the same p1-only scope for dev1.
	code, raw := designReq(t, app, workflowSession(t, st, dev1.ID), "GET", "/api/gates/pending", nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET /api/gates/pending = %d %s", code, raw)
	}
	var gates []map[string]any
	if err := json.Unmarshal([]byte(raw), &gates); err != nil {
		t.Fatal(err)
	}
	if len(gates) != 1 || fmt.Sprint(gates[0]["feature_id"]) != fmt.Sprint(f1.ID) {
		t.Fatalf("legacy gates queue = %v, want the one p1 gate", gates)
	}
}
