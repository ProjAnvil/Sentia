// confirm_batch_test.go: POST /api/designs/confirm-batch (Task 13, spec D2) — the explicit
// id-list batch confirm: one transaction across kinds, idempotent draft->confirmed transitions,
// per-id project-overlay gating with a forbidden breakdown, the audit pair (one design.confirm
// per id + one design.confirm_batch summary), one graph rebuild, and Review Focus 2 (batch +
// concurrent single confirm on the same id). Reuses the designTestApp/designReq/graphHasDesign
// helpers from designs_test.go and batchProject/jsonCodeEquals from perceive_batch_test.go;
// OpenPlain per the test constraints.
package server

import (
	"encoding/json"
	"fmt"
	"sync"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
	"sentia/internal/model"
	"sentia/internal/store"
)

// confirmBatchResp decodes the {confirmed, skipped, forbidden} body.
type confirmBatchResp struct {
	Confirmed int     `json:"confirmed"`
	Skipped   int     `json:"skipped"`
	Forbidden []int64 `json:"forbidden"`
}

// confirmBatchPost posts a batch and decodes the body (status returned raw for the assert).
func confirmBatchPost(t *testing.T, app *fiber.App, token string, items []map[string]any) (int, confirmBatchResp, string) {
	t.Helper()
	code, raw := designReq(t, app, token, fiber.MethodPost, "/api/designs/confirm-batch",
		map[string]any{"items": items})
	var resp confirmBatchResp
	_ = json.Unmarshal([]byte(raw), &resp)
	return code, resp, raw
}

// cbEnumDraft inserts one enum draft and returns its id.
func cbEnumDraft(t *testing.T, st *store.Store, repoID int64, code string) int64 {
	t.Helper()
	d := &model.EnumDesign{RepoID: repoID, Code: code, Name: code}
	if _, action, err := st.UpsertDesignDraft(store.DesignKindEnum, d); err != nil || action != store.UpsertActionCreated {
		t.Fatalf("enum draft %s: action=%q err=%v", code, action, err)
	}
	return d.ID
}

// cbStatus reads a design row's status through the store.
func cbStatus(t *testing.T, st *store.Store, kind store.DesignKind, id int64) string {
	t.Helper()
	row, err := st.GetDesign(kind, id)
	if err != nil {
		t.Fatalf("get design %d: %v", id, err)
	}
	switch r := row.(type) {
	case *model.EnumDesign:
		return r.Status
	case *model.DatabaseDesign:
		return r.Status
	case *model.RedisKeyDesign:
		return r.Status
	}
	return ""
}

// cbAuditOutcomes collects design.confirm audit details per entity id of one kind.
func cbAuditOutcomes(t *testing.T, st *store.Store, entityType string) map[int64]string {
	t.Helper()
	logs, err := st.ListAudit(store.AuditFilter{EntityType: entityType})
	if err != nil {
		t.Fatal(err)
	}
	out := map[int64]string{}
	for _, l := range logs {
		if l.Action == "design.confirm" {
			out[l.EntityID] = l.Detail
		}
	}
	return out
}

// TestConfirmBatchMixedKinds: one call across enum/database/redis_key confirms the drafts in a
// single transaction ({confirmed, skipped}), leaves already-confirmed and nonexistent ids
// skipped, lands the DEFINES graph edge for every confirmed row, writes one design.confirm audit
// row per id (detail = outcome) plus one design.confirm_batch summary, and a second identical
// call is fully idempotent (confirmed=0 skipped=N).
func TestConfirmBatchMixedKinds(t *testing.T) {
	s, st, app, token := designTestApp(t)
	_, repos := batchProject(t, st, "cb-mixed", 1)
	repoID := repos[0]

	enum1 := cbEnumDraft(t, st, repoID, "OrderStatus")
	enum2 := cbEnumDraft(t, st, repoID, "PayChannel")
	dbDraft := &model.DatabaseDesign{RepoID: repoID, Name: "orders_db"}
	if _, _, err := st.UpsertDesignDraft(store.DesignKindDatabase, dbDraft); err != nil {
		t.Fatal(err)
	}
	rkDraft := &model.RedisKeyDesign{RepoID: repoID, KeyPattern: "order:{id}:status"}
	if _, _, err := st.UpsertDesignDraft(store.DesignKindRedisKey, rkDraft); err != nil {
		t.Fatal(err)
	}
	preConfirmed := &model.EnumDesign{RepoID: repoID, Code: "Done", Name: "Done"}
	if err := st.CreateDesign(store.DesignKindEnum, preConfirmed); err != nil { // manual -> born confirmed
		t.Fatal(err)
	}
	const ghostID int64 = 999999

	items := []map[string]any{
		{"kind": "enum", "ids": []int64{enum1, enum2, preConfirmed.ID, ghostID}},
		{"kind": "database", "ids": []int64{dbDraft.ID}},
		{"kind": "redis_key", "ids": []int64{rkDraft.ID}},
	}
	code, resp, raw := confirmBatchPost(t, app, token, items)
	if code != fiber.StatusOK {
		t.Fatalf("batch status = %d, want 200; body=%s", code, raw)
	}
	if resp.Confirmed != 4 || resp.Skipped != 2 {
		t.Fatalf("counts = %d/%d, want confirmed=4 skipped=2 (pre-confirmed + ghost); body=%s",
			resp.Confirmed, resp.Skipped, raw)
	}
	if len(resp.Forbidden) != 0 {
		t.Fatalf("forbidden = %v, want empty for a global writer; body=%s", resp.Forbidden, raw)
	}

	// Rows: the four drafts transitioned; the already-confirmed row stays put (no double write).
	for _, id := range []int64{enum1, enum2, preConfirmed.ID} {
		if got := cbStatus(t, st, store.DesignKindEnum, id); got != store.DesignStatusConfirmed {
			t.Fatalf("enum %d status = %q, want confirmed", id, got)
		}
	}
	if got := cbStatus(t, st, store.DesignKindDatabase, dbDraft.ID); got != store.DesignStatusConfirmed {
		t.Fatalf("database draft status = %q, want confirmed", got)
	}
	if got := cbStatus(t, st, store.DesignKindRedisKey, rkDraft.ID); got != store.DesignStatusConfirmed {
		t.Fatalf("redis_key draft status = %q, want confirmed", got)
	}

	// Graph: one rebuild covers every confirmed row of the batch (DEFINES edges).
	s.G.Refresh()
	for _, id := range []int64{enum1, enum2} {
		if !graphHasDesign(s, repoID, id, "enum_design") {
			t.Fatalf("enum %d missing its DEFINES edge after batch confirm", id)
		}
	}
	if !graphHasDesign(s, repoID, dbDraft.ID, "database_design") {
		t.Fatal("database design missing its DEFINES edge after batch confirm")
	}
	if !graphHasDesign(s, repoID, rkDraft.ID, "redis_key") {
		t.Fatal("redis_key design missing its DEFINES edge after batch confirm")
	}

	// Audit: one design.confirm per id with the outcome as detail, one summary row.
	enumOutcomes := cbAuditOutcomes(t, st, "enum_design")
	for id, want := range map[int64]string{
		enum1: "confirmed", enum2: "confirmed", preConfirmed.ID: "skipped", ghostID: "skipped",
	} {
		if got := enumOutcomes[id]; got != want {
			t.Fatalf("enum %d audit outcome = %q, want %q (all=%v)", id, got, want, enumOutcomes)
		}
	}
	if got := cbAuditOutcomes(t, st, "database_design")[dbDraft.ID]; got != "confirmed" {
		t.Fatalf("database audit outcome = %q, want confirmed", got)
	}
	if got := cbAuditOutcomes(t, st, "redis_key")[rkDraft.ID]; got != "confirmed" {
		t.Fatalf("redis_key audit outcome = %q, want confirmed", got)
	}
	summaries, err := st.ListAudit(store.AuditFilter{EntityType: "design_batch"})
	if err != nil {
		t.Fatal(err)
	}
	if len(summaries) != 1 || summaries[0].Action != "design.confirm_batch" {
		t.Fatalf("design.confirm_batch summary rows = %d, want exactly 1", len(summaries))
	}
	wantDetail := "confirmed=4 skipped=2 forbidden=0 kinds=[enum database redis_key]"
	if summaries[0].Detail != wantDetail {
		t.Fatalf("summary detail = %q, want %q", summaries[0].Detail, wantDetail)
	}

	// Idempotent second call: nothing left in draft, everything comes back skipped.
	code, resp, raw = confirmBatchPost(t, app, token, items)
	if code != fiber.StatusOK {
		t.Fatalf("second batch status = %d, want 200; body=%s", code, raw)
	}
	if resp.Confirmed != 0 || resp.Skipped != 6 {
		t.Fatalf("second call counts = %d/%d, want confirmed=0 skipped=6; body=%s",
			resp.Confirmed, resp.Skipped, raw)
	}
}

// TestConfirmBatchConcurrentSingleConfirm (Review Focus 2): a batch racing N single confirms on
// the SAME ids stays consistent — the batch counts confirmed+skipped == N exactly (each id
// transitions at most once via the AND status='draft' guard), every row ends confirmed, and the
// graph carries an edge for every id. Goroutines only record results; all asserts run on the
// test goroutine after Wait.
func TestConfirmBatchConcurrentSingleConfirm(t *testing.T) {
	s, st, app, token := designTestApp(t)
	_, repos := batchProject(t, st, "cb-race", 1)
	repoID := repos[0]

	const n = 8
	ids := make([]int64, n)
	for i := range ids {
		ids[i] = cbEnumDraft(t, st, repoID, fmt.Sprintf("Race%d", i))
	}

	var wg sync.WaitGroup
	batchCode, batchRaw := 0, ""
	singleOK := make([]int, n)
	wg.Add(1 + n)
	go func() {
		defer wg.Done()
		code, _, raw := confirmBatchPost(t, app, token,
			[]map[string]any{{"kind": "enum", "ids": ids}})
		batchCode, batchRaw = code, raw
	}()
	for i, id := range ids {
		go func(i int, id int64) {
			defer wg.Done()
			code, _ := designReq(t, app, token, fiber.MethodPost,
				fmt.Sprintf("/api/enum-designs/%d/confirm", id), nil)
			singleOK[i] = code
		}(i, id)
	}
	wg.Wait()

	if batchCode != fiber.StatusOK {
		t.Fatalf("concurrent batch status = %d, want 200; body=%s", batchCode, batchRaw)
	}
	var resp confirmBatchResp
	if err := json.Unmarshal([]byte(batchRaw), &resp); err != nil {
		t.Fatalf("decode batch body %q: %v", batchRaw, err)
	}
	if resp.Confirmed+resp.Skipped != n {
		t.Fatalf("batch counts = %d+%d, want sum %d (each id counted exactly once); body=%s",
			resp.Confirmed, resp.Skipped, n, batchRaw)
	}
	if resp.Confirmed > n || resp.Skipped > n {
		t.Fatalf("batch counts = %d/%d overflow n=%d; body=%s", resp.Confirmed, resp.Skipped, n, batchRaw)
	}
	for i, code := range singleOK {
		// Single confirms stay idempotent successes whichever side won the race.
		if code != fiber.StatusOK {
			t.Errorf("single confirm #%d status = %d, want 200 (idempotent)", i, code)
		}
	}
	for _, id := range ids {
		if got := cbStatus(t, st, store.DesignKindEnum, id); got != store.DesignStatusConfirmed {
			t.Fatalf("enum %d status = %q after the race, want confirmed", id, got)
		}
	}
	s.G.Refresh()
	for _, id := range ids {
		if !graphHasDesign(s, repoID, id, "enum_design") {
			t.Fatalf("enum %d missing its DEFINES edge after the race", id)
		}
	}
}

// TestConfirmBatchCrossProjectForbidden: a project-overlay writer (owner of project A, no global
// entity:write) batch-confirms a mixed batch — the own-project id confirms, the foreign id is
// excluded into the forbidden breakdown (skipped, never 403, row untouched, no edge), and a
// batch where EVERY id is foreign is 400 DESIGN_CONFIRM_BATCH_EMPTY (the T12 family's
// all-denied-is-empty rule).
func TestConfirmBatchCrossProjectForbidden(t *testing.T) {
	s, st, app, _ := designTestApp(t)
	projA, reposA := batchProject(t, st, "cb-fb-a", 1)
	_, reposB := batchProject(t, st, "cb-fb-b", 1)

	if err := st.DB().Create(&model.ProjectRoleMatrix{
		ProjectRole: "owner", Action: "entity:write", Allowed: true,
	}).Error; err != nil {
		t.Fatal(err)
	}
	u, err := st.CreateUser("cb-owner@test.local", "cb-owner", "pass123", false,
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

	idA := cbEnumDraft(t, st, reposA[0], "OwnEnum")
	idB := cbEnumDraft(t, st, reposB[0], "ForeignEnum")

	code, resp, raw := confirmBatchPost(t, app, token,
		[]map[string]any{{"kind": "enum", "ids": []int64{idA, idB}}})
	if code != fiber.StatusOK {
		t.Fatalf("mixed batch status = %d, want 200 (partial acceptance); body=%s", code, raw)
	}
	if resp.Confirmed != 1 || resp.Skipped != 1 {
		t.Fatalf("counts = %d/%d, want confirmed=1 skipped=1; body=%s", resp.Confirmed, resp.Skipped, raw)
	}
	if len(resp.Forbidden) != 1 || resp.Forbidden[0] != idB {
		t.Fatalf("forbidden = %v, want [%d]; body=%s", resp.Forbidden, idB, raw)
	}
	if got := cbStatus(t, st, store.DesignKindEnum, idA); got != store.DesignStatusConfirmed {
		t.Fatalf("own-project enum status = %q, want confirmed", got)
	}
	if got := cbStatus(t, st, store.DesignKindEnum, idB); got != "draft" {
		t.Fatalf("foreign enum status = %q, want untouched draft", got)
	}
	s.G.Refresh()
	if !graphHasDesign(s, reposA[0], idA, "enum_design") {
		t.Fatal("own-project enum missing its DEFINES edge")
	}
	if graphHasDesign(s, reposB[0], idB, "enum_design") {
		t.Fatal("foreign enum must not enter the graph")
	}
	// No design.confirm audit may exist for the denied id.
	if _, present := cbAuditOutcomes(t, st, "enum_design")[idB]; present {
		t.Fatal("denied id must not carry a design.confirm audit row")
	}

	// All-forbidden batch -> nothing eligible -> 400 DESIGN_CONFIRM_BATCH_EMPTY (not 403).
	code, _, raw = confirmBatchPost(t, app, token,
		[]map[string]any{{"kind": "enum", "ids": []int64{idB}}})
	if code != fiber.StatusBadRequest || !jsonCodeEquals(raw, string(errcode.DESIGN_CONFIRM_BATCH_EMPTY)) {
		t.Fatalf("all-forbidden batch: status=%d body=%s, want 400 DESIGN_CONFIRM_BATCH_EMPTY", code, raw)
	}
}

// TestConfirmBatchValidation: empty shapes (no items, empty items, all-empty id lists, item
// without ids) -> 400 DESIGN_CONFIRM_BATCH_EMPTY; unknown kind and non-positive ids -> 400
// VALIDATION_INVALID_PARAM; an unparseable body -> 400 VALIDATION_INVALID_BODY; no session ->
// 401; a user with no entity:write anywhere (global denied, no overlay) -> every id forbidden
// -> 400 DESIGN_CONFIRM_BATCH_EMPTY.
func TestConfirmBatchValidation(t *testing.T) {
	_, st, app, token := designTestApp(t)
	repoID := designRepo(t, st)
	id := cbEnumDraft(t, st, repoID, "ValEnum")

	for name, payload := range map[string]map[string]any{
		"no items field":     {},
		"empty items":        {"items": []map[string]any{}},
		"all-empty id lists": {"items": []map[string]any{{"kind": "enum", "ids": []int64{}}}},
		"item without ids":   {"items": []map[string]any{{"kind": "enum"}}},
	} {
		code, raw := designReq(t, app, token, fiber.MethodPost, "/api/designs/confirm-batch", payload)
		if code != fiber.StatusBadRequest || !jsonCodeEquals(raw, string(errcode.DESIGN_CONFIRM_BATCH_EMPTY)) {
			t.Fatalf("%s: status=%d body=%s, want 400 DESIGN_CONFIRM_BATCH_EMPTY", name, code, raw)
		}
	}
	for name, payload := range map[string]map[string]any{
		"unknown kind": {"items": []map[string]any{{"kind": "bogus", "ids": []int64{1}}}},
		"negative id":  {"items": []map[string]any{{"kind": "enum", "ids": []int64{-1}}}},
		"zero id":      {"items": []map[string]any{{"kind": "enum", "ids": []int64{0}}}},
	} {
		code, raw := designReq(t, app, token, fiber.MethodPost, "/api/designs/confirm-batch", payload)
		if code != fiber.StatusBadRequest || !jsonCodeEquals(raw, string(errcode.VALIDATION_INVALID_PARAM)) {
			t.Fatalf("%s: status=%d body=%s, want 400 VALIDATION_INVALID_PARAM", name, code, raw)
		}
	}
	// A JSON string body cannot unmarshal into the request struct -> VALIDATION_INVALID_BODY.
	code, raw := designReq(t, app, token, fiber.MethodPost, "/api/designs/confirm-batch", "not-an-object")
	if code != fiber.StatusBadRequest || !jsonCodeEquals(raw, string(errcode.VALIDATION_INVALID_BODY)) {
		t.Fatalf("malformed body: status=%d body=%s, want 400 VALIDATION_INVALID_BODY", code, raw)
	}
	// Unauthenticated -> 401 before any handler logic.
	if code, raw := designReq(t, app, "", fiber.MethodPost, "/api/designs/confirm-batch",
		map[string]any{"items": []map[string]any{{"kind": "enum", "ids": []int64{id}}}}); code != fiber.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d, want 401; body=%s", code, raw)
	}

	// No entitlement at all (product group: matrix denies entity:write, no project overlay):
	// every id is forbidden, so the batch is empty (T12 family behavior, not 403).
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	viewer, err := st.CreateUser("cb-viewer@test.local", "cb-viewer", "pass123", false,
		[]string{"product"}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	vt, err := st.CreateSession(viewer.ID)
	if err != nil {
		t.Fatal(err)
	}
	code, _, raw = confirmBatchPost(t, app, vt, []map[string]any{{"kind": "enum", "ids": []int64{id}}})
	if code != fiber.StatusBadRequest || !jsonCodeEquals(raw, string(errcode.DESIGN_CONFIRM_BATCH_EMPTY)) {
		t.Fatalf("no-entitlement batch: status=%d body=%s, want 400 DESIGN_CONFIRM_BATCH_EMPTY", code, raw)
	}
}
