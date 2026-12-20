// designs_test.go: full-stack tests for the design artifact v2 REST API (Task 6) — app.Test goes through
// authMiddleware → write-side entity:write (+ project overlay) → routes → store → graph.
// Four cases: CRUD+confirm (the DEFINES edge lands in the graph), reject deletes the row (the edge is removed via rebuild),
// write-side 403 without entity:write, and menu/matrix seed assertions.
package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/graph"
	"sentia/internal/model"
	"sentia/internal/store"
)

// designTestApp builds a Server with an OpenPlain store, a graph, and an admin session (same as
// mcpTestApp, plus graph.New attached so DEFINES edges can be asserted; store.Open is unusable in tests because of vec0).
func designTestApp(t *testing.T) (*Server, *store.Store, *fiber.App, string) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.OpenPlain(dir+"/designs.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.SeedGroupsOnly(); err != nil {
		t.Fatal(err)
	}
	u, err := st.CreateUser("designs@test.local", "designs", "pass123", true, nil, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	token, err := st.CreateSession(u.ID)
	if err != nil {
		t.Fatal(err)
	}
	gr := graph.New(st, "")
	t.Cleanup(func() { gr.Close() })
	s := &Server{St: st, DataDir: dir, G: gr}
	// Registered last so it runs first: wait for fire-and-forget background jobs
	// (e.g. post-registration auto-perception) before the store closes and before
	// t.TempDir removes DataDir. Without this, a late writer makes TempDir cleanup
	// fail with "directory not empty".
	t.Cleanup(s.WaitBackground)
	return s, st, s.Handler(), token
}

// designRepo creates a project + repo and returns the repo ID.
func designRepo(t *testing.T, st *store.Store) int64 {
	t.Helper()
	p := &model.Project{Name: "design-proj"}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	r := &model.Repo{ProjectID: p.ID, Name: "design-svc", URL: t.TempDir()}
	if err := st.CreateRepo(r, ""); err != nil {
		t.Fatal(err)
	}
	return r.ID
}

// unwrapAPIEnvelope strips the uniform success envelope (user ruling
// 2026-11-17) from a raw response body so pre-envelope assertions keep
// reading the payload: when raw is {"code":"OK",...,"data":<payload>}, the
// re-marshaled payload is returned. Every other body — error envelopes (tests
// parse their code/message directly), bare non-enveloped JSON, non-JSON — is
// returned unchanged.
func unwrapAPIEnvelope(raw string) string {
	var env struct {
		Code string          `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal([]byte(raw), &env); err != nil || env.Code != "OK" || len(env.Data) == 0 {
		return raw
	}
	return string(env.Data)
}

// designReq sends a session-carrying JSON request, returning the status code
// and the response body with the success envelope unwrapped (errors keep
// their envelope shape for the errcodeBody parses).
func designReq(t *testing.T, app *fiber.App, token, method, path string, body any) (int, string) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		rd = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, rd)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := app.Test(req, 10000)
	if err != nil {
		t.Fatalf("app.Test(%s %s): %v", method, path, err)
	}
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, unwrapAPIEnvelope(string(raw))
}

// graphHasDesign reports whether the repo's outgoing graph adjacency contains the design node (only confirmed designs enter the graph;
// its presence is equivalent to the presence of the DEFINES(repo→design) edge).
func graphHasDesign(s *Server, repoID, designID int64, nodeType string) bool {
	items, err := s.G.Impact("repo", repoID, 1)
	if err != nil {
		return false
	}
	for _, it := range items {
		if it.Type == nodeType && it.ID == designID {
			return true
		}
	}
	return false
}

// designAuditActions collects the set of audit actions for the entity type.
func designAuditActions(t *testing.T, st *store.Store, entityType string) map[string]bool {
	t.Helper()
	logs, err := st.ListAudit(store.AuditFilter{EntityType: entityType})
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, l := range logs {
		out[l.Action] = true
	}
	return out
}

// TestDesignCRUDAndConfirm: create draft (AI entry) → visible in list → PUT update →
// confirm finalizes → DEFINES(repo→enum_design) appears in the graph; natural-key conflict 409;
// database-designs is isomorphic (one handler set dispatching to a second table; manual creation defaults to confirmed).
func TestDesignCRUDAndConfirm(t *testing.T) {
	s, st, app, token := designTestApp(t)
	repoID := designRepo(t, st)

	draft := &model.EnumDesign{RepoID: repoID, Code: "OrderStatus", Name: "订单状态", ValuesJSON: `["PAID","REFUNDED"]`}
	_, action, err := st.UpsertDesignDraft(store.DesignKindEnum, draft)
	if err != nil || action != store.UpsertActionCreated {
		t.Fatalf("UpsertDesignDraft = %q, %v (want created)", action, err)
	}
	code, raw := designReq(t, app, token, "GET", fmt.Sprintf("/api/design/enum?repo_id=%d", repoID), nil)
	if code != fiber.StatusOK || !strings.Contains(raw, "OrderStatus") || !strings.Contains(raw, "draft") {
		t.Fatalf("GET list code=%d raw=%s", code, raw)
	}
	// Drafts do not enter the graph: DEFINES edges only for the confirmed state
	s.G.Refresh()
	if graphHasDesign(s, repoID, draft.ID, "enum_design") {
		t.Fatal("at draft stage there should be no DEFINES edges")
	}

	code, raw = designReq(t, app, token, "PUT", fmt.Sprintf("/api/design/enum/%d", draft.ID), map[string]any{
		"repo_id": repoID, "code": "OrderStatus", "name": "订单状态",
		"description": "订单生命周期", "values_json": `["PAID"]`,
	})
	if code != fiber.StatusOK {
		t.Fatalf("PUT update code=%d raw=%s", code, raw)
	}
	code, raw = designReq(t, app, token, "GET", fmt.Sprintf("/api/design/enum/%d", draft.ID), nil)
	if code != fiber.StatusOK || !strings.Contains(raw, "订单生命周期") {
		t.Fatalf("GET after update code=%d raw=%s", code, raw)
	}

	code, raw = designReq(t, app, token, "POST", fmt.Sprintf("/api/design/enum/%d/confirm", draft.ID), nil)
	if code != fiber.StatusOK {
		t.Fatalf("confirm code=%d raw=%s", code, raw)
	}
	code, raw = designReq(t, app, token, "GET", fmt.Sprintf("/api/design/enum/%d", draft.ID), nil)
	if code != fiber.StatusOK || !strings.Contains(raw, "confirmed") {
		t.Fatalf("GET confirmed state code=%d raw=%s", code, raw)
	}
	s.G.Refresh()
	if !graphHasDesign(s, repoID, draft.ID, "enum_design") {
		t.Fatal("after confirm, a DEFINES(repo->enum_design) edge should exist")
	}

	// Natural key (repo_id, code) conflict → 409
	code, raw = designReq(t, app, token, "POST", "/api/design/enum", map[string]any{
		"repo_id": repoID, "code": "OrderStatus", "name": "重复枚举",
	})
	if code != fiber.StatusConflict {
		t.Fatalf("duplicate natural key code=%d raw=%s (want 409)", code, raw)
	}

	// database-designs isomorphic: manual creation defaults to confirmed → enters the graph directly
	code, raw = designReq(t, app, token, "POST", "/api/design/db", map[string]any{
		"repo_id": repoID, "name": "orders_db", "tables_json": `{"tables":[{"name":"orders"}]}`,
	})
	if code != fiber.StatusOK {
		t.Fatalf("POST /api/design/db code=%d raw=%s", code, raw)
	}
	var dbDesign model.DatabaseDesign
	if err := json.Unmarshal([]byte(raw), &dbDesign); err != nil {
		t.Fatal(err)
	}
	s.G.Refresh()
	if !graphHasDesign(s, repoID, dbDesign.ID, "database_design") {
		t.Fatal("a manually created (default confirmed) database_design should have a DEFINES edge")
	}

	actions := designAuditActions(t, st, "enum_design")
	for _, want := range []string{"design.update", "design.confirm"} {
		if !actions[want] {
			t.Errorf("audit missing %s (got %v)", want, actions)
		}
	}
	if actions := designAuditActions(t, st, "database_design"); !actions["design.create"] {
		t.Errorf("audit missing design.create (got %v)", actions)
	}

	// DELETE a confirmed design: row deleted (GET 404) + DEFINES edge removed via rebuild + design.delete audit
	if code, raw = designReq(t, app, token, "DELETE", fmt.Sprintf("/api/design/db/%d", dbDesign.ID), nil); code != fiber.StatusOK {
		t.Fatalf("DELETE code=%d raw=%s", code, raw)
	}
	if code, raw = designReq(t, app, token, "GET", fmt.Sprintf("/api/design/db/%d", dbDesign.ID), nil); code != fiber.StatusNotFound {
		t.Fatalf("after DELETE, GET code=%d raw=%s (want 404)", code, raw)
	}
	s.G.Refresh()
	if graphHasDesign(s, repoID, dbDesign.ID, "database_design") {
		t.Fatal("DEFINES edges should be removed on rebuild after DELETE")
	}
	if actions = designAuditActions(t, st, "database_design"); !actions["design.delete"] {
		t.Errorf("audit missing design.delete (got %v)", actions)
	}
}

// TestDesignRejectDeletes: reject = row deletion: once a confirmed design is rejected the row disappears (GET 404,
// store-layer ErrNotFound), the DEFINES edge is removed via rebuild, repeat reject 404, audit design.reject.
func TestDesignRejectDeletes(t *testing.T) {
	s, st, app, token := designTestApp(t)
	repoID := designRepo(t, st)

	draft := &model.EnumDesign{RepoID: repoID, Code: "PayChannel", Name: "支付渠道"}
	if _, _, err := st.UpsertDesignDraft(store.DesignKindEnum, draft); err != nil {
		t.Fatal(err)
	}
	if code, raw := designReq(t, app, token, "POST", fmt.Sprintf("/api/design/enum/%d/confirm", draft.ID), nil); code != fiber.StatusOK {
		t.Fatalf("precondition confirm code=%d raw=%s", code, raw)
	}
	s.G.Refresh()
	if !graphHasDesign(s, repoID, draft.ID, "enum_design") {
		t.Fatal("precondition: after confirm, a DEFINES edge should exist")
	}

	code, raw := designReq(t, app, token, "POST", fmt.Sprintf("/api/design/enum/%d/reject", draft.ID), nil)
	if code != fiber.StatusOK {
		t.Fatalf("reject code=%d raw=%s", code, raw)
	}
	if code, raw = designReq(t, app, token, "GET", fmt.Sprintf("/api/design/enum/%d", draft.ID), nil); code != fiber.StatusNotFound {
		t.Fatalf("after reject, GET code=%d raw=%s (want 404)", code, raw)
	}
	if _, err := st.GetDesign(store.DesignKindEnum, draft.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("after reject, the row should be deleted, GetDesign err=%v", err)
	}
	if code, _ = designReq(t, app, token, "POST", fmt.Sprintf("/api/design/enum/%d/reject", draft.ID), nil); code != fiber.StatusNotFound {
		t.Fatalf("duplicate reject code=%d (want 404)", code)
	}
	s.G.Refresh()
	if graphHasDesign(s, repoID, draft.ID, "enum_design") {
		t.Fatal("after reject, DEFINES edges should be removed on rebuild")
	}
	if actions := designAuditActions(t, st, "enum_design"); !actions["design.reject"] {
		t.Errorf("audit missing design.reject (got %v)", actions)
	}
}

// TestDesignWriteRequiresPermission: a user without entity:write (product group,
// matrix explicitly false and not a project member) POSTs → 403, and the denial leaves an rbac.denied audit.
func TestDesignWriteRequiresPermission(t *testing.T) {
	_, st, app, _ := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	viewer, err := st.CreateUser("viewer@test.local", "viewer", "pass123", false, []string{"product"}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	vt, err := st.CreateSession(viewer.ID)
	if err != nil {
		t.Fatal(err)
	}
	repoID := designRepo(t, st)

	code, raw := designReq(t, app, vt, "POST", "/api/design/enum", map[string]any{
		"repo_id": repoID, "code": "NoPerm", "name": "越权枚举",
	})
	if code != fiber.StatusForbidden {
		t.Fatalf("without entity:write, POST code=%d raw=%s (want 403)", code, raw)
	}
	denied := false
	logs, err := st.ListAudit(store.AuditFilter{EntityType: "action"})
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range logs {
		if l.Action == "rbac.denied" && strings.Contains(l.Detail, "entity:write") {
			denied = true
		}
	}
	if !denied {
		t.Error("403 rejection should leave an rbac.denied audit entry")
	}
}

// TestDesignPutRejectsRepoMove: a project-overlay writer (product group, global entity:write=false,
// maintainer of project A) PUTs a design of project A and moves repo_id to a repo of project B: authorization is judged
// by the current repo's project, so switching repos is rejected (400; repo ownership cannot be changed via PUT) and the write does not land;
// same-repo whole-row commits are unaffected.
func TestDesignPutRejectsRepoMove(t *testing.T) {
	_, st, app, _ := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	pa := &model.Project{Name: "proj-a"}
	if err := st.CreateProject(pa); err != nil {
		t.Fatal(err)
	}
	pb := &model.Project{Name: "proj-b"}
	if err := st.CreateProject(pb); err != nil {
		t.Fatal(err)
	}
	repoA := &model.Repo{ProjectID: pa.ID, Name: "svc-a", URL: t.TempDir()}
	if err := st.CreateRepo(repoA, ""); err != nil {
		t.Fatal(err)
	}
	repoB := &model.Repo{ProjectID: pb.ID, Name: "svc-b", URL: t.TempDir()}
	if err := st.CreateRepo(repoB, ""); err != nil {
		t.Fatal(err)
	}
	writer, err := st.CreateUser("maintainer-a@test.local", "maintainer-a", "pass123", false, []string{"product"}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetProjectMember(pa.ID, writer.ID, "maintainer"); err != nil {
		t.Fatal(err)
	}
	wt, err := st.CreateSession(writer.ID)
	if err != nil {
		t.Fatal(err)
	}
	draft := &model.EnumDesign{RepoID: repoA.ID, Code: "ShipMode", Name: "配送方式"}
	if _, _, err := st.UpsertDesignDraft(store.DesignKindEnum, draft); err != nil {
		t.Fatal(err)
	}

	// Precondition: the overlay writer can PUT whole rows of this project's designs (same repo 200)
	code, raw := designReq(t, app, wt, "PUT", fmt.Sprintf("/api/design/enum/%d", draft.ID), map[string]any{
		"repo_id": repoA.ID, "code": "ShipMode", "name": "配送方式", "values_json": `["SEA"]`,
	})
	if code != fiber.StatusOK {
		t.Fatalf("overlay writer, same repo PUT code=%d raw=%s (want 200)", code, raw)
	}
	// Moving the repo to unprivileged project B → 400 (repo ownership change rejected), the row stays in repo A
	code, raw = designReq(t, app, wt, "PUT", fmt.Sprintf("/api/design/enum/%d", draft.ID), map[string]any{
		"repo_id": repoB.ID, "code": "ShipMode", "name": "配送方式", "values_json": `["SEA"]`,
	})
	if code != fiber.StatusBadRequest {
		t.Fatalf("changing repo_id to a project B repo code=%d raw=%s (want 400, move rejected)", code, raw)
	}
	got, err := st.GetDesign(store.DesignKindEnum, draft.ID)
	if err != nil {
		t.Fatal(err)
	}
	if ed, ok := got.(*model.EnumDesign); !ok || ed.RepoID != repoA.ID {
		t.Fatalf("design row repo should stay %d, got %+v", repoA.ID, got)
	}
}

// TestGraphRedisKeyConfirmedEdges: the confirmed-state gate for redis_key entering the graph (spec §5.3, same as
// enum/database): draft rows do not enter the graph (no USES/REFERENCES/DEFINES edges);
// after confirm the DEFINES(repo→redis_key) edge lands and the legacy USES(repo→redis_key) edge is preserved.
func TestGraphRedisKeyConfirmedEdges(t *testing.T) {
	s, st, _, _ := designTestApp(t)
	repoID := designRepo(t, st)

	draft := &model.RedisKeyDesign{RepoID: repoID, KeyPattern: "order:{id}:status", Source: "ai"}
	_, action, err := st.UpsertDesignDraft(store.DesignKindRedisKey, draft)
	if err != nil || action != store.UpsertActionCreated {
		t.Fatalf("UpsertDesignDraft = %q, %v (want created)", action, err)
	}
	s.G.Refresh()
	if graphHasDesign(s, repoID, draft.ID, "redis_key") {
		t.Fatal("at draft stage redis_key should not enter the graph (no edges)")
	}

	if err := st.ConfirmDesign(store.DesignKindRedisKey, draft.ID); err != nil {
		t.Fatal(err)
	}
	s.G.Refresh()
	if !graphHasDesign(s, repoID, draft.ID, "redis_key") {
		t.Fatal("after confirm, redis_key should enter the graph")
	}
	if !s.G.HasEdge(graph.Key("repo", repoID), graph.Key("redis_key", draft.ID), graph.LDefines) {
		t.Fatal("after confirm, a DEFINES(repo->redis_key) edge should exist (spec section 5.3)")
	}
	if !s.G.HasEdge(graph.Key("repo", repoID), graph.Key("redis_key", draft.ID), graph.LUses) {
		t.Fatal("legacy USES(repo->redis_key) edge should be kept")
	}
}

// TestDesignMenusSeeded menu/matrix seed: enum-designs / database-designs are present in the
// registry (English label, main.design group, enabled), Seed is idempotent; the write-side matrix is
// exactly the same as redis_keys (development/admin allowed, product/testing denied).
func TestDesignMenusSeeded(t *testing.T) {
	dir := t.TempDir()
	st, err := store.OpenPlain(dir+"/menus.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	for i := 0; i < 2; i++ {
		if err := st.Seed(); err != nil {
			t.Fatalf("Seed #%d: %v", i+1, err)
		}
	}
	menus, err := st.ListMenuRegistry()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]struct{ Label, Group string }{
		// sidebar IA (2026-11-19): design pages live in the main.meta design block
		"enum-designs":     {"Enum Designs", "main.meta"},
		"database-designs": {"Database Designs", "main.meta"},
	}
	counts := map[string]int{}
	for _, m := range menus {
		counts[m.Key]++
	}
	rows := map[string]model.MenuRegistry{}
	for _, m := range menus {
		rows[m.Key] = m
	}
	for key, w := range want {
		if counts[key] != 1 {
			t.Errorf("menu %s appears %d times (Seed should be idempotent)", key, counts[key])
			continue
		}
		r := rows[key]
		if r.Label != w.Label || r.Group != w.Group || !r.Enabled {
			t.Errorf("menu %s = {Label:%s Group:%s Enabled:%v}, want {%s %s true}",
				key, r.Label, r.Group, r.Enabled, w.Label, w.Group)
		}
	}
	matrix, err := st.ListMatrix()
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, e := range matrix {
		have[e.Role+"|"+e.Action] = e.Allowed
	}
	for _, c := range []struct {
		key  string
		want bool
	}{
		{"development|entity:write", true},
		{"admin|entity:write", true},
		{"product|entity:write", false},
		{"testing|entity:write", false},
	} {
		if got, ok := have[c.key]; !ok || got != c.want {
			t.Errorf("matrix %s = %v(ok=%v), want %v", c.key, got, ok, c.want)
		}
	}
}
