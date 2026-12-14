package store

import (
	"testing"
	"time"

	"sentia/internal/model"
)

func openKanbanStore(t *testing.T) *Store {
	t.Helper()
	s := openSysReqGlobalStore(t)
	if err := s.DB().AutoMigrate(&model.WorkflowRun{}, &model.WorkflowNode{}, &model.Release{}); err != nil {
		t.Fatal(err)
	}
	return s
}

// kanbanEnv seeds: p1/{f1 by Alice (run waiting at B1), f2 by Bob (no run), f3 by Alice
// (trunk done + newer active branch at B4)}; each feature carries one requirement row.
type kanbanEnv struct {
	p1   *model.Project
	f1   *model.Feature
	q1   *model.Requirement
	q2   *model.Requirement // f2's requirement (no run)
	q3   *model.Requirement // f3's requirement (branch run wins over done trunk)
	r1   *model.WorkflowRun
	brn  *model.WorkflowRun
	qa   *model.User // assignee user for dev/qa mine filters
	srA  *model.SystemRequirement
	srB  *model.SystemRequirement
	dfRe *model.Defect
}

func kanbanSeed(t *testing.T, s *Store) *kanbanEnv {
	t.Helper()
	e := &kanbanEnv{}
	e.p1 = matProject(t, s, "Kanban Bank")
	e.p1.Key = "P0001"
	if err := s.DB().Model(e.p1).Update("key", e.p1.Key).Error; err != nil {
		t.Fatal(err)
	}
	e.qa = &model.User{Email: "qa@x", Name: "Quinn", PasswordHash: "x"}
	if err := s.DB().Create(e.qa).Error; err != nil {
		t.Fatal(err)
	}

	mkFeature := func(title, owner string) *model.Feature {
		f := matFeature(t, s, e.p1, title, 0)
		f.CreatedBy = owner
		f.Key = "F" + title[len(title)-4:] // F0001-style from the title suffix
		if err := s.DB().Model(f).Updates(map[string]any{"created_by": owner, "key": f.Key}).Error; err != nil {
			t.Fatal(err)
		}
		return f
	}
	mkReq := func(f *model.Feature, key, title string) *model.Requirement {
		q := &model.Requirement{Key: key, FeatureID: f.ID, Title: title}
		if err := s.DB().Create(q).Error; err != nil {
			t.Fatal(err)
		}
		return q
	}
	mkRun := func(f *model.Feature, key, status, node string, branchOf int64) *model.WorkflowRun {
		r := &model.WorkflowRun{Key: key, FeatureID: f.ID, Status: status, CurrentNode: node,
			BranchOf: branchOf, CreatedAt: time.Now(), UpdatedAt: time.Now()}
		if err := s.DB().Create(r).Error; err != nil {
			t.Fatal(err)
		}
		return r
	}

	e.f1 = mkFeature("Transfer limit F0001", "Alice")
	e.q1 = mkReq(e.f1, "BR0001", "Limit rule")
	e.r1 = mkRun(e.f1, "WR0001", "waiting_gate", "B1", 0)

	f2 := mkFeature("Report export F0002", "Bob")
	e.q2 = mkReq(f2, "BR0002", "Export format")

	f3 := mkFeature("Audit trail F0003", "Alice")
	e.q3 = mkReq(f3, "BR0003", "Trail retention")
	mkRun(f3, "WR0002", "done", "B8", 0)
	e.brn = mkRun(f3, "WR0003", "running", "B4", 1) // newer active branch outranks the done trunk

	// Dev shards: srA (no spec), srB (spec+plan, running pipeline assigned to Quinn).
	r1 := matRepo(t, s, e.p1, "payment")
	e.srA = &model.SystemRequirement{Key: "SR0001", FeatureID: e.f1.ID, RepoID: r1.ID, Title: "Shard A"}
	e.srB = &model.SystemRequirement{Key: "SR0002", FeatureID: e.f1.ID, RepoID: r1.ID, Title: "Shard B",
		AssigneeID: e.qa.ID}
	if err := s.DB().Create(&[]*model.SystemRequirement{e.srA, e.srB}).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.DB().Exec(`INSERT INTO app_flow_specs(feature_id, system_requirement_id, content, version, status, created_at)
		VALUES(?,?,?,1,'final',?)`, e.f1.ID, e.srB.ID, "spec-b", time.Now().Format(time.RFC3339)).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.DB().Exec(`INSERT INTO app_flow_plans(feature_id, system_requirement_id, content, version, status, created_at)
		VALUES(?,?,?,1,'final',?)`, e.f1.ID, e.srB.ID, "plan-b", time.Now().Format(time.RFC3339)).Error; err != nil {
		t.Fatal(err)
	}
	ap := &model.AgentPipeline{FeatureID: e.f1.ID, RepoID: r1.ID, SystemRequirementID: e.srB.ID, Status: "coding"}
	if err := s.DB().Create(ap).Error; err != nil {
		t.Fatal(err)
	}

	// QA defects: one per interesting status; dfRe rejected with a reason, anchored to f1.
	e.dfRe = &model.Defect{Key: "DF0001", Title: "Wrong limit", Severity: "major", Status: "rejected",
		FeatureID: e.f1.ID, AssigneeID: e.qa.ID, RejectReason: "cannot reproduce",
		CreatedBy: "Quinn", CreatedAt: time.Now(), UpdatedAt: time.Now()}
	dfOpen := &model.Defect{Key: "DF0002", Title: "Export garbled", Severity: "blocker", Status: "open",
		FeatureID: f2.ID, CreatedBy: "Bob", CreatedAt: time.Now(), UpdatedAt: time.Now()}
	dfWont := &model.Defect{Key: "DF0003", Title: "Old crash", Severity: "minor", Status: "wont_fix",
		FeatureID: f2.ID, CreatedBy: "Quinn", CreatedAt: time.Now(), UpdatedAt: time.Now()}
	if err := s.DB().Create(&[]*model.Defect{e.dfRe, dfOpen, dfWont}).Error; err != nil {
		t.Fatal(err)
	}
	return e
}

func kanbanByColumn(cards []KanbanCard) map[string][]KanbanCard {
	out := map[string][]KanbanCard{}
	for _, c := range cards {
		out[c.ColumnID] = append(out[c.ColumnID], c)
	}
	return out
}

func TestKanbanPMBoardStagesFeaturesNotWorkflowNodes(t *testing.T) {
	s := openKanbanStore(t)
	e := kanbanSeed(t, s)
	if err := s.DB().Model(e.f1).Update("state", "in_test").Error; err != nil {
		t.Fatal(err)
	}
	if err := s.DB().Create(&model.Requirement{Key: "BR0004", FeatureID: e.f1.ID, Title: "Second rule"}).Error; err != nil {
		t.Fatal(err)
	}
	extra := matFeature(t, s, e.p1, "Before decomposition", 0)
	if err := s.DB().Model(extra).Updates(map[string]any{"state": "draft", "created_by": "Bob"}).Error; err != nil {
		t.Fatal(err)
	}
	cards, err := s.KanbanPMBoard([]int64{e.p1.ID}, false, "")
	if err != nil {
		t.Fatal(err)
	}
	byCol := kanbanByColumn(cards)
	if len(cards) != 4 || len(byCol["testing"]) != 1 || byCol["testing"][0].Key != "F0001" {
		t.Fatalf("expected one card per product requirement, got %+v", byCol)
	}
	// Route carries the nested key path.
	if got := byCol["testing"][0].Route; got != "/projects/P0001/features/F0001" {
		t.Fatalf("F0001 route = %q", got)
	}
	// mine filter (feature owner, name string): Alice owns f1/f3 only.
	mine, err := s.KanbanPMBoard([]int64{e.p1.ID}, false, "Alice")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range mine {
		if c.Assignee != "Alice" {
			t.Fatal("mine=Alice must not include Bob's features")
		}
	}
	if len(mine) != 2 {
		t.Fatalf("mine=Alice card count = %d, want 2", len(mine))
	}
}

func TestKanbanDevManualAndAgentProgress(t *testing.T) {
	for _, tc := range []struct {
		state, pipeline, want string
	}{
		{"planned", "", "design"},
		{"implementing", "", "design"},
		{"in_test", "", "design"},
		{"released", "", "design"},
		{"planned", "success", "done"},
		{"planned", "waiting_review", "development"},
		{"planned", "failed", "development"},
	} {
		item := SysReqListItem{FeatureState: tc.state, LatestPipelineStatus: tc.pipeline, HasPlan: true, HasSpec: true}
		item.DeliveryComplete = tc.pipeline == "success"
		if tc.pipeline != "" {
			item.LatestPipelineID = 1
		}
		if got := devColumn(item); got != tc.want {
			t.Errorf("feature=%s pipeline=%s: got %s, want %s", tc.state, tc.pipeline, got, tc.want)
		}
	}
}

func TestKanbanDevBoardShardProgression(t *testing.T) {
	s := openKanbanStore(t)
	e := kanbanSeed(t, s)
	cards, err := s.KanbanDevBoard([]int64{e.p1.ID}, false, 0)
	if err != nil {
		t.Fatal(err)
	}
	byCol := kanbanByColumn(cards)
	if len(byCol["design"]) != 1 || byCol["design"][0].Key != "SR0001" {
		t.Fatalf("expected SR0001 in design: %+v", byCol)
	}
	if len(byCol["development"]) != 1 || byCol["development"][0].Key != "SR0002" {
		t.Fatalf("expected SR0002 in development: %+v", byCol)
	}
	if got := byCol["development"][0].Meta.RepoName; got != "payment" {
		t.Fatalf("SR0002 repo = %q, want payment", got)
	}
	if got := byCol["development"][0].Route; got != "/projects/P0001/features/F0001?tab=spec&sr=SR0002" {
		t.Fatalf("SR0002 route = %q", got)
	}
	// mine by assignee id keeps only srB.
	mine, err := s.KanbanDevBoard([]int64{e.p1.ID}, false, e.qa.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(mine) != 1 || mine[0].Key != "SR0002" {
		t.Fatalf("mine cards = %+v, want only SR0002", mine)
	}
}

func TestKanbanTestProgressByShard(t *testing.T) {
	s := openKanbanStore(t)
	e := kanbanSeed(t, s)
	if err := s.DB().Model(&model.AgentPipeline{}).Where("system_requirement_id = ?", e.srB.ID).Update("status", "success").Error; err != nil {
		t.Fatal(err)
	}
	check := func(stage string, total, passed, failed int) {
		t.Helper()
		cards, err := s.KanbanTestBoard([]int64{e.p1.ID}, false, 0)
		if err != nil || len(cards) != 1 || cards[0].ColumnID != stage || cards[0].Meta.Total != total || cards[0].Meta.Passed != passed || cards[0].Meta.Failed != failed {
			t.Fatalf("%s: %+v %v", stage, cards, err)
		}
	}
	check("pending", 0, 0, 0)
	tc := model.TestCase{FeatureID: e.f1.ID, SystemRequirementID: e.srB.ID, Title: "Boundary", Result: "fail"}
	if err := s.DB().Create(&tc).Error; err != nil {
		t.Fatal(err)
	}
	check("testing", 1, 0, 1)
	d := model.Defect{FeatureID: e.f1.ID, TestCaseID: tc.ID, Status: "fixed", Title: "Fixed"}
	if err := s.DB().Create(&d).Error; err != nil {
		t.Fatal(err)
	}
	check("regression", 1, 0, 1)
	if err := s.DB().Model(&tc).Update("result", "pass").Error; err != nil {
		t.Fatal(err)
	}
	check("regression", 1, 1, 0)
	if err := s.DB().Model(&d).Update("status", "verified").Error; err != nil {
		t.Fatal(err)
	}
	check("passed", 1, 1, 0)
}

func TestKanbanQABoardStatusAndMine(t *testing.T) {
	s := openKanbanStore(t)
	e := kanbanSeed(t, s)
	cards, err := s.KanbanQABoard([]int64{e.p1.ID}, false, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	byCol := kanbanByColumn(cards)
	if len(byCol["open"]) != 2 || len(byCol["closed"]) != 1 {
		t.Fatalf("unexpected defect stages: %+v", byCol)
	}
	for _, c := range byCol["open"] {
		if c.Key == "DF0001" && (c.Meta.RejectReason != "cannot reproduce" || c.Route != "/projects/P0001/defects/DF0001") {
			t.Fatalf("rejected card lost detail: %+v", c)
		}
	}

	mine, err := s.KanbanQABoard([]int64{e.p1.ID}, false, "Quinn", e.qa.ID)
	if err != nil || len(mine) != 2 {
		t.Fatalf("mine cards = %+v, want DF0001+DF0003: %v", mine, err)
	}
}

func TestKanbanOpsReleaseScope(t *testing.T) {
	s := openKanbanStore(t)
	e := kanbanSeed(t, s)
	for _, r := range []model.Release{
		{FeatureID: e.f1.ID, Key: "RL0001", Status: "draft", Version: "v1"},
		{FeatureID: e.f1.ID, Key: "RL0002", Status: "archived", Version: "v2"},
		{FeatureID: e.q2.FeatureID, Key: "RL0003", Status: "archived", ProductionStatus: "pending", WebhookStatus: "failed: status 503"},
	} {
		if err := s.DB().Create(&r).Error; err != nil {
			t.Fatal(err)
		}
	}
	cards, err := s.KanbanOpsBoard([]int64{e.p1.ID}, false, "")
	cols := kanbanByColumn(cards)
	if err != nil || len(cols["preparing"]) != 2 || len(cols["pending_release"]) != 1 || !cols["pending_release"][0].Meta.Blocked || cols["pending_release"][0].Route != "/releases?release=RL0003" {
		t.Fatalf("release stages: %+v %v", cols, err)
	}
	if cards, err := s.KanbanOpsBoard(nil, false, ""); err != nil || len(cards) != 0 {
		t.Fatalf("empty scope: %+v %v", cards, err)
	}
	if cards, err := s.KanbanOpsBoard(nil, true, "Alice"); err != nil || len(cards) != 2 {
		t.Fatalf("owner filter: %+v %v", cards, err)
	}
}

func TestTruncateKanbanColumns(t *testing.T) {
	cards := make([]KanbanCard, 2*KanbanColumnLimit+1)
	for i := range cards {
		cards[i] = KanbanCard{ColumnID: "open", Title: "d"}
	}
	cards[0].ColumnID = "verified" // one card in another column survives untouched
	kept, truncated := TruncateKanbanColumns(cards)
	if !truncated {
		t.Fatal("expected truncated=true at 2*limit+1 cards")
	}
	if len(kept) != KanbanColumnLimit+1 {
		t.Fatalf("kept = %d, want %d", len(kept), KanbanColumnLimit+1)
	}
	kept, truncated = TruncateKanbanColumns(cards[:5])
	if truncated || len(kept) != 5 {
		t.Fatalf("small board must pass through: kept=%d truncated=%v", len(kept), truncated)
	}
}
