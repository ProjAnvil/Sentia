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
			t.Fatalf("precondition: itemization should produce 1 row, got %d %v", len(reqs), err)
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
		t.Fatalf("a feature with attachments should take the shard path: %+v", out)
	}
	specs, _ := out["specs"].([]map[string]any)
	if len(specs) != 2 {
		t.Fatalf("the default split for two repos should produce 2 shards, got %d (%+v)", len(specs), out)
	}
	for _, sp := range specs {
		if sp["system_requirement_id"].(int64) <= 0 || sp["repo_id"].(int64) <= 0 {
			t.Fatalf("shard list should carry system_requirement_id/repo_id: %+v", sp)
		}
		if sp["spec_version"].(int) != 1 {
			t.Fatalf("first-version shard should be v1: %+v", sp)
		}
	}

	// DB check: 2 shard spec rows, each attached to a system requirement; the content contains the shard title (template rendering).
	list, err := st.ListSpecs(f.ID, 0)
	if err != nil || len(list) != 2 {
		t.Fatalf("specs table should have 2 shard rows, got %d %v", len(list), err)
	}
	for _, row := range list {
		if row.SystemRequirementID <= 0 || !strings.Contains(row.Content, row.Title) {
			t.Fatalf("shard rows should attach to a system requirement and render the shard title: %+v", row)
		}
	}

	// Re-run B4 (full): each shard's version increments to 2.
	out, err = e.b4Spec(context.Background(), f.ID, run.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, sp := range out["specs"].([]map[string]any) {
		if sp["spec_version"].(int) != 2 {
			t.Fatalf("after rerun, shards should increment to v2 within the system requirement: %+v", sp)
		}
	}
	// System requirements are not re-created (idempotent).
	srs, _ := st.ListSystemRequirements(f.ID)
	if len(srs) != 2 {
		t.Fatalf("lazy migration should be idempotent, system requirements still 2 rows, got %d", len(srs))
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
		t.Fatalf("a focus rerun should produce only the sr1 shard: %+v", specs)
	}
	l1, _ := st.ListSpecs(f.ID, sr1)
	l2, _ := st.ListSpecs(f.ID, sr2)
	if len(l1) != 2 || l1[0].Version != 2 {
		t.Fatalf("sr1 should be reborn as v2: %+v", l1)
	}
	if len(l2) != 1 || l2[0].Version != 1 {
		t.Fatalf("sr2 should stay at v1 unchanged: %+v", l2)
	}

	// Focus not belonging to the feature → error.
	if _, err := e.b4Spec(context.Background(), f.ID, run.ID, 9999); err == nil {
		t.Fatal("a focus shard not belonging to this feature should fail")
	}
}

// TestB4NoShardHardErrors: specs hang on system-requirement shards only — a feature whose B2
// attachment is empty (nothing to split) hard-errors at B4; there is no feature-level whole-document
// fallback. A feature with attachments auto-splits and always produces shards.
func TestB4NoShardHardErrors(t *testing.T) {
	e, st := newEngine(t)
	ctx := context.Background()

	// Empty attachment: default splitting has nothing to generate → hard error.
	fEmpty, _, _ := wfFixture(t, st, "空挂靠", true)
	// Clear the attachments (keep the entries)
	reqs, _ := st.ListRequirements(fEmpty.ID)
	if err := st.SetRequirementRepos(reqs[0].ID, nil); err != nil {
		t.Fatal(err)
	}
	run := mustRun(t, st, fEmpty.ID)
	if _, err := e.b4Spec(ctx, fEmpty.ID, run.ID, 0); err == nil {
		t.Fatal("B4 of a feature with no attachments should hard-fail (no whole-document fallback)")
	}

	// With attachments the auto-split produces shards even for an already-released feature
	// (no state-based special-casing).
	fDone, _, _ := wfFixture(t, st, "历史 feature", true)
	for _, to := range []string{"specified", "planned", "in_test", "accepted", "released"} {
		if err := st.AdvanceFeature(fDone.ID, to, "tester", 1); err != nil {
			t.Fatalf("advance %s: %v", to, err)
		}
	}
	run2 := mustRun(t, st, fDone.ID)
	out, err := e.b4Spec(ctx, fDone.ID, run2.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if sharded, _ := out["sharded"].(bool); !sharded {
		t.Fatalf("B4 of a feature with attachments should shard: %+v", out)
	}
	list, _ := st.ListSpecs(fDone.ID, 0)
	if len(list) != 2 {
		t.Fatalf("B4 should produce 2 shards, got %d", len(list))
	}
	for _, row := range list {
		if row.SystemRequirementID == 0 {
			t.Fatalf("no whole-document row should exist: %+v", row)
		}
	}
}

func TestB6IncompleteDeliveryKeepsGateWaiting(t *testing.T) {
	e, st := newEngine(t)
	f, _, _ := wfFixture(t, st, "pending delivery", true)
	if _, err := st.GenerateDefaultSystemRequirements(f.ID, "tester"); err != nil {
		t.Fatal(err)
	}
	if err := st.AdvanceFeature(f.ID, "planned", "tester", 1); err != nil {
		t.Fatal(err)
	}
	run := mustRun(t, st, f.ID)
	if _, err := st.SetNodeStatus(run.ID, "B6", "waiting_gate", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := st.SetRunStatus(run.ID, "waiting_gate", "B6"); err != nil {
		t.Fatal(err)
	}
	if err := e.ConfirmGate(t.Context(), run.ID, "B6", "ok", "tester", 1); err == nil {
		t.Fatal("B6 skipped undelivered shards")
	}
	if n, err := st.GetNode(run.ID, "B6"); err != nil || n.Status != "waiting_gate" {
		t.Fatalf("gate changed: %+v %v", n, err)
	}
	if r, err := st.GetRun(run.ID); err != nil || r.Status != "waiting_gate" {
		t.Fatalf("run changed: %+v %v", r, err)
	}
	shards, err := st.ListSystemRequirements(f.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, sr := range shards {
		if err := st.CompleteSystemRequirement(sr.ID, "tester", 1); err != nil {
			t.Fatal(err)
		}
	}
	late := &model.SystemRequirement{FeatureID: f.ID, RepoID: shards[0].RepoID, Title: "late requirement"}
	if err := st.CreateSystemRequirement(late); err != nil {
		t.Fatal(err)
	}
	if err := e.ConfirmGate(t.Context(), run.ID, "B6", "ok", "tester", 1); err == nil {
		t.Fatal("B6 skipped a late requirement because parent was already in test")
	}
}

// TestB6ShardedDualFill spec §9.4 e: a feature with system requirements produces test cases per shard,
// dual-filling system_requirement_id and requirement_id for traceability (a shard without entry origin has req=0);
// a feature without system requirements hard-errors (cases hang on shards only).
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
		t.Fatalf("a shard feature should produce cases, got %d %v", len(cases), err)
	}
	bySR := map[int64][]model.TestCase{}
	for _, c := range cases {
		if c.SystemRequirementID == 0 {
			t.Fatalf("shard cases must attach to system_requirement_id: %+v", c)
		}
		bySR[c.SystemRequirementID] = append(bySR[c.SystemRequirementID], c)
	}
	if len(bySR) != 3 {
		t.Fatalf("should cover 3 shards, got %d", len(bySR))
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
		t.Fatal("precondition: there should be one manual shard without provenance")
	}
	for _, sr := range srs {
		for _, c := range bySR[sr.ID] {
			if c.RequirementID != reqs[0].ID {
				t.Fatalf("a case from a shard with provenance should fill requirement_id twice: %+v", c)
			}
		}
	}
	for _, c := range bySR[manualSR] {
		if c.RequirementID != 0 {
			t.Fatalf("a case from a shard without provenance should have requirement_id = 0: %+v", c)
		}
	}

	// Feature without system requirements: hard error (cases hang on shards only).
	f2, _, _ := wfFixture(t, st, "老 feature", true)
	run2 := mustRun(t, st, f2.ID)
	if _, err := e.b6TestCases(ctx, f2.ID, run2.ID); err == nil {
		t.Fatal("B6 of a feature without system requirements should hard-fail")
	}
}

// TestB7BySysReqAggregation spec §9.4 f: the aggregation key is bySysReq; the matrix's first level
// = system requirements (grouped by repo), rolling up to the entry level; SRs with no shard cases
// count as uncovered; a feature without system requirements hard-errors.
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
		t.Fatalf("a shard without cases should count as uncovered, got %+v", out)
	}
	if out["system_requirement_count"].(int) != 3 {
		t.Fatalf("should count 3 system requirements, got %+v", out)
	}
	report, err := st.LatestAcceptanceReport(f.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"微服务 order-svc", "微服务 pay-svc", "对账任务", "需求条目汇总", "未覆盖系统需求数：1"} {
		if !strings.Contains(report, want) {
			t.Fatalf("shard matrix should contain %q:\n%s", want, report)
		}
	}

	// Feature without system requirements: hard error (acceptance hangs on shards only).
	f2, _, _ := wfFixture(t, st, "老 feature", true)
	if _, err := e.b7Acceptance(ctx, f2.ID); err == nil {
		t.Fatal("B7 of a feature without system requirements should hard-fail")
	}
}

// TestB5ShardedPlans spec §9.4 g: B5 shards symmetrically with B4 — one plan per system requirement
// (referencing that shard's spec), version incrementing within the shard; a feature without system
// requirements hard-errors (plans hang on shards only).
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
		t.Fatalf("the plan of a shard feature should be sharded: %+v", out)
	}
	plans := out["plans"].([]map[string]any)
	if len(plans) != 2 {
		t.Fatalf("should produce 2 shard plans, got %d", len(plans))
	}
	srs, _ := st.ListSystemRequirements(f.ID)
	for _, sr := range srs {
		p, err := st.LatestPlan(f.ID, sr.ID)
		if err != nil || p == "" {
			t.Fatalf("shard plan should be retrievable by system requirement: %+v %v", sr, err)
		}
	}

	// Feature without system requirements: hard error (plans hang on shards only).
	f2, _, _ := wfFixture(t, st, "老 feature", false)
	run2 := mustRun(t, st, f2.ID)
	if _, err := e.b5Plan(ctx, f2.ID, run2.ID); err == nil {
		t.Fatal("B5 of a feature without system requirements should hard-fail")
	}
}

// TestParseRejectTarget spec §9.4 c: rejection-target encoding parsing (legacy encoding compatible).
// kbExcerpt: SUMMARY wins over README/ARCHITECTURE, empty kinds are skipped,
// and long content is capped at 800 runes.
func TestKbExcerpt(t *testing.T) {
	if got := kbExcerpt(nil); got != "" {
		t.Fatalf("no docs: want empty excerpt, got %q", got)
	}
	if got := kbExcerpt([]model.KBDoc{
		{Kind: "README", Content: "readme body"},
		{Kind: "SUMMARY", Content: "summary body"},
	}); got != "summary body" {
		t.Fatalf("SUMMARY should outrank README: got %q", got)
	}
	if got := kbExcerpt([]model.KBDoc{
		{Kind: "ARCHITECTURE", Content: " arch body "},
	}); got != "arch body" {
		t.Fatalf("fallback to ARCHITECTURE, trimmed: got %q", got)
	}
	long := strings.Repeat("x", 900)
	if got := kbExcerpt([]model.KBDoc{{Kind: "SUMMARY", Content: long}}); len([]rune(got)) != 800 {
		t.Fatalf("excerpt cap: want 800 runes, got %d", len([]rune(got)))
	}
}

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

// TestGateFlowFinalizesShards spec §9.4 b/c (doc-status model): full-chain smoke — the run advances gate by gate via Resume
// to B4 (shard generation); ConfirmGate(B4) finalizes shard by shard; after rejecting with a shard target (B4:SRn),
// Resume regenerates only that shard (the new version lands reviewing; re-approval finalizes it again).
// Covers Interrupt suspension and jump-back compatibility at the new granularity.
func TestGateFlowFinalizesShards(t *testing.T) {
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
			t.Fatalf("run should suspend in order, %s state abnormal: %+v %v", nodeID, node, err)
		}
		if err := e.ConfirmGate(ctx, run.ID, nodeID, "通过", "tester", 1); err != nil {
			t.Fatalf("confirm %s: %v", nodeID, err)
		}
	}
	node, err := st.GetNode(run.ID, "B4")
	if err != nil || node.Status != "waiting_gate" {
		t.Fatalf("run should suspend at the B4 gate: %+v %v", node, err)
	}
	list, _ := st.ListSpecs(f.ID, 0)
	if len(list) != 2 {
		t.Fatalf("B4 should produce 2 shards, got %d", len(list))
	}
	for _, row := range list {
		if row.Status != "reviewing" {
			t.Fatalf("before gate pass, shard should stay reviewing: %+v", row)
		}
	}

	// B4 gate passed → finalizes the latest version shard by shard (the human transition).
	if err := e.ConfirmGate(ctx, run.ID, "B4", "通过", "架构师", 1); err != nil {
		t.Fatal(err)
	}
	list, _ = st.ListSpecs(f.ID, 0)
	for _, row := range list {
		if row.Status != "final" {
			t.Fatalf("after gate pass, the latest shard version should be final: %+v", row)
		}
	}
	// Resume continues inside ConfirmGate → B5 shard plans produced, suspended at the B5 gate.
	if node, _ := st.GetNode(run.ID, "B5"); node.Status != "waiting_gate" {
		t.Fatalf("after B4 pass, run should continue to the B5 gate: %+v", node)
	}
	srs, _ := st.ListSystemRequirements(f.ID)
	for _, sr := range srs {
		if p, err := st.LatestPlan(f.ID, sr.ID); err != nil || p == "" {
			t.Fatalf("B5 should produce a shard plan: sr=%d %v", sr.ID, err)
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
		t.Fatalf("after a jump back, run should first suspend at the B4 gate: %+v", node)
	}
	list, _ = st.ListSpecs(f.ID, 0)
	bySR := map[int64][]store.SpecVersion{}
	for _, row := range list {
		bySR[row.SystemRequirementID] = append(bySR[row.SystemRequirementID], row)
	}
	if len(bySR[focusSR]) != 2 {
		t.Fatalf("the focus shard should be reborn as v2: %+v", bySR[focusSR])
	}
	for srID, rows := range bySR {
		if srID != focusSR && len(rows) != 1 {
			t.Fatalf("a non-focus shard should stay at v1: %+v", rows)
		}
	}
	if err := e.ConfirmGate(ctx, run.ID, "B4", "复审通过", "架构师", 1); err != nil {
		t.Fatal(err)
	}
	if node, _ := st.GetNode(run.ID, "B5"); node.Status != "waiting_gate" {
		t.Fatalf("after a re-review pass, B5 should rerun and suspend: %+v", node)
	}
	// The regenerated reviewing v2 flips to final on the second approval.
	list, _ = st.ListSpecs(f.ID, 0)
	for _, row := range list {
		if row.Status != "final" {
			t.Fatalf("after a re-review pass, the latest shard version should be final again: %+v", row)
		}
	}
}

// TestLangGraphSubstrateGateInterrupt pins the migration to projanvil/langchain-golang:
// Interrupt inside a node surfaces as Result.Interrupts with a nil error (the old
// smallnest/langgraphgo substrate returned *GraphInterrupt as an error), and the gate
// payload carries node/title/gate_role for the human review surface.
func TestLangGraphSubstrateGateInterrupt(t *testing.T) {
	e, st := newEngine(t)
	f, _, _ := wfFixture(t, st, "gate-substrate", true)
	run := mustRun(t, st, f.ID)

	g, err := e.buildGraph().Compile()
	if err != nil {
		t.Fatal(err)
	}
	res, err := g.Invoke(context.Background(), (RunState{RunID: run.ID, FeatureID: f.ID}).toMap())
	if err != nil {
		t.Fatalf("gate pause must not surface as an error: %v", err)
	}
	if len(res.Interrupts) != 1 {
		t.Fatalf("want 1 interrupt at the B1 gate, got %+v", res.Interrupts)
	}
	if node, err := st.GetNode(run.ID, "B1"); err != nil || node.Status != "waiting_gate" {
		t.Fatalf("B1 should wait at the gate: %+v %v", node, err)
	}
	payload, ok := res.Interrupts[0].Value.(map[string]any)
	if !ok {
		t.Fatalf("interrupt value should be a map, got %T", res.Interrupts[0].Value)
	}
	if payload["node"] != "B1" {
		t.Fatalf("interrupt node = %v, want B1", payload["node"])
	}
	for _, key := range []string{"title", "gate_role"} {
		if _, ok := payload[key]; !ok {
			t.Fatalf("interrupt payload missing %s: %+v", key, payload)
		}
	}
}
