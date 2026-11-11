// agent_shard_test.go：流水线分片引用解析（物料关联规格 §9.4 g）的单元
// 测试——resolvePipelineSystemRequirement 的显式指定 / repo 唯一自动解析 /
// repo 一致性校验 / 多分片歧义 / legacy 回退。store 用 OpenPlain（见
// agent_test.go 头注：HTTP 全链路在测试二进制不可构造，逻辑本体直测）。
package server

import (
	"strings"
	"testing"

	"sentia/internal/model"
	"sentia/internal/store"
)

// shardServer 建带完整迁移（除 vec0）的 Server（只填 St，resolve 逻辑不触其余字段）。
func shardServer(t *testing.T) (*Server, *store.Store) {
	t.Helper()
	st, err := store.OpenPlain(t.TempDir()+"/shard.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return &Server{St: st}, st
}

// pipelineFixture 建项目 + 两 repo + feature，返回句柄。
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

// TestResolvePipelineSystemRequirement 规格 §9.4 g：分片解析与 repo 一致性校验。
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

	// 显式指定 + repo 一致：命中。
	got, err := s.resolvePipelineSystemRequirement(f.ID, r1.ID, sr1.ID)
	if err != nil || got == nil || got.ID != sr1.ID {
		t.Fatalf("显式指定应命中 sr1: %+v %v", got, err)
	}
	// 显式指定但 repo 不符：repo 一致性校验拒绝。
	_, err = s.resolvePipelineSystemRequirement(f.ID, r2.ID, sr1.ID)
	if err == nil || !strings.Contains(err.Error(), "repo consistency check failed") {
		t.Fatalf("repo 不符应拒绝, got %v", err)
	}
	// 显式指定不属于该 feature 的分片：拒绝。
	f2, _, _ := pipelineFixture(t, st)
	_, err = s.resolvePipelineSystemRequirement(f2.ID, r1.ID, sr1.ID)
	if err == nil || !strings.Contains(err.Error(), "does not belong to feature") {
		t.Fatalf("跨 feature 分片应拒绝, got %v", err)
	}
	// 不存在的分片：拒绝。
	if _, err := s.resolvePipelineSystemRequirement(f.ID, r1.ID, 9999); err == nil {
		t.Fatal("不存在的分片应拒绝")
	}

	// 未指定：repo 唯一分片自动解析。
	got, err = s.resolvePipelineSystemRequirement(f.ID, r2.ID, 0)
	if err != nil || got == nil || got.ID != sr2.ID {
		t.Fatalf("唯一分片应自动解析 sr2: %+v %v", got, err)
	}

	// 多分片歧义：同 repo 两条 → 要求显式指定。
	srB := &model.SystemRequirement{FeatureID: f.ID, RepoID: r1.ID, Title: "扣减库存"}
	if err := st.CreateSystemRequirement(srB); err != nil {
		t.Fatal(err)
	}
	_, err = s.resolvePipelineSystemRequirement(f.ID, r1.ID, 0)
	if err == nil || !strings.Contains(err.Error(), "system_requirement_id") {
		t.Fatalf("同 repo 多分片应要求显式指定, got %v", err)
	}

	// legacy：feature 无任何系统需求 → (nil, nil)。
	f3, r3, _ := pipelineFixture(t, st)
	_ = r3
	got, err = s.resolvePipelineSystemRequirement(f3.ID, r3.ID, 0)
	if err != nil || got != nil {
		t.Fatalf("legacy feature 应回退 nil, got %+v %v", got, err)
	}
}

// TestLatestFrozenSpecShardForPipeline 规格 §9.4 g：分片引用取「该 repo 下系统
// 需求的冻结分片」——分片冻结位的判定走 store.LatestFrozenSpecShard。
func TestLatestFrozenSpecShardForPipeline(t *testing.T) {
	_, st := shardServer(t)
	f, r1, _ := pipelineFixture(t, st)
	sr1 := &model.SystemRequirement{FeatureID: f.ID, RepoID: r1.ID, Title: "创建订单"}
	if err := st.CreateSystemRequirement(sr1); err != nil {
		t.Fatal(err)
	}

	// 无 spec：报错（引导先过 B4 gate）。
	if _, _, err := st.LatestFrozenSpecShard(f.ID, sr1.ID); err == nil {
		t.Fatal("无分片 spec 应报错")
	}
	// 有 spec 未冻结：仍报错。
	if _, err := st.SaveSpec(f.ID, sr1.ID, "draft", false); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.LatestFrozenSpecShard(f.ID, sr1.ID); err == nil {
		t.Fatal("未冻结分片应报错")
	}
	// 冻结后：命中（v1）。
	if err := st.FreezeSpec(f.ID, sr1.ID); err != nil {
		t.Fatal(err)
	}
	content, ver, err := st.LatestFrozenSpecShard(f.ID, sr1.ID)
	if err != nil || content != "draft" || ver != 1 {
		t.Fatalf("冻结分片应命中 v1: (%q,%d,%v)", content, ver, err)
	}
	// 出 v2 未冻结：仍取最新冻结版 v1（不漂移）。
	if _, err := st.SaveSpec(f.ID, sr1.ID, "draft-v2", false); err != nil {
		t.Fatal(err)
	}
	content, _, err = st.LatestFrozenSpecShard(f.ID, sr1.ID)
	if err != nil || content != "draft" {
		t.Fatalf("最新冻结版应仍为 v1: (%q,%v)", content, err)
	}
}
