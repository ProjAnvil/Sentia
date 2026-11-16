// settings_embed_test.go: rembed spec §7 phase-2 settings contract through the
// full HTTP stack (designTestApp -> PUT /api/settings with Bearer sessions):
// G8 the two new KnownSettings keys write, round-trip and audit settings.update;
// G9 a non-enum provider value is rejected 400 EMBED_PROVIDER_INVALID without
// reaching the store; the model key stays loose (any text, empty clears). The
// i18n half of G9 (err.EMBED_PROVIDER_INVALID zh/en copy) is pinned in
// web/src/i18n/__tests__/embedSettings.spec.ts.
package server

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
	"sentia/internal/model"
	"sentia/internal/store"
)

// putSetting PUTs one settings key and returns the status plus the decoded
// {"error","code"} body for non-200 responses.
func putSetting(t *testing.T, app *fiber.App, token, key, value string) (int, errcodeBody) {
	t.Helper()
	code, raw := designReq(t, app, token, "PUT", "/api/settings", map[string]any{"key": key, "value": value})
	if code == fiber.StatusOK {
		return code, errcodeBody{}
	}
	var eb errcodeBody
	if err := json.Unmarshal([]byte(raw), &eb); err != nil {
		t.Fatalf("PUT /api/settings %s: body %q is not the {error,code} contract: %v", key, raw, err)
	}
	return code, eb
}

// settingAudits counts audit rows for one action + settings-key detail pair.
func settingAudits(t *testing.T, st *store.Store, action, key string) int64 {
	t.Helper()
	var n int64
	if err := st.DB().Model(&model.AuditLog{}).
		Where("action = ? AND entity_type = ? AND detail = ?", action, "setting", key).
		Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

// TestPutSettingEmbedProviderValid is G8: local and rembed both write and audit
// settings.update, and the key is exposed by the settings list; empty clears
// (unset falls back to the local default downstream).
func TestPutSettingEmbedProviderValid(t *testing.T) {
	_, st, app, token := designTestApp(t)

	for _, v := range []string{"local", "rembed"} {
		code, _ := putSetting(t, app, token, "llm.embed_provider", v)
		if code != fiber.StatusOK {
			t.Fatalf("provider %q: status %d, want 200", v, code)
		}
		if got := st.GetSetting("llm.embed_provider"); got != v {
			t.Fatalf("provider %q: store holds %q", v, got)
		}
	}
	if n := settingAudits(t, st, "settings.update", "llm.embed_provider"); n != 2 {
		t.Fatalf("settings.update audits = %d, want 2", n)
	}

	// GET /api/settings exposes the new KnownSettings entry with the value set.
	code, raw := designReq(t, app, token, "GET", "/api/settings", nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET /api/settings = %d %s", code, raw)
	}
	items := []map[string]any{}
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, it := range items {
		if it["key"] == "llm.embed_provider" {
			found = true
			if it["value"] != "rembed" || it["secret"] != false || it["name"] != "Embedding Provider" {
				t.Fatalf("llm.embed_provider list row wrong: %v", it)
			}
		}
	}
	if !found {
		t.Fatalf("llm.embed_provider missing from GET /api/settings: %v", items)
	}

	// Empty clears the key and audits settings.clear.
	code, _ = putSetting(t, app, token, "llm.embed_provider", "")
	if code != fiber.StatusOK {
		t.Fatalf("provider clear: status %d, want 200", code)
	}
	if got := st.GetSetting("llm.embed_provider"); got != "" {
		t.Fatalf("provider clear: store still holds %q", got)
	}
	if n := settingAudits(t, st, "settings.clear", "llm.embed_provider"); n != 1 {
		t.Fatalf("settings.clear audits = %d, want 1", n)
	}
}

// TestPutSettingEmbedProviderInvalid is G9: any value outside {local, rembed}
// is rejected with 400 EMBED_PROVIDER_INVALID, leaves the store untouched and
// writes no audit row.
func TestPutSettingEmbedProviderInvalid(t *testing.T) {
	_, st, app, token := designTestApp(t)

	code, eb := putSetting(t, app, token, "llm.embed_provider", "foo")
	if code != fiber.StatusBadRequest {
		t.Fatalf("provider foo: status %d, want 400", code)
	}
	if eb.Code != string(errcode.EMBED_PROVIDER_INVALID) {
		t.Fatalf("provider foo: code %q, want EMBED_PROVIDER_INVALID", eb.Code)
	}
	if eb.Message == "" || !strings.Contains(eb.Message, "foo") {
		t.Fatalf("provider foo: error message %q must echo the rejected value", eb.Message)
	}
	if got := st.GetSetting("llm.embed_provider"); got != "" {
		t.Fatalf("provider foo: rejected value leaked into the store: %q", got)
	}
	if n := settingAudits(t, st, "settings.update", "llm.embed_provider"); n != 0 {
		t.Fatalf("rejected write audited %d times, want 0", n)
	}
}

// TestPutSettingEmbedModelLoose: the model key is free text (loose HF repo id
// per spec §7) — any non-empty string writes and audits; empty clears.
func TestPutSettingEmbedModelLoose(t *testing.T) {
	_, st, app, token := designTestApp(t)

	code, _ := putSetting(t, app, token, "llm.embed_model", "BAAI/bge-m3")
	if code != fiber.StatusOK {
		t.Fatalf("model free text: status %d, want 200", code)
	}
	if got := st.GetSetting("llm.embed_model"); got != "BAAI/bge-m3" {
		t.Fatalf("model free text: store holds %q", got)
	}
	if n := settingAudits(t, st, "settings.update", "llm.embed_model"); n != 1 {
		t.Fatalf("settings.update audits = %d, want 1", n)
	}

	code, _ = putSetting(t, app, token, "llm.embed_model", "")
	if code != fiber.StatusOK {
		t.Fatalf("model clear: status %d, want 200", code)
	}
	if got := st.GetSetting("llm.embed_model"); got != "" {
		t.Fatalf("model clear: store still holds %q", got)
	}
}
