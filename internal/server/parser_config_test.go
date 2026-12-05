package server

import (
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/model"
	"sentia/internal/parserconfig"
	"sentia/internal/secrets"
)

func parserConfigTestApp(t *testing.T, name, providerModel string) (*fiber.App, string, *Server, string) {
	t.Helper()
	s, st, app, token := designTestApp(t)
	vault, err := secrets.New(s.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	st.SetVault(vault)
	id := "lp_" + name
	p := model.LLMProvider{ID: id, Name: name, BaseURL: "https://" + name + ".test/v1", Model: providerModel}
	if err := st.CreateLLMProvider(&p, "sk-"+name); err != nil {
		t.Fatal(err)
	}
	return app, token, s, id
}

func TestParserConfigGetReturnsDefaultsAndProviders(t *testing.T) {
	app, token, _, _ := parserConfigTestApp(t, "vision", "gpt-4o-mini")
	code, raw := designReq(t, app, token, "GET", "/api/parser-config", nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET status %d: %s", code, raw)
	}
	if !strings.Contains(raw, `"vision_provider_id"`) {
		t.Fatalf("provider-based config field missing: %s", raw)
	}
	if !strings.Contains(raw, `"lp_vision"`) || !strings.Contains(raw, `"vision / gpt-4o-mini"`) {
		t.Fatalf("provider catalog missing: %s", raw)
	}
	if !strings.Contains(raw, `"vision_detected":true`) {
		t.Fatalf("provider model vision detection missing: %s", raw)
	}
	if !strings.Contains(raw, `"image_read":true`) {
		t.Fatalf("default image_read missing: %s", raw)
	}
	if !strings.Contains(raw, `"name":"builtin"`) || strings.Contains(raw, "Built-in Go") {
		t.Fatalf("builtin engine display name wrong: %s", raw)
	}
}

func TestParserConfigPutValidatesAndPersistsProviderID(t *testing.T) {
	app, token, s, id := parserConfigTestApp(t, "vision", "gpt-4o-mini")
	code, raw := designReq(t, app, token, "PUT", "/api/parser-config", map[string]any{
		"version": 1,
		"formats": map[string]any{
			"pdf": map[string]any{"engine": "py-markitdown", "image_read": true, "vision_provider_id": id},
		},
		"vision_models": map[string]bool{id: true},
	})
	if code != fiber.StatusOK {
		t.Fatalf("PUT status %d: %s", code, raw)
	}
	stored := s.St.GetSetting(parserconfig.SettingKey)
	if !strings.Contains(stored, "py-markitdown") || !strings.Contains(stored, `"vision_provider_id":"`+id+`"`) {
		t.Fatalf("setting not persisted with provider id: %s", stored)
	}
	if !strings.Contains(stored, `"docx"`) {
		t.Fatalf("missing normalized formats: %s", stored)
	}
	if n := settingAudits(t, s.St, "settings.update", parserconfig.SettingKey); n < 1 {
		t.Fatalf("missing audit row")
	}
}

func TestParserConfigPutRejectsUnknownProviderID(t *testing.T) {
	_, _, app, token := designTestApp(t)
	code, raw := designReq(t, app, token, "PUT", "/api/parser-config", map[string]any{
		"version": 1,
		"formats": map[string]any{
			"pdf": map[string]any{"engine": "go-builtin", "vision_provider_id": "missing"},
		},
	})
	if code != fiber.StatusBadRequest || !strings.Contains(raw, "VALIDATION_INVALID_PARAM") {
		t.Fatalf("unknown provider PUT = %d %s", code, raw)
	}
}

func TestParserConfigGetRequiresLLMWriteAndPutRequiresAdmin(t *testing.T) {
	_, st, app, _ := designTestApp(t)
	for _, action := range []string{"feature:read", "llm:write"} {
		if err := st.SetMatrix("development", action, true); err != nil {
			t.Fatal(err)
		}
	}
	u, err := st.CreateUser("member@test.local", "member", "pass123", false, []string{"development"}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	token, err := st.CreateSession(u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if code, _ := designReq(t, app, token, "GET", "/api/parser-config", nil); code != fiber.StatusOK {
		t.Fatalf("member with llm:write GET status %d, want 200", code)
	}
	body := map[string]any{"version": 1, "formats": map[string]any{}}
	if code, _ := designReq(t, app, token, "PUT", "/api/parser-config", body); code != fiber.StatusForbidden {
		t.Fatalf("member PUT status %d, want 403", code)
	}
}

func TestGenericSettingsCannotWriteParserConfig(t *testing.T) {
	_, _, app, token := designTestApp(t)
	code, raw := designReq(t, app, token, "PUT", "/api/settings", map[string]any{
		"key": parserconfig.SettingKey, "value": `{"version":1}`,
	})
	if code != fiber.StatusBadRequest {
		t.Fatalf("PUT /settings status %d, want 400: %s", code, raw)
	}
}

func TestParserConfigPutRejectsUnconfiguredEngine(t *testing.T) {
	_, _, app, token := designTestApp(t)
	body := map[string]any{
		"version": 1,
		"formats": map[string]any{
			"pdf": map[string]any{"engine": "unknown-engine"},
		},
	}
	code, raw := designReq(t, app, token, "PUT", "/api/parser-config", body)
	if code != fiber.StatusBadRequest {
		t.Fatalf("PUT status %d, want 400: %s", code, raw)
	}
	if !strings.Contains(raw, "VALIDATION_INVALID_PARAM") {
		t.Fatalf("wrong error code: %s", raw)
	}
}
