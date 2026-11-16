// errcode_wiring_test.go: Task 2 integration proof of the error-code system — high-frequency coded sites go through the full
// HTTP stack (app.Test → ErrorHandler → errcode.Respond) and emit {"error","code"},
// with statuses frozen one-by-one against pre-migration values. Reuses the designTestApp helper from designs_test.go.
package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
	"sentia/internal/model"
	"sentia/internal/workflow"
)

// errcodeBody parses the unified error exit's uniform envelope
// {"code","message","data":null} response body (user ruling 2026-11-17: the
// old "error" field is now "message").
type errcodeBody struct {
	Status  int    `json:"-"`
	Message string `json:"message"`
	Code    string `json:"code"`
}

// postErrcode sends a POST and parses the status + {"error","code"} response.
func postErrcode(t *testing.T, app *fiber.App, path, payload string) errcodeBody {
	t.Helper()
	req := httptest.NewRequest(fiber.MethodPost, path, strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	return doErrcode(t, app, req)
}

func doErrcode(t *testing.T, app *fiber.App, req *http.Request) errcodeBody {
	t.Helper()
	resp, err := app.Test(req, 5000)
	if err != nil {
		t.Fatalf("app.Test(%s %s): %v", req.Method, req.URL.Path, err)
	}
	var body errcodeBody
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	body.Status = resp.StatusCode
	return body
}

// TestErrcodeLoginInvalidCredentials is Task 2's acceptance assertion (spec §8 P0.6):
// logging in with a wrong password returns 401 + {"error":"invalid email or password",
// "code":"AUTH_INVALID_CREDENTIALS"}.
func TestErrcodeLoginInvalidCredentials(t *testing.T) {
	_, st, app, _ := designTestApp(t)
	if _, err := st.CreateUser("errcode@test.local", "errcode", "pass123", true, nil, model.CredentialStateNormal); err != nil {
		t.Fatal(err)
	}

	got := postErrcode(t, app, "/api/auth/login",
		`{"email":"errcode@test.local","password":"wrong"}`)
	if got.Status != fiber.StatusUnauthorized {
		t.Fatalf("login status = %d, want 401; body=%+v", got.Status, got)
	}
	if got.Message != "invalid email or password" || got.Code != "AUTH_INVALID_CREDENTIALS" {
		t.Fatalf("login body = %+v, want message=%q code=%q",
			got, "invalid email or password", "AUTH_INVALID_CREDENTIALS")
	}
}

// TestErrcodeAuthUnauthenticated covers the authMiddleware coded site (server.go 475):
// accessing /api/* without a session → 401 + AUTH_UNAUTHENTICATED (status frozen).
func TestErrcodeAuthUnauthenticated(t *testing.T) {
	_, _, app, _ := designTestApp(t)

	got := postErrcode(t, app, "/api/repos/1/perceive", `{"kinds":["enum"]}`)
	if got.Status != fiber.StatusUnauthorized {
		t.Fatalf("unauth status = %d, want 401; body=%+v", got.Status, got)
	}
	if got.Code != "AUTH_UNAUTHENTICATED" || got.Message != "authentication required or session expired" {
		t.Fatalf("unauth body = %+v, want code=AUTH_UNAUTHENTICATED", got)
	}
}

// TestErrcodeInvalidBody covers the bodyErr coding (server.go 186; all call sites take effect at once via the function):
// login with malformed JSON → 400 + VALIDATION_INVALID_BODY.
func TestErrcodeInvalidBody(t *testing.T) {
	_, _, app, _ := designTestApp(t)

	got := postErrcode(t, app, "/api/auth/login", "{not json")
	if got.Status != fiber.StatusBadRequest {
		t.Fatalf("bad body status = %d, want 400; body=%+v", got.Status, got)
	}
	if got.Code != "VALIDATION_INVALID_BODY" {
		t.Fatalf("bad body code = %q, want VALIDATION_INVALID_BODY", got.Code)
	}
	if !strings.HasPrefix(got.Message, "invalid request body: ") {
		t.Fatalf("bad body error = %q, want prefix %q", got.Message, "invalid request body: ")
	}
}

// TestErrcodeGateRejectReasonRequired T8 rider (T7 review): rejecting without a reason →
// 400 + GATE_REASON_REQUIRED. The handler-level empty-comment precheck used to make RejectGate's
// ErrGateReasonRequired branch unreachable (falling into VALIDATION_INVALID_BODY first);
// after the precheck was removed, the sentinel path produces the coded 400.
func TestErrcodeGateRejectReasonRequired(t *testing.T) {
	srv, st, app, token := mcpTestApp(t)
	srv.Engine = workflow.New(st, nil)

	p := &model.Project{Name: "gate-reason-proj"}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	f := &model.Feature{ProjectID: p.ID, Title: "gate reason", Description: "d"}
	if err := st.CreateFeature(f); err != nil {
		t.Fatal(err)
	}
	run, err := st.CreateRun(f.ID, 0, "tester")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetNodeStatus(run.ID, "B4", "waiting_gate", "", ""); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(fiber.MethodPost,
		fmt.Sprintf("/api/runs/%d/nodes/B4/reject", run.ID),
		strings.NewReader(`{"comment":""}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	got := doErrcode(t, app, req)
	if got.Status != fiber.StatusBadRequest {
		t.Fatalf("reject-without-reason status = %d, want 400; body=%+v", got.Status, got)
	}
	if got.Code != string(errcode.GATE_REASON_REQUIRED) {
		t.Fatalf("reject-without-reason code = %q, want %q", got.Code, errcode.GATE_REASON_REQUIRED)
	}
}
