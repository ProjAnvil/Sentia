// perceive_batch_test.go: POST /api/perceive-batch + GET /api/perception/batch/:id (Task 12) —
// full-stack round trips through the route table: dispatch (repo_ids XOR all, per-repo overlay
// precheck with forbidden skips, empty-batch 400, append-retry aggregation) and the aggregate
// view serialization (omitted zero timestamps, null error, running->done transition). Reuses
// the designTestApp/designReq helpers from designs_test.go; OpenPlain per the test constraints.
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	gormlogger "gorm.io/gorm/logger"

	"sentia/internal/errcode"
	"sentia/internal/model"
	"sentia/internal/store"
)

// batchProject creates a project with n repos inside it, returning (projectID, repoIDs).
func batchProject(t *testing.T, st *store.Store, name string, n int) (int64, []int64) {
	t.Helper()
	p := &model.Project{Name: name}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	ids := make([]int64, 0, n)
	for i := 0; i < n; i++ {
		r := &model.Repo{ProjectID: p.ID, Name: fmt.Sprintf("%s-repo-%d", name, i), URL: t.TempDir()}
		if err := st.CreateRepo(r, ""); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, r.ID)
	}
	return p.ID, ids
}

// batchDispatchResp decodes the 202 dispatch body {batch_id, accepted, skipped}.
type batchDispatchResp struct {
	BatchID  int64              `json:"batch_id"`
	Accepted []int64            `json:"accepted"`
	Skipped  []store.SkipReason `json:"skipped"`
}

// batchPost posts a dispatch and decodes the body (status returned raw for the caller's assert).
func batchPost(t *testing.T, app *fiber.App, token string, payload map[string]any) (int, batchDispatchResp, string) {
	t.Helper()
	code, raw := designReq(t, app, token, fiber.MethodPost, "/api/perceive-batch", payload)
	var resp batchDispatchResp
	_ = json.Unmarshal([]byte(raw), &resp)
	return code, resp, raw
}

// batchViewRaw GETs the aggregate view as a raw JSON map, so key omission (zero timestamps)
// is assertable rather than hidden behind zero-value struct decoding.
func batchViewRaw(t *testing.T, app *fiber.App, token string, batchID int64) (int, map[string]any, string) {
	t.Helper()
	code, raw := designReq(t, app, token, fiber.MethodGet, fmt.Sprintf("/api/perception/batch/%d", batchID), nil)
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatalf("decode batch view: %v; body=%s", err, raw)
	}
	return code, m, raw
}

// viewRepos extracts the repos array of a decoded view.
func viewRepos(t *testing.T, view map[string]any) []map[string]any {
	t.Helper()
	arr, ok := view["repos"].([]any)
	if !ok {
		t.Fatalf("view has no repos array: %v", view)
	}
	out := make([]map[string]any, 0, len(arr))
	for _, it := range arr {
		m, ok := it.(map[string]any)
		if !ok {
			t.Fatalf("repos member is not an object: %v", it)
		}
		out = append(out, m)
	}
	return out
}

// idSetEquals asserts two int64 slices hold the same set of values.
func idSetEquals(t *testing.T, label string, got []int64, want []int64) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s = %v, want set %v", label, got, want)
	}
	set := map[int64]bool{}
	for _, id := range got {
		set[id] = true
	}
	for _, id := range want {
		if !set[id] {
			t.Fatalf("%s = %v, missing %d (want set %v)", label, got, id, want)
		}
	}
}

// TestPerceiveBatchSingleRepoRoundTrip: dispatch one repo, poll the aggregate, and watch the
// serialization contract — queued member omits started_at/finished_at and carries error null;
// after claim+finish the timestamps appear and the state reaches done. Audit gains one
// perception.batch entry for the dispatch.
func TestPerceiveBatchSingleRepoRoundTrip(t *testing.T) {
	_, st, app, token := designTestApp(t)
	_, repos := batchProject(t, st, "roundtrip", 1)

	code, resp, raw := batchPost(t, app, token,
		map[string]any{"repo_ids": repos, "kinds": []string{"enum"}})
	if code != fiber.StatusAccepted {
		t.Fatalf("dispatch status = %d, want 202; body=%s", code, raw)
	}
	if resp.BatchID == 0 {
		t.Fatalf("batch_id must be non-zero; body=%s", raw)
	}
	idSetEquals(t, "accepted", resp.Accepted, repos)
	if len(resp.Skipped) != 0 {
		t.Fatalf("skipped = %v, want empty; body=%s", resp.Skipped, raw)
	}

	// Queued view: state running, timestamps omitted, error null, empty draft maps.
	vcode, view, vraw := batchViewRaw(t, app, token, resp.BatchID)
	if vcode != fiber.StatusOK {
		t.Fatalf("view status = %d, want 200; body=%s", vcode, vraw)
	}
	if view["state"] != store.BatchStateRunning || view["total"] != float64(1) {
		t.Fatalf("view state/total = %v/%v, want running/1; body=%s", view["state"], view["total"], vraw)
	}
	byState, _ := view["by_state"].(map[string]any)
	if byState["queued"] != float64(1) {
		t.Fatalf("by_state = %v, want queued=1; body=%s", byState, vraw)
	}
	members := viewRepos(t, view)
	if len(members) != 1 {
		t.Fatalf("repos = %d members, want 1; body=%s", len(members), vraw)
	}
	m := members[0]
	if m["repo_id"] != float64(repos[0]) || m["name"] != "roundtrip-repo-0" ||
		m["status"] != "queued" || m["task_id"] == float64(0) {
		t.Fatalf("member = %v; body=%s", m, vraw)
	}
	for _, key := range []string{"started_at", "finished_at"} {
		if _, present := m[key]; present {
			t.Fatalf("queued member must omit %s (zero value); body=%s", key, vraw)
		}
	}
	if errV, present := m["error"]; !present || errV != nil {
		t.Fatalf("member error must serialize as null, got %v; body=%s", errV, vraw)
	}
	if _, ok := m["drafts"].(map[string]any); !ok {
		t.Fatalf("member drafts must be an object, got %v; body=%s", m["drafts"], vraw)
	}
	if _, ok := m["draft_ids"].(map[string]any); !ok {
		t.Fatalf("member draft_ids must be an object, got %v; body=%s", m["draft_ids"], vraw)
	}

	// Claim sets started_at (running) but not finished_at; finish sets it and reaches done.
	task, err := st.ClaimNextPerception()
	if err != nil || task == nil {
		t.Fatalf("claim: task=%v err=%v", task, err)
	}
	_, view, _ = batchViewRaw(t, app, token, resp.BatchID)
	m = viewRepos(t, view)[0]
	if _, present := m["started_at"]; !present {
		t.Fatalf("running member must expose started_at; body follows claim")
	}
	if _, present := m["finished_at"]; present {
		t.Fatalf("running member must omit finished_at")
	}
	if err := st.FinishPerception(task.ID, `{"model":"m","drafts":{"enum":[]}}`, false); err != nil {
		t.Fatal(err)
	}
	_, view, vraw = batchViewRaw(t, app, token, resp.BatchID)
	if view["state"] != store.BatchStateDone {
		t.Fatalf("state = %v, want done; body=%s", view["state"], vraw)
	}
	m = viewRepos(t, view)[0]
	if m["status"] != "done" {
		t.Fatalf("member status = %v, want done; body=%s", m["status"], vraw)
	}
	for _, key := range []string{"started_at", "finished_at"} {
		if _, present := m[key]; !present {
			t.Fatalf("done member must expose %s; body=%s", key, vraw)
		}
	}
	if errV, present := m["error"]; !present || errV != nil {
		t.Fatalf("done member error must stay null, got %v; body=%s", errV, vraw)
	}

	// Audit: exactly one perception.batch dispatch entry pointing at the batch.
	logs, err := st.ListAudit(store.AuditFilter{EntityType: "perception_batch"})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, l := range logs {
		if l.Action == "perception.batch" && l.EntityID == resp.BatchID {
			found = true
		}
	}
	if !found {
		t.Fatalf("no perception.batch audit entry for batch %d", resp.BatchID)
	}
}

// TestPerceiveBatchAllScoping: all=true + project_id dispatches strictly that project's repos;
// all=true without project_id spans every instance repo (the already-queued project members hit
// the running guard and come back skipped, not rejected).
func TestPerceiveBatchAllScoping(t *testing.T) {
	_, st, app, token := designTestApp(t)
	projA, reposA := batchProject(t, st, "scoping-a", 2)
	_, reposB := batchProject(t, st, "scoping-b", 1)

	code, resp, raw := batchPost(t, app, token,
		map[string]any{"all": true, "project_id": projA, "kinds": []string{"enum"}})
	if code != fiber.StatusAccepted {
		t.Fatalf("project-scoped dispatch status = %d, want 202; body=%s", code, raw)
	}
	idSetEquals(t, "accepted", resp.Accepted, reposA)
	if len(resp.Skipped) != 0 {
		t.Fatalf("skipped = %v, want empty; body=%s", resp.Skipped, raw)
	}

	// Instance-wide all: project A's repos are queued already -> skipped "running"; B accepted.
	code, resp, raw = batchPost(t, app, token,
		map[string]any{"all": true, "kinds": []string{"enum"}})
	if code != fiber.StatusAccepted {
		t.Fatalf("instance-wide dispatch status = %d, want 202; body=%s", code, raw)
	}
	idSetEquals(t, "accepted", resp.Accepted, reposB)
	if len(resp.Skipped) != 2 {
		t.Fatalf("skipped = %v, want the two queued project-A repos; body=%s", resp.Skipped, raw)
	}
	for _, sk := range resp.Skipped {
		if sk.Reason != store.SkipReasonRunning {
			t.Fatalf("skip reason = %q, want %q; body=%s", sk.Reason, store.SkipReasonRunning, raw)
		}
	}
}

// TestPerceiveBatchForbiddenSkipped: a project owner (overlay entity:write, no global grant)
// dispatches a mixed batch — the own-project repo is accepted, the foreign one comes back
// skipped reason "forbidden" instead of a 403; a batch of only foreign repos is 400
// PERCEPTION_BATCH_EMPTY.
func TestPerceiveBatchForbiddenSkipped(t *testing.T) {
	_, st, app, _ := designTestApp(t)
	projA, reposA := batchProject(t, st, "overlay-a", 1)
	_, reposB := batchProject(t, st, "overlay-b", 1)

	// Overlay seed: the owner role carries entity:write inside its own projects (Seed would
	// plant this row; SeedGroupsOnly leaves the matrix empty, so plant the one row we need).
	if err := st.DB().Create(&model.ProjectRoleMatrix{
		ProjectRole: "owner", Action: "entity:write", Allowed: true,
	}).Error; err != nil {
		t.Fatal(err)
	}
	u, err := st.CreateUser("batch-overlay@test.local", "overlay", "pass123", false,
		[]string{"product"}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetProjectMember(projA, u.ID, "owner"); err != nil {
		t.Fatal(err)
	}
	token, err := st.CreateSession(u.ID)
	if err != nil {
		t.Fatal(err)
	}

	code, resp, raw := batchPost(t, app, token,
		map[string]any{"repo_ids": []int64{reposA[0], reposB[0]}, "kinds": []string{"enum"}})
	if code != fiber.StatusAccepted {
		t.Fatalf("mixed dispatch status = %d, want 202 (partial acceptance); body=%s", code, raw)
	}
	idSetEquals(t, "accepted", resp.Accepted, reposA)
	if len(resp.Skipped) != 1 || resp.Skipped[0].RepoID != reposB[0] || resp.Skipped[0].Reason != "forbidden" {
		t.Fatalf("skipped = %v, want [{%d forbidden}]; body=%s", resp.Skipped, reposB[0], raw)
	}

	// Everything forbidden -> nothing dispatched -> 400 PERCEPTION_BATCH_EMPTY (not 403).
	code, _, raw = batchPost(t, app, token,
		map[string]any{"repo_ids": reposB, "kinds": []string{"enum"}})
	if code != fiber.StatusBadRequest {
		t.Fatalf("all-forbidden status = %d, want 400; body=%s", code, raw)
	}
	if !jsonCodeEquals(raw, "PERCEPTION_BATCH_EMPTY") {
		t.Fatalf("all-forbidden body = %s, want code PERCEPTION_BATCH_EMPTY", raw)
	}
}

// TestPerceiveBatchViewNotFoundAndInvalidID: unknown batch id -> 404
// PERCEPTION_BATCH_NOT_FOUND; non-positive or malformed ids are rejected 400 before the store.
func TestPerceiveBatchViewNotFoundAndInvalidID(t *testing.T) {
	_, _, app, token := designTestApp(t)

	code, raw := designReq(t, app, token, fiber.MethodGet, "/api/perception/batch/99999", nil)
	if code != fiber.StatusNotFound || !jsonCodeEquals(raw, "PERCEPTION_BATCH_NOT_FOUND") {
		t.Fatalf("unknown batch: status=%d body=%s, want 404 PERCEPTION_BATCH_NOT_FOUND", code, raw)
	}
	for _, id := range []string{"0", "-1", "abc"} {
		code, raw = designReq(t, app, token, fiber.MethodGet, "/api/perception/batch/"+id, nil)
		if code != fiber.StatusBadRequest || !jsonCodeEquals(raw, string(errcode.VALIDATION_INVALID_PARAM)) {
			t.Fatalf("invalid id %q: status=%d body=%s, want 400 VALIDATION_INVALID_PARAM", id, code, raw)
		}
	}
}

// TestPerceiveBatchEverythingSkipped: a repo already queued by the single-repo endpoint accepts
// nothing in batch form -> 400 PERCEPTION_BATCH_EMPTY (no phantom batch id).
func TestPerceiveBatchEverythingSkipped(t *testing.T) {
	_, st, app, token := designTestApp(t)
	_, repos := batchProject(t, st, "all-skipped", 1)

	if code, raw := designReq(t, app, token, fiber.MethodPost,
		fmt.Sprintf("/api/repos/%d/perceive", repos[0]),
		map[string]any{"kinds": []string{"enum"}}); code != fiber.StatusAccepted {
		t.Fatalf("single-repo dispatch status = %d, want 202; body=%s", code, raw)
	}
	code, resp, raw := batchPost(t, app, token,
		map[string]any{"repo_ids": repos, "kinds": []string{"enum"}})
	if code != fiber.StatusBadRequest || !jsonCodeEquals(raw, "PERCEPTION_BATCH_EMPTY") {
		t.Fatalf("everything-skipped: status=%d body=%s, want 400 PERCEPTION_BATCH_EMPTY", code, raw)
	}
	if resp.BatchID != 0 {
		t.Fatalf("no batch id may be minted for an empty batch, got %d", resp.BatchID)
	}
}

// TestPerceiveBatchAppendRetry: a partial_failed batch (one done, one failed with error text)
// retried with the original batch_id appends into the same batch — the aggregate stays total=2,
// keeps the done member, and legitimately flips state to running (latest-task basis, the
// documented carry-forward). Retrying into a batch that never existed is 404.
func TestPerceiveBatchAppendRetry(t *testing.T) {
	_, st, app, token := designTestApp(t)
	_, repos := batchProject(t, st, "retry", 2)

	code, resp, raw := batchPost(t, app, token,
		map[string]any{"repo_ids": repos, "kinds": []string{"enum"}})
	if code != fiber.StatusAccepted {
		t.Fatalf("dispatch status = %d, want 202; body=%s", code, raw)
	}
	batchID := resp.BatchID

	// Member 0 -> done, member 1 -> failed (claim order is id order).
	first, err := st.ClaimNextPerception()
	if err != nil || first == nil {
		t.Fatalf("claim first: %v err=%v", first, err)
	}
	if err := st.FinishPerception(first.ID, `{"drafts":{}}`, false); err != nil {
		t.Fatal(err)
	}
	second, err := st.ClaimNextPerception()
	if err != nil || second == nil {
		t.Fatalf("claim second: %v err=%v", second, err)
	}
	if err := st.FinishPerception(second.ID, "clone still in flight", true); err != nil {
		t.Fatal(err)
	}

	_, view, vraw := batchViewRaw(t, app, token, batchID)
	if view["state"] != store.BatchStatePartialFailed || view["total"] != float64(2) {
		t.Fatalf("state/total = %v/%v, want partial_failed/2; body=%s", view["state"], view["total"], vraw)
	}
	for _, m := range viewRepos(t, view) {
		if m["status"] == "failed" {
			if m["error"] != "clone still in flight" {
				t.Fatalf("failed member error = %v, want the raw text; body=%s", m["error"], vraw)
			}
		}
	}

	// Retry the failed repo into the SAME batch.
	code, resp, raw = batchPost(t, app, token,
		map[string]any{"repo_ids": []int64{repos[1]}, "kinds": []string{"enum"}, "batch_id": batchID})
	if code != fiber.StatusAccepted {
		t.Fatalf("retry status = %d, want 202; body=%s", code, raw)
	}
	if resp.BatchID != batchID {
		t.Fatalf("retry batch_id = %d, want the original %d", resp.BatchID, batchID)
	}
	idSetEquals(t, "retry accepted", resp.Accepted, []int64{repos[1]})

	_, view, vraw = batchViewRaw(t, app, token, batchID)
	if view["state"] != store.BatchStateRunning {
		t.Fatalf("post-retry state = %v, want running (partial_failed -> running carry-forward); body=%s",
			view["state"], vraw)
	}
	if view["total"] != float64(2) {
		t.Fatalf("post-retry total = %v, want 2 (distinct repos); body=%s", view["total"], vraw)
	}
	byState, _ := view["by_state"].(map[string]any)
	if byState["done"] != float64(1) || byState["queued"] != float64(1) {
		t.Fatalf("post-retry by_state = %v, want done=1 queued=1; body=%s", byState, vraw)
	}

	// Append-retry into a batch id no task carries -> 404 PERCEPTION_BATCH_NOT_FOUND.
	code, _, raw = batchPost(t, app, token,
		map[string]any{"repo_ids": []int64{repos[0]}, "kinds": []string{"enum"}, "batch_id": 99999})
	if code != fiber.StatusNotFound || !jsonCodeEquals(raw, "PERCEPTION_BATCH_NOT_FOUND") {
		t.Fatalf("stale batch retry: status=%d body=%s, want 404 PERCEPTION_BATCH_NOT_FOUND", code, raw)
	}
}

// TestPerceiveBatchCloneInFlightQueuesNormally (Review Focus 5): a repo whose local copy has
// not materialized yet (registration clone still running elsewhere) dispatches and queues
// normally — the batch endpoint does no disk precheck; clone-on-demand belongs to the consumer.
func TestPerceiveBatchCloneInFlightQueuesNormally(t *testing.T) {
	_, st, app, token := designTestApp(t)
	p := &model.Project{Name: "clone-inflight"}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	r := &model.Repo{ProjectID: p.ID, Name: "still-cloning",
		URL: filepath.Join(t.TempDir(), "not-materialized-yet")}
	if err := st.CreateRepo(r, ""); err != nil {
		t.Fatal(err)
	}

	code, resp, raw := batchPost(t, app, token,
		map[string]any{"repo_ids": []int64{r.ID}, "kinds": []string{"enum"}})
	if code != fiber.StatusAccepted {
		t.Fatalf("clone-in-flight dispatch status = %d, want 202 (queues normally); body=%s", code, raw)
	}
	idSetEquals(t, "accepted", resp.Accepted, []int64{r.ID})
	_, view, vraw := batchViewRaw(t, app, token, resp.BatchID)
	members := viewRepos(t, view)
	if len(members) != 1 || members[0]["status"] != "queued" {
		t.Fatalf("clone-in-flight member = %v, want status queued; body=%s", members, vraw)
	}
}

// TestPerceiveBatchValidation: repo_ids XOR all, kinds whitelist/emptiness, negative batch_id,
// negative project_id, all=true over an empty instance, and the auth gate.
func TestPerceiveBatchValidation(t *testing.T) {
	_, st, app, token := designTestApp(t)
	_, repos := batchProject(t, st, "validation", 1)
	id := repos[0]

	for name, payload := range map[string]map[string]any{
		"neither repo_ids nor all":   {"kinds": []string{"enum"}},
		"both repo_ids and all":      {"repo_ids": []int64{id}, "all": true, "kinds": []string{"enum"}},
		"empty repo_ids without all": {"repo_ids": []int64{}, "kinds": []string{"enum"}},
		"empty kinds":                {"repo_ids": []int64{id}, "kinds": []string{}},
		"missing kinds":              {"repo_ids": []int64{id}},
		"unknown kind":               {"repo_ids": []int64{id}, "kinds": []string{"enum", "bogus"}},
		"negative batch_id":          {"repo_ids": []int64{id}, "kinds": []string{"enum"}, "batch_id": -1},
		"negative project_id":        {"all": true, "project_id": -1, "kinds": []string{"enum"}},
	} {
		code, _, raw := batchPost(t, app, token, payload)
		if code != fiber.StatusBadRequest || !jsonCodeEquals(raw, string(errcode.VALIDATION_INVALID_PARAM)) {
			t.Fatalf("%s: status=%d body=%s, want 400 VALIDATION_*", name, code, raw)
		}
	}

	// all=true over an instance with repos but every member denied is covered by the forbidden
	// test; here pin all=true with no repos at all -> 400 PERCEPTION_BATCH_EMPTY (fresh app).
	_, _, app2, token2 := designTestApp(t)
	code, _, raw := batchPost(t, app2, token2, map[string]any{"all": true, "kinds": []string{"enum"}})
	if code != fiber.StatusBadRequest || !jsonCodeEquals(raw, "PERCEPTION_BATCH_EMPTY") {
		t.Fatalf("all over empty instance: status=%d body=%s, want 400 PERCEPTION_BATCH_EMPTY", code, raw)
	}

	// No session -> 401 before any handler logic.
	if code, raw := designReq(t, app, "", fiber.MethodPost, "/api/perceive-batch",
		map[string]any{"repo_ids": []int64{id}, "kinds": []string{"enum"}}); code != fiber.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d, want 401; body=%s", code, raw)
	}
}

// jsonCodeEquals reports whether a response body's {"error","code"} JSON carries the code.
func jsonCodeEquals(raw, code string) bool {
	var body struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal([]byte(raw), &body); err != nil {
		return false
	}
	return body.Code == code
}

// countingLogger counts executed SQL statements through gorm's Trace hook (one call per
// statement) — the measurement device for the precheck query-budget test. Log output is
// swallowed: the counted windows assert statement counts, not logs.
type countingLogger struct{ n int64 }

func (c *countingLogger) LogMode(gormlogger.LogLevel) gormlogger.Interface { return c }
func (c *countingLogger) Info(context.Context, string, ...any)             {}
func (c *countingLogger) Warn(context.Context, string, ...any)             {}
func (c *countingLogger) Error(context.Context, string, ...any)            {}
func (c *countingLogger) Trace(context.Context, time.Time, func() (string, int64), error) {
	atomic.AddInt64(&c.n, 1)
}

// TestPerceiveBatchPrecheckQueryBudget (T12 review): the permission precheck must stay O(1)
// per DISTINCT project, never per repo. The counted window is an overlay-only user (no global
// entity:write) dispatching six repos of one foreign project — everything comes back forbidden,
// so the enqueue/audit writes stay out of the window and only auth + precheck statements count.
// Pre-fix the loop fanned out ~5 statements per repo (per-id GetRepo + per-repo group/matrix/
// overlay lookups ≈ 30+ for six repos); the fix costs one hoisted global check, one WHERE id IN
// projects lookup and one memoized overlay probe.
func TestPerceiveBatchPrecheckQueryBudget(t *testing.T) {
	_, st, app, _ := designTestApp(t)
	_, foreign := batchProject(t, st, "budget", 6)
	u, err := st.CreateUser("budget@test.local", "budget", "pass123", false,
		[]string{"product"}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	token, err := st.CreateSession(u.ID)
	if err != nil {
		t.Fatal(err)
	}

	counter := &countingLogger{}
	db := st.DB()
	prev := db.Logger
	db.Logger = counter
	code, _, raw := batchPost(t, app, token,
		map[string]any{"repo_ids": foreign, "kinds": []string{"enum"}})
	got := atomic.LoadInt64(&counter.n)
	db.Logger = prev

	if code != fiber.StatusBadRequest || !jsonCodeEquals(raw, "PERCEPTION_BATCH_EMPTY") {
		t.Fatalf("all-forbidden dispatch: status=%d body=%s, want 400 PERCEPTION_BATCH_EMPTY", code, raw)
	}
	// Expected shape: 2 auth lookups (session + user) + global Allowed (groups + matrix count)
	// + ProjectsOfRepos (1 WHERE id IN) + one overlay probe for the single project
	// (AllowedWithProject re-runs the global pair, projectRoleOf + overlay count) ≈ 9; the
	// bound keeps one statement of slack — anything per-repo blows far past it.
	t.Logf("precheck statements: %d (6 repos, 1 project)", got)
	if got > 10 {
		t.Fatalf("precheck executed %d statements for 6 repos in 1 project, want <= 10", got)
	}
}

// TestProjectsOfRepos pins the store helper itself: one map covering exactly the requested
// ids; missing repos and the empty input degrade to absent/empty (project 0 semantics).
func TestProjectsOfRepos(t *testing.T) {
	_, st, _, _ := designTestApp(t)
	projA, reposA := batchProject(t, st, "helper-a", 2)
	_, reposB := batchProject(t, st, "helper-b", 1)

	got := st.ProjectsOfRepos([]int64{reposA[0], reposA[1], reposB[0], 999999})
	if len(got) != 3 {
		t.Fatalf("ProjectsOfRepos = %v, want exactly the 3 existing repos", got)
	}
	for _, id := range reposA {
		if got[id] != projA {
			t.Fatalf("project of repo %d = %d, want %d", id, got[id], projA)
		}
	}
	if empty := st.ProjectsOfRepos(nil); len(empty) != 0 {
		t.Fatalf("ProjectsOfRepos(nil) = %v, want empty", empty)
	}
}
