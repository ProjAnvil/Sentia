// perception_execgov_test.go: AI perception is a governed runtime execution.
// Covers start/finalize, event streaming, failure, operator stop and the
// startup sweep that closes crash-orphaned perception runs.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/execgov"
	"sentia/internal/model"
	"sentia/internal/perception"
	"sentia/internal/store"
)

func swapPerceptionExecFn(t *testing.T, fn func(context.Context, *model.PerceptionTask, perception.Deps) (string, error)) {
	t.Helper()
	old := perceptionExecFn
	perceptionExecFn = fn
	t.Cleanup(func() { perceptionExecFn = old })
}

func perceptionRuns(t *testing.T, st *store.Store) []model.ExecGovRun {
	t.Helper()
	rows := []model.ExecGovRun{}
	if err := st.DB().Where("kind = ?", string(execgov.KindPerceptionRun)).Order("started_at").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestPerceptionGovernedRunSuccess(t *testing.T) {
	srv, st, app, token := designTestApp(t)
	repoID := designRepo(t, st)
	swapPerceptionExecFn(t, func(ctx context.Context, task *model.PerceptionTask, deps perception.Deps) (string, error) {
		deps.OnEvent("model", "turn=1", map[string]any{"turn": 1})
		deps.OnEvent("tool", "tool=sentia_sentia_design_upsert_draft", map[string]any{"tool": "sentia_sentia_design_upsert_draft"})
		return `{"task_id":91,"repo_id":1,"kinds":"enum,database","model_calls":1,"tool_calls":1,"drafts":{"enum":[7],"database":[9]}}`, nil
	})

	result, err := srv.runPerceptionGoverned(context.Background(), &model.PerceptionTask{
		ID: 91, RepoID: repoID, Kinds: "enum,database", BatchID: 3,
	})
	if err != nil {
		t.Fatalf("governed perception failed: %v", err)
	}
	if !strings.Contains(result, `"drafts"`) {
		t.Fatalf("result summary lost: %s", result)
	}

	rows := perceptionRuns(t, st)
	if len(rows) != 1 {
		t.Fatalf("want 1 governed perception run, got %d", len(rows))
	}
	run := rows[0]
	if run.Status != "success" || run.TerminationReason != string(execgov.ReasonCompleted) {
		t.Fatalf("terminal state = %s/%s, want success/completed", run.Status, run.TerminationReason)
	}
	if run.RefID != "91" {
		t.Fatalf("ref_id = %q, want perception task id 91", run.RefID)
	}
	if run.Error != "" {
		t.Fatalf("success run carries an error: %q", run.Error)
	}
	var meta map[string]any
	if err := json.Unmarshal([]byte(run.MetadataJSON), &meta); err != nil {
		t.Fatalf("metadata_json invalid: %v", err)
	}
	if meta["repo_name"] != "design-svc" || meta["kinds"] != "enum,database" || meta["batch_id"] != float64(3) {
		t.Fatalf("metadata missing dispatch context: %+v", meta)
	}
	if meta["drafts"] != float64(2) || meta["model_calls"] != float64(1) {
		t.Fatalf("metadata missing outcome summary: %+v", meta)
	}

	events, err := st.ListExecGovEventsAfter(run.ID, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	channels := map[string]bool{}
	for _, ev := range events {
		channels[ev.Channel] = true
	}
	for _, want := range []string{"system", "model", "tool"} {
		if !channels[want] {
			t.Fatalf("missing %s event in run stream: %+v", want, channels)
		}
	}

	code, raw := designReq(t, app, token, "GET", "/api/execgov/runs?kind=perception.run", nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET runs by perception kind: %d %s", code, raw)
	}
	body := execGovBody(t, raw)
	if len(body.Runs) != 1 || body.Runs[0].Kind != string(execgov.KindPerceptionRun) {
		t.Fatalf("overview does not expose perception runs: %s", raw)
	}
}

func TestPerceptionGovernedRunFailure(t *testing.T) {
	srv, st, _, _ := designTestApp(t)
	repoID := designRepo(t, st)
	swapPerceptionExecFn(t, func(_ context.Context, _ *model.PerceptionTask, _ perception.Deps) (string, error) {
		return "", errors.New("LLM provider unavailable")
	})

	if _, err := srv.runPerceptionGoverned(context.Background(), &model.PerceptionTask{
		ID: 92, RepoID: repoID, Kinds: "redis_key",
	}); err == nil {
		t.Fatal("expected the perception error to propagate to the queue consumer")
	}
	rows := perceptionRuns(t, st)
	if len(rows) != 1 {
		t.Fatalf("want 1 run, got %d", len(rows))
	}
	if rows[0].Status != "failed" || rows[0].TerminationReason != string(execgov.ReasonFailed) {
		t.Fatalf("terminal state = %s/%s, want failed/failed", rows[0].Status, rows[0].TerminationReason)
	}
	if rows[0].Error != "LLM provider unavailable" {
		t.Fatalf("error not persisted: %q", rows[0].Error)
	}
}

func TestPerceptionGovernedRunStopsOnOperatorCancel(t *testing.T) {
	srv, st, _, _ := designTestApp(t)
	repoID := designRepo(t, st)
	started := make(chan struct{})
	swapPerceptionExecFn(t, func(ctx context.Context, _ *model.PerceptionTask, _ perception.Deps) (string, error) {
		close(started)
		<-ctx.Done()
		return "", ctx.Err()
	})

	type outcome struct {
		result string
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		res, err := srv.runPerceptionGoverned(context.Background(), &model.PerceptionTask{
			ID: 93, RepoID: repoID, Kinds: "enum",
		})
		done <- outcome{res, err}
	}()
	<-started

	var runID string
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		rows := perceptionRuns(t, st)
		if len(rows) == 1 && rows[0].Status == "running" {
			runID = rows[0].ID
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if runID == "" {
		t.Fatal("no live governed perception run appeared")
	}
	if !execgov.CancelRun(runID) {
		t.Fatal("CancelRun could not find the active perception supervisor")
	}
	select {
	case out := <-done:
		if out.err == nil {
			t.Fatal("stopped perception should return a context error")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("perception did not unwind after stop")
	}

	rows := perceptionRuns(t, st)
	if rows[0].Status != "failed" || rows[0].TerminationReason != string(execgov.ReasonCancelled) {
		t.Fatalf("terminal state = %s/%s, want failed/cancelled", rows[0].Status, rows[0].TerminationReason)
	}
}

func TestFailStaleExecGovRunsOnlyTouchesPerception(t *testing.T) {
	_, st, _, _ := designTestApp(t)
	now := time.Now().UTC()
	stale := &model.ExecGovRun{
		ID: "perception-stale", Kind: string(execgov.KindPerceptionRun), RefID: "55",
		Status: "running", StartedAt: now, LastProgressAt: now, Deadline: now.Add(time.Hour),
		PolicyJSON: `{}`, MetadataJSON: `{}`,
	}
	other := &model.ExecGovRun{
		ID: "agent-stale", Kind: string(execgov.KindAgentRun), RefID: "56",
		Status: "running", StartedAt: now, LastProgressAt: now, Deadline: now.Add(time.Hour),
		PolicyJSON: `{}`, MetadataJSON: `{}`,
	}
	if err := st.CreateExecGovRun(stale); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateExecGovRun(other); err != nil {
		t.Fatal(err)
	}

	n, err := st.FailStaleExecGovRuns(string(execgov.KindPerceptionRun), "interrupted", "interrupted by process restart")
	if err != nil || n != 1 {
		t.Fatalf("sweep affected %d rows, err=%v; want 1", n, err)
	}
	var got model.ExecGovRun
	if err := st.DB().Where("id = ?", stale.ID).First(&got).Error; err != nil {
		t.Fatal(err)
	}
	if got.Status != "failed" || got.TerminationReason != "interrupted" || got.FinishedAt == nil {
		t.Fatalf("stale perception run not closed: %+v", got)
	}
	var untouched model.ExecGovRun
	if err := st.DB().Where("id = ?", other.ID).First(&untouched).Error; err != nil {
		t.Fatal(err)
	}
	if untouched.Status != "running" {
		t.Fatalf("sweep touched an unrelated kind: %+v", untouched)
	}
}
