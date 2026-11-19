// template_rbac_test.go: the project-scoped template-management RBAC (2026-11-20
// project-owner ruling rework) — no lead groups exist; function leadership is a
// per-project membership designation (LeadGroup) granting the implicit "lead" overlay
// role (template:write), project ownership grants it ex officio, and the stale *_lead
// group rows from the unreleased first cut converge away on seed.
package store

import (
	"testing"

	"sentia/internal/model"
)

func openSeededStore(t *testing.T) *Store {
	t.Helper()
	st, err := OpenPlain(t.TempDir()+"/tpl-rbac.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	return st
}

func tplRbacUser(t *testing.T, st *Store, name, group string) *model.User {
	t.Helper()
	u, err := st.CreateUser(name+"@test.local", name, "pass123", false, []string{group}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// The four unreleased *_lead global groups must be gone: BuiltinGroups has none, and the
// seed cleanup deletes any rows left in a database seeded by the first cut.
func TestLeadGroupsRemoved(t *testing.T) {
	st := openSeededStore(t)
	for _, g := range model.BuiltinGroups {
		if g == "product_lead" || g == "development_lead" || g == "testing_lead" || g == "operations_lead" {
			t.Fatalf("BuiltinGroups must not carry lead groups, found %s", g)
		}
	}
	var n int64
	st.DB().Model(&model.Group{}).Where("name LIKE '%\\_lead' ESCAPE '\\'").Count(&n)
	if n != 0 {
		t.Fatalf("leftover lead groups in groups_: %d", n)
	}
	st.DB().Model(&model.RoleMatrixEntry{}).Where("role LIKE '%\\_lead' ESCAPE '\\'").Count(&n)
	if n != 0 {
		t.Fatalf("leftover lead rows in role_matrix: %d", n)
	}
}

// Global matrix: admin-only template:write; functional groups denied.
func TestTemplateWriteGlobalMatrix(t *testing.T) {
	st := openSeededStore(t)
	for _, role := range []string{"admin"} {
		var row model.RoleMatrixEntry
		if err := st.DB().Where("role = ? AND action = ?", role, "template:write").First(&row).Error; err != nil || !row.Allowed {
			t.Fatalf("%s must hold template:write globally, got %+v (%v)", role, row, err)
		}
	}
	for _, role := range []string{"product", "development", "testing", "operations", "architect", "project_admin"} {
		var row model.RoleMatrixEntry
		if err := st.DB().Where("role = ? AND action = ?", role, "template:write").First(&row).Error; err != nil || row.Allowed {
			t.Fatalf("%s must be denied template:write globally, got %+v (%v)", role, row, err)
		}
	}
}

// Overlay: owner and the implicit "lead" role carry template:write project-scoped.
func TestTemplateWriteProjectOverlay(t *testing.T) {
	st := openSeededStore(t)
	proj := &model.Project{Name: "p1"}
	if err := st.CreateProject(proj); err != nil {
		t.Fatal(err)
	}
	owner := tplRbacUser(t, st, "owner-u", "product")
	lead := tplRbacUser(t, st, "lead-u", "development")
	plain := tplRbacUser(t, st, "plain-u", "development")
	outside := tplRbacUser(t, st, "outside-u", "development")
	for _, u := range []*model.User{owner, lead, plain} {
		if err := st.SetProjectMember(proj.ID, u.ID, "member"); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.SetProjectMember(proj.ID, owner.ID, "owner"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetProjectMemberLead(proj.ID, lead.ID, "development"); err != nil {
		t.Fatal(err)
	}

	if !st.AllowedWithProject(owner, "template:write", proj.ID) {
		t.Fatal("project owner must pass template:write in-project")
	}
	if !st.AllowedWithProject(lead, "template:write", proj.ID) {
		t.Fatal("designated function lead must pass template:write in-project")
	}
	if st.AllowedWithProject(plain, "template:write", proj.ID) {
		t.Fatal("plain member must NOT pass template:write")
	}
	if st.AllowedWithProject(outside, "template:write", proj.ID) {
		t.Fatal("non-member must not pass")
	}
	// Project-agnostic probe (the template CRUD guard): owner/lead pass, plain member not.
	if !st.AllowedAnyProject(owner, "template:write") || !st.AllowedAnyProject(lead, "template:write") {
		t.Fatal("owner/lead must pass AllowedAnyProject(template:write)")
	}
	if st.AllowedAnyProject(plain, "template:write") {
		t.Fatal("plain member must not pass AllowedAnyProject(template:write)")
	}
}

// IsProjectOwner + SetProjectMemberLead value domain.
func TestProjectOwnerAndLeadSetter(t *testing.T) {
	st := openSeededStore(t)
	proj := &model.Project{Name: "p2"}
	if err := st.CreateProject(proj); err != nil {
		t.Fatal(err)
	}
	u := tplRbacUser(t, st, "own2", "product")
	if st.IsProjectOwner(u.ID, proj.ID) {
		t.Fatal("non-member cannot be owner")
	}
	if err := st.SetProjectMember(proj.ID, u.ID, "owner"); err != nil {
		t.Fatal(err)
	}
	if !st.IsProjectOwner(u.ID, proj.ID) {
		t.Fatal("member row role=owner must read as owner")
	}
	if err := st.SetProjectMemberLead(proj.ID, u.ID, "nonsense"); err == nil {
		t.Fatal("invalid lead designation must be rejected")
	}
	if err := st.SetProjectMemberLead(proj.ID, u.ID, "testing"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetProjectMemberLead(proj.ID, u.ID, ""); err != nil {
		t.Fatalf("clearing a lead designation must work: %v", err)
	}
	missing := tplRbacUser(t, st, "ghost", "testing")
	if err := st.SetProjectMemberLead(proj.ID, missing.ID, "product"); err == nil {
		t.Fatal("designating a non-member must fail")
	}
}

// EffectiveActions: /auth/me's granted_actions must surface project-derived rights
// (owner/lead) that the global matrix alone never carries.
func TestEffectiveActionsSurfacesProjectRights(t *testing.T) {
	st := openSeededStore(t)
	proj := &model.Project{Name: "p3"}
	if err := st.CreateProject(proj); err != nil {
		t.Fatal(err)
	}
	lead := tplRbacUser(t, st, "lead3", "development")
	if err := st.SetProjectMember(proj.ID, lead.ID, "member"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetProjectMemberLead(proj.ID, lead.ID, "development"); err != nil {
		t.Fatal(err)
	}
	has := func(list []string, want string) bool {
		for _, a := range list {
			if a == want {
				return true
			}
		}
		return false
	}
	if !has(st.EffectiveActions(lead), "template:write") {
		t.Fatalf("lead's granted_actions must carry template:write: %v", st.EffectiveActions(lead))
	}
	plain := tplRbacUser(t, st, "plain3", "development")
	if has(st.EffectiveActions(plain), "template:write") {
		t.Fatal("plain member must not carry template:write")
	}
}

func TestRequirementTemplateSeeded(t *testing.T) {
	st := openSeededStore(t)
	name, content, ver, err := st.DefaultTemplate("requirement")
	if err != nil || ver < 1 {
		t.Fatalf("requirement default template must resolve, got %q v%d (%v)", name, ver, err)
	}
	if content == "" {
		t.Fatal("requirement default template content must not be empty")
	}
}
