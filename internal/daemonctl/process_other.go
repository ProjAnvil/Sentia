//go:build !darwin && !linux && !windows

package daemonctl

import "time"

// Other Unix targets have no verified process identity check. Refuse to treat
// a PID as managed there instead of risking termination of an unrelated process.
func processMatches(pid int, executable string, startedAt time.Time) bool {
	return false
}
