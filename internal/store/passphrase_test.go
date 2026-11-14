// passphrase_test.go: unit tests for the server-side initial password generator
// and the user-chosen password policy (member onboarding spec §5.2/§6.3).
package store

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"sentia/internal/model"
)

func TestWordlistIntegrity(t *testing.T) {
	if len(wordlist) != 2048 {
		t.Fatalf("wordlist must contain exactly 2048 words, got %d", len(wordlist))
	}
	seen := make(map[string]bool, len(wordlist))
	pattern := regexp.MustCompile(`^[a-z]{3,8}$`)
	for _, w := range wordlist {
		if seen[w] {
			t.Fatalf("duplicate word in wordlist: %q", w)
		}
		seen[w] = true
		if !pattern.MatchString(w) {
			t.Fatalf("word %q does not match ^[a-z]{3,8}$", w)
		}
	}
}

func TestGeneratePassphraseFormat(t *testing.T) {
	p1, err := GeneratePassphrase()
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(p1, "-")
	if len(parts) != 5 {
		t.Fatalf("passphrase must be 5 dash-joined words, got %d parts in %q", len(parts), p1)
	}
	known := make(map[string]bool, len(wordlist))
	for _, w := range wordlist {
		known[w] = true
	}
	for _, p := range parts {
		if !known[p] {
			t.Fatalf("passphrase word %q is not in the wordlist", p)
		}
	}
	p2, err := GeneratePassphrase()
	if err != nil {
		t.Fatal(err)
	}
	if p1 == p2 {
		t.Fatalf("two generated passphrases must differ, got %q twice", p1)
	}
}

func TestPasswordMeetsPolicy(t *testing.T) {
	cases := []struct {
		name string
		pw   string
		want bool
	}{
		{"valid mixed", "Abcdefg1", true},
		{"no uppercase", "abcdefg1", false},
		{"no lowercase", "ABCDEFG1", false},
		{"no digit", "Abcdefgh", false},
		{"too short", "Ab1", false},
		{"empty", "", false},
	}
	for _, tc := range cases {
		if got := PasswordMeetsPolicy(tc.pw); got != tc.want {
			t.Errorf("%s: PasswordMeetsPolicy(%q) = %v, want %v", tc.name, tc.pw, got, tc.want)
		}
	}
}

// TestUserCredentialJSONHiding pins the serialization contract: credential_state is exposed,
// the plaintext initial-password stash must never leak through JSON (spec §5.3/§6.1).
func TestUserCredentialJSONHiding(t *testing.T) {
	b, err := json.Marshal(model.User{InitialPassword: "secret-x", CredentialState: model.CredentialStateInit})
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if strings.Contains(s, "secret-x") {
		t.Fatalf("initial password leaked through JSON: %s", s)
	}
	if !strings.Contains(s, `"credential_state":"init"`) {
		t.Fatalf("credential_state missing from JSON: %s", s)
	}
}
