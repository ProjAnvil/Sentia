package server

import (
	"encoding/json"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/store"
)

type autoReviewView struct {
	Enabled bool `json:"enabled"`
	Default bool `json:"default"`
	CanEdit bool `json:"can_edit"`
}

func autoReviewBody(t *testing.T, raw string) autoReviewView {
	t.Helper()
	var v autoReviewView
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		t.Fatalf("decode %q: %v", raw, err)
	}
	return v
}

func TestAgentAutoReviewGetPut(t *testing.T) {
	_, st, app, token := designTestApp(t)

	code, raw := designReq(t, app, token, fiber.MethodGet, "/api/agent/auto-review", nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET status %d: %s", code, raw)
	}
	v := autoReviewBody(t, raw)
	if v.Enabled || v.Default {
		t.Fatalf("default view = %+v, want disabled", v)
	}
	if !v.CanEdit {
		t.Error("admin can_edit = false, want true")
	}

	code, raw = designReq(t, app, token, fiber.MethodPut,
		"/api/agent/auto-review", map[string]any{"enabled": true})
	if code != fiber.StatusOK {
		t.Fatalf("PUT status %d: %s", code, raw)
	}
	if !st.AgentAutoReviewEnabled() {
		t.Fatal("setting not enabled after PUT")
	}
	code, raw = designReq(t, app, token, fiber.MethodGet, "/api/agent/auto-review", nil)
	if code != fiber.StatusOK || !autoReviewBody(t, raw).Enabled {
		t.Fatalf("GET after PUT = %d %s", code, raw)
	}

	code, raw = designReq(t, app, token, fiber.MethodPut,
		"/api/agent/auto-review", map[string]any{"enabled": false})
	if code != fiber.StatusOK {
		t.Fatalf("PUT disable status %d: %s", code, raw)
	}
	if st.AgentAutoReviewEnabled() {
		t.Fatal("setting still enabled after disable")
	}
}

func TestAgentAutoReviewPutDeniedForPlainUser(t *testing.T) {
	_, st, app, _ := designTestApp(t)
	_, plainToken := agentExecutorUser(t, st, "autoreview@test.local", "development")

	code, raw := designReq(t, app, plainToken, fiber.MethodGet, "/api/agent/auto-review", nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET status %d: %s", code, raw)
	}
	if v := autoReviewBody(t, raw); v.CanEdit {
		t.Error("plain user can_edit = true, want false")
	}
	code, raw = designReq(t, app, plainToken, fiber.MethodPut,
		"/api/agent/auto-review", map[string]any{"enabled": true})
	if code != fiber.StatusForbidden {
		t.Fatalf("PUT status %d: %s, want 403", code, raw)
	}
	if st.AgentAutoReviewEnabled() {
		t.Fatal("denied PUT changed the switch")
	}
}

func TestAgentAutoReviewGenericPutSettingGuard(t *testing.T) {
	_, st, app, token := designTestApp(t)

	code, raw := designReq(t, app, token, fiber.MethodPut, "/api/settings",
		map[string]any{"key": store.SettingAgentAutoReview, "value": "bogus"})
	if code != fiber.StatusBadRequest {
		t.Fatalf("generic PUT bad value status %d: %s, want 400", code, raw)
	}
	code, raw = designReq(t, app, token, fiber.MethodPut, "/api/settings",
		map[string]any{"key": store.SettingAgentAutoReview, "value": "1"})
	if code != fiber.StatusOK {
		t.Fatalf("generic PUT valid value status %d: %s", code, raw)
	}
	if !st.AgentAutoReviewEnabled() {
		t.Fatal("generic PUT did not enable the switch")
	}
}
