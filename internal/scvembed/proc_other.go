//go:build !unix

package scvembed

// Non-unix builds have no process-group juggling to guard: the engine's
// SetProcessGroup is itself unix-only, so the baseline/restore pair is a
// no-op keeping the Runner portable.
func currentPgid() int { return 0 }

func restorePgid(pgid int) error { return nil }
