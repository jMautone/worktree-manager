package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// Scenario "Not a terminal" of dashboard: the binary with stdin and stdout
// that are not a terminal.
func TestDashWithoutATerminal(t *testing.T) {
	sb, repo, _ := hookRepo(t)
	r := wt(t, sb, repo, "dash")
	if r.code != 2 || r.stdout != "" || !strings.Contains(r.stderr, "terminal") {
		t.Errorf("exit %d\nstdout: %q\nstderr: %q", r.code, r.stdout, r.stderr)
	}
}

// waitArgv is an agent's command that waits until the file at path
// exists.
func waitArgv(path string) []string {
	if runtime.GOOS == "windows" {
		return []string{"powershell", "-NoProfile", "-Command", "while (-not (Test-Path '" + path + "')) {{ Start-Sleep -Milliseconds 50 }}"}
	}
	return []string{"sh", "-c", "while [ ! -f '" + path + "' ]; do sleep 0.05; done"}
}

// runOf is the run of the worktree feat in wt list --json, nil for none.
func runOf(t *testing.T, r result) map[string]any {
	t.Helper()
	if r.code != 0 {
		t.Fatalf("wt list --json: exit %d\nstderr: %s", r.code, r.stderr)
	}
	var doc struct {
		Worktrees []map[string]any `json:"worktrees"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
		t.Fatalf("wt list --json: %v\n%s", err, r.stdout)
	}
	for _, w := range doc.Worktrees {
		if w["name"] == "feat" {
			run, _ := w["run"].(map[string]any)
			return run
		}
	}
	t.Fatalf("no feat in wt list --json:\n%s", r.stdout)
	return nil
}

// The run file of a real agent: written while it runs, seen alive by wt
// list --json, and removed when it ends.
func TestRunFileOfARealAgent(t *testing.T) {
	sb, repo, feat := hookRepo(t)
	release := sb.Path("release.txt")
	quoted := make([]string, 0, 4)
	for _, a := range waitArgv(release) {
		quoted = append(quoted, strconv.Quote(a))
	}
	userConfig(t, sb, "[agents.waiter]\ncommand = ["+strings.Join(quoted, ", ")+"]\n")
	directive := sb.Path("directive.txt")
	sb.WriteFile(directive, "")
	sb.Setenv("WT_DIRECTIVE_CD_FILE", directive)

	cmd := exec.Command(filepath.Join(binDir, exeName()), "resume", "feat", "--agent=waiter")
	cmd.Dir = repo
	cmd.Env = sb.Environ()
	var stderr strings.Builder
	cmd.Stderr = &stderr
	defer func() {
		if t.Failed() {
			t.Logf("wt resume stderr: %s", stderr.String())
		}
	}()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	defer func() {
		os.WriteFile(release, nil, 0o644)
		<-done
	}()

	runFile := filepath.Join(repo, ".git", "wt", "sessions", "feat", "run.toml")
	waitFor(t, "the run file", func() bool { _, err := os.Stat(runFile); return err == nil })
	run := runOf(t, wt(t, sb, feat, "list", "--json"))
	if run == nil || run["agent"] != "waiter" || run["alive"] != true || run["pid"] == nil {
		t.Errorf("run while the agent runs: %v", run)
	}

	if err := os.WriteFile(release, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Errorf("wt resume: %v", err)
	}
	done <- nil
	if _, err := os.Stat(runFile); !os.IsNotExist(err) {
		t.Errorf("the run file is still there: %v", err)
	}
	if run := runOf(t, wt(t, sb, feat, "list", "--json")); run != nil {
		t.Errorf("run after the agent ended: %v", run)
	}
}
