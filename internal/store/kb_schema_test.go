package store

import (
	"testing"

	"sentia/internal/model"
)

var kbSchemaTables = []struct {
	name  string
	table string
}{
	{"bases", model.TableAppKBBases},
	{"indexes", model.TableAppKBIndexes},
	{"changes", model.TableAppKBChanges},
	{"materialized", model.TableAppKBMaterialized},
	{"settings", model.TableAppKBSettings},
	{"schedules", model.TableAppKBSchedules},
}

func assertKBTables(t *testing.T, s *Store) {
	t.Helper()
	for _, tt := range kbSchemaTables {
		if !s.DB().Migrator().HasTable(tt.table) {
			t.Errorf("table %s for KB %s was not created by OpenPlain", tt.table, tt.name)
		}
	}
}

func TestKBSchemaFreshOpenAndReopen(t *testing.T) {
	path := t.TempDir() + "/kb_schema.db"
	s, err := OpenPlain(path, nil)
	if err != nil {
		t.Fatalf("fresh OpenPlain: %v", err)
	}
	assertKBTables(t, s)
	if !s.DB().Migrator().HasColumn(model.TableAppKBMaterialized, "table_name") {
		t.Error("KBMaterialized.SourceTable must map to the table_name column")
	}
	if err := s.Close(); err != nil {
		t.Fatalf("close fresh store: %v", err)
	}

	reopened, err := OpenPlain(path, nil)
	if err != nil {
		t.Fatalf("reopen OpenPlain: %v", err)
	}
	defer func() { _ = reopened.Close() }()
	assertKBTables(t, reopened)
}

func TestKBSchemaUniqueIndexes(t *testing.T) {
	s, err := OpenPlain(t.TempDir()+"/kb_unique.db", nil)
	if err != nil {
		t.Fatalf("OpenPlain: %v", err)
	}
	defer func() { _ = s.Close() }()

	indexes := []struct {
		table string
		name  string
	}{
		{model.TableAppKBBases, "idx_app_kb_bases_project_name"},
		{model.TableAppKBIndexes, "idx_app_kb_indexes_root_path"},
		{model.TableAppKBMaterialized, "idx_app_kb_materialized_path"},
		{model.TableAppKBSettings, "idx_app_kb_settings_project_key"},
	}
	for _, idx := range indexes {
		if !s.DB().Migrator().HasIndex(idx.table, idx.name) {
			t.Errorf("unique index %s on %s is missing", idx.name, idx.table)
		}
	}

	if err := s.DB().Create(&model.KBBase{ProjectID: 1, IndexID: 1, Name: "docs"}).Error; err != nil {
		t.Fatalf("insert first KBBase: %v", err)
	}
	if err := s.DB().Create(&model.KBBase{ProjectID: 1, IndexID: 1, Name: "docs"}).Error; err == nil {
		t.Error("a duplicate (project_id, name) KBBase was accepted, want a unique-index violation")
	}

	if err := s.DB().Create(&model.KBIndex{RootPath: "/data/kb/docs"}).Error; err != nil {
		t.Fatalf("insert first KBIndex: %v", err)
	}
	if err := s.DB().Create(&model.KBIndex{RootPath: "/data/kb/docs"}).Error; err == nil {
		t.Error("a duplicate root_path KBIndex was accepted, want a unique-index violation")
	}

	if err := s.DB().Create(&model.KBMaterialized{SourceTable: "features", RowID: 1, Path: "/data/kb/docs/1.md"}).Error; err != nil {
		t.Fatalf("insert first KBMaterialized: %v", err)
	}
	if err := s.DB().Create(&model.KBMaterialized{SourceTable: "features", RowID: 2, Path: "/data/kb/docs/1.md"}).Error; err == nil {
		t.Error("a duplicate path KBMaterialized was accepted, want a unique-index violation")
	}

	if err := s.DB().Create(&model.KBSettings{ProjectID: 1, Key: "kb.interval"}).Error; err != nil {
		t.Fatalf("insert first KBSettings: %v", err)
	}
	if err := s.DB().Create(&model.KBSettings{ProjectID: 1, Key: "kb.interval"}).Error; err == nil {
		t.Error("a duplicate (project_id, key) KBSettings was accepted, want a unique-index violation")
	}
}
