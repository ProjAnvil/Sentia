// engine_test.go：B 链分片（物料关联规格 §9.4 c–g）的 engine 层测试——
// B4 分片生成与惰性迁移、B5 plan 分片、B6 用例双填、B7 bySysReq 聚合、
// 驳回分片重跑、RejectTarget 编码解析。store 用 OpenPlain（测试二进制无
// vec0 模块，向量索引跳过）；LLM 用不可用桩走规则降级路径。
package workflow

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"sentia/internal/llm"
	"sentia/internal/model"
	"sentia/internal/store"
)

// noopLLM 不可用 provider：Available()=false，B 链各步走规则降级。
type noopLLM struct{}

func (noopLLM) Available() bool { return false }
func (noopLLM) Complete(context.Context, string, string) (string, error) {
	return "", llm.ErrUnavailable
}
func (noopLLM) Stream(context.Context, string, string) (<-chan string, <-chan error) {
	return nil, nil
}
func (noopLLM) Structured(context.Context, string, string, map[string]any) (json.RawMessage, error) {
	return nil, llm.ErrUnavailable
}
func (noopLLM) WithTools(context.Context, string, string, []llm.Tool) (string, error) {
	return "", llm.ErrUnavailable
}

// newEngine 建带完整迁移（除 vec0）与种子模板的 engine。
func newEngine(t *testing.T) (*Engine, *store.Store) {
	t.Helper()
	st, err := store.OpenPlain(t.TempDir()+"/wf.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	return New(st, noopLLM{}), st
}

// wfFixture 建项目 + 两个 repo + 一个 feature（一个条目挂两个 repo），
// 返回 feature 与两个 repo。attach=true 时建条目挂靠（默认拆分的输入）。
func wfFixture(t *testing.T, st *store.Store, title string, attach bool) (*model.Feature, *model.Repo, *model.Repo) {
	t.Helper()
	p := &model.Project{Name: "proj"}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	r1 := &model.Repo{ProjectID: p.ID, Name: "order-svc", URL: "git@example:order.git"}
	r2 := &model.Repo{ProjectID: p.ID, Name: "pay-svc", URL: "git@example:pay.git"}
	if err := st.CreateRepo(r1, ""); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateRepo(r2, ""); err != nil {
		t.Fatal(err)
	}
	f := &model.Feature{ProjectID: p.ID, Title: title, Description: title + " 描述"}
	if err := st.CreateFeature(f); err != nil {
		t.Fatal(err)
	}
	if attach {
		if err := st.ReplaceRequirements(f.ID, []model.Requirement{{Title: "下单", Description: "创建订单并扣减库存"}}); err != nil {
			t.Fatal(err)
		}
		reqs, err := st.ListRequirements(f.ID)
		if err != nil || len(reqs) != 1 {
			t.Fatalf("前置: 条目化应产 1 条, got %d %v", len(reqs), err)
		}
		if err := st.SetRequirementRepos(reqs[0].ID, []model.RequirementRepo{
			{RepoID: r1.ID, Reason: "test"}, {RepoID: r2.ID, Reason: "test"},
		}); err != nil {
			t.Fatal(err)
		}
	}
	return f, r1, r2
}

// mustRun 建主干 run（templateFor 的 pin 来源）。
func mustRun(t *testing.T, st *store.Store, featureID int64) *model.WorkflowRun {
	t.Helper()
	run, err := st.CreateRun(featureID, 0, "tester")
	if err != nil {
		t.Fatal(err)
	}
	return run
}

// TestB4ShardedSpecGenerationLazyMigration 规格 §9.4 c/h：feature 进入 B4 无
// 系统需求时触发默认拆分（幂等复用 P0 生成器），逐分片生成 spec（每系统需求
// 一份文档，version 分片内递增）；产出快照为分片清单。
func TestB4ShardedSpecGenerationLazyMigration(t *testing.T) {
	e, st := newEngine(t)
	f, _, _ := wfFixture(t, st, "下单优化", true)
	run := mustRun(t, st, f.ID)

	out, err := e.b4Spec(context.Background(), f.ID, run.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if sharded, _ := out["sharded"].(bool); !sharded {
		t.Fatalf("有挂靠的 feature 应走分片路径: %+v", out)
	}
	specs, _ := out["specs"].([]map[string]any)
	if len(specs) != 2 {
		t.Fatalf("两个 repo 的默认拆分应产 2 个分片, got %d (%+v)", len(specs), out)
	}
	for _, sp := range specs {
		if sp["system_requirement_id"].(int64) <= 0 || sp["repo_id"].(int64) <= 0 {
			t.Fatalf("分片清单应带 system_requirement_id/repo_id: %+v", sp)
		}
		if sp["spec_version"].(int) != 1 {
			t.Fatalf("首版分片应为 v1: %+v", sp)
		}
	}

	// 落库核对：2 行分片 spec，各挂系统需求；内容含分片标题（模板渲染）。
	list, err := st.ListSpecs(f.ID, 0)
	if err != nil || len(list) != 2 {
		t.Fatalf("specs 表应有 2 行分片, got %d %v", len(list), err)
	}
	for _, row := range list {
		if row.SystemRequirementID <= 0 || !strings.Contains(row.Content, row.Title) {
			t.Fatalf("分片行应挂系统需求且渲染分片标题: %+v", row)
		}
	}

	// 重跑 B4（全量）：每分片 version 递增为 2。
	out, err = e.b4Spec(context.Background(), f.ID, run.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, sp := range out["specs"].([]map[string]any) {
		if sp["spec_version"].(int) != 2 {
			t.Fatalf("重跑后分片应在系统需求内递增为 v2: %+v", sp)
		}
	}
	// 系统需求不重复建（幂等）。
	srs, _ := st.ListSystemRequirements(f.ID)
	if len(srs) != 2 {
		t.Fatalf("惰性迁移应幂等，系统需求仍 2 条, got %d", len(srs))
	}
}

// TestB4FocusShardRerun 规格 §9.4 c：驳回指定分片（B4:SRn）重跑只重生该分片，
// 其余分片版本不动。
func TestB4FocusShardRerun(t *testing.T) {
	e, st := newEngine(t)
	f, _, _ := wfFixture(t, st, "下单优化", true)
	run := mustRun(t, st, f.ID)
	if _, err := e.b4Spec(context.Background(), f.ID, run.ID, 0); err != nil {
		t.Fatal(err)
	}
	srs, _ := st.ListSystemRequirements(f.ID)
	sr1, sr2 := srs[0].ID, srs[1].ID

	out, err := e.b4Spec(context.Background(), f.ID, run.ID, sr1)
	if err != nil {
		t.Fatal(err)
	}
	specs := out["specs"].([]map[string]any)
	if len(specs) != 1 || specs[0]["system_requirement_id"].(int64) != sr1 {
		t.Fatalf("焦点重跑应只产 sr1 分片: %+v", specs)
	}
	l1, _ := st.ListSpecs(f.ID, sr1)
	l2, _ := st.ListSpecs(f.ID, sr2)
	if len(l1) != 2 || l1[0].Version != 2 {
		t.Fatalf("sr1 应重生到 v2: %+v", l1)
	}
	if len(l2) != 1 || l2[0].Version != 1 {
		t.Fatalf("sr2 应保持 v1 不动: %+v", l2)
	}

	// 焦点不属于该 feature → 报错。
	if _, err := e.b4Spec(context.Background(), f.ID, run.ID, 9999); err == nil {
		t.Fatal("非本 feature 的分片焦点应报错")
	}
}

// TestB4LegacyPaths 规格 §9.4 c/h：已过 B8（released）的 feature 永不迁移；
// 空挂靠 feature 无从拆分 → 回退 legacy feature 级全量文档（system_requirement_id
// 为 NULL 组，行为与分片前一致）。
func TestB4LegacyPaths(t *testing.T) {
	e, st := newEngine(t)
	ctx := context.Background()

	// 已过 B8：推进到 released 后不触发默认拆分。
	fDone, _, _ := wfFixture(t, st, "历史 feature", true)
	for _, to := range []string{"specified", "planned", "in_test", "accepted", "released"} {
		if err := st.AdvanceFeature(fDone.ID, to, "tester", 1); err != nil {
			t.Fatalf("推进 %s: %v", to, err)
		}
	}
	run := mustRun(t, st, fDone.ID)
	out, err := e.b4Spec(ctx, fDone.ID, run.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if sharded, _ := out["sharded"].(bool); sharded {
		t.Fatalf("released feature 不应迁移分片: %+v", out)
	}
	if srs, _ := st.ListSystemRequirements(fDone.ID); len(srs) != 0 {
		t.Fatalf("released feature 永不建系统需求, got %d", len(srs))
	}
	list, _ := st.ListSpecs(fDone.ID, 0)
	if len(list) != 1 || list[0].SystemRequirementID != 0 {
		t.Fatalf("released feature 的 spec 应为 legacy NULL 行: %+v", list)
	}

	// 空挂靠：默认拆分无可生成 → legacy 路径。
	fEmpty, _, _ := wfFixture(t, st, "空挂靠", true)
	// 清空挂靠（保留条目）
	reqs, _ := st.ListRequirements(fEmpty.ID)
	if err := st.SetRequirementRepos(reqs[0].ID, nil); err != nil {
		t.Fatal(err)
	}
	run2 := mustRun(t, st, fEmpty.ID)
	out2, err := e.b4Spec(ctx, fEmpty.ID, run2.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if sharded, _ := out2["sharded"].(bool); sharded {
		t.Fatalf("空挂靠应回退 legacy: %+v", out2)
	}
	if out2["spec_version"].(int) != 1 {
		t.Fatalf("legacy spec 应 v1: %+v", out2)
	}
}

// TestB6ShardedDualFill 规格 §9.4 e：有系统需求的 feature 按分片出用例，
// system_requirement_id 与 requirement_id 双填溯源（无条目溯源的分片 req=0）；
// 老feature 无系统需求回退条目级（system_requirement_id=0）。
func TestB6ShardedDualFill(t *testing.T) {
	e, st := newEngine(t)
	ctx := context.Background()

	// 分片 feature：默认拆分 2 分片（同一条目溯源）+ 手工补 1 条无溯源分片。
	f, _, _ := wfFixture(t, st, "下单优化", true)
	if _, err := st.GenerateDefaultSystemRequirements(f.ID, "tester"); err != nil {
		t.Fatal(err)
	}
	reqs, _ := st.ListRequirements(f.ID)
	srs, _ := st.ListSystemRequirements(f.ID)
	if err := st.CreateSystemRequirement(&model.SystemRequirement{
		FeatureID: f.ID, RepoID: srs[0].RepoID, RequirementID: 0, Title: "幂等消费", Description: "MQ 重复消息幂等",
	}); err != nil {
		t.Fatal(err)
	}
	run := mustRun(t, st, f.ID)
	if _, err := e.b6TestCases(ctx, f.ID, run.ID); err != nil {
		t.Fatal(err)
	}
	cases, err := st.ListTestCases(f.ID, 0)
	if err != nil || len(cases) == 0 {
		t.Fatalf("分片 feature 应产出用例, got %d %v", len(cases), err)
	}
	bySR := map[int64][]model.TestCase{}
	for _, c := range cases {
		if c.SystemRequirementID == 0 {
			t.Fatalf("分片用例必须挂 system_requirement_id: %+v", c)
		}
		bySR[c.SystemRequirementID] = append(bySR[c.SystemRequirementID], c)
	}
	if len(bySR) != 3 {
		t.Fatalf("应覆盖 3 个分片, got %d", len(bySR))
	}
	// 双填溯源：默认拆分的分片 req=条目；无溯源分片 req=0。
	srsAll, _ := st.ListSystemRequirements(f.ID)
	var manualSR int64
	for _, sr := range srsAll {
		if sr.RequirementID == 0 {
			manualSR = sr.ID
		}
	}
	if manualSR == 0 {
		t.Fatal("前置: 应有一条无溯源的手工分片")
	}
	for _, sr := range srs {
		for _, c := range bySR[sr.ID] {
			if c.RequirementID != reqs[0].ID {
				t.Fatalf("有溯源分片的用例应双填 requirement_id: %+v", c)
			}
		}
	}
	for _, c := range bySR[manualSR] {
		if c.RequirementID != 0 {
			t.Fatalf("无溯源分片的用例 requirement_id 应为 0: %+v", c)
		}
	}

	// legacy feature：无系统需求 → 条目级，SystemRequirementID=0。
	f2, _, _ := wfFixture(t, st, "老 feature", true)
	run2 := mustRun(t, st, f2.ID)
	if _, err := e.b6TestCases(ctx, f2.ID, run2.ID); err != nil {
		t.Fatal(err)
	}
	cases2, _ := st.ListTestCases(f2.ID, 0)
	if len(cases2) == 0 {
		t.Fatal("legacy feature 应有条目级用例")
	}
	for _, c := range cases2 {
		if c.SystemRequirementID != 0 || c.RequirementID == 0 {
			t.Fatalf("legacy 用例应只挂条目: %+v", c)
		}
	}
}

// TestB7BySysReqAggregation 规格 §9.4 f：聚合键 byReq→bySysReq，矩阵一级行
// = 系统需求（按 repo 分组），向上汇总条目一级；无分片用例的 SR 计未覆盖；
// 无系统需求的老 feature 回退 byReq 兼容。
func TestB7BySysReqAggregation(t *testing.T) {
	e, st := newEngine(t)
	ctx := context.Background()

	f, r1, _ := wfFixture(t, st, "下单优化", true)
	if _, err := st.GenerateDefaultSystemRequirements(f.ID, "tester"); err != nil {
		t.Fatal(err)
	}
	// 手工补一条分片，其用例在 B6 后删除 → uncovered。
	if err := st.CreateSystemRequirement(&model.SystemRequirement{
		FeatureID: f.ID, RepoID: r1.ID, Title: "对账任务", Description: "日终对账",
	}); err != nil {
		t.Fatal(err)
	}
	run := mustRun(t, st, f.ID)
	if _, err := e.b6TestCases(ctx, f.ID, run.ID); err != nil {
		t.Fatal(err)
	}
	srs, _ := st.ListSystemRequirements(f.ID)
	var reconcileSR int64
	for _, sr := range srs {
		if sr.Title == "对账任务" {
			reconcileSR = sr.ID
		}
	}
	all, _ := st.ListTestCases(f.ID, 0)
	for _, c := range all {
		if c.SystemRequirementID == reconcileSR {
			if err := st.DeleteTestCase(c.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	out, err := e.b7Acceptance(ctx, f.ID)
	if err != nil {
		t.Fatal(err)
	}
	if out["uncovered"].(int) != 1 {
		t.Fatalf("无用例分片应计未覆盖, got %+v", out)
	}
	if out["system_requirement_count"].(int) != 3 {
		t.Fatalf("应统计 3 个系统需求, got %+v", out)
	}
	report, err := st.LatestAcceptanceReport(f.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"微服务 order-svc", "微服务 pay-svc", "对账任务", "需求条目汇总", "未覆盖系统需求数：1"} {
		if !strings.Contains(report, want) {
			t.Fatalf("分片矩阵应含 %q:\n%s", want, report)
		}
	}

	// legacy 回退：无系统需求 → byReq 矩阵。
	f2, _, _ := wfFixture(t, st, "老 feature", true)
	run2 := mustRun(t, st, f2.ID)
	if _, err := e.b6TestCases(ctx, f2.ID, run2.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.b7Acceptance(ctx, f2.ID); err != nil {
		t.Fatal(err)
	}
	report2, _ := st.LatestAcceptanceReport(f2.ID)
	if !strings.Contains(report2, "需求 × 用例矩阵") || strings.Contains(report2, "系统需求 × 用例矩阵") {
		t.Fatalf("legacy feature 应回退 byReq 矩阵:\n%s", report2)
	}
	if !strings.Contains(report2, "下单") {
		t.Fatalf("legacy 矩阵应含条目标题:\n%s", report2)
	}
}

// TestB5ShardedPlans 规格 §9.4 g：B5 与 B4 对称分片——每系统需求一份 plan
//（引用该分片 spec），version 分片内递增；legacy feature 单文档路径不变。
func TestB5ShardedPlans(t *testing.T) {
	e, st := newEngine(t)
	ctx := context.Background()

	f, _, _ := wfFixture(t, st, "下单优化", true)
	run := mustRun(t, st, f.ID)
	if _, err := e.b4Spec(ctx, f.ID, run.ID, 0); err != nil {
		t.Fatal(err)
	}
	out, err := e.b5Plan(ctx, f.ID, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if sharded, _ := out["sharded"].(bool); !sharded {
		t.Fatalf("分片 feature 的 plan 应分片: %+v", out)
	}
	plans := out["plans"].([]map[string]any)
	if len(plans) != 2 {
		t.Fatalf("应产 2 份分片 plan, got %d", len(plans))
	}
	srs, _ := st.ListSystemRequirements(f.ID)
	for _, sr := range srs {
		p, err := st.LatestPlan(f.ID, sr.ID)
		if err != nil || p == "" {
			t.Fatalf("分片 plan 应可按系统需求取回: %+v %v", sr, err)
		}
	}

	// legacy：无系统需求 → feature 级单 plan（NULL 组）。
	f2, _, _ := wfFixture(t, st, "老 feature", false)
	run2 := mustRun(t, st, f2.ID)
	e.b4Spec(ctx, f2.ID, run2.ID, 0) // 先产 spec（legacy 路径）
	out2, err := e.b5Plan(ctx, f2.ID, run2.ID)
	if err != nil {
		t.Fatal(err)
	}
	if sharded, _ := out2["sharded"].(bool); sharded {
		t.Fatalf("legacy feature 的 plan 不应分片: %+v", out2)
	}
	if out2["plan_version"].(int) != 1 {
		t.Fatalf("legacy plan 应 v1: %+v", out2)
	}
}

// TestParseRejectTarget 规格 §9.4 c：驳回目标编码解析（旧编码兼容）。
func TestParseRejectTarget(t *testing.T) {
	cases := []struct {
		in   string
		node string
		sr   int64
	}{
		{"B6", "B6", 0},
		{" b4 ", "B4", 0},
		{"B4:SR123", "B4", 123},
		{"b4:sr9", "B4", 9},
		{"B4:SRabc", "B4", 0}, // 非法分片后缀按纯节点
		{"B4:SR0", "B4", 0},   // 0 视为无焦点
		{"B3:SR5", "B3", 5},   // 编码通用，焦点仅 B4 消费
		{"", "", 0},
	}
	for _, c := range cases {
		node, sr := model.ParseRejectTarget(c.in)
		if node != c.node || sr != c.sr {
			t.Fatalf("ParseRejectTarget(%q) = (%q,%d), want (%q,%d)", c.in, node, sr, c.node, c.sr)
		}
	}
}

// TestGateFlowFreezesShards 规格 §9.4 b/c：整链冒烟——run 经 Resume 逐 gate
// 推进到 B4（分片生成），ConfirmGate(B4) 逐分片冻结；驳回带分片目标（B4:SRn）
// 后 Resume 只重生该分片。覆盖 Interrupt 挂起与回跳机制在新粒度下的兼容。
func TestGateFlowFreezesShards(t *testing.T) {
	e, st := newEngine(t)
	ctx := context.Background()
	f, _, _ := wfFixture(t, st, "下单优化", true)
	run := mustRun(t, st, f.ID)

	// B1→B4：逐 gate 确认推进，挂起在 B4 gate（分片 spec 已产出）。
	if err := e.Resume(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	for _, nodeID := range []string{"B1", "B2", "B3"} {
		if node, err := st.GetNode(run.ID, nodeID); err != nil || node.Status != "waiting_gate" {
			t.Fatalf("run 应依次挂起，%s 状态异常: %+v %v", nodeID, node, err)
		}
		if err := e.ConfirmGate(ctx, run.ID, nodeID, "通过", "tester", 1); err != nil {
			t.Fatalf("确认 %s: %v", nodeID, err)
		}
	}
	node, err := st.GetNode(run.ID, "B4")
	if err != nil || node.Status != "waiting_gate" {
		t.Fatalf("run 应挂起在 B4 gate: %+v %v", node, err)
	}
	list, _ := st.ListSpecs(f.ID, 0)
	if len(list) != 2 {
		t.Fatalf("B4 应产 2 个分片, got %d", len(list))
	}
	for _, row := range list {
		if row.Frozen {
			t.Fatalf("gate 通过前分片不应冻结: %+v", row)
		}
	}

	// B4 gate 通过 → 逐分片冻结最新版。
	if err := e.ConfirmGate(ctx, run.ID, "B4", "通过", "架构师", 1); err != nil {
		t.Fatal(err)
	}
	list, _ = st.ListSpecs(f.ID, 0)
	for _, row := range list {
		if !row.Frozen {
			t.Fatalf("gate 通过后分片最新版应冻结: %+v", row)
		}
	}
	// ConfirmGate 内部继续 Resume → B5 分片 plan 产出并挂起在 B5 gate。
	if node, _ := st.GetNode(run.ID, "B5"); node.Status != "waiting_gate" {
		t.Fatalf("B4 通过后应继续到 B5 gate: %+v", node)
	}
	srs, _ := st.ListSystemRequirements(f.ID)
	for _, sr := range srs {
		if p, err := st.LatestPlan(f.ID, sr.ID); err != nil || p == "" {
			t.Fatalf("B5 应产分片 plan: sr=%d %v", sr.ID, err)
		}
	}

	// B5 gate 驳回至分片目标 B4:SRn（分片焦点编码经 store→engine 透传）。
	var focusSR int64
	for _, sr := range srs {
		focusSR = sr.ID // 取任一分片做焦点
		break
	}
	if err := e.RejectGate(run.ID, "B5", "驳回重审", "B4:SR"+strconv.FormatInt(focusSR, 10), "架构师", 1); err != nil {
		t.Fatal(err)
	}
	if err := e.Resume(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	// 回跳后 B4 重跑（只重生焦点分片 → 该分片 v2，另一分片保持 v1）并再次
	// 挂起 B4 gate；确认后 B5 重跑，再次挂起 B5 gate。
	if node, _ := st.GetNode(run.ID, "B4"); node.Status != "waiting_gate" {
		t.Fatalf("回跳后应先挂起 B4 gate: %+v", node)
	}
	list, _ = st.ListSpecs(f.ID, 0)
	bySR := map[int64][]store.SpecVersion{}
	for _, row := range list {
		bySR[row.SystemRequirementID] = append(bySR[row.SystemRequirementID], row)
	}
	if len(bySR[focusSR]) != 2 {
		t.Fatalf("焦点分片应重生到 v2: %+v", bySR[focusSR])
	}
	for srID, rows := range bySR {
		if srID != focusSR && len(rows) != 1 {
			t.Fatalf("非焦点分片应保持 v1: %+v", rows)
		}
	}
	if err := e.ConfirmGate(ctx, run.ID, "B4", "复审通过", "架构师", 1); err != nil {
		t.Fatal(err)
	}
	if node, _ := st.GetNode(run.ID, "B5"); node.Status != "waiting_gate" {
		t.Fatalf("复审通过后 B5 应重跑并挂起: %+v", node)
	}
}
