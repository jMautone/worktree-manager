package cli_test

import (
	"runtime"
	"strings"
	"testing"
)

// Scenario "Program installed as a batch file (Windows)" of agents: cmd.exe
// finds fakeagent.cmd by its name, as npm installs agents, and an argument
// with a space and an & reaches it as one.
func TestCreateAgentInstalledAsABatchFile(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows only")
	}
	h := newHarness(t)
	cloneRepo(h)
	bin := h.sb.Path("bin")
	h.sb.WriteFile(bin+`\fakeagent.cmd`, "@echo off\r\necho started\r\necho [%1] [%2]\r\n")
	h.sb.Setenv("PATH", bin+";"+h.sb.Getenv("PATH"))
	h.agentConfig("fake", []string{"fakeagent", "a b & c"})

	r := h.run("create", "feat", "--agent=fake", "--no-cd")
	r.mustCode(t, 0)
	mustContain(t, "stdout", r.stdout, "started\r\n", `["a b & c"] []`)
	if strings.Contains(r.stderr, "not recognized") {
		t.Errorf("stderr = %q", r.stderr)
	}
}
