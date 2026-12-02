package server

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/ProjAnvil/kbcli/engine"
	"github.com/gofiber/fiber/v2"

	"sentia/internal/kb"
	"sentia/internal/model"
	"sentia/internal/store"
)

// kbBaseServiceStub keeps the rebuild route enqueueable in base-endpoint
// tests without loading the engine.
type kbBaseServiceStub struct {
	rebuilds []int64
}

func (*kbBaseServiceStub) Statuses(context.Context, int64, bool) ([]engine.KBStatus, error) {
	return nil, nil
}

func (*kbBaseServiceStub) SyncNow(context.Context, int64) (kb.SyncResult, error) {
	return kb.SyncResult{}, nil
}

func (s *kbBaseServiceStub) Rebuild(_ context.Context, _, kbID, _ int64) error {
	s.rebuilds = append(s.rebuilds, kbID)
	return nil
}

// kbBaseTestUser creates a group user and, when role is non-empty, adds them
// to the project with that project role.
func kbBaseTestUser(t *testing.T, st *store.Store, projectID int64, email, group, role string) string {
	t.Helper()
	token := materialsUser(t, st, email, group)
	if role != "" {
		u, err := st.GetUserByEmail(email)
		if err != nil {
			t.Fatalf("GetUserByEmail(%s): %v", email, err)
		}
		if err := st.SetProjectMember(projectID, u.ID, role); err != nil {
			t.Fatalf("SetProjectMember(%s, %s): %v", role, email, err)
		}
	}
	return token
}

func kbBaseAddPayload(projectID int64, name, root string) map[string]any {
	return map[string]any{
		"project_id": projectID,
		"name":       name,
		"root":       root,
		"origin":     "manual",
	}
}

func kbBaseAuditActions(t *testing.T, st *store.Store) map[string]bool {
	t.Helper()
	logs, err := st.ListAudit(store.AuditFilter{EntityType: "kb"})
	if err != nil {
		t.Fatalf("ListAudit: %v", err)
	}
	out := map[string]bool{}
	for _, entry := range logs {
		out[entry.Action] = true
	}
	return out
}

func TestKBBaseEndpointsPermissions(t *testing.T) {
	s, st, app, admin := designTestApp(t)
	s.KB = &kbBaseServiceStub{}
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	project := &model.Project{Name: "kb-base-roles"}
	if err := st.CreateProject(project); err != nil {
		t.Fatal(err)
	}

	padmin := kbBaseTestUser(t, st, project.ID, "kbadmin@test.local", "project_admin", "")
	owner := kbBaseTestUser(t, st, project.ID, "kbowner@test.local", "development", "owner")
	maintainer := kbBaseTestUser(t, st, project.ID, "kbmaintainer@test.local", "development", "maintainer")
	lead := kbBaseTestUser(t, st, project.ID, "kblead@test.local", "development", "lead")
	dev := kbBaseTestUser(t, st, project.ID, "kbdev@test.local", "development", "")

	canAdd := []struct {
		name  string
		token string
	}{
		{"admin", admin}, {"project_admin", padmin}, {"owner", owner},
		{"maintainer", maintainer}, {"lead", lead},
	}
	for _, tc := range canAdd {
		code, raw := designReq(t, app, tc.token, "POST", "/api/kb/bases",
			kbBaseAddPayload(project.ID, "base-"+tc.name, t.TempDir()))
		if code != fiber.StatusOK {
			t.Fatalf("%s POST /api/kb/bases = %d %s", tc.name, code, raw)
		}
		var base model.KBBase
		if err := json.Unmarshal([]byte(raw), &base); err != nil {
			t.Fatalf("decode base: %v (%s)", err, raw)
		}
		if base.ID <= 0 || base.IndexID <= 0 || base.ProjectID != project.ID {
			t.Fatalf("%s created base = %+v", tc.name, base)
		}
	}
	if code, raw := designReq(t, app, dev, "POST", "/api/kb/bases",
		kbBaseAddPayload(project.ID, "base-dev", t.TempDir())); code != fiber.StatusForbidden {
		t.Fatalf("development POST /api/kb/bases = %d %s, want 403", code, raw)
	}

	bases, err := st.ListProjectKBBases(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(bases) != len(canAdd) {
		t.Fatalf("bases = %d, want %d", len(bases), len(canAdd))
	}

	// Removal is material:write only: the project roles that may add may not
	// remove (spec §10).
	canRemove := []struct{ name, token string }{{"admin", admin}, {"project_admin", padmin}}
	cannotRemove := []struct{ name, token string }{
		{"owner", owner}, {"maintainer", maintainer}, {"lead", lead},
	}
	removeID := func(name string) int64 {
		for _, base := range bases {
			if base.Name == "base-"+name {
				return base.ID
			}
		}
		t.Fatalf("base %s missing", name)
		return 0
	}
	for _, tc := range canRemove {
		code, raw := designReq(t, app, tc.token, "DELETE",
			fmt.Sprintf("/api/kb/bases/%d", removeID(tc.name)), nil)
		if code != fiber.StatusOK {
			t.Fatalf("%s DELETE base = %d %s", tc.name, code, raw)
		}
	}
	for _, tc := range cannotRemove {
		code, raw := designReq(t, app, tc.token, "DELETE",
			fmt.Sprintf("/api/kb/bases/%d", removeID(tc.name)), nil)
		if code != fiber.StatusForbidden {
			t.Fatalf("%s DELETE base = %d %s, want 403", tc.name, code, raw)
		}
	}

	// Rebuild is kb:write + project overlay; kb_id is mandatory. The global
	// project_admin group has material:write but not kb:write (spec §10).
	canRebuild := []struct{ name, token string }{
		{"admin", admin}, {"owner", owner}, {"maintainer", maintainer}, {"lead", lead},
	}
	for _, tc := range canRebuild {
		code, raw := designReq(t, app, tc.token, "POST", "/api/kb/rebuild",
			map[string]any{"project_id": project.ID, "kb_id": removeID("lead")})
		if code != fiber.StatusOK {
			t.Fatalf("%s POST rebuild = %d %s", tc.name, code, raw)
		}
	}
	for _, tc := range []struct{ name, token string }{{"project_admin", padmin}, {"development", dev}} {
		code, raw := designReq(t, app, tc.token, "POST", "/api/kb/rebuild",
			map[string]any{"project_id": project.ID, "kb_id": removeID("lead")})
		if code != fiber.StatusForbidden {
			t.Fatalf("%s POST rebuild = %d %s, want 403", tc.name, code, raw)
		}
	}

	actions := kbBaseAuditActions(t, st)
	for _, action := range []string{"kb.base.add", "kb.base.remove", "kb.rebuild"} {
		if !actions[action] {
			t.Errorf("audit action %s missing, got %v", action, actions)
		}
	}
	logs, err := st.ListAudit(store.AuditFilter{EntityType: "action"})
	if err != nil {
		t.Fatal(err)
	}
	denied := false
	for _, entry := range logs {
		if entry.Action == "rbac.denied" && strings.Contains(entry.Detail, "material:write") {
			denied = true
		}
	}
	if !denied {
		t.Error("expected rbac.denied audit to name material:write")
	}
}

// TestKBRebuildRejectsInvalidProjectBeforeEnqueue pins the ownership gate on
// the manual rebuild path: a missing/negative project id is a client error,
// and another project's kb_id never reaches the writer queue.
func TestKBRebuildRejectsInvalidProjectBeforeEnqueue(t *testing.T) {
	s, st, app, admin := designTestApp(t)
	stub := &kbBaseServiceStub{}
	s.KB = stub
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	project := &model.Project{Name: "kb-rebuild-scope"}
	if err := st.CreateProject(project); err != nil {
		t.Fatal(err)
	}
	other := &model.Project{Name: "kb-rebuild-scope-other"}
	if err := st.CreateProject(other); err != nil {
		t.Fatal(err)
	}
	base, err := st.AddKBBase(project.ID, "owned", t.TempDir(), "manual", 1)
	if err != nil {
		t.Fatal(err)
	}

	for _, projectID := range []int64{0, -1} {
		code, raw := designReq(t, app, admin, "POST", "/api/kb/rebuild",
			map[string]any{"project_id": projectID, "kb_id": base.ID})
		var parsed errcodeBody
		if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
			t.Fatalf("decode rebuild response: %v (%s)", err, raw)
		}
		if code != fiber.StatusBadRequest || parsed.Code != "VALIDATION_INVALID_PARAM" {
			t.Errorf("rebuild project_id=%d = %d %+v, want 400 VALIDATION_INVALID_PARAM", projectID, code, parsed)
		}
	}
	code, raw := designReq(t, app, admin, "POST", "/api/kb/rebuild",
		map[string]any{"project_id": other.ID, "kb_id": base.ID})
	if code != fiber.StatusNotFound && code != fiber.StatusForbidden {
		t.Errorf("cross-project rebuild = %d %s, want 404 or 403", code, raw)
	}
	if len(stub.rebuilds) != 0 {
		t.Fatalf("invalid rebuilds reached the writer queue: %v", stub.rebuilds)
	}
}

func TestKBBaseEndpointValidation(t *testing.T) {
	_, st, app, token := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	project := &model.Project{Name: "kb-base-validation"}
	if err := st.CreateProject(project); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		body map[string]any
		code string
	}{
		{"missing project", map[string]any{"name": "x", "root": t.TempDir()}, "VALIDATION_INVALID_PARAM"},
		{"missing name", map[string]any{"project_id": project.ID, "root": t.TempDir()}, "VALIDATION_INVALID_PARAM"},
		{"missing root", map[string]any{"project_id": project.ID, "name": "x"}, "VALIDATION_INVALID_PARAM"},
	} {
		code, raw := designReq(t, app, token, "POST", "/api/kb/bases", tc.body)
		var body errcodeBody
		if err := json.Unmarshal([]byte(raw), &body); err != nil {
			t.Fatalf("decode %s response: %v (%s)", tc.name, err, raw)
		}
		if code != fiber.StatusBadRequest || body.Code != tc.code {
			t.Errorf("%s = %d %+v, want 400 %s", tc.name, code, body, tc.code)
		}
	}

	for _, body := range []map[string]any{
		{"project_id": project.ID},
		{"project_id": project.ID, "kb_id": 0},
	} {
		code, raw := designReq(t, app, token, "POST", "/api/kb/rebuild", body)
		var parsed errcodeBody
		if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
			t.Fatalf("decode rebuild response: %v (%s)", err, raw)
		}
		if code != fiber.StatusBadRequest || parsed.Code != "VALIDATION_INVALID_PARAM" {
			t.Errorf("rebuild %v = %d %+v, want 400 VALIDATION_INVALID_PARAM", body, code, parsed)
		}
	}

	if code, raw := designReq(t, app, token, "DELETE", "/api/kb/bases/99999", nil); code != fiber.StatusNotFound {
		t.Errorf("delete unknown base = %d %s, want 404", code, raw)
	}
}
