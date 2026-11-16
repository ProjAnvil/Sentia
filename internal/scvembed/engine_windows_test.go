//go:build windows

// Windows-surface tests for the scvembed platform split (2026-11-16
// cross-platform hardening): the in-process engine cannot exist on
// Windows, so Active is a constant false even with a model and runtime
// in place, and a direct Run degrades with the scvrun unavailability
// sentinel instead of touching a unix-only engine. Compiles under
// GOOS=windows (`go test -c` / `go vet`); execution belongs to a Windows
// CI runner.

package scvembed

import (
	"context"
	"errors"
	"testing"

	"sentia/internal/scvrun"
)

// TestWindowsAgentModeInactive: model configured + runtime present would
// be Active on unix; on Windows the path is compile-time off.
func TestWindowsAgentModeInactive(t *testing.T) {
	r := New(Deps{Home: runtimeHome(t), NewModel: okModel()})
	if r.Active() {
		t.Fatal("agent mode must be inactive on windows (engine module is unix-only)")
	}
}

// TestWindowsRunRefuses: the default start seam degrades with
// ErrUnavailable; the defensive backstop never reaches a unix syscall.
func TestWindowsRunRefuses(t *testing.T) {
	r := New(Deps{Home: runtimeHome(t), NewModel: okModel()})
	_, err := r.Run(context.Background(), "/src", "r1", false, "zh", nil)
	if !errors.Is(err, scvrun.ErrUnavailable) {
		t.Fatalf("Run err = %v, want ErrUnavailable", err)
	}
}
