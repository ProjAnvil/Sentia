// kanban_test.go: store-layer tests for the group kanban boards (spec 2026-11-19-kanban-group-board)
// — PM run staging (effective-run rules + aux columns + owner filter), Dev shard staging
// (spec/plan/pipeline precedence + assignee filter), QA status mapping + mine matching,
// and the per-column truncation cap. Same hand-built-DB rationale as feature_repos_test.go.
package store

import (
	"testing"
	"time"

	"sentia/internal/model"
)

// openKanbanStore extends openSysReqGlobalStore with the workflow tables (PM board input).
func openKanbanStore(t *testing.T) *Store {
	t.Helper()
	s := openSysReqGlobalStore(t)
	if err := s.DB().AutoMigrate(&model.WorkflowRun{}, &model.WorkflowNode{}); err != nil {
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

func TestKanbanPMBoardStagesByEffectiveRun(t *testing.T) {
	s := openKanbanStore(t)
	e := kanbanSeed(t, s)
	cards, err := s.KanbanPMBoard([]int64{e.p1.ID}, false, "")
	if err != nil {
		t.Fatal(err)
	}
	byCol := kanbanByColumn(cards)
	if len(byCol["B1"]) != 1 || byCol["B1"][0].Key != "BR0001" {
		t.Fatalf("BR0001 should stage on B1, got %+v", byCol["B1"])
	}
	if got := byCol["B1"][0].Meta.Badge; got != "waiting_gate" {
		t.Fatalf("BR0001 badge = %q, want waiting_gate", got)
	}
	if len(byCol["no_run"]) != 1 || byCol["no_run"][0].Key != "BR0002" {
		t.Fatalf("BR0002 should stage on no_run, got %+v", byCol["no_run"])
	}
	// f3: done trunk loses to the newer active branch at B4.
	if len(byCol["B4"]) != 1 || byCol["B4"][0].Key != "BR0003" {
		t.Fatalf("BR0003 should stage on B4 via the active branch run, got %+v", byCol["B4"])
	}
	if got := byCol["B4"][0].Meta.RunKey; got != "WR0003" {
		t.Fatalf("BR0003 run_key = %q, want WR0003", got)
	}
	// Route carries the nested key path.
	if got := byCol["B1"][0].Route; got != "/projects/P0001/features/F0001" {
		t.Fatalf("BR0001 route = %q", got)
	}
	// mine filter (feature owner, name string): Alice owns f1/f3 only.
	mine, err := s.KanbanPMBoard([]int64{e.p1.ID}, false, "Alice")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range mine {
		if c.Key == "BR0002" {
			t.Fatal("mine=Alice must not include Bob's BR0002")
		}
	}
	if len(mine) != 2 {
		t.Fatalf("mine=Alice card count = %d, want 2", len(mine))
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
	if len(byCol["no_spec"]) != 1 || byCol["no_spec"][0].Key != "SR0001" {
		t.Fatalf("SR0001 should stage on no_spec, got %+v", byCol["no_spec"])
	}
	// srB has spec+plan and a coding pipeline → implementing, not plan.
	if len(byCol["implementing"]) != 1 || byCol["implementing"][0].Key != "SR0002" {
		t.Fatalf("SR0002 should stage on implementing, got %+v", byCol)
	}
	if got := byCol["implementing"][0].Meta.RepoName; got != "payment" {
		t.Fatalf("SR0002 repo = %q, want payment", got)
	}
	if got := byCol["implementing"][0].Route; got != "/projects/P0001/features/F0001?tab=spec&sr=SR0002" {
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

func TestKanbanQABoardStatusAndMine(t *testing.T) {
	s := openKanbanStore(t)
	e := kanbanSeed(t, s)
	cards, err := s.KanbanQABoard([]int64{e.p1.ID}, false, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	byCol := kanbanByColumn(cards)
	for _, col := range []string{"open", "rejected", "wont_fix"} {
		if len(byCol[col]) != 1 {
			t.Fatalf("column %s = %+v, want exactly one card", col, byCol[col])
		}
	}
	if got := byCol["rejected"][0].Meta.RejectReason; got != "cannot reproduce" {
		t.Fatalf("rejected card reason = %q", got)
	}
	if got := byCol["rejected"][0].Route; got != "/projects/P0001/defects/DF0001" {
		t.Fatalf("rejected card route = %q", got)
	}
	// mine matches created_by(name) OR assignee_id: Quinn hits both DF0001 (assignee+creator) and DF0003 (creator).
	mine, err := s.KanbanQABoard([]int64{e.p1.ID}, false, "Quinn", e.qa.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(mine) != 2 {
		t.Fatalf("mine cards = %d, want 2 (DF0001+DF0003)", len(mine))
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
