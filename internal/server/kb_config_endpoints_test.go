package server

import (
	"encoding/json"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/model"
)

func kbConfigErrBody(t *testing.T, raw string) errcodeBody {
	t.Helper()
	var body errcodeBody
	if err := json.Unmarshal([]byte(raw), &body); err != nil {
		t.Fatalf("decode config error: %v (%s)", err, raw)
	}
	return body
}

// TestKBConfigDefaultsEndpoints pins the system-default surface: only an
// admin can read or write kb.* defaults, and the engine catalog decides which
// keys and values are legal.
func TestKBConfigDefaultsEndpoints(t *testing.T) {
	_, st, app, admin := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	project := &model.Project{Name: "kb-config-defaults"}
	if err := st.CreateProject(project); err != nil {
		t.Fatal(err)
	}
	lead := kbBaseTestUser(t, st, project.ID, "kb-config-lead@test.local", "development", "lead")

	code, raw := designReq(t, app, admin, "GET", "/api/kb/config/defaults", nil)
	if code != fiber.StatusOK {
		t.Fatalf("admin GET defaults = %d %s", code, raw)
	}
	code, raw = designReq(t, app, admin, "PUT", "/api/kb/config/defaults", map[string]string{
		"top_k": "9", "language": "zh",
	})
	if code != fiber.StatusOK {
		t.Fatalf("admin PUT defaults = %d %s", code, raw)
	}
	code, raw = designReq(t, app, admin, "GET", "/api/kb/config/defaults", nil)
	if code != fiber.StatusOK {
		t.Fatalf("admin GET defaults after write = %d %s", code, raw)
	}
	var values map[string]string
	if err := json.Unmarshal([]byte(raw), &values); err != nil {
		t.Fatalf("decode defaults: %v (%s)", err, raw)
	}
	if values["top_k"] != "9" || values["language"] != "zh" {
		t.Fatalf("defaults = %v, want top_k=9 language=zh", values)
	}

	for _, method := range []string{"GET", "PUT"} {
		code, raw = designReq(t, app, lead, method, "/api/kb/config/defaults", map[string]string{"top_k": "1"})
		if code != fiber.StatusForbidden || kbConfigErrBody(t, raw).Code != "PERM_DENIED" {
			t.Fatalf("lead %s defaults = %d %s, want 403 PERM_DENIED", method, code, raw)
		}
	}

	for _, tc := range []struct {
		name   string
		values map[string]string
	}{
		{"unknown key", map[string]string{"not_a_setting": "x"}},
		{"host-managed key", map[string]string{"intent_mode": "off"}},
		{"invalid value", map[string]string{"top_k": "abc"}},
	} {
		code, raw = designReq(t, app, admin, "PUT", "/api/kb/config/defaults", tc.values)
		if code != fiber.StatusBadRequest || kbConfigErrBody(t, raw).Code != "KB_SETTINGS_INVALID" {
			t.Errorf("defaults %s = %d %s, want 400 KB_SETTINGS_INVALID", tc.name, code, raw)
		}
	}
}

// TestKBConfigOverridesEndpoints pins the per-project write surface behind
// kb:write: a project lead can write only their own project's overrides.
func TestKBConfigOverridesEndpoints(t *testing.T) {
	_, st, app, admin := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	project := &model.Project{Name: "kb-config-overrides"}
	other := &model.Project{Name: "kb-config-overrides-other"}
	for _, p := range []*model.Project{project, other} {
		if err := st.CreateProject(p); err != nil {
			t.Fatal(err)
		}
	}
	lead := kbBaseTestUser(t, st, project.ID, "kb-config-owner@test.local", "development", "lead")
	dev := kbBaseTestUser(t, st, project.ID, "kb-config-dev@test.local", "development", "")

	body := map[string]any{"project_id": project.ID, "values": map[string]string{"top_k": "4"}}
	code, raw := designReq(t, app, lead, "PUT", "/api/kb/config/overrides", body)
	if code != fiber.StatusOK {
		t.Fatalf("lead PUT overrides = %d %s", code, raw)
	}
	code, raw = designReq(t, app, lead, "GET", "/api/kb/config/overrides?project_id="+itoa64(project.ID), nil)
	if code != fiber.StatusOK {
		t.Fatalf("lead GET overrides = %d %s", code, raw)
	}
	var values map[string]string
	if err := json.Unmarshal([]byte(raw), &values); err != nil {
		t.Fatalf("decode overrides: %v (%s)", err, raw)
	}
	if values["top_k"] != "4" {
		t.Fatalf("overrides = %v, want top_k=4", values)
	}

	// Clearing an override is an editor action: an empty value removes the row
	// and must pass the same validation gate as a normal write.
	code, raw = designReq(t, app, lead, "PUT", "/api/kb/config/overrides",
		map[string]any{"project_id": project.ID, "values": map[string]string{"top_k": ""}})
	if code != fiber.StatusOK {
		t.Fatalf("lead PUT clearing override = %d %s", code, raw)
	}
	code, raw = designReq(t, app, lead, "GET", "/api/kb/config/overrides?project_id="+itoa64(project.ID), nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET overrides after clearing = %d %s", code, raw)
	}
	values = nil // json.Unmarshal retains keys already in the map; start clean
	if err := json.Unmarshal([]byte(raw), &values); err != nil {
		t.Fatalf("decode cleared overrides: %v (%s)", err, raw)
	}
	if _, ok := values["top_k"]; ok {
		t.Fatalf("overrides = %v, want top_k cleared", values)
	}

	for _, path := range []string{
		"/api/kb/config/overrides?project_id=" + itoa64(other.ID),
		"/api/kb/config/overrides?project_id=" + itoa64(project.ID),
	} {
		token := lead
		if path == "/api/kb/config/overrides?project_id="+itoa64(project.ID) {
			token = dev
		}
		code, raw = designReq(t, app, token, "GET", path, nil)
		if code != fiber.StatusForbidden || kbConfigErrBody(t, raw).Code != "PERM_DENIED" {
			t.Errorf("GET %s = %d %s, want 403 PERM_DENIED", path, code, raw)
		}
	}
	code, raw = designReq(t, app, lead, "PUT", "/api/kb/config/overrides",
		map[string]any{"project_id": other.ID, "values": map[string]string{"top_k": "1"}})
	if code != fiber.StatusForbidden || kbConfigErrBody(t, raw).Code != "PERM_DENIED" {
		t.Errorf("cross-project PUT overrides = %d %s, want 403 PERM_DENIED", code, raw)
	}

	for _, tc := range []struct {
		name   string
		values map[string]string
	}{
		{"unknown key", map[string]string{"not_a_setting": "x"}},
		{"host-managed key", map[string]string{"intent_mode": "off"}},
		{"invalid value", map[string]string{"top_k": "abc"}},
	} {
		code, raw = designReq(t, app, admin, "PUT", "/api/kb/config/overrides",
			map[string]any{"project_id": project.ID, "values": tc.values})
		if code != fiber.StatusBadRequest || kbConfigErrBody(t, raw).Code != "KB_SETTINGS_INVALID" {
			t.Errorf("overrides %s = %d %s, want 400 KB_SETTINGS_INVALID", tc.name, code, raw)
		}
	}
}

// TestGenericSettingsCannotBypassKBGate keeps the legacy settings endpoint
// from writing kb.* keys around the dedicated admin-only surface.
func TestGenericSettingsCannotBypassKBGate(t *testing.T) {
	_, st, app, admin := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	project := &model.Project{Name: "kb-settings-bypass"}
	if err := st.CreateProject(project); err != nil {
		t.Fatal(err)
	}
	lead := kbBaseTestUser(t, st, project.ID, "kb-settings-lead@test.local", "development", "lead")
	payload := map[string]any{"key": "kb.top_k", "value": "9"}

	code, raw := designReq(t, app, admin, "PUT", "/api/settings", payload)
	if code != fiber.StatusBadRequest || kbConfigErrBody(t, raw).Code != "VALIDATION_INVALID_PARAM" {
		t.Fatalf("admin PUT /api/settings kb key = %d %s, want 400 VALIDATION_INVALID_PARAM", code, raw)
	}
	code, raw = designReq(t, app, lead, "PUT", "/api/settings", payload)
	if code != fiber.StatusForbidden || kbConfigErrBody(t, raw).Code != "PERM_DENIED" {
		t.Fatalf("lead PUT /api/settings kb key = %d %s, want 403 PERM_DENIED", code, raw)
	}
}
