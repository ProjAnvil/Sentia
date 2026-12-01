package store

import (
	"testing"

	"sentia/internal/model"
)

// seedKBSystemDefault inserts one raw system default with the kb. prefix. The
// platform SetSetting registry does not know engine keys, so the test writes
// the row directly.
func seedKBSystemDefault(t *testing.T, s *Store, key, value string) {
	t.Helper()
	if err := s.DB().Create(&Setting{Key: "kb." + key, Value: value}).Error; err != nil {
		t.Fatalf("seed system default %s: %v", key, err)
	}
}

func TestKBSettingsDefaultsAndOverrides(t *testing.T) {
	s := newKBBaseStore(t)
	seedKBSystemDefault(t, s, "chunk_size", "2000")
	seedKBSystemDefault(t, s, "top_k", "9")

	before, err := s.KBProjectSettings(7)
	if err != nil {
		t.Fatalf("read defaults: %v", err)
	}
	if before["chunk_size"] != "2000" || before["top_k"] != "9" {
		t.Fatalf("defaults = %v, want chunk_size=2000 top_k=9", before)
	}

	other, err := s.KBProjectSettings(8)
	if err != nil {
		t.Fatalf("read defaults for other project: %v", err)
	}
	if len(other) != 2 {
		t.Fatalf("system defaults must be visible to every project, got %v", other)
	}

	if err := s.SetKBProjectSettings(7, map[string]string{"top_k": "4", "language": "zh"}, 42); err != nil {
		t.Fatalf("set overrides: %v", err)
	}
	effective, err := s.KBProjectSettings(7)
	if err != nil {
		t.Fatalf("read effective settings: %v", err)
	}
	if effective["top_k"] != "4" || effective["language"] != "zh" {
		t.Fatalf("project overrides did not win: %v", effective)
	}
	if effective["chunk_size"] != "2000" {
		t.Fatalf("unset project key must keep the system default, got %v", effective)
	}

	isolated, err := s.KBProjectSettings(8)
	if err != nil {
		t.Fatalf("read other project: %v", err)
	}
	if isolated["top_k"] != "9" || isolated["language"] != "" {
		t.Fatalf("project 7 override leaked to project 8: %v", isolated)
	}

	var rows []model.KBSettings
	if err := s.DB().Where("project_id = ?", 7).Order("key").Find(&rows).Error; err != nil {
		t.Fatalf("query override rows: %v", err)
	}
	if len(rows) != 2 || rows[0].UpdatedBy != 42 {
		t.Fatalf("override rows = %+v, want two rows written by 42", rows)
	}
}

func TestKBSettingsInvalidKey(t *testing.T) {
	s := newKBBaseStore(t)
	if err := s.SetKBProjectSettings(7, map[string]string{"not_a_setting": "x"}, 42); err == nil {
		t.Fatal("unknown KB setting key must be rejected")
	}
	var count int64
	if err := s.DB().Model(&model.KBSettings{}).Count(&count).Error; err != nil {
		t.Fatalf("count override rows: %v", err)
	}
	if count != 0 {
		t.Fatalf("rejected key wrote %d rows, want 0", count)
	}
}

func TestKBSettingsSchedule(t *testing.T) {
	s := newKBBaseStore(t)
	minutes, err := s.KBSchedule(7)
	if err != nil {
		t.Fatalf("default schedule: %v", err)
	}
	if minutes != 5 {
		t.Fatalf("default schedule = %d, want 5", minutes)
	}
	if err := s.SetKBSchedule(7, 15); err != nil {
		t.Fatalf("set schedule: %v", err)
	}
	minutes, err = s.KBSchedule(7)
	if err != nil || minutes != 15 {
		t.Fatalf("schedule = %d, %v, want 15", minutes, err)
	}
	other, err := s.KBSchedule(8)
	if err != nil || other != 5 {
		t.Fatalf("other project schedule = %d, %v, want default 5", other, err)
	}
}
