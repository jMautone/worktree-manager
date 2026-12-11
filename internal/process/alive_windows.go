package process

import "golang.org/x/sys/windows"

// stillActive is the exit code GetExitCodeProcess reports while the
// process runs (STILL_ACTIVE).
const stillActive = 259

// Alive reports whether a process with pid exists: it can be opened and
// has not exited.
func Alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		// A process that exists but denies even this query is alive.
		return err == windows.ERROR_ACCESS_DENIED
	}
	defer windows.CloseHandle(h)
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil {
		return false
	}
	return code == stillActive
}
