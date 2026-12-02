package store

import (
	"context"
	"strconv"

	"gorm.io/gorm"

	"sentia/internal/model"
)

// KBChange is the outbox row type exposed to observers. It aliases the model
// so store callers and observers share one type without a conversion layer.
type KBChange = model.KBChange

// KBChangeProjectUnknown marks a legacy outbox row whose owning project could
// not be resolved from its feature. Such rows are never claimed by a sync;
// they stay pending for manual attention.
const KBChangeProjectUnknown int64 = -1

// featureProjectID resolves the project that owns a feature inside tx. It is
// called before a delete removes the feature row, so deletion events keep
// their project instead of falling back to the unknown sentinel.
func featureProjectID(tx *gorm.DB, featureID int64) int64 {
	if featureID <= 0 {
		return KBChangeProjectUnknown
	}
	var found []int64
	if err := tx.Model(&model.Feature{}).Where("id = ?", featureID).Pluck("project_id", &found).Error; err != nil || len(found) == 0 {
		return KBChangeProjectUnknown
	}
	return found[0]
}

// KBObserver receives a knowledge-change event after the store transaction
// containing the change has committed. Notifications are synchronous.
type KBObserver interface {
	OnKnowledgeChanged(change KBChange)
}

type kbCollectorContextKey struct{}

// kbChangeCollector travels with the transaction through its context, so every
// statement derived from tx sees the same collector without a package-global
// side channel. The context is set on the transaction statement directly: using
// gorm.DB.Set would turn the clone-per-statement transaction handle into a
// reused statement and leak WHERE clauses between writes.
type kbChangeCollector struct {
	changes []model.KBChange
}

// RegisterKBObserver adds a post-commit knowledge-change observer. The store
// keeps a snapshot of the registration list at notification time, so an
// observer registered mid-flight does not see half of a notification round.
func (s *Store) RegisterKBObserver(o KBObserver) {
	if o == nil {
		return
	}
	s.kbObserverMu.Lock()
	defer s.kbObserverMu.Unlock()
	s.kbObservers = append(s.kbObservers, o)
}

// inKBTx runs fn in one transaction and records the KB changes fn writes
// through tx. Outbox rows commit with the data; observers are called only after
// a successful commit. A rollback discards both the data and the events.
//
// The lock is held only for the transaction, not for observer dispatch: a
// post-commit observer runs its task through RunKBObserverTask. Many store
// paths read before they write inside one transaction, and SQLite's snapshot
// upgrade fails immediately with SQLITE_BUSY (busy_timeout does not apply) if
// another writer commits in between. Serializing those transactions against
// observer materialization keeps the normal delivery path from breaking
// unrelated writes.
func (s *Store) inKBTx(fn func(tx *gorm.DB) error) error {
	s.kbWriteMu.Lock()
	recorded, err := s.kbTx(fn)
	s.kbWriteMu.Unlock()
	if err != nil {
		return err
	}
	if len(recorded) > 0 {
		s.notifyKBObservers(recorded)
	}
	return nil
}

func (s *Store) kbTx(fn func(tx *gorm.DB) error) ([]model.KBChange, error) {
	collector := &kbChangeCollector{}
	var recorded []model.KBChange
	err := s.db.Transaction(func(tx *gorm.DB) error {
		tx.Statement.Context = context.WithValue(tx.Statement.Context, kbCollectorContextKey{}, collector)
		if err := fn(tx); err != nil {
			return err
		}
		recorded = append([]model.KBChange(nil), collector.changes...)
		return nil
	})
	return recorded, err
}

// RunKBObserverTask runs one observer materialization under the KB write lock.
// It must not call inKBTx: the lock is not reentrant.
func (s *Store) RunKBObserverTask(fn func()) {
	if fn == nil {
		return
	}
	s.kbWriteMu.Lock()
	defer s.kbWriteMu.Unlock()
	fn()
}

// notifyKBObservers dispatches one event per (scope, entity_id) in a committed
// transaction. Repeated writes to the same entity leave every outbox row in
// place but only produce one observer event.
func (s *Store) notifyKBObservers(changes []model.KBChange) {
	s.kbObserverMu.Lock()
	observers := append([]KBObserver(nil), s.kbObservers...)
	s.kbObserverMu.Unlock()

	seen := make(map[string]bool, len(changes))
	for _, change := range changes {
		key := strconv.FormatInt(change.ProjectID, 10) + "\x00" + change.Scope + "\x00" + strconv.FormatInt(change.EntityID, 10)
		if seen[key] {
			continue
		}
		seen[key] = true
		for _, o := range observers {
			o.OnKnowledgeChanged(change)
		}
	}
}

// recordKBChangeForResult records a change only when the write it follows
// affected at least one row. It is the store-wide filter for no-op updates:
// SQLite reports RowsAffected=1 even when a column is set to its current value,
// so content comparison is deliberately left to materialization.
func recordKBChangeForResult(tx *gorm.DB, res *gorm.DB, scope string, entityID, featureID, projectID int64) error {
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return nil
	}
	return recordKBChange(tx, scope, entityID, featureID, projectID)
}

// recordKBChange inserts one outbox row in the same transaction as the write
// that changed the entity. Callers must skip it when their write affected zero
// rows; content comparison belongs to the materialization step, not here.
// projectID is explicit: a delete may remove the feature row before its change
// is recorded, so deriving the owner from the feature table here would lose it.
func recordKBChange(tx *gorm.DB, scope string, entityID, featureID, projectID int64) error {
	change := KBChange{
		ProjectID: projectID,
		Scope:     scope,
		EntityID:  entityID,
		FeatureID: featureID,
		ChangedAt: Now(),
	}
	// Raw INSERT on the transaction handle: a GORM Create would inherit the
	// preceding write's cached statement model when several writes share tx.
	res := tx.Exec(`INSERT INTO app_kb_changes(project_id, scope, entity_id, feature_id, changed_at) VALUES(?,?,?,?,?)`,
		projectID, scope, entityID, featureID, change.ChangedAt)
	if res.Error != nil {
		return res.Error
	}
	if value := tx.Statement.Context.Value(kbCollectorContextKey{}); value != nil {
		if collector, ok := value.(*kbChangeCollector); ok {
			collector.changes = append(collector.changes, change)
		}
	}
	return nil
}
