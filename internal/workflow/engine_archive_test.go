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
			t.Fatalf("run should suspend at the %s gate: %+v %v", n, node, err)
		}
		if n == "B6" {
			run, err := e.St.GetRun(runID)
			if err != nil {
				t.Fatal(err)
			}
			shards, err := e.St.ListSystemRequirements(run.FeatureID)
			if err != nil {
				t.Fatal(err)
			}
			for _, sr := range shards {
				if err := e.St.CompleteSystemRequirement(sr.ID, "tester", 1); err != nil {
					t.Fatal(err)
				}
			}
		}
		if n == "B7" {
			if err := e.ConfirmGate(ctx, runID, n, "通过", "tester", 1); err == nil {
				t.Fatal("B7 approved without an acceptance environment")
			}
			if err := e.St.SubmitAcceptance(runID, "UAT", "tester", 1); err != nil {
				t.Fatal(err)
			}
		}
		if err := e.ConfirmGate(ctx, runID, n, "通过", "tester", 1); err != nil {
			t.Fatalf("confirm %s gate: %v", n, err)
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
		t.Fatalf("precondition: feature should have system requirement shards, got %d %v", len(srs), err)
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
		t.Fatalf("after B4 pass, each shard should have one final_spec archive row: want %d, got %d", len(srs), len(recs))
	}
	for _, r := range recs {
		if r.SourceType != "final_spec" {
			t.Fatalf("SourceType should be final_spec: %+v", r)
		}
		if !srIDs[r.SourceID] {
			t.Fatalf("SourceID should be the shard system_requirement_id %v, got %d", srIDs, r.SourceID)
		}
		if !strings.Contains(r.Title, f.Title) || !strings.Contains(r.Title, "spec 定稿 v1") {
			t.Fatalf("title should contain the feature title and final version: %q", r.Title)
		}
		if r.EmbedderVer != store.LocalEmbedderVersion {
			t.Fatalf("EmbedderVer should be %s, got %q", store.LocalEmbedderVersion, r.EmbedderVer)
		}
		if r.Content == "" {
			t.Fatalf("archive content should not be empty: %+v", r)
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
		t.Fatal("B5 should produce a shard plan")
	}
	for _, p := range plans {
		if p.Status != "final" {
			t.Fatalf("after B5 pass, the latest shard plan should be final: %+v", p)
		}
	}

	rels, err := st.ListReleases(f.ID, 0)
	if err != nil || len(rels) != 1 {
		t.Fatalf("B8 should produce 1 release record: got %d %v", len(rels), err)
	}
	rel := rels[0]
	if err := st.ArchiveRelease(rel.ID); err == nil {
		t.Fatal("incomplete draft archived")
	}
	if err := e.ConfirmGate(ctx, run.ID, "B8", "", "运维", 1); err == nil {
		t.Fatal("incomplete B8 approved")
	}
	if node, _ := st.GetNode(run.ID, "B8"); node.Status != "waiting_gate" {
		t.Fatalf("validation consumed gate: %+v", node)
	}
	if len(rel.Checklist) != len(model.ReleaseKeys) {
		t.Fatalf("B8 draft missing checklist rows: %+v", rel.Checklist)
	}
	for _, key := range model.ReleaseKeys {
		if rel.Checklist[key].Blank {
			t.Fatalf("generation declared %q blank", key)
		}
		if rel.Checklist[key].Text == "" {
			rel.Checklist[key] = model.ReleaseItem{Blank: true}
		}
	}
	rel.Checklist["observe"] = model.ReleaseItem{Text: "Watch error rate for 4h"}
	if err := st.UpdateRelease(rel.ID, rel.ReleaseNote, rel.RollbackNote, rel.Checklist); err != nil {
		t.Fatal(err)
	}
	if err := st.ArchiveRelease(rel.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.SetReleaseWebhookStatus(rel.ID, "delivered"); err != nil {
		t.Fatal(err)
	}
	if err := st.ConfirmProduction(rel.ID, "deploying", "ops", 1); err == nil {
		t.Fatal("archive or webhook bypassed B8")
	}
	if err := e.ConfirmGate(ctx, run.ID, "B8", "发布确认", "运维", 1); err != nil {
		t.Fatal(err)
	}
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
		t.Fatalf("after B8, a release_pkg archive row should exist: %+v", recs)
	}
	if pkg.SourceID != rel.ID {
		t.Fatalf("SourceID should be the release record ID %d, got %d", rel.ID, pkg.SourceID)
	}
	if !strings.Contains(pkg.Content, rel.ReleaseNote) {
		t.Fatalf("content should contain ReleaseNote: %q", pkg.Content)
	}
	if !strings.Contains(pkg.Content, "Watch error rate for 4h") {
		t.Fatalf("archive missing approved checklist: %q", pkg.Content)
	}
	if !strings.Contains(pkg.Content, "## 用例执行") || !strings.Contains(pkg.Content, "- 通过 ") || !strings.Contains(pkg.Content, "- 失败 ") {
		t.Fatalf("content should contain the case-execution summary: %q", pkg.Content)
	}
	cases, _ := st.ListTestCases(f.ID, 0)
	if len(cases) > 0 && !strings.Contains(pkg.Content, cases[0].Title) {
		t.Fatalf("content should contain the case summary line (first case %q): %q", cases[0].Title, pkg.Content)
	}
	if !strings.Contains(pkg.Title, f.Title) || !strings.Contains(pkg.Title, rel.Version) {
		t.Fatalf("title should contain the feature title and release version: %q", pkg.Title)
	}
	if pkg.EmbedderVer != store.LocalEmbedderVersion {
		t.Fatalf("EmbedderVer should be %s, got %q", store.LocalEmbedderVersion, pkg.EmbedderVer)
	}
	if r, err := st.GetRun(run.ID); err != nil || r.Status != "done" {
		t.Fatalf("after B8 confirmation the run should finish: %+v %v", r, err)
	}
	if r, _ := st.LatestRelease(f.ID); r.ProductionStatus != "pending" {
		t.Fatalf("expected pending, got %+v", r)
	}
	if err := st.ConfirmProduction(rel.ID, "released", "ops", 1); err == nil {
		t.Fatal("skipped deployment start")
	}
	if err := st.ConfirmProduction(rel.ID, "deploying", "ops", 1); err != nil {
		t.Fatal(err)
	}
	if feat, _ := st.GetFeature(f.ID); feat.State != "accepted" {
		t.Fatalf("premature state %s", feat.State)
	}
	if err := st.ConfirmProduction(rel.ID, "released", "ops2", 2); err != nil {
		t.Fatal(err)
	}
	if feat, _ := st.GetFeature(f.ID); feat.State != "released" {
		t.Fatalf("state %s", feat.State)
	}
	if r, _ := st.LatestRelease(f.ID); r.StartedAt == nil || r.ReleasedAt == nil || r.StartedBy != "ops" || r.ReleasedBy != "ops2" {
		t.Fatalf("missing production audit: %+v", r)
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
		t.Fatalf("after a jump back, run should first suspend at the B4 gate: %+v", node)
	}
	srs, _ := st.ListSystemRequirements(f.ID)
	list, _ := st.ListSpecs(f.ID, 0)
	bySR := map[int64]int{}
	for _, row := range list {
		bySR[row.SystemRequirementID]++
	}
	for _, sr := range srs {
		if bySR[sr.ID] != 2 {
			t.Fatalf("after a full rerun each shard should reach v2: sr=%d got %d rows", sr.ID, bySR[sr.ID])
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
		t.Fatalf("rerunning B4 with the same content should not add archive rows: before=%d after=%d", len(before), len(after))
	}
}
