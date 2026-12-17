package auth

import (
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"sentia/internal/model"
	"sentia/internal/store"
)

func authTestStore(t *testing.T) (*store.Store, *model.User) {
	t.Helper()
	st, err := store.OpenPlain(t.TempDir()+"/auth.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	u, err := st.CreateUser("auth@test.local", "auth-user", "pass123", false,
		[]string{"product"}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	return st, u
}

// A Manager created with WithClock drives both issue/verify and jwt's
// exp/iat/nbf validation through WithTimeFunc in Verify.
func TestIssueVerifyCarriesPermissionSnapshot(t *testing.T) {
	st, u := authTestStore(t)
	p := &model.Project{Name: "auth-claims-p"}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	if err := st.SetProjectMember(p.ID, u.ID, "member"); err != nil {
		t.Fatal(err)
	}
	m, err := NewManager(st)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := m.Issue(u)
	if err != nil {
		t.Fatal(err)
	}
	got, claims, err := m.Verify(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != u.ID || claims.UserID != u.ID || claims.IsAdmin {
		t.Fatalf("wrong principal: user=%d claims=%+v", got.ID, claims)
	}
	if claims.Issuer != TokenIssuer || claims.Subject == "" || claims.ID == "" {
		t.Fatalf("registered claims incomplete: %+v", claims.RegisteredClaims)
	}
	if claims.ExpiresAt == nil || claims.ExpiresAt.Time.Before(time.Now()) {
		t.Fatalf("missing or past exp: %+v", claims.ExpiresAt)
	}
	if len(claims.Groups) == 0 || len(claims.Actions) == 0 || len(claims.Projects) == 0 {
		t.Fatalf("permission snapshot empty: %+v", claims)
	}
	// The token string itself is never stored, only its SHA-256 digest.
	rec, ok, err := m.store.Get(claims.ID)
	if err != nil || !ok {
		t.Fatalf("live record missing: ok=%v err=%v", ok, err)
	}
	if rec.TokenHash == raw || rec.UserID != u.ID ||
		rec.ExpiresAt.Sub(claims.ExpiresAt.Time) > time.Second {
		t.Fatalf("bad live record: %+v", rec)
	}
}

func TestVerifyExpired(t *testing.T) {
	st, u := authTestStore(t)
	now := time.Now().UTC()
	m, err := NewManager(st, WithTTL(time.Hour), WithClock(func() time.Time { return now }))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := m.Issue(u)
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(2 * time.Hour)
	if _, _, err := m.Verify(raw); !errors.Is(err, ErrExpired) {
		t.Fatalf("expired token err = %v, want ErrExpired", err)
	}
	// Expiry removes the live record.
	claims := &Claims{}
	if _, err := jwt.ParseWithClaims(raw, claims, m.keyfunc, jwt.WithoutClaimsValidation()); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := m.store.Get(claims.ID); ok {
		t.Fatal("expired token left a live record")
	}
}

func TestVerifyRevokeAndTamper(t *testing.T) {
	st, u := authTestStore(t)
	m, err := NewManager(st)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := m.Issue(u)
	if err != nil {
		t.Fatal(err)
	}
	claims := &Claims{}
	if _, err := jwt.ParseWithClaims(raw, claims, m.keyfunc); err != nil {
		t.Fatal(err)
	}
	if err := m.Revoke(raw); err != nil {
		t.Fatal(err)
	}
	if _, _, err := m.Verify(raw); !errors.Is(err, ErrRevoked) {
		t.Fatalf("revoked token err = %v, want ErrRevoked", err)
	}

	raw2, err := m.Issue(u)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := m.Verify(raw2 + "x"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("tampered token err = %v, want ErrInvalid", err)
	}
	if _, _, err := m.Verify(""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("empty token err = %v, want ErrInvalid", err)
	}
}

func TestVerifyRejectsForeignSigningKey(t *testing.T) {
	st, u := authTestStore(t)
	m, err := NewManager(st)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := m.Issue(u)
	if err != nil {
		t.Fatal(err)
	}
	st2, _ := authTestStore(t)
	m2, err := NewManager(st2)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := m2.Verify(raw); !errors.Is(err, ErrInvalid) {
		t.Fatalf("foreign token err = %v, want ErrInvalid", err)
	}
}

func TestVerifyRejectsMissingLiveRecord(t *testing.T) {
	st, u := authTestStore(t)
	m, err := NewManager(st)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := m.Issue(u)
	if err != nil {
		t.Fatal(err)
	}
	claims := &Claims{}
	if _, err := jwt.ParseWithClaims(raw, claims, m.keyfunc); err != nil {
		t.Fatal(err)
	}
	if err := m.store.Delete(claims.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := m.Verify(raw); !errors.Is(err, ErrRevoked) {
		t.Fatalf("unregistered token err = %v, want ErrRevoked", err)
	}
}

func TestSharedSecretAcrossManagers(t *testing.T) {
	st, u := authTestStore(t)
	m1, err := NewManager(st)
	if err != nil {
		t.Fatal(err)
	}
	// A second instance on the same database must accept the first one's token.
	m2, err := NewManager(st)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := m1.Issue(u)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := m2.Verify(raw); err != nil {
		t.Fatalf("second instance rejected token: %v", err)
	}
}
