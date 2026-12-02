package launch

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Run with real programs: sh scripts, so these run on macOS and Linux.
// Windows is covered by the tests of internal/cli that run only there.

func skipOnWindows(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("sh scripts")
	}
}

func script(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func waitFor(t *testing.T, path, want string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		b, _ := os.ReadFile(path)
		if strings.Contains(string(b), want) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s has %q, want %q", path, b, want)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestRunDetached(t *testing.T) {
	skipOnWindows(t)
	dir := t.TempDir()
	prog := script(t, dir, "slow", "echo hello; pwd; sleep 5\n")
	log := filepath.Join(dir, "logs", "feat", "launch.log")
	a, err := Plan(Request{Launcher: Launcher{Name: "slow", Command: []string{prog, "{argv}"}}, Values: map[string]string{}, Log: log, Env: Env{GOOS: runtime.GOOS}})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := Run(a, dir, os.Environ(), &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 5*time.Second {
		t.Errorf("Run waited %v", time.Since(start))
	}
	waitFor(t, log, "hello")
	waitFor(t, log, dir)
}

func TestRunPlugin(t *testing.T) {
	skipOnWindows(t)
	dir := t.TempDir()
	out := filepath.Join(dir, "doc.json")
	script(t, dir, "wt-launch-rec", "cat > '"+out+"'; echo plugin says hi\n")
	script(t, dir, "wt-launch-bad", "exit 3\n")
	env := append(os.Environ(), "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	a, _ := Plan(Request{Launcher: Launcher{Name: "r", Plugin: "rec"}, Values: map[string]string{"path": dir}, Argv: []string{"x"}, Env: Env{GOOS: runtime.GOOS}})
	var stderr bytes.Buffer
	if err := Run(a, dir, env, &stderr); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(out)
	if !strings.Contains(string(b), `"schema":"wt.launch.v1"`) || !strings.Contains(stderr.String(), "plugin says hi") {
		t.Errorf("doc %s, stderr %q", b, stderr.String())
	}

	a, _ = Plan(Request{Launcher: Launcher{Name: "b", Plugin: "bad"}, Values: map[string]string{}, Env: Env{GOOS: runtime.GOOS}})
	err := Run(a, dir, env, &stderr)
	var le *Error
	if !errors.As(err, &le) || !strings.Contains(le.Msg, "b") || !strings.Contains(le.Msg, "3") {
		t.Errorf("failing plugin: %v", err)
	}
}

func TestRunPresetWritesFiles(t *testing.T) {
	skipOnWindows(t)
	dir := t.TempDir()
	a := Action{Launcher: "p", Kind: Preset, Preset: "terminal",
		Files: []File{{Path: filepath.Join(dir, "sub", "x.command"), Content: "hi\n", Mode: 0o700}},
		Line:  "true"}
	if err := Run(a, dir, os.Environ(), &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(a.Files[0].Path)
	if err != nil || st.Mode().Perm() != 0o700 {
		t.Errorf("file: %v, %v", st, err)
	}
	a.Line = "exit 4"
	if err := Run(a, dir, os.Environ(), &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "exit code 4") {
		t.Errorf("failing opener: %v", err)
	}
}
