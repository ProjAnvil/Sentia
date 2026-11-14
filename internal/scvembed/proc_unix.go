//go:build unix

package scvembed

import "syscall"

// currentPgid reports the calling process's process-group id — the
// baseline captured at Runner construction, before any in-process engine
// run moves the host into its own group (the engine's run pipeline calls
// SetProcessGroup unconditionally; see ADR-4 in the scv-agent-docgen
// spec for the residual-risk discussion).
func currentPgid() int { return syscall.Getpgrp() }

// restorePgid moves the calling process back into the recorded group.
// Best-effort by design: the original leader may be gone by restore
// time, and that must not fail the scan that just completed.
func restorePgid(pgid int) error { return syscall.Setpgid(0, pgid) }
