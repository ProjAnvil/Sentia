//go:build !windows

package scvrun

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

// lockHeld is the unix orphan-run probe: a non-blocking exclusive flock
// on the engine's per-analysis-dir lock file (the exact file the engine's
// AcquireRepoLock flocks, engine/internal/run/lock.go). A missing lock
// file or any open error means not held. The probe never creates the
// file and never blocks: acquire succeeds -> release immediately ->
// false; EWOULDBLOCK -> true.
func lockHeld(path string) bool {
	f, err := os.OpenFile(path, os.O_RDWR, 0o644)
	if err != nil {
		return false
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return errors.Is(err, syscall.EWOULDBLOCK)
	}
	// We hold it ourselves: release before the deferred close runs so a
	// concurrent engine spawn cannot race a lingering probe lock. Closing
	// alone would also drop it; both are best-effort by design.
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return false
}

// ownRunGroup puts the scv subprocess in its own process group: signal
// scv + its perceive subtree together on timeout/cancel.
func ownRunGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// terminateRun SIGTERMs the run's whole process group (negative pid): the
// engine relays an orderly unwind and records CANCELLED; a stuck unwind is
// then SIGKILLed by the exec package's WaitDelay handling.
func terminateRun(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
}
