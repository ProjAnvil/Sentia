//go:build linux

package daemonctl

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func processMatches(pid int, executable string, startedAt time.Time) bool {
	if pid <= 0 || executable == "" {
		return false
	}
	got, err := os.Readlink(filepath.Join("/proc", strconv.Itoa(pid), "exe"))
	if err != nil {
		return false
	}
	want, err := filepath.EvalSymlinks(executable)
	if err != nil {
		want = executable
	}
	if got != want {
		return false
	}
	if startedAt.IsZero() {
		return true
	}
	raw, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
	if err != nil {
		return false
	}
	stat := string(raw)
	end := strings.LastIndex(stat, ")")
	if end < 0 || end+2 >= len(stat) {
		return false
	}
	fields := strings.Fields(stat[end+2:])
	if len(fields) < 20 {
		return false
	}
	ticks, err := strconv.ParseInt(fields[19], 10, 64)
	if err != nil {
		return false
	}
	bootRaw, err := os.ReadFile("/proc/stat")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(bootRaw), "\n") {
		if !strings.HasPrefix(line, "btime ") {
			continue
		}
		btime, err := strconv.ParseInt(strings.TrimSpace(strings.TrimPrefix(line, "btime ")), 10, 64)
		if err != nil {
			return false
		}
		actual := time.Unix(btime, 0).Add(time.Duration(ticks) * 10 * time.Millisecond)
		delta := actual.Sub(startedAt)
		if delta < 0 {
			delta = -delta
		}
		return delta <= startTolerance
	}
	return false
}
