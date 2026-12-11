// agent_shard_test.go: unit tests for pipeline shard reference resolution (material association spec §9.4 g) —
// resolvePipelineSystemRequirement: explicit designation / auto-resolution when the repo has a unique
// shard / repo consistency check / multi-shard ambiguity / legacy fallback. Store uses OpenPlain (see the
// agent_test.go header note: the full HTTP stack cannot be constructed in the test binary, so the logic itself is tested directly).
package server

import (
	"strings"
	"testing"

	"sentia/internal/model"
	"sentia/internal/store"
)

// shardServer builds a Server with the full migration set except vec0 (only St is populated; the resolve logic touches no other fields).
func shardServer(t *testing.T) (*Server, *store.Store) {
	t.Helper()
	st, err := store.OpenPlain(t.TempDir()+"/shard.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return &Server{St: st}, st
}

// pipelineFixture creates a project + two repos + a feature, returning handles.
func pipelineFixture(t *testing.T, st *store.Store) (*model.Feature, *model.Repo, *model.Repo) {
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
	f := &model.Feature{ProjectID: p.ID, Title: "下单优化", Description: "d"}
	if err := st.CreateFeature(f); err != nil {
		t.Fatal(err)
	}
	return f, r1, r2
}

// TestResolvePipelineSystemRequirement spec §9.4 g: shard resolution and repo consistency check.
func TestResolvePipelineSystemRequirement(t *testing.T) {
	s, st := shardServer(t)
	f, r1, r2 := pipelineFixture(t, st)
	sr1 := &model.SystemRequirement{FeatureID: f.ID, RepoID: r1.ID, Title: "创建订单"}
	sr2 := &model.SystemRequirement{FeatureID: f.ID, RepoID: r2.ID, Title: "支付回调"}
	if err := st.CreateSystemRequirement(sr1); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateSystemRequirement(sr2); err != nil {
		t.Fatal(err)
	}

	// Explicit designation + repo match: hit.
	got, err := s.resolvePipelineSystemRequirement(f.ID, r1.ID, sr1.ID)
	if err != nil || got == nil || got.ID != sr1.ID {
		t.Fatalf("an explicit choice should hit sr1: %+v %v", got, err)
	}
	// Explicit designation but repo mismatch: rejected by the repo consistency check.
	_, err = s.resolvePipelineSystemRequirement(f.ID, r2.ID, sr1.ID)
	if err == nil || !strings.Contains(err.Error(), "repo consistency check failed") {
		t.Fatalf("a mismatched repo should be rejected, got %v", err)
	}
	// Explicitly designating a shard that does not belong to the feature: rejected.
	f2, _, _ := pipelineFixture(t, st)
	_, err = s.resolvePipelineSystemRequirement(f2.ID, r1.ID, sr1.ID)
	if err == nil || !strings.Contains(err.Error(), "does not belong to feature") {
		t.Fatalf("a cross-feature shard should be rejected, got %v", err)
	}
	// Nonexistent shard: rejected.
	if _, err := s.resolvePipelineSystemRequirement(f.ID, r1.ID, 9999); err == nil {
		t.Fatal("a missing shard should be rejected")
	}

	// Not designated: auto-resolution when the repo has a unique shard.
	got, err = s.resolvePipelineSystemRequirement(f.ID, r2.ID, 0)
	if err != nil || got == nil || got.ID != sr2.ID {
		t.Fatalf("the only shard should auto-resolve sr2: %+v %v", got, err)
	}

	// Multi-shard ambiguity: two shards on the same repo → explicit designation required.
	srB := &model.SystemRequirement{FeatureID: f.ID, RepoID: r1.ID, Title: "扣减库存"}
	if err := st.CreateSystemRequirement(srB); err != nil {
		t.Fatal(err)
	}
	_, err = s.resolvePipelineSystemRequirement(f.ID, r1.ID, 0)
	if err == nil || !strings.Contains(err.Error(), "system_requirement_id") {
		t.Fatalf("multiple shards for the same repo should require an explicit choice, got %v", err)
	}

	// Legacy: a feature with no system requirements at all → (nil, nil).
	f3, r3, _ := pipelineFixture(t, st)
	_ = r3
	got, err = s.resolvePipelineSystemRequirement(f3.ID, r3.ID, 0)
	if err != nil || got != nil {
		t.Fatalf("legacy feature should fall back to nil, got %+v %v", got, err)
	}
}

// TestLatestFinalSpecShardForPipeline spec §9.4 g: the shard reference takes "the finalized shard of the
// system requirement under that repo" — the shard final-state determination goes through store.LatestFinalSpecShard.
func TestLatestFinalSpecShardForPipeline(t *testing.T) {
	_, st := shardServer(t)
	f, r1, _ := pipelineFixture(t, st)
	sr1 := &model.SystemRequirement{FeatureID: f.ID, RepoID: r1.ID, Title: "创建订单"}
	if err := st.CreateSystemRequirement(sr1); err != nil {
		t.Fatal(err)
	}

	// No spec: error (nudging the user to finalize or pass the B4 gate first).
	if _, _, err := st.LatestFinalSpecShard(f.ID, sr1.ID); err == nil {
		t.Fatal("no shard spec should fail")
	}
	// Spec present but still reviewing: still an error (dispatch requires final).
	if _, err := st.SaveSpec(f.ID, sr1.ID, "draft"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.LatestFinalSpecShard(f.ID, sr1.ID); err == nil {
		t.Fatal("a reviewing shard should fail")
	}
	// After the human finalize: hit (v1).
	if err := st.FinalizeSpec(f.ID, sr1.ID); err != nil {
		t.Fatal(err)
	}
	content, ver, err := st.LatestFinalSpecShard(f.ID, sr1.ID)
	if err != nil || content != "draft" || ver != 1 {
		t.Fatalf("final shard should hit v1: (%q,%d,%v)", content, ver, err)
	}
	// v2 published but reviewing: still takes the latest final version v1 (no drift).
	if _, err := st.SaveSpec(f.ID, sr1.ID, "draft-v2"); err != nil {
		t.Fatal(err)
	}
	content, _, err = st.LatestFinalSpecShard(f.ID, sr1.ID)
	if err != nil || content != "draft" {
		t.Fatalf("the latest final version should still be v1: (%q,%v)", content, err)
	}
}
