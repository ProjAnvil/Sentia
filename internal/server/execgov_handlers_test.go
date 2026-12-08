package server

import (
	"context"
	"encoding/json/v2"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
	"sentia/internal/execgov"
	"sentia/internal/model"
	"sentia/internal/store"
)

type execGovResponse struct {
	Config   execgov.Config `json:"config"`
	Defaults execgov.Config `json:"defaults"`
	Runs     []struct {
		ID                string `json:"id"`
		Kind              string `json:"kind"`
		Status            string `json:"status"`
		TerminationReason string `json:"termination_reason"`
		DurationMS        int64  `json:"duration_ms"`
	} `json:"runs"`
	Stats struct {
		Running  int64 `json:"running"`
		Finished int64 `json:"finished"`
		Failed   int64 `json:"failed"`
		Timeout  int64 `json:"timeout"`
		Outcomes []struct {
			Date    string `json:"date"`
			Success int64  `json:"success"`
			Failed  int64  `json:"failed"`
		} `json:"outcomes"`
		DurationTrend []struct {
			Date       string  `json:"date"`
			AvgSeconds float64 `json:"avg_seconds"`
			P95Seconds float64 `json:"p95_seconds"`
		} `json:"duration_trend"`
	} `json:"stats"`
	Total  int64 `json:"total"`
	Events []struct {
		Seq     int64  `json:"seq"`
		Payload string `json:"payload"`
	} `json:"events"`
	Status            string               `json:"status"`
	TerminationReason string               `json:"termination_reason"`
	Grants            []model.ExecGovGrant `json:"grants"`
}

func execGovBody(t *testing.T, raw string) execGovResponse {
	t.Helper()
	var out execGovResponse
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatalf("response JSON %q: %v", raw, err)
	}
	return out
}

func execGovUserToken(t *testing.T, st *store.Store, email, group string) (int64, string) {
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

func execGovProject(t *testing.T, st *store.Store, name string) int64 {
	t.Helper()
	p := &model.Project{Name: name}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	return p.ID
}

func execGovJoinProject(t *testing.T, st *store.Store, userID, projectID int64) {
	t.Helper()
	if err := st.SetProjectMember(projectID, userID, "member"); err != nil {
		t.Fatal(err)
	}
}

func execGovRunRow(id string, projectID int64, status string, started time.Time) *model.ExecGovRun {
	return &model.ExecGovRun{
		ID: id, Kind: string(execgov.KindAgentRun), RefID: "ref-" + id,
		ProjectID: projectID, Status: status, StartedAt: started,
		LastProgressAt: started, Deadline: started.Add(time.Hour),
		PolicyJSON: `{}`, MetadataJSON: `{}`,
	}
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
	if got := body.Defaults.Policies[execgov.KindPerceptionRun].WallClockSeconds; got != 4*3600 {
		t.Fatalf("perception.run default wall_clock_seconds = %d, want %d", got, 4*3600)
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

func TestExecGovRunListHonorsGrantScopeAndProjectAdmin(t *testing.T) {
	_, st, app, _ := designTestApp(t)
	projectA := execGovProject(t, st, "execgov-list-a")
	projectB := execGovProject(t, st, "execgov-list-b")
	now := time.Now().UTC()
	for _, run := range []*model.ExecGovRun{
		execGovRunRow("run-global", 0, "success", now),
		execGovRunRow("run-a", projectA, "running", now),
		execGovRunRow("run-b", projectB, "failed", now),
	} {
		if err := st.CreateExecGovRun(run); err != nil {
			t.Fatal(err)
		}
	}

	viewerID, viewer := execGovUserToken(t, st, "execgov-list-viewer@test.local", "operations")
	// Project membership is the hard outer boundary: even a global grant cannot
	// reveal runs from a project the user does not belong to.
	execGovJoinProject(t, st, viewerID, projectA)
	if code, raw := designReq(t, app, viewer, "GET", "/api/execgov/runs", nil); code != fiber.StatusForbidden {
		t.Fatalf("ungranted run list = %d %s, want 403", code, raw)
	}

	if err := st.SetExecGovGrant(model.ExecGovGrant{
		Scope: "project", ProjectID: projectA, PrincipalType: "user", UserID: viewerID,
		Action: store.ExecGovRead, Allowed: true,
	}); err != nil {
		t.Fatal(err)
	}
	code, raw := designReq(t, app, viewer, "GET", "/api/execgov/runs", nil)
	if code != fiber.StatusOK {
		t.Fatalf("project-granted run list = %d %s", code, raw)
	}
	body := execGovBody(t, raw)
	if body.Total != 1 || len(body.Runs) != 1 || body.Runs[0].ID != "run-a" {
		t.Fatalf("project-granted runs = %+v total=%d, want only run-a", body.Runs, body.Total)
	}

	projectAdminID, projectAdmin := execGovUserToken(t, st, "execgov-list-padmin@test.local", "project_admin")
	execGovJoinProject(t, st, projectAdminID, projectA)
	execGovJoinProject(t, st, projectAdminID, projectB)
	code, raw = designReq(t, app, projectAdmin, "GET", "/api/execgov/runs", nil)
	if code != fiber.StatusOK {
		t.Fatalf("project admin run list = %d %s", code, raw)
	}
	body = execGovBody(t, raw)
	if body.Total != 2 || len(body.Runs) != 2 {
		t.Fatalf("project admin runs = %+v total=%d, want two project runs", body.Runs, body.Total)
	}
	for _, run := range body.Runs {
		if run.ID == "run-global" {
			t.Fatal("project admin must not see global runs")
		}
	}

	if err := st.SetExecGovGrant(model.ExecGovGrant{
		Scope: "global", PrincipalType: "role", PrincipalRole: "operations",
		Action: store.ExecGovRead, Allowed: true,
	}); err != nil {
		t.Fatal(err)
	}
	code, raw = designReq(t, app, viewer, "GET", "/api/execgov/runs", nil)
	if code != fiber.StatusOK {
		t.Fatalf("global-granted run list = %d %s", code, raw)
	}
	body = execGovBody(t, raw)
	if body.Total != 1 || len(body.Runs) != 1 || body.Runs[0].ID != "run-a" {
		t.Fatalf("global-granted runs = %+v total=%d, want only the member project run", body.Runs, body.Total)
	}
}

func TestExecGovRunListExposesDurationAndDashboardSeries(t *testing.T) {
	_, st, app, token := designTestApp(t)
	dayStart := time.Now().UTC().Truncate(24 * time.Hour).Add(time.Hour)
	successEnd := dayStart.Add(time.Hour)
	failedEnd := dayStart.Add(30 * time.Minute)
	success := execGovRunRow("run-success", 0, "success", dayStart)
	success.FinishedAt = &successEnd
	success.TerminationReason = string(execgov.ReasonCompleted)
	failed := execGovRunRow("run-failed", 0, "failed", dayStart)
	failed.FinishedAt = &failedEnd
	failed.TerminationReason = string(execgov.ReasonFailed)
	for _, run := range []*model.ExecGovRun{success, failed, execGovRunRow("run-running", 0, "running", dayStart)} {
		if err := st.CreateExecGovRun(run); err != nil {
			t.Fatal(err)
		}
	}

	code, raw := designReq(t, app, token, "GET", "/api/execgov/runs", nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET runs status %d: %s", code, raw)
	}
	body := execGovBody(t, raw)
	durations := map[string]int64{}
	for _, run := range body.Runs {
		durations[run.ID] = run.DurationMS
	}
	if durations["run-success"] != int64(time.Hour/time.Millisecond) || durations["run-failed"] != int64(30*time.Minute/time.Millisecond) {
		t.Fatalf("duration_ms = %+v, want 1h and 30m", durations)
	}
	if len(body.Stats.Outcomes) != 7 || len(body.Stats.DurationTrend) != 7 {
		t.Fatalf("dashboard series lengths = %d/%d, want 7/7", len(body.Stats.Outcomes), len(body.Stats.DurationTrend))
	}
	today := dayStart.Format("2006-01-02")
	foundToday := false
	for _, point := range body.Stats.Outcomes {
		if point.Date != today {
			continue
		}
		foundToday = true
		if point.Success != 1 || point.Failed != 1 {
			t.Fatalf("today outcome = %+v, want 1 success and 1 failure", point)
		}
	}
	if !foundToday {
		t.Fatalf("outcomes do not include today %q", today)
	}
	foundTrend := false
	for _, point := range body.Stats.DurationTrend {
		if point.Date != today {
			continue
		}
		foundTrend = true
		if point.AvgSeconds != 2700 || point.P95Seconds != 3600 {
			t.Fatalf("today duration trend = %+v, want avg=2700 p95=3600", point)
		}
	}
	if !foundTrend {
		t.Fatalf("duration trend does not include today %q", today)
	}
}

func TestExecGovEventsRequireProjectScopedRead(t *testing.T) {
	_, st, app, _ := designTestApp(t)
	projectA := execGovProject(t, st, "execgov-events-a")
	projectB := execGovProject(t, st, "execgov-events-b")
	started := time.Now().UTC()
	if err := st.CreateExecGovRun(execGovRunRow("events-a", projectA, "running", started)); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateExecGovRun(execGovRunRow("events-global", 0, "running", started)); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AppendExecGovEvent("events-a", execgov.Event{
		Type: "log", Channel: "system", Message: "visible", At: started,
	}); err != nil {
		t.Fatal(err)
	}

	viewerID, viewer := execGovUserToken(t, st, "execgov-events-viewer@test.local", "operations")
	if code, raw := designReq(t, app, viewer, "GET", "/api/execgov/runs/events-a/events", nil); code != fiber.StatusForbidden {
		t.Fatalf("ungranted events = %d %s, want 403", code, raw)
	}
	if err := st.SetExecGovGrant(model.ExecGovGrant{
		Scope: "project", ProjectID: projectB, PrincipalType: "user", UserID: viewerID,
		Action: store.ExecGovRead, Allowed: true,
	}); err != nil {
		t.Fatal(err)
	}
	if code, raw := designReq(t, app, viewer, "GET", "/api/execgov/runs/events-a/events", nil); code != fiber.StatusForbidden {
		t.Fatalf("other-project events = %d %s, want 403", code, raw)
	}
	if err := st.SetExecGovGrant(model.ExecGovGrant{
		Scope: "project", ProjectID: projectA, PrincipalType: "user", UserID: viewerID,
		Action: store.ExecGovRead, Allowed: true,
	}); err != nil {
		t.Fatal(err)
	}
	execGovJoinProject(t, st, viewerID, projectA)
	code, raw := designReq(t, app, viewer, "GET", "/api/execgov/runs/events-a/events", nil)
	if code != fiber.StatusOK {
		t.Fatalf("granted events = %d %s", code, raw)
	}
	if body := execGovBody(t, raw); len(body.Events) != 1 || !strings.Contains(body.Events[0].Payload, "visible") {
		t.Fatalf("events body = %+v", body.Events)
	}

	projectAdminID, projectAdmin := execGovUserToken(t, st, "execgov-events-padmin@test.local", "project_admin")
	execGovJoinProject(t, st, projectAdminID, projectA)
	if code, raw := designReq(t, app, projectAdmin, "GET", "/api/execgov/runs/events-a/events", nil); code != fiber.StatusOK {
		t.Fatalf("project admin events = %d %s", code, raw)
	}
	if code, raw := designReq(t, app, projectAdmin, "GET", "/api/execgov/runs/events-global/events", nil); code != fiber.StatusForbidden {
		t.Fatalf("project admin global events = %d %s, want 403", code, raw)
	}
}

func TestExecGovStopRequiresDedicatedRight(t *testing.T) {
	_, st, app, _ := designTestApp(t)
	projectID := execGovProject(t, st, "execgov-stop")
	h, err := execgov.NewSupervisor().Begin(execgov.BeginInput{
		Ctx: context.Background(), Kind: execgov.KindAgentRun, RefID: "stop-ref",
		Policy: execgov.Policy{WallClock: time.Hour},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.CreateExecGovRun(execGovRunRow(h.ID(), projectID, "running", time.Now().UTC())); err != nil {
		t.Fatal(err)
	}

	viewerID, viewer := execGovUserToken(t, st, "execgov-stop-viewer@test.local", "operations")
	execGovJoinProject(t, st, viewerID, projectID)
	if err := st.SetExecGovGrant(model.ExecGovGrant{
		Scope: "project", ProjectID: projectID, PrincipalType: "user", UserID: viewerID,
		Action: store.ExecGovRead, Allowed: true,
	}); err != nil {
		t.Fatal(err)
	}
	if code, raw := designReq(t, app, viewer, "POST", "/api/execgov/runs/"+h.ID()+"/stop", nil); code != fiber.StatusForbidden {
		t.Fatalf("read-only stop = %d %s, want 403", code, raw)
	}

	if err := st.SetExecGovGrant(model.ExecGovGrant{
		Scope: "project", ProjectID: projectID, PrincipalType: "user", UserID: viewerID,
		Action: store.ExecGovStop, Allowed: true,
	}); err != nil {
		t.Fatal(err)
	}
	code, raw := designReq(t, app, viewer, "POST", "/api/execgov/runs/"+h.ID()+"/stop", nil)
	if code != fiber.StatusOK {
		t.Fatalf("stopped run = %d %s", code, raw)
	}
	select {
	case <-h.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("stopped handle did not terminate")
	}
	if h.Reason() != execgov.ReasonCancelled {
		t.Fatalf("termination reason = %q, want %q", h.Reason(), execgov.ReasonCancelled)
	}
}

func TestExecGovGrantsAreAdminIssuedAndScopeLimited(t *testing.T) {
	_, st, app, admin := designTestApp(t)
	projectID := execGovProject(t, st, "execgov-grants")
	_, viewer := execGovUserToken(t, st, "execgov-grants-viewer@test.local", "operations")
	projectAdminID, projectAdmin := execGovUserToken(t, st, "execgov-grants-padmin@test.local", "project_admin")
	execGovJoinProject(t, st, projectAdminID, projectID)

	code, raw := designReq(t, app, admin, "GET", "/api/execgov/grants", nil)
	if code != fiber.StatusOK || len(execGovBody(t, raw).Grants) != 0 {
		t.Fatalf("admin grants = %d %s, want empty", code, raw)
	}

	globalGrant := model.ExecGovGrant{
		Scope: "global", PrincipalType: "role", PrincipalRole: "operations",
		Action: store.ExecGovRead, Allowed: true,
	}
	if code, raw := designReq(t, app, viewer, "PUT", "/api/execgov/grants", globalGrant); code != fiber.StatusForbidden {
		t.Fatalf("viewer grant = %d %s, want 403", code, raw)
	}
	if code, raw := designReq(t, app, projectAdmin, "PUT", "/api/execgov/grants", globalGrant); code != fiber.StatusForbidden {
		t.Fatalf("project admin global grant = %d %s, want 403", code, raw)
	}
	if code, raw := designReq(t, app, admin, "PUT", "/api/execgov/grants", globalGrant); code != fiber.StatusOK {
		t.Fatalf("admin global grant = %d %s", code, raw)
	}

	projectGrant := model.ExecGovGrant{
		Scope: "project", ProjectID: projectID, PrincipalType: "role", PrincipalRole: "operations",
		Action: store.ExecGovStop, Allowed: true,
	}
	if code, raw := designReq(t, app, projectAdmin, "PUT", "/api/execgov/grants", projectGrant); code != fiber.StatusOK {
		t.Fatalf("project admin grant = %d %s", code, raw)
	}
	code, raw = designReq(t, app, projectAdmin, "GET", "/api/execgov/grants", nil)
	if code != fiber.StatusOK {
		t.Fatalf("project admin grant list = %d %s", code, raw)
	}
	grants := execGovBody(t, raw).Grants
	if len(grants) != 1 || grants[0].Scope != "project" || grants[0].ProjectID != projectID {
		t.Fatalf("project admin visible grants = %+v, want one project row", grants)
	}
	if code, raw := designReq(t, app, projectAdmin, "GET", "/api/execgov/grants?scope=global", nil); code != fiber.StatusForbidden {
		t.Fatalf("project admin global grant list = %d %s, want 403", code, raw)
	}
	if code, raw := designReq(t, app, viewer, "GET", "/api/execgov/grants", nil); code != fiber.StatusForbidden {
		t.Fatalf("viewer grant list = %d %s, want 403", code, raw)
	}

	code, raw = designReq(t, app, admin, "GET", "/api/execgov/grants", nil)
	if code != fiber.StatusOK || len(execGovBody(t, raw).Grants) != 2 {
		t.Fatalf("admin grant list = %d %s, want two rows", code, raw)
	}
	projectGrant.Allowed = false
	if code, raw := designReq(t, app, projectAdmin, "PUT", "/api/execgov/grants", projectGrant); code != fiber.StatusOK {
		t.Fatalf("project admin revoke = %d %s", code, raw)
	}
	code, raw = designReq(t, app, admin, "GET", "/api/execgov/grants", nil)
	grants = execGovBody(t, raw).Grants
	if code != fiber.StatusOK || len(grants) != 1 || grants[0].Scope != "global" {
		t.Fatalf("grants after revoke = %d %+v, want one global row", code, grants)
	}
}
