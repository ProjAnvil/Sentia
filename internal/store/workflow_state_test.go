// workflow_state_test.go：SPEC-AE Phase 0 硬依赖配套的 store 层测试——
// B-12 主动暂停状态机（PauseRun）、A6-2/A6-4 模板版本化与 run 记录/指定版本
// pin、GET /gates/pending 聚合（ListPendingGateNodes）、audit keyset 分页
// （ListAudit BeforeID）。建库方式与 agent_state_test.go 同理（不走 store.Open，
// 测试二进制里 vec0 迁移不可用）。
package store

import (
	"strings"
	"testing"

	_ "github.com/ncruces/go-sqlite3/driver" // 注册 sqlite3 驱动
	_ "github.com/ncruces/go-sqlite3/embed"  // 内嵌 SQLite WASM 二进制
	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"sentia/internal/model"
)

// openWorkflowStore 建临时库并 AutoMigrate 本文件测试前置表。
func openWorkflowStore(t *testing.T) *Store {
	t.Helper()
	db, err := gorm.Open(gormlite.Open(t.TempDir()+"/workflow.db"), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Project{}, &model.Feature{}, &model.AuditLog{},
		&model.Template{}, &model.WorkflowRun{}, &model.WorkflowNode{}); err != nil {
		t.Fatal(err)
	}
	return &Store{db: db}
}

// seedTemplates 建一套 spec/plan 模板（spec 出两个版本，plan 一个），返回无 error。
func seedTemplates(t *testing.T, s *Store) {
	t.Helper()
	if err := s.CreateTemplate("spec-默认", "spec", "spec-v1-内容", true, 100); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateTemplate("spec-默认", "spec", "spec-v2-内容", true, 100); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateTemplate("plan-默认", "plan", "plan-v1-内容", true, 100); err != nil {
		t.Fatal(err)
	}
}

// TestPauseRunStateMachine B-12 主动暂停状态机：running/waiting_gate → paused
// 可达；已暂停/终态拒绝（条件更新守卫）；不存在的 run 报 ErrNotFound。
func TestPauseRunStateMachine(t *testing.T) {
	s := openWorkflowStore(t)
	f := mustFeature(t, s, "pause-feature", "planned")
	run, err := s.CreateRun(f.ID, 0, "tester")
	if err != nil {
		t.Fatal(err)
	}

	// running → paused。
	if err := s.PauseRun(run.ID); err != nil {
		t.Fatalf("running 应可暂停: %v", err)
	}
	got, _ := s.GetRun(run.ID)
	if got.Status != "paused" {
		t.Fatalf("暂停后 status = %q, want paused", got.Status)
	}

	// 已 paused：再次暂停拒绝。
	if err := s.PauseRun(run.ID); err == nil || !strings.Contains(err.Error(), "可暂停") {
		t.Fatalf("已暂停的 run 再暂停应报错, got %v", err)
	}

	// waiting_gate → paused 同样可达。
	if err := s.SetRunStatus(run.ID, "waiting_gate", "B4"); err != nil {
		t.Fatal(err)
	}
	if err := s.PauseRun(run.ID); err != nil {
		t.Fatalf("waiting_gate 应可暂停: %v", err)
	}

	// 终态 done：拒绝。
	if err := s.SetRunStatus(run.ID, "done", "B8"); err != nil {
		t.Fatal(err)
	}
	if err := s.PauseRun(run.ID); err == nil || !strings.Contains(err.Error(), "可暂停") {
		t.Fatalf("终态 run 暂停应报错, got %v", err)
	}

	// 不存在：ErrNotFound。
	if err := s.PauseRun(9999); err == nil {
		t.Fatal("暂停不存在的 run 应报错")
	}
}

// TestCreateRunRecordsTemplatePins A6-4：run 创建即冻结所用模板版本 pin（回溯
// "当时用了哪个版本"）；分支 run 继承父 pin；SetRunTemplatePins 显式覆盖。
func TestCreateRunRecordsTemplatePins(t *testing.T) {
	s := openWorkflowStore(t)
	seedTemplates(t, s)
	f := mustFeature(t, s, "pin-feature", "planned")

	run, err := s.CreateRun(f.ID, 0, "tester")
	if err != nil {
		t.Fatal(err)
	}
	pins := s.RunTemplatePins(run.ID)
	if got := pins["spec"]; got.Name != "spec-默认" || got.Version != 2 {
		t.Fatalf("spec pin = %+v, want {spec-默认 2}（当前默认版本）", got)
	}
	if got := pins["plan"]; got.Name != "plan-默认" || got.Version != 1 {
		t.Fatalf("plan pin = %+v, want {plan-默认 1}", got)
	}
	if _, ok := pins["testcase"]; ok {
		t.Fatalf("未建 testcase 模板时不应有该 pin, got %v", pins)
	}

	// 冻结语义：此后再发新版模板，既有 run 的 pin 不漂移。
	if err := s.CreateTemplate("spec-默认", "spec", "spec-v3-内容", true, 100); err != nil {
		t.Fatal(err)
	}
	if got := s.RunTemplatePins(run.ID)["spec"]; got.Version != 2 {
		t.Fatalf("run pin 应冻结在创建时版本, got v%d", got.Version)
	}

	// 分支 run 继承父 pin。
	branch, err := s.CreateRun(f.ID, run.ID, "tester")
	if err != nil {
		t.Fatal(err)
	}
	if got := s.RunTemplatePins(branch.ID)["spec"]; got.Name != "spec-默认" || got.Version != 2 {
		t.Fatalf("分支 run 应继承父 run pin, got %+v", got)
	}

	// 显式指定版本（start run 的 template_versions 覆盖路径）。
	if err := s.SetRunTemplatePins(run.ID, map[string]model.TplPin{
		"spec": {Name: "spec-默认", Version: 1},
	}); err != nil {
		t.Fatal(err)
	}
	if got := s.RunTemplatePins(run.ID)["spec"]; got.Version != 1 {
		t.Fatalf("显式指定后 spec pin = %+v, want v1", got)
	}
	// 指定的历史版本可按 name+version 取回原文（不可变回放）。
	tpl, err := s.TemplateByNameVersion("spec-默认", 1)
	if err != nil || tpl.Content != "spec-v1-内容" {
		t.Fatalf("TemplateByNameVersion 历史版本回放失败: %+v %v", tpl, err)
	}
}

// TestUpdateTemplateVersioning A6-2 PUT 语义：内容变更产生新版本且旧版本不可变；
// 内容不变仅原位更新元数据（不新增版本）；非法灰度值拒绝。
func TestUpdateTemplateVersioning(t *testing.T) {
	s := openWorkflowStore(t)
	if err := s.CreateTemplate("spec-默认", "spec", "spec-v1-内容", true, 100); err != nil {
		t.Fatal(err)
	}
	list, _ := s.ListTemplates("spec")
	if len(list) != 1 {
		t.Fatalf("前置: 应只有 v1, got %d 行", len(list))
	}
	v1 := list[0]

	// 内容变更 → v2；v1 原样保留（不可变）。
	next, err := s.UpdateTemplate(v1.ID, "", "spec-v2-内容", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if next.Version != 2 || next.Content != "spec-v2-内容" {
		t.Fatalf("内容变更应产生新版本: %+v", next)
	}
	old, err := s.GetTemplate(v1.ID)
	if err != nil || old.Content != "spec-v1-内容" || old.Version != 1 {
		t.Fatalf("历史版本应不可变: %+v %v", old, err)
	}
	if n := len(s.mustCountTemplates()); n != 2 {
		t.Fatalf("内容变更后应有 2 个版本, got %d", n)
	}

	// 元数据原位更新（nil 保持现值）：不新增版本。
	ro := 50
	meta, err := s.UpdateTemplate(next.ID, "spec-改名", "", nil, &ro)
	if err != nil {
		t.Fatal(err)
	}
	if meta.Version != 2 || meta.Name != "spec-改名" || meta.Rollout != 50 {
		t.Fatalf("元数据更新结果不符: %+v", meta)
	}
	if meta.ID != next.ID {
		t.Fatalf("内容未变应在原行更新, id %d != %d", meta.ID, next.ID)
	}
	if n := len(s.mustCountTemplates()); n != 2 {
		t.Fatalf("元数据更新不应新增版本, got %d", n)
	}

	// 非法灰度值拒绝。
	bad := 101
	if _, err := s.UpdateTemplate(next.ID, "", "", nil, &bad); err == nil {
		t.Fatal("灰度 101 应拒绝")
	}
	// 不存在的模板。
	if _, err := s.UpdateTemplate(9999, "", "x", nil, nil); err != ErrNotFound {
		t.Fatalf("更新不存在的模板应报 ErrNotFound, got %v", err)
	}
}

// mustCountTemplates 计数辅助（错误即 fail）。
func (s *Store) mustCountTemplates() []model.Template {
	list, err := s.ListTemplates("")
	if err != nil {
		panic(err)
	}
	return list
}

// TestListPendingGateNodes GET /gates/pending 聚合：仅节点 waiting_gate 且 run
// 处于 waiting_gate 的 gate 入列（主动暂停的 run 不进待办），带 feature 标题。
func TestListPendingGateNodes(t *testing.T) {
	s := openWorkflowStore(t)
	f := mustFeature(t, s, "gate-feature", "specified")
	run, err := s.CreateRun(f.ID, 0, "tester")
	if err != nil {
		t.Fatal(err)
	}

	// 前置：无 waiting_gate 节点 → 空。
	if rows, _ := s.ListPendingGateNodes(); len(rows) != 0 {
		t.Fatalf("无等待 gate 时应返回空, got %d 行", len(rows))
	}

	// 节点 B4 进入 waiting_gate、run 同步 → 1 行，字段齐。
	if _, err := s.SetNodeStatus(run.ID, "B4", "waiting_gate", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRunStatus(run.ID, "waiting_gate", "B4"); err != nil {
		t.Fatal(err)
	}
	rows, err := s.ListPendingGateNodes()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("应聚到 1 条待办 gate, got %d", len(rows))
	}
	g := rows[0]
	if g.RunID != run.ID || g.NodeID != "B4" || g.FeatureID != f.ID ||
		g.FeatureTitle != "gate-feature" || g.GateRole != "architect" {
		t.Fatalf("聚合行字段不符: %+v", g)
	}

	// run 被主动暂停（B-12）→ 不再进待办。
	if err := s.PauseRun(run.ID); err != nil {
		t.Fatal(err)
	}
	if rows, _ := s.ListPendingGateNodes(); len(rows) != 0 {
		t.Fatalf("暂停 run 的 gate 不应进待办, got %d 行", len(rows))
	}
}

// TestListAuditBeforeID keyset 分页：BeforeID>0 只取更早批次；不传（0）行为不变。
func TestListAuditBeforeID(t *testing.T) {
	s := openWorkflowStore(t)
	for i := 0; i < 5; i++ {
		s.Audit(1, "tester", "test.action", "feature", int64(i+1), "")
	}
	full, err := s.ListAudit(AuditFilter{Limit: 100})
	if err != nil || len(full) != 5 {
		t.Fatalf("前置: 全量 5 条, got %d %v", len(full), err)
	}
	// 无 BeforeID：最新 3 条，id 倒序。
	b1, _ := s.ListAudit(AuditFilter{Limit: 3})
	if len(b1) != 3 || b1[0].ID != full[0].ID || b1[2].ID != full[2].ID {
		t.Fatalf("首屏批次不符: %v", b1)
	}
	// BeforeID=首屏最旧 id → 取更早的 2 条，无重叠。
	b2, _ := s.ListAudit(AuditFilter{Limit: 3, BeforeID: b1[2].ID})
	if len(b2) != 2 || b2[0].ID != full[3].ID || b2[1].ID != full[4].ID {
		t.Fatalf("翻页批次不符: %v", b2)
	}
	// 翻到头：再往前为空。
	b3, _ := s.ListAudit(AuditFilter{Limit: 3, BeforeID: full[4].ID})
	if len(b3) != 0 {
		t.Fatalf("更早批次应为空, got %d", len(b3))
	}
}
