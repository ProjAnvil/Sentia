// kb_manage_test.go: KB management endpoints (kb-management spec 2026-11-13 §6.2) through the full
// HTTP stack (designTestApp → app.Test): PUT upsert (edit an existing doc + create a missing kind),
// the D-KB1 FILE_INDEX edit ban and blank-content rejection, DELETE with KB_NOT_FOUND on a missing
// doc, the kb:write guard (development 403 on POST regeneration/PUT/DELETE, project owner overlay
// 200), REPO_NOT_FOUND on an unknown repo, and the repo.kb.update/delete audit events.
package server

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/model"
	"sentia/internal/store"
)

// kbManageFixture builds one project + repo carrying only a README doc (SUMMARY/ARCHITECTURE/FILE_INDEX
// absent — PUT must be able to create the missing kinds).
func kbManageFixture(t *testing.T, st *store.Store) (projID, repoID int64) {
	t.Helper()
	p := &model.Project{Name: "kbw-proj"}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	r := &model.Repo{ProjectID: p.ID, Name: "kbw-svc", URL: t.TempDir()}
	if err := st.CreateRepo(r, ""); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveKBDoc(r.ID, "README", "# readme v1"); err != nil {
		t.Fatal(err)
	}
	return p.ID, r.ID
}

// kbReq sends a JSON request and decodes the {"error","code"} body on non-200 responses.
func kbReq(t *testing.T, app *fiber.App, token, method, path string, body any) (int, string, errcodeBody) {
	t.Helper()
	code, raw := designReq(t, app, token, method, path, body)
	if code == fiber.StatusOK {
		return code, raw, errcodeBody{}
	}
	var eb errcodeBody
	if err := json.Unmarshal([]byte(raw), &eb); err != nil {
		t.Fatalf("decode error body: %v (%s)", err, raw)
	}
	eb.Status = code
	return code, raw, eb
}

func TestKBManage(t *testing.T) {
	_, st, app, token := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	projID, repoID := kbManageFixture(t, st)
	base := fmt.Sprintf("/api/repos/%d/kb", repoID)

	// PUT edits an existing doc (README v1 → v2) and answers with the updated doc.
	code, raw, _ := kbReq(t, app, token, "PUT", base+"/README", map[string]any{"content": "# readme v2"})
	if code != fiber.StatusOK {
		t.Fatalf("PUT README = %d %s", code, raw)
	}
	doc := map[string]any{}
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		t.Fatal(err)
	}
	if doc["kind"] != "README" || doc["content"] != "# readme v2" {
		t.Fatalf("PUT should return the updated doc: %v", doc)
	}

	// PUT creates a missing kind (upsert semantics, spec §6.1) — persisted for the DELETE cases below.
	if code, raw, _ = kbReq(t, app, token, "PUT", base+"/SUMMARY", map[string]any{"content": "# summary body"}); code != fiber.StatusOK {
		t.Fatalf("PUT SUMMARY (create missing kind) = %d %s", code, raw)
	}
	kinds := map[string]bool{}
	for _, d := range mustListKBDocs(t, st, repoID) {
		kinds[d] = true
	}
	if !kinds["README"] || !kinds["SUMMARY"] {
		t.Fatalf("after backfill, should contain README+SUMMARY: %v", kinds)
	}

	// Validation family (spec §6.2): FILE_INDEX is a machine artifact (D-KB1), blank content is
	// rejected, and the kind domain is fixed — all three exit 400 VALIDATION_INVALID_PARAM.
	for _, tc := range []struct{ kind, content string }{
		{"FILE_INDEX", "# hand-written index"},
		{"SUMMARY", "   "},
		{"NOT_A_KIND", "# x"},
	} {
		code, _, eb := kbReq(t, app, token, "PUT", base+"/"+tc.kind, map[string]any{"content": tc.content})
		if code != fiber.StatusBadRequest || eb.Code != "VALIDATION_INVALID_PARAM" {
			t.Errorf("PUT %s = %d %+v (want 400 VALIDATION_INVALID_PARAM)", tc.kind, code, eb)
		}
	}

	// DELETE removes the doc; a second delete of the same kind hits KB_NOT_FOUND.
	if code, raw, _ = kbReq(t, app, token, "DELETE", base+"/SUMMARY", nil); code != fiber.StatusOK {
		t.Fatalf("DELETE SUMMARY = %d %s", code, raw)
	}
	if code, _, eb := kbReq(t, app, token, "DELETE", base+"/SUMMARY", nil); code != fiber.StatusNotFound || eb.Code != "KB_NOT_FOUND" {
		t.Errorf("DELETE on a removed kind = %d %+v (want 404 KB_NOT_FOUND)", code, eb)
	}

	// Guard (spec §5.4): development (kb:write=false, not a project member) gets 403 on every KB
	// write surface — the guard runs before SenseRepo, so even POST regeneration short-circuits.
	dev := materialsUser(t, st, "dev-kbw@test.local", "development")
	for _, tc := range []struct{ method, path string }{
		{"POST", base},
		{"PUT", base + "/README"},
		{"DELETE", base + "/README"},
	} {
		if code, raw, _ = kbReq(t, app, dev, tc.method, tc.path, map[string]any{"content": "x"}); code != fiber.StatusForbidden {
			t.Errorf("dev %s %s = %d %s (want 403, kb:write narrowed)", tc.method, tc.path, code, raw)
		}
	}

	// Overlay (spec §5.2): a development user who owns the project passes kb:write (widen-only).
	owner := materialsUser(t, st, "owner-kbw@test.local", "development")
	ownerUser, err := st.GetUserByEmail("owner-kbw@test.local")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetProjectMember(projID, ownerUser.ID, "owner"); err != nil {
		t.Fatal(err)
	}
	if code, raw, _ = kbReq(t, app, owner, "PUT", base+"/ARCHITECTURE", map[string]any{"content": "# arch"}); code != fiber.StatusOK {
		t.Fatalf("owner PUT ARCHITECTURE = %d %s (want 200, overlay widened)", code, raw)
	}
	if code, raw, _ = kbReq(t, app, owner, "DELETE", base+"/ARCHITECTURE", nil); code != fiber.StatusOK {
		t.Fatalf("owner DELETE ARCHITECTURE = %d %s (want 200)", code, raw)
	}

	// Unknown repo: both new endpoints answer 404 REPO_NOT_FOUND.
	var ebRepo errcodeBody
	for _, m := range []string{"PUT", "DELETE"} {
		if code, _, ebRepo = kbReq(t, app, token, m, "/api/repos/99999/kb/README", map[string]any{"content": "x"}); code != fiber.StatusNotFound || ebRepo.Code != "REPO_NOT_FOUND" {
			t.Errorf("%s unknown repo = %d %+v (want 404 REPO_NOT_FOUND)", m, code, ebRepo)
		}
	}

	// Audit events (spec §6.2): repo.kb.update / repo.kb.delete on the repo entity.
	updated, deleted := false, false
	logs, err := st.ListAudit(store.AuditFilter{EntityType: "repo"})
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range logs {
		if l.EntityID == repoID && l.Action == "repo.kb.update" {
			updated = true
		}
		if l.EntityID == repoID && l.Action == "repo.kb.delete" {
			deleted = true
		}
	}
	if !updated || !deleted {
		t.Errorf("audit missing repo.kb.update/delete: updated=%v deleted=%v", updated, deleted)
	}
}

// mustListKBDocs returns the repo's doc kinds straight from the store (persistence assertions).
func mustListKBDocs(t *testing.T, st *store.Store, repoID int64) []string {
	t.Helper()
	docs, err := st.ListKBDocs(repoID)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(docs))
	for _, d := range docs {
		out = append(out, d.Kind)
	}
	return out
}
