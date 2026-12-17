// materials_guard_test.go: sidebar IA spec §3/D4 — the projects/repos/databases CRUD write guards
// switched org:write|feature:write|entity:write (+ project overlays) to the single material:write
// action (admin + project_admin). Regression contract: development is denied on all three surfaces
// (spec D4 — it previously wrote repos/databases via entity:write), project_admin passes, and a
// denial leaves the rbac.denied audit entry naming material:write.
package server

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/model"
	"sentia/internal/store"
)

// materialsUser creates a non-admin user of the given group and returns a session token.
// materialsProjectMember creates a session user and registers it as a project
// member. HTTP project-scoped actions require membership (conformance spec D1).
func materialsProjectMember(t *testing.T, st *store.Store, email, group string, projectID int64) string {
	t.Helper()
	u, err := st.CreateUser(email, email, "pass123", false, []string{group}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetProjectMember(projectID, u.ID, "member"); err != nil {
		t.Fatal(err)
	}
	tok, err := st.CreateSession(u.ID)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func materialsUser(t *testing.T, st *store.Store, email, group string) string {
	t.Helper()
	u, err := st.CreateUser(email, email, "pass123", false, []string{group}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	tok, err := st.CreateSession(u.ID)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func TestMaterialsWriteGuards(t *testing.T) {
	_, st, app, _ := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	dev := materialsUser(t, st, "dev-materials@test.local", "development")
	padmin := materialsUser(t, st, "padmin@test.local", "project_admin")

	// development: denied on every materials write surface.
	// POST /repos and POST /databases were entity:write (dev=true before) — spec D4 narrowing;
	// PUT/DELETE /projects were feature:write (dev=true before) — same domain, same narrowing.
	// The 403s are structural, not incidental to a bad body: in every handler below the material:write
	// guard is the first statement, running before BodyParser validation and any store access — a dev
	// request would 403 even with a perfectly valid payload (positive paths prove the store side works).
	for _, tc := range []struct{ method, path string }{
		{"POST", "/api/projects"},
		{"PUT", "/api/projects/1"},
		{"DELETE", "/api/projects/1"},
		{"POST", "/api/repos"},
		{"PUT", "/api/repos/1"},
		{"DELETE", "/api/repos/1"},
		{"POST", "/api/databases"},
		{"DELETE", "/api/databases/1"},
	} {
		code, raw := designReq(t, app, dev, tc.method, tc.path, map[string]any{"name": "x"})
		if code != fiber.StatusForbidden {
			t.Errorf("dev %s %s = %d %s (want 403, spec D4)", tc.method, tc.path, code, raw)
		}
	}

	// The denial audits name material:write (guard switched, not the handler body).
	denied := false
	logs, err := st.ListAudit(store.AuditFilter{EntityType: "action"})
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range logs {
		if l.Action == "rbac.denied" && strings.Contains(l.Detail, "material:write") {
			denied = true
		}
	}
	if !denied {
		t.Error("403 rejection should leave an rbac.denied audit entry (material:write)")
	}

	// project_admin: full project CRUD passes.
	code, raw := designReq(t, app, padmin, "POST", "/api/projects", map[string]any{"name": "PA Proj", "description": "d"})
	if code != fiber.StatusOK {
		t.Fatalf("project_admin POST /api/projects = %d %s (want 200)", code, raw)
	}
	created := map[string]any{}
	if err := json.Unmarshal([]byte(raw), &created); err != nil {
		t.Fatal(err)
	}
	id := strconv.FormatInt(int64(created["id"].(float64)), 10)

	// project_admin repo + datasource creation through the real handler path (regression for the S1 review fix:
	// handleCreateRepo's residual entity:write overlay block would 403 exactly here — a project_admin without
	// entity:write attaching a repo to an existing project). Empty token/DSN keeps the nil test Vault on its
	// Encrypt("") short-circuit; the URL deliberately does not exist so the async auto-perception fails fast.
	code, raw = designReq(t, app, padmin, "POST", "/api/repos", map[string]any{
		"project_id": created["id"], "name": "PA Repo", "url": t.TempDir() + "/no-such-repo",
	})
	if code != fiber.StatusOK {
		t.Fatalf("project_admin POST /api/repos (project_id=%v) = %d %s (want 200, D4 material domain judged globally)", created["id"], code, raw)
	}
	repo := map[string]any{}
	if err := json.Unmarshal([]byte(raw), &repo); err != nil {
		t.Fatal(err)
	}
	code, raw = designReq(t, app, padmin, "POST", "/api/databases", map[string]any{
		"repo_id": repo["id"], "name": "PA DB", "db_type": "mysql",
	})
	if code != fiber.StatusOK {
		t.Fatalf("project_admin POST /api/databases = %d %s (want 200)", code, raw)
	}

	if code, raw = designReq(t, app, padmin, "PUT", "/api/projects/"+id, map[string]any{"name": "PA Proj 2"}); code != fiber.StatusOK {
		t.Fatalf("project_admin PUT /api/projects/%s = %d %s", id, code, raw)
	}
	if code, raw = designReq(t, app, padmin, "DELETE", "/api/projects/"+id, nil); code != fiber.StatusOK {
		t.Fatalf("project_admin DELETE /api/projects/%s = %d %s", id, code, raw)
	}
}

// TestMaterialsReadGate: sidebar IA §3/D4 — the read-side feature:read middleware must let the
// materials-only project_admin role through on exactly /api/menus and the materials list GETs
// (/api/projects|repos|databases + /api/groups for the projects page's group dropdown), while a
// non-feature:read principal still 403s elsewhere. Without this branch padmin's /api/menus 403s
// and the sidebar silently falls back to the static array with no material management group (caught by the
// S5 e2e gate).
func TestMaterialsReadGate(t *testing.T) {
	_, st, app, _ := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	padmin := materialsUser(t, st, "padmin-read@test.local", "project_admin")

	// /api/menus: 200 and carries the three materials rows (VisibleMenus material:write branch).
	code, raw := designReq(t, app, padmin, "GET", "/api/menus", nil)
	if code != fiber.StatusOK {
		t.Fatalf("project_admin GET /api/menus = %d %s (want 200)", code, raw)
	}
	menus := []map[string]any{}
	if err := json.Unmarshal([]byte(raw), &menus); err != nil {
		t.Fatal(err)
	}
	keys := map[string]bool{}
	for _, m := range menus {
		keys[m["key"].(string)] = true
	}
	for _, k := range []string{"projects", "repos", "databases"} {
		if !keys[k] {
			t.Errorf("project_admin /api/menus missing material key %s: %v", k, keys)
		}
	}

	// Materials list GETs pass for project_admin (feature:read OR material:write).
	// /api/groups joins the whitelist (S6 rider from the S5 review): Projects.vue loads it together
	// with /api/projects for the owning-group dropdown; without the branch padmin's /materials/projects
	// 403s mid-page and the project list never renders.
	// /api/matrix joins (2026-11-19): read-only permission metadata feeding frontend can().
	for _, p := range []string{"/api/projects", "/api/repos", "/api/databases", "/api/groups", "/api/matrix"} {
		if code, raw = designReq(t, app, padmin, "GET", p, nil); code != fiber.StatusOK {
			t.Errorf("project_admin GET %s = %d %s (want 200)", p, code, raw)
		}
	}

	// Outside the six whitelisted paths (/api/menus + the five list GETs above) the gate is unchanged: no feature:read → 403.
	if code, raw = designReq(t, app, padmin, "GET", "/api/features", nil); code != fiber.StatusForbidden {
		t.Errorf("project_admin GET /api/features = %d %s (want 403, read gate widened for the five material paths only)", code, raw)
	}
}
