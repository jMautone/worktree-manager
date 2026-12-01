package cli_test

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

// Budget run out (Windows): when git status takes longer than the budget,
// the line ends with … and the git.exe that wt started is no longer
// running: ending the read terminates it.
func TestStatuslineBudgetRunOutWindows(t *testing.T) {
	h := newHarness(t)
	_, feat := stateRepo(h)
	h.cwd = feat
	slowStatus(h, feat)

	if got := line(t, h.statusline("--timeout", "300ms")); !strings.HasSuffix(got, " …") {
		t.Errorf("line %q, want it to end with …", got)
	}
	filter := "ParentProcessId=" + strconv.Itoa(os.Getpid()) + " and Name='git.exe'"
	out, err := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command",
		"(Get-CimInstance Win32_Process -Filter \""+filter+"\" | Measure-Object).Count").Output()
	if err != nil {
		t.Fatalf("listing child processes: %v", err)
	}
	if n := strings.TrimSpace(string(out)); n != "0" {
		t.Errorf("%s git.exe processes started by the test are still running", n)
	}
}
