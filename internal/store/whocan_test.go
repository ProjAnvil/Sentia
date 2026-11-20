// whocan_test.go: the who-can reverse query behind the approval guidance (agent-tools
// spec 2026-11-21) — overlay holders, the implicit owner lane, sysadmin/global lanes,
// and the members-only leak rule (strangers never appear even when they hold the
// action globally).
package store

import (
	"testing"

	"sentia/internal/model"
)

func whoCanFixture(t *testing.T) *Store {
	t.Helper()
	s := openRbacStore(t)
	for _, g := range []string{"product", "operations"} {
		s.db.Create(&model.Group{Name: g})
	}
	// Global matrix: product holds feature:write, operations does not.
	s.db.Create(&model.RoleMatrixEntry{Role: "product", Action: "feature:write", Allowed: true})
	s.db.Create(&model.RoleMatrixEntry{Role: "operations", Action: "feature:read", Allowed: true})
	// Project overlay: the member role "engineer" grants defect:write in-project.
	s.db.Create(&model.ProjectRoleMatrix{ProjectRole: "engineer", Action: "defect:write", Allowed: true})
	return s
}

func whoCanUser(t *testing.T, s *Store, name, group, projectRole string) *model.User {
	t.Helper()
	u, err := s.CreateUser(name+"@example.com", name, "pw", false, []string{group}, "")
	if err != nil {
		t.Fatal(err)
	}
	if projectRole != "" {
		s.db.Create(&model.ProjectMember{ProjectID: 1, UserID: u.ID, Role: projectRole})
	}
	return u
}

func TestWhoCanLanes(t *testing.T) {
	s := whoCanFixture(t)
	s.db.Create(&model.Project{ID: 1, Name: "P"})

	whoCanUser(t, s, "OwnerU", "operations", "owner")
	whoCanUser(t, s, "EngineerU", "operations", "engineer")   // overlay lane
	whoCanUser(t, s, "ProductU", "product", "member")          // global lane (member, no overlay grant)
	whoCanUser(t, s, "OpsMember", "operations", "member")     // holds nothing
	// A global holder who is NOT a project member must never leak.
	u, _ := s.CreateUser("stranger@example.com", "Stranger", "pw", false, []string{"product"}, "")
	_ = u

	holders := s.WhoCan("feature:write", 1, 10)
	names := map[string]string{}
	for _, h := range holders {
		names[h.Name] = h.Via
	}
	if len(names) != 2 {
		t.Fatalf("expected owner + global holder only, got %+v", holders)
	}
	if names["OwnerU"] != "owner" {
		t.Fatalf("owner lane mismatch: %+v", names)
	}
	if names["ProductU"] != "global" {
		t.Fatalf("global lane mismatch: %+v", names)
	}
	if _, ok := names["Stranger"]; ok {
		t.Fatal("non-member global holder must not leak")
	}
	if _, ok := names["OpsMember"]; ok {
		t.Fatal("member holding nothing must not appear")
	}

	defects := s.WhoCan("defect:write", 1, 10)
	byName := map[string]string{}
	for _, h := range defects {
		byName[h.Name] = h.Via
	}
	if byName["EngineerU"] != "project" {
		t.Fatalf("overlay lane mismatch: %+v", defects)
	}
	if byName["OwnerU"] != "owner" {
		t.Fatalf("the owner lane holds every action in-project: %+v", defects)
	}
}

func TestWhoCanSysAdminLane(t *testing.T) {
	s := whoCanFixture(t)
	s.db.Create(&model.Project{ID: 1, Name: "P"})
	admin, _ := s.CreateUser("root@example.com", "Root", "pw", true, []string{"operations"}, "")
	s.db.Create(&model.ProjectMember{ProjectID: 1, UserID: admin.ID, Role: "member"})

	holders := s.WhoCan("feature:write", 1, 10)
	if len(holders) != 1 || holders[0].Via != "sysadmin" {
		t.Fatalf("sysadmin lane mismatch: %+v", holders)
	}
}

func TestWhoCanLimit(t *testing.T) {
	s := whoCanFixture(t)
	s.db.Create(&model.Project{ID: 1, Name: "P"})
	for i := 0; i < 5; i++ {
		whoCanUser(t, s, string(rune('A'+i)), "operations", "owner")
	}
	if got := len(s.WhoCan("feature:write", 1, 3)); got != 3 {
		t.Fatalf("limit must cap holders at 3, got %d", got)
	}
}
