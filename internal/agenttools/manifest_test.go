// manifest_test.go: unit coverage of the manifest choke point and the data-bearing
// entries — fail-closed authorization, the per-turn write budget, the who-can
// reverse query behind guide_approval, and the flagship plan preview (readonly +
// permission precheck) / start (PRD document + run + kick) pair.
package agenttools

import (
	"context"
	"strings"
	"testing"

	"sentia/internal/model"
	"sentia/internal/store"
)

func fixture(t *testing.T) (*store.Store, *model.User) {
	t.Helper()
	st, err := store.OpenPlain(t.TempDir()+"/at.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	u, err := st.CreateUser("t@example.com", "Tool User", "pw", false, []string{"product"}, "")
	if err != nil {
		t.Fatal(err)
	}
	proj := &model.Project{Name: "P1", GroupName: "product"}
	if err := st.DB().Create(proj).Error; err != nil {
		t.Fatal(err)
	}
	return st, u
}

func entry(t *testing.T, name string) Entry {
	t.Helper()
	for _, e := range Registry() {
		if e.Name == name {
			return e
		}
	}
	t.Fatalf("entry %s not in registry", name)
	return Entry{}
}

func TestAuthorizeFailsClosed(t *testing.T) {
	st, u := fixture(t)
	// nil user / nil store never authorize
	if AuthorizeFor(nil, entry(t, "sentia_search_entities"), nil) {
		t.Fatal("nil deps must deny")
	}
	d := &Deps{St: st, User: u}
	// feature:read comes with the product group
	if !AuthorizeFor(d, entry(t, "sentia_search_entities"), nil) {
		t.Fatal("product group holds feature:read")
	}
	// operations user lacks feature:write globally and has no overlay membership
	ops, _ := st.CreateUser("o@example.com", "Ops", "pw", false, []string{"operations"}, "")
	dOps := &Deps{St: st, User: ops}
	if AuthorizeFor(dOps, entry(t, "sentia_create_feature"), map[string]any{"project_key": "P0001"}) {
		t.Fatal("operations must not hold feature:write")
	}
	if !AuthorizeFor(d, entry(t, "sentia_create_feature"), map[string]any{"project_key": "P0001"}) {
		t.Fatal("product holds feature:write")
	}
	// A global holder stays entitled on an unresolvable project (the global lane
	// never consults the project); an overlay-needing user fails closed instead.
	if !AuthorizeFor(d, entry(t, "sentia_create_feature"), map[string]any{"project_key": "P9999"}) {
		t.Fatal("global holder must pass regardless of project resolution")
	}
	if AuthorizeFor(dOps, entry(t, "sentia_create_feature"), map[string]any{"project_key": "P9999"}) {
		t.Fatal("overlay-needing user + missing project must deny (fail-closed)")
	}
}

func TestWriteBudgetExhausts(t *testing.T) {
	st, u := fixture(t)
	left := 0
	d := &Deps{St: st, User: u, WritesLeft: &left}
	e := entry(t, "sentia_create_feature")
	res, denied := RunGuarded(context.Background(), e, d, map[string]any{"project_key": "P0001", "title": "X"})
	const wantBudget = "WRITE_BUDGET_EXHAUSTED: this turn already performed its maximum number of write operations. Ask the user to send a new message to continue."
	if denied || res.Content != wantBudget {
		t.Fatalf("zero budget must return the budget-exhausted result, got %q denied=%v", res.Content, denied)
	}
	var n int64
	st.DB().Model(&model.Feature{}).Where("title = ?", "X").Count(&n)
	if n != 0 {
		t.Fatal("exhausted budget must not execute the handler")
	}
}

func TestDenyResultNamesHolders(t *testing.T) {
	st, _ := fixture(t)
	// owner member holds everything in-project → shows up as a holder
	owner, _ := st.CreateUser("own@example.com", "Owner", "pw", false, []string{"operations"}, "")
	st.DB().Create(&model.ProjectMember{ProjectID: 1, UserID: owner.ID, Role: "owner"})
	ops, _ := st.CreateUser("v@example.com", "Viewer", "pw", false, []string{"operations"}, "")

	d := &Deps{St: st, User: ops}
	res, denied := RunGuarded(context.Background(), entry(t, "sentia_create_feature"), d, map[string]any{"project_key": "P0001"})
	if !denied {
		t.Fatal("expected denial")
	}
	if res.Card == nil {
		t.Fatal("denial must carry a permission card")
	}
	card := res.Card.(PermissionCard)
	if card.Granted || len(card.Holders) != 1 || card.Holders[0].Name != "Owner" {
		t.Fatalf("card mismatch: %+v", card)
	}
}

func TestGuideApprovalTool(t *testing.T) {
	st, u := fixture(t)
	owner, _ := st.CreateUser("own2@example.com", "Owner2", "pw", false, []string{"operations"}, "")
	st.DB().Create(&model.ProjectMember{ProjectID: 1, UserID: owner.ID, Role: "owner"})

	d := &Deps{St: st, User: u}
	res, err := entry(t, "sentia_guide_approval").Run(context.Background(), d, map[string]any{
		"action": "feature:write", "project_key": "P0001",
	})
	if err != nil {
		t.Fatal(err)
	}
	card, ok := res.Card.(PermissionCard)
	if !ok || !card.Granted {
		t.Fatalf("product user holds feature:write, card=%+v", res.Card)
	}
}

func TestPlanAndStartWorkflowRun(t *testing.T) {
	st, u := fixture(t)
	f := &model.Feature{ProjectID: 1, Title: "F1", State: "draft"}
	if err := st.CreateFeature(f); err != nil {
		t.Fatal(err)
	}
	d := &Deps{St: st, User: u, KickRun: func(ctx context.Context, runID int64) error { return nil }}

	// plan: readonly, previews, no writes
	res, err := entry(t, "sentia_plan_workflow_run").Run(context.Background(), d, map[string]any{
		"feature_key": f.Key, "prd_text": "# PRD\nbody",
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Card == nil {
		t.Fatal("plan must return a preview card")
	}
	var runs int64
	st.DB().Model(&model.WorkflowRun{}).Count(&runs)
	if runs != 0 {
		t.Fatal("plan must not create runs")
	}

	// start: PRD doc + run + kick
	res2, err := entry(t, "sentia_start_workflow_run").Run(context.Background(), d, map[string]any{
		"feature_key": f.Key, "prd_text": "# PRD\nbody",
	})
	if err != nil {
		t.Fatal(err)
	}
	st.DB().Model(&model.WorkflowRun{}).Count(&runs)
	if runs != 1 {
		t.Fatalf("start must create exactly one run, got %d", runs)
	}
	var docs int64
	st.DB().Model(&model.PRDDocument{}).Where("feature_id = ?", f.ID).Count(&docs)
	if docs != 1 {
		t.Fatalf("start must register the PRD document, got %d", docs)
	}
	if res2.Card == nil {
		t.Fatal("start must return a run card")
	}

	// idempotent re-start with identical text: PRD dedup by hash, new run
	_, err = entry(t, "sentia_start_workflow_run").Run(context.Background(), d, map[string]any{
		"feature_key": f.Key, "prd_text": "# PRD\nbody",
	})
	if err != nil {
		t.Fatal(err)
	}
	st.DB().Model(&model.PRDDocument{}).Where("feature_id = ?", f.ID).Count(&docs)
	if docs != 1 {
		t.Fatalf("identical PRD text must dedupe, got %d docs", docs)
	}
}

func TestRequestWriteFlow(t *testing.T) {
	st, u := fixture(t)
	d := &Deps{St: st, User: u}

	// happy request: card with the resolved write entry
	res, err := entry(t, "sentia_request_write").Run(context.Background(), d, map[string]any{
		"operation": "sentia_create_feature",
		"args":      map[string]any{"project_key": "P0001", "title": "Via request"},
	})
	if err != nil {
		t.Fatal(err)
	}
	card, ok := res.Card.(ConfirmCardPayload)
	if !ok || card.Kind != "confirm" || len(card.Actions) != 1 || card.Actions[0].Name != "sentia_create_feature" {
		t.Fatalf("confirm card mismatch: %+v", res.Card)
	}
	if card.Actions[0].Args["title"] != "Via request" {
		t.Fatalf("inner args must pass through: %+v", card.Actions[0].Args)
	}

	// unknown operation
	res2, _ := entry(t, "sentia_request_write").Run(context.Background(), d, map[string]any{"operation": "nope"})
	if res2.Card != nil || res2.Content == "" {
		t.Fatalf("unknown operation must return actionable text, got %+v", res2)
	}

	// unauthorized user: denial BEFORE any card
	ops, _ := st.CreateUser("o2@example.com", "Ops2", "pw", false, []string{"operations"}, "")
	res3, _ := entry(t, "sentia_request_write").Run(context.Background(), &Deps{St: st, User: ops}, map[string]any{
		"operation": "sentia_create_feature", "args": map[string]any{"project_key": "P0001", "title": "X"},
	})
	// Denial keeps the permission-guidance card (holders to contact) but NEVER
	// a confirm card — the user is not asked to approve what they cannot do.
	if _, isConfirm := res3.Card.(ConfirmCardPayload); isConfirm {
		t.Fatalf("unauthorized request must not yield a confirm card: %+v", res3)
	}
	if !strings.HasPrefix(res3.Content, "REQUEST_REJECTED") {
		t.Fatalf("unauthorized request must deny, got %q", res3.Content)
	}
}
