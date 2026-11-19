// docgen_test.go: the template-management HTTP surface (2026-11-20 project-owner rework)
// — the engines GET/PUT endpoints (guard + whitelist), the template CRUD guard
// (project owner / function lead via the any-project overlay; plain members 403), the
// project-content owner-only guard, and the lead-designation endpoint.
package server

import (
	"strconv"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/model"
	"sentia/internal/store"
)

// tplRbacFixture: one project; lead = member with a development lead designation,
// plain = member without; both in the development group (no global lead groups exist).
func tplRbacFixture(t *testing.T, st *store.Store) (projID int64, leadTok, plainTok, maintTok string) {
	t.Helper()
	proj := &model.Project{Name: "tpl-rbac-proj"}
	if err := st.CreateProject(proj); err != nil {
		t.Fatal(err)
	}
	mk := func(name, role, leadGroup string) (string, int64) {
		u, err := st.CreateUser(name+"@test.local", name, "pass123", false, []string{"development"}, model.CredentialStateNormal)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.SetProjectMember(proj.ID, u.ID, role); err != nil {
			t.Fatal(err)
		}
		if leadGroup != "" {
			if err := st.SetProjectMemberLead(proj.ID, u.ID, leadGroup); err != nil {
				t.Fatal(err)
			}
		}
		tok, err := st.CreateSession(u.ID)
		if err != nil {
			t.Fatal(err)
		}
		return tok, u.ID
	}
	leadTok, _ = mk("lead-user", "member", "development")
	plainTok, _ = mk("plain-user", "member", "")
	maintTok, _ = mk("maint-user", "maintainer", "")
	return proj.ID, leadTok, plainTok, maintTok
}

func TestTemplateEnginesEndpoints(t *testing.T) {
	_, st, app, admin := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	_, lead, plain, _ := tplRbacFixture(t, st)

	// GET is auth-open (run forms read it too); a fresh instance defaults both to superpowers.
	code, body := designReq(t, app, plain, "GET", "/api/templates/engines", nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET engines = %d, want 200", code)
	}
	if !containsAll(body, `"spec":"superpowers"`, `"plan":"superpowers"`) {
		t.Fatalf("GET engines body: %s", body)
	}

	// PUT guards on template:write: plain member denied; function lead + admin pass.
	code, _ = designReq(t, app, plain, "PUT", "/api/templates/engines", map[string]any{"spec": "template"})
	if code != fiber.StatusForbidden {
		t.Fatalf("plain member PUT engines = %d, want 403 (template:write)", code)
	}
	for _, tok := range []string{lead, admin} {
		code, body = designReq(t, app, tok, "PUT", "/api/templates/engines", map[string]any{"spec": "template"})
		if code != fiber.StatusOK || !containsAll(body, `"spec":"template"`) {
			t.Fatalf("lead/admin PUT engines = %d %s, want 200 spec=template", code, body)
		}
	}

	// Whitelist: an unknown engine word is a 400, values unchanged.
	code, _ = designReq(t, app, admin, "PUT", "/api/templates/engines", map[string]any{"plan": "nonsense"})
	if code != fiber.StatusBadRequest {
		t.Fatalf("invalid engine value = %d, want 400", code)
	}
	if got := st.GenEngineSetting("plan"); got != "superpowers" {
		t.Fatalf("rejected value must not persist, plan=%s", got)
	}
}

func TestTemplateCRUDGuardProjectScoped(t *testing.T) {
	_, st, app, admin := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	_, lead, plain, _ := tplRbacFixture(t, st)

	payload := map[string]any{"name": "Spec Custom", "kind": "spec", "content": "# x", "rollout": 100}
	code, _ := designReq(t, app, plain, "POST", "/api/templates", payload)
	if code != fiber.StatusForbidden {
		t.Fatalf("plain member POST template = %d, want 403 (template:write)", code)
	}
	code, _ = designReq(t, app, lead, "POST", "/api/templates", payload)
	if code != fiber.StatusOK {
		t.Fatalf("function lead POST template = %d, want 200", code)
	}

	// PUT: metadata-only set-default through the same guard (id 1 = the seeded "Spec Default").
	code, _ = designReq(t, app, plain, "PUT", "/api/templates/1", map[string]any{"is_default": true})
	if code != fiber.StatusForbidden {
		t.Fatalf("plain member PUT template = %d, want 403", code)
	}
	code, _ = designReq(t, app, admin, "PUT", "/api/templates/1", map[string]any{"is_default": true})
	if code != fiber.StatusOK {
		t.Fatalf("admin PUT template = %d, want 200", code)
	}
}

// Project content/config writes: owner(+sysadmin) only — a maintainer (or a function
// lead) works entities but cannot change the project row; material:write keeps create/delete.
func TestProjectUpdateOwnerOnly(t *testing.T) {
	_, st, app, admin := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	projID, lead, plain, maint := tplRbacFixture(t, st)
	// An actual owner for the positive path.
	owner, err := st.CreateUser("owner@test.local", "owner", "pass123", false, []string{"product"}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetProjectMember(projID, owner.ID, "owner"); err != nil {
		t.Fatal(err)
	}
	ownerTok, err := st.CreateSession(owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	body := map[string]any{"name": "renamed", "description": "d"}
	for _, tc := range []struct {
		tok  string
		want int
		who  string
	}{
		{plain, fiber.StatusForbidden, "plain member"},
		{maint, fiber.StatusForbidden, "maintainer"},
		{lead, fiber.StatusForbidden, "function lead"},
		{ownerTok, fiber.StatusOK, "project owner"},
		{admin, fiber.StatusOK, "admin"},
	} {
		code, _ := designReq(t, app, tc.tok, "PUT", "/api/projects/"+itoa(projID), body)
		if code != tc.want {
			t.Fatalf("%s PUT project = %d, want %d", tc.who, code, tc.want)
		}
	}
}

// Lead designation endpoint: owner/sysadmin only, value whitelisted, non-member rejected.
func TestSetMemberLeadEndpoint(t *testing.T) {
	_, st, app, admin := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	projID, lead, _, maint := tplRbacFixture(t, st)
	target, err := st.CreateUser("target@test.local", "target", "pass123", false, []string{"testing"}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetProjectMember(projID, target.ID, "member"); err != nil {
		t.Fatal(err)
	}

	// Guard: maintainer and function lead cannot designate.
	for _, tok := range []string{maint, lead} {
		code, _ := designReq(t, app, tok, "PUT", "/api/projects/"+itoa(projID)+"/members/"+itoa(target.ID)+"/lead",
			map[string]any{"lead_group": "testing"})
		if code != fiber.StatusForbidden {
			t.Fatalf("non-owner lead designation = %d, want 403", code)
		}
	}
	// Owner path via admin: valid designation persists; invalid word 400; non-member 400.
	code, _ := designReq(t, app, admin, "PUT", "/api/projects/"+itoa(projID)+"/members/"+itoa(target.ID)+"/lead",
		map[string]any{"lead_group": "testing"})
	if code != fiber.StatusOK {
		t.Fatalf("admin lead designation = %d, want 200", code)
	}
	if !st.AllowedWithProject(target, "template:write", projID) {
		t.Fatal("designated lead must gain template:write in-project")
	}
	code, _ = designReq(t, app, admin, "PUT", "/api/projects/"+itoa(projID)+"/members/"+itoa(target.ID)+"/lead",
		map[string]any{"lead_group": "nonsense"})
	if code != fiber.StatusBadRequest {
		t.Fatalf("invalid lead word = %d, want 400", code)
	}
	ghost, _ := st.CreateUser("ghost@test.local", "ghost", "pass123", false, []string{"testing"}, model.CredentialStateNormal)
	code, _ = designReq(t, app, admin, "PUT", "/api/projects/"+itoa(projID)+"/members/"+itoa(ghost.ID)+"/lead",
		map[string]any{"lead_group": "product"})
	if code != fiber.StatusBadRequest {
		t.Fatalf("non-member designation = %d, want 400", code)
	}
}

func containsAll(s string, subs ...string) bool {
	for _, sub := range subs {
		if !strings.Contains(s, sub) {
			return false
		}
	}
	return true
}

func itoa(v int64) string { return strconv.FormatInt(v, 10) }
