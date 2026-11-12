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

	"sentia/internal/store"
)

// materialsUser creates a non-admin user of the given group and returns a session token.
func materialsUser(t *testing.T, st *store.Store, email, group string) string {
	t.Helper()
	u, err := st.CreateUser(email, email, "pass123", false, []string{group})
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
			t.Errorf("dev %s %s = %d %s（期望 403, spec D4）", tc.method, tc.path, code, raw)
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
		t.Error("403 拒绝应留 rbac.denied 审计（material:write）")
	}

	// project_admin: full project CRUD passes.
	code, raw := designReq(t, app, padmin, "POST", "/api/projects", map[string]any{"name": "PA Proj", "description": "d"})
	if code != fiber.StatusOK {
		t.Fatalf("project_admin POST /api/projects = %d %s（期望 200）", code, raw)
	}
	created := map[string]any{}
	if err := json.Unmarshal([]byte(raw), &created); err != nil {
		t.Fatal(err)
	}
	id := strconv.FormatInt(int64(created["id"].(float64)), 10)
	if code, raw = designReq(t, app, padmin, "PUT", "/api/projects/"+id, map[string]any{"name": "PA Proj 2"}); code != fiber.StatusOK {
		t.Fatalf("project_admin PUT /api/projects/%s = %d %s", id, code, raw)
	}
	if code, raw = designReq(t, app, padmin, "DELETE", "/api/projects/"+id, nil); code != fiber.StatusOK {
		t.Fatalf("project_admin DELETE /api/projects/%s = %d %s", id, code, raw)
	}
}
