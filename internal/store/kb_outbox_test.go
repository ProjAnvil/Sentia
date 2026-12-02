package store

import (
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"sentia/internal/model"
)

func kbOutboxStore(t *testing.T) *Store {
	t.Helper()
	s, err := OpenPlain(t.TempDir()+"/kb_outbox.db", nil)
	if err != nil {
		t.Fatalf("OpenPlain: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func kbOutboxRecord(t *testing.T, s *Store, scope string, entityID, featureID, projectID int64) {
	t.Helper()
	if err := s.inKBTx(func(tx *gorm.DB) error {
		return recordKBChange(tx, scope, entityID, featureID, projectID)
	}); err != nil {
		t.Fatalf("record KB change: %v", err)
	}
}

func TestKBOutboxListPendingDeduplicatesKeepingNewest(t *testing.T) {
	s := kbOutboxStore(t)
	kbOutboxRecord(t, s, "feature", 7, 7, 7)
	kbOutboxRecord(t, s, "feature", 7, 7, 7)
	kbOutboxRecord(t, s, "release", 3, 7, 7)

	pending, err := s.ListPendingKBChanges(10)
	if err != nil {
		t.Fatalf("ListPendingKBChanges: %v", err)
	}
	if len(pending) != 2 {
		t.Fatalf("pending changes = %d, want 2 after dedupe", len(pending))
	}
	byScope := map[string]int64{}
	for _, change := range pending {
		byScope[change.Scope] = change.ID
	}
	if _, ok := byScope["feature"]; !ok {
		t.Fatalf("feature change missing from %+v", pending)
	}
	if _, ok := byScope["release"]; !ok {
		t.Fatalf("release change missing from %+v", pending)
	}
	var all []struct {
		ID     int64
		Scope  string
		Entity int64
	}
	if err := s.DB().Table("app_kb_changes").Select("id, scope, entity_id").Order("id").Scan(&all).Error; err != nil {
		t.Fatalf("read outbox rows: %v", err)
	}
	if byScope["feature"] != all[1].ID {
		t.Errorf("deduped feature row id = %d, want newest id %d", byScope["feature"], all[1].ID)
	}
}

func TestKBOutboxMarkProcessedRemovesFromPoll(t *testing.T) {
	s := kbOutboxStore(t)
	kbOutboxRecord(t, s, "feature", 1, 1, 7)
	kbOutboxRecord(t, s, "feature", 2, 2, 7)

	pending, err := s.ListPendingKBChanges(10)
	if err != nil {
		t.Fatalf("ListPendingKBChanges: %v", err)
	}
	if len(pending) != 2 {
		t.Fatalf("pending changes = %d, want 2", len(pending))
	}
	ids := []int64{pending[0].ID, pending[1].ID}
	if err := s.MarkKBChangesProcessed(ids); err != nil {
		t.Fatalf("MarkKBChangesProcessed: %v", err)
	}
	after, err := s.ListPendingKBChanges(10)
	if err != nil {
		t.Fatalf("ListPendingKBChanges after mark: %v", err)
	}
	if len(after) != 0 {
		t.Errorf("pending changes after mark = %d, want 0", len(after))
	}
	if err := s.MarkKBChangesProcessed(nil); err != nil {
		t.Fatalf("MarkKBChangesProcessed(nil): %v", err)
	}
}

func TestKBOutboxClearForFeature(t *testing.T) {
	s := kbOutboxStore(t)
	kbOutboxRecord(t, s, "feature", 1, 1, 7)
	kbOutboxRecord(t, s, "spec", 1, 1, 7)
	kbOutboxRecord(t, s, "feature", 2, 2, 7)

	if err := s.ClearKBChangesForFeature(1); err != nil {
		t.Fatalf("ClearKBChangesForFeature: %v", err)
	}
	pending, err := s.ListPendingKBChanges(10)
	if err != nil {
		t.Fatalf("ListPendingKBChanges: %v", err)
	}
	if len(pending) != 1 || pending[0].FeatureID != 2 {
		t.Fatalf("pending changes after clear = %+v, want only feature 2", pending)
	}
}

func TestKBOutboxPollSurvivesRestartWithoutObserver(t *testing.T) {
	path := t.TempDir() + "/kb_restart.db"
	first, err := OpenPlain(path, nil)
	if err != nil {
		t.Fatalf("first OpenPlain: %v", err)
	}
	// No observer registered: simulates a crash between commit and dispatch.
	kbOutboxRecord(t, first, "feature", 11, 11, 7)
	if err := first.Close(); err != nil {
		t.Fatalf("close first store: %v", err)
	}

	restarted, err := OpenPlain(path, nil)
	if err != nil {
		t.Fatalf("restart OpenPlain: %v", err)
	}
	t.Cleanup(func() { _ = restarted.Close() })
	restarted.RegisterKBObserver(&kbTxTestObserver{})

	pending, err := restarted.ListPendingKBChanges(10)
	if err != nil {
		t.Fatalf("ListPendingKBChanges after restart: %v", err)
	}
	if len(pending) != 1 || pending[0].FeatureID != 11 {
		t.Fatalf("pending changes after restart = %+v, want one row for feature 11", pending)
	}
}

func TestKBOutboxLimitAppliesAfterDedupe(t *testing.T) {
	s := kbOutboxStore(t)
	for id := int64(1); id <= 3; id++ {
		kbOutboxRecord(t, s, "feature", id, id, 7)
		kbOutboxRecord(t, s, "feature", id, id, 7)
	}
	pending, err := s.ListPendingKBChanges(2)
	if err != nil {
		t.Fatalf("ListPendingKBChanges: %v", err)
	}
	if len(pending) != 2 {
		t.Fatalf("pending changes with limit 2 = %d, want 2", len(pending))
	}
}

func TestKBOutboxClaimIsProjectScopedAndExclusive(t *testing.T) {
	s := kbOutboxStore(t)
	for _, projectID := range []int64{7, 8} {
		if err := s.DB().Exec(`INSERT INTO app_kb_changes(scope, entity_id, feature_id, changed_at, project_id)
			VALUES('feature',?,?,?,?)`, projectID, projectID, Now(), projectID).Error; err != nil {
			t.Fatalf("insert outbox row: %v", err)
		}
	}

	claimed, err := s.ClaimPendingKBChanges(7, 10)
	if err != nil {
		t.Fatalf("ClaimPendingKBChanges: %v", err)
	}
	if len(claimed) != 1 || claimed[0].ProjectID != 7 {
		t.Fatalf("claimed changes = %+v, want one row of project 7", claimed)
	}
	again, err := s.ClaimPendingKBChanges(7, 10)
	if err != nil {
		t.Fatalf("second ClaimPendingKBChanges: %v", err)
	}
	if len(again) != 0 {
		t.Fatalf("second claim = %+v, want no rows until the claim is released", again)
	}
	other, err := s.ClaimPendingKBChanges(8, 10)
	if err != nil {
		t.Fatalf("claim for project 8: %v", err)
	}
	if len(other) != 1 || other[0].ProjectID != 8 {
		t.Fatalf("project 8 claim = %+v, want one row of project 8", other)
	}

	ids := []int64{claimed[0].ID}
	if err := s.ReleaseKBChangeClaims(ids); err != nil {
		t.Fatalf("ReleaseKBChangeClaims: %v", err)
	}
	reclaimed, err := s.ClaimPendingKBChanges(7, 10)
	if err != nil {
		t.Fatalf("reclaim: %v", err)
	}
	if len(reclaimed) != 1 {
		t.Fatalf("reclaimed changes = %+v, want one row after release", reclaimed)
	}
	if err := s.MarkKBChangesProcessed(ids); err != nil {
		t.Fatalf("MarkKBChangesProcessed: %v", err)
	}
	done, err := s.ClaimPendingKBChanges(7, 10)
	if err != nil {
		t.Fatalf("claim after mark: %v", err)
	}
	if len(done) != 0 {
		t.Fatalf("claim after mark = %+v, want no rows", done)
	}
}

func TestKBOutboxStaleClaimIsReclaimable(t *testing.T) {
	s := kbOutboxStore(t)
	if err := s.DB().Exec(`INSERT INTO app_kb_changes(scope, entity_id, feature_id, changed_at, project_id)
		VALUES('feature', 7, 7, ?, 7)`, Now()).Error; err != nil {
		t.Fatalf("insert outbox row: %v", err)
	}
	stale := Now().Add(-KBChangeClaimTTL - time.Minute)
	if err := s.DB().Model(&KBChange{}).Where("1 = 1").Update("claimed_at", stale).Error; err != nil {
		t.Fatalf("stamp stale claim: %v", err)
	}

	claimed, err := s.ClaimPendingKBChanges(7, 10)
	if err != nil {
		t.Fatalf("ClaimPendingKBChanges: %v", err)
	}
	if len(claimed) != 1 {
		t.Fatalf("stale claim recovery = %+v, want one reclaimed row", claimed)
	}
}

func TestKBObserverTaskSerializesWithKBTransactions(t *testing.T) {
	s := kbOutboxStore(t)
	project := &model.Project{Name: "kb-concurrency"}
	if err := s.DB().Create(project).Error; err != nil {
		t.Fatalf("create project: %v", err)
	}
	const count = 24
	srIDs := make([]int64, 0, count)
	for i := 0; i < count; i++ {
		f := &model.Feature{ProjectID: project.ID, Title: "concurrent feature", State: "draft",
			CreatedAt: Now(), UpdatedAt: Now()}
		if err := s.DB().Create(f).Error; err != nil {
			t.Fatalf("create feature: %v", err)
		}
		sr := &model.SystemRequirement{FeatureID: f.ID, Title: "concurrent SR", CreatedAt: Now(), UpdatedAt: Now()}
		if err := s.DB().Create(sr).Error; err != nil {
			t.Fatalf("create system requirement: %v", err)
		}
		srIDs = append(srIDs, sr.ID)
	}

	var wg sync.WaitGroup
	errs := make(chan error, count)
	for _, id := range srIDs {
		wg.Add(2)
		go func(id int64) {
			defer wg.Done()
			errs <- s.DeleteSystemRequirement(id)
		}(id)
		go func(id int64) {
			defer wg.Done()
			s.RunKBObserverTask(func() { _ = s.ClearKBChangesForFeature(id) })
		}(id)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("concurrent KB write failed: %v", err)
		}
	}
}
