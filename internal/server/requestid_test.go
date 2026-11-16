// requestid_test.go: API-surface freeze P0 (ADR 0006) — the request-id
// middleware contract and the router-level 405 decode, exercised through the
// full s.Handler() stack (app.Test). Hermetic: designTestApp builds an
// OpenPlain store under t.TempDir, no network, no vec0.
package server

import (
	"encoding/json"
	"io"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
)

// requestIDRe pins the id shape: exactly 8 hex chars.
var requestIDRe = regexp.MustCompile(`^[0-9a-f]{8}$`)

// doRequestID runs one request against the full app and captures the status,
// the X-Request-Id header and the JSON-decoded body (nil map when the body is
// not a JSON object, e.g. SPA fallback HTML).
func doRequestID(t *testing.T, app *fiber.App, method, path, token, payload string) (int, string, map[string]any, string) {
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
	resp, err := app.Test(req, 10000)
	if err != nil {
		t.Fatalf("app.Test(%s %s): %v", method, path, err)
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	return resp.StatusCode, resp.Header.Get(errcode.RequestIDHeader), body, string(raw)
}

// TestRequestIDHeaderOnAllResponses: every response — success (200), coded
// error (401) and router error (405) — carries an X-Request-Id header with
// the 8-char id shape, and two requests never share an id.
func TestRequestIDHeaderOnAllResponses(t *testing.T) {
	_, _, app, token := designTestApp(t)

	cases := []struct {
		name       string
		method     string
		path       string
		payload    string
		token      string
		wantStatus int
	}{
		{"success 200", fiber.MethodGet, "/api/menus", "", token, fiber.StatusOK},
		{"coded error 401", fiber.MethodPost, "/api/repos/1/perceive", `{"kinds":["enum"]}`, "", fiber.StatusUnauthorized},
		// 405 needs a valid session: the /api group's authMiddleware is a
		// Use route that intercepts wrong-method requests before the router's
		// methodExist scan, so with a token the scan itself produces the 405.
		{"router error 405", fiber.MethodPost, "/api/menus", "", token, fiber.StatusMethodNotAllowed},
	}
	ids := make(map[string]bool)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, header, _, raw := doRequestID(t, app, tc.method, tc.path, tc.token, tc.payload)
			if status != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body %s)", status, tc.wantStatus, raw)
			}
			if !requestIDRe.MatchString(header) {
				t.Fatalf("X-Request-Id = %q, want 8 hex chars", header)
			}
			if ids[header] {
				t.Fatalf("request id %s reused across requests", header)
			}
			ids[header] = true
		})
	}
}

// TestRequestIDErrorBodyCorrelation: the error body's request_id equals the
// X-Request-Id header value (the login failure path exercises
// errcode.Respond end to end).
func TestRequestIDErrorBodyCorrelation(t *testing.T) {
	_, _, app, _ := designTestApp(t)

	status, header, body, raw := doRequestID(t, app, fiber.MethodPost, "/api/auth/login", "",
		`{"email":"nobody@test.local","password":"wrong"}`)
	if status != fiber.StatusUnauthorized {
		t.Fatalf("login status = %d, want 401 (body %s)", status, raw)
	}
	if code, _ := body["code"].(string); code != string(errcode.AUTH_INVALID_CREDENTIALS) {
		t.Fatalf("login code = %v, want AUTH_INVALID_CREDENTIALS", body["code"])
	}
	if rid, _ := body["request_id"].(string); rid != header || rid == "" {
		t.Fatalf("body request_id = %v, want header value %q", body["request_id"], header)
	}
}

// TestRouter405DecodesToMethodNotAllowed (RED-first, P0 item 1): POST on a
// GET-only collection with a valid session — auth passes, no POST route
// matches, and the SPA catch-all is GET, so the router's methodExist scan
// returns 405, which must decode to METHOD_NOT_ALLOWED instead of the
// contradictory INTERNAL_ERROR.
func TestRouter405DecodesToMethodNotAllowed(t *testing.T) {
	_, _, app, token := designTestApp(t)

	status, header, body, raw := doRequestID(t, app, fiber.MethodPost, "/api/menus", token, "")
	if status != fiber.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405 (body %s)", status, raw)
	}
	if code, _ := body["code"].(string); code != string(errcode.METHOD_NOT_ALLOWED) {
		t.Fatalf("code = %v, want METHOD_NOT_ALLOWED (not INTERNAL_ERROR)", body["code"])
	}
	// Correlation rides the 405 body too.
	if rid, _ := body["request_id"].(string); rid != header || rid == "" {
		t.Fatalf("body request_id = %v, want header value %q", body["request_id"], header)
	}
}
