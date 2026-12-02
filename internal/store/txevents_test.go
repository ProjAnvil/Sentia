package store

import (
	"errors"
	"sync"
	"testing"

	"gorm.io/gorm"

	"sentia/internal/model"
)

type kbTxTestObserver struct {
	mu      sync.Mutex
	changes []model.KBChange
}

func (o *kbTxTestObserver) OnKnowledgeChanged(change model.KBChange) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.changes = append(o.changes, change)
}

func (o *kbTxTestObserver) snapshot() []model.KBChange {
	o.mu.Lock()
	defer o.mu.Unlock()
	out := make([]model.KBChange, len(o.changes))
	copy(out, o.changes)
	return out
}

func newKBTxTestStore(t *testing.T) (*Store, *kbTxTestObserver) {
	t.Helper()
	s, err := OpenPlain(t.TempDir()+"/txevents.db", nil)
	if err != nil {
		t.Fatalf("OpenPlain: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	observer := &kbTxTestObserver{}
	s.RegisterKBObserver(observer)
	return s, observer
}

func kbTxOutboxCount(t *testing.T, s *Store) int64 {
	t.Helper()
	var n int64
	if err := s.DB().Model(&model.KBChange{}).Count(&n).Error; err != nil {
		t.Fatalf("count app_kb_changes: %v", err)
	}
	return n
}

func TestKBTransactionRollbackLeavesNoEventAndNoOutboxRow(t *testing.T) {
	s, observer := newKBTxTestStore(t)
	wantErr := errors.New("rollback the transaction")

	err := s.inKBTx(func(tx *gorm.DB) error {
		if err := recordKBChange(tx, "feature", 11, 11, 7); err != nil {
			return err
		}
		return wantErr
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("inKBTx error = %v, want %v", err, wantErr)
	}
	if n := kbTxOutboxCount(t, s); n != 0 {
		t.Errorf("outbox rows after rollback = %d, want 0", n)
	}
	if got := len(observer.snapshot()); got != 0 {
		t.Errorf("observer events after rollback = %d, want 0", got)
	}
}

func TestKBTransactionCommitFiresObserverOnce(t *testing.T) {
	s, observer := newKBTxTestStore(t)

	if err := s.inKBTx(func(tx *gorm.DB) error {
		return recordKBChange(tx, "feature", 23, 23, 7)
	}); err != nil {
		t.Fatalf("inKBTx: %v", err)
	}
	if n := kbTxOutboxCount(t, s); n != 1 {
		t.Fatalf("outbox rows after commit = %d, want 1", n)
	}
	changes := observer.snapshot()
	if len(changes) != 1 {
		t.Fatalf("observer events = %d, want 1", len(changes))
	}
	got := changes[0]
	if got.ProjectID != 7 || got.Scope != "feature" || got.EntityID != 23 || got.FeatureID != 23 {
		t.Errorf("observer change = %+v, want project_id=7 scope=feature entity_id=23 feature_id=23", got)
	}
	if _, offset := got.ChangedAt.Zone(); offset != 0 {
		t.Errorf("changed_at zone offset = %d, want 0 (UTC)", offset)
	}
}

func TestKBTransactionZeroAffectedRowsDoesNotRecord(t *testing.T) {
	s, observer := newKBTxTestStore(t)

	if err := s.inKBTx(func(tx *gorm.DB) error {
		res := tx.Exec(`UPDATE app_flow_features SET title = ? WHERE id = ?`, "no-op", 987654)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return nil
		}
		return recordKBChange(tx, "feature", 987654, 987654, 7)
	}); err != nil {
		t.Fatalf("inKBTx: %v", err)
	}
	if n := kbTxOutboxCount(t, s); n != 0 {
		t.Errorf("outbox rows with zero affected rows = %d, want 0", n)
	}
	if got := len(observer.snapshot()); got != 0 {
		t.Errorf("observer events with zero affected rows = %d, want 0", got)
	}
}

func TestKBTransactionDedupesObserverEventsAfterCommit(t *testing.T) {
	s, observer := newKBTxTestStore(t)

	if err := s.inKBTx(func(tx *gorm.DB) error {
		for i := 0; i < 10; i++ {
			if err := recordKBChange(tx, "feature", 42, 42, 7); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("inKBTx: %v", err)
	}
	if n := kbTxOutboxCount(t, s); n != 10 {
		t.Errorf("outbox rows = %d, want 10", n)
	}
	changes := observer.snapshot()
	if len(changes) != 1 {
		t.Fatalf("observer events = %d, want 1 after dedupe", len(changes))
	}
	if changes[0].EntityID != 42 || changes[0].FeatureID != 42 {
		t.Errorf("observer change = %+v, want entity_id=42 feature_id=42", changes[0])
	}
}
