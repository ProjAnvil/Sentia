// keys.go (store): one-time backfill of human-readable keys onto legacy rows and the
// partial unique indexes enforcing key uniqueness (human-key spec). Runs inside migrateBase
// after AutoMigrate: rows predating the key column migrate as ” (the column default) and
// are re-keyed through the same keys.Next allocator the create hook uses, so the counters
// and the data stay consistent. Idempotent: keyed rows are skipped, repeated runs are no-ops.
package store

import (
	"fmt"

	"gorm.io/gorm"

	"sentia/internal/keys"
	"sentia/internal/logx"
)

// backfillKeys walks the 12-entity registry in order; each table is re-keyed in one
// transaction (rows with key=” by id ASC), then the per-table partial unique index is
// (re-)ensured. The index is partial (WHERE key <> ”) on purpose: the migration path where
// a fresh ” column lands on a populated table, and any create path that bypasses GORM,
// would otherwise collide multiple ” rows inside a plain unique index. Issued keys are
// still globally unique per table — the ” state simply means "not yet issued".
func (s *Store) backfillKeys() error {
	for _, e := range keys.Registry() {
		if err := s.backfillKeysFor(e); err != nil {
			return err
		}
		if err := s.db.Exec(fmt.Sprintf(
			`CREATE UNIQUE INDEX IF NOT EXISTS idx_%s_key ON %s("key") WHERE "key" <> ''`, e.Table, e.Table)).Error; err != nil {
			return fmt.Errorf("key unique index %s: %w", e.Table, err)
		}
	}
	return nil
}

// backfillKeysFor re-keys one table's empty-key rows (id ASC) through keys.Next on the same
// transaction, so the per-prefix counter advances in lockstep with the rows it names.
// UpdateColumn (not Update): GORM's auto-touch would stamp updated_at with the driver-local
// clock, tripping the features UTC re-stamp migration and mutating unrelated columns.
func (s *Store) backfillKeysFor(e keys.Entry) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var ids []int64
		if err := tx.Model(e.Model).Where(`"key" = ''`).Order("id ASC").Pluck("id", &ids).Error; err != nil {
			return fmt.Errorf("key backfill scan %s: %w", e.Table, err)
		}
		for _, id := range ids {
			k, err := keys.Next(tx, e.Prefix)
			if err != nil {
				return fmt.Errorf("key backfill %s#%d: %w", e.Table, id, err)
			}
			if err := tx.Model(e.Model).Where("id = ?", id).UpdateColumn("key", k).Error; err != nil {
				return fmt.Errorf("key backfill %s#%d: %w", e.Table, id, err)
			}
		}
		if len(ids) > 0 {
			logx.Component(logx.ComponentStore).Info(fmt.Sprintf("store: backfilled %d human keys onto %s", len(ids), e.Table))
		}
		return nil
	})
}
