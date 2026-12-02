package cli_test

import (
	"strings"
	"testing"
)

// wt resume runs the resume of an agent installed as a batch file, as npm
// installs agents: cmd.exe finds fakeagent.cmd by its name, and wt exits
// with its exit code.
func TestResumeAgentInstalledAsABatchFile(t *testing.T) {
	h := newHarness(t)
	repo, _, _ := resumeRepo(h)
	bin := h.sb.Path("bin")
	h.sb.WriteFile(bin+`\fakeagent.cmd`, "@echo off\r\necho resumed [%1]\r\nexit /b 3\r\n")
	h.sb.Setenv("PATH", bin+";"+h.sb.Getenv("PATH"))
	h.userConfig("[agents.fake]\ncommand = [\"fakeagent\"]\nresume = [\"fakeagent\", \"--continue\"]\n")
	h.sb.WriteFile(recordPath(repo, "feat"), "schema = \"wt.session.v1\"\nagent = \"fake\"\n")

	r := h.run("resume", "feat")
	r.mustCode(t, 3)
	mustContain(t, "stdout", r.stdout, "resumed [--continue]")
	if strings.Contains(r.stderr, "not recognized") {
		t.Errorf("stderr = %q", r.stderr)
	}
}
