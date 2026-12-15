//go:build !windows

package process

import (
	"errors"
	"syscall"
)

// Alive reports whether a process with pid exists: it can be signalled, or
// it exists and wt may not signal it. Signal 0 checks without sending.
func Alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
