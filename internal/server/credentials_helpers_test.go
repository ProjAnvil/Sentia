// credentials_helpers_test.go: unit tests for the credential endpoint logic
// (member onboarding spec §6.2/§6.3). The full HTTP stack cannot be constructed
// in the test binary, so the decision helpers are pure functions tested directly
// (same pattern as agent_shard_test.go).
package server

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"sentia/internal/errcode"
	"sentia/internal/model"
	"sentia/internal/store"
)

var mnemonicRE = regexp.MustCompile(`^[a-z]+(-[a-z]+){4}$`)

func TestResolveCreatePassword(t *testing.T) {
	// generate wins: body password is ignored, a 5-word mnemonic comes back
	pw, gen, code := resolveCreatePassword("ManualPass1", true)
	if code != "" || !gen {
		t.Fatalf("generate path: gen=%v code=%q, want true/empty", gen, code)
	}
	if !mnemonicRE.MatchString(pw) {
		t.Fatalf("generate path password %q is not a 5-word mnemonic", pw)
	}
	// generate with empty body password still works
	if _, gen, code := resolveCreatePassword("", true); code != "" || !gen {
		t.Fatalf("generate with empty body: gen=%v code=%q", gen, code)
	}
	// manual valid password passes through unchanged
	if pw, gen, code := resolveCreatePassword("Abcdefg1", false); code != "" || gen || pw != "Abcdefg1" {
		t.Fatalf("manual valid: pw=%q gen=%v code=%q", pw, gen, code)
	}
	// manual weak password is rejected
	if _, _, code := resolveCreatePassword("weak", false); code != errcode.USER_PASSWORD_TOO_WEAK {
		t.Fatalf("manual weak: code=%q, want USER_PASSWORD_TOO_WEAK", code)
	}
}

func TestEvaluateCredentialUpdate(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("OldPassw0rd"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	init := model.CredentialStateInit
	normal := model.CredentialStateNormal
	initial := "harbor-mango-quiet-linen-paper"

	cases := []struct {
		name  string
		state string
		want  errcode.Code
	}{
		{"init waives old password", init, ""},
		{"init new equals initial", init, errcode.USER_PASSWORD_TOO_WEAK},
		{"normal missing/wrong old", normal, errcode.AUTH_INVALID_CREDENTIALS},
		{"normal with correct old", normal, ""},
	}
	for _, tc := range cases {
		old := "WrongOld1"
		if tc.name == "normal with correct old" {
			old = "OldPassw0rd"
		}
		newPw := "NewPassw0rd"
		if tc.name == "init new equals initial" {
			newPw = initial
		}
		if got := evaluateCredentialUpdate(tc.state, initial, string(hash), old, newPw); got != tc.want {
			t.Errorf("%s: code=%q, want %q", tc.name, got, tc.want)
		}
	}
	// weak new password fails regardless of state
	if got := evaluateCredentialUpdate(init, initial, string(hash), "", "weak"); got != errcode.USER_PASSWORD_TOO_WEAK {
		t.Errorf("weak new password: code=%q, want USER_PASSWORD_TOO_WEAK", got)
	}
	// normal state with empty old password must not pass
	if got := evaluateCredentialUpdate(normal, "", string(hash), "", "NewPassw0rd"); got != errcode.AUTH_INVALID_CREDENTIALS {
		t.Errorf("normal empty old: code=%q, want AUTH_INVALID_CREDENTIALS", got)
	}
}

// Review M2a: the reset endpoint's permission split — an admin reissues an
// initial password for anyone; a non-admin may only reset their OWN password
// through the self path; resetting someone else is denied.
func TestResolveResetPath(t *testing.T) {
	cases := []struct {
		name             string
		meID, targetID   int64
		meAdmin          bool
		want             string
	}{
		{"admin reissues for other", 1, 2, true, "admin"},
		{"admin reissues for self", 1, 1, true, "admin"},
		{"member resets own", 2, 2, false, "self"},
		{"member resets other", 1, 2, false, "denied"},
	}
	for _, tc := range cases {
		if got := resolveResetPath(tc.meID, tc.meAdmin, tc.targetID); got != tc.want {
			t.Errorf("%s: resolveResetPath=%q, want %q", tc.name, got, tc.want)
		}
	}
}

// TestUserWithGroupsNoLeak pins the list serialization: credential_state exposed,
// the plaintext stash never present (spec §5.3).
func TestUserWithGroupsNoLeak(t *testing.T) {
	row := store.UserWithGroups{User: model.User{Email: "a@x.io", InitialPassword: "secret-y", CredentialState: model.CredentialStateInit}, Groups: "product"}
	b, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if strings.Contains(s, "secret-y") {
		t.Fatalf("initial password leaked in list row: %s", s)
	}
	if !strings.Contains(s, `"credential_state":"init"`) || !strings.Contains(s, `"groups":"product"`) {
		t.Fatalf("credential_state/groups missing from list row: %s", s)
	}
}
