// systemreq_list_test.go: sidebar IA spec §3/§5 — the global GET /system-requirements endpoint
// goes through the full HTTP stack (designTestApp → app.Test): empty case, happy path with
// feature/repo projections + spec-version and running-pipeline counts, the view=executions
// filter, project scoping for regular users, and errcode exits for bad query params.
package server

import (
	"encoding/json"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/model"
	"sentia/internal/store"
)

// sysreqListFixture builds one project with two repos, a feature with a source requirement, and
// two system requirements (one carrying two spec versions + a running pipeline, one bare).
func sysreqListFixture(t *testing.T, st *store.Store) (*model.Feature, *model.SystemRequirement) {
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
	// sr1: source item + two spec versions + one running pipeline; sr2: bare shard.
	sr1 := &model.SystemRequirement{FeatureID: f.ID, RepoID: r1.ID, RequirementID: reqs[0].ID, Title: "余额查询 @ order-svc"}
	sr2 := &model.SystemRequirement{FeatureID: f.ID, RepoID: r2.ID, Title: "支付回调 @ pay-svc"}
	for _, sr := range []*model.SystemRequirement{sr1, sr2} {
		if err := st.CreateSystemRequirement(sr); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.SaveSpec(f.ID, sr1.ID, "v1", true); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SaveSpec(f.ID, sr1.ID, "v2", false); err != nil {
		t.Fatal(err)
	}
	pl := &model.AgentPipeline{
		FeatureID: f.ID, RepoID: r1.ID, SystemRequirementID: sr1.ID,
		BaseBranch: "main", BranchName: "sentia/feature-1-1", Status: "coding", Stage: "coding",
	}
	if err := st.CreatePipeline(pl); err != nil {
		t.Fatal(err)
	}
	return f, sr1
}

// getSysreqList sends GET /api/system-requirements and decodes either the item list (200) or
// the {"error","code"} body (non-200).
func getSysreqList(t *testing.T, app *fiber.App, token, query string) (int, []map[string]any, errcodeBody) {
	t.Helper()
	code, raw := designReq(t, app, token, "GET", "/api/system-requirements"+query, nil)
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
		code, items, _ := getSysreqList(t, app2, tok2, "")
		if code != fiber.StatusOK || len(items) != 0 {
			t.Fatalf("empty db = %d items=%d（期望 200/0）", code, len(items))
		}
	}

	_, st, app, token := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	f, sr1 := sysreqListFixture(t, st)

	// Happy path: projections + counts (spec_version_count=2 incl. the unfrozen v2; running=1).
	code, items, _ := getSysreqList(t, app, token, "")
	if code != fiber.StatusOK {
		t.Fatalf("status = %d", code)
	}
	if len(items) != 2 {
		t.Fatalf("items = %d（期望 2）: %v", len(items), items)
	}
	byTitle := map[string]map[string]any{}
	for _, it := range items {
		byTitle[it["title"].(string)] = it
	}
	got := byTitle["余额查询 @ order-svc"]
	if got == nil {
		t.Fatalf("缺 sr1 行: %v", items)
	}
	if got["feature_id"].(float64) != float64(f.ID) || got["feature_title"] != "下单优化" ||
		got["repo_name"] != "order-svc" || got["repo_id"] == nil {
		t.Fatalf("sr1 feature/repo 投影错误: %v", got)
	}
	if got["requirement_id"].(float64) == 0 || got["requirement_title"] != "余额实时查询" {
		t.Fatalf("sr1 来源条目投影错误: %v", got)
	}
	if got["spec_version_count"].(float64) != 2 {
		t.Fatalf("sr1 spec_version_count = %v（期望 2）", got["spec_version_count"])
	}
	if got["running_pipelines"].(float64) != 1 {
		t.Fatalf("sr1 running_pipelines = %v（期望 1）", got["running_pipelines"])
	}
	bare := byTitle["支付回调 @ pay-svc"]
	if bare == nil {
		t.Fatalf("缺 sr2 行: %v", items)
	}
	if bare["requirement_id"].(float64) != 0 || bare["requirement_title"] != "" {
		t.Fatalf("sr2 无来源应为 0/空: %v", bare)
	}
	if bare["running_pipelines"].(float64) != 0 {
		t.Fatalf("sr2 running_pipelines = %v（期望 0）", bare["running_pipelines"])
	}

	// view=executions: only shards with running pipelines survive.
	_, execItems, _ := getSysreqList(t, app, token, "?view=executions")
	if len(execItems) != 1 || execItems[0]["title"] != sr1.Title {
		t.Fatalf("view=executions 应只剩 sr1: %v", execItems)
	}
	// view=all is the accepted alias of the default view.
	if code, items, _ = getSysreqList(t, app, token, "?view=all"); code != fiber.StatusOK || len(items) != 2 {
		t.Fatalf("view=all = %d items=%d（期望 200/2）", code, len(items))
	}

	// Errcode exits: non-numeric/negative project_id / unknown view → 400 VALIDATION_INVALID_PARAM.
	for _, q := range []string{"?project_id=abc", "?project_id=-1", "?view=bogus"} {
		code, _, eb := getSysreqList(t, app, token, q)
		if code != fiber.StatusBadRequest || eb.Code != "VALIDATION_INVALID_PARAM" {
			t.Errorf("%s = %d %+v（期望 400 VALIDATION_INVALID_PARAM）", q, code, eb)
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
	if code, items, _ = getSysreqList(t, app, member, ""); code != fiber.StatusOK || len(items) != 2 {
		t.Fatalf("成员应见 2 行: %d %v", code, items)
	}
	if code, items, _ = getSysreqList(t, app, outsider, ""); code != fiber.StatusOK || len(items) != 0 {
		t.Fatalf("非成员应见 0 行（空列表非 403）: %d %v", code, items)
	}
}
