package auth

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"sentia/internal/model"
)

// memTokenStore is an in-memory TokenStore proving the Redis seam and letting
// tests force store-level failures and inconsistent records.
type memTokenStore struct {
	records    map[string]Record
	failGet    bool
	failPut    bool
	failDelete bool
}

func newMemTokenStore() *memTokenStore { return &memTokenStore{records: map[string]Record{}} }

func (m *memTokenStore) Put(r Record) error {
	if m.failPut {
		return errors.New("put failed")
	}
	m.records[r.JTI] = r
	return nil
}

func (m *memTokenStore) Get(jti string) (Record, bool, error) {
	if m.failGet {
		return Record{}, false, errors.New("get failed")
	}
	r, ok := m.records[jti]
	return r, ok, nil
}

func (m *memTokenStore) Delete(jti string) error {
	if m.failDelete {
		return errors.New("delete failed")
	}
	delete(m.records, jti)
	return nil
}

func TestWithTokenStoreSeam(t *testing.T) {
	st, u := authTestStore(t)
	back := newMemTokenStore()
	m, err := NewManager(st, WithTokenStore(back))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := m.Issue(u)
	if err != nil {
		t.Fatal(err)
	}
	if len(back.records) != 1 {
		t.Fatalf("in-memory store holds %d records, want 1", len(back.records))
	}
	// No live row is written to the database with an injected backend.
	if n := st.DB().Model(&model.AuthToken{}).Where("user_id = ?", u.ID).Find(&[]model.AuthToken{}).RowsAffected; n != 0 {
		t.Fatalf("database holds %d live tokens, want 0", n)
	}
	if _, _, err := m.Verify(raw); err != nil {
		t.Fatalf("verify with injected store: %v", err)
	}
	if err := m.Revoke(raw); err != nil {
		t.Fatal(err)
	}
	if _, _, err := m.Verify(raw); !errors.Is(err, ErrRevoked) {
		t.Fatalf("after revoke err = %v, want ErrRevoked", err)
	}
}

func TestIssueFailureBranches(t *testing.T) {
	st, u := authTestStore(t)
	m, err := NewManager(st)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Issue(nil); err == nil {
		t.Fatal("nil user must be rejected")
	}
	failing := newMemTokenStore()
	failing.failPut = true
	m2, err := NewManager(st, WithTokenStore(failing))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m2.Issue(u); err == nil {
		t.Fatal("store Put failure must surface")
	}
}

func TestVerifyStoreAndRecordBranches(t *testing.T) {
	st, u := authTestStore(t)
	back := newMemTokenStore()
	m, err := NewManager(st, WithTokenStore(back))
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
	jti := claims.ID

	t.Run("store read error", func(t *testing.T) {
		back.failGet = true
		defer func() { back.failGet = false }()
		if _, _, err := m.Verify(raw); err == nil || !strings.Contains(err.Error(), "token store") {
			t.Fatalf("err = %v, want wrapped store error", err)
		}
	})

	t.Run("token hash mismatch", func(t *testing.T) {
		r := back.records[jti]
		r.TokenHash = "deadbeef"
		back.records[jti] = r
		defer func() { back.records[jti] = Record{} }()
		if _, _, err := m.Verify(raw); !errors.Is(err, ErrInvalid) {
			t.Fatalf("err = %v, want ErrInvalid", err)
		}
	})

	// Restore a clean record for the remaining branches.
	restore := func() Record {
		r, _, _ := back.Get(jti)
		r.TokenHash = hashToken(raw)
		r.UserID = u.ID
		r.ExpiresAt = claims.ExpiresAt.Time
		back.records[jti] = r
		return r
	}

	t.Run("record user mismatch", func(t *testing.T) {
		r := restore()
		r.UserID = u.ID + 9999
		back.records[jti] = r
		if _, _, err := m.Verify(raw); !errors.Is(err, ErrInvalid) {
			t.Fatalf("err = %v, want ErrInvalid", err)
		}
	})

	t.Run("record expired before jwt exp", func(t *testing.T) {
		r := restore()
		r.ExpiresAt = claims.IssuedAt.Add(-time.Second)
		back.records[jti] = r
		if _, _, err := m.Verify(raw); !errors.Is(err, ErrExpired) {
			t.Fatalf("err = %v, want ErrExpired", err)
		}
		if _, ok, _ := back.Get(jti); ok {
			t.Fatal("expired record was not removed")
		}
	})

	t.Run("user deleted after issue", func(t *testing.T) {
		restore()
		if err := st.DeleteUser(u.ID); err != nil {
			t.Fatal(err)
		}
		if _, _, err := m.Verify(raw); !errors.Is(err, ErrInvalid) {
			t.Fatalf("err = %v, want ErrInvalid", err)
		}
	})
}

func TestVerifyRejectsTokenWithoutJTI(t *testing.T) {
	st, u := authTestStore(t)
	m, err := NewManager(st)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	raw, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"iss": TokenIssuer,
		"sub": fmt.Sprintf("%d", u.ID),
		"iat": now.Unix(),
		"exp": now.Add(time.Hour).Unix(),
		"uid": u.ID,
	}).SignedString(m.secret)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := m.Verify(raw); !errors.Is(err, ErrInvalid) {
		t.Fatalf("err = %v, want ErrInvalid (no jti)", err)
	}
}

func TestRevokeMalformedToken(t *testing.T) {
	st, _ := authTestStore(t)
	m, err := NewManager(st)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Revoke(""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("empty token err = %v, want ErrInvalid", err)
	}
	if err := m.Revoke("a.b.c"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("garbage token err = %v, want ErrInvalid", err)
	}
}

func TestDBTokenStoreReadError(t *testing.T) {
	st, _ := authTestStore(t)
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	back := NewDBTokenStore(st.DB())
	if _, _, err := back.Get("any-jti"); err == nil {
		t.Fatal("Get on a closed database must return an error")
	}
}
