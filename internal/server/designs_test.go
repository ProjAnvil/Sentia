// designs_test.go：设计物料 v2 REST（Task 6）全链路测试——app.Test 走
// authMiddleware → 写侧 entity:write（+项目叠加）→ 路由 → store → 图谱。
// 四个用例：CRUD+confirm（DEFINES 边落图）、reject 删行（边随重建移除）、
// 无 entity:write 写侧 403、菜单/矩阵 seed 断言。
package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/graph"
	"sentia/internal/model"
	"sentia/internal/store"
)

// designTestApp 构造带 OpenPlain 库、图谱与管理员会话的 Server（mcpTestApp
// 同款，另挂 graph.New 使 DEFINES 边可断言；store.Open 因 vec0 测试不可用）。
func designTestApp(t *testing.T) (*Server, *store.Store, *fiber.App, string) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.OpenPlain(dir+"/designs.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.SeedGroupsOnly(); err != nil {
		t.Fatal(err)
	}
	u, err := st.CreateUser("designs@test.local", "designs", "pass123", true, nil)
	if err != nil {
		t.Fatal(err)
	}
	token, err := st.CreateSession(u.ID)
	if err != nil {
		t.Fatal(err)
	}
	gr := graph.New(st, "")
	t.Cleanup(func() { gr.Close() })
	s := &Server{St: st, DataDir: dir, G: gr}
	return s, st, s.Handler(), token
}

// designRepo 造项目 + repo，返回 repo ID。
func designRepo(t *testing.T, st *store.Store) int64 {
	t.Helper()
	p := &model.Project{Name: "design-proj"}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	r := &model.Repo{ProjectID: p.ID, Name: "design-svc", URL: t.TempDir()}
	if err := st.CreateRepo(r, ""); err != nil {
		t.Fatal(err)
	}
	return r.ID
}

// designReq 发一次带会话的 JSON 请求，返回状态码与原始 body。
func designReq(t *testing.T, app *fiber.App, token, method, path string, body any) (int, string) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		rd = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, rd)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := app.Test(req, 10000)
	if err != nil {
		t.Fatalf("app.Test(%s %s): %v", method, path, err)
	}
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(raw)
}

// graphHasDesign 图谱 repo 出邻是否含该设计节点（仅确认态设计入图，
// 存在即等价于 DEFINES(repo→design) 边存在）。
func graphHasDesign(s *Server, repoID, designID int64, nodeType string) bool {
	items, err := s.G.Impact("repo", repoID, 1)
	if err != nil {
		return false
	}
	for _, it := range items {
		if it.Type == nodeType && it.ID == designID {
			return true
		}
	}
	return false
}

// designAuditActions 收集该实体类型的审计动作集合。
func designAuditActions(t *testing.T, st *store.Store, entityType string) map[string]bool {
	t.Helper()
	logs, err := st.ListAudit(store.AuditFilter{EntityType: entityType})
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, l := range logs {
		out[l.Action] = true
	}
	return out
}

// TestDesignCRUDAndConfirm 建草稿（AI 入口）→ 列表可见 → PUT 更新 →
// confirm 定稿 → 图谱出现 DEFINES(repo→enum_design)；自然键冲突 409；
// database-designs 同构（一套 handler 分派第二张表，人工创建默认 confirmed）。
func TestDesignCRUDAndConfirm(t *testing.T) {
	s, st, app, token := designTestApp(t)
	repoID := designRepo(t, st)

	draft := &model.EnumDesign{RepoID: repoID, Code: "OrderStatus", Name: "订单状态", ValuesJSON: `["PAID","REFUNDED"]`}
	action, err := st.UpsertDesignDraft(store.DesignKindEnum, draft)
	if err != nil || action != store.UpsertActionCreated {
		t.Fatalf("UpsertDesignDraft = %q, %v（期望 created）", action, err)
	}
	code, raw := designReq(t, app, token, "GET", fmt.Sprintf("/api/enum-designs?repo_id=%d", repoID), nil)
	if code != fiber.StatusOK || !strings.Contains(raw, "OrderStatus") || !strings.Contains(raw, "draft") {
		t.Fatalf("GET 列表 code=%d raw=%s", code, raw)
	}
	// 草稿不入图：DEFINES 边仅确认态
	s.G.Refresh()
	if graphHasDesign(s, repoID, draft.ID, "enum_design") {
		t.Fatal("draft 阶段不应有 DEFINES 边")
	}

	code, raw = designReq(t, app, token, "PUT", fmt.Sprintf("/api/enum-designs/%d", draft.ID), map[string]any{
		"repo_id": repoID, "code": "OrderStatus", "name": "订单状态",
		"description": "订单生命周期", "values_json": `["PAID"]`,
	})
	if code != fiber.StatusOK {
		t.Fatalf("PUT 更新 code=%d raw=%s", code, raw)
	}
	code, raw = designReq(t, app, token, "GET", fmt.Sprintf("/api/enum-designs/%d", draft.ID), nil)
	if code != fiber.StatusOK || !strings.Contains(raw, "订单生命周期") {
		t.Fatalf("GET 更新后 code=%d raw=%s", code, raw)
	}

	code, raw = designReq(t, app, token, "POST", fmt.Sprintf("/api/enum-designs/%d/confirm", draft.ID), nil)
	if code != fiber.StatusOK {
		t.Fatalf("confirm code=%d raw=%s", code, raw)
	}
	code, raw = designReq(t, app, token, "GET", fmt.Sprintf("/api/enum-designs/%d", draft.ID), nil)
	if code != fiber.StatusOK || !strings.Contains(raw, "confirmed") {
		t.Fatalf("GET 确认态 code=%d raw=%s", code, raw)
	}
	s.G.Refresh()
	if !graphHasDesign(s, repoID, draft.ID, "enum_design") {
		t.Fatal("confirm 后应存在 DEFINES(repo→enum_design) 边")
	}

	// 自然键 (repo_id, code) 冲突 → 409
	code, raw = designReq(t, app, token, "POST", "/api/enum-designs", map[string]any{
		"repo_id": repoID, "code": "OrderStatus", "name": "重复枚举",
	})
	if code != fiber.StatusConflict {
		t.Fatalf("重复自然键 code=%d raw=%s（期望 409）", code, raw)
	}

	// database-designs 同构：人工创建默认 confirmed → 直接入图
	code, raw = designReq(t, app, token, "POST", "/api/database-designs", map[string]any{
		"repo_id": repoID, "name": "orders_db", "tables_json": `{"tables":[{"name":"orders"}]}`,
	})
	if code != fiber.StatusOK {
		t.Fatalf("POST /api/database-designs code=%d raw=%s", code, raw)
	}
	var dbDesign model.DatabaseDesign
	if err := json.Unmarshal([]byte(raw), &dbDesign); err != nil {
		t.Fatal(err)
	}
	s.G.Refresh()
	if !graphHasDesign(s, repoID, dbDesign.ID, "database_design") {
		t.Fatal("人工创建（默认 confirmed）的 database_design 应有 DEFINES 边")
	}

	actions := designAuditActions(t, st, "enum_design")
	for _, want := range []string{"design.update", "design.confirm"} {
		if !actions[want] {
			t.Errorf("审计缺 %s（got %v）", want, actions)
		}
	}
	if actions := designAuditActions(t, st, "database_design"); !actions["design.create"] {
		t.Errorf("审计缺 design.create（got %v）", actions)
	}

	// DELETE 已确认设计：行删（GET 404）+ DEFINES 边随重建移除 + design.delete 审计
	if code, raw = designReq(t, app, token, "DELETE", fmt.Sprintf("/api/database-designs/%d", dbDesign.ID), nil); code != fiber.StatusOK {
		t.Fatalf("DELETE code=%d raw=%s", code, raw)
	}
	if code, raw = designReq(t, app, token, "GET", fmt.Sprintf("/api/database-designs/%d", dbDesign.ID), nil); code != fiber.StatusNotFound {
		t.Fatalf("DELETE 后 GET code=%d raw=%s（期望 404）", code, raw)
	}
	s.G.Refresh()
	if graphHasDesign(s, repoID, dbDesign.ID, "database_design") {
		t.Fatal("DELETE 后 DEFINES 边应随重建移除")
	}
	if actions = designAuditActions(t, st, "database_design"); !actions["design.delete"] {
		t.Errorf("审计缺 design.delete（got %v）", actions)
	}
}

// TestDesignRejectDeletes reject = 删行：确认态设计 reject 后行消失（GET 404、
// store 层 ErrNotFound）、DEFINES 边随重建移除、重复 reject 404、审计 design.reject。
func TestDesignRejectDeletes(t *testing.T) {
	s, st, app, token := designTestApp(t)
	repoID := designRepo(t, st)

	draft := &model.EnumDesign{RepoID: repoID, Code: "PayChannel", Name: "支付渠道"}
	if _, err := st.UpsertDesignDraft(store.DesignKindEnum, draft); err != nil {
		t.Fatal(err)
	}
	if code, raw := designReq(t, app, token, "POST", fmt.Sprintf("/api/enum-designs/%d/confirm", draft.ID), nil); code != fiber.StatusOK {
		t.Fatalf("前置 confirm code=%d raw=%s", code, raw)
	}
	s.G.Refresh()
	if !graphHasDesign(s, repoID, draft.ID, "enum_design") {
		t.Fatal("前置：确认后应有 DEFINES 边")
	}

	code, raw := designReq(t, app, token, "POST", fmt.Sprintf("/api/enum-designs/%d/reject", draft.ID), nil)
	if code != fiber.StatusOK {
		t.Fatalf("reject code=%d raw=%s", code, raw)
	}
	if code, raw = designReq(t, app, token, "GET", fmt.Sprintf("/api/enum-designs/%d", draft.ID), nil); code != fiber.StatusNotFound {
		t.Fatalf("reject 后 GET code=%d raw=%s（期望 404）", code, raw)
	}
	if _, err := st.GetDesign(store.DesignKindEnum, draft.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("reject 后行应删除，GetDesign err=%v", err)
	}
	if code, _ = designReq(t, app, token, "POST", fmt.Sprintf("/api/enum-designs/%d/reject", draft.ID), nil); code != fiber.StatusNotFound {
		t.Fatalf("重复 reject code=%d（期望 404）", code)
	}
	s.G.Refresh()
	if graphHasDesign(s, repoID, draft.ID, "enum_design") {
		t.Fatal("reject 后 DEFINES 边应随重建移除")
	}
	if actions := designAuditActions(t, st, "enum_design"); !actions["design.reject"] {
		t.Errorf("审计缺 design.reject（got %v）", actions)
	}
}

// TestDesignWriteRequiresPermission 无 entity:write 的用户（product 组，
// 矩阵显式 false 且非项目成员）POST → 403，且拒绝留 rbac.denied 审计。
func TestDesignWriteRequiresPermission(t *testing.T) {
	_, st, app, _ := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	viewer, err := st.CreateUser("viewer@test.local", "viewer", "pass123", false, []string{"product"})
	if err != nil {
		t.Fatal(err)
	}
	vt, err := st.CreateSession(viewer.ID)
	if err != nil {
		t.Fatal(err)
	}
	repoID := designRepo(t, st)

	code, raw := designReq(t, app, vt, "POST", "/api/enum-designs", map[string]any{
		"repo_id": repoID, "code": "NoPerm", "name": "越权枚举",
	})
	if code != fiber.StatusForbidden {
		t.Fatalf("无 entity:write POST code=%d raw=%s（期望 403）", code, raw)
	}
	denied := false
	logs, err := st.ListAudit(store.AuditFilter{EntityType: "action"})
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range logs {
		if l.Action == "rbac.denied" && strings.Contains(l.Detail, "entity:write") {
			denied = true
		}
	}
	if !denied {
		t.Error("403 拒绝应留 rbac.denied 审计")
	}
}

// TestDesignPutRejectsRepoMove 项目叠加写手（product 组，全局 entity:write=false、
// 项目 A maintainer）PUT 项目 A 的设计并把 repo_id 改到项目 B 的 repo：授权按
// 当前 repo 的项目判定，换库即拒（400，repo 归属不可经 PUT 变更），写不落地；
// 同 repo 整行提交不受影响。
func TestDesignPutRejectsRepoMove(t *testing.T) {
	_, st, app, _ := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	pa := &model.Project{Name: "proj-a"}
	if err := st.CreateProject(pa); err != nil {
		t.Fatal(err)
	}
	pb := &model.Project{Name: "proj-b"}
	if err := st.CreateProject(pb); err != nil {
		t.Fatal(err)
	}
	repoA := &model.Repo{ProjectID: pa.ID, Name: "svc-a", URL: t.TempDir()}
	if err := st.CreateRepo(repoA, ""); err != nil {
		t.Fatal(err)
	}
	repoB := &model.Repo{ProjectID: pb.ID, Name: "svc-b", URL: t.TempDir()}
	if err := st.CreateRepo(repoB, ""); err != nil {
		t.Fatal(err)
	}
	writer, err := st.CreateUser("maintainer-a@test.local", "maintainer-a", "pass123", false, []string{"product"})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetProjectMember(pa.ID, writer.ID, "maintainer"); err != nil {
		t.Fatal(err)
	}
	wt, err := st.CreateSession(writer.ID)
	if err != nil {
		t.Fatal(err)
	}
	draft := &model.EnumDesign{RepoID: repoA.ID, Code: "ShipMode", Name: "配送方式"}
	if _, err := st.UpsertDesignDraft(store.DesignKindEnum, draft); err != nil {
		t.Fatal(err)
	}

	// 前置：叠加写手对本项目设计可整行 PUT（同 repo 200）
	code, raw := designReq(t, app, wt, "PUT", fmt.Sprintf("/api/enum-designs/%d", draft.ID), map[string]any{
		"repo_id": repoA.ID, "code": "ShipMode", "name": "配送方式", "values_json": `["SEA"]`,
	})
	if code != fiber.StatusOK {
		t.Fatalf("叠加写手同 repo PUT code=%d raw=%s（期望 200）", code, raw)
	}
	// 搬库到无权项目 B → 400（拒绝变更 repo 归属），行仍留在 repo A
	code, raw = designReq(t, app, wt, "PUT", fmt.Sprintf("/api/enum-designs/%d", draft.ID), map[string]any{
		"repo_id": repoB.ID, "code": "ShipMode", "name": "配送方式", "values_json": `["SEA"]`,
	})
	if code != fiber.StatusBadRequest {
		t.Fatalf("改 repo_id 到项目 B repo code=%d raw=%s（期望 400 拒绝搬库）", code, raw)
	}
	got, err := st.GetDesign(store.DesignKindEnum, draft.ID)
	if err != nil {
		t.Fatal(err)
	}
	if ed, ok := got.(*model.EnumDesign); !ok || ed.RepoID != repoA.ID {
		t.Fatalf("设计行 repo 应保持 %d，got %+v", repoA.ID, got)
	}
}

// TestGraphRedisKeyConfirmedEdges redis_key 入图确认态门（规格 §5.3，与
// enum/database 同款）：draft 行不入图（无 USES/REFERENCES/DEFINES 边）；
// confirm 后 DEFINES(repo→redis_key) 落边且 legacy USES(repo→redis_key) 保留。
func TestGraphRedisKeyConfirmedEdges(t *testing.T) {
	s, st, _, _ := designTestApp(t)
	repoID := designRepo(t, st)

	draft := &model.RedisKeyDesign{RepoID: repoID, KeyPattern: "order:{id}:status", Source: "ai"}
	action, err := st.UpsertDesignDraft(store.DesignKindRedisKey, draft)
	if err != nil || action != store.UpsertActionCreated {
		t.Fatalf("UpsertDesignDraft = %q, %v（期望 created）", action, err)
	}
	s.G.Refresh()
	if graphHasDesign(s, repoID, draft.ID, "redis_key") {
		t.Fatal("draft 阶段 redis_key 不应入图（无任何边）")
	}

	if err := st.ConfirmDesign(store.DesignKindRedisKey, draft.ID); err != nil {
		t.Fatal(err)
	}
	s.G.Refresh()
	if !graphHasDesign(s, repoID, draft.ID, "redis_key") {
		t.Fatal("confirm 后 redis_key 应入图")
	}
	if !s.G.HasEdge(graph.Key("repo", repoID), graph.Key("redis_key", draft.ID), graph.LDefines) {
		t.Fatal("confirm 后应有 DEFINES(repo→redis_key) 边（规格 §5.3）")
	}
	if !s.G.HasEdge(graph.Key("repo", repoID), graph.Key("redis_key", draft.ID), graph.LUses) {
		t.Fatal("legacy USES(repo→redis_key) 边应保留")
	}
}

// TestDesignMenusSeeded 菜单/矩阵 seed：enum-designs / database-designs 在
// registry（英文 label、main 组、启用），Seed 幂等；写侧矩阵与 redis_keys
// 完全同款（development/admin 允许、product/testing 拒绝）。
func TestDesignMenusSeeded(t *testing.T) {
	dir := t.TempDir()
	st, err := store.OpenPlain(dir+"/menus.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	for i := 0; i < 2; i++ {
		if err := st.Seed(); err != nil {
			t.Fatalf("Seed #%d: %v", i+1, err)
		}
	}
	menus, err := st.ListMenuRegistry()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]struct{ Label, Group string }{
		"enum-designs":     {"Enum Designs", "main"},
		"database-designs": {"Database Designs", "main"},
	}
	counts := map[string]int{}
	for _, m := range menus {
		counts[m.Key]++
	}
	rows := map[string]model.MenuRegistry{}
	for _, m := range menus {
		rows[m.Key] = m
	}
	for key, w := range want {
		if counts[key] != 1 {
			t.Errorf("菜单 %s 出现 %d 次（Seed 应幂等）", key, counts[key])
			continue
		}
		r := rows[key]
		if r.Label != w.Label || r.Group != w.Group || !r.Enabled {
			t.Errorf("菜单 %s = {Label:%s Group:%s Enabled:%v}, want {%s %s true}",
				key, r.Label, r.Group, r.Enabled, w.Label, w.Group)
		}
	}
	matrix, err := st.ListMatrix()
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, e := range matrix {
		have[e.Role+"|"+e.Action] = e.Allowed
	}
	for _, c := range []struct {
		key  string
		want bool
	}{
		{"development|entity:write", true},
		{"admin|entity:write", true},
		{"product|entity:write", false},
		{"testing|entity:write", false},
	} {
		if got, ok := have[c.key]; !ok || got != c.want {
			t.Errorf("矩阵 %s = %v(ok=%v), want %v", c.key, got, ok, c.want)
		}
	}
}
