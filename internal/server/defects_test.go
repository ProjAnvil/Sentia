// defects_test.go: sidebar IA spec §11 backend contract — CRUD happy path through the full
// HTTP stack (designTestApp -> app.Test with Bearer sessions), the state machine (legal
// lifecycle, illegal edge 409 DEFECT_STATE_INVALID, admin-gated wont_fix reopen), 404
// DEFECT_NOT_FOUND exits, list filters, defect:write gating for roles outside the
// testing/development/admin set, and create/update validation exits.
package server

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
	"sentia/internal/model"
	"sentia/internal/store"
)

// defectFixture creates a project + feature as the defect anchor and returns the feature.
func defectFixture(t *testing.T, st *store.Store) *model.Feature {
	t.Helper()
	p := &model.Project{Name: "defect-proj"}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	f := &model.Feature{ProjectID: p.ID, Title: "checkout rewrite", Description: "d"}
	if err := st.CreateFeature(f); err != nil {
		t.Fatal(err)
	}
	return f
}

// defectCreate files a defect through the API and returns its id.
func defectCreate(t *testing.T, app *fiber.App, token string, f *model.Feature, title, severity string) int64 {
	t.Helper()
	code, raw := designReq(t, app, token, "POST", "/api/defects", map[string]any{
		"title": title, "severity": severity, "feature_id": f.ID,
		"description": "d", "preconditions": "pre", "steps": "s1\ns2", "expected": "e",
	})
	if code != fiber.StatusOK {
		t.Fatalf("POST /api/defects = %d %s", code, raw)
	}
	d := map[string]any{}
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		t.Fatal(err)
	}
	return int64(d["id"].(float64))
}

// defectTransition posts a transition and returns (status, raw body).
func defectTransition(t *testing.T, app *fiber.App, token string, id int64, to string) (int, string) {
	t.Helper()
	return designReq(t, app, token, "POST", fmt.Sprintf("/api/defects/%d/transition", id), map[string]any{"to": to})
}

// defectErrBody parses a non-200 response into the unified {"error","code"} body.
func defectErrBody(t *testing.T, raw string) errcodeBody {
	t.Helper()
	var eb errcodeBody
	if err := json.Unmarshal([]byte(raw), &eb); err != nil {
		t.Fatalf("decode error body: %v (%s)", err, raw)
	}
	return eb
}

func TestDefectCRUDHappyPath(t *testing.T) {
	_, st, app, token := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	f := defectFixture(t, st)

	// Create: status/source are server-set (open/manual); title/severity echo back.
	code, raw := designReq(t, app, token, "POST", "/api/defects", map[string]any{
		"title": "payment timeout under load", "severity": "blocker",
		"feature_id": f.ID, "description": "gateway 504s at 500 rps",
		"preconditions": "staging cluster", "steps": "1. ramp to 500 rps", "expected": "p99 < 300ms",
	})
	if code != fiber.StatusOK {
		t.Fatalf("POST /api/defects = %d %s", code, raw)
	}
	d := map[string]any{}
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		t.Fatal(err)
	}
	if d["status"] != "open" || d["source"] != "manual" || d["severity"] != "blocker" || d["created_by"] != "designs" {
		t.Fatalf("created defect defaults wrong: %v", d)
	}
	id := int64(d["id"].(float64))

	// List carries the feature projection (repo_name empty: no repo anchored).
	code, raw = designReq(t, app, token, "GET", "/api/defects", nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET /api/defects = %d %s", code, raw)
	}
	items := []map[string]any{}
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0]["feature_title"] != "checkout rewrite" || items[0]["repo_name"] != "" {
		t.Fatalf("list projections wrong: %v", items)
	}

	// Filters: matching status/severity hit; non-matching or foreign feature_id empty the list.
	for q, want := range map[string]int{
		"?status=open": 1, "?status=fixed": 0,
		"?severity=blocker": 1, "?severity=minor": 0,
		fmt.Sprintf("?feature_id=%d", f.ID): 1, "?feature_id=999": 0,
		"?status=open&severity=blocker": 1, "?status=fixed&severity=blocker": 0,
	} {
		code, raw = designReq(t, app, token, "GET", "/api/defects"+q, nil)
		if code != fiber.StatusOK {
			t.Fatalf("GET /api/defects%s = %d %s", q, code, raw)
		}
		items = []map[string]any{}
		if err := json.Unmarshal([]byte(raw), &items); err != nil {
			t.Fatal(err)
		}
		if len(items) != want {
			t.Errorf("filter %s = %d rows, want %d", q, len(items), want)
		}
	}

	// Get by id: full field round-trip.
	code, raw = designReq(t, app, token, "GET", fmt.Sprintf("/api/defects/%d", id), nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET /api/defects/%d = %d %s", id, code, raw)
	}
	d = map[string]any{}
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		t.Fatal(err)
	}
	if d["title"] != "payment timeout under load" || d["steps"] != "1. ramp to 500 rps" {
		t.Fatalf("get round-trip wrong: %v", d)
	}

	// Update replaces the editable fields.
	code, raw = designReq(t, app, token, "PUT", fmt.Sprintf("/api/defects/%d", id), map[string]any{
		"title": "payment timeout under load (retry)", "severity": "major", "feature_id": f.ID,
		"description": "d2", "preconditions": "pre", "steps": "s", "expected": "e",
	})
	if code != fiber.StatusOK {
		t.Fatalf("PUT /api/defects/%d = %d %s", id, code, raw)
	}
	code, raw = designReq(t, app, token, "GET", fmt.Sprintf("/api/defects/%d", id), nil)
	d = map[string]any{}
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		t.Fatal(err)
	}
	if d["severity"] != "major" || d["title"] != "payment timeout under load (retry)" || d["status"] != "open" {
		t.Fatalf("update did not land (status must stay open): %v", d)
	}

	// Full legal lifecycle: open -> in_progress -> fixed -> verified, each step appends an event.
	for _, to := range []string{"in_progress", "fixed", "verified"} {
		if code, raw = defectTransition(t, app, token, id, to); code != fiber.StatusOK {
			t.Fatalf("transition -> %s = %d %s", to, code, raw)
		}
	}
	code, raw = designReq(t, app, token, "GET", fmt.Sprintf("/api/defects/%d/events", id), nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET events = %d %s", code, raw)
	}
	events := []map[string]any{}
	if err := json.Unmarshal([]byte(raw), &events); err != nil {
		t.Fatal(err)
	}
	wantPairs := [][2]string{
		{"open", "in_progress"}, {"in_progress", "fixed"}, {"fixed", "verified"},
	}
	if len(events) != len(wantPairs) {
		t.Fatalf("events = %d rows, want %d: %v", len(events), len(wantPairs), events)
	}
	for i, pair := range wantPairs {
		if events[i]["from_status"] != pair[0] || events[i]["to_status"] != pair[1] || events[i]["actor"] != "designs" {
			t.Errorf("event[%d] = %v, want %v by designs", i, events[i], pair)
		}
	}
}

func TestDefectTransitionGuards(t *testing.T) {
	_, st, app, admin := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	// designTestApp builds the Server struct directly (server.New is too heavy for unit
	// tests), so the sentinel bindings New performs are absent here: bind the defect guard
	// explicitly (idempotent, mirrors the New registration).
	errcode.RegisterSentinel(store.ErrDefectStateInvalid, errcode.DEFECT_STATE_INVALID)
	f := defectFixture(t, st)
	tester := materialsUser(t, st, "tester-defect@test.local", "testing")
	// HTTP project-scoped writes require membership (conformance spec D1).
	if u, err := st.UserBySession(tester); err == nil {
		if err := st.SetProjectMember(f.ProjectID, u.ID, "member"); err != nil {
			t.Fatal(err)
		}
	}

	// Illegal edge (skip-ahead): open -> verified = 409 DEFECT_STATE_INVALID, message carries from/to.
	id := defectCreate(t, app, tester, f, "cart total drift", "major")
	code, raw := defectTransition(t, app, tester, id, "verified")
	if code != fiber.StatusConflict {
		t.Fatalf("open -> verified = %d %s, want 409", code, raw)
	}
	eb := defectErrBody(t, raw)
	if eb.Code != "DEFECT_STATE_INVALID" {
		t.Errorf("code = %s, want DEFECT_STATE_INVALID", eb.Code)
	}
	if !strings.Contains(eb.Message, "open") || !strings.Contains(eb.Message, "verified") {
		t.Errorf("message %q lacks from/to context", eb.Message)
	}
	// Unknown target status is also a machine rejection, not a validation error.
	if code, raw = defectTransition(t, app, tester, id, "bogus"); code != fiber.StatusConflict || defectErrBody(t, raw).Code != "DEFECT_STATE_INVALID" {
		t.Errorf("open -> bogus = %d %s, want 409 DEFECT_STATE_INVALID", code, raw)
	}

	// fixed -> open send-back is a plain legal edge: non-admin testers may use it (no admin gate).
	for _, to := range []string{"in_progress", "fixed"} {
		if code, raw = defectTransition(t, app, tester, id, to); code != fiber.StatusOK {
			t.Fatalf("transition -> %s = %d %s", to, code, raw)
		}
	}
	if code, raw = defectTransition(t, app, tester, id, "open"); code != fiber.StatusOK {
		t.Fatalf("fixed -> open (tester) = %d %s, want 200 (send-back is not admin-gated)", code, raw)
	}

	// Same-state transition is an idempotent no-op: 200, no event appended.
	if code, raw = defectTransition(t, app, tester, id, "open"); code != fiber.StatusOK {
		t.Fatalf("open -> open = %d %s, want 200 no-op", code, raw)
	}
	_, raw = designReq(t, app, admin, "GET", fmt.Sprintf("/api/defects/%d/events", id), nil)
	events := []map[string]any{}
	if err := json.Unmarshal([]byte(raw), &events); err != nil {
		t.Fatal(err)
	}
	if len(events) != 3 { // in_progress, fixed, open (send-back) — the no-op added nothing
		t.Fatalf("events = %d rows after no-op, want 3: %v", len(events), events)
	}

	// any -> wont_fix is legal for a tester; the wont_fix -> open reopen is admin-only.
	if code, raw = defectTransition(t, app, tester, id, "wont_fix"); code != fiber.StatusOK {
		t.Fatalf("open -> wont_fix (tester) = %d %s", code, raw)
	}
	if code, raw = defectTransition(t, app, tester, id, "open"); code != fiber.StatusForbidden {
		t.Fatalf("wont_fix -> open (tester) = %d %s, want 403", code, raw)
	}
	if eb := defectErrBody(t, raw); eb.Code != "PERM_DENIED" {
		t.Errorf("reopen denial code = %s, want PERM_DENIED", eb.Code)
	}
	if code, raw = defectTransition(t, app, admin, id, "open"); code != fiber.StatusOK {
		t.Fatalf("wont_fix -> open (admin) = %d %s, want 200", code, raw)
	}
	_, raw = designReq(t, app, admin, "GET", fmt.Sprintf("/api/defects/%d/events", id), nil)
	events = []map[string]any{}
	if err := json.Unmarshal([]byte(raw), &events); err != nil {
		t.Fatal(err)
	}
	last := events[len(events)-1]
	if last["from_status"] != "wont_fix" || last["to_status"] != "open" || last["actor"] != "designs" {
		t.Fatalf("admin reopen should be the last event: %v", last)
	}
}

func TestDefectNotFound(t *testing.T) {
	_, _, app, token := designTestApp(t)
	if err := designReq404(t, app, token, "GET", "/api/defects/999"); err != nil {
		t.Fatal(err)
	}
	if err := designReq404(t, app, token, "PUT", "/api/defects/999"); err != nil {
		t.Fatal(err)
	}
	if err := designReq404(t, app, token, "POST", "/api/defects/999/transition"); err != nil {
		t.Fatal(err)
	}
	if err := designReq404(t, app, token, "GET", "/api/defects/999/events"); err != nil {
		t.Fatal(err)
	}
}

// designReq404 asserts one defect-surface call on an unknown id exits 404 DEFECT_NOT_FOUND.
func designReq404(t *testing.T, app *fiber.App, token, method, path string) error {
	t.Helper()
	body := map[string]any{"to": "fixed", "title": "x", "severity": "major"}
	code, raw := designReq(t, app, token, method, path, body)
	if code != fiber.StatusNotFound {
		return fmt.Errorf("%s %s = %d %s, want 404", method, path, code, raw)
	}
	if eb := defectErrBody(t, raw); eb.Code != "DEFECT_NOT_FOUND" {
		return fmt.Errorf("%s %s code = %s, want DEFECT_NOT_FOUND", method, path, eb.Code)
	}
	return nil
}

func TestDefectWriteGate(t *testing.T) {
	_, st, app, admin := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	f := defectFixture(t, st)
	// operations has no defect:write matrix row (absent = denied); product neither.
	ops := materialsUser(t, st, "ops-defect@test.local", "operations")
	prod := materialsUser(t, st, "prod-defect@test.local", "product")

	for _, tc := range []struct{ method, path string }{
		{"POST", "/api/defects"},
		{"PUT", "/api/defects/1"},
		{"POST", "/api/defects/1/transition"},
	} {
		for _, tok := range []string{ops, prod} {
			code, raw := designReq(t, app, tok, tc.method, tc.path, map[string]any{
				"title": "x", "severity": "major", "feature_id": f.ID, "to": "fixed",
			})
			if code != fiber.StatusForbidden {
				t.Errorf("%s %s (no defect:write) = %d %s, want 403", tc.method, tc.path, code, raw)
			} else if eb := defectErrBody(t, raw); eb.Code != "PERM_DENIED" {
				t.Errorf("%s %s code = %s, want PERM_DENIED", tc.method, tc.path, eb.Code)
			}
		}
	}

	// Reads stay open to feature:read roles: the list and a real defect's events answer 200.
	readable := defectCreate(t, app, admin, f, "readable defect", "minor")
	for _, p := range []string{"/api/defects", fmt.Sprintf("/api/defects/%d/events", readable)} {
		if code, raw := designReq(t, app, ops, "GET", p, nil); code != fiber.StatusOK {
			t.Errorf("GET %s (feature:read) = %d %s, want 200", p, code, raw)
		}
	}

	// development carries defect:write per seed: creation passes end to end.
	dev := materialsUser(t, st, "dev-defect@test.local", "development")
	if code, raw := designReq(t, app, dev, "POST", "/api/defects", map[string]any{
		"title": "dev-filed defect", "severity": "minor", "feature_id": f.ID,
	}); code != fiber.StatusOK {
		t.Errorf("development POST /api/defects = %d %s, want 200 (seed grants defect:write)", code, raw)
	}
}

func TestDefectValidation(t *testing.T) {
	_, st, app, token := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	f := defectFixture(t, st)

	// Missing title -> 400 VALIDATION_MISSING_PARAM.
	code, raw := designReq(t, app, token, "POST", "/api/defects", map[string]any{
		"severity": "major", "feature_id": f.ID,
	})
	if code != fiber.StatusBadRequest || defectErrBody(t, raw).Code != "VALIDATION_MISSING_PARAM" {
		t.Errorf("missing title = %d %s, want 400 VALIDATION_MISSING_PARAM", code, raw)
	}
	// Unknown severity -> 400 VALIDATION_INVALID_PARAM (create and update).
	code, raw = designReq(t, app, token, "POST", "/api/defects", map[string]any{
		"title": "x", "severity": "critical", "feature_id": f.ID,
	})
	if code != fiber.StatusBadRequest || defectErrBody(t, raw).Code != "VALIDATION_INVALID_PARAM" {
		t.Errorf("bad severity = %d %s, want 400 VALIDATION_INVALID_PARAM", code, raw)
	}
	// feature_id must reference a real feature (§14.5): zero (absent) or negative -> 400
	// VALIDATION_INVALID_PARAM on both create and the full-replace update.
	for _, fid := range []any{0, -1} {
		code, raw = designReq(t, app, token, "POST", "/api/defects", map[string]any{
			"title": "x", "severity": "major", "feature_id": fid,
		})
		if code != fiber.StatusBadRequest || defectErrBody(t, raw).Code != "VALIDATION_INVALID_PARAM" {
			t.Errorf("POST feature_id=%v = %d %s, want 400 VALIDATION_INVALID_PARAM", fid, code, raw)
		}
	}
	code, raw = designReq(t, app, token, "POST", "/api/defects", map[string]any{
		"title": "x", "severity": "major", // feature_id entirely absent
	})
	if code != fiber.StatusBadRequest || defectErrBody(t, raw).Code != "VALIDATION_INVALID_PARAM" {
		t.Errorf("POST without feature_id = %d %s, want 400 VALIDATION_INVALID_PARAM", code, raw)
	}
	// Valid create with a real feature_id is unchanged (happy path also covers this shape).
	id := defectCreate(t, app, token, f, "valid", "minor")
	code, raw = designReq(t, app, token, "PUT", fmt.Sprintf("/api/defects/%d", id), map[string]any{
		"title": "x", "severity": "critical", "feature_id": f.ID,
	})
	if code != fiber.StatusBadRequest || defectErrBody(t, raw).Code != "VALIDATION_INVALID_PARAM" {
		t.Errorf("PUT bad severity = %d %s, want 400 VALIDATION_INVALID_PARAM", code, raw)
	}
	code, raw = designReq(t, app, token, "PUT", fmt.Sprintf("/api/defects/%d", id), map[string]any{
		"title": "x", "severity": "major", "feature_id": 0,
	})
	if code != fiber.StatusBadRequest || defectErrBody(t, raw).Code != "VALIDATION_INVALID_PARAM" {
		t.Errorf("PUT feature_id=0 = %d %s, want 400 VALIDATION_INVALID_PARAM (update must not orphan the defect)", code, raw)
	}
}
