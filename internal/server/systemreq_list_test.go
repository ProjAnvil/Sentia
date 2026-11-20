// systemreq_list_test.go: 2026-11-20 concept unification — the global GET /system-requirements
// (spec kind) and GET /tasks (plan kind) endpoints go through the full HTTP stack
// (designTestApp → app.Test): empty case, happy path with feature/repo projections + the
// per-kind doc columns (latest_version, latest_status, has_spec, has_plan), the plan-kind
// filter, project scoping for regular users, errcode exits for bad query params, and the
// human-only PUT /system-requirements/:id/finalize reviewing→final transition.
package server

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/model"
	"sentia/internal/store"
)

// sysreqListFixture builds one project with two repos, a feature with a source requirement, and
// two system requirements: sr1 carries a finalized v1 + reviewing v2 spec, one final plan and a
// running pipeline; sr2 is a bare technical shard (no docs, no pipeline).
func sysreqListFixture(t *testing.T, st *store.Store) (*model.Feature, *model.SystemRequirement, *model.SystemRequirement) {
	t.Helper()
	p := &model.Project{Name: "sysreq-proj"}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	r1 := &model.Repo{ProjectID: p.ID, Name: "order-svc", URL: t.TempDir()}
	r2 := &model.Repo{ProjectID: p.ID, Name: "pay-svc", URL: t.TempDir()}
	for _, r := range []*model.Repo{r1, r2} {
		if err := st.CreateRepo(r, ""); err != nil {
			t.Fatal(err)
		}
	}
	f := &model.Feature{ProjectID: p.ID, Title: "下单优化", Description: "d"}
	if err := st.CreateFeature(f); err != nil {
		t.Fatal(err)
	}
	if err := st.ReplaceRequirements(f.ID, []model.Requirement{{Title: "余额实时查询"}}); err != nil {
		t.Fatal(err)
	}
	reqs, err := st.ListRequirements(f.ID)
	if err != nil || len(reqs) != 1 {
		t.Fatalf("requirement fixture: %v %d", err, len(reqs))
	}
	// sr1: source item + spec v1 final / v2 reviewing + plan v1 final + one running pipeline; sr2: bare shard.
	sr1 := &model.SystemRequirement{FeatureID: f.ID, RepoID: r1.ID, RequirementID: reqs[0].ID, Title: "余额查询 @ order-svc"}
	sr2 := &model.SystemRequirement{FeatureID: f.ID, RepoID: r2.ID, Title: "支付回调 @ pay-svc"}
	for _, sr := range []*model.SystemRequirement{sr1, sr2} {
		if err := st.CreateSystemRequirement(sr); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.SaveSpec(f.ID, sr1.ID, "spec v1"); err != nil {
		t.Fatal(err)
	}
	if err := st.FinalizeSpec(f.ID, sr1.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SaveSpec(f.ID, sr1.ID, "spec v2 draft"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SavePlan(f.ID, sr1.ID, "plan v1"); err != nil {
		t.Fatal(err)
	}
	if err := st.FinalizePlan(f.ID, sr1.ID); err != nil {
		t.Fatal(err)
	}
	pl := &model.AgentPipeline{
		FeatureID: f.ID, RepoID: r1.ID, SystemRequirementID: sr1.ID,
		BaseBranch: "main", BranchName: "sentia/feature-1-1", Status: "coding", Stage: "coding",
	}
	if err := st.CreatePipeline(pl); err != nil {
		t.Fatal(err)
	}
	return f, sr1, sr2
}

// getSysreqList sends a GET to the given list path and decodes either the item list (200) or
// the {"error","code"} body (non-200).
func getSysreqList(t *testing.T, app *fiber.App, token, path, query string) (int, []map[string]any, errcodeBody) {
	t.Helper()
	code, raw := designReq(t, app, token, "GET", path+query, nil)
	if code == fiber.StatusOK {
		items := []map[string]any{}
		if err := json.Unmarshal([]byte(raw), &items); err != nil {
			t.Fatalf("decode list: %v (%s)", err, raw)
		}
		return code, items, errcodeBody{}
	}
	var eb errcodeBody
	if err := json.Unmarshal([]byte(raw), &eb); err != nil {
		t.Fatalf("decode error body: %v (%s)", err, raw)
	}
	eb.Status = code
	return code, nil, eb
}

func TestSystemRequirementsGlobalList(t *testing.T) {
	// Empty case (isolated store): a fresh database returns 200 + [].
	{
		_, _, app2, tok2 := designTestApp(t)
		code, items, _ := getSysreqList(t, app2, tok2, "/api/system-requirements", "")
		if code != fiber.StatusOK || len(items) != 0 {
			t.Fatalf("empty db = %d items=%d (want 200/0)", code, len(items))
		}
	}

	_, st, app, token := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	f, _, sr2 := sysreqListFixture(t, st)

	// Happy path: projections + doc columns (latest spec = the reviewing v2 draft; both docs exist).
	code, items, _ := getSysreqList(t, app, token, "/api/system-requirements", "")
	if code != fiber.StatusOK {
		t.Fatalf("status = %d", code)
	}
	if len(items) != 2 {
		t.Fatalf("items = %d (want 2): %v", len(items), items)
	}
	byTitle := map[string]map[string]any{}
	for _, it := range items {
		byTitle[it["title"].(string)] = it
	}
	got := byTitle["余额查询 @ order-svc"]
	if got == nil {
		t.Fatalf("missing sr1 row: %v", items)
	}
	if got["feature_id"].(float64) != float64(f.ID) || got["feature_title"] != "下单优化" ||
		got["repo_name"] != "order-svc" || got["repo_id"] == nil {
		t.Fatalf("sr1 feature/repo projections mismatch: %v", got)
	}
	if got["requirement_id"].(float64) == 0 || got["requirement_title"] != "余额实时查询" {
		t.Fatalf("sr1 source-requirement projection mismatch: %v", got)
	}
	if got["latest_version"].(float64) != 2 || got["latest_status"] != "reviewing" {
		t.Fatalf("sr1 latest spec = %v/%v (want 2/reviewing)", got["latest_version"], got["latest_status"])
	}
	if got["has_spec"] != true || got["has_plan"] != true {
		t.Fatalf("sr1 has_spec/has_plan = %v/%v (want true/true)", got["has_spec"], got["has_plan"])
	}
	if _, present := got["spec_version_count"]; present {
		t.Fatalf("removed spec_version_count column must not be served: %v", got)
	}
	if _, present := got["running_pipelines"]; present {
		t.Fatalf("removed running_pipelines column must not be served: %v", got)
	}
	bare := byTitle["支付回调 @ pay-svc"]
	if bare == nil {
		t.Fatalf("missing sr2 row: %v", items)
	}
	if bare["requirement_id"].(float64) != 0 || bare["requirement_title"] != "" {
		t.Fatalf("sr2 without a source requirement must project 0/empty: %v", bare)
	}
	if bare["latest_version"].(float64) != 0 || bare["latest_status"] != "" || bare["has_spec"] != false || bare["has_plan"] != false {
		t.Fatalf("doc-less sr2 doc columns mismatch: %v", bare)
	}

	// Errcode exits: non-numeric/negative project_id → 400 VALIDATION_INVALID_PARAM.
	for _, q := range []string{"?project_id=abc", "?project_id=-1"} {
		code, _, eb := getSysreqList(t, app, token, "/api/system-requirements", q)
		if code != fiber.StatusBadRequest || eb.Code != "VALIDATION_INVALID_PARAM" {
			t.Errorf("%s = %d %+v (want 400 VALIDATION_INVALID_PARAM)", q, code, eb)
		}
	}

	// Project scoping (scopeProjectList semantics like /features): a regular user narrows to the
	// union of member projects; a non-member gets an empty list (not 403, no probing).
	fixtureProj := &model.Project{}
	if err := st.DB().Where("name = ?", "sysreq-proj").First(fixtureProj).Error; err != nil {
		t.Fatal(err)
	}
	member := materialsUser(t, st, "dev-sysreq@test.local", "development")
	outsider := materialsUser(t, st, "dev-other@test.local", "development")
	memberUser, err := st.GetUserByEmail("dev-sysreq@test.local")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetProjectMember(fixtureProj.ID, memberUser.ID, "member"); err != nil {
		t.Fatal(err)
	}
	if code, items, _ = getSysreqList(t, app, member, "/api/system-requirements", ""); code != fiber.StatusOK || len(items) != 2 {
		t.Fatalf("member should see 2 rows: %d %v", code, items)
	}
	if code, items, _ = getSysreqList(t, app, outsider, "/api/system-requirements", ""); code != fiber.StatusOK || len(items) != 0 {
		t.Fatalf("non-member should see 0 rows (empty list, not 403): %d %v", code, items)
	}
	_ = sr2
}

// TestTasksGlobalList: GET /tasks keeps only system requirements that have plan versions and
// describes the plan document (latest version + reviewing|final). The doc-less sr2 drops out;
// project scoping mirrors /system-requirements.
func TestTasksGlobalList(t *testing.T) {
	// Empty case: a fresh database returns 200 + [].
	{
		_, _, app2, tok2 := designTestApp(t)
		code, items, _ := getSysreqList(t, app2, tok2, "/api/tasks", "")
		if code != fiber.StatusOK || len(items) != 0 {
			t.Fatalf("empty db = %d items=%d (want 200/0)", code, len(items))
		}
	}

	_, st, app, token := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	_, sr1, _ := sysreqListFixture(t, st)

	code, items, _ := getSysreqList(t, app, token, "/api/tasks", "")
	if code != fiber.StatusOK {
		t.Fatalf("status = %d", code)
	}
	if len(items) != 1 {
		t.Fatalf("tasks items = %d (want 1 — only shards with plans): %v", len(items), items)
	}
	row := items[0]
	if row["title"] != sr1.Title {
		t.Fatalf("tasks row title = %v, want %q", row["title"], sr1.Title)
	}
	// The doc columns describe the plan document: v1, finalized.
	if row["latest_version"].(float64) != 1 || row["latest_status"] != "final" {
		t.Fatalf("tasks latest plan = %v/%v (want 1/final)", row["latest_version"], row["latest_status"])
	}
	if row["has_spec"] != true || row["has_plan"] != true {
		t.Fatalf("tasks has_spec/has_plan = %v/%v (want true/true)", row["has_spec"], row["has_plan"])
	}

	// Errcode exit: negative project_id → 400 VALIDATION_INVALID_PARAM.
	if code, _, eb := getSysreqList(t, app, token, "/api/tasks", "?project_id=-1"); code != fiber.StatusBadRequest || eb.Code != "VALIDATION_INVALID_PARAM" {
		t.Fatalf("tasks ?project_id=-1 = %d %+v (want 400 VALIDATION_INVALID_PARAM)", code, eb)
	}

	// Project scoping: a non-member gets an empty list.
	outsider := materialsUser(t, st, "dev-tasks-other@test.local", "development")
	if code, items, _ = getSysreqList(t, app, outsider, "/api/tasks", ""); code != fiber.StatusOK || len(items) != 0 {
		t.Fatalf("non-member tasks = %d items (want 0): %v", len(items), items)
	}
}

// TestFinalizeDocEndpoint: PUT /system-requirements/:id/finalize is the human-only
// reviewing→final transition — spec and plan kinds flip the shard's latest version and return
// {version,status:"final"}; invalid kind and doc-less shards exit 400 VALIDATION_INVALID_PARAM.
func TestFinalizeDocEndpoint(t *testing.T) {
	_, st, app, token := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	_, sr1, sr2 := sysreqListFixture(t, st)

	// sr1's spec: latest is the reviewing v2 — finalize flips it (v1 stays final underneath).
	code, raw := designReq(t, app, token, "PUT", fmt.Sprintf("/api/system-requirements/%d/finalize", sr1.ID), map[string]any{"kind": "spec"})
	if code != fiber.StatusOK {
		t.Fatalf("finalize spec = %d %s (want 200)", code, raw)
	}
	var resp struct {
		Version int    `json:"version"`
		Status  string `json:"status"`
	}
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		t.Fatalf("decode finalize response: %v (%s)", err, raw)
	}
	if resp.Version != 2 || resp.Status != "final" {
		t.Fatalf("finalize spec response = %+v, want {version:2 status:final}", resp)
	}
	_, _, status, _ := st.LatestSpec(sr1.FeatureID, sr1.ID)
	if status != "final" {
		t.Fatalf("latest spec status after finalize = %q, want final", status)
	}

	// Idempotent: finalizing an already-final document keeps status and returns the version.
	code, raw = designReq(t, app, token, "PUT", fmt.Sprintf("/api/system-requirements/%d/finalize", sr1.ID), map[string]any{"kind": "spec"})
	if code != fiber.StatusOK {
		t.Fatalf("re-finalize spec = %d %s (want 200)", code, raw)
	}
	if err := json.Unmarshal([]byte(raw), &resp); err != nil || resp.Status != "final" || resp.Version != 2 {
		t.Fatalf("re-finalize response = %s, want {version:2 status:final}", raw)
	}

	// A new reviewing draft after finalize: finalize lands v3, the draft content becomes final.
	if _, err := st.SaveSpec(sr1.FeatureID, sr1.ID, "spec v3 draft"); err != nil {
		t.Fatal(err)
	}
	code, raw = designReq(t, app, token, "PUT", fmt.Sprintf("/api/system-requirements/%d/finalize", sr1.ID), map[string]any{"kind": "spec"})
	if code != fiber.StatusOK {
		t.Fatalf("finalize v3 = %d %s (want 200)", code, raw)
	}
	if err := json.Unmarshal([]byte(raw), &resp); err != nil || resp.Version != 3 || resp.Status != "final" {
		t.Fatalf("finalize v3 response = %s, want {version:3 status:final}", raw)
	}
	if content, _, _, err := st.LatestSpec(sr1.FeatureID, sr1.ID); err != nil || content != "spec v3 draft" {
		t.Fatalf("latest spec after v3 finalize = (%q,%v), want spec v3 draft", content, err)
	}

	// Plan kind on sr2: no plan document → 400 VALIDATION_INVALID_PARAM.
	code, raw = designReq(t, app, token, "PUT", fmt.Sprintf("/api/system-requirements/%d/finalize", sr2.ID), map[string]any{"kind": "plan"})
	if code != fiber.StatusBadRequest {
		t.Fatalf("finalize plan without a document = %d %s (want 400)", code, raw)
	}
	var eb errcodeBody
	if err := json.Unmarshal([]byte(raw), &eb); err != nil || eb.Code != "VALIDATION_INVALID_PARAM" {
		t.Fatalf("finalize plan without a document: code = %s (want VALIDATION_INVALID_PARAM): %s", eb.Code, raw)
	}

	// Invalid kind → 400 VALIDATION_INVALID_PARAM.
	code, raw = designReq(t, app, token, "PUT", fmt.Sprintf("/api/system-requirements/%d/finalize", sr1.ID), map[string]any{"kind": "report"})
	if code != fiber.StatusBadRequest {
		t.Fatalf("finalize invalid kind = %d %s (want 400)", code, raw)
	}
	if err := json.Unmarshal([]byte(raw), &eb); err != nil || eb.Code != "VALIDATION_INVALID_PARAM" {
		t.Fatalf("finalize invalid kind: code = %s (want VALIDATION_INVALID_PARAM): %s", eb.Code, raw)
	}

	// Plan kind on sr1: v1 exists (already final) — finalize keeps it and answers final.
	code, raw = designReq(t, app, token, "PUT", fmt.Sprintf("/api/system-requirements/%d/finalize", sr1.ID), map[string]any{"kind": "plan"})
	if code != fiber.StatusOK {
		t.Fatalf("finalize plan = %d %s (want 200)", code, raw)
	}
	if err := json.Unmarshal([]byte(raw), &resp); err != nil || resp.Version != 1 || resp.Status != "final" {
		t.Fatalf("finalize plan response = %s, want {version:1 status:final}", raw)
	}

	// Unknown shard → 404 PRD_NOT_FOUND.
	code, raw = designReq(t, app, token, "PUT", "/api/system-requirements/999999/finalize", map[string]any{"kind": "spec"})
	if code != fiber.StatusNotFound {
		t.Fatalf("finalize unknown shard = %d %s (want 404)", code, raw)
	}
}
