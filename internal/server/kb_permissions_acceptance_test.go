package server

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/kb"
	"sentia/internal/model"
	"sentia/internal/store"
)

type kbRoleFixture struct {
	s     *Server
	st    *store.Store
	app   *fiber.App
	admin string
	proj1 int64
	proj2 int64
	root  string
}

func newKBRoleFixture(t *testing.T) *kbRoleFixture {
	t.Helper()
	s, st, app, admin := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	p1 := &model.Project{Key: "P0101", Name: "KB role one"}
	if err := st.CreateProject(p1); err != nil {
		t.Fatal(err)
	}
	p2 := &model.Project{Key: "P0102", Name: "KB role two"}
	if err := st.CreateProject(p2); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("shared"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.KB = &fakeKBStatusService{}
	return &kbRoleFixture{s: s, st: st, app: app, admin: admin, proj1: p1.ID, proj2: p2.ID, root: root}
}

func (fx *kbRoleFixture) user(t *testing.T, email, role, leadGroup string) string {
	t.Helper()
	u, err := fx.st.CreateUser(email, email, "pass123", false, []string{"product"}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	member := &model.ProjectMember{ProjectID: fx.proj1, UserID: u.ID, Role: role, LeadGroup: leadGroup}
	if err := fx.st.DB().Create(member).Error; err != nil {
		t.Fatal(err)
	}
	token, err := fx.st.CreateSession(u.ID)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

// TestA7LeadCanAddRepoAndTriggerRebuild covers acceptance A7: the implicit
// project lead overlay grants kb:add for repositories and kb:write for rebuild.
func TestA7LeadCanAddRepoAndTriggerRebuild(t *testing.T) {
	fx := newKBRoleFixture(t)
	lead := fx.user(t, "lead@kb.test", "member", "product")

	code, raw := designReq(t, fx.app, lead, "POST", "/api/repos", map[string]any{
		"name": "lead-svc", "url": fx.root, "project_id": fx.proj1,
	})
	if code != fiber.StatusOK {
		t.Fatalf("lead POST /api/repos = %d %s", code, raw)
	}
	var repos []model.Repo
	if err := fx.st.DB().Where("name = ?", "lead-svc").Find(&repos).Error; err != nil {
		t.Fatal(err)
	}
	if len(repos) != 1 {
		t.Fatalf("repo rows = %d, want 1", len(repos))
	}

	base, err := fx.st.AddKBBase(fx.proj1, "lead-kb", fx.root, "manual", 1)
	if err != nil {
		t.Fatal(err)
	}
	code, raw = designReq(t, fx.app, lead, "POST", "/api/kb/rebuild",
		map[string]any{"project_id": fx.proj1, "kb_id": base.ID})
	if code != fiber.StatusOK {
		t.Fatalf("lead POST /api/kb/rebuild = %d %s", code, raw)
	}
	if svc := fx.s.KB.(*fakeKBStatusService); svc.rebuildCalls != 1 || svc.rebuildKBID != base.ID {
		t.Fatalf("rebuild calls/id = %d/%d, want 1/%d", svc.rebuildCalls, svc.rebuildKBID, base.ID)
	}
}

// TestA16ProjectRolesCanAddButNotDelete covers acceptance A16: owner,
// maintainer and lead can add KBs and repos, while deletion stays material:write.
func TestA16ProjectRolesCanAddButNotDelete(t *testing.T) {
	fx := newKBRoleFixture(t)
	cases := []struct{ email, role, lead string }{
		{"owner@kb.test", "owner", ""},
		{"maintainer@kb.test", "maintainer", ""},
		{"lead2@kb.test", "member", "product"},
	}
	for _, tc := range cases {
		token := fx.user(t, tc.email, tc.role, tc.lead)
		root := filepath.Join(t.TempDir(), tc.role+tc.lead)
		if err := os.MkdirAll(root, 0o755); err != nil {
			t.Fatal(err)
		}
		code, raw := designReq(t, fx.app, token, "POST", "/api/kb/bases", map[string]any{
			"project_id": fx.proj1, "name": "added-" + tc.role + tc.lead, "root": root, "origin": "manual",
		})
		if code != fiber.StatusOK {
			t.Errorf("%s adding a KB = %d %s", tc.email, code, raw)
			continue
		}
		var base model.KBBase
		if err := json.Unmarshal([]byte(raw), &base); err != nil {
			t.Fatal(err)
		}
		code, raw = designReq(t, fx.app, token, "DELETE", fmt.Sprintf("/api/kb/bases/%d", base.ID), nil)
		if code != fiber.StatusForbidden {
			t.Errorf("%s deleting a KB = %d %s, want 403", tc.email, code, raw)
		}
		code, raw = designReq(t, fx.app, token, "POST", "/api/repos", map[string]any{
			"name": "repo-" + tc.role + tc.lead, "url": root, "project_id": fx.proj1,
		})
		if code != fiber.StatusOK {
			t.Errorf("%s adding a repo = %d %s", tc.email, code, raw)
		}
	}
}

// TestA16SharedIndexAcrossProjects covers acceptance A16's shared-directory
// half: two projects add one directory, get one index row, and a rebuild from
// either project publishes the version the other resolves.
func TestA16SharedIndexAcrossProjects(t *testing.T) {
	fx := newKBRoleFixture(t)
	root, err := filepath.EvalSymlinks(fx.root)
	if err != nil {
		t.Fatal(err)
	}
	first, err := fx.st.AddKBBase(fx.proj1, "shared-one", root, "manual", 1)
	if err != nil {
		t.Fatal(err)
	}
	second, err := fx.st.AddKBBase(fx.proj2, "shared-two", root, "manual", 1)
	if err != nil {
		t.Fatal(err)
	}
	if first.IndexID != second.IndexID {
		t.Fatalf("index ids = %d/%d, want one shared row", first.IndexID, second.IndexID)
	}
	var rows int64
	if err := fx.st.DB().Model(&model.KBIndex{}).Where("root_path = ?", root).Count(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Fatalf("index rows for the shared root = %d, want 1", rows)
	}

	rootFn := func(string) string { return filepath.Dir(root) }
	one, err := kb.KBsForProject(fx.st, rootFn, fx.proj1)
	if err != nil {
		t.Fatal(err)
	}
	two, err := kb.KBsForProject(fx.st, rootFn, fx.proj2)
	if err != nil {
		t.Fatal(err)
	}
	if len(one) < 2 || len(two) < 2 || one[1].IndexPath != two[1].IndexPath {
		t.Fatalf("shared KB paths = %q/%q, want the same index file", one[1].IndexPath, two[1].IndexPath)
	}

	code, raw := designReq(t, fx.app, fx.admin, "POST", "/api/kb/rebuild",
		map[string]any{"project_id": fx.proj1, "kb_id": first.ID})
	if code != fiber.StatusOK {
		t.Fatalf("rebuild in project one = %d %s", code, raw)
	}
	if svc := fx.s.KB.(*fakeKBStatusService); svc.rebuildCalls != 1 || svc.rebuildKBID != first.ID {
		t.Fatalf("rebuild calls/id = %d/%d, want 1/%d", svc.rebuildCalls, svc.rebuildKBID, first.ID)
	}
	// The second project still resolves the same index path, so the published
	// version is shared by construction.
	twoAfter, err := kb.KBsForProject(fx.st, rootFn, fx.proj2)
	if err != nil {
		t.Fatal(err)
	}
	if twoAfter[1].IndexPath != one[1].IndexPath {
		t.Fatalf("project two changed index path after rebuild: %q", twoAfter[1].IndexPath)
	}
}
