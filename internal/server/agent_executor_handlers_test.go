package server

import (
	"encoding/json"
	"strconv"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/model"
	"sentia/internal/store"
)

// agentExecutorView is the shape returned by both GET endpoints.
type agentExecutorView struct {
	Value     string   `json:"value"`
	Default   string   `json:"default"`
	Options   []string `json:"options"`
	System    string   `json:"system"`
	Effective string   `json:"effective"`
	Source    string   `json:"source"`
	CanEdit   bool     `json:"can_edit"`
}

func agentExecutorBody(t *testing.T, raw string) agentExecutorView {
	t.Helper()
	var v agentExecutorView
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		t.Fatalf("decode %q: %v", raw, err)
	}
	return v
}

// agentExecutorUser creates a non-admin user in one group and returns a token.
func agentExecutorUser(t *testing.T, st *store.Store, email, group string) (int64, string) {
	t.Helper()
	u, err := st.CreateUser(email, email, "pass123", false, []string{group}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	token, err := st.CreateSession(u.ID)
	if err != nil {
		t.Fatal(err)
	}
	return u.ID, token
}

func agentExecutorProject(t *testing.T, st *store.Store, name string) int64 {
	t.Helper()
	p := &model.Project{Name: name}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	return p.ID
}

func TestAgentExecutorSystemGetPut(t *testing.T) {
	_, st, app, token := designTestApp(t)

	code, raw := designReq(t, app, token, fiber.MethodGet, "/api/agent/executor", nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET status %d: %s", code, raw)
	}
	v := agentExecutorBody(t, raw)
	if v.Value != store.AgentExecutorWoca || v.Default != store.AgentExecutorWoca {
		t.Fatalf("default view = %+v, want woca", v)
	}
	if !v.CanEdit {
		t.Error("admin can_edit = false, want true")
	}
	if len(v.Options) != 2 || v.Options[0] != "woca" || v.Options[1] != "claude" {
		t.Errorf("options = %v, want [woca claude]", v.Options)
	}

	// Switch the default to claude, then read it back.
	code, raw = designReq(t, app, token, fiber.MethodPut, "/api/agent/executor", map[string]any{"value": "claude"})
	if code != fiber.StatusOK {
		t.Fatalf("PUT status %d: %s", code, raw)
	}
	if got := st.AgentExecutorSystem(); got != store.AgentExecutorClaude {
		t.Fatalf("stored system value = %q, want claude", got)
	}
	code, raw = designReq(t, app, token, fiber.MethodGet, "/api/agent/executor", nil)
	if code != fiber.StatusOK || agentExecutorBody(t, raw).Value != "claude" {
		t.Fatalf("GET after PUT = %d %s", code, raw)
	}

	// Empty value clears the row and restores the shipped default.
	code, raw = designReq(t, app, token, fiber.MethodPut, "/api/agent/executor", map[string]any{"value": ""})
	if code != fiber.StatusOK {
		t.Fatalf("PUT clear status %d: %s", code, raw)
	}
	if got := st.AgentExecutorSystem(); got != store.DefaultAgentExecutor {
		t.Fatalf("after clear = %q, want %q", got, store.DefaultAgentExecutor)
	}

	// Unknown engine names are rejected before any write.
	code, raw = designReq(t, app, token, fiber.MethodPut, "/api/agent/executor", map[string]any{"value": "bogus"})
	if code != fiber.StatusBadRequest {
		t.Fatalf("PUT bogus status %d: %s, want 400", code, raw)
	}
}

func TestAgentExecutorSystemPutDeniedForPlainUser(t *testing.T) {
	_, st, app, _ := designTestApp(t)
	_, plainToken := agentExecutorUser(t, st, "plain@test.local", "development")

	code, raw := designReq(t, app, plainToken, fiber.MethodGet, "/api/agent/executor", nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET status %d: %s", code, raw)
	}
	if v := agentExecutorBody(t, raw); v.CanEdit {
		t.Error("plain user can_edit = true, want false")
	}
	code, raw = designReq(t, app, plainToken, fiber.MethodPut, "/api/agent/executor", map[string]any{"value": "claude"})
	if code != fiber.StatusForbidden {
		t.Fatalf("PUT status %d: %s, want 403", code, raw)
	}
}

func TestAgentExecutorProjectGetPut(t *testing.T) {
	_, st, app, token := designTestApp(t)
	pid := agentExecutorProject(t, st, "exec-proj")

	path := "/api/projects/" + strconv.FormatInt(pid, 10) + "/agent-executor"

	code, raw := designReq(t, app, token, fiber.MethodGet, path, nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET status %d: %s", code, raw)
	}
	v := agentExecutorBody(t, raw)
	if v.System != "woca" || v.Effective != "woca" || v.Source != "system" || v.Value != "" {
		t.Fatalf("initial project view = %+v", v)
	}
	if !v.CanEdit {
		t.Error("admin can_edit = false, want true")
	}

	code, raw = designReq(t, app, token, fiber.MethodPut, path, map[string]any{"value": "claude"})
	if code != fiber.StatusOK {
		t.Fatalf("PUT status %d: %s", code, raw)
	}
	code, raw = designReq(t, app, token, fiber.MethodGet, path, nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET after PUT status %d: %s", code, raw)
	}
	v = agentExecutorBody(t, raw)
	if v.Value != "claude" || v.Effective != "claude" || v.Source != "project" {
		t.Fatalf("overridden project view = %+v", v)
	}

	// Clearing the override restores the system default.
	code, raw = designReq(t, app, token, fiber.MethodPut, path, map[string]any{"value": ""})
	if code != fiber.StatusOK {
		t.Fatalf("PUT clear status %d: %s", code, raw)
	}
	code, raw = designReq(t, app, token, fiber.MethodGet, path, nil)
	v = agentExecutorBody(t, raw)
	if v.Value != "" || v.Effective != "woca" || v.Source != "system" {
		t.Fatalf("cleared project view = %+v", v)
	}

	code, raw = designReq(t, app, token, fiber.MethodPut, path, map[string]any{"value": "bogus"})
	if code != fiber.StatusBadRequest {
		t.Fatalf("PUT bogus status %d: %s, want 400", code, raw)
	}
	code, raw = designReq(t, app, token, fiber.MethodGet, "/api/projects/0/agent-executor", nil)
	if code != fiber.StatusBadRequest {
		t.Fatalf("GET id=0 status %d: %s, want 400", code, raw)
	}
}

func TestAgentExecutorProjectAdminScope(t *testing.T) {
	_, st, app, adminToken := designTestApp(t)
	pid := agentExecutorProject(t, st, "scope-proj")
	path := "/api/projects/" + strconv.FormatInt(pid, 10) + "/agent-executor"

	_, padminToken := agentExecutorUser(t, st, "padmin@test.local", "project_admin")
	plainID, plainToken := agentExecutorUser(t, st, "member@test.local", "development")
	if err := st.SetProjectMember(pid, plainID, "member"); err != nil {
		t.Fatal(err)
	}

	// A project admin may override a project but not the system default.
	code, raw := designReq(t, app, padminToken, fiber.MethodPut, "/api/agent/executor", map[string]any{"value": "claude"})
	if code != fiber.StatusForbidden {
		t.Fatalf("project_admin system PUT status %d: %s, want 403", code, raw)
	}
	code, raw = designReq(t, app, padminToken, fiber.MethodGet, path, nil)
	if code != fiber.StatusOK || !agentExecutorBody(t, raw).CanEdit {
		t.Fatalf("project_admin GET = %d %s, want 200 + can_edit", code, raw)
	}
	code, raw = designReq(t, app, padminToken, fiber.MethodPut, path, map[string]any{"value": "claude"})
	if code != fiber.StatusOK {
		t.Fatalf("project_admin project PUT status %d: %s", code, raw)
	}

	// A project member can read but cannot write; a stranger cannot even read.
	code, raw = designReq(t, app, plainToken, fiber.MethodGet, path, nil)
	if code != fiber.StatusOK {
		t.Fatalf("member GET status %d: %s", code, raw)
	}
	if agentExecutorBody(t, raw).CanEdit {
		t.Error("member can_edit = true, want false")
	}
	code, raw = designReq(t, app, plainToken, fiber.MethodPut, path, map[string]any{"value": "woca"})
	if code != fiber.StatusForbidden {
		t.Fatalf("member PUT status %d: %s, want 403", code, raw)
	}
	_, strangerToken := agentExecutorUser(t, st, "stranger@test.local", "operations")
	code, raw = designReq(t, app, strangerToken, fiber.MethodGet, path, nil)
	if code != fiber.StatusForbidden {
		t.Fatalf("stranger GET status %d: %s, want 403", code, raw)
	}

	// The admin token keeps full access.
	code, raw = designReq(t, app, adminToken, fiber.MethodGet, path, nil)
	if code != fiber.StatusOK {
		t.Fatalf("admin GET status %d: %s", code, raw)
	}
}

func TestEffectivePipelineExecutorPrecedence(t *testing.T) {
	s, st, _, _ := designTestApp(t)
	pid := agentExecutorProject(t, st, "dispatch-proj")
	// projectOfFeature resolves Feature.ProjectID; insert a minimal row.
	f := &model.Feature{ProjectID: pid, Title: "dispatch-feature"}
	if err := st.DB().Create(f).Error; err != nil {
		t.Fatal(err)
	}

	// 1. No settings: system default is woca.
	if got, err := s.effectivePipelineExecutor(f.ID, ""); err != nil || got != "woca" {
		t.Fatalf("default = (%q, %v), want (woca, nil)", got, err)
	}
	// 2. System setting changes the default.
	if err := st.SetSetting(store.SettingAgentExecutor, "claude"); err != nil {
		t.Fatal(err)
	}
	if got, err := s.effectivePipelineExecutor(f.ID, ""); err != nil || got != "claude" {
		t.Fatalf("system = (%q, %v), want (claude, nil)", got, err)
	}
	// 3. Project override wins over the system setting.
	if err := st.SetAgentExecutor(pid, "woca", 1); err != nil {
		t.Fatal(err)
	}
	if got, err := s.effectivePipelineExecutor(f.ID, ""); err != nil || got != "woca" {
		t.Fatalf("project override = (%q, %v), want (woca, nil)", got, err)
	}
	// 4. An explicit request value wins over everything.
	if got, err := s.effectivePipelineExecutor(f.ID, "claude"); err != nil || got != "claude" {
		t.Fatalf("explicit = (%q, %v), want (claude, nil)", got, err)
	}
	// 5. A feature whose project is missing degrades to the system default.
	if got, err := s.effectivePipelineExecutor(999999, ""); err != nil || got != "claude" {
		t.Fatalf("missing feature = (%q, %v), want (claude, nil)", got, err)
	}
}
