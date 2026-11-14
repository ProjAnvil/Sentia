// passphrase.go: server-side initial password generation and the user-chosen
// password policy (member onboarding spec §5.2/§6.3, decided 2026-11-14).
//
// The backend is the ONLY generation path: a 2048-word embedded list (BIP-39
// English) is sampled with crypto/rand — 5 words joined with "-", e.g.
// "harbor-mango-quiet-linen-paper" (~55 bits). The mnemonic form trades
// entropy for readability during offline hand-off; the forced first-login
// change (credential_state=init cannot be skipped) is the compensating
// control. PasswordMeetsPolicy constrains user-chosen passwords only and is
// deliberately independent of the generator.
package store

import (
	"crypto/rand"
	"embed"
	"math/big"
	"strings"
	"unicode"
	"unicode/utf8"
)

//go:embed wordlist.txt
var wordlistFS embed.FS

var wordlist []string

func init() {
	raw, err := wordlistFS.ReadFile("wordlist.txt")
	if err != nil {
		panic("store: embedded wordlist.txt missing: " + err.Error())
	}
	wordlist = strings.Fields(string(raw))
}

// GeneratePassphrase returns a 5-word mnemonic-style initial password such as
// "harbor-mango-quiet-linen-paper". Each user gets an independent draw; words
// are never reused across users by design (spec §5.2).
func GeneratePassphrase() (string, error) {
	words := make([]string, 5)
	for i := range words {
		idx, err := rand.Int(rand.Reader, big.NewInt(int64(len(wordlist))))
		if err != nil {
			return "", err
		}
		words[i] = wordlist[idx.Int64()]
	}
	return strings.Join(words, "-"), nil
}

// PasswordMeetsPolicy reports whether a user-chosen password satisfies the
// policy: at least 8 characters containing an uppercase letter, a lowercase
// letter and a digit (spec §6.3). Server-generated passphrases are exempt —
// this rule guards the manual paths (invite modal advanced input, first-login
// self-set, admin manual reset).
func PasswordMeetsPolicy(pw string) bool {
	if utf8.RuneCountInString(pw) < 8 {
		return false
	}
	var hasUpper, hasLower, hasDigit bool
	for _, r := range pw {
		switch {
		case unicode.IsUpper(r):
			hasUpper = true
		case unicode.IsLower(r):
			hasLower = true
		case unicode.IsDigit(r):
			hasDigit = true
		}
	}
	return hasUpper && hasLower && hasDigit
}
