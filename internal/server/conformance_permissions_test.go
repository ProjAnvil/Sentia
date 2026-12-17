package server

import (
	"fmt"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/model"
)

// TestProjectPermissionBoundary: one company, many employees, many projects.
// A member of P1 must not read or mutate P2's resources by guessing ids.
func TestProjectPermissionBoundary(t *testing.T) {
	_, st, app, admin := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	p1 := &model.Project{Name: "perm-p1"}
	p2 := &model.Project{Name: "perm-p2"}
	for _, p := range []*model.Project{p1, p2} {
		if err := st.CreateProject(p); err != nil {
			t.Fatal(err)
		}
	}
	f2 := &model.Feature{ProjectID: p2.ID, Title: "perm-feature-p2", Description: "d"}
	if err := st.CreateFeature(f2); err != nil {
		t.Fatal(err)
	}
	repo1 := &model.Repo{ProjectID: p1.ID, Name: "perm-repo-p1", URL: "/tmp/perm-repo-p1"}
	if err := st.DB().Create(repo1).Error; err != nil {
		t.Fatal(err)
	}
	member, err := st.CreateUser("perm-member@test.local", "perm-member", "pass123", false,
		[]string{"product"}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetProjectMember(p1.ID, member.ID, "member"); err != nil {
		t.Fatal(err)
	}
	tok := workflowSession(t, st, member.ID)

	code, raw := designReq(t, app, tok, "GET", "/api/projects", nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET /api/projects = %d %s", code, raw)
	}
	rows := []map[string]any{}
	if err := jsonUnmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0]["id"] != float64(p1.ID) {
		t.Fatalf("project directory leaked: %v", rows)
	}

	for _, path := range []string{
		fmt.Sprintf("/api/projects/%d/members", p2.ID),
		fmt.Sprintf("/api/features/%d", f2.ID),
	} {
		if code, raw := designReq(t, app, tok, "GET", path, nil); code != fiber.StatusForbidden {
			t.Fatalf("GET %s = %d %s, want 403", path, code, raw)
		}
	}
	// Re-parenting a P1 repo into P2 needs membership in P2.
	if code, raw := designReq(t, app, tok, "PUT", fmt.Sprintf("/api/repos/%d", repo1.ID),
		map[string]any{"project_id": p2.ID, "name": "moved"}); code != fiber.StatusForbidden {
		t.Fatalf("cross-project repo move = %d %s, want 403", code, raw)
	}
	// Admin keeps the org-wide view.
	code, raw = designReq(t, app, admin, "GET", "/api/projects", nil)
	if code != fiber.StatusOK {
		t.Fatalf("admin GET /api/projects = %d %s", code, raw)
	}
	all := []map[string]any{}
	if err := jsonUnmarshal(raw, &all); err != nil {
		t.Fatal(err)
	}
	if len(all) < 2 {
		t.Fatalf("admin project directory = %d rows, want at least 2", len(all))
	}
}
