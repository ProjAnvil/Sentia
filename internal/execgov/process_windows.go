//go:build windows

package execgov

import (
	"os/exec"
	"time"
)

func configureCommandProcess(*exec.Cmd) {}

func terminateProcessGroup(cmd *exec.Cmd, _ time.Duration, _ <-chan struct{}) error {
	if cmd == nil || cmd.Process == nil {
		return nil
	}
	return cmd.Process.Kill()
}
