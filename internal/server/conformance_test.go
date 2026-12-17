package server

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
	"sentia/internal/model"
	"sentia/internal/store"
)

func jsonUnmarshal(raw string, v any) error { return json.Unmarshal([]byte(raw), v) }

// TestGateDecisionRequiresProjectMembership covers AC2: a principal holding a
// global gate:confirm grant cannot decide a gate of a project it does not belong to.
func TestGateDecisionRequiresProjectMembership(t *testing.T) {
	_, st, app, admin := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	errcode.RegisterSentinel(store.ErrGateNotWaiting, errcode.GATE_NOT_WAITING)
	run := workflowsRunFixture(t, st, "wf-cross-project", "B4")

	outsider, err := st.CreateUser("wf-outsider@test.local", "wf-outsider", "pass123", false,
		[]string{"product"}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	tok := workflowSession(t, st, outsider.ID)
	path := fmt.Sprintf("/api/runs/%d/nodes/B4/approve", run.ID)
	if code, raw := designReq(t, app, tok, "POST", path, map[string]any{"comment": "ok"}); code != fiber.StatusForbidden {
		t.Fatalf("cross-project gate approve = %d %s, want 403", code, raw)
	}
	if code, raw := designReq(t, app, tok, "GET", fmt.Sprintf("/api/runs/%d", run.ID), nil); code != fiber.StatusForbidden {
		t.Fatalf("cross-project run detail = %d %s, want 403", code, raw)
	}

	// Admin remains exempt from scope narrowing and can still decide the gate.
	if code, raw := designReq(t, app, admin, "GET", fmt.Sprintf("/api/runs/%d", run.ID), nil); code != fiber.StatusOK {
		t.Fatalf("admin run detail = %d %s, want 200", code, raw)
	}
}

// TestProjectScopedHumanQueues covers AC3: the run list and the pending-gate
// todo queue only expose the caller's member projects.
func TestProjectScopedHumanQueues(t *testing.T) {
	_, st, app, admin := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	own := workflowsRunFixture(t, st, "wf-own", "B4")
	other := workflowsRunFixture(t, st, "wf-other", "B4")
	ownFeat, err := st.GetFeature(own.FeatureID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.GetFeature(other.FeatureID)
	if err != nil {
		t.Fatal(err)
	}
	member, err := st.CreateUser("wf-member@test.local", "wf-member", "pass123", false,
		[]string{"product"}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetProjectMember(ownFeat.ProjectID, member.ID, "member"); err != nil {
		t.Fatal(err)
	}
	tok := workflowSession(t, st, member.ID)

	code, raw := designReq(t, app, tok, "GET", "/api/runs", nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET /api/runs = %d %s", code, raw)
	}
	rows := []map[string]any{}
	if err := jsonUnmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r["id"] == float64(other.ID) {
			t.Fatalf("run list leaked another project's run: %v", r)
		}
	}
	code, raw = designReq(t, app, tok, "GET", "/api/gates/pending", nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET /api/gates/pending = %d %s", code, raw)
	}
	gates := []map[string]any{}
	if err := jsonUnmarshal(raw, &gates); err != nil {
		t.Fatal(err)
	}
	for _, g := range gates {
		if g["run_id"] == float64(other.ID) {
			t.Fatalf("pending queue leaked another project's gate: %v", g)
		}
	}
	// Admin sees the org-wide view.
	code, raw = designReq(t, app, admin, "GET", "/api/runs", nil)
	if code != fiber.StatusOK {
		t.Fatalf("admin GET /api/runs = %d %s", code, raw)
	}
	all := []map[string]any{}
	if err := jsonUnmarshal(raw, &all); err != nil {
		t.Fatal(err)
	}
	if len(all) < 2 {
		t.Fatalf("admin run list = %d rows, want at least 2", len(all))
	}
}
