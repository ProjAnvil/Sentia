// mcpdesign_test.go：Task 9 MCP 写工具（sentia_design_upsert_draft /
// sentia_design_list_drafts）HTTP 面行为测试——created → replaced →
// （人工 confirm）skipped_confirmed 的 upsert 语义 + 草稿清单过滤 +
// mcp.tool 审计。建库/会话与 mcpserver_test.go 同款。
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

// upsertDraft 经 HTTP /mcp 调 sentia_design_upsert_draft，返回 action。
func upsertDraft(t *testing.T, app *fiber.App, token, args string) string {
	t.Helper()
	_, out, raw := mcpPost(t, app, token, "tools/call",
		fmt.Sprintf(`{"name":"sentia_design_upsert_draft","arguments":%s}`, args))
	if out.Error != nil {
		t.Fatalf("upsert JSON-RPC 错误: %+v raw=%s", out.Error, raw)
	}
	if len(out.Result.Content) == 0 {
		t.Fatalf("upsert 无 content, raw=%s", raw)
	}
	if out.Result.IsError {
		t.Fatalf("upsert 工具报错: %s", out.Result.Content[0].Text)
	}
	var r struct {
		Action string `json:"action"`
	}
	if err := json.Unmarshal([]byte(out.Result.Content[0].Text), &r); err != nil {
		t.Fatalf("upsert 返回非 JSON: %s (%v)", out.Result.Content[0].Text, err)
	}
	return r.Action
}

// listDrafts 经 HTTP /mcp 调 sentia_design_list_drafts，返回解出的 JSON map。
func listDrafts(t *testing.T, app *fiber.App, token, args string) map[string]any {
	t.Helper()
	_, out, raw := mcpPost(t, app, token, "tools/call",
		fmt.Sprintf(`{"name":"sentia_design_list_drafts","arguments":%s}`, args))
	if out.Error != nil {
		t.Fatalf("list_drafts JSON-RPC 错误: %+v raw=%s", out.Error, raw)
	}
	var r map[string]any
	if err := json.Unmarshal([]byte(out.Result.Content[0].Text), &r); err != nil {
		t.Fatalf("list_drafts 返回非 JSON: %s (%v)", out.Result.Content[0].Text, err)
	}
	return r
}

// TestMCPDesignUpsertDraftLifecycle enum 全周期：created → replaced →
// confirm 后 skipped_confirmed（原行不动），全程单行。
func TestMCPDesignUpsertDraftLifecycle(t *testing.T) {
	_, st, app, token := mcpTestApp(t)
	v1 := `{"kind":"enum","repo_id":42,"code":"OrderStatus","name":"订单状态","description":"v1","values_json":"[{\"value\":0}]"}`
	v2 := `{"kind":"enum","repo_id":42,"code":"OrderStatus","name":"订单状态","description":"v2","values_json":"[{\"value\":0},{\"value\":1}]"}`
	v3 := `{"kind":"enum","repo_id":42,"code":"OrderStatus","name":"订单状态","description":"v3","values_json":"[{\"value\":0}]"}`

	if a := upsertDraft(t, app, token, v1); a != "created" {
		t.Fatalf("首次应 created, got %q", a)
	}
	if a := upsertDraft(t, app, token, v2); a != "replaced" {
		t.Fatalf("同键二次应 replaced, got %q", a)
	}
	list, err := st.ListDesigns(store.DesignKindEnum, 42)
	if err != nil {
		t.Fatal(err)
	}
	rows := list.([]model.EnumDesign)
	if len(rows) != 1 || rows[0].Description != "v2" || rows[0].Status != "draft" || rows[0].Source != "ai" {
		t.Fatalf("应单行 v2 草稿（ai 来源）: %+v", rows)
	}

	// 草稿清单：确认前可见，确认后为空。
	if r := listDrafts(t, app, token, `{"repo_id":42}`); len(mustSlice(t, r, "enums")) != 1 {
		t.Fatalf("确认前 list_drafts 应含 1 条 enum: %v", r)
	}
	if err := st.ConfirmDesign(store.DesignKindEnum, rows[0].ID); err != nil {
		t.Fatal(err)
	}
	if a := upsertDraft(t, app, token, v3); a != "skipped_confirmed" {
		t.Fatalf("已确认后应 skipped_confirmed, got %q", a)
	}
	list, _ = st.ListDesigns(store.DesignKindEnum, 42)
	if rows = list.([]model.EnumDesign); len(rows) != 1 || rows[0].Description != "v2" {
		t.Fatalf("skipped_confirmed 不应改动原行: %+v", rows)
	}
	if r := listDrafts(t, app, token, `{"repo_id":42}`); len(mustSlice(t, r, "enums")) != 0 {
		t.Fatalf("确认后 list_drafts 不应再列该 enum: %v", r)
	}

	// 审计：upsert 每次调用一条 mcp.tool。
	logs, err := st.ListAudit(store.AuditFilter{EntityType: "repo", EntityID: 42})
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
		t.Fatalf("3 次 upsert 应 3 条 mcp.tool 审计, got %d", n)
	}
}

// TestMCPDesignUpsertOtherKinds database / redis_key 两类自然键 upsert +
// 清单按类归位。
func TestMCPDesignUpsertOtherKinds(t *testing.T) {
	_, st, app, token := mcpTestApp(t)
	if a := upsertDraft(t, app, token,
		`{"kind":"database","repo_id":42,"name":"订单库","description":"订单域库表","tables_json":"{\"orders\":{\"cols\":[{\"name\":\"id\"}]}}"}`); a != "created" {
		t.Fatalf("database 首次应 created, got %q", a)
	}
	if a := upsertDraft(t, app, token,
		`{"kind":"redis_key","repo_id":42,"key_pattern":"order:{id}:status","ttl":"3600s","value_struct":"{\"status\":1}","serialization":"json","scenario":"订单状态缓存"}`); a != "created" {
		t.Fatalf("redis_key 首次应 created, got %q", a)
	}
	r := listDrafts(t, app, token, `{"repo_id":42}`)
	if len(mustSlice(t, r, "databases")) != 1 || len(mustSlice(t, r, "redis_keys")) != 1 {
		t.Fatalf("list_drafts 应含 database/redis_key 各 1: %v", r)
	}
	if _, err := st.ListDesigns(store.DesignKindDatabase, 42); err != nil {
		t.Fatal(err)
	}

	// 非法 kind：工具级错误（isError），HTTP 200。
	_, out, _ := mcpPost(t, app, token, "tools/call",
		`{"name":"sentia_design_upsert_draft","arguments":{"kind":"bogus","repo_id":42}}`)
	if !out.Result.IsError {
		t.Fatalf("非法 kind 应工具级错误: %+v", out.Result)
	}
}

// mustSlice 取 r[key] 的 []any（缺失返回 nil）。
func mustSlice(t *testing.T, r map[string]any, key string) []any {
	t.Helper()
	v, ok := r[key].([]any)
	if !ok {
		return nil
	}
	return v
}
