package store

import (
	"strconv"

	"gorm.io/gorm"

	"sentia/internal/model"
)

// KBChange is the outbox row type exposed to observers. It aliases the model
// so store callers and observers share one type without a conversion layer.
type KBChange = model.KBChange

// KBObserver receives a knowledge-change event after the store transaction
// containing the change has committed. Notifications are synchronous.
type KBObserver interface {
	OnKnowledgeChanged(change KBChange)
}

const kbChangeCollectorKey = "kb:change-collector"

// kbChangeCollector travels with the transaction through GORM statement
// settings, so recordKBChange can append a change from any write function that
// receives the transaction handle without a package-global side channel.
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
func (s *Store) inKBTx(fn func(tx *gorm.DB) error) error {
	collector := &kbChangeCollector{}
	var recorded []model.KBChange
	err := s.db.Transaction(func(tx *gorm.DB) error {
		tx = tx.Set(kbChangeCollectorKey, collector)
		if err := fn(tx); err != nil {
			return err
		}
		recorded = append([]model.KBChange(nil), collector.changes...)
		return nil
	})
	if err != nil {
		return err
	}
	if len(recorded) > 0 {
		s.notifyKBObservers(recorded)
	}
	return nil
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
		key := change.Scope + "\x00" + strconv.FormatInt(change.EntityID, 10)
		if seen[key] {
			continue
		}
		seen[key] = true
		for _, o := range observers {
			o.OnKnowledgeChanged(change)
		}
	}
}

// recordKBChange inserts one outbox row in the same transaction as the write
// that changed the entity. Callers must skip it when their write affected zero
// rows; content comparison belongs to the materialization step, not here.
func recordKBChange(tx *gorm.DB, scope string, entityID, featureID int64) error {
	change := model.KBChange{
		Scope:     scope,
		EntityID:  entityID,
		FeatureID: featureID,
		ChangedAt: Now(),
	}
	if err := tx.Create(&change).Error; err != nil {
		return err
	}
	if value, ok := tx.Get(kbChangeCollectorKey); ok {
		if collector, ok := value.(*kbChangeCollector); ok {
			collector.changes = append(collector.changes, change)
		}
	}
	return nil
}
