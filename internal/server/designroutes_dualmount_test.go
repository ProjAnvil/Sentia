// designroutes_dualmount_test.go: platform-hardening spec §3 — /api/design/{cache,db,enum}* are
// the canonical design surfaces; the legacy /api/redis-keys, /api/enum-designs and
// /api/database-designs families stay dual-mounted on the SAME handlers for one release window.
// This test pins the equivalence: a row created through the new path is listed, mutated and
// finalized identically through the old path (and vice versa) — same params in, same body and
// status out, sample op per family, plus the cache family's confirm/reject pair. Audit actions,
// graph edges and RBAC ride the shared handlers, so URL-level equivalence covers them by
// construction; the audit assertions below keep that honest.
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

// dualCacheDraft creates a draft redis-key row through the NEW /api/design/cache POST (manual create
// is born confirmed unless status/source ride the body — the perception e2e precedent).
func dualCacheDraft(t *testing.T, app *fiber.App, token string, repoID int64, pattern string) int64 {
	t.Helper()
	code, raw := designReq(t, app, token, "POST", "/api/design/cache", map[string]any{
		"repo_id": repoID, "key_pattern": pattern, "ttl": "300", "value_struct": "string",
		"serialization": "json", "scenario": "dual-mount", "status": "draft", "source": "ai",
	})
	if code != 200 {
		t.Fatalf("POST /api/design/cache (%s) code=%d raw=%s", pattern, code, raw)
	}
	var row model.RedisKeyDesign
	if err := json.Unmarshal([]byte(raw), &row); err != nil {
		t.Fatal(err)
	}
	if row.Status != "draft" {
		t.Fatalf("created row must stay draft, got %q", row.Status)
	}
	return row.ID
}

// TestDualMountCacheFamily: cache confirm goes through the NEW path, the OLD list reflects it and
// is byte-identical to the NEW list; reject goes through the OLD path and the deletion is visible
// on the NEW path; audit actions keep their historical names.
func TestDualMountCacheFamily(t *testing.T) {
	s, st, app, token := redisKeyIndexedApp(t)
	repoID := designRepo(t, st)

	a := dualCacheDraft(t, app, token, repoID, "dual:mount:a")
	b := dualCacheDraft(t, app, token, repoID, "dual:mount:b")

	// NEW-path confirm finalizes the draft.
	if code, raw := designReq(t, app, token, "POST", fmt.Sprintf("/api/design/cache/%d/confirm", a), nil); code != 200 {
		t.Fatalf("new-path confirm code=%d raw=%s", code, raw)
	}
	s.G.Refresh()
	if !graphHasDesign(s, repoID, a, "redis_key") {
		t.Fatal("new-path confirm must land the redis_key graph node (shared handler)")
	}

	// List equivalence: old and new GET return the same body for the same params.
	oldCode, oldList := designReq(t, app, token, "GET", fmt.Sprintf("/api/redis-keys?repo_id=%d", repoID), nil)
	newCode, newList := designReq(t, app, token, "GET", fmt.Sprintf("/api/design/cache?repo_id=%d", repoID), nil)
	if oldCode != 200 || newCode != 200 {
		t.Fatalf("list codes old=%d new=%d", oldCode, newCode)
	}
	if oldList != newList {
		t.Fatalf("list bodies differ:\nold=%s\nnew=%s", oldList, newList)
	}
	if !strings.Contains(oldList, `"dual:mount:a"`) || !strings.Contains(oldList, `"dual:mount:b"`) {
		t.Fatalf("list must carry both rows, got %s", oldList)
	}

	// OLD-path reject deletes a NEW-path-created row; the NEW path then 404s on it.
	if code, raw := designReq(t, app, token, "POST", fmt.Sprintf("/api/redis-keys/%d/reject", b), nil); code != 200 {
		t.Fatalf("old-path reject code=%d raw=%s", code, raw)
	}
	if code, raw := designReq(t, app, token, "POST", fmt.Sprintf("/api/design/cache/%d/confirm", b), nil); code != 404 || !strings.Contains(raw, "DESIGN_NOT_FOUND") {
		t.Fatalf("new path must see the old-path deletion: code=%d raw=%s", code, raw)
	}

	// Audit actions keep the legacy names (rename touches URLs only).
	actions := designAuditActions(t, st, "redis_key")
	if !actions["design.confirm"] || !actions["design.reject"] {
		t.Fatalf("audit actions must keep design.confirm/design.reject, got %v", actions)
	}
}

// TestDualMountEnumFamily: a store-seeded enum draft is list-equivalent on both prefixes; the NEW
// confirm is visible through the OLD single-read; old and new GET :id agree byte-for-byte.
func TestDualMountEnumFamily(t *testing.T) {
	s, st, app, token := designTestApp(t)
	repoID := designRepo(t, st)

	draft := &model.EnumDesign{RepoID: repoID, Code: "DualMountStatus", Name: "双挂状态", ValuesJSON: `["A","B"]`}
	if _, action, err := st.UpsertDesignDraft(store.DesignKindEnum, draft); err != nil || action != store.UpsertActionCreated {
		t.Fatalf("UpsertDesignDraft = %q, %v", action, err)
	}

	oldCode, oldList := designReq(t, app, token, "GET", fmt.Sprintf("/api/enum-designs?repo_id=%d", repoID), nil)
	newCode, newList := designReq(t, app, token, "GET", fmt.Sprintf("/api/design/enum?repo_id=%d", repoID), nil)
	if oldCode != 200 || newCode != 200 || oldList != newList {
		t.Fatalf("enum list equivalence broken: old(%d)=%s new(%d)=%s", oldCode, oldList, newCode, newList)
	}

	if code, raw := designReq(t, app, token, "POST", fmt.Sprintf("/api/design/enum/%d/confirm", draft.ID), nil); code != 200 {
		t.Fatalf("new-path enum confirm code=%d raw=%s", code, raw)
	}
	oldCode, oldRow := designReq(t, app, token, "GET", fmt.Sprintf("/api/enum-designs/%d", draft.ID), nil)
	newCode, newRow := designReq(t, app, token, "GET", fmt.Sprintf("/api/design/enum/%d", draft.ID), nil)
	if oldCode != 200 || newCode != 200 || oldRow != newRow {
		t.Fatalf("enum read equivalence broken: old(%d)=%s new(%d)=%s", oldCode, oldRow, newCode, newRow)
	}
	if !strings.Contains(newRow, `"confirmed"`) {
		t.Fatalf("old-path read must see the new-path confirm, got %s", newRow)
	}
	s.G.Refresh()
	if !graphHasDesign(s, repoID, draft.ID, "enum_design") {
		t.Fatal("enum confirm must land the graph node (shared handler)")
	}
}

// TestDualMountDatabaseFamily: create through the NEW POST (manual = born confirmed), read through
// both GET :id prefixes byte-identically, and see the row in the OLD list.
func TestDualMountDatabaseFamily(t *testing.T) {
	s, st, app, token := designTestApp(t)
	repoID := designRepo(t, st)

	code, raw := designReq(t, app, token, "POST", "/api/design/db", map[string]any{
		"repo_id": repoID, "name": "dual_mount_db", "description": "dual-mount row",
		"tables_json": `{"users": {"columns": ["id"]}}`,
	})
	if code != 200 {
		t.Fatalf("POST /api/design/db code=%d raw=%s", code, raw)
	}
	var created model.DatabaseDesign
	if err := json.Unmarshal([]byte(raw), &created); err != nil {
		t.Fatal(err)
	}

	oldCode, oldRow := designReq(t, app, token, "GET", fmt.Sprintf("/api/database-designs/%d", created.ID), nil)
	newCode, newRow := designReq(t, app, token, "GET", fmt.Sprintf("/api/design/db/%d", created.ID), nil)
	if oldCode != 200 || newCode != 200 || oldRow != newRow {
		t.Fatalf("db read equivalence broken: old(%d)=%s new(%d)=%s", oldCode, oldRow, newCode, newRow)
	}

	_, oldList := designReq(t, app, token, "GET", fmt.Sprintf("/api/database-designs?repo_id=%d", repoID), nil)
	if !strings.Contains(oldList, "dual_mount_db") {
		t.Fatalf("old db list must see the new-path-created row, got %s", oldList)
	}
	s.G.Refresh()
	if !graphHasDesign(s, repoID, created.ID, "database_design") {
		t.Fatal("manual db create is born confirmed and must be in the graph")
	}
}

// TestDualMountNotFoundParity: the shared 404 contract (DESIGN_NOT_FOUND) answers identically on
// both prefixes for every family — one op sampled per family.
func TestDualMountNotFoundParity(t *testing.T) {
	_, st, app, token := designTestApp(t)
	repoID := designRepo(t, st)

	for _, tc := range []struct{ method, newPath, oldPath string }{
		{"POST", "/api/design/cache/9999/confirm", "/api/redis-keys/9999/confirm"},
		{"POST", "/api/design/enum/9999/reject", "/api/enum-designs/9999/reject"},
		{"PUT", "/api/design/db/9999", "/api/database-designs/9999"},
	} {
		for _, path := range []string{tc.newPath, tc.oldPath} {
			code, raw := designReq(t, app, token, tc.method, path, map[string]any{"repo_id": repoID, "name": "x"})
			if code != 404 || !strings.Contains(raw, "DESIGN_NOT_FOUND") {
				t.Fatalf("%s %s code=%d raw=%s (want 404 DESIGN_NOT_FOUND)", tc.method, path, code, raw)
			}
		}
	}
}
