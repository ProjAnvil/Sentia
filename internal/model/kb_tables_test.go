package model

import "testing"

func TestKBTableNames(t *testing.T) {
	constants := []struct {
		name string
		got  string
		want string
	}{
		{"TableAppKBBases", TableAppKBBases, "app_kb_bases"},
		{"TableAppKBIndexes", TableAppKBIndexes, "app_kb_indexes"},
		{"TableAppKBChanges", TableAppKBChanges, "app_kb_changes"},
		{"TableAppKBMaterialized", TableAppKBMaterialized, "app_kb_materialized"},
		{"TableAppKBSettings", TableAppKBSettings, "app_kb_settings"},
		{"TableAppKBSchedules", TableAppKBSchedules, "app_kb_schedules"},
	}
	for _, tt := range constants {
		if tt.got != tt.want {
			t.Errorf("%s = %q, want %q", tt.name, tt.got, tt.want)
		}
	}

	models := []struct {
		name string
		got  string
		want string
	}{
		{"KBBase", KBBase{}.TableName(), TableAppKBBases},
		{"KBIndex", KBIndex{}.TableName(), TableAppKBIndexes},
		{"KBChange", KBChange{}.TableName(), TableAppKBChanges},
		{"KBMaterialized", KBMaterialized{}.TableName(), TableAppKBMaterialized},
		{"KBSettings", KBSettings{}.TableName(), TableAppKBSettings},
		{"KBSchedule", KBSchedule{}.TableName(), TableAppKBSchedules},
	}
	for _, tt := range models {
		if tt.got != tt.want {
			t.Errorf("%s.TableName() = %q, want %q", tt.name, tt.got, tt.want)
		}
	}

	seen := make(map[string]bool, len(models))
	for _, tt := range models {
		if seen[tt.got] {
			t.Errorf("table name %q is used by more than one KB model", tt.got)
		}
		seen[tt.got] = true
	}
}
