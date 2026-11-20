// auth_credentials_test.go: store-level tests for the credential lifecycle
// (member onboarding spec §5.3/§5.4) — creation states, admin reissue, and
// the first-login self-reset transition.
package store

import (
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"sentia/internal/model"
)

func newCredentialStore(t *testing.T) *Store {
	t.Helper()
	st, err := OpenPlain(t.TempDir()+"/cred.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.Seed(); err != nil { // builtin groups are needed for group assignment at creation
		t.Fatal(err)
	}
	return st
}

// Creating a member with state init must stash the plaintext for hand-off
// display while the hash stays the only auth material.
func TestCreateUserInitStashesPlaintext(t *testing.T) {
	st := newCredentialStore(t)
	u, err := st.CreateUser("dev@x.io", "Dev", "harbor-mango-quiet-linen-paper", false, []string{"development"}, model.CredentialStateInit)
	if err != nil {
		t.Fatal(err)
	}
	if u.CredentialState != model.CredentialStateInit {
		t.Fatalf("credential_state = %q, want init", u.CredentialState)
	}
	got, err := st.GetUser(u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.InitialPassword != "harbor-mango-quiet-linen-paper" {
		t.Fatalf("initial password stash = %q, want the plaintext", got.InitialPassword)
	}
	if bcrypt.CompareHashAndPassword([]byte(got.PasswordHash), []byte("harbor-mango-quiet-linen-paper")) != nil {
		t.Fatal("password hash does not verify against the plaintext")
	}
}

// The bootstrap admin path creates with state normal: no plaintext stash.
func TestCreateUserNormalLeavesStashEmpty(t *testing.T) {
	st := newCredentialStore(t)
	u, err := st.CreateUser("admin@x.io", "Admin", "Abcdefg1", true, nil, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := st.GetUser(u.ID)
	if got.CredentialState != model.CredentialStateNormal || got.InitialPassword != "" {
		t.Fatalf("normal create: state=%q stash=%q, want normal/empty", got.CredentialState, got.InitialPassword)
	}
}

// Admin reset = reissuing an initial password: new hash, new stash, back to init.
func TestSetPasswordAsInitial(t *testing.T) {
	st := newCredentialStore(t)
	u, _ := st.CreateUser("qa@x.io", "QA", "Abcdefg1x", false, []string{"testing"}, model.CredentialStateNormal)
	if err := st.SetPasswordAsInitial(u.ID, "paper-quiet-mango-harbor-linen"); err != nil {
		t.Fatal(err)
	}
	got, _ := st.GetUser(u.ID)
	if got.CredentialState != model.CredentialStateInit {
		t.Fatalf("after reissue state = %q, want init", got.CredentialState)
	}
	if got.InitialPassword != "paper-quiet-mango-harbor-linen" {
		t.Fatalf("stash = %q, want the reissued plaintext", got.InitialPassword)
	}
	if bcrypt.CompareHashAndPassword([]byte(got.PasswordHash), []byte("paper-quiet-mango-harbor-linen")) != nil {
		t.Fatal("reissued hash does not verify")
	}
}

// Review M2b: resetting a non-existent user must surface an error instead of
// silently updating zero rows and echoing a password that was never stored.
func TestSetPasswordAsInitialMissingUser(t *testing.T) {
	st := newCredentialStore(t)
	if err := st.SetPasswordAsInitial(99999, "paper-quiet-mango-harbor-linen"); err == nil {
		t.Fatal("resetting a missing user must return an error, got nil")
	}
}

// Review M2a: a non-admin self-reset must not re-enter the hand-off stash —
// the new password is the member's own secret: state normal, stash wiped.
func TestSetPasswordSelf(t *testing.T) {
	st := newCredentialStore(t)
	u, _ := st.CreateUser("ops2@x.io", "Ops", "harbor-mango-quiet-linen-paper", false, []string{"operations"}, model.CredentialStateInit)
	if err := st.SetPasswordSelf(u.ID, "OwnSecret1"); err != nil {
		t.Fatal(err)
	}
	got, _ := st.GetUser(u.ID)
	if got.CredentialState != model.CredentialStateNormal {
		t.Fatalf("after self reset state = %q, want normal", got.CredentialState)
	}
	if got.InitialPassword != "" {
		t.Fatalf("stash = %q, want wiped", got.InitialPassword)
	}
	if bcrypt.CompareHashAndPassword([]byte(got.PasswordHash), []byte("OwnSecret1")) != nil {
		t.Fatal("self-set hash does not verify")
	}
	if err := st.SetPasswordSelf(99999, "x"); err == nil {
		t.Fatal("self reset of a missing user must return an error")
	}
}

// First-login completion: name update + own password + state normal + stash wiped.
func TestCompleteFirstLogin(t *testing.T) {
	st := newCredentialStore(t)
	u, _ := st.CreateUser("ops@x.io", "Ops", "harbor-mango-quiet-linen-paper", false, []string{"operations"}, model.CredentialStateInit)
	if err := st.CompleteFirstLogin(u.ID, "Real Name", "NewPassw0rd"); err != nil {
		t.Fatal(err)
	}
	got, _ := st.GetUser(u.ID)
	if got.CredentialState != model.CredentialStateNormal {
		t.Fatalf("after completion state = %q, want normal", got.CredentialState)
	}
	if got.InitialPassword != "" {
		t.Fatalf("stash = %q, want wiped", got.InitialPassword)
	}
	if got.Name != "Real Name" {
		t.Fatalf("name = %q, want updated display name", got.Name)
	}
	if bcrypt.CompareHashAndPassword([]byte(got.PasswordHash), []byte("NewPassw0rd")) != nil {
		t.Fatal("new hash does not verify against the self-set password")
	}
}

func TestHasNonAdminUser(t *testing.T) {
	st := newCredentialStore(t)
	if yes, _ := st.HasNonAdminUser(); yes {
		t.Fatal("empty store must report no non-admin user")
	}
	st.CreateUser("root@x.io", "Root", "Abcdefg1", true, nil, model.CredentialStateNormal)
	if yes, _ := st.HasNonAdminUser(); yes {
		t.Fatal("admin-only store must report no non-admin user")
	}
	st.CreateUser("pm@x.io", "PM", "harbor-mango-quiet-linen-paper", false, []string{"product"}, model.CredentialStateInit)
	if yes, _ := st.HasNonAdminUser(); !yes {
		t.Fatal("store with one member must report a non-admin user")
	}
}

// Existing rows (pre-feature databases) must land on the column default
// normal with an empty stash — no backfill script (spec §6.1).
func TestAutoMigrateLegacyRowsDefaultNormal(t *testing.T) {
	st := newCredentialStore(t)
	if err := st.db.Exec("INSERT INTO sys_auth_users (email, name, password_hash, is_admin, active_group, created_at) VALUES ('legacy@x.io', 'Legacy', 'h', 0, 'product', ?)", time.Now()).Error; err != nil {
		t.Fatal(err)
	}
	u, err := st.GetUserByEmail("legacy@x.io")
	if err != nil {
		t.Fatal(err)
	}
	if u.CredentialState != model.CredentialStateNormal {
		t.Fatalf("legacy row credential_state = %q, want normal", u.CredentialState)
	}
	if u.InitialPassword != "" {
		t.Fatalf("legacy row stash = %q, want empty", u.InitialPassword)
	}
}
