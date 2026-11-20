// engine_archive_test.go: engine-layer tests for the B4/B8 knowledge-archive mount points
// (knowledge-archive spec §4.2) — confirming the B4 gate archives one final_spec record per finalized
// shard, driving the chain to B8 archives the release as a release_pkg record (and finalizes every
// shard's plan at the B5 gate), and re-running B4 with unchanged content appends no duplicate rows
// (checksum idempotence at the engine trigger level).
// The store uses OpenPlain (no vec0 module): IndexKnowledgeRecord is a silent no-op there, so these
// tests assert knowledge_records rows only — indexed_at state is out of scope here.
package workflow

import (
	"context"
	"strings"
	"testing"

	"sentia/internal/model"
	"sentia/internal/store"
)

// confirmGates approves each gate in order; the run must already be suspended at the first one.
func confirmGates(ctx context.Context, t *testing.T, e *Engine, runID int64, nodes ...string) {
	t.Helper()
	for _, n := range nodes {
		if node, err := e.St.GetNode(runID, n); err != nil || node.Status != "waiting_gate" {
			t.Fatalf("run 应挂起在 %s gate: %+v %v", n, node, err)
		}
		if err := e.ConfirmGate(ctx, runID, n, "通过", "tester", 1); err != nil {
			t.Fatalf("确认 %s gate: %v", n, err)
		}
	}
}

// TestB4GateArchivesFinalSpecs G1: confirming the B4 gate finalizes every shard and archives each one
// as an immutable final_spec knowledge record — SourceID = the shard's system_requirement_id,
// title carries the feature title and the finalized version, EmbedderVer = the store constant.
func TestB4GateArchivesFinalSpecs(t *testing.T) {
	e, st := newEngine(t)
	ctx := context.Background()
	f, _, _ := wfFixture(t, st, "下单优化", true)
	run := mustRun(t, st, f.ID)

	if err := e.Resume(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	confirmGates(ctx, t, e, run.ID, "B1", "B2", "B3", "B4")

	srs, err := st.ListSystemRequirements(f.ID)
	if err != nil || len(srs) == 0 {
		t.Fatalf("前置: feature 应有系统需求分片, got %d %v", len(srs), err)
	}
	srIDs := map[int64]bool{}
	for _, sr := range srs {
		srIDs[sr.ID] = true
	}
	recs, err := st.ListKnowledgeRecords(f.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != len(srs) {
		t.Fatalf("B4 通过后应每分片一条 final_spec 归档: want %d, got %d", len(srs), len(recs))
	}
	for _, r := range recs {
		if r.SourceType != "final_spec" {
			t.Fatalf("SourceType 应为 final_spec: %+v", r)
		}
		if !srIDs[r.SourceID] {
			t.Fatalf("SourceID 应为分片 system_requirement_id %v, got %d", srIDs, r.SourceID)
		}
		if !strings.Contains(r.Title, f.Title) || !strings.Contains(r.Title, "spec 定稿 v1") {
			t.Fatalf("title 应含 feature 标题与定稿版本: %q", r.Title)
		}
		if r.EmbedderVer != store.LocalEmbedderVersion {
			t.Fatalf("EmbedderVer 应为 %s, got %q", store.LocalEmbedderVersion, r.EmbedderVer)
		}
		if r.Content == "" {
			t.Fatalf("归档内容不应为空: %+v", r)
		}
	}
}

// TestB8ReleaseArchivesPackage G2: driving the chain to B8 creates the release and archives it as a
// release_pkg knowledge record — SourceID = the release ID, content embeds ReleaseNote, RollbackNote
// and the case-execution summary lines.
func TestB8ReleaseArchivesPackage(t *testing.T) {
	e, st := newEngine(t)
	ctx := context.Background()
	f, _, _ := wfFixture(t, st, "下单优化", true)
	run := mustRun(t, st, f.ID)

	if err := e.Resume(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	// B8 executes inside the Resume triggered by the B7 confirmation; afterwards the run waits at the B8 gate.
	confirmGates(ctx, t, e, run.ID, "B1", "B2", "B3", "B4", "B5", "B6", "B7")

	// B5 gate approval finalizes every shard's plan (2026-11-20 ruling): all latest plan
	// versions carry status final by the time the chain reaches B8.
	plans, err := st.ListPlans(f.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) == 0 {
		t.Fatal("B5 应产分片 plan")
	}
	for _, p := range plans {
		if p.Status != "final" {
			t.Fatalf("B5 通过后分片 plan 最新版应为 final: %+v", p)
		}
	}

	rels, err := st.ListReleases(f.ID, 0)
	if err != nil || len(rels) != 1 {
		t.Fatalf("B8 应产 1 条发布单: got %d %v", len(rels), err)
	}
	rel := rels[0]
	recs, err := st.ListKnowledgeRecords(f.ID)
	if err != nil {
		t.Fatal(err)
	}
	var pkg *model.KnowledgeRecord
	for i := range recs {
		if recs[i].SourceType == "release_pkg" {
			pkg = &recs[i]
		}
	}
	if pkg == nil {
		t.Fatalf("B8 后应有 release_pkg 归档行: %+v", recs)
	}
	if pkg.SourceID != rel.ID {
		t.Fatalf("SourceID 应为发布单 ID %d, got %d", rel.ID, pkg.SourceID)
	}
	if !strings.Contains(pkg.Content, rel.ReleaseNote) {
		t.Fatalf("content 应含 ReleaseNote: %q", pkg.Content)
	}
	if !strings.Contains(pkg.Content, rel.RollbackNote) {
		t.Fatalf("content 应含 RollbackNote: %q", pkg.Content)
	}
	if !strings.Contains(pkg.Content, "## 用例执行") || !strings.Contains(pkg.Content, "- 通过 ") || !strings.Contains(pkg.Content, "- 失败 ") {
		t.Fatalf("content 应含用例执行汇总: %q", pkg.Content)
	}
	cases, _ := st.ListTestCases(f.ID, 0)
	if len(cases) > 0 && !strings.Contains(pkg.Content, cases[0].Title) {
		t.Fatalf("content 应含用例汇总行（首用例 %q）: %q", cases[0].Title, pkg.Content)
	}
	if !strings.Contains(pkg.Title, f.Title) || !strings.Contains(pkg.Title, rel.Version) {
		t.Fatalf("title 应含 feature 标题与发布版本: %q", pkg.Title)
	}
	if pkg.EmbedderVer != store.LocalEmbedderVersion {
		t.Fatalf("EmbedderVer 应为 %s, got %q", store.LocalEmbedderVersion, pkg.EmbedderVer)
	}
	// Confirm the terminal gate: the run finishes.
	if err := e.ConfirmGate(ctx, run.ID, "B8", "发布确认", "运维", 1); err != nil {
		t.Fatal(err)
	}
	if r, err := st.GetRun(run.ID); err != nil || r.Status != "done" {
		t.Fatalf("B8 确认后 run 应结束: %+v %v", r, err)
	}
}

// TestB4RerunArchiveIdempotent G3: rejecting B5 back to B4 and re-confirming re-finalizes the shards
// (same-day regenerated content is byte-identical, so the checksums are unchanged) — the archive
// must not append duplicate rows. The shard-version bump to v2 proves the re-run really happened,
// keeping the row-count assertion non-vacuous.
func TestB4RerunArchiveIdempotent(t *testing.T) {
	e, st := newEngine(t)
	ctx := context.Background()
	f, _, _ := wfFixture(t, st, "下单优化", true)
	run := mustRun(t, st, f.ID)

	if err := e.Resume(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	confirmGates(ctx, t, e, run.ID, "B1", "B2", "B3", "B4")
	before, err := st.ListKnowledgeRecords(f.ID)
	if err != nil {
		t.Fatal(err)
	}

	// Reject the B5 gate back to the B4 node (no shard focus -> full re-run), then re-confirm B4.
	if err := e.RejectGate(run.ID, "B5", "驳回重审", "B4", "架构师", 1); err != nil {
		t.Fatal(err)
	}
	if err := e.Resume(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	if node, _ := st.GetNode(run.ID, "B4"); node.Status != "waiting_gate" {
		t.Fatalf("回跳后应先挂起 B4 gate: %+v", node)
	}
	srs, _ := st.ListSystemRequirements(f.ID)
	list, _ := st.ListSpecs(f.ID, 0)
	bySR := map[int64]int{}
	for _, row := range list {
		bySR[row.SystemRequirementID]++
	}
	for _, sr := range srs {
		if bySR[sr.ID] != 2 {
			t.Fatalf("全量重跑后每分片应到 v2: sr=%d got %d 行", sr.ID, bySR[sr.ID])
		}
	}
	if err := e.ConfirmGate(ctx, run.ID, "B4", "复审通过", "架构师", 1); err != nil {
		t.Fatal(err)
	}

	after, err := st.ListKnowledgeRecords(f.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(before) {
		t.Fatalf("同内容重跑 B4 不应新增归档行: before=%d after=%d", len(before), len(after))
	}
}
