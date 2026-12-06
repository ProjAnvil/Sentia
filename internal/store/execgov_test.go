package store

import (
	"encoding/json/v2"
	"sync"
	"testing"
	"time"

	"sentia/internal/execgov"
	"sentia/internal/model"
)

func openExecGovStore(t *testing.T) *Store {
	t.Helper()
	s, err := OpenPlain(t.TempDir()+"/execgov.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SeedGroupsOnly(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func createExecGovRun(t *testing.T, s *Store, id, kind string) {
	t.Helper()
	now := Now()
	run := &model.ExecGovRun{
		ID: id, Kind: kind, RefID: "ref-" + id, Status: "running",
		StartedAt: now, LastProgressAt: now, Deadline: now.Add(time.Hour),
		PolicyJSON: `{"version":1}`, MetadataJSON: `{}`,
	}
	if err := s.CreateExecGovRun(run); err != nil {
		t.Fatalf("CreateExecGovRun: %v", err)
	}
}

func TestExecGovGrantsAreScopedAndRevocable(t *testing.T) {
	s := openExecGovStore(t)
	u, err := s.CreateUser("viewer@example.com", "Viewer", "pw", false, []string{"operations"}, "")
	if err != nil {
		t.Fatal(err)
	}

	if s.ExecGovAllowed(u, ExecGovRead, 0) {
		t.Fatal("no grant must deny overview")
	}
	if err := s.SetExecGovGrant(model.ExecGovGrant{
		Scope: "global", PrincipalType: "role", PrincipalRole: "operations",
		Action: ExecGovRead, Allowed: true,
	}); err != nil {
		t.Fatal(err)
	}
	if !s.ExecGovAllowed(u, ExecGovRead, 0) || !s.ExecGovAllowed(u, ExecGovRead, 42) {
		t.Fatal("global role grant must apply everywhere")
	}
	if s.ExecGovAllowed(u, ExecGovStop, 0) {
		t.Fatal("read grant must not imply stop")
	}

	if err := s.SetExecGovGrant(model.ExecGovGrant{
		Scope: "project", ProjectID: 42, PrincipalType: "user", UserID: u.ID,
		Action: ExecGovStop, Allowed: true,
	}); err != nil {
		t.Fatal(err)
	}
	if !s.ExecGovAllowed(u, ExecGovStop, 42) || s.ExecGovAllowed(u, ExecGovStop, 43) {
		t.Fatal("project user grant must be project-scoped")
	}
	ids, err := s.ExecGovGrantProjectIDs(u, ExecGovStop)
	if err != nil || len(ids) != 1 || ids[0] != 42 {
		t.Fatalf("grant project ids = %v, err=%v", ids, err)
	}

	if err := s.SetExecGovGrant(model.ExecGovGrant{
		Scope: "project", ProjectID: 42, PrincipalType: "user", UserID: u.ID,
		Action: ExecGovStop, Allowed: false,
	}); err != nil {
		t.Fatal(err)
	}
	if s.ExecGovAllowed(u, ExecGovStop, 42) {
		t.Fatal("revoke must remove the grant")
	}
}

func TestExecGovProjectAdminRightsAreScoped(t *testing.T) {
	s := openExecGovStore(t)
	if err := s.SeedMenuRegistryOnly(); err != nil {
		t.Fatal(err)
	}
	padmin, err := s.CreateUser("padmin@example.com", "Project Admin", "pw", false, []string{"project_admin"}, "")
	if err != nil {
		t.Fatal(err)
	}
	viewer, err := s.CreateUser("plain@example.com", "Viewer", "pw", false, []string{"operations"}, "")
	if err != nil {
		t.Fatal(err)
	}

	if !s.IsProjectAdmin(padmin, 42) || !s.IsProjectAdminAny(padmin) {
		t.Fatal("project_admin group must administer project-scoped executions")
	}
	if s.IsProjectAdmin(viewer, 42) || s.ExecGovAllowed(viewer, ExecGovRead, 42) {
		t.Fatal("plain member must not inherit project-admin execution rights")
	}
	actions := map[string]bool{}
	for _, action := range s.EffectiveActions(padmin) {
		actions[action] = true
	}
	for _, action := range []string{ExecGovRead, ExecGovStop, ExecGovGrant} {
		if !actions[action] {
			t.Fatalf("project admin effective actions missing %s: %v", action, actions)
		}
	}
	menus, err := s.VisibleMenus(padmin)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, menu := range menus {
		if menu.Key == "execgov-runs" {
			found = true
		}
	}
	if !found {
		t.Fatal("project admin must see the execution overview menu")
	}
}

func TestExecGovEventSeqIsMonotonic(t *testing.T) {
	s := openExecGovStore(t)
	createExecGovRun(t, s, "run-seq", string(execgov.KindAgentRun))

	for i := 1; i <= 5; i++ {
		seq, err := s.AppendExecGovEvent("run-seq", execgov.Event{
			Type: "log", Channel: "system", Message: "event",
			At: Now(), Data: map[string]any{"step": i},
		})
		if err != nil {
			t.Fatalf("AppendExecGovEvent #%d: %v", i, err)
		}
		if seq != int64(i) {
			t.Fatalf("seq = %d, want %d", seq, i)
		}
	}

	events, err := s.ListExecGovEventsAfter("run-seq", 2, 0)
	if err != nil {
		t.Fatalf("ListExecGovEventsAfter: %v", err)
	}
	if len(events) != 3 || events[0].Seq != 3 || events[2].Seq != 5 {
		t.Fatalf("events after 2 = %+v, want seq 3..5", events)
	}
	var payload struct {
		Type    string         `json:"type"`
		Channel string         `json:"channel"`
		Message string         `json:"message"`
		At      time.Time      `json:"at"`
		Data    map[string]any `json:"data"`
	}
	if err := json.Unmarshal([]byte(events[0].Payload), &payload); err != nil {
		t.Fatalf("payload JSON: %v", err)
	}
	if payload.Type != "log" || payload.Channel != "system" || payload.Message != "event" || payload.At.IsZero() {
		t.Fatalf("payload missing event fields: %+v", payload)
	}
	if payload.Data["step"] != float64(3) {
		t.Fatalf("payload data = %v, want step 3", payload.Data)
	}
}

func TestExecGovEventSeqConcurrentAppendsStayUnique(t *testing.T) {
	s := openExecGovStore(t)
	createExecGovRun(t, s, "run-concurrent", string(execgov.KindCommand))

	const n = 12
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.AppendExecGovEvent("run-concurrent", execgov.Event{
				Type: "log", Channel: "worker", At: Now(),
			})
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent append: %v", err)
		}
	}

	events, err := s.ListExecGovEventsAfter("run-concurrent", 0, 0)
	if err != nil {
		t.Fatalf("list concurrent events: %v", err)
	}
	if len(events) != n {
		t.Fatalf("event count = %d, want %d", len(events), n)
	}
	seen := map[int64]bool{}
	for i, ev := range events {
		if seen[ev.Seq] {
			t.Fatalf("duplicate seq %d", ev.Seq)
		}
		seen[ev.Seq] = true
		if ev.Seq != int64(i+1) {
			t.Fatalf("event %d seq = %d, want %d", i, ev.Seq, i+1)
		}
	}
}

func TestExecGovRunLifecycleAndSink(t *testing.T) {
	s := openExecGovStore(t)
	createExecGovRun(t, s, "run-finish", string(execgov.KindKBQuery))

	if err := s.TouchExecGovRunProgress("run-finish"); err != nil {
		t.Fatalf("TouchExecGovRunProgress: %v", err)
	}
	exit := 0
	if err := s.FinishExecGovRun("run-finish", "completed", "completed", "",
		map[string]any{"ok": true}, &exit); err != nil {
		t.Fatalf("FinishExecGovRun: %v", err)
	}
	sink := &ExecGovEventSink{St: s}
	if err := sink.AppendExecutionEvent(nil, "run-finish", execgov.Event{
		Type: "log", Channel: "system", Message: "done", At: Now(),
	}); err != nil {
		t.Fatalf("sink append: %v", err)
	}

	runs, err := s.ListExecGovRuns(string(execgov.KindKBQuery), 10)
	if err != nil || len(runs) != 1 {
		t.Fatalf("ListExecGovRuns = %v, %v", runs, err)
	}
	run := runs[0]
	if run.FinishedAt == nil || run.Status != "completed" || run.TerminationReason != "completed" ||
		run.ExitCode == nil || *run.ExitCode != 0 || run.MetadataJSON != `{"ok":true}` {
		t.Fatalf("unexpected finished run: %+v", run)
	}
	if run.LastProgressAt.Equal(run.StartedAt) {
		t.Fatalf("last_progress_at was not advanced")
	}
	events, err := s.ListExecGovEventsAfter("run-finish", 0, 10)
	if err != nil || len(events) != 1 || events[0].Seq != 1 {
		t.Fatalf("sink events = %+v, %v", events, err)
	}
}
