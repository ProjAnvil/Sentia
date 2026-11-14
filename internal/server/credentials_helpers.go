// credentials_helpers.go: pure decision helpers for the credential endpoints
// (member onboarding spec §6.2/§6.3). Kept free of fiber context so the test
// binary can exercise them directly (see agent_shard_test.go header note).
package server

import (
	"golang.org/x/crypto/bcrypt"

	"sentia/internal/errcode"
	"sentia/internal/model"
	"sentia/internal/store"
)

// resolveCreatePassword applies the single-generation-path rule (spec §5.2):
// generate=true makes the server the only generator and ignores any manual
// body password; a manual password must satisfy the user-chosen policy.
// Returns the password, whether it was server-generated, and an error code
// ("" when acceptable).
func resolveCreatePassword(bodyPassword string, generate bool) (string, bool, errcode.Code) {
	if generate {
		pw, err := store.GeneratePassphrase()
		if err != nil {
			return "", false, errcode.INTERNAL_ERROR
		}
		return pw, true, ""
	}
	if !store.PasswordMeetsPolicy(bodyPassword) {
		return "", false, errcode.USER_PASSWORD_TOO_WEAK
	}
	return bodyPassword, false, ""
}

// resolveResetPath decides the reset endpoint's branch (review M2a):
// "admin" — an admin reissues an initial password for anyone (stashed, init);
// "self"  — a non-admin may reset only their OWN password (normal, no stash);
// "denied" — a non-admin resetting someone else.
func resolveResetPath(meID int64, meAdmin bool, targetID int64) string {
	if meAdmin {
		return "admin"
	}
	if meID == targetID {
		return "self"
	}
	return "denied"
}

// evaluateCredentialUpdate validates a self-service credential update
// (POST /api/users/me/credentials, spec §6.2). In the init state the old
// password is waived — the session was just established with it — but the new
// password must differ from the stashed initial one. In the normal state the
// old password is required and must verify. Returns "" when the update may
// proceed.
func evaluateCredentialUpdate(state, initialPassword, oldPasswordHash, bodyOld, bodyNew string) errcode.Code {
	if !store.PasswordMeetsPolicy(bodyNew) {
		return errcode.USER_PASSWORD_TOO_WEAK
	}
	if state == model.CredentialStateInit {
		if initialPassword != "" && bodyNew == initialPassword {
			return errcode.USER_PASSWORD_TOO_WEAK
		}
		return ""
	}
	if bcrypt.CompareHashAndPassword([]byte(oldPasswordHash), []byte(bodyOld)) != nil {
		return errcode.AUTH_INVALID_CREDENTIALS
	}
	return ""
}
