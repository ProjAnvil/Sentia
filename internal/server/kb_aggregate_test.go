// kb_aggregate_test.go: sidebar IA spec §5 — GET /kb (repo-grouped four-piece KB docs for the
// /knowledge-base page) through the full HTTP stack (designTestApp → app.Test): empty case,
// happy path with repo grouping/name projection/kind ordering, repos without docs excluded,
// project scoping for regular users (member union / non-member empty), and the errcode exit
// for a bad project_id. No new error codes: VALIDATION_INVALID_PARAM / INTERNAL_ERROR reuse.
package server

import (
	"encoding/json"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/model"
	"sentia/internal/store"
)

// kbAggregateFixture builds one project with two repos; only r1 carries KB docs (README+SUMMARY),
// r2 stays bare — the aggregate must group r1's docs and skip r2 entirely.
func kbAggregateFixture(t *testing.T, st *store.Store) (projID, repoID int64) {
	t.Helper()
	p := &model.Project{Name: "kb-proj"}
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
	if err := st.SaveKBDoc(r1.ID, "SUMMARY", "# summary body"); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveKBDoc(r1.ID, "README", "# readme body"); err != nil {
		t.Fatal(err)
	}
	return p.ID, r1.ID
}

// getKB sends GET /api/kb and decodes either the aggregate (200) or the {"error","code"} body.
func getKB(t *testing.T, app *fiber.App, token, query string) (int, []map[string]any, errcodeBody) {
	t.Helper()
	code, raw := designReq(t, app, token, "GET", "/api/kb"+query, nil)
	if code == fiber.StatusOK {
		items := []map[string]any{}
		if err := json.Unmarshal([]byte(raw), &items); err != nil {
			t.Fatalf("decode aggregate: %v (%s)", err, raw)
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

func TestKBAggregate(t *testing.T) {
	// Empty case (isolated store): a fresh database returns 200 + [].
	{
		_, _, app2, tok2 := designTestApp(t)
		code, items, _ := getKB(t, app2, tok2, "")
		if code != fiber.StatusOK || len(items) != 0 {
			t.Fatalf("empty db = %d items=%d (want 200/0)", code, len(items))
		}
	}

	_, st, app, token := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	projID, repoID := kbAggregateFixture(t, st)

	// Happy path: only the doc-carrying repo appears, with name projection and kind-sorted docs.
	code, items, _ := getKB(t, app, token, "")
	if code != fiber.StatusOK {
		t.Fatalf("status = %d", code)
	}
	if len(items) != 1 {
		t.Fatalf("items = %d (want 1, repos without docs do not appear): %v", len(items), items)
	}
	got := items[0]
	if got["repo_id"].(float64) != float64(repoID) || got["repo_name"] != "order-svc" {
		t.Fatalf("repo projection error: %v", got)
	}
	docs, ok := got["docs"].([]any)
	if !ok || len(docs) != 2 {
		t.Fatalf("docs should have 2 items: %v", got["docs"])
	}
	// Order("r.name, k.kind") → README before SUMMARY (same ordering contract as /repos/:id/kb)
	if docs[0].(map[string]any)["kind"] != "README" || docs[0].(map[string]any)["content"] != "# readme body" {
		t.Fatalf("docs[0] should be README: %v", docs[0])
	}
	if docs[1].(map[string]any)["kind"] != "SUMMARY" {
		t.Fatalf("docs[1] should be SUMMARY: %v", docs[1])
	}

	// ?project_id= narrows like /repos (admin keeps an explicit project filter).
	if code, items, _ = getKB(t, app, token, "?project_id=99999"); code != fiber.StatusOK || len(items) != 0 {
		t.Fatalf("unknown project should be 200/0: %d %v", code, items)
	}
	if code, items, _ = getKB(t, app, token, "?project_id=0"); code != fiber.StatusOK || len(items) != 1 {
		t.Fatalf("project_id=0 should keep the full set: %d %v", code, items)
	}

	// Errcode exit: non-numeric/negative project_id → 400 VALIDATION_INVALID_PARAM (no new codes).
	for _, q := range []string{"?project_id=abc", "?project_id=-1"} {
		code, _, eb := getKB(t, app, token, q)
		if code != fiber.StatusBadRequest || eb.Code != "VALIDATION_INVALID_PARAM" {
			t.Errorf("%s = %d %+v (want 400 VALIDATION_INVALID_PARAM)", q, code, eb)
		}
	}

	// Project scoping (scopeProjectList semantics like /repos): a member of kb-proj sees the repo,
	// a non-member gets an empty aggregate (not 403, no probing).
	member := materialsUser(t, st, "dev-kb@test.local", "development")
	outsider := materialsUser(t, st, "dev-kb-other@test.local", "development")
	memberUser, err := st.GetUserByEmail("dev-kb@test.local")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetProjectMember(projID, memberUser.ID, "member"); err != nil {
		t.Fatal(err)
	}
	if code, items, _ = getKB(t, app, member, ""); code != fiber.StatusOK || len(items) != 1 {
		t.Fatalf("member should see 1 repo: %d %v", code, items)
	}
	if code, items, _ = getKB(t, app, outsider, ""); code != fiber.StatusOK || len(items) != 0 {
		t.Fatalf("a non-member should see 0 (empty list, not 403): %d %v", code, items)
	}
}
