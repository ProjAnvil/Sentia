// kanban_test.go: HTTP tests for GET /api/kanban (spec 2026-11-19-kanban-group-board §3/§5)
// — group-based view visibility (pm=product, dev=development|architect, qa=testing|development),
// default-view derivation, invalid/forbidden view exits, and the {columns, cards} payload
// contract riding the uniform envelope (designReq unwraps it).
package server

import (
	"encoding/json"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/model"
)

// kanbanUser creates a non-admin user in the given groups and returns a Bearer token.
// feature:read is granted to every seeded group so the read-side RBAC gate passes
// (view visibility inside the handler is group-based, not matrix-based).
func kanbanUser(t *testing.T, s *Server, name string, groups ...string) string {
	t.Helper()
	u, err := s.St.CreateUser(name+"@test.local", name, "pass123", false, nil, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range groups {
		if err := s.St.SetUserGroup(u.ID, g, true); err != nil {
			t.Fatal(err)
		}
		if err := s.St.SetMatrix(g, "feature:read", true); err != nil {
			t.Fatal(err)
		}
	}
	token, err := s.St.CreateSession(u.ID)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

type kanbanPayload struct {
	View    string   `json:"view"`
	Columns []string `json:"columns"`
	Cards   []struct {
		Key      string `json:"key"`
		ColumnID string `json:"column_id"`
	} `json:"cards"`
	Views     []string `json:"views"`
	Truncated bool     `json:"truncated"`
}

// kanbanGetOK asserts a 200 and decodes the unwrapped payload.
func kanbanGetOK(t *testing.T, app *fiber.App, token, query string) kanbanPayload {
	t.Helper()
	code, raw := designReq(t, app, token, "GET", "/api/kanban"+query, nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET /api/kanban%s = %d %s", query, code, raw)
	}
	p := kanbanPayload{}
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestKanbanViewVisibilityByGroup(t *testing.T) {
	s, _, _, adminToken := designTestApp(t)
	app := s.Handler()

	// Admin: all three views, default view falls back to the first allowed (pm).
	p := kanbanGetOK(t, app, adminToken, "")
	if len(p.Views) != 3 || p.Views[0] != "pm" || p.Views[1] != "dev" || p.Views[2] != "qa" {
		t.Fatalf("admin views = %+v, want [pm dev qa]", p.Views)
	}
	if p.View != "pm" {
		t.Fatalf("default view = %q, want pm (first allowed)", p.View)
	}

	// Product-only user: pm allowed, dev denied (403 PERM_DENIED).
	pmTok := kanbanUser(t, s, "pmuser", "product")
	p = kanbanGetOK(t, app, pmTok, "?view=pm")
	if p.View != "pm" || len(p.Views) != 1 {
		t.Fatalf("product views = %+v", p.Views)
	}
	if code, _ := designReq(t, app, pmTok, "GET", "/api/kanban?view=dev", nil); code != 403 {
		t.Fatalf("product on dev view = %d, want 403", code)
	}

	// Testing-only user: qa allowed, pm denied.
	qaTok := kanbanUser(t, s, "qauser", "testing")
	kanbanGetOK(t, app, qaTok, "?view=qa")
	if code, _ := designReq(t, app, qaTok, "GET", "/api/kanban?view=pm", nil); code != 403 {
		t.Fatalf("testing pm view = %d, want 403", code)
	}

	// Development user sees dev + qa (defect lifecycle participant, spec §5.1).
	devTok := kanbanUser(t, s, "devuser", "development")
	p = kanbanGetOK(t, app, devTok, "?view=qa")
	if len(p.Views) != 2 || p.Views[0] != "dev" || p.Views[1] != "qa" {
		t.Fatalf("development views = %+v, want [dev qa]", p.Views)
	}

	// Invalid view id: coded validation error (400), not 403.
	if code, _ := designReq(t, app, adminToken, "GET", "/api/kanban?view=bogus", nil); code != 400 {
		t.Fatalf("bogus view = %d, want 400", code)
	}
}

func TestKanbanColumnsContract(t *testing.T) {
	s, _, _, token := designTestApp(t)
	app := s.Handler()

	p := kanbanGetOK(t, app, token, "?view=pm")
	if len(p.Columns) != 11 || p.Columns[0] != "no_run" || p.Columns[9] != "done" || p.Columns[10] != "blocked" {
		t.Fatalf("pm columns = %+v", p.Columns)
	}
	p = kanbanGetOK(t, app, token, "?view=dev")
	if len(p.Columns) != 7 || p.Columns[0] != "no_spec" || p.Columns[6] != "failed" {
		t.Fatalf("dev columns = %+v", p.Columns)
	}
	p = kanbanGetOK(t, app, token, "?view=qa")
	if len(p.Columns) != 6 || p.Columns[4] != "rejected" || p.Columns[5] != "wont_fix" {
		t.Fatalf("qa columns = %+v", p.Columns)
	}
}
