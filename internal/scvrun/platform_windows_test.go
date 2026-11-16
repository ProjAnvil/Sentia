//go:build windows

// Windows-surface tests for the scvrun platform split (2026-11-16
// cross-platform hardening). They pin the degrade semantics of the three
// windows seams: lockHeld is a constant false (the orphan-run probe is
// unix-only flock), ownRunGroup leaves SysProcAttr untouched (no group),
// and terminateRun kills the direct child (nil process -> no-op). These
// compile under GOOS=windows (`go test -c` / `go vet`); they cannot be
// executed from a darwin host, so CI on a Windows runner owns the run.

package scvrun

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestLockHeldAlwaysFalse pins the neutral answer: with no lock file, and
// with a leftover lock file on disk, the probe reports false so the only
// consumer (GET /repos/:id/scan/progress) answers idle — never a phantom
// running state an undetectable orphan would otherwise cause.
func TestLockHeldAlwaysFalse(t *testing.T) {
	r := &Runner{Home: t.TempDir()}
	if r.LockHeld("r1") {
		t.Fatal("never-scanned project (no lock file): LockHeld must be false")
	}
	dir := filepath.Join(r.Home, "analysis", "r1")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".scv-lock"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if r.LockHeld("r1") {
		t.Fatal("lock file present but unprobeable on windows: LockHeld must stay false")
	}
}

// TestOwnRunGroupNoop pins that the Windows build attaches no SysProcAttr:
// the scv binary is a plain direct child.
func TestOwnRunGroupNoop(t *testing.T) {
	cmd := &exec.Cmd{}
	ownRunGroup(cmd)
	if cmd.SysProcAttr != nil {
		t.Fatal("ownRunGroup must leave SysProcAttr nil on windows")
	}
}

// TestTerminateRunNilProcess pins the pre-Start guard of the direct-kill
// path: Cancel firing before Start must be a harmless no-op.
func TestTerminateRunNilProcess(t *testing.T) {
	if err := terminateRun(&exec.Cmd{}); err != nil {
		t.Fatalf("terminateRun without a process = %v, want nil", err)
	}
}
