package server

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/auth"
	"sentia/internal/model"
)

// authComponentApp wires the JWT manager onto the standard test app.
func authComponentApp(t *testing.T, opts ...auth.Option) (*Server, *fiber.App, string) {
	t.Helper()
	s, st, app, _ := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	mgr, err := auth.NewManager(st, opts...)
	if err != nil {
		t.Fatal(err)
	}
	s.Auth = mgr
	return s, app, "designs@test.local"
}

func authLogin(t *testing.T, app *fiber.App, email string) string {
	t.Helper()
	code, raw := designReq(t, app, "", "POST", "/api/auth/login",
		map[string]any{"email": email, "password": "pass123"})
	if code != fiber.StatusOK {
		t.Fatalf("login = %d %s", code, raw)
	}
	var body struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal([]byte(raw), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Token) < 40 || string(body.Token[0]) == "" {
		t.Fatalf("login did not return a JWT: %q", body.Token)
	}
	return body.Token
}

func TestAuthComponentLoginAndMiddlewareCodes(t *testing.T) {
	_, app, email := authComponentApp(t)
	tok := authLogin(t, app, email)

	if code, raw := designReq(t, app, tok, "GET", "/api/menus", nil); code != fiber.StatusOK {
		t.Fatalf("authenticated GET = %d %s", code, raw)
	}
	// No token and a garbage token are distinct from an expired one.
	code, raw := designReq(t, app, "", "GET", "/api/menus", nil)
	assertAuthzError(t, code, raw, fiber.StatusUnauthorized, "AUTH_TOKEN_INVALID")
	code, raw = designReq(t, app, "not-a-jwt", "GET", "/api/menus", nil)
	assertAuthzError(t, code, raw, fiber.StatusUnauthorized, "AUTH_TOKEN_INVALID")

	// Logout removes the live record; the same JWT is refused afterwards.
	code, raw = designReq(t, app, tok, "POST", "/api/auth/logout", nil)
	if code != fiber.StatusOK {
		t.Fatalf("logout = %d %s", code, raw)
	}
	code, raw = designReq(t, app, tok, "GET", "/api/menus", nil)
	assertAuthzError(t, code, raw, fiber.StatusUnauthorized, "AUTH_TOKEN_INVALID")
}

func TestAuthComponentExpiryCode(t *testing.T) {
	now := time.Now().UTC()
	_, app, email := authComponentApp(t,
		auth.WithTTL(time.Hour), auth.WithClock(func() time.Time { return now }))
	tok := authLogin(t, app, email)
	now = now.Add(2 * time.Hour)
	code, raw := designReq(t, app, tok, "GET", "/api/menus", nil)
	assertAuthzError(t, code, raw, fiber.StatusUnauthorized, "AUTH_TOKEN_EXPIRED")
}

// TestAuthComponentAuthorizationReadsDatabase proves the JWT permission
// snapshot is not the authority: membership changes after issue take effect on
// the very next request through requireProject / authorizeMiddleware.
func TestAuthComponentAuthorizationReadsDatabase(t *testing.T) {
	s, app, _ := authComponentApp(t)
	st := s.St
	p2 := &model.Project{Name: "auth-comp-p2"}
	if err := st.CreateProject(p2); err != nil {
		t.Fatal(err)
	}
	f2 := &model.Feature{ProjectID: p2.ID, Title: "auth-comp-f", Description: "d"}
	if err := st.CreateFeature(f2); err != nil {
		t.Fatal(err)
	}
	member, err := st.CreateUser("auth-comp@test.local", "auth-comp", "pass123", false,
		[]string{"product"}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	tok, err := s.Auth.Issue(member)
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/features/%d", f2.ID)
	code, raw := designReq(t, app, tok, "GET", path, nil)
	assertAuthzError(t, code, raw, fiber.StatusForbidden, "PERM_DENIED")

	// Granting membership changes the decision without reissuing the token.
	if err := st.SetProjectMember(p2.ID, member.ID, "member"); err != nil {
		t.Fatal(err)
	}
	if code, raw := designReq(t, app, tok, "GET", path, nil); code != fiber.StatusOK {
		t.Fatalf("member GET after grant = %d %s", code, raw)
	}
}

func TestAuthComponentSettingsCannotOverwriteSecret(t *testing.T) {
	_, app, email := authComponentApp(t)
	tok := authLogin(t, app, email)
	code, raw := designReq(t, app, tok, "PUT", "/api/settings",
		map[string]any{"key": auth.SettingJWTSecret, "value": "attacker-key"})
	if code != fiber.StatusBadRequest {
		t.Fatalf("settings PUT = %d %s, want 400", code, raw)
	}
	var env struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal([]byte(raw), &env); err != nil || env.Code != "VALIDATION_INVALID_PARAM" {
		t.Fatalf("unexpected error body: %s", raw)
	}
}
