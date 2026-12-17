package server

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/ProjAnvil/kbcli/engine"
	"github.com/gofiber/fiber/v2"

	"sentia/internal/model"
	"sentia/internal/store"
)

// TestKBConfigSchemaEndpoint pins the read-only setting catalog the S4.4 page
// renders. Every field is driven by engine.SettingCatalog(); the host only
// adds the three value sources and its typed lock descriptors.
func TestKBConfigSchemaEndpoint(t *testing.T) {
	s, st, app, admin := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	p := &model.Project{Name: "kb-config"}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	// System default from sys_core_settings (kb.*) and a project override from
	// app_kb_settings. Both keys are engine catalog keys.
	if err := st.DB().Exec(`INSERT INTO sys_core_settings(key, value, is_secret, updated_at) VALUES('kb.top_k', '9', 0, ?)`, store.Now()).Error; err != nil {
		t.Fatal(err)
	}
	if err := st.SetKBProjectSettings(p.ID, map[string]string{"top_k": "11"}, 1); err != nil {
		t.Fatal(err)
	}

	type settingRow struct {
		Key             string   `json:"key"`
		Group           string   `json:"group"`
		Kind            string   `json:"kind"`
		Min             float64  `json:"min"`
		Max             float64  `json:"max"`
		Step            float64  `json:"step"`
		Options         []string `json:"options"`
		IndexAffecting  bool     `json:"index_affecting"`
		Default         string   `json:"default"`
		SystemDefault   string   `json:"system_default"`
		ProjectOverride string   `json:"project_override"`
		Effective       string   `json:"effective"`
		LockedReason    string   `json:"locked_reason"`
	}
	type lockRow struct {
		Reason    string `json:"reason"`
		Setting   string `json:"setting"`
		ManagedBy string `json:"managed_by"`
	}
	type schema struct {
		ProjectID int64        `json:"project_id"`
		Settings  []settingRow `json:"settings"`
		Locks     []lockRow    `json:"locks"`
	}

	code, raw := designReq(t, app, admin, "GET", fmt.Sprintf("/api/kb/config/schema?project_id=%d", p.ID), nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET /api/kb/config/schema = %d %s", code, raw)
	}
	var got schema
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("decode schema: %v (%s)", err, raw)
	}
	if got.ProjectID != p.ID {
		t.Fatalf("project_id = %d, want %d", got.ProjectID, p.ID)
	}
	catalog := engine.SettingCatalog()
	if len(got.Settings) != len(catalog) {
		t.Fatalf("settings = %d, want catalog size %d", len(got.Settings), len(catalog))
	}
	byKey := map[string]settingRow{}
	for _, row := range got.Settings {
		byKey[row.Key] = row
	}
	for _, spec := range catalog {
		row, ok := byKey[spec.Key]
		if !ok {
			t.Fatalf("catalog key %q is missing from the schema", spec.Key)
		}
		if row.Group != spec.Group || row.Kind != string(spec.Kind) || row.Default != spec.Default ||
			row.Min != spec.Min || row.Max != spec.Max || row.Step != spec.Step || row.IndexAffecting != spec.IndexAffecting {
			t.Fatalf("catalog row %q = %+v, want spec %+v", spec.Key, row, spec)
		}
		if len(row.Options) != len(spec.Options) {
			t.Fatalf("options for %q = %v, want %v", spec.Key, row.Options, spec.Options)
		}
	}
	if byKey["top_k"].SystemDefault != "9" || byKey["top_k"].ProjectOverride != "11" || byKey["top_k"].Effective != "11" {
		t.Fatalf("top_k sources = %+v, want system 9 / override 11 / effective 11", byKey["top_k"])
	}
	if byKey["intent_mode"].Effective != string(engine.IntentDeepRAG) || byKey["intent_mode"].LockedReason != "intent_deep_rag" {
		t.Fatalf("intent_mode = %+v, want locked deep RAG", byKey["intent_mode"])
	}
	reasons := map[string]bool{}
	for _, lock := range got.Locks {
		reasons[lock.Reason] = true
		if lock.ManagedBy != "sentia" {
			t.Fatalf("lock %s managed_by = %q, want sentia", lock.Reason, lock.ManagedBy)
		}
	}
	if !reasons["intent_deep_rag"] || !reasons["session_memory"] {
		t.Fatalf("locks = %v, want both typed reasons", got.Locks)
	}

	if code, raw := designReq(t, app, admin, "GET", "/api/kb/config/schema", nil); code != fiber.StatusBadRequest {
		t.Fatalf("GET without project_id = %d %s, want 400", code, raw)
	}
	// feature:read is enough: a plain member can inspect the settings.
	reader := materialsProjectMember(t, st, "kb-config-reader@test.local", "product", p.ID)
	if code, raw := designReq(t, app, reader, "GET", fmt.Sprintf("/api/kb/config/schema?project_id=%d", p.ID), nil); code != fiber.StatusOK {
		t.Fatalf("reader GET schema = %d %s", code, raw)
	}
	_ = s
}
