// engine_test.go: engine-layer tests for the B-chain sharding (material association spec §9.4 c–g)
// — B4 shard generation with lazy migration, B5 plan shards, B6 test-case dual-fill, B7 bySysReq aggregation,
// shard re-run on rejection, and RejectTarget encoding parsing. The store uses OpenPlain (the test binary has no
// vec0 module, so the vector index is skipped); the LLM uses an unavailable stub to exercise the rule-based degradation path.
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

// noopLLM: an unavailable provider: Available()=false, so every B-chain step takes rule-based degradation.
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

// newEngine builds an engine with the full migration set (except vec0) and seeded templates.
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

// wfFixture creates a project + two repos + one feature (one entry attached to two repos),
// returning the feature and both repos. attach=true creates the entry attachment (the input of default splitting).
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

// mustRun creates the trunk run (the pin source for templateFor).
func mustRun(t *testing.T, st *store.Store, featureID int64) *model.WorkflowRun {
	t.Helper()
	run, err := st.CreateRun(featureID, 0, "tester")
	if err != nil {
		t.Fatal(err)
	}
	return run
}

// TestB4ShardedSpecGenerationLazyMigration spec §9.4 c/h: a feature entering B4 with no
// system requirements triggers default splitting (idempotent, reusing the P0 generator) and generates specs shard by shard (one document per
// system requirement, version incrementing within the shard); the produced snapshot is a shard list.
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

	// DB check: 2 shard spec rows, each attached to a system requirement; the content contains the shard title (template rendering).
	list, err := st.ListSpecs(f.ID, 0)
	if err != nil || len(list) != 2 {
		t.Fatalf("specs 表应有 2 行分片, got %d %v", len(list), err)
	}
	for _, row := range list {
		if row.SystemRequirementID <= 0 || !strings.Contains(row.Content, row.Title) {
			t.Fatalf("分片行应挂系统需求且渲染分片标题: %+v", row)
		}
	}

	// Re-run B4 (full): each shard's version increments to 2.
	out, err = e.b4Spec(context.Background(), f.ID, run.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, sp := range out["specs"].([]map[string]any) {
		if sp["spec_version"].(int) != 2 {
			t.Fatalf("重跑后分片应在系统需求内递增为 v2: %+v", sp)
		}
	}
	// System requirements are not re-created (idempotent).
	srs, _ := st.ListSystemRequirements(f.ID)
	if len(srs) != 2 {
		t.Fatalf("惰性迁移应幂等，系统需求仍 2 条, got %d", len(srs))
	}
}

// TestB4FocusShardRerun spec §9.4 c: rejecting a given shard (B4:SRn) and re-running regenerates only that shard,
// the other shards' versions untouched.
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

	// Focus not belonging to the feature → error.
	if _, err := e.b4Spec(context.Background(), f.ID, run.ID, 9999); err == nil {
		t.Fatal("非本 feature 的分片焦点应报错")
	}
}

// TestB4LegacyPaths spec §9.4 c/h: a feature already past B8 (released) is never migrated;
// an empty-attachment feature has nothing to split → falls back to the legacy feature-level full document (the
// system_requirement_id NULL group, behavior identical to pre-sharding).
func TestB4LegacyPaths(t *testing.T) {
	e, st := newEngine(t)
	ctx := context.Background()

	// Already past B8: after advancing to released, default splitting is not triggered.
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

	// Empty attachment: default splitting has nothing to generate → legacy path.
	fEmpty, _, _ := wfFixture(t, st, "空挂靠", true)
	// Clear the attachments (keep the entries)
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

// TestB6ShardedDualFill spec §9.4 e: a feature with system requirements produces test cases per shard,
// dual-filling system_requirement_id and requirement_id for traceability (a shard without entry origin has req=0);
// an older feature without system requirements falls back to entry-level (system_requirement_id=0).
func TestB6ShardedDualFill(t *testing.T) {
	e, st := newEngine(t)
	ctx := context.Background()

	// Sharded feature: default splitting yields 2 shards (same entry origin) + 1 manually added shard without origin.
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
	// Dual-fill traceability: default-split shards have req=entry; the no-origin shard has req=0.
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

	// legacy feature: no system requirements → entry-level, SystemRequirementID=0.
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

// TestB7BySysReqAggregation spec §9.4 f: the aggregation key moves byReq→bySysReq; the matrix's first level
// = system requirements (grouped by repo), rolling up to the entry level; SRs with no shard cases count as uncovered;
// older features without system requirements fall back to byReq for compatibility.
func TestB7BySysReqAggregation(t *testing.T) {
	e, st := newEngine(t)
	ctx := context.Background()

	f, r1, _ := wfFixture(t, st, "下单优化", true)
	if _, err := st.GenerateDefaultSystemRequirements(f.ID, "tester"); err != nil {
		t.Fatal(err)
	}
	// Manually add one shard whose cases are deleted after B6 → uncovered.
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

	// legacy fallback: no system requirements → byReq matrix.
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

// TestB5ShardedPlans spec §9.4 g: B5 shards symmetrically with B4 — one plan per system requirement
// (referencing that shard's spec), version incrementing within the shard; the legacy feature single-document path is unchanged.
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

	// legacy: no system requirements → feature-level single plan (NULL group).
	f2, _, _ := wfFixture(t, st, "老 feature", false)
	run2 := mustRun(t, st, f2.ID)
	e.b4Spec(ctx, f2.ID, run2.ID, 0) // produce the spec first (legacy path)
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

// TestParseRejectTarget spec §9.4 c: rejection-target encoding parsing (legacy encoding compatible).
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
		{"B4:SRabc", "B4", 0}, // an illegal shard suffix is treated as a pure node
		{"B4:SR0", "B4", 0},   // 0 is treated as no focus
		{"B3:SR5", "B3", 5},   // the encoding is generic; only B4 consumes the focus
		{"", "", 0},
	}
	for _, c := range cases {
		node, sr := model.ParseRejectTarget(c.in)
		if node != c.node || sr != c.sr {
			t.Fatalf("ParseRejectTarget(%q) = (%q,%d), want (%q,%d)", c.in, node, sr, c.node, c.sr)
		}
	}
}

// TestGateFlowFreezesShards spec §9.4 b/c: full-chain smoke — the run advances gate by gate via Resume
// to B4 (shard generation); ConfirmGate(B4) freezes shard by shard; after rejecting with a shard target (B4:SRn),
// Resume regenerates only that shard. Covers Interrupt suspension and jump-back compatibility at the new granularity.
func TestGateFlowFreezesShards(t *testing.T) {
	e, st := newEngine(t)
	ctx := context.Background()
	f, _, _ := wfFixture(t, st, "下单优化", true)
	run := mustRun(t, st, f.ID)

	// B1→B4: advance by confirming gate by gate, suspended at the B4 gate (shard specs already produced).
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

	// B4 gate passed → freezes the latest version shard by shard.
	if err := e.ConfirmGate(ctx, run.ID, "B4", "通过", "架构师", 1); err != nil {
		t.Fatal(err)
	}
	list, _ = st.ListSpecs(f.ID, 0)
	for _, row := range list {
		if !row.Frozen {
			t.Fatalf("gate 通过后分片最新版应冻结: %+v", row)
		}
	}
	// Resume continues inside ConfirmGate → B5 shard plans produced, suspended at the B5 gate.
	if node, _ := st.GetNode(run.ID, "B5"); node.Status != "waiting_gate" {
		t.Fatalf("B4 通过后应继续到 B5 gate: %+v", node)
	}
	srs, _ := st.ListSystemRequirements(f.ID)
	for _, sr := range srs {
		if p, err := st.LatestPlan(f.ID, sr.ID); err != nil || p == "" {
			t.Fatalf("B5 应产分片 plan: sr=%d %v", sr.ID, err)
		}
	}

	// B5 gate rejects to the shard target B4:SRn (the shard-focus encoding passes through store→engine).
	var focusSR int64
	for _, sr := range srs {
		focusSR = sr.ID // pick any shard as the focus
		break
	}
	if err := e.RejectGate(run.ID, "B5", "驳回重审", "B4:SR"+strconv.FormatInt(focusSR, 10), "架构师", 1); err != nil {
		t.Fatal(err)
	}
	if err := e.Resume(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	// After the jump-back, B4 re-runs (regenerating only the focused shard → that shard v2, the other stays v1) and
	// suspends at the B4 gate again; after confirmation B5 re-runs and suspends at the B5 gate again.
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
