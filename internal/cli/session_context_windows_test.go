package cli_test

import (
	"os"
	"runtime"
	"strings"
	"testing"
)

// The editor of "wt session edit" on Windows runs through cmd.exe: a batch
// file on the PATH starts by its name, and the copy's path reaches it as one
// argument even with a space in it.
func TestSessionEditWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows only")
	}
	h := newHarness(t)
	repo, _ := markRepo(h)
	tmp := h.sb.Path("temp with space")
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMP", tmp)
	t.Setenv("TEMP", tmp)
	bin := h.sb.Path("bin")
	h.sb.WriteFile(bin+`\fakeeditor.cmd`, "@echo off\r\n(echo ## Goal& echo Fix it.& echo ## Next step& echo - ship it)> %1\r\n")
	h.sb.Setenv("PATH", bin+";"+h.sb.Getenv("PATH"))
	h.sb.Setenv("GIT_EDITOR", "fakeeditor")
	h.stdinTTY, h.tty = true, true

	r := h.run("session", "edit", "feat")
	r.mustCode(t, 0)
	if !strings.HasPrefix(r.stdout, "updated context ") {
		t.Errorf("stdout %q", r.stdout)
	}
	data, err := os.ReadFile(contextPath(repo, "feat"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "Fix it.") {
		t.Errorf("context %q", data)
	}
	h.stdoutIs(nil, "session", "note", "feat")
	r = h.run("session", "show", "feat")
	r.mustCode(t, 0)
	if !strings.Contains(r.stdout, "\nnext      ship it\n") {
		t.Errorf("stdout:\n%s", r.stdout)
	}
	entries, _ := os.ReadDir(tmp)
	if len(entries) != 0 {
		t.Errorf("temporary copy left: %v", entries)
	}
}
