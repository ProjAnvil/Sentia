// features_updatedat_backfill_test.go: I2 (final fix wave) — pre-branch
// AdvanceFeature rows carry LOCAL-offset updated_at text (legacy GORM auto-touch;
// e.g. "+08:00" on Asian hosts) while every current write path stamps UTC
// (store.Now). features.updated_at is a time.Time column serialized by the
// ncruces driver as RFC3339 TEXT, and the paginated /features list orders by it
// as stored strings — mixed offsets mis-order the legacy rows until they are
// re-touched. The fix is a settings-gated one-shot backfill (tpl.rollout.backfill
// precedent) re-stamping updated_at from created_at (written UTC by CreateFeature
// since the beginning). Pins: the crafted +08:00 row is backfilled, an already-UTC
// row is untouched, and a guarded re-open never runs it again (idempotent).
package store

import (
	"path/filepath"
	"testing"

	_ "github.com/ncruces/go-sqlite3/driver" // Register the sqlite3 driver
	_ "github.com/ncruces/go-sqlite3/embed"  // Embed the SQLite WASM binary
	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"sentia/internal/model"
)

// seedLegacyFeatures builds a pre-branch-shaped database: ONLY the features table
// exists (no settings yet), carrying one crafted local-offset row and one UTC row.
// Raw INSERT keeps the stored text byte-exact — no driver round-trip.
func seedLegacyFeatures(t *testing.T, path string) {
	t.Helper()
	db, err := gorm.Open(gormlite.Open(path), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Feature{}); err != nil {
		t.Fatalf("seed AutoMigrate: %v", err)
	}
	// Row 1: the legacy shape under test — UTC created_at (CreateFeature precedent)
	// beside a local-offset updated_at written by pre-branch auto-touch. Fractional
	// seconds included: RFC3339Nano is the driver's actual storage format.
	if err := db.Exec(`INSERT INTO app_flow_features (project_id, title, state, created_at, updated_at) VALUES
	  (0, 'legacy-local', 'released', '2026-02-03T04:05:06Z', '2026-03-04T05:06:07.123456789+08:00'),
	  (0, 'already-utc', 'draft',   '2026-01-01T00:00:00Z', '2026-01-01T01:02:03Z')`).Error; err != nil {
		t.Fatalf("seed rows: %v", err)
	}
	sqlDB, _ := db.DB()
	if err := sqlDB.Close(); err != nil {
		t.Fatal(err)
	}
}

func rawFeatureUpdatedAt(t *testing.T, s *Store, id int64) string {
	t.Helper()
	var raw string
	if err := s.DB().Raw(`SELECT updated_at FROM app_flow_features WHERE id = ?`, id).Scan(&raw).Error; err != nil {
		t.Fatalf("read raw features.updated_at: %v", err)
	}
	return raw
}

// TestFeaturesUpdatedAtBackfill: opening the legacy database through OpenPlain
// (migrateBase) re-stamps the local-offset row from its UTC created_at, leaves
// UTC rows alone, sets the one-shot guard, and never fires again on later opens.
func TestFeaturesUpdatedAtBackfill(t *testing.T) {
	path := filepath.Join(t.TempDir(), "backfill.db")
	seedLegacyFeatures(t, path)

	s, err := OpenPlain(path, nil)
	if err != nil {
		t.Fatalf("OpenPlain: %v", err)
	}

	// The crafted +08:00 row is re-stamped from created_at (byte-exact UTC text).
	if got := rawFeatureUpdatedAt(t, s, 1); got != "2026-02-03T04:05:06Z" {
		t.Errorf("legacy local-offset row updated_at = %q, want %q (backfilled from created_at)", got, "2026-02-03T04:05:06Z")
	}
	// The already-UTC row is untouched.
	if got := rawFeatureUpdatedAt(t, s, 2); got != "2026-01-01T01:02:03Z" {
		t.Errorf("already-UTC row updated_at = %q, want it unchanged (%q)", got, "2026-01-01T01:02:03Z")
	}
	// The one-shot guard is persisted (tpl.rollout.backfill shape).
	if got := s.GetSetting("scale.updatedat.backfill"); got != "1" {
		t.Errorf("setting scale.updatedat.backfill = %q, want 1", got)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	// Idempotency: re-craft a local-offset value directly, then re-open — the
	// guard must prevent the migration from running a second time.
	s2, err := OpenPlain(path, nil)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer s2.Close()
	if err := s2.DB().Exec(`UPDATE app_flow_features SET updated_at = '2026-05-05T05:05:05+08:00' WHERE id = 1`).Error; err != nil {
		t.Fatal(err)
	}
	if err := s2.Close(); err != nil {
		t.Fatal(err)
	}
	s3, err := OpenPlain(path, nil)
	if err != nil {
		t.Fatalf("reopen after guard: %v", err)
	}
	defer s3.Close()
	if got := rawFeatureUpdatedAt(t, s3, 1); got != "2026-05-05T05:05:05+08:00" {
		t.Errorf("guarded reopen rewrote updated_at to %q, want the crafted value untouched (one-shot)", got)
	}
}
