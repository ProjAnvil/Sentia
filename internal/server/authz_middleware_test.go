package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
	"sentia/internal/model"
)

// TestAuthorizeMiddlewareSkipsSPAPrefix: Fiber's group prefix is a raw string
// match, so /api also covers the SPA route /apis. That path must reach the SPA
// catch-all and let the frontend router redirect to /login, not get a 401 here.
func TestAuthorizeMiddlewareSkipsSPAPrefix(t *testing.T) {
	_, _, app, _ := designTestApp(t)
	code, raw := designReq(t, app, "", "GET", "/apis", nil)
	if code == fiber.StatusUnauthorized {
		t.Fatalf("/apis was intercepted by the API auth middleware: %d %s", code, raw)
	}
}

// TestAuthzRuleTableMatchesRoutes keeps the declarative table honest: a rule
// whose key does not match a registered route template silently never runs.
func TestAuthzRuleTableMatchesRoutes(t *testing.T) {
	_, _, app, _ := designTestApp(t)
	registered := map[string]bool{}
	for _, r := range app.GetRoutes() {
		registered[r.Method+" "+r.Path] = true
	}
	for key := range authzRules {
		if !registered[key] {
			t.Errorf("authz rule %q has no matching route template", key)
		}
	}
}

// TestAuthorizeMiddlewareCodedErrors verifies the /api boundary returns the
// uniform error envelope with 401 AUTH_UNAUTHENTICATED and 403 PERM_DENIED.
func TestAuthorizeMiddlewareCodedErrors(t *testing.T) {
	_, st, app, admin := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	p1 := &model.Project{Name: "authz-p1"}
	p2 := &model.Project{Name: "authz-p2"}
	for _, p := range []*model.Project{p1, p2} {
		if err := st.CreateProject(p); err != nil {
			t.Fatal(err)
		}
	}
	f2 := &model.Feature{ProjectID: p2.ID, Title: "authz-feature-p2", Description: "d"}
	if err := st.CreateFeature(f2); err != nil {
		t.Fatal(err)
	}
	member, err := st.CreateUser("authz-member@test.local", "authz-member", "pass123", false,
		[]string{"product"}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetProjectMember(p1.ID, member.ID, "member"); err != nil {
		t.Fatal(err)
	}
	tok := workflowSession(t, st, member.ID)

	// No session: 401 AUTH_UNAUTHENTICATED.
	code, raw := designReq(t, app, "", "GET", fmt.Sprintf("/api/features/%d", f2.ID), nil)
	assertAuthzError(t, code, raw, fiber.StatusUnauthorized, "AUTH_UNAUTHENTICATED")

	// Out-of-project read: 403 PERM_DENIED naming the action.
	code, raw = designReq(t, app, tok, "GET", fmt.Sprintf("/api/features/%d", f2.ID), nil)
	assertAuthzError(t, code, raw, fiber.StatusForbidden, "PERM_DENIED")
	var env struct {
		Code      string `json:"code"`
		Message   string `json:"message"`
		Data      any    `json:"data"`
		RequestID string `json:"request_id"`
	}
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		t.Fatal(err)
	}
	if env.Message != "permission denied: feature:read" {
		t.Fatalf("message = %q, want the resolved action", env.Message)
	}
	if env.Data != nil || env.RequestID == "" {
		t.Fatalf("envelope missing data:null or request_id: %s", raw)
	}

	// Project member list uses the :id param resolver, not a table lookup.
	code, raw = designReq(t, app, tok, "GET", fmt.Sprintf("/api/projects/%d/members", p2.ID), nil)
	assertAuthzError(t, code, raw, fiber.StatusForbidden, "PERM_DENIED")

	// Sysadmin keeps the company-wide view.
	if code, raw := designReq(t, app, admin, "GET", fmt.Sprintf("/api/projects/%d/members", p2.ID), nil); code != fiber.StatusOK {
		t.Fatalf("admin GET members = %d %s", code, raw)
	}
}

func assertAuthzError(t *testing.T, code int, raw string, wantStatus int, wantCode string) {
	t.Helper()
	if code != wantStatus {
		t.Fatalf("status = %d, want %d: %s", code, wantStatus, raw)
	}
	var env struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		t.Fatalf("error body is not an envelope: %s", raw)
	}
	if env.Code != wantCode {
		t.Fatalf("code = %q, want %q: %s", env.Code, wantCode, raw)
	}
}

// TestAuthorizeMiddlewareGuardsBeforeHandler proves the middleware itself
// denies on the matched route template, before the handler is entered.
func TestAuthorizeMiddlewareGuardsBeforeHandler(t *testing.T) {
	_, st, _, _ := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	p := &model.Project{Name: "authz-guard-p"}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	f := &model.Feature{ProjectID: p.ID, Title: "authz-guard-f", Description: "d"}
	if err := st.CreateFeature(f); err != nil {
		t.Fatal(err)
	}
	member, err := st.CreateUser("authz-guard@test.local", "authz-guard", "pass123", false,
		[]string{"product"}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	tok := workflowSession(t, st, member.ID)
	u, err := st.UserBySession(tok)
	if err != nil {
		t.Fatal(err)
	}

	app := fiber.New(fiber.Config{ErrorHandler: func(c *fiber.Ctx, err error) error {
		return errcode.Respond(c, err)
	}})
	s := &Server{St: st}
	api := app.Group("/api", func(c *fiber.Ctx) error {
		c.Locals("user", u)
		return c.Next()
	}, s.authorizeMiddleware)
	api.Get("/features/:id", func(c *fiber.Ctx) error { return c.SendString("handler-ran") })

	resp, err := app.Test(httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/features/%d", f.ID), nil), 10000)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != fiber.StatusForbidden {
		t.Fatalf("non-member status = %d, want 403: %s", resp.StatusCode, raw)
	}
	if string(raw) == "handler-ran" {
		t.Fatal("handler ran despite the middleware denial")
	}
	assertAuthzError(t, resp.StatusCode, string(raw), fiber.StatusForbidden, "PERM_DENIED")

	// Membership makes the same handler reachable.
	if err := st.SetProjectMember(p.ID, member.ID, "member"); err != nil {
		t.Fatal(err)
	}
	resp, err = app.Test(httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/features/%d", f.ID), nil), 10000)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = io.ReadAll(resp.Body)
	if resp.StatusCode != fiber.StatusOK || string(raw) != "handler-ran" {
		t.Fatalf("member status = %d body = %q, want 200 handler-ran", resp.StatusCode, raw)
	}
}

// TestAuthzProjectBodyReplayable makes sure resolving the project from the JSON
// body does not consume it: the handler can still call BodyParser.
func TestAuthzProjectBodyReplayable(t *testing.T) {
	app := fiber.New()
	app.Post("/probe", func(c *fiber.Ctx) error {
		pid := authzProjectBody("project_id")(nil, c, "/probe")
		var body struct {
			Name string `json:"name"`
		}
		if err := c.BodyParser(&body); err != nil {
			return err
		}
		return c.JSON(fiber.Map{"pid": pid, "name": body.Name})
	})
	req := httptest.NewRequest(http.MethodPost, "/probe",
		bytes.NewBufferString(`{"project_id":42,"name":"kept"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, 10000)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	var got struct {
		PID  int64  `json:"pid"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.PID != 42 || got.Name != "kept" {
		t.Fatalf("pid=%d name=%q, want 42/kept: %s", got.PID, got.Name, raw)
	}
}
