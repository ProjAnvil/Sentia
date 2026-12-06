// envelope_test.go: the uniform response-envelope contract (user ruling
// 2026-11-17, supersedes ADR 0006 §1's no-envelope verdict). EVERY /api
// response — success, coded error, router error — must parse as the single
// Java-style struct {"code","message","data","request_id"}; HTTP status codes
// are preserved (the envelope adds uniformity, not flattening) and the five
// frozen success shapes of ADR 0006 §1 ride unchanged inside data. Route
// walking across endpoint families: bare resource, bare array, pagination
// envelope, write confirmation, 202 async + poll, coded 401, unknown-route
// 404, wrong-method 405. Scope: /api only — the Knot engine's /api/knot
// surface, /mcp, the SPA dist and non-API paths keep their own shapes.
package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
	"sentia/internal/model"
	"sentia/internal/store"
)

// wireEnvelope mirrors the frozen on-the-wire envelope, field for field.
type wireEnvelope struct {
	Code      string          `json:"code"`
	Message   string          `json:"message"`
	Data      json.RawMessage `json:"data"`
	RequestID string          `json:"request_id"`
}

// envelopeFixture seeds the store one level below the routes: a project with
// three repos (repos bare/paginated + design families on repoID; a perception
// batch on repoPoll so the poll has state; a free repo for the live 202
// dispatch — dispatching twice on one repo skips the second as running). Also
// seeds one enum design draft. Returns (repoID, batchID, repo202).
func envelopeFixture(t *testing.T, st *store.Store, app *fiber.App, token string) (repoID, batchID, repo202 int64) {
	t.Helper()
	repoID = designRepo(t, st)
	mkRepo := func(name string) int64 {
		r := &model.Repo{ProjectID: 1, Name: name, URL: t.TempDir()}
		if err := st.CreateRepo(r, ""); err != nil {
			t.Fatal(err)
		}
		return r.ID
	}
	repoPoll := mkRepo("envelope-poll")
	repo202 = mkRepo("envelope-202")
	draft := &model.EnumDesign{RepoID: repoID, Code: "EnvStatus", Name: "envelope status", ValuesJSON: `["OK","BAD"]`}
	if _, action, err := st.UpsertDesignDraft(store.DesignKindEnum, draft); err != nil || action != store.UpsertActionCreated {
		t.Fatalf("enum draft: action=%q err=%v", action, err)
	}
	_, raw := designReq(t, app, token, fiber.MethodPost, "/api/perceive-batch",
		map[string]any{"repo_ids": []int64{repoPoll}, "kinds": []string{"enum"}})
	var dispatch struct {
		BatchID int64 `json:"batch_id"`
	}
	if err := json.Unmarshal([]byte(raw), &dispatch); err != nil || dispatch.BatchID <= 0 {
		t.Fatalf("perceive-batch dispatch: id=%d err=%v raw=%s", dispatch.BatchID, err, raw)
	}
	return repoID, dispatch.BatchID, repo202
}

// doEnvelope fires one request at the full s.Handler() stack and returns the
// status, the X-Request-Id header, the raw body and the STRICTLY decoded
// envelope. Decoding is fatal on failure: a /api body that is not the envelope
// struct is the contract violation this test exists to catch.
func doEnvelope(t *testing.T, app *fiber.App, method, path, token, payload string) (int, string, string, wireEnvelope) {
	t.Helper()
	var rd io.Reader
	if payload != "" {
		rd = strings.NewReader(payload)
	}
	req := httptest.NewRequest(method, path, rd)
	if payload != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := app.Test(req, 15000)
	if err != nil {
		t.Fatalf("app.Test(%s %s): %v", method, path, err)
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	var env wireEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("%s %s: body is not the {code,message,data,request_id} envelope: %v; body=%s",
			method, path, err, raw)
	}
	return resp.StatusCode, resp.Header.Get(errcode.RequestIDHeader), string(raw), env
}

// TestUniformEnvelopeContract walks ≥10 endpoints across the /api families and
// asserts the four envelope invariants on every response:
//  1. the body decodes as {code,message,data,request_id};
//  2. 2xx responses carry code=="OK" and message=="ok" with the original
//     payload inside data (arrays, pagination envelopes, everything);
//  3. error responses carry their SCREAMING_SNAKE registry code in code, the
//     English text in message and JSON null in data;
//  4. request_id is the 8-hex id of the X-Request-Id header (both directions).
//
// HTTP statuses are preserved per family (401/404/405/202 included).
func TestUniformEnvelopeContract(t *testing.T) {
	_, st, app, token := designTestApp(t)
	repoID, batchID, repo202 := envelopeFixture(t, st, app, token)
	login := `{"email":"designs@test.local","password":"pass123"}`

	success := []struct {
		name     string
		method   string
		path     string
		payload  string
		token    string
		wantCode int
		check    func(t *testing.T, data json.RawMessage)
	}{
		{
			name: "login success is a bare resource inside data", method: fiber.MethodPost,
			path: "/api/auth/login", payload: login, wantCode: fiber.StatusOK,
			check: dataHasKey(t, "token", nil),
		},
		{
			name: "menus list is a bare array inside data", method: fiber.MethodGet,
			path: "/api/menus", token: token, wantCode: fiber.StatusOK,
			check: dataIsArray,
		},
		{
			name: "repos legacy list is a bare array inside data", method: fiber.MethodGet,
			path: "/api/repos", token: token, wantCode: fiber.StatusOK,
			check: dataIsArray,
		},
		{
			name: "repos paginated keeps the pagination envelope inside data", method: fiber.MethodGet,
			path: "/api/repos?page=1&size=5", token: token, wantCode: fiber.StatusOK,
			check: dataHasKey(t, "items", dataHasKey(t, "total", nil)),
		},
		{
			name: "design enum list rides inside data", method: fiber.MethodGet,
			path: fmt.Sprintf("/api/design/enum?repo_id=%d", repoID), token: token, wantCode: fiber.StatusOK,
			check: dataContains("EnvStatus"),
		},
		{
			name: "design cache create returns the resource inside data", method: fiber.MethodPost,
			path: "/api/design/cache", token: token, payload: fmt.Sprintf(`{"repo_id":%d,"pattern":"sentia:cache:*","keys":"a,b"}`, repoID),
			wantCode: fiber.StatusOK,
			check:    dataHasKey(t, "id", nil),
		},
		{
			name: "audit list is an array inside data", method: fiber.MethodGet,
			path: "/api/audit", token: token, wantCode: fiber.StatusOK,
			check: dataIsArray,
		},
		{
			name: "settings list is an array inside data", method: fiber.MethodGet,
			path: "/api/settings", token: token, wantCode: fiber.StatusOK,
			check: dataIsArray,
		},
		{
			name: "202 async dispatch carries the handle body inside data", method: fiber.MethodPost,
			path: "/api/perceive-batch", token: token, payload: fmt.Sprintf(`{"repo_ids":[%d],"kinds":["enum"]}`, repo202),
			wantCode: fiber.StatusAccepted,
			check:    dataHasKey(t, "batch_id", nil),
		},
		{
			name: "perception batch poll carries the state inside data", method: fiber.MethodGet,
			path: fmt.Sprintf("/api/perception/batch/%d", batchID), token: token, wantCode: fiber.StatusOK,
			check: dataHasKey(t, "state", nil),
		},
		{
			name: "confirm-batch write confirmation rides inside data", method: fiber.MethodPost,
			path: "/api/designs/confirm-batch", token: token,
			payload:  fmt.Sprintf(`{"items":[{"kind":"enum","ids":[%d]}]}`, cbEnumDraft(t, st, repoID, "EnvConfirm")),
			wantCode: fiber.StatusOK,
			check:    dataHasKey(t, "confirmed", nil),
		},
	}
	for _, tc := range success {
		t.Run("success/"+tc.name, func(t *testing.T) {
			status, header, raw, env := doEnvelope(t, app, tc.method, tc.path, tc.token, tc.payload)
			if status != tc.wantCode {
				t.Fatalf("status = %d, want %d (body %s)", status, tc.wantCode, raw)
			}
			if env.Code != "OK" {
				t.Fatalf("code = %q, want \"OK\"; body=%s", env.Code, raw)
			}
			if env.Message != "ok" {
				t.Fatalf("message = %q, want \"ok\"; body=%s", env.Message, raw)
			}
			if env.RequestID == "" || env.RequestID != header || !requestIDRe.MatchString(env.RequestID) {
				t.Fatalf("request_id = %q, want the 8-hex X-Request-Id value %q", env.RequestID, header)
			}
			if len(env.Data) == 0 || string(env.Data) == "null" {
				t.Fatalf("data must carry the payload, got %s", raw)
			}
			if tc.check != nil {
				tc.check(t, env.Data)
			}
		})
	}

	errors := []struct {
		name     string
		method   string
		path     string
		payload  string
		token    string
		wantCode int
		wantEnvd string
	}{
		{
			name: "unauthenticated 401 keeps status and registry code", method: fiber.MethodPost,
			path: "/api/repos/1/perceive", payload: `{"kinds":["enum"]}`, wantCode: fiber.StatusUnauthorized,
			wantEnvd: string(errcode.AUTH_UNAUTHENTICATED),
		},
		{
			name: "unknown /api route 404 via the SPA catch-all", method: fiber.MethodGet,
			path: "/api/no-such-envelope-route", token: token, wantCode: fiber.StatusNotFound,
			wantEnvd: string(errcode.NOT_FOUND),
		},
		{
			name: "wrong method 405 from the router scan", method: fiber.MethodPost,
			path: "/api/menus", token: token, wantCode: fiber.StatusMethodNotAllowed,
			wantEnvd: string(errcode.METHOD_NOT_ALLOWED),
		},
		{
			name: "coded domain 404 keeps the SNAKE code", method: fiber.MethodGet,
			path: "/api/perception/batch/999999", token: token, wantCode: fiber.StatusNotFound,
			wantEnvd: string(errcode.PERCEPTION_BATCH_NOT_FOUND),
		},
	}
	for _, tc := range errors {
		t.Run("error/"+tc.name, func(t *testing.T) {
			status, header, raw, env := doEnvelope(t, app, tc.method, tc.path, tc.token, tc.payload)
			if status != tc.wantCode {
				t.Fatalf("status = %d, want %d (HTTP statuses are preserved, not flattened); body=%s",
					status, tc.wantCode, raw)
			}
			if env.Code != tc.wantEnvd {
				t.Fatalf("code = %q, want registry code %q; body=%s", env.Code, tc.wantEnvd, raw)
			}
			if env.Message == "" {
				t.Fatalf("message must carry the English error text; body=%s", raw)
			}
			if string(env.Data) != "null" {
				t.Fatalf("data must be JSON null on errors, got %s", raw)
			}
			if env.RequestID == "" || env.RequestID != header || !requestIDRe.MatchString(env.RequestID) {
				t.Fatalf("request_id = %q, want the 8-hex X-Request-Id value %q", env.RequestID, header)
			}
		})
	}
}

// TestEnvelopeScopeExclusions pins the scope rule (user ruling 2026-11-17):
// the envelope covers the Sentia /api group ONLY. The Knot engine's /api/knot
// surface (mounted on the app after the group, ADR 0002), the /mcp JSON-RPC
// surface and the SPA static assets keep their own response shapes — a bare
// /mcp 404 body proves the negative without dragging the Knot engine in.
func TestEnvelopeScopeExclusions(t *testing.T) {
	_, _, app, token := designTestApp(t)

	// /mcp authorized success: a bare JSON-RPC {jsonrpc,id,result} body — it
	// must NOT be re-wrapped as {code,message,data,request_id}.
	code, _, raw := mcpPost(t, app, token, "tools/list", `{}`)
	if code != fiber.StatusOK {
		t.Fatalf("tools/list status = %d, want 200; body=%s", code, raw)
	}
	var probe map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &probe); err != nil {
		t.Fatalf("tools/list body is not JSON: %v; body=%s", err, raw)
	}
	if _, wrapped := probe["code"]; wrapped {
		t.Fatalf("/mcp success responses are out of envelope scope, got re-wrapped: %s", raw)
	}
	if _, ok := probe["result"]; !ok {
		t.Fatalf("/mcp success responses keep the JSON-RPC result shape, got %s", raw)
	}

	// Non-API path (SPA asset surface): never touched by the middleware.
	resp2, err := app.Test(httptest.NewRequest(fiber.MethodGet, "/", nil), 5000)
	if err != nil {
		t.Fatal(err)
	}
	raw2, _ := io.ReadAll(resp2.Body)
	var probe2 map[string]json.RawMessage
	if err := json.Unmarshal(raw2, &probe2); err == nil {
		if _, wrapped := probe2["code"]; wrapped {
			t.Fatalf("/ (SPA) responses are out of envelope scope, got re-wrapped: %s", raw2)
		}
	}
}

// TestEnvelopeKnotCarveOutUnit pins the ordering-sensitive carve-out: the Knot
// engine Mounts /api/knot routes on the app AFTER apiEnvelopeMiddleware is
// registered (server.go Handler(), ADR 0002 ordering comment), so without the
// path guard the group's prefix coverage would swallow Knot bodies. Mirrors
// the Mount with a late-registered /api/knot route on a bare app.
func TestEnvelopeKnotCarveOutUnit(t *testing.T) {
	app := fiber.New()
	app.Use(requestIDMiddleware)
	app.Use(apiEnvelopeMiddleware)
	app.Get("/api/early", func(c *fiber.Ctx) error { return c.JSON(fiber.Map{"early": true}) })
	// Knot-style late Mount on the app itself, after the envelope Use.
	app.Get("/api/knot/apis", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"knot": true})
	})

	// The group's own route wraps.
	resp, err := app.Test(httptest.NewRequest(fiber.MethodGet, "/api/early", nil), 5000)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	var env wireEnvelope
	if err := json.Unmarshal(raw, &env); err != nil || env.Code != "OK" {
		t.Fatalf("group route must be enveloped, got %s", raw)
	}

	// The late-mounted Knot route stays bare.
	resp2, err := app.Test(httptest.NewRequest(fiber.MethodGet, "/api/knot/apis", nil), 5000)
	if err != nil {
		t.Fatal(err)
	}
	raw2, _ := io.ReadAll(resp2.Body)
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw2, &probe); err != nil {
		t.Fatal(err)
	}
	if _, wrapped := probe["code"]; wrapped {
		t.Fatalf("/api/knot responses must stay bare (Knot Mount carve-out), got %s", raw2)
	}
	if _, ok := probe["knot"]; !ok {
		t.Fatalf("/api/knot body must be the Knot engine's own shape, got %s", raw2)
	}
}

// ---------- data-shape helpers ----------

// dataHasKey returns a check asserting data is a JSON object holding key; the
// optional next check runs afterwards (chainable).
func dataHasKey(t *testing.T, key string, next func(t *testing.T, data json.RawMessage)) func(t *testing.T, data json.RawMessage) {
	t.Helper()
	return func(t *testing.T, data json.RawMessage) {
		t.Helper()
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(data, &obj); err != nil {
			t.Fatalf("data must be a JSON object for the %q family, got %s", key, data)
		}
		if _, ok := obj[key]; !ok {
			t.Fatalf("data must carry %q (ADR 0006 shapes ride inside data), got %s", key, data)
		}
		if next != nil {
			next(t, data)
		}
	}
}

// dataIsArray asserts data is a top-level JSON array (bare-array collections).
func dataIsArray(t *testing.T, data json.RawMessage) {
	t.Helper()
	var arr []json.RawMessage
	if err := json.Unmarshal(data, &arr); err != nil {
		t.Fatalf("data must be a JSON array (bare-array collections wrap as data:[...]), got %s", data)
	}
}

// dataContains asserts a substring survives inside data byte-for-byte.
func dataContains(needle string) func(t *testing.T, data json.RawMessage) {
	return func(t *testing.T, data json.RawMessage) {
		t.Helper()
		if !strings.Contains(string(data), needle) {
			t.Fatalf("data must contain %q, got %s", needle, data)
		}
	}
}

func getSPA(t *testing.T, app *fiber.App, path string) (int, string, string, string) {
	t.Helper()
	resp, err := app.Test(httptest.NewRequest(fiber.MethodGet, path, nil), 5000)
	if err != nil {
		t.Fatalf("app.Test(GET %s): %v", path, err)
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, resp.Header.Get("Content-Type"), resp.Header.Get("Cache-Control"), string(raw)
}

// TestSPAAssetFallback guards the stale-chunk reload loop. A missing hashed asset
// must return 404, not index.html served as JavaScript. The shell itself must be
// revalidated, while hashed assets stay immutable.
func TestSPAAssetFallback(t *testing.T) {
	_, _, app, _ := designTestApp(t)

	status, contentType, cache, html := getSPA(t, app, "/")
	if status != fiber.StatusOK || !strings.Contains(contentType, "text/html") {
		t.Fatalf("SPA shell: status=%d type=%q body=%s", status, contentType, html)
	}
	if cache != "no-cache" {
		t.Fatalf("SPA shell cache: got %q, want no-cache", cache)
	}

	start := strings.Index(html, `src="/assets/`)
	if start < 0 {
		t.Fatalf("SPA shell has no hashed entry asset: %s", html)
	}
	start += len(`src="`)
	end := strings.Index(html[start:], `"`)
	if end < 0 {
		t.Fatalf("SPA shell entry asset is unterminated: %s", html)
	}
	asset := html[start : start+end]

	status, contentType, cache, body := getSPA(t, app, asset)
	if status != fiber.StatusOK || !strings.Contains(contentType, "javascript") {
		t.Fatalf("entry asset %s: status=%d type=%q body=%s", asset, status, contentType, body)
	}
	if cache != "public, max-age=31536000, immutable" {
		t.Fatalf("entry asset cache: got %q, want immutable", cache)
	}

	status, contentType, _, body = getSPA(t, app, "/assets/missing-stale-chunk.js")
	if status != fiber.StatusNotFound {
		t.Fatalf("missing asset status: got %d, want 404", status)
	}
	if strings.Contains(body, "<!doctype html>") || strings.Contains(contentType, "text/html") {
		t.Fatalf("missing asset fell back to SPA shell: type=%q body=%s", contentType, body)
	}
}
