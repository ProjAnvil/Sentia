//go:build unix

package scvembed

import (
	"syscall"
	"testing"
)

// TestRestorePgid pins ADR-4's guard: after the engine's pipeline moves
// this process into its own group (Setpgid(0,0) — simulated here), the
// recorded baseline restores the original membership.
func TestRestorePgid(t *testing.T) {
	base := currentPgid()
	if err := syscall.Setpgid(0, 0); err != nil {
		t.Skipf("cannot isolate process group for the test: %v", err)
	}
	defer func() { _ = restorePgid(base) }() // safety net for Fatalf paths
	if err := restorePgid(base); err != nil {
		t.Fatalf("restorePgid: %v", err)
	}
	if got := currentPgid(); got != base {
		t.Fatalf("pgid = %d, want baseline %d", got, base)
	}
}
