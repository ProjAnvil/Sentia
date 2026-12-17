// workflows_test.go: workflows page backend (plan 2026-11-15 Task 1) — GET /api/runs
// global list shape/filter/order through the full HTTP stack, and the gate
// ownership assign API POST /runs/:id/nodes/:node/assign: happy path (assigner
// holds gate:confirm, target is in the gate group), admin-bypass target,
// wrong-group target 403 GATE_ROLE_REQUIRED (no write), non-waiting node 409
// GATE_NOT_WAITING, caller without gate:confirm 403 PERM_DENIED, bad user_id
// 400 VALIDATION_INVALID_PARAM.
package server

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
	"sentia/internal/model"
	"sentia/internal/store"
)

// workflowsRunFixture creates a project + feature + run whose given node is left
// waiting at its gate (node + run status synced the way the engine does).
func workflowsRunFixture(t *testing.T, st *store.Store, featureTitle, node string) *model.WorkflowRun {
	t.Helper()
	p := &model.Project{Name: "wf-proj-" + featureTitle}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	f := &model.Feature{ProjectID: p.ID, Title: featureTitle, Description: "d"}
	if err := st.CreateFeature(f); err != nil {
		t.Fatal(err)
	}
	run, err := st.CreateRun(f.ID, 0, "starter")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetNodeStatus(run.ID, node, "waiting_gate", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := st.SetRunStatus(run.ID, "waiting_gate", node); err != nil {
		t.Fatal(err)
	}
	return run
}

func TestSubmitAcceptanceEnvironment(t *testing.T) {
	_, st, app, token := designTestApp(t)
	run := workflowsRunFixture(t, st, "acceptance", "B7")
	if err := st.AdvanceFeature(run.FeatureID, "in_test", "tester", 1); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/runs/%d/acceptance", run.ID)
	advance := fmt.Sprintf("/api/features/%d/advance", run.FeatureID)
	if code, raw := designReq(t, app, token, "POST", advance, map[string]string{"to": "accepted"}); code != 409 {
		t.Fatalf("manual advance bypassed acceptance: %d %s", code, raw)
	}
	for _, tc := range []struct {
		env  string
		code int
	}{{"  ", 400}, {" UAT-East ", 200}, {"another", 409}} {
		if code, raw := designReq(t, app, token, "POST", path, map[string]string{"environment": tc.env}); code != tc.code {
			t.Fatalf("submit %q: %d %s", tc.env, code, raw)
		}
	}
	p := kanbanGetOK(t, app, token, "?view=pm")
	if len(p.Cards) != 1 || p.Cards[0].ColumnID != "acceptance" {
		t.Fatalf("expected acceptance on submission, got %+v", p.Cards)
	}
	if _, err := st.SetNodeStatus(run.ID, "B7", "waiting_gate", "{}", ""); err != nil {
		t.Fatal(err)
	}
	if cards := kanbanGetOK(t, app, token, "?view=pm").Cards; len(cards) != 1 || cards[0].ColumnID != "testing" {
		t.Fatalf("stale acceptance after rerun: %+v", cards)
	}
}

// TestWorkflowsListEndpoint: GET /api/runs returns every run ordered by
// updated_at DESC with the run summary plus the current-node gate aggregate
// (node_id/title/status/gate_role/assignee); only status=waiting_gate filters.
func TestWorkflowsListEndpoint(t *testing.T) {
	_, st, app, token := designTestApp(t)

	p := &model.Project{Name: "wf-list-proj"}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	fa := &model.Feature{ProjectID: p.ID, Title: "wf-alpha", Description: "d"}
	if err := st.CreateFeature(fa); err != nil {
		t.Fatal(err)
	}
	fb := &model.Feature{ProjectID: p.ID, Title: "wf-beta", Description: "d"}
	if err := st.CreateFeature(fb); err != nil {
		t.Fatal(err)
	}
	mkRun := func(f *model.Feature, createdBy string) *model.WorkflowRun {
		run, err := st.CreateRun(f.ID, 0, createdBy)
		if err != nil {
			t.Fatal(err)
		}
		return run
	}
	waiting := mkRun(fa, "alice")
	running := mkRun(fb, "bob")
	done := mkRun(fa, "carol")
	if _, err := st.SetNodeStatus(waiting.ID, "B4", "waiting_gate", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := st.SetRunStatus(waiting.ID, "waiting_gate", "B4"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetRunStatus(done.ID, "done", "B8"); err != nil {
		t.Fatal(err)
	}
	// updated_at pinned: waiting newest, running middle, done oldest.
	base := time.Now().UTC().Add(-time.Hour)
	for _, tc := range []struct {
		id  int64
		off time.Duration
	}{{done.ID, 0}, {running.ID, 10 * time.Minute}, {waiting.ID, 20 * time.Minute}} {
		if err := st.DB().Model(&model.WorkflowRun{}).Where("id = ?", tc.id).
			Update("updated_at", base.Add(tc.off)).Error; err != nil {
			t.Fatal(err)
		}
	}
	dana := &model.User{Email: "wf-dana@test.local", Name: "dana"}
	if err := st.DB().Create(dana).Error; err != nil {
		t.Fatal(err)
	}
	if err := st.SetNodeAssignee(waiting.ID, "B4", dana.ID); err != nil {
		t.Fatal(err)
	}

	code, raw := designReq(t, app, token, "GET", "/api/runs", nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET /api/runs = %d %s", code, raw)
	}
	rows := []map[string]any{}
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("GET /api/runs = %d rows, want 3: %s", len(rows), raw)
	}
	wantOrder := []int64{waiting.ID, running.ID, done.ID}
	for i, want := range wantOrder {
		if got := int64(rows[i]["id"].(float64)); got != want {
			t.Fatalf("row[%d].id = %d, want %d (updated_at DESC)", i, got, want)
		}
	}

	row := rows[0]
	if row["feature_id"].(float64) != float64(fa.ID) || row["feature_name"] != "wf-alpha" ||
		row["status"] != "waiting_gate" || row["current_node"] != "B4" ||
		row["branch_of"].(float64) != 0 || row["created_by"] != "alice" {
		t.Fatalf("waiting row summary wrong: %v", row)
	}
	cur, ok := row["current"].(map[string]any)
	if !ok {
		t.Fatalf("current aggregate missing: %v", row)
	}
	if cur["node_id"] != "B4" || cur["title"] != "生成 spec" || cur["status"] != "waiting_gate" ||
		cur["gate_role"] != "architect" || cur["assignee"] != "dana" {
		t.Fatalf("current aggregate wrong: %v", cur)
	}

	// Only waiting_gate filters; other values return everything.
	code, raw = designReq(t, app, token, "GET", "/api/runs?status=waiting_gate", nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET /api/runs?status=waiting_gate = %d %s", code, raw)
	}
	rows = []map[string]any{}
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || int64(rows[0]["id"].(float64)) != waiting.ID {
		t.Fatalf("waiting_gate filter = %d rows, want only run %d", len(rows), waiting.ID)
	}
	code, raw = designReq(t, app, token, "GET", "/api/runs?status=running", nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET /api/runs?status=running = %d %s", code, raw)
	}
	rows = []map[string]any{}
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("status=running must not filter, got %d rows", len(rows))
	}
}

// TestAssignNodeAPI: the assign surface's coded exits — happy path, admin
// bypass, wrong-group target, non-waiting node, permission-less caller, bad
// user_id. Assignment is an ownership marker only: it never touches node/run
// status and never gates approval.
func TestAssignNodeAPI(t *testing.T) {
	_, st, app, admin := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	// designTestApp builds the Server struct directly (server.New is too heavy for
	// unit tests), so the sentinel bindings New performs are absent here: bind the
	// gate guard explicitly (idempotent, mirrors the New registration).
	errcode.RegisterSentinel(store.ErrGateNotWaiting, errcode.GATE_NOT_WAITING)

	run := workflowsRunFixture(t, st, "wf-assign", "B4") // gate role: architect

	mkUser := func(email, name, group string) *model.User {
		u, err := st.CreateUser(email, name, "pass123", false, []string{group}, model.CredentialStateNormal)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	pmer := mkUser("wf-product@test.local", "wf-product", "product")       // gate:confirm holder
	arch := mkUser("wf-arch@test.local", "wf-arch", "architect")           // in B4 gate group
	ops := mkUser("wf-ops@test.local", "wf-ops", "operations")             // outside B4 gate group
	padmin := mkUser("wf-padmin@test.local", "wf-padmin", "project_admin") // no gate:confirm
	// An admin target: outside every gate group yet assignable (gateRoleAllowed
	// judges the target, and admin targets pass).
	boss, err := st.CreateUser("wf-boss@test.local", "wf-boss", "pass123", true, nil, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	pmerTok := workflowSession(t, st, pmer.ID)
	padminTok := workflowSession(t, st, padmin.ID)
	// Project membership is mandatory for every non-sysadmin principal.
	feat, err := st.GetFeature(run.FeatureID)
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range []*model.User{pmer, arch, ops, padmin, boss} {
		if err := st.SetProjectMember(feat.ProjectID, u.ID, "member"); err != nil {
			t.Fatal(err)
		}
	}

	assign := func(token string, node string, userID int64) (int, errcodeBody) {
		code, raw := designReq(t, app, token, "POST",
			fmt.Sprintf("/api/runs/%d/nodes/%s/assign", run.ID, node),
			map[string]any{"user_id": userID})
		var eb errcodeBody
		if err := json.Unmarshal([]byte(raw), &eb); err != nil {
			t.Fatal(err)
		}
		return code, eb
	}
	nodeAssignee := func() string {
		nodes, err := st.ListRunNodes(run.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range nodes {
			if n.NodeID == "B4" {
				return n.Assignee
			}
		}
		return ""
	}

	// Happy path: the assigner only needs gate:confirm; the in-group target is written.
	code, eb := assign(pmerTok, "B4", arch.ID)
	if code != fiber.StatusOK {
		t.Fatalf("in-group assign = %d %+v, want 200", code, eb)
	}
	if got := nodeAssignee(); got != "wf-arch" {
		t.Fatalf("assignee = %q, want wf-arch", got)
	}

	// Target outside the gate group: coded 403, marker unchanged.
	code, eb = assign(pmerTok, "B4", ops.ID)
	if code != fiber.StatusForbidden || eb.Code != string(errcode.GATE_ROLE_REQUIRED) {
		t.Fatalf("wrong-group assign = %d %+v, want 403 GATE_ROLE_REQUIRED", code, eb)
	}
	if got := nodeAssignee(); got != "wf-arch" {
		t.Fatalf("rejected assign must not write, marker = %q", got)
	}

	// Admin target bypasses group membership (the group rule judges the target).
	code, eb = assign(admin, "B4", boss.ID)
	if code != fiber.StatusOK {
		t.Fatalf("assign of admin target = %d %+v, want 200", code, eb)
	}
	if got := nodeAssignee(); got != "wf-boss" {
		t.Fatalf("admin-target marker = %q, want wf-boss", got)
	}

	// Unknown user_id: coded 400.
	code, eb = assign(admin, "B4", 999999)
	if code != fiber.StatusBadRequest || eb.Code != string(errcode.VALIDATION_INVALID_PARAM) {
		t.Fatalf("unknown user assign = %d %+v, want 400 VALIDATION_INVALID_PARAM", code, eb)
	}

	// Non-waiting node (B5 is pending): coded 409 through the ErrGateNotWaiting
	// path. The target passes the group rule (admin), isolating the state guard.
	code, eb = assign(admin, "B5", boss.ID)
	if code != fiber.StatusConflict || eb.Code != string(errcode.GATE_NOT_WAITING) {
		t.Fatalf("non-waiting assign = %d %+v, want 409 GATE_NOT_WAITING", code, eb)
	}

	// Caller without gate:confirm: 403 PERM_DENIED (project_admin has no matrix row).
	code, eb = assign(padminTok, "B4", arch.ID)
	if code != fiber.StatusForbidden || eb.Code != string(errcode.PERM_DENIED) {
		t.Fatalf("gate:confirm-less assign = %d %+v, want 403 PERM_DENIED", code, eb)
	}

	// Missing user_id: coded 400.
	code, raw := designReq(t, app, admin, "POST",
		fmt.Sprintf("/api/runs/%d/nodes/B4/assign", run.ID), map[string]any{})
	if code != fiber.StatusBadRequest {
		t.Fatalf("missing user_id assign = %d %s, want 400", code, raw)
	}
}

// workflowSession creates a session token for the user (fixture helper).
func workflowSession(t *testing.T, st *store.Store, userID int64) string {
	t.Helper()
	tok, err := st.CreateSession(userID)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}
