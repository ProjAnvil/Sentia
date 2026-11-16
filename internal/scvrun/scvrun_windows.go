//go:build windows

package scvrun

import "os/exec"

// lockHeld is the Windows degrade of the orphan-run probe: always false.
// flock is a unix primitive with no direct Windows analog, and the engine
// that takes the lock is itself unix-only, so there is nothing the probe
// could authoritatively observe. False is the safe/neutral answer for the
// only consumer (GET /repos/:id/scan/progress, server.handleScanProgress):
// the endpoint reports idle instead of a phantom running state — an orphan
// engine run after a Sentia restart is simply not detectable on Windows
// (best-effort by design).
func lockHeld(string) bool { return false }

// ownRunGroup is a no-op on Windows: there is no process group to own and
// no group signal to send. The scv binary runs as a direct child of this
// process, which is exactly what terminateRun below assumes.
func ownRunGroup(*exec.Cmd) {}

// terminateRun kills the child directly (Process.Kill -> TerminateProcess).
// There is no group to SIGTERM — the scv binary is a direct child, so no
// grandchild can be orphaned by skipping the group kill. WaitDelay
// semantics are preserved unchanged: cmd.Cancel returning makes the exec
// package give up on the process's own IO first, and WaitDelay still
// bounds the pipe wait; with Kill the process is already dead, the delay
// only covers the unwind of the stream readers.
func terminateRun(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	return cmd.Process.Kill()
}
