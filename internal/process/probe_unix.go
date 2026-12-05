//go:build !windows

package process

import (
	"os/exec"
	"syscall"
)

// probeGroup starts the probe in a process group of its own, and stops it
// by killing the whole group: a wrapper script's node dies with it.
func probeGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
