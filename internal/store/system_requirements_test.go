// system_requirements_test.go：系统需求实体（规格 §9.3）的 store 层测试——
// CRUD 投影与「一键默认拆分」的 1:1 展开与幂等。
package store

import (
	"testing"

	"sentia/internal/model"
)

// TestSystemRequirementCRUD 建改删查 + repo 名/条目标题投影。
func TestSystemRequirementCRUD(t *testing.T) {
	s := openMaterialStore(t)
	p := matProject(t, s, "proj")
	r1, r2 := matRepo(t, s, p, "order-svc"), matRepo(t, s, p, "stock-svc")
	f1 := matFeature(t, s, p, "下单优化", 0)
	q1 := matRequirement(t, s, f1, "创建订单")

	sr1 := &model.SystemRequirement{FeatureID: f1.ID, RepoID: r1.ID, RequirementID: q1.ID,
		Title: "创建订单", Description: "d", CreatedBy: "tester"}
	if err := s.CreateSystemRequirement(sr1); err != nil {
		t.Fatal(err)
	}
	if sr1.ID == 0 {
		t.Fatal("创建后应回填 ID")
	}
	// 第二条：无条目溯源的技术性需求（RequirementID=0）
	sr2 := &model.SystemRequirement{FeatureID: f1.ID, RepoID: r2.ID, Title: "幂等消费"}
	if err := s.CreateSystemRequirement(sr2); err != nil {
		t.Fatal(err)
	}

	list, err := s.ListSystemRequirements(f1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("应列出 2 条, got %d", len(list))
	}
	if list[0].RepoName != "order-svc" || list[0].RequirementTitle != "创建订单" {
		t.Fatalf("投影不符: %+v", list[0])
	}
	if list[1].RepoName != "stock-svc" || list[1].RequirementTitle != "" {
		t.Fatalf("无溯源条目标题应为空: %+v", list[1])
	}

	// 改挂 r1 → r2：repo 投影跟随
	sr1.RepoID = r2.ID
	sr1.Title = "创建订单(改挂)"
	if err := s.UpdateSystemRequirement(sr1); err != nil {
		t.Fatal(err)
	}
	list, _ = s.ListSystemRequirements(f1.ID)
	if len(list) != 2 || list[0].RepoName != "stock-svc" || list[0].Title != "创建订单(改挂)" {
		t.Fatalf("改挂后不符: %+v", list[0])
	}

	// 删一条：剩 1 条；GetSystemRequirement 查不到
	if err := s.DeleteSystemRequirement(sr2.ID); err != nil {
		t.Fatal(err)
	}
	list, _ = s.ListSystemRequirements(f1.ID)
	if len(list) != 1 {
		t.Fatalf("删除后应剩 1 条, got %d", len(list))
	}
	if _, err := s.GetSystemRequirement(sr2.ID); err == nil {
		t.Fatal("已删除的系统需求应查不到")
	}
}

// TestGenerateDefaultSystemRequirementsIdempotent 默认拆分（规格 §9.3）：
// requirement_repos 逐行 1:1 展开（标题 = 条目标题 @ repo 名，描述继承条目），
// 幂等：已存在同 (requirement, repo) 展开不重复建；空挂靠返回 0 不报错。
func TestGenerateDefaultSystemRequirementsIdempotent(t *testing.T) {
	s := openMaterialStore(t)
	p := matProject(t, s, "proj")
	r1, r2 := matRepo(t, s, p, "order-svc"), matRepo(t, s, p, "pay-svc")
	f1 := matFeature(t, s, p, "下单优化", 0)
	q1, q2 := matRequirement(t, s, f1, "下单"), matRequirement(t, s, f1, "支付")
	matAttach(t, s, q1, r1.ID, r2.ID)
	matAttach(t, s, q2, r2.ID)

	// 第一次：q1×(r1,r2) + q2×r2 = 3 条
	created, err := s.GenerateDefaultSystemRequirements(f1.ID, "tester")
	if err != nil || created != 3 {
		t.Fatalf("首次拆分应建 3 条, got %d, err %v", created, err)
	}
	list, _ := s.ListSystemRequirements(f1.ID)
	if len(list) != 3 {
		t.Fatalf("应列出 3 条, got %d", len(list))
	}
	wantTitles := []string{"下单 @ order-svc", "下单 @ pay-svc", "支付 @ pay-svc"}
	for i, w := range wantTitles {
		if list[i].Title != w {
			t.Fatalf("第 %d 条标题不符: got %q want %q", i, list[i].Title, w)
		}
		// 描述继承条目（matRequirement 生成时非空）
		if list[i].Description == "" {
			t.Fatalf("第 %d 条描述应继承条目", i)
		}
	}

	// 第二次：全组合已存在，不重复建
	created, err = s.GenerateDefaultSystemRequirements(f1.ID, "tester")
	if err != nil || created != 0 {
		t.Fatalf("重复拆分应建 0 条, got %d, err %v", created, err)
	}
	list, _ = s.ListSystemRequirements(f1.ID)
	if len(list) != 3 {
		t.Fatalf("重复拆分后仍应 3 条, got %d", len(list))
	}

	// 人工为已有组合补拆一条（同 (q1,r1) 再拆），默认拆分仍不重复建
	if err := s.CreateSystemRequirement(&model.SystemRequirement{FeatureID: f1.ID,
		RepoID: r1.ID, RequirementID: q1.ID, Title: "下单-扣库存"}); err != nil {
		t.Fatal(err)
	}
	created, err = s.GenerateDefaultSystemRequirements(f1.ID, "tester")
	if err != nil || created != 0 {
		t.Fatalf("同组合人工拆分后默认拆分应建 0 条, got %d, err %v", created, err)
	}

	// 新条目挂新组合：只补缺失的那一条
	q3 := matRequirement(t, s, f1, "对账")
	matAttach(t, s, q3, r1.ID)
	created, err = s.GenerateDefaultSystemRequirements(f1.ID, "tester")
	if err != nil || created != 1 {
		t.Fatalf("新组合应只补 1 条, got %d, err %v", created, err)
	}
	list, _ = s.ListSystemRequirements(f1.ID)
	if len(list) != 5 {
		t.Fatalf("最终应 5 条（3 默认 + 1 人工 + 1 补建）, got %d", len(list))
	}

	// 空挂靠 feature：返回 0 不报错（规格 §9.8：空态引导回 B2，不静默补）
	f2 := matFeature(t, s, p, "未挂靠", 0)
	created, err = s.GenerateDefaultSystemRequirements(f2.ID, "tester")
	if err != nil || created != 0 {
		t.Fatalf("空挂靠应建 0 条, got %d, err %v", created, err)
	}
}
