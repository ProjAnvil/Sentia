// designroutes_cutover_test.go (renamed from designroutes_dualmount_test.go): platform-hardening
// spec §3, user ruling 2026-11-17 — the legacy /api/redis-keys, /api/enum-designs and
// /api/database-designs surfaces are REMOVED OUTRIGHT (no dual-mount, no redirect). This test
// pins the cutover: the canonical /api/design/{cache,db,enum}* surface serves every family op
// end to end, and each legacy path answers 404 (fiber's route-not-found, not DESIGN_NOT_FOUND).
// Audit actions, graph edges and RBAC ride the unchanged handlers.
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

// cutCacheDraft creates a draft redis-key row through the canonical /api/design/cache POST
// (manual create is born confirmed unless status/source ride the body — the perception e2e
// precedent).
func cutCacheDraft(t *testing.T, app *fiber.App, token string, repoID int64, pattern string) int64 {
	t.Helper()
	code, raw := designReq(t, app, token, "POST", "/api/design/cache", map[string]any{
		"repo_id": repoID, "key_pattern": pattern, "ttl": "300", "value_struct": "string",
		"serialization": "json", "scenario": "cutover", "status": "draft", "source": "ai",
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

// TestDesignCutoverCacheFamily: confirm + reject through the canonical path; the list reflects
// both; audit actions keep their historical names.
func TestDesignCutoverCacheFamily(t *testing.T) {
	s, st, app, token := redisKeyIndexedApp(t)
	repoID := designRepo(t, st)

	a := cutCacheDraft(t, app, token, repoID, "cut:over:a")
	b := cutCacheDraft(t, app, token, repoID, "cut:over:b")

	if code, raw := designReq(t, app, token, "POST", fmt.Sprintf("/api/design/cache/%d/confirm", a), nil); code != 200 {
		t.Fatalf("confirm code=%d raw=%s", code, raw)
	}
	s.G.Refresh()
	if !graphHasDesign(s, repoID, a, "redis_key") {
		t.Fatal("confirm must land the redis_key graph node")
	}

	if code, raw := designReq(t, app, token, "POST", fmt.Sprintf("/api/design/cache/%d/reject", b), nil); code != 200 {
		t.Fatalf("reject code=%d raw=%s", code, raw)
	}
	if code, raw := designReq(t, app, token, "POST", fmt.Sprintf("/api/design/cache/%d/confirm", b), nil); code != 404 || !strings.Contains(raw, "DESIGN_NOT_FOUND") {
		t.Fatalf("rejected row must 404: code=%d raw=%s", code, raw)
	}

	code, list := designReq(t, app, token, "GET", fmt.Sprintf("/api/design/cache?repo_id=%d", repoID), nil)
	if code != 200 || !strings.Contains(list, `"cut:over:a"`) || strings.Contains(list, `"cut:over:b"`) {
		t.Fatalf("list must carry confirmed a and not rejected b: code=%d list=%s", code, list)
	}

	actions := designAuditActions(t, st, "redis_key")
	if !actions["design.confirm"] || !actions["design.reject"] {
		t.Fatalf("audit actions must keep design.confirm/design.reject, got %v", actions)
	}
}

// TestDesignCutoverEnumFamily: store-seeded enum draft — canonical list, confirm, read, graph.
func TestDesignCutoverEnumFamily(t *testing.T) {
	s, st, app, token := designTestApp(t)
	repoID := designRepo(t, st)

	draft := &model.EnumDesign{RepoID: repoID, Code: "CutoverStatus", Name: "切换状态", ValuesJSON: `["A","B"]`}
	if _, action, err := st.UpsertDesignDraft(store.DesignKindEnum, draft); err != nil || action != store.UpsertActionCreated {
		t.Fatalf("UpsertDesignDraft = %q, %v", action, err)
	}

	if code, raw := designReq(t, app, token, "POST", fmt.Sprintf("/api/design/enum/%d/confirm", draft.ID), nil); code != 200 {
		t.Fatalf("enum confirm code=%d raw=%s", code, raw)
	}
	code, row := designReq(t, app, token, "GET", fmt.Sprintf("/api/design/enum/%d", draft.ID), nil)
	if code != 200 || !strings.Contains(row, `"confirmed"`) {
		t.Fatalf("enum read after confirm: code=%d row=%s", code, row)
	}
	s.G.Refresh()
	if !graphHasDesign(s, repoID, draft.ID, "enum_design") {
		t.Fatal("enum confirm must land the graph node")
	}
}

// TestDesignCutoverDatabaseFamily: canonical create/read/list, born-confirmed graph membership.
func TestDesignCutoverDatabaseFamily(t *testing.T) {
	s, st, app, token := designTestApp(t)
	repoID := designRepo(t, st)

	code, raw := designReq(t, app, token, "POST", "/api/design/db", map[string]any{
		"repo_id": repoID, "name": "cutover_db", "description": "cutover row",
		"tables_json": `{"users": {"columns": ["id"]}}`,
	})
	if code != 200 {
		t.Fatalf("POST /api/design/db code=%d raw=%s", code, raw)
	}
	var created model.DatabaseDesign
	if err := json.Unmarshal([]byte(raw), &created); err != nil {
		t.Fatal(err)
	}
	s.G.Refresh()
	if !graphHasDesign(s, repoID, created.ID, "database_design") {
		t.Fatal("manual db create is born confirmed and must be in the graph")
	}
	_, list := designReq(t, app, token, "GET", fmt.Sprintf("/api/design/db?repo_id=%d", repoID), nil)
	if !strings.Contains(list, "cutover_db") {
		t.Fatalf("db list must see the created row, got %s", list)
	}
}

// TestLegacyDesignRoutesRemoved: every legacy path (one op per family, plus the list) is GONE —
// the router answers 404 (GET) or fiber's uniform 405 for unmatched non-GET methods, never 200
// and never the domain DESIGN_NOT_FOUND (which would mean the handler still serves the path) —
// while the canonical op keeps the domain 404 contract.
func TestLegacyDesignRoutesRemoved(t *testing.T) {
	_, st, app, token := designTestApp(t)
	repoID := designRepo(t, st)

	for _, tc := range []struct{ method, path string }{
		{"GET", fmt.Sprintf("/api/redis-keys?repo_id=%d", repoID)},
		{"POST", "/api/redis-keys"},
		{"POST", "/api/redis-keys/9999/confirm"},
		{"GET", fmt.Sprintf("/api/enum-designs?repo_id=%d", repoID)},
		{"POST", "/api/enum-designs/9999/reject"},
		{"GET", fmt.Sprintf("/api/database-designs?repo_id=%d", repoID)},
		{"PUT", "/api/database-designs/9999"},
	} {
		code, raw := designReq(t, app, token, tc.method, tc.path, nil)
		if code != 404 && code != 405 {
			t.Fatalf("%s %s code=%d raw=%s (want route 404/405)", tc.method, tc.path, code, raw)
		}
		if strings.Contains(raw, "DESIGN_NOT_FOUND") {
			t.Fatalf("%s %s must be route-level, not the domain 404: %s", tc.method, tc.path, raw)
		}
	}

	// Canonical surface keeps the domain 404 contract.
	code, raw := designReq(t, app, token, "POST", "/api/design/cache/9999/confirm", nil)
	if code != 404 || !strings.Contains(raw, "DESIGN_NOT_FOUND") {
		t.Fatalf("canonical confirm 404 contract: code=%d raw=%s", code, raw)
	}
}
