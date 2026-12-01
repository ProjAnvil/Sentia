package store

import (
	"testing"

	"gorm.io/gorm"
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

func kbOutboxRecord(t *testing.T, s *Store, scope string, entityID, featureID int64) {
	t.Helper()
	if err := s.inKBTx(func(tx *gorm.DB) error {
		return recordKBChange(tx, scope, entityID, featureID)
	}); err != nil {
		t.Fatalf("record KB change: %v", err)
	}
}

func TestKBOutboxListPendingDeduplicatesKeepingNewest(t *testing.T) {
	s := kbOutboxStore(t)
	kbOutboxRecord(t, s, "feature", 7, 7)
	kbOutboxRecord(t, s, "feature", 7, 7)
	kbOutboxRecord(t, s, "release", 3, 7)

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
	kbOutboxRecord(t, s, "feature", 1, 1)
	kbOutboxRecord(t, s, "feature", 2, 2)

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
	kbOutboxRecord(t, s, "feature", 1, 1)
	kbOutboxRecord(t, s, "spec", 1, 1)
	kbOutboxRecord(t, s, "feature", 2, 2)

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
	kbOutboxRecord(t, first, "feature", 11, 11)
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
		kbOutboxRecord(t, s, "feature", id, id)
		kbOutboxRecord(t, s, "feature", id, id)
	}
	pending, err := s.ListPendingKBChanges(2)
	if err != nil {
		t.Fatalf("ListPendingKBChanges: %v", err)
	}
	if len(pending) != 2 {
		t.Fatalf("pending changes with limit 2 = %d, want 2", len(pending))
	}
}
