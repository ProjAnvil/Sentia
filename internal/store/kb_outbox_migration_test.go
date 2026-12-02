package store

import (
	"database/sql"
	"path/filepath"
	"testing"
)

// TestKBOutboxProjectBackfillAttributesByFeature covers the legacy migration:
// rows whose feature still exists are attributed to that feature's project,
// while rows with no resolvable feature are marked for manual attention and
// never silently attributed to a project.
func TestKBOutboxProjectBackfillAttributesByFeature(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy_outbox.db")
	legacy, err := sql.Open("sqlite3", "file:"+path)
	if err != nil {
		t.Fatalf("open legacy database: %v", err)
	}
	// The legacy schema is the one GORM created for the pre-scope model:
	// time.Time columns are datetime, and the project/claim columns do not
	// exist yet.
	stmts := []string{
		`CREATE TABLE app_flow_features (id INTEGER PRIMARY KEY AUTOINCREMENT, project_id INTEGER)`,
		`CREATE TABLE app_kb_changes (id INTEGER PRIMARY KEY AUTOINCREMENT, scope TEXT,
			entity_id INTEGER, feature_id INTEGER, changed_at datetime, processed_at datetime)`,
		`INSERT INTO app_flow_features(id, project_id) VALUES(101, 7)`,
		`INSERT INTO app_kb_changes(scope, entity_id, feature_id, changed_at)
			VALUES('feature', 101, 101, '2026-12-01 00:00:00')`,
		`INSERT INTO app_kb_changes(scope, entity_id, feature_id, changed_at)
			VALUES('spec', 999, 999, '2026-12-01 00:00:00')`,
	}
	for _, stmt := range stmts {
		if _, err := legacy.Exec(stmt); err != nil {
			t.Fatalf("seed legacy schema: %v (%s)", err, stmt)
		}
	}
	if err := legacy.Close(); err != nil {
		t.Fatalf("close legacy database: %v", err)
	}

	s, err := OpenPlain(path, nil)
	if err != nil {
		t.Fatalf("OpenPlain after legacy schema: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	var rows []KBChange
	if err := s.DB().Order("id").Find(&rows).Error; err != nil {
		t.Fatalf("read migrated outbox: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("migrated outbox rows = %d, want 2", len(rows))
	}
	if rows[0].ProjectID != 7 {
		t.Errorf("attributed legacy row project_id = %d, want 7 from its feature", rows[0].ProjectID)
	}
	if rows[1].ProjectID != KBChangeProjectUnknown {
		t.Errorf("orphan legacy row project_id = %d, want %d (manual attention)",
			rows[1].ProjectID, KBChangeProjectUnknown)
	}
	count, err := s.CountUnattributedKBChanges()
	if err != nil {
		t.Fatalf("CountUnattributedKBChanges: %v", err)
	}
	if count != 1 {
		t.Errorf("unattributed row count = %d, want 1", count)
	}
}
