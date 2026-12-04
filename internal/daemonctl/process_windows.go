//go:build windows

package daemonctl

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func prepareDetached(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.DETACHED_PROCESS,
	}
}

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	handle, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return false
	}
	defer func() { _ = windows.CloseHandle(handle) }()
	event, err := windows.WaitForSingleObject(handle, 0)
	return err == nil && event == uint32(windows.WAIT_TIMEOUT)
}

func processMatches(pid int, executable string, startedAt time.Time) bool {
	if pid <= 0 || executable == "" {
		return false
	}
	handle, err := windows.OpenProcess(
		windows.PROCESS_QUERY_INFORMATION|windows.PROCESS_VM_READ, false, uint32(pid))
	if err != nil {
		return false
	}
	defer func() { _ = windows.CloseHandle(handle) }()

	var module windows.Handle
	var needed uint32
	if err := windows.EnumProcessModules(handle, &module, uint32(unsafe.Sizeof(module)), &needed); err != nil {
		return false
	}
	buf := make([]uint16, windows.MAX_PATH)
	if err := windows.GetModuleFileNameEx(handle, module, &buf[0], uint32(len(buf))); err != nil {
		return false
	}
	got := windows.UTF16ToString(buf)
	want, err := filepath.Abs(executable)
	if err != nil {
		want = executable
	}
	if !strings.EqualFold(got, want) {
		return false
	}
	if startedAt.IsZero() {
		return true
	}
	var creation, exitTime, kernelTime, userTime windows.Filetime
	if err := windows.GetProcessTimes(handle, &creation, &exitTime, &kernelTime, &userTime); err != nil {
		return false
	}
	actual := time.Unix(0, creation.Nanoseconds())
	delta := actual.Sub(startedAt)
	if delta < 0 {
		delta = -delta
	}
	return delta <= startTolerance
}

func terminateProcess(pid int, force bool) error {
	if pid <= 0 {
		return errors.New("invalid daemon PID")
	}
	process, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return process.Kill()
}
