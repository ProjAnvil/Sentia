// design_versions_handlers_test.go: REST version-iteration surface and MCP version tools.
package server

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/model"
	"sentia/internal/store"
)

type versionRow struct {
	ID        int64  `json:"id"`
	DesignID  string `json:"design_id"`
	Version   int    `json:"version"`
	RefID     int64  `json:"ref_id"`
	Status    string `json:"status"`
	IsCurrent bool   `json:"is_current"`
}

func listVersions(t *testing.T, app *fiber.App, token, designID string) []versionRow {
	t.Helper()
	code, raw := designReq(t, app, token, "GET", "/api/design/registry/"+designID+"/versions", nil)
	if code != 200 {
		t.Fatalf("GET versions code=%d raw=%s", code, raw)
	}
	var out []versionRow
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatalf("bad versions payload: %v raw=%s", err, raw)
	}
	return out
}

func TestDesignVersionEndpoints(t *testing.T) {
	_, st, app, token := designTestApp(t)
	repoID := designRepo(t, st)
	if _, _, err := st.UpsertDesignDraft(store.DesignKindEnum, &model.EnumDesign{
		RepoID: repoID, Code: "OrderStatus", Name: "订单状态", ValuesJSON: `[0]`, Source: "ai",
	}); err != nil {
		t.Fatal(err)
	}
	code, raw := designReq(t, app, token, "GET", "/api/design/registry", nil)
	if code != 200 {
		t.Fatalf("registry list code=%d raw=%s", code, raw)
	}
	var regs []struct {
		DesignID string `json:"design_id"`
		RefID    int64  `json:"ref_id"`
	}
	_ = json.Unmarshal([]byte(raw), &regs)
	if len(regs) == 0 {
		t.Fatal("no registry rows")
	}
	id := regs[0].DesignID

	// A draft-only chain cannot start a new version (spec §5.1).
	if code, raw = designReq(t, app, token, "POST", "/api/design/registry/"+id+"/versions", map[string]any{}); code != 400 {
		t.Fatalf("create version on a draft-only chain = %d %s, want 400", code, raw)
	}
	if vs := listVersions(t, app, token, id); len(vs) != 1 || vs[0].Status != store.DesignStatusDraft {
		t.Fatalf("rejected create must not add a version: %+v", vs)
	}

	// v1 draft -> in_review -> confirmed (human button).
	if code, _ = designReq(t, app, token, "PUT", "/api/design/registry/"+id+"/status",
		map[string]any{"status": store.DesignStatusConfirmed}); code != 200 {
		t.Fatalf("confirm v1 code=%d", code)
	}
	vs := listVersions(t, app, token, id)
	if len(vs) != 1 || vs[0].Version != 1 || vs[0].Status != store.DesignStatusConfirmed || !vs[0].IsCurrent {
		t.Fatalf("want one confirmed current v1: %+v", vs)
	}

	// Iterate: create v2 draft.
	code, raw = designReq(t, app, token, "POST", "/api/design/registry/"+id+"/versions", map[string]any{})
	if code != 200 {
		t.Fatalf("create version code=%d raw=%s", code, raw)
	}
	var created versionRow
	_ = json.Unmarshal([]byte(raw), &created)
	if created.Version != 2 || created.Status != store.DesignStatusDraft || !created.IsCurrent {
		t.Fatalf("new version must be v2 draft current: %+v", created)
	}
	vs = listVersions(t, app, token, id)
	if len(vs) != 2 || vs[0].IsCurrent || vs[0].Status != store.DesignStatusConfirmed {
		t.Fatalf("old version must be naturally outdated, not deprecated: %+v", vs)
	}

	// Confirm is a human button; AI tools have no confirm route.
	code, raw = designReq(t, app, token, "PUT", fmt.Sprintf("/api/design/versions/%d/confirm", created.ID), nil)
	if code != 200 {
		t.Fatalf("confirm version code=%d raw=%s", code, raw)
	}
	vs = listVersions(t, app, token, id)
	if len(vs) != 2 || vs[1].Status != store.DesignStatusConfirmed || !vs[1].IsCurrent || vs[0].IsCurrent {
		t.Fatalf("confirmed version must become current: %+v", vs)
	}
	// Back-to-draft and manual deprecate are gone.
	if code, _ = designReq(t, app, token, "PUT", "/api/design/registry/"+id+"/status",
		map[string]any{"status": store.DesignStatusDraft}); code != 400 {
		t.Fatalf("back-to-draft must be 400, got %d", code)
	}
}

// TestDesignVersionListRequiresProjectMembership: the version chain is scoped to the owning
// project. A product user with global feature:read but no membership gets 403; joining the
// project restores the read.
func TestDesignVersionListRequiresProjectMembership(t *testing.T) {
	s, st, app, token := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	repoID := designRepo(t, st)
	if _, _, err := st.UpsertDesignDraft(store.DesignKindEnum, &model.EnumDesign{
		RepoID: repoID, Code: "OrderStatus", Name: "订单状态", ValuesJSON: `[0]`, Source: "ai",
	}); err != nil {
		t.Fatal(err)
	}
	code, raw := designReq(t, app, token, "GET", "/api/design/registry", nil)
	if code != 200 {
		t.Fatalf("registry list code=%d raw=%s", code, raw)
	}
	var regs []struct {
		DesignID string `json:"design_id"`
	}
	_ = json.Unmarshal([]byte(raw), &regs)
	if len(regs) == 0 {
		t.Fatal("no registry rows")
	}
	path := "/api/design/registry/" + regs[0].DesignID + "/versions"

	viewer, err := st.CreateUser("version-viewer@test.local", "version viewer", "pass123", false,
		[]string{"product"}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	vt, err := st.CreateSession(viewer.ID)
	if err != nil {
		t.Fatal(err)
	}
	if code, raw = designReq(t, app, vt, "GET", path, nil); code != fiber.StatusForbidden {
		t.Fatalf("non-member GET versions = %d %s, want 403", code, raw)
	}
	if err := st.SetProjectMember(s.projectOfRepo(repoID), viewer.ID, "maintainer"); err != nil {
		t.Fatal(err)
	}
	if code, raw = designReq(t, app, vt, "GET", path, nil); code != 200 {
		t.Fatalf("member GET versions = %d %s, want 200", code, raw)
	}
}

// TestDesignVersionMissingRegistryIsNotFound: an unknown design key must produce a single
// DESIGN_NOT_FOUND response, not fall through to a second write or a nil-user panic.
func TestDesignVersionMissingRegistryIsNotFound(t *testing.T) {
	_, _, app, token := designTestApp(t)
	cases := []struct {
		method, path string
		body         any
	}{
		{"GET", "/api/design/registry/DS9999/versions", nil},
		{"POST", "/api/design/registry/DS9999/versions", map[string]any{}},
		{"PUT", "/api/design/versions/999999/confirm", nil},
		{"PUT", "/api/design/versions/999999/status", map[string]any{"status": store.DesignStatusInReview}},
	}
	for _, tc := range cases {
		code, raw := designReq(t, app, token, tc.method, tc.path, tc.body)
		if code != fiber.StatusNotFound {
			t.Errorf("%s %s = %d %s, want 404", tc.method, tc.path, code, raw)
		}
	}
}

func TestMCPDesignVersionTools(t *testing.T) {
	_, st, app, token := mcpTestApp(t)
	repoID := designRepo(t, st)
	if _, _, err := st.UpsertDesignDraft(store.DesignKindEnum, &model.EnumDesign{
		RepoID: repoID, Code: "OrderStatus", Name: "订单状态", ValuesJSON: `[0]`, Source: "ai",
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.ConfirmDesign(store.DesignKindEnum, 1); err != nil {
		t.Fatal(err)
	}
	_ = st.EnsureDesignVersions()

	// AI perceives existing designs through the database.
	_, out, raw := mcpPost(t, app, token, "tools/call",
		fmt.Sprintf(`{"name":"sentia_design_list_versions","arguments":{"repo_id":%d}}`, repoID))
	if out.Error != nil || out.Result.IsError {
		t.Fatalf("list_versions failed: %+v raw=%s", out.Error, raw)
	}
	if !strings.Contains(out.Result.Content[0].Text, "OrderStatus") {
		t.Fatalf("list_versions should surface the existing design: %s", out.Result.Content[0].Text)
	}
	// A session without project membership must not enumerate the chain.
	outsider, err := st.CreateUser("mcp-outsider@test.local", "mcp outsider", "pass123", false, nil, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	outsiderToken, err := st.CreateSession(outsider.ID)
	if err != nil {
		t.Fatal(err)
	}
	_, out, raw = mcpPost(t, app, outsiderToken, "tools/call",
		fmt.Sprintf(`{"name":"sentia_design_list_versions","arguments":{"repo_id":%d}}`, repoID))
	if out.Error != nil || out.Result.IsError {
		t.Fatalf("outsider list_versions failed: %+v raw=%s", out.Error, raw)
	}
	if strings.Contains(out.Result.Content[0].Text, "OrderStatus") {
		t.Fatalf("outsider must not see another project's design chain: %s", out.Result.Content[0].Text)
	}

	// AI explicitly starts a new version draft.
	_, out, raw = mcpPost(t, app, token, "tools/call",
		fmt.Sprintf(`{"name":"sentia_design_create_version","arguments":{"kind":"enum","repo_id":%d,"code":"OrderStatus","description":"AI v2"}}`, repoID))
	if out.Error != nil || out.Result.IsError {
		t.Fatalf("create_version failed: %+v raw=%s", out.Error, raw)
	}
	var res struct {
		Action  string `json:"action"`
		Version int    `json:"version"`
		ID      int64  `json:"id"`
	}
	if err := json.Unmarshal([]byte(out.Result.Content[0].Text), &res); err != nil {
		t.Fatalf("create_version non-JSON: %s", out.Result.Content[0].Text)
	}
	if res.Action != "version_created" || res.Version != 2 || res.ID <= 0 {
		t.Fatalf("create_version result wrong: %+v", res)
	}
	versions, err := st.ListAllDesignVersions()
	if err != nil || len(versions) != 2 {
		t.Fatalf("want 2 versions, got %+v err=%v", versions, err)
	}
	if versions[1].Status != store.DesignStatusDraft {
		t.Fatalf("new version must be a draft: %+v", versions[1])
	}
}
