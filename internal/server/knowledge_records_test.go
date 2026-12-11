// knowledge_records_test.go: knowledge-archive spec §3.3 — the read-only archive endpoints
// GET /api/features/:id/records (timeline list, no content) and
// GET /api/features/:id/records/:recordId (full-text detail), through the full HTTP stack
// (designTestApp → app.Test → auth → group read gate → store). Covers G5 (fields / DESC order /
// FEATURE_NOT_FOUND / empty list), G6 (full content / cross-feature recordId → NOT_FOUND /
// rows surviving feature deletion as orphan archive), G7 (the group feature:read gate).
package server

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/model"
	"sentia/internal/store"
)

// recordsFixture builds one project with two features. f1 gets three archive records: an indexed
// final_spec (oldest) plus a same-timestamp pair (newest, ascending insert order) pinning the
// created_at DESC, id DESC tiebreak; the pair's first row stays index-pending (indexed_at NULL).
// f2 stays record-free for the empty-list case.
func recordsFixture(t *testing.T, st *store.Store) (f1, f2 *model.Feature, old, tieA, tieB *model.KnowledgeRecord) {
	t.Helper()
	p := &model.Project{Name: "records-proj"}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	for _, slot := range []**model.Feature{&f1, &f2} {
		f := &model.Feature{ProjectID: p.ID, Title: "归档功能", Description: "d"}
		if err := st.CreateFeature(f); err != nil {
			t.Fatal(err)
		}
		*slot = f
	}
	base := time.Date(2026, 11, 14, 10, 0, 0, 0, time.UTC)
	indexedAt := base.Add(30 * time.Minute)
	mk := func(sourceType string, sourceID int64, title, content string, createdAt time.Time, indexedAt *time.Time) *model.KnowledgeRecord {
		rec := &model.KnowledgeRecord{
			SourceType: sourceType, SourceID: sourceID, FeatureID: f1.ID,
			Title: title, Content: content,
			Checksum:  fmt.Sprintf("%x", sha256.Sum256([]byte(content))),
			IndexedAt: indexedAt, CreatedAt: createdAt,
		}
		created, err := st.SaveKnowledgeRecord(rec)
		if err != nil || !created {
			t.Fatalf("SaveKnowledgeRecord(%s): created=%v err=%v", title, created, err)
		}
		return rec
	}
	old = mk("final_spec", 1, "归档功能 spec 定稿 v1", "# spec v1\n\nfirst final\n", base, &indexedAt)
	tieA = mk("release_pkg", 7, "归档功能 发布包 v1", "release note v1\nrollback note v1\n", base.Add(time.Hour), nil)
	tieB = mk("final_spec", 2, "归档功能 spec 定稿 v2", "# spec v2\n\nsecond final\n", base.Add(time.Hour), nil)
	return f1, f2, old, tieA, tieB
}

// getFeatureRecords GETs a records path and decodes either the {"records":[...]} wrapper (200)
// or the {"error","code"} body (non-200).
func getFeatureRecords(t *testing.T, app *fiber.App, token, path string) (int, []map[string]any, errcodeBody) {
	t.Helper()
	code, raw := designReq(t, app, token, "GET", path, nil)
	if code == fiber.StatusOK {
		var lb struct {
			Records []map[string]any `json:"records"`
		}
		if err := json.Unmarshal([]byte(raw), &lb); err != nil {
			t.Fatalf("decode list: %v (%s)", err, raw)
		}
		return code, lb.Records, errcodeBody{}
	}
	var eb errcodeBody
	if err := json.Unmarshal([]byte(raw), &eb); err != nil {
		t.Fatalf("decode error body: %v (%s)", err, raw)
	}
	eb.Status = code
	return code, nil, eb
}

// getFeatureRecordDetail GETs a detail path and decodes either the row object (200) or the
// {"error","code"} body (non-200).
func getFeatureRecordDetail(t *testing.T, app *fiber.App, token, path string) (int, map[string]any, errcodeBody) {
	t.Helper()
	code, raw := designReq(t, app, token, "GET", path, nil)
	if code == fiber.StatusOK {
		row := map[string]any{}
		if err := json.Unmarshal([]byte(raw), &row); err != nil {
			t.Fatalf("decode detail: %v (%s)", err, raw)
		}
		return code, row, errcodeBody{}
	}
	var eb errcodeBody
	if err := json.Unmarshal([]byte(raw), &eb); err != nil {
		t.Fatalf("decode error body: %v (%s)", err, raw)
	}
	eb.Status = code
	return code, nil, eb
}

// TestFeatureRecordsList: G5 — wrapper shape, per-row projection without content, fixed
// created_at DESC / id DESC order, empty-feature 200 with a literal empty array, and the reused
// FEATURE_NOT_FOUND for unknown features.
func TestFeatureRecordsList(t *testing.T) {
	_, st, app, token := designTestApp(t)
	f1, f2, old, tieA, tieB := recordsFixture(t, st)
	if tieB.ID <= tieA.ID || tieA.ID <= old.ID {
		t.Fatalf("fixture ids not ascending: old=%d tieA=%d tieB=%d", old.ID, tieA.ID, tieB.ID)
	}

	// Empty feature: 200 + a literal empty array (US-4 empty state renders "records": [], not null).
	code, raw := designReq(t, app, token, "GET", fmt.Sprintf("/api/features/%d/records", f2.ID), nil)
	if code != fiber.StatusOK || raw != `{"records":[]}` {
		t.Fatalf("empty feature list = %d %s (want 200 empty array)", code, raw)
	}

	// Unknown feature: 404 on the reused FEATURE_NOT_FOUND (no new code, spec §3.3).
	code, _, eb := getFeatureRecords(t, app, token, "/api/features/999999/records")
	if code != fiber.StatusNotFound || eb.Code != "FEATURE_NOT_FOUND" {
		t.Fatalf("unknown feature list = %d %+v (want 404 FEATURE_NOT_FOUND)", code, eb)
	}

	// Happy path: three rows, fixed order — newest first, the same-timestamp pair by id DESC.
	code, rows, _ := getFeatureRecords(t, app, token, fmt.Sprintf("/api/features/%d/records", f1.ID))
	if code != fiber.StatusOK {
		t.Fatalf("status = %d", code)
	}
	if len(rows) != 3 {
		t.Fatalf("rows = %d (want 3): %v", len(rows), rows)
	}
	wantOrder := []int64{tieB.ID, tieA.ID, old.ID}
	for i, want := range wantOrder {
		if got := int64(rows[i]["id"].(float64)); got != want {
			t.Fatalf("row[%d].id = %d (want %d, created_at DESC + same-tick id DESC): %v", i, got, want, rows)
		}
	}
	first, last := rows[0], rows[2]
	if _, has := first["content"]; has {
		t.Errorf("list row carries content (spec section 3.3: list excludes content): %v", first)
	}
	for _, k := range []string{"id", "source_type", "title", "created_at", "indexed_at"} {
		if _, ok := first[k]; !ok {
			t.Errorf("list row missing field %s: %v", k, first)
		}
	}
	if first["source_type"] != "final_spec" || first["indexed_at"] != nil {
		t.Errorf("tieB row source_type/indexed_at = %v/%v (want final_spec / nil pending indexing)", first["source_type"], first["indexed_at"])
	}
	if last["indexed_at"] == nil {
		t.Errorf("old row indexed_at should be set (already indexed): %v", last)
	}
	if first["created_at"].(string) <= last["created_at"].(string) {
		t.Errorf("created_at is not in descending order: first=%v last=%v", first["created_at"], last["created_at"])
	}
}

// TestFeatureRecordDetail: G6 — full-text content, the cross-feature and non-numeric recordId
// NOT_FOUND exits, and the orphan-archive contract: after the feature is deleted both endpoints
// answer FEATURE_NOT_FOUND while the knowledge_records rows stay in the store (direct assertion).
func TestFeatureRecordDetail(t *testing.T) {
	_, st, app, token := designTestApp(t)
	f1, f2, old, _, _ := recordsFixture(t, st)
	detail := fmt.Sprintf("/api/features/%d/records/%d", f1.ID, old.ID)

	// Full text: detail carries content plus the list projection fields.
	code, row, _ := getFeatureRecordDetail(t, app, token, detail)
	if code != fiber.StatusOK {
		t.Fatalf("status = %d", code)
	}
	if row["content"] != old.Content {
		t.Errorf("content = %q (want full text %q)", row["content"], old.Content)
	}
	for _, k := range []string{"id", "source_type", "title", "content", "created_at", "indexed_at"} {
		if _, ok := row[k]; !ok {
			t.Errorf("detail missing field %s: %v", k, row)
		}
	}
	if row["title"] != old.Title || row["source_type"] != "final_spec" {
		t.Errorf("title/source_type = %v/%v (want %v/final_spec)", row["title"], row["source_type"], old.Title)
	}

	// Cross-feature recordId: the row exists but belongs to f1, asked under f2 → NOT_FOUND.
	code, _, eb := getFeatureRecordDetail(t, app, token, fmt.Sprintf("/api/features/%d/records/%d", f2.ID, old.ID))
	if code != fiber.StatusNotFound || eb.Code != "NOT_FOUND" {
		t.Fatalf("cross-feature recordId = %d %+v (want 404 NOT_FOUND)", code, eb)
	}
	// Non-numeric recordId: still a clean 404, never a 500.
	code, _, eb = getFeatureRecordDetail(t, app, token, fmt.Sprintf("/api/features/%d/records/not-an-id", f1.ID))
	if code != fiber.StatusNotFound || eb.Code != "NOT_FOUND" {
		t.Fatalf("illegal recordId = %d %+v (want 404 NOT_FOUND)", code, eb)
	}

	// Feature deleted: both endpoints 404 FEATURE_NOT_FOUND, but the archive rows survive as
	// orphans (no FK, spec §4.1) — asserted directly against the store.
	if err := st.DeleteFeature(f1.ID); err != nil {
		t.Fatal(err)
	}
	code, _, eb = getFeatureRecords(t, app, token, fmt.Sprintf("/api/features/%d/records", f1.ID))
	if code != fiber.StatusNotFound || eb.Code != "FEATURE_NOT_FOUND" {
		t.Fatalf("after delete, list = %d %+v (want 404 FEATURE_NOT_FOUND)", code, eb)
	}
	code, _, eb = getFeatureRecordDetail(t, app, token, detail)
	if code != fiber.StatusNotFound || eb.Code != "FEATURE_NOT_FOUND" {
		t.Fatalf("after delete, detail = %d %+v (want 404 FEATURE_NOT_FOUND)", code, eb)
	}
	after, err := st.ListKnowledgeRecords(f1.ID)
	if err != nil || len(after) != 3 {
		t.Fatalf("orphan archives should still be in the DB: err=%v rows=%d (want 3)", err, len(after))
	}
}

// TestFeatureRecordsReadGate: G7 — the two endpoints sit under the /api group GET feature:read
// gate; a materials-only project_admin (material:write, no feature:read) is rejected with the
// existing 403 PERM_DENIED semantics, records paths being outside the five-path materials
// whitelist.
func TestFeatureRecordsReadGate(t *testing.T) {
	_, st, app, _ := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	f1, _, old, _, _ := recordsFixture(t, st)
	padmin := materialsUser(t, st, "padmin-records@test.local", "project_admin")

	for _, p := range []string{
		fmt.Sprintf("/api/features/%d/records", f1.ID),
		fmt.Sprintf("/api/features/%d/records/%d", f1.ID, old.ID),
	} {
		code, raw := designReq(t, app, padmin, "GET", p, nil)
		if code != fiber.StatusForbidden {
			t.Errorf("project_admin GET %s = %d %s (want 403, existing read gate)", p, code, raw)
		}
		var eb errcodeBody
		if err := json.Unmarshal([]byte(raw), &eb); err != nil || eb.Code != "PERM_DENIED" {
			t.Errorf("GET %s code = %+v (want PERM_DENIED): %s", p, eb, raw)
		}
	}
}
