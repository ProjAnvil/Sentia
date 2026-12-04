//go:build darwin

package daemonctl

import (
	"bytes"
	"encoding/binary"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

func processMatches(pid int, executable string, startedAt time.Time) bool {
	if pid <= 0 || executable == "" {
		return false
	}
	raw, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil {
		return false
	}
	if len(raw) < 4 {
		return false
	}
	argc := int(binary.NativeEndian.Uint32(raw[:4]))
	if argc <= 0 {
		return false
	}
	fields := bytes.Split(raw[4:], []byte{0})
	if len(fields) == 0 {
		return false
	}
	args := make([]string, 0, min(argc, len(fields)))
	for _, field := range fields {
		s := string(field)
		if s == "" {
			continue
		}
		args = append(args, s)
		if len(args) == argc {
			break
		}
	}
	if len(args) == 0 {
		return false
	}
	want, err := filepath.EvalSymlinks(executable)
	if err != nil {
		want = executable
	}
	got := args[0]
	if resolved, err := filepath.EvalSymlinks(got); err == nil {
		got = resolved
	}
	if got != want {
		return false
	}
	if startedAt.IsZero() {
		return true
	}
	info, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return false
	}
	actual := time.Unix(info.Proc.P_starttime.Sec, int64(info.Proc.P_starttime.Usec)*1000)
	delta := actual.Sub(startedAt)
	if delta < 0 {
		delta = -delta
	}
	return delta <= startTolerance
}
