// menuvis_test.go: HTTP-surface tests for the menu-visibility overlay endpoints (sidebar IA spec §12):
// matrix:write guard (403 + rbac.denied audit), guard-rail rejections (role=admin, unknown menu key), the
// PUT/DELETE/reset round trip, and the menuvis.* audit trail.
package server

import (
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/model"
	"sentia/internal/store"
)

func TestMenuVisibilityGuards(t *testing.T) {
	_, st, app, admin := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	dev := materialsUser(t, st, "dev-menuvis@test.local", "development")

	// Non-matrix:write role: 403 on every write surface (the structural guard runs before body parsing).
	for _, tc := range []struct{ method, path string }{
		{"PUT", "/api/menu-visibility"},
		{"DELETE", "/api/menu-visibility/development/features"},
		{"POST", "/api/menu-visibility/reset"},
	} {
		code, _ := designReq(t, app, dev, tc.method, tc.path, map[string]any{"role": "development", "menu_key": "features", "hidden": true})
		if code != fiber.StatusForbidden {
			t.Errorf("dev %s %s = %d (want 403, matrix:write)", tc.method, tc.path, code)
		}
	}

	// Guard rail: admin role is exempt from hiding (dead data + anti-lockout) -> 400, nothing written.
	code, _ := designReq(t, app, admin, "PUT", "/api/menu-visibility",
		map[string]any{"role": "admin", "menu_key": "org", "hidden": true})
	if code != fiber.StatusBadRequest {
		t.Errorf("role=admin should be 400, got %d", code)
	}
	// Guard rail (S11 review main): unknown role; not a builtin group, no groups_ row, no matrix rows -> 400, nothing written.
	for _, r := range []string{"no-such-role", ""} {
		code, _ = designReq(t, app, admin, "PUT", "/api/menu-visibility",
			map[string]any{"role": r, "menu_key": "features", "hidden": true})
		if code != fiber.StatusBadRequest {
			t.Errorf("unknown role %q should be 400, got %d", r, code)
		}
	}
	// RoleExists accepts every universe member: builtin group, groups_ custom group, matrix-only role ('admin').
	// Final-review fix: actually seed a groups_ row (name outside builtin+matrix, so only the groups_ branch can match).
	if err := st.DB().Create(&model.Group{Name: "menuvis-custom", Display: "Menuvis Custom"}).Error; err != nil {
		t.Fatal(err)
	}
	if !st.RoleExists("development") || !st.RoleExists("admin") || !st.RoleExists("menuvis-custom") {
		t.Error("RoleExists should recognize builtin/groups_/matrix roles")
	}
	// Guard rail: unknown menu key -> 404, nothing written.
	code, _ = designReq(t, app, admin, "PUT", "/api/menu-visibility",
		map[string]any{"role": "development", "menu_key": "no-such-menu", "hidden": true})
	if code != fiber.StatusNotFound {
		t.Errorf("unknown menu_key should be 404, got %d", code)
	}
	if rows, _ := st.ListMenuVisibility(); len(rows) != 0 {
		t.Fatalf("a rejected request must not be persisted: %v", rows)
	}
}

func TestMenuVisibilityRoundTrip(t *testing.T) {
	_, st, app, admin := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	devU, err := st.CreateUser("dev-roundtrip@test.local", "dev", "pass123", false, []string{"development"}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}

	// GET snapshot: empty overlay baseline with the documented shape.
	code, raw := designReq(t, app, admin, "GET", "/api/menu-visibility", nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET = %d %s", code, raw)
	}
	snap, err := st.MenuVisibilityMatrix()
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Menus) == 0 || len(snap.Roles) == 0 || len(snap.Overrides) != 0 || len(snap.Derived) == 0 {
		t.Fatalf("snapshot structure incomplete: %+v", snap)
	}

	// PUT hide → the dev user's VisibleMenus loses exactly that item.
	if code, raw := designReq(t, app, admin, "PUT", "/api/menu-visibility",
		map[string]any{"role": "development", "menu_key": "features", "hidden": true}); code != fiber.StatusOK {
		t.Fatalf("PUT = %d %s", code, raw)
	}
	devMenus, err := st.VisibleMenus(devU)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range devMenus {
		if m.Key == "features" {
			t.Fatal("after PUT, dev should no longer see features")
		}
	}
	if !st.IsMenuHidden("development", "features") {
		t.Fatal("overlay rows should be persisted")
	}

	// DELETE (path params, the PUT /matrix per-cell style counterpart) → derived state restored.
	if code, raw := designReq(t, app, admin, "DELETE", "/api/menu-visibility/development/features", nil); code != fiber.StatusOK {
		t.Fatalf("DELETE = %d %s", code, raw)
	}
	if st.IsMenuHidden("development", "features") {
		t.Fatal("DELETE should restore the default")
	}

	// PUT two rows → reset wipes all.
	for _, row := range []map[string]any{
		{"role": "development", "menu_key": "features", "hidden": true},
		{"role": "testing", "menu_key": "sprints", "hidden": true},
	} {
		if code, raw := designReq(t, app, admin, "PUT", "/api/menu-visibility", row); code != fiber.StatusOK {
			t.Fatalf("PUT %+v = %d %s", row, code, raw)
		}
	}
	if code, raw := designReq(t, app, admin, "POST", "/api/menu-visibility/reset", nil); code != fiber.StatusOK {
		t.Fatalf("reset = %d %s", code, raw)
	}
	if rows, _ := st.ListMenuVisibility(); len(rows) != 0 {
		t.Fatalf("after reset there should be no overlay rows: %v", rows)
	}

	// Audit trail: menuvis.update per write + one menuvis.reset.
	logs, err := st.ListAudit(store.AuditFilter{EntityType: "menu_visibility"})
	if err != nil {
		t.Fatal(err)
	}
	updates, resets := 0, 0
	for _, l := range logs {
		switch l.Action {
		case "menuvis.update":
			updates++
		case "menuvis.reset":
			resets++
		}
	}
	if updates < 3 || resets != 1 {
		t.Fatalf("audit missing: updates=%d resets=%d logs=%+v", updates, resets, logs)
	}
}

// TestMenuVisibilitySnapshotFullCrossProduct: the derived cells cover the full roles×menus cross
// product — the Org.vue tab classifies every cell from this payload alone.
func TestMenuVisibilitySnapshotFullCrossProduct(t *testing.T) {
	_, st, app, admin := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	code, _ := designReq(t, app, admin, "GET", "/api/menu-visibility", nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET = %d", code)
	}
	snap, err := st.MenuVisibilityMatrix()
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Derived) != len(snap.Roles)*len(snap.Menus) {
		t.Fatalf("derived should be the roles x menus full product: %d x %d != %d", len(snap.Roles), len(snap.Menus), len(snap.Derived))
	}
}

// TestSetMatrixFlipHTTP: PUT /matrix deny-flip regression (task-7 fix round). The store layer's
// SetMatrix used to skip allowed=false (gorm Assign zero-value hole), so the admin UI's
// permission narrowing silently never landed. End to end the flip must persist as a single row
// reflected by ListMatrix, and matrix:write still gates the endpoint.
func TestSetMatrixFlipHTTP(t *testing.T) {
	_, st, app, admin := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	dev := materialsUser(t, st, "dev-matrix@test.local", "development")

	// Gate: development holds no matrix:write.
	code, _ := designReq(t, app, dev, "PUT", "/api/matrix",
		map[string]any{"role": "testing", "action": "feature:write", "allowed": false})
	if code != fiber.StatusForbidden {
		t.Fatalf("dev PUT /matrix = %d, want 403 (matrix:write)", code)
	}

	// Seeded cell testing x feature:write = true: deny it end to end, then re-allow.
	cell := func(t *testing.T) (int, bool) {
		t.Helper()
		rows, err := st.ListMatrix()
		if err != nil {
			t.Fatal(err)
		}
		n, allowed := 0, false
		for _, r := range rows {
			if r.Role == "testing" && r.Action == "feature:write" {
				n++
				allowed = r.Allowed
			}
		}
		return n, allowed
	}
	for _, step := range []struct {
		allowed bool
		want    bool
	}{{false, false}, {true, true}, {false, false}} {
		body := map[string]any{"role": "testing", "action": "feature:write", "allowed": step.allowed}
		if code, raw := designReq(t, app, admin, "PUT", "/api/matrix", body); code != fiber.StatusOK {
			t.Fatalf("PUT allowed=%v = %d %s", step.allowed, code, raw)
		}
		n, allowed := cell(t)
		if n != 1 || allowed != step.want {
			t.Fatalf("after allowed=%v: rows=%d allowed=%v, want 1 row allowed=%v", step.allowed, n, allowed, step.want)
		}
	}
}
