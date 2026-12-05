package cli_test

import (
	"runtime"
	"testing"
)

// Scenarios "Without the function (Windows)" and "Agents in use" of doctor
// with the real GOOS of Windows: the hint names the pwsh profile, and an
// agent whose program only exists as fakeagent.cmd is found through PATHEXT,
// as cmd.exe would find it.
func TestDoctorOnWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows only")
	}
	t.Run("without the function", func(t *testing.T) {
		h := newHarness(t)
		r := h.run("doctor")
		mustHaveLine(t, r.stdout, "shell", "warning", "function")
		mustHaveLine(t, r.stdout, "shell", "hint:", "Invoke-Expression (& git-wt shell init pwsh | Out-String)", "$PROFILE")
	})
	t.Run("agent installed as a batch file", func(t *testing.T) {
		h := newHarness(t)
		bin := h.sb.Path("bin")
		h.sb.WriteFile(bin+`\fakeagent.cmd`, "@echo off\r\necho fakeagent 2.0.1\r\n")
		h.sb.Setenv("PATH", bin+";"+h.sb.Getenv("PATH"))
		h.userConfig("agent = \"fake\"\n[agents.fake]\ncommand = [\"fakeagent\"]\ndetect = [\"fakeagent\", \"--version\"]\n")
		r := h.run("doctor")
		mustHaveLine(t, r.stdout, "agents", "ok", "fake", "fakeagent 2.0.1")
	})
}
