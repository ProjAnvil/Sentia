package kb

import (
	"testing"
)

// TestValidateConfigValuesAllowsClearingOverride pins the editor contract: an
// empty value removes a project override in the store, so it must not be sent
// through the engine's type/range validator as if it were a live setting.
func TestValidateConfigValuesAllowsClearingOverride(t *testing.T) {
	if issues := ValidateConfigValues(map[string]string{"top_k": ""}); len(issues) != 0 {
		t.Fatalf("clearing top_k = %+v, want no validation issues", issues)
	}
	if issues := ValidateConfigValues(map[string]string{"top_k": "", "language": "zh"}); len(issues) != 0 {
		t.Fatalf("clearing one key alongside a valid write = %+v, want no validation issues", issues)
	}
	if issues := ValidateConfigValues(map[string]string{"top_k": "abc"}); len(issues) == 0 {
		t.Fatal("an invalid live value must still be rejected")
	}
}
