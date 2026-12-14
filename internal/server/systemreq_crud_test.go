// systemreq_crud_test.go: full-stack tests (designTestApp → app.Test) for the write side the
// list-only suites leave at 0% — the feature-scoped system-requirement CRUD (spec §9.3), the
// one-click default split, and the per-repo KB doc list GET /repos/:id/kb. Happy paths ride the
// admin session through the prd:write project gate; error paths pin the errcode exits
// (FEATURE_NOT_FOUND / REPO_NOT_FOUND / SYSREQ_NOT_FOUND / VALIDATION_MISSING_PARAM).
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

// sysreqCrudFixture: one project x feature x two repos x one source requirement.
type sysreqCrudEnv struct {
	f      *model.Feature
	r1, r2 *model.Repo
	q      *model.Requirement
}

func sysreqCrudFixture(t *testing.T, st *store.Store) *sysreqCrudEnv {
	t.Helper()
	p := &model.Project{Name: "sysreq-crud-proj"}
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
	f := &model.Feature{ProjectID: p.ID, Title: "支付回调", Description: "d"}
	if err := st.CreateFeature(f); err != nil {
		t.Fatal(err)
	}
	if err := st.ReplaceRequirements(f.ID, []model.Requirement{{Title: "回调幂等"}}); err != nil {
		t.Fatal(err)
	}
	reqs, err := st.ListRequirements(f.ID)
	if err != nil || len(reqs) != 1 {
		t.Fatalf("requirement fixture: %v %d", err, len(reqs))
	}
	return &sysreqCrudEnv{f: f, r1: r1, r2: r2, q: &reqs[0]}
}

// wantErrcode asserts a non-2xx raw body decodes to {"error","code"} with the wanted status+code.
func wantErrcode(t *testing.T, code int, raw string, wantCode errcode.Code, wantStatus int) {
	t.Helper()
	if code != wantStatus {
		t.Fatalf("status = %d (%s), want %d", code, raw, wantStatus)
	}
	var eb errcodeBody
	if err := json.Unmarshal([]byte(raw), &eb); err != nil {
		t.Fatalf("decode error body: %v (%s)", err, raw)
	}
	if eb.Code != string(wantCode) {
		t.Fatalf("code = %s, want %s (body %s)", eb.Code, wantCode, raw)
	}
}

func TestIndependentShardDelivery(t *testing.T) {
	errcode.RegisterSentinel(store.ErrFeatureStateInvalid, errcode.FEATURE_STATE_INVALID)
	_, st, app, token := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	env := sysreqCrudFixture(t, st)
	fid := env.f.ID
	a := &model.SystemRequirement{FeatureID: fid, RepoID: env.r1.ID}
	b := &model.SystemRequirement{FeatureID: fid, RepoID: env.r2.ID}
	for _, sr := range []*model.SystemRequirement{a, b} {
		if err := st.CreateSystemRequirement(sr); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.AdvanceFeature(fid, "planned", "admin", 1); err != nil {
		t.Fatal(err)
	}
	for _, to := range []string{"in_test", "accepted", "released", "archived"} {
		if err := st.AdvanceFeature(fid, to, "admin", 1); err == nil {
			t.Fatalf("skipped undispatched shards via %s", to)
		}
	}
	p := &model.AgentPipeline{FeatureID: fid, RepoID: a.RepoID, SystemRequirementID: a.ID, Status: "waiting_review"}
	if err := st.DispatchPipeline(p, "admin", 1); err != nil {
		t.Fatal(err)
	}
	if err := st.CompleteSystemRequirement(a.ID, "admin", 1); err == nil {
		t.Fatal("manual completion bypassed review")
	}
	review := fmt.Sprintf("/api/pipelines/%d/review", p.ID)
	if code, raw := designReq(t, app, token, "POST", review, map[string]bool{"approve": true}); code != 200 {
		t.Fatalf("review: %d %s", code, raw)
	}
	if f, err := st.GetFeature(fid); err != nil || f.State != "implementing" {
		t.Fatalf("must allow second dispatch: %+v %v", f, err)
	}
	retry := &model.AgentPipeline{FeatureID: fid, RepoID: a.RepoID, SystemRequirementID: a.ID, Status: "failed"}
	if err := st.DispatchPipeline(retry, "admin", 1); err != nil {
		t.Fatal(err)
	}
	complete := fmt.Sprintf("/api/system-requirements/%d/complete", b.ID)
	ops := materialsUser(t, st, "ops-delivery@test.local", "operations")
	code, raw := designReq(t, app, ops, "POST", complete, nil)
	wantErrcode(t, code, raw, errcode.PERM_DENIED, fiber.StatusForbidden)
	if code, raw := designReq(t, app, token, "POST", complete, nil); code != 200 {
		t.Fatalf("complete: %d %s", code, raw)
	}
	if err := st.AdvanceFeature(fid, "in_test", "admin", 1); err == nil {
		t.Fatal("older success must not override latest failure")
	}
	rows, err := st.ListSystemRequirementsGlobal([]int64{env.f.ProjectID}, false, "spec")
	if err != nil || len(rows) != 2 || rows[0].DeliveryComplete || !rows[1].DeliveryComplete {
		t.Fatalf("expected failed and manually delivered shards: %+v %v", rows, err)
	}
	if code, raw := designReq(t, app, token, "POST", fmt.Sprintf("/api/system-requirements/%d/complete", a.ID), nil); code != 200 {
		t.Fatalf("manual recovery: %d %s", code, raw)
	}
	if f, err := st.GetFeature(fid); err != nil || f.State != "in_test" {
		t.Fatalf("all delivered: %+v %v", f, err)
	}
	for _, to := range []string{"released", "archived"} {
		code, raw := designReq(t, app, token, "POST", fmt.Sprintf("/api/features/%d/advance", fid), map[string]string{"to": to})
		wantErrcode(t, code, raw, errcode.FEATURE_STATE_INVALID, fiber.StatusConflict)
	}
}

func TestFinalReviewRollsBackOnTransitionFailure(t *testing.T) {
	_, st := shardServer(t)
	f, r1, r2 := pipelineFixture(t, st)
	if err := st.AdvanceFeature(f.ID, "planned", "dev", 1); err != nil {
		t.Fatal(err)
	}
	a := &model.SystemRequirement{FeatureID: f.ID, RepoID: r1.ID}
	b := &model.SystemRequirement{FeatureID: f.ID, RepoID: r2.ID}
	for _, sr := range []*model.SystemRequirement{a, b} {
		if err := st.CreateSystemRequirement(sr); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.CompleteSystemRequirement(a.ID, "dev", 1); err != nil {
		t.Fatal(err)
	}
	p := &model.AgentPipeline{FeatureID: f.ID, SystemRequirementID: a.ID, RepoID: a.RepoID, Status: "waiting_review"}
	if err := st.DispatchPipeline(p, "dev", 1); err != nil {
		t.Fatal(err)
	}
	if err := st.CompleteSystemRequirement(b.ID, "dev", 1); err != nil {
		t.Fatal(err)
	}
	if f, err := st.GetFeature(f.ID); err != nil || f.State != "implementing" {
		t.Fatalf("dispatch must supersede earlier manual delivery: %+v %v", f, err)
	}
	if err := st.DB().Exec(`CREATE TRIGGER block_testing BEFORE UPDATE OF state ON app_flow_features
		BEGIN SELECT RAISE(ABORT, 'blocked'); END`).Error; err != nil {
		t.Fatal(err)
	}
	if err := st.ReviewPipelineDelivery(p.ID, true, "approved", "dev", 1); err == nil {
		t.Fatal("transition should fail")
	}
	if got, err := st.GetPipeline(p.ID); err != nil || got.Status != "waiting_review" || got.ReviewBy != "" {
		t.Fatalf("partial review committed: %+v %v", got, err)
	}
	if err := st.DB().Exec("DROP TRIGGER block_testing").Error; err != nil {
		t.Fatal(err)
	}
	if err := st.ReviewPipelineDelivery(p.ID, true, "approved", "dev", 1); err != nil {
		t.Fatal(err)
	}
	if f, err := st.GetFeature(f.ID); err != nil || f.State != "in_test" {
		t.Fatalf("final approval should advance: %+v %v", f, err)
	}
}

// TestFeatureSysReqsListHTTP: GET /features/:id/system-requirements returns the feature's
// shards with repo/item projections; an unknown feature exits 404 FEATURE_NOT_FOUND.
func TestFeatureSysReqsListHTTP(t *testing.T) {
	_, st, app, token := designTestApp(t)
	env := sysreqCrudFixture(t, st)
	if err := st.CreateSystemRequirement(&model.SystemRequirement{
		FeatureID: env.f.ID, RepoID: env.r1.ID, RequirementID: env.q.ID, Title: "回调幂等 @ order-svc",
	}); err != nil {
		t.Fatal(err)
	}

	code, raw := designReq(t, app, token, "GET",
		fmt.Sprintf("/api/features/%d/system-requirements", env.f.ID), nil)
	if code != fiber.StatusOK {
		t.Fatalf("status = %d (%s)", code, raw)
	}
	var items []map[string]any
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0]["repo_name"] != "order-svc" || items[0]["requirement_title"] != "回调幂等" {
		t.Fatalf("list item = %+v", items)
	}

	code, raw = designReq(t, app, token, "GET", "/api/features/999999/system-requirements", nil)
	wantErrcode(t, code, raw, errcode.FEATURE_NOT_FOUND, fiber.StatusNotFound)

	// Non-numeric :id fails the param parse (VALIDATION_INVALID_BODY).
	code, raw = designReq(t, app, token, "GET", "/api/features/abc/system-requirements", nil)
	wantErrcode(t, code, raw, errcode.VALIDATION_INVALID_BODY, fiber.StatusBadRequest)
}

// TestCreateSysReqHTTP: POST creates the shard (feature from the path, CreatedBy stamped from
// the session); repo_id is required and must reference an existing repo; the feature must exist.
func TestCreateSysReqHTTP(t *testing.T) {
	_, st, app, token := designTestApp(t)
	if err := st.Seed(); err != nil { // matrix rows for the 403 gate below
		t.Fatal(err)
	}
	env := sysreqCrudFixture(t, st)
	base := fmt.Sprintf("/api/features/%d/system-requirements", env.f.ID)

	code, raw := designReq(t, app, token, "POST", base, map[string]any{
		"repo_id": env.r1.ID, "title": "回调幂等 @ order-svc", "description": "幂等消费",
	})
	if code != fiber.StatusOK {
		t.Fatalf("create status = %d (%s)", code, raw)
	}
	var got model.SystemRequirement
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatal(err)
	}
	if got.ID == 0 || got.FeatureID != env.f.ID || got.CreatedBy != "designs" {
		t.Fatalf("created shard = %+v (feature/creator must be forced server-side)", got)
	}
	rows, err := st.ListSystemRequirements(env.f.ID)
	if err != nil || len(rows) != 1 || rows[0].RepoName != "order-svc" {
		t.Fatalf("persisted rows = %+v (%v)", rows, err)
	}

	code, raw = designReq(t, app, token, "POST", base, map[string]any{"title": "no repo"})
	wantErrcode(t, code, raw, errcode.VALIDATION_MISSING_PARAM, fiber.StatusBadRequest)

	code, raw = designReq(t, app, token, "POST", base, map[string]any{"repo_id": 999999})
	wantErrcode(t, code, raw, errcode.REPO_NOT_FOUND, fiber.StatusNotFound)

	code, raw = designReq(t, app, token, "POST", "/api/features/999999/system-requirements",
		map[string]any{"repo_id": env.r1.ID})
	wantErrcode(t, code, raw, errcode.FEATURE_NOT_FOUND, fiber.StatusNotFound)

	// Non-numeric :id and an unparseable body hit the two 400 guards before any store call.
	code, raw = designReq(t, app, token, "POST", "/api/features/abc/system-requirements",
		map[string]any{"repo_id": env.r1.ID})
	wantErrcode(t, code, raw, errcode.VALIDATION_INVALID_BODY, fiber.StatusBadRequest)
	code, raw = designReq(t, app, token, "POST", base, "not-json")
	wantErrcode(t, code, raw, errcode.VALIDATION_INVALID_BODY, fiber.StatusBadRequest)

	// prd:write gate: operations holds no global row and no project overlay -> 403 PERM_DENIED.
	ops := materialsUser(t, st, "ops-sysreq@test.local", "operations")
	code, raw = designReq(t, app, ops, "POST", base, map[string]any{"repo_id": env.r1.ID})
	wantErrcode(t, code, raw, errcode.PERM_DENIED, fiber.StatusForbidden)
}

// TestUpdateDeleteSysReqHTTP: PUT re-attaches the shard (repo_id required and validated, unknown
// shard 404s) and DELETE removes it.
func TestUpdateDeleteSysReqHTTP(t *testing.T) {
	_, st, app, token := designTestApp(t)
	if err := st.Seed(); err != nil { // matrix rows for the 403 gate below
		t.Fatal(err)
	}
	env := sysreqCrudFixture(t, st)
	sr := &model.SystemRequirement{FeatureID: env.f.ID, RepoID: env.r1.ID, Title: "回调幂等 @ order-svc"}
	if err := st.CreateSystemRequirement(sr); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/system-requirements/%d", sr.ID)
	ops := materialsUser(t, st, "ops-sysreq2@test.local", "operations")

	code, raw := designReq(t, app, token, "PUT", path, map[string]any{
		"repo_id": env.r2.ID, "title": "回调幂等(改挂)",
	})
	if code != fiber.StatusOK || raw != `{"ok":true}` {
		t.Fatalf("update = %d (%s)", code, raw)
	}
	got, err := st.GetSystemRequirement(sr.ID)
	if err != nil || got.RepoID != env.r2.ID || got.Title != "回调幂等(改挂)" {
		t.Fatalf("updated shard = %+v (%v)", got, err)
	}

	code, raw = designReq(t, app, token, "PUT", path, map[string]any{"title": "no repo"})
	wantErrcode(t, code, raw, errcode.VALIDATION_MISSING_PARAM, fiber.StatusBadRequest)

	code, raw = designReq(t, app, token, "PUT", path, map[string]any{"repo_id": 999999})
	wantErrcode(t, code, raw, errcode.REPO_NOT_FOUND, fiber.StatusNotFound)

	code, raw = designReq(t, app, token, "PUT", "/api/system-requirements/999999",
		map[string]any{"repo_id": env.r1.ID})
	wantErrcode(t, code, raw, errcode.SYSREQ_NOT_FOUND, fiber.StatusNotFound)

	// Non-numeric :id, unparseable body, and the prd:write gate (403).
	code, raw = designReq(t, app, token, "PUT", "/api/system-requirements/abc",
		map[string]any{"repo_id": env.r1.ID})
	wantErrcode(t, code, raw, errcode.VALIDATION_INVALID_BODY, fiber.StatusBadRequest)
	code, raw = designReq(t, app, token, "PUT", path, "not-json")
	wantErrcode(t, code, raw, errcode.VALIDATION_INVALID_BODY, fiber.StatusBadRequest)
	code, raw = designReq(t, app, ops, "PUT", path, map[string]any{"repo_id": env.r1.ID})
	wantErrcode(t, code, raw, errcode.PERM_DENIED, fiber.StatusForbidden)

	code, raw = designReq(t, app, token, "DELETE", path, nil)
	if code != fiber.StatusOK || raw != `{"ok":true}` {
		t.Fatalf("delete = %d (%s)", code, raw)
	}
	if rows, err := st.ListSystemRequirements(env.f.ID); err != nil || len(rows) != 0 {
		t.Fatalf("shards after delete = %d (%v)", len(rows), err)
	}

	// Delete guards: non-numeric :id and the prd:write gate.
	code, raw = designReq(t, app, token, "DELETE", "/api/system-requirements/abc", nil)
	wantErrcode(t, code, raw, errcode.VALIDATION_INVALID_BODY, fiber.StatusBadRequest)
	srGuard := &model.SystemRequirement{FeatureID: env.f.ID, RepoID: env.r1.ID, Title: "guard shard"}
	if err := st.CreateSystemRequirement(srGuard); err != nil {
		t.Fatal(err)
	}
	code, raw = designReq(t, app, ops, "DELETE",
		fmt.Sprintf("/api/system-requirements/%d", srGuard.ID), nil)
	wantErrcode(t, code, raw, errcode.PERM_DENIED, fiber.StatusForbidden)
}

// TestGenerateDefaultsHTTP: the one-click split expands the requirement's repo attachments 1:1
// and is idempotent on replay; an unknown feature exits 404.
func TestGenerateDefaultsHTTP(t *testing.T) {
	_, st, app, token := designTestApp(t)
	if err := st.Seed(); err != nil { // matrix rows for the 403 gate below
		t.Fatal(err)
	}
	env := sysreqCrudFixture(t, st)
	if err := st.SetRequirementRepos(env.q.ID, []model.RequirementRepo{
		{RepoID: env.r1.ID}, {RepoID: env.r2.ID},
	}); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/features/%d/system-requirements/generate-defaults", env.f.ID)

	code, raw := designReq(t, app, token, "POST", path, nil)
	if code != fiber.StatusOK || raw != `{"created":2}` {
		t.Fatalf("generate = %d (%s), want created=2", code, raw)
	}
	code, raw = designReq(t, app, token, "POST", path, nil)
	if code != fiber.StatusOK || raw != `{"created":0}` {
		t.Fatalf("generate replay = %d (%s), want created=0", code, raw)
	}
	rows, err := st.ListSystemRequirements(env.f.ID)
	if err != nil || len(rows) != 2 {
		t.Fatalf("shards after defaults = %d (%v)", len(rows), err)
	}
	wantTitles := map[string]bool{
		"回调幂等 @ order-svc": false, "回调幂等 @ pay-svc": false,
	}
	for _, r := range rows {
		if _, ok := wantTitles[r.Title]; !ok {
			t.Fatalf("unexpected shard title %q", r.Title)
		}
		wantTitles[r.Title] = true
	}
	for title, seen := range wantTitles {
		if !seen {
			t.Fatalf("missing default shard %q", title)
		}
	}

	code, raw = designReq(t, app, token, "POST",
		"/api/features/999999/system-requirements/generate-defaults", nil)
	wantErrcode(t, code, raw, errcode.FEATURE_NOT_FOUND, fiber.StatusNotFound)

	// Non-numeric :id and the prd:write gate.
	code, raw = designReq(t, app, token, "POST",
		"/api/features/abc/system-requirements/generate-defaults", nil)
	wantErrcode(t, code, raw, errcode.VALIDATION_INVALID_BODY, fiber.StatusBadRequest)
	ops := materialsUser(t, st, "ops-sysreq3@test.local", "operations")
	code, raw = designReq(t, app, ops, "POST", path, nil)
	wantErrcode(t, code, raw, errcode.PERM_DENIED, fiber.StatusForbidden)
}

// TestRepoKBDocsHTTP: GET /repos/:id/kb returns the repo's docs ordered by kind.
func TestRepoKBDocsHTTP(t *testing.T) {
	_, st, app, token := designTestApp(t)
	repoID := designRepo(t, st)
	for _, kd := range []struct{ kind, body string }{
		{"SUMMARY", "# summary"}, {"README", "# readme"},
	} {
		if err := st.SaveKBDoc(repoID, kd.kind, kd.body); err != nil {
			t.Fatal(err)
		}
	}

	code, raw := designReq(t, app, token, "GET",
		fmt.Sprintf("/api/repos/%d/kb", repoID), nil)
	if code != fiber.StatusOK {
		t.Fatalf("status = %d (%s)", code, raw)
	}
	var docs []model.KBDoc
	if err := json.Unmarshal([]byte(raw), &docs); err != nil {
		t.Fatal(err)
	}
	if len(docs) != 2 || docs[0].Kind != "README" || docs[1].Kind != "SUMMARY" {
		t.Fatalf("docs = %+v, want kind-sorted README/SUMMARY", docs)
	}
	if docs[0].Content != "# readme" {
		t.Fatalf("doc content = %q", docs[0].Content)
	}
}
