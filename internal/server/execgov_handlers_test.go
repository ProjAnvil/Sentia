package server

import (
	"encoding/json/v2"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
	"sentia/internal/execgov"
	"sentia/internal/model"
)

type execGovResponse struct {
	Config   execgov.Config `json:"config"`
	Defaults execgov.Config `json:"defaults"`
	Runs     []struct {
		ID                string `json:"id"`
		Kind              string `json:"kind"`
		Status            string `json:"status"`
		TerminationReason string `json:"termination_reason"`
	} `json:"runs"`
	Total  int64 `json:"total"`
	Events []struct {
		Seq     int64  `json:"seq"`
		Payload string `json:"payload"`
	} `json:"events"`
	Status            string `json:"status"`
	TerminationReason string `json:"termination_reason"`
}

func execGovBody(t *testing.T, raw string) execGovResponse {
	t.Helper()
	var out execGovResponse
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatalf("response JSON %q: %v", raw, err)
	}
	return out
}

func TestExecGovPoliciesGetReturnsConfigAndDefaults(t *testing.T) {
	_, _, app, token := designTestApp(t)
	code, raw := designReq(t, app, token, "GET", "/api/execgov/policies", nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET policies status %d: %s", code, raw)
	}
	body := execGovBody(t, raw)
	if body.Config.Version != 1 || body.Defaults.Version != 1 {
		t.Fatalf("unexpected policy versions: config=%d defaults=%d", body.Config.Version, body.Defaults.Version)
	}
	if got := body.Config.Policies[execgov.KindAgentRun].WallClockSeconds; got != 4*3600 {
		t.Fatalf("agent.run wall_clock_seconds = %d, want %d", got, 4*3600)
	}
	if got := body.Defaults.Policies[execgov.KindKBQuery].WallClockSeconds; got != 600 {
		t.Fatalf("kbcli.query default wall_clock_seconds = %d, want 600", got)
	}
}

func TestExecGovPoliciesPutValidatesPersistsAndAudits(t *testing.T) {
	_, st, app, token := designTestApp(t)
	cfg := execgov.DefaultConfig()
	cfg.Policies[execgov.KindAgentRun] = execgov.PolicyDTO{
		WallClockSeconds: 120, IdleTimeoutSeconds: 30, GracePeriodSeconds: 5,
	}
	code, raw := designReq(t, app, token, "PUT", "/api/execgov/policies", cfg)
	if code != fiber.StatusOK {
		t.Fatalf("PUT policies status %d: %s", code, raw)
	}
	stored := st.GetSetting(execgov.SettingKey)
	if !strings.Contains(stored, `"wall_clock_seconds":120`) {
		t.Fatalf("policy setting not persisted: %s", stored)
	}
	if !strings.Contains(stored, `"tool.test"`) {
		t.Fatalf("missing normalized kinds in setting: %s", stored)
	}
	if n := settingAudits(t, st, "settings.update", execgov.SettingKey); n < 1 {
		t.Fatal("missing settings.update audit row")
	}

	code, raw = designReq(t, app, token, "GET", "/api/execgov/policies", nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET policies status %d: %s", code, raw)
	}
	body := execGovBody(t, raw)
	if got := body.Config.Policies[execgov.KindAgentRun].WallClockSeconds; got != 120 {
		t.Fatalf("stored config wall_clock_seconds = %d, want 120", got)
	}
	if got := body.Defaults.Policies[execgov.KindAgentRun].WallClockSeconds; got != 4*3600 {
		t.Fatalf("defaults changed after PUT: %d", got)
	}
}

func TestExecGovPoliciesPutRejectsInvalidConfig(t *testing.T) {
	_, st, app, token := designTestApp(t)
	cfg := execgov.DefaultConfig()
	cfg.Policies[execgov.KindAgentRun] = execgov.PolicyDTO{
		WallClockSeconds: 999999, IdleTimeoutSeconds: 30, GracePeriodSeconds: 5,
	}
	code, raw := designReq(t, app, token, "PUT", "/api/execgov/policies", cfg)
	if code != fiber.StatusBadRequest || !strings.Contains(raw, string(errcode.VALIDATION_INVALID_PARAM)) {
		t.Fatalf("invalid PUT = %d %s", code, raw)
	}
	if stored := st.GetSetting(execgov.SettingKey); stored != "" {
		t.Fatalf("invalid config was persisted: %s", stored)
	}

	unknown := execgov.DefaultConfig()
	unknown.Policies["unknown.kind"] = execgov.PolicyDTO{WallClockSeconds: 60}
	code, raw = designReq(t, app, token, "PUT", "/api/execgov/policies", unknown)
	if code != fiber.StatusBadRequest || !strings.Contains(raw, string(errcode.VALIDATION_INVALID_PARAM)) {
		t.Fatalf("unknown kind PUT = %d %s", code, raw)
	}
}

func TestGenericSettingsCannotWriteExecGovPolicies(t *testing.T) {
	_, _, app, token := designTestApp(t)
	code, raw := designReq(t, app, token, "PUT", "/api/settings", map[string]any{
		"key": execgov.SettingKey, "value": `{"version":1}`,
	})
	if code != fiber.StatusBadRequest || !strings.Contains(raw, "PUT /api/execgov/policies") {
		t.Fatalf("generic settings PUT = %d %s", code, raw)
	}
}

func TestExecGovPoliciesRequireReadAndAdmin(t *testing.T) {
	_, st, app, _ := designTestApp(t)
	if err := st.SetMatrix("development", "feature:read", true); err != nil {
		t.Fatal(err)
	}
	u, err := st.CreateUser("execgov-member@test.local", "member", "pass123", false,
		[]string{"development"}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	token, err := st.CreateSession(u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if code, raw := designReq(t, app, token, "GET", "/api/execgov/policies", nil); code != fiber.StatusOK {
		t.Fatalf("member GET status %d: %s", code, raw)
	}
	code, raw := designReq(t, app, token, "PUT", "/api/execgov/policies", execgov.DefaultConfig())
	if code != fiber.StatusForbidden {
		t.Fatalf("member PUT status %d: %s", code, raw)
	}
}

func TestExecGovRunListAndEventsEndpoints(t *testing.T) {
	_, st, app, token := designTestApp(t)
	now := time.Now().UTC()
	finished := now.Add(time.Hour)
	runA := &model.ExecGovRun{
		ID: "run-a", Kind: string(execgov.KindAgentRun), RefID: "ref-a", Status: "completed",
		StartedAt: now, LastProgressAt: now, FinishedAt: &finished,
		TerminationReason: "wall_clock_timeout", Deadline: finished,
		PolicyJSON: `{}`, MetadataJSON: `{}`,
	}
	runB := &model.ExecGovRun{
		ID: "run-b", Kind: string(execgov.KindCommand), RefID: "ref-b", Status: "running",
		StartedAt: now, LastProgressAt: now, Deadline: finished,
		PolicyJSON: `{}`, MetadataJSON: `{}`,
	}
	for _, run := range []*model.ExecGovRun{runA, runB} {
		if err := st.CreateExecGovRun(run); err != nil {
			t.Fatalf("CreateExecGovRun: %v", err)
		}
	}
	for i := 0; i < 3; i++ {
		if _, err := st.AppendExecGovEvent("run-a", execgov.Event{
			Type: "log", Channel: "system", Message: "step", At: now, Data: map[string]any{"i": i},
		}); err != nil {
			t.Fatalf("AppendExecGovEvent: %v", err)
		}
	}

	code, raw := designReq(t, app, token, "GET", "/api/execgov/runs", nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET runs status %d: %s", code, raw)
	}
	body := execGovBody(t, raw)
	if body.Total != 2 || len(body.Runs) != 2 {
		t.Fatalf("runs = %+v total=%d, want 2 rows", body.Runs, body.Total)
	}

	code, raw = designReq(t, app, token, "GET", "/api/execgov/runs?kind=agent.run&limit=1", nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET filtered runs status %d: %s", code, raw)
	}
	body = execGovBody(t, raw)
	if body.Total != 1 || len(body.Runs) != 1 || body.Runs[0].ID != "run-a" {
		t.Fatalf("filtered runs = %+v total=%d", body.Runs, body.Total)
	}

	code, raw = designReq(t, app, token, "GET", "/api/execgov/runs/run-a/events?after=1&limit=1", nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET events status %d: %s", code, raw)
	}
	body = execGovBody(t, raw)
	if len(body.Events) != 1 || body.Events[0].Seq != 2 {
		t.Fatalf("events = %+v, want one event with seq 2", body.Events)
	}
	if !strings.Contains(body.Events[0].Payload, `"message":"step"`) ||
		!strings.Contains(body.Events[0].Payload, `"type":"log"`) {
		t.Fatalf("event payload shape wrong: %s", body.Events[0].Payload)
	}
	if body.Status != "completed" || body.TerminationReason != "wall_clock_timeout" {
		t.Fatalf("event status=%q reason=%q", body.Status, body.TerminationReason)
	}

	code, raw = designReq(t, app, token, "GET", "/api/execgov/runs/missing/events", nil)
	if code != fiber.StatusNotFound {
		t.Fatalf("missing run events status %d: %s", code, raw)
	}
}
