// mcpdesign_test.go: HTTP-surface behavior tests for the Task 9 MCP write tools (sentia_design_upsert_draft /
// sentia_design_list_drafts) — the upsert semantics of created → replaced →
// (manual confirm) version_created, plus draft-list filtering and
// mcp.tool audit. DB/session setup is the same as mcpserver_test.go.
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

// upsertDraft calls sentia_design_upsert_draft over HTTP /mcp, returning the action.
func upsertDraft(t *testing.T, app *fiber.App, token, args string) string {
	t.Helper()
	_, out, raw := mcpPost(t, app, token, "tools/call",
		fmt.Sprintf(`{"name":"sentia_design_upsert_draft","arguments":%s}`, args))
	if out.Error != nil {
		t.Fatalf("upsert JSON-RPC error: %+v raw=%s", out.Error, raw)
	}
	if len(out.Result.Content) == 0 {
		t.Fatalf("upsert has no content, raw=%s", raw)
	}
	if out.Result.IsError {
		t.Fatalf("upsert tool failed: %s", out.Result.Content[0].Text)
	}
	var r struct {
		Action string `json:"action"`
	}
	if err := json.Unmarshal([]byte(out.Result.Content[0].Text), &r); err != nil {
		t.Fatalf("upsert returned non-JSON: %s (%v)", out.Result.Content[0].Text, err)
	}
	return r.Action
}

// listDrafts calls sentia_design_list_drafts over HTTP /mcp, returning the decoded JSON map.
func listDrafts(t *testing.T, app *fiber.App, token, args string) map[string]any {
	t.Helper()
	_, out, raw := mcpPost(t, app, token, "tools/call",
		fmt.Sprintf(`{"name":"sentia_design_list_drafts","arguments":%s}`, args))
	if out.Error != nil {
		t.Fatalf("list_drafts JSON-RPC error: %+v raw=%s", out.Error, raw)
	}
	var r map[string]any
	if err := json.Unmarshal([]byte(out.Result.Content[0].Text), &r); err != nil {
		t.Fatalf("list_drafts returned non-JSON: %s (%v)", out.Result.Content[0].Text, err)
	}
	return r
}

// TestMCPDesignUpsertDraftLifecycle: full enum lifecycle: created → replaced →
// version_created after confirm (the original row untouched, a new draft version added). The repo row really exists
// (the write side validates repo existence + entity:write; mcpTestApp's user is admin).
func TestMCPDesignUpsertDraftLifecycle(t *testing.T) {
	_, st, app, token := mcpTestApp(t)
	repoID := designRepo(t, st)
	enum := func(desc, values string) string {
		return fmt.Sprintf(`{"kind":"enum","repo_id":%d,"code":"OrderStatus","name":"订单状态","description":%q,"values_json":%q}`,
			repoID, desc, values)
	}
	v1 := enum("v1", `[{"value":0}]`)
	v2 := enum("v2", `[{"value":0},{"value":1}]`)
	v3 := enum("v3", `[{"value":0}]`)

	if a := upsertDraft(t, app, token, v1); a != "created" {
		t.Fatalf("first upsert should be created, got %q", a)
	}
	if a := upsertDraft(t, app, token, v2); a != "replaced" {
		t.Fatalf("second upsert with the same key should be replaced, got %q", a)
	}
	list, err := st.ListDesigns(store.DesignKindEnum, repoID)
	if err != nil {
		t.Fatal(err)
	}
	rows := list.([]model.EnumDesign)
	if len(rows) != 1 || rows[0].Description != "v2" || rows[0].Status != "draft" || rows[0].Source != "ai" {
		t.Fatalf("should be a single v2 draft row (ai source): %+v", rows)
	}

	// Draft list: visible before confirm, empty after.
	if r := listDrafts(t, app, token, fmt.Sprintf(`{"repo_id":%d}`, repoID)); len(mustSlice(t, r, "enums")) != 1 {
		t.Fatalf("before confirm, list_drafts should contain 1 enum: %v", r)
	}
	if err := st.ConfirmDesign(store.DesignKindEnum, rows[0].ID); err != nil {
		t.Fatal(err)
	}
	if a := upsertDraft(t, app, token, v3); a != "version_created" {
		t.Fatalf("after confirmation the result should be version_created, got %q", a)
	}
	list, _ = st.ListDesigns(store.DesignKindEnum, repoID)
	if rows = list.([]model.EnumDesign); len(rows) != 2 {
		t.Fatalf("a new draft version should be added: %+v", rows)
	}
	for _, r := range rows {
		if r.Description == "v2" && r.Status != "confirmed" {
			t.Fatalf("original row should stay confirmed: %+v", r)
		}
	}
	if r := listDrafts(t, app, token, fmt.Sprintf(`{"repo_id":%d}`, repoID)); len(mustSlice(t, r, "enums")) != 1 {
		t.Fatalf("after confirm, list_drafts should list the new version draft: %v", r)
	}

	// Audit: one mcp.tool entry per upsert call.
	logs, err := st.ListAudit(store.AuditFilter{EntityType: "repo", EntityID: repoID})
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, l := range logs {
		if l.Action == "mcp.tool" && strings.Contains(l.Detail, "sentia_design_upsert_draft") {
			n++
		}
	}
	if n != 3 {
		t.Fatalf("3 upserts should add 3 mcp.tool audit rows, got %d", n)
	}
}

// TestMCPDesignUpsertDraftRBAC: write-tool RBAC (spec §5.1: write tools require
// entity:write, including the project-overlay qualifier): a read-only product-group user (matrix explicitly false, not a project
// member) calls the write tool over HTTP /mcp → tool-level 403 denial (the MCP StreamableHTTP transport does not
// map tool errors to HTTP status codes; the denial goes through isError inside the JSON-RPC envelope,
// the message carries 403 semantics) + rbac.denied audit + no draft persisted; nonexistent repo → tool-level
// error; admin with the same parameters gets a normal created (authorization-path regression).
func TestMCPDesignUpsertDraftRBAC(t *testing.T) {
	_, st, app, token := mcpTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	viewer, err := st.CreateUser("mcpviewer@test.local", "mcpviewer", "pass123", false, []string{"product"}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	vt, err := st.CreateSession(viewer.ID)
	if err != nil {
		t.Fatal(err)
	}
	repoID := designRepo(t, st)
	args := fmt.Sprintf(`{"kind":"enum","repo_id":%d,"code":"NoPerm","name":"越权枚举"}`, repoID)

	// Read-only user → 403 denial (isError + entity:write).
	_, out, raw := mcpPost(t, app, vt, "tools/call",
		fmt.Sprintf(`{"name":"sentia_design_upsert_draft","arguments":%s}`, args))
	if !out.Result.IsError || len(out.Result.Content) == 0 || !strings.Contains(out.Result.Content[0].Text, "entity:write") {
		t.Fatalf("a read-only user writing through a tool should get 403: raw=%s", raw)
	}
	// The denial leaves an rbac.denied audit (same as requireProject on the Web surface).
	denied := false
	logs, err := st.ListAudit(store.AuditFilter{EntityType: "action"})
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range logs {
		if l.Action == "rbac.denied" && strings.Contains(l.Detail, "entity:write") && strings.Contains(l.Detail, "sentia_design_upsert_draft") {
			denied = true
		}
	}
	if !denied {
		t.Error("403 rejection should leave an rbac.denied audit entry (entity:write + sentia_design_upsert_draft)")
	}
	// The denial is not persisted.
	if list, err := st.ListDesigns(store.DesignKindEnum, repoID); err == nil && len(list.([]model.EnumDesign)) != 0 {
		t.Fatalf("403 rejection should not create a draft: %+v", list)
	}

	// Nonexistent repo (admin is also denied). Assert the code, not the message (error-code spec §6.1).
	_, out, raw = mcpPost(t, app, token, "tools/call",
		`{"name":"sentia_design_upsert_draft","arguments":{"kind":"enum","repo_id":999999,"code":"Ghost"}}`)
	if !out.Result.IsError || len(out.Result.Content) == 0 || !strings.HasPrefix(out.Result.Content[0].Text, "[REPO_NOT_FOUND]") {
		t.Fatalf("a missing repo should be rejected: raw=%s", raw)
	}

	// Admin with the same parameters → created (authorization-path regression).
	if a := upsertDraft(t, app, token, args); a != "created" {
		t.Fatalf("admin writing the same args should be created, got %q", a)
	}
}

// TestMCPDesignUpsertOtherKinds: natural-key upsert for the database / redis_key kinds +
// list placement per kind.
func TestMCPDesignUpsertOtherKinds(t *testing.T) {
	_, st, app, token := mcpTestApp(t)
	repoID := designRepo(t, st)
	if a := upsertDraft(t, app, token,
		fmt.Sprintf(`{"kind":"database","repo_id":%d,"name":"订单库","description":"订单域库表","tables_json":"{\"orders\":{\"cols\":[{\"name\":\"id\"}]}}"}`, repoID)); a != "created" {
		t.Fatalf("database first upsert should be created, got %q", a)
	}
	if a := upsertDraft(t, app, token,
		fmt.Sprintf(`{"kind":"redis_key","repo_id":%d,"key_pattern":"order:{id}:status","ttl":"3600s","value_struct":"{\"status\":1}","serialization":"json","scenario":"订单状态缓存"}`, repoID)); a != "created" {
		t.Fatalf("redis_key first upsert should be created, got %q", a)
	}
	r := listDrafts(t, app, token, fmt.Sprintf(`{"repo_id":%d}`, repoID))
	if len(mustSlice(t, r, "databases")) != 1 || len(mustSlice(t, r, "redis_keys")) != 1 {
		t.Fatalf("list_drafts should contain database/redis_key, 1 each: %v", r)
	}
	if _, err := st.ListDesigns(store.DesignKindDatabase, repoID); err != nil {
		t.Fatal(err)
	}

	// Invalid kind: tool-level error (isError), HTTP 200.
	_, out, _ := mcpPost(t, app, token, "tools/call",
		fmt.Sprintf(`{"name":"sentia_design_upsert_draft","arguments":{"kind":"bogus","repo_id":%d}}`, repoID))
	if !out.Result.IsError {
		t.Fatalf("an illegal kind should be a tool-level error: %+v", out.Result)
	}
}

// mustSlice takes r[key] as []any (nil when missing).
func mustSlice(t *testing.T, r map[string]any, key string) []any {
	t.Helper()
	v, ok := r[key].([]any)
	if !ok {
		return nil
	}
	return v
}
