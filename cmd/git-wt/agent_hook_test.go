package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jMautone/worktree-manager/internal/testutil"
)

// The line an agent runs, "git-wt agent hook claude stop", through the
// shell the agent uses and with git-wt found on the PATH: scenario "Prompt
// in a worktree" of agent-integrations with a real process, sh -c on macOS
// and Linux and cmd /c on Windows.
func TestAgentHookThroughAShell(t *testing.T) {
	sb := testutil.New(t)
	repo := sb.Path("repo")
	sb.InitRepo(repo)
	feat := sb.Path("repo.worktrees", "feat")
	sb.AddWorktree(repo, feat, "feat")
	sb.Setenv("PATH", binDir+string(os.PathListSeparator)+sb.Getenv("PATH"))

	line := "git-wt agent hook claude stop"
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd.exe", "/d", "/c", line)
	} else {
		cmd = exec.Command("sh", "-c", line)
	}
	cmd.Dir = feat
	cmd.Env = sb.Environ()
	cmd.Stdin = strings.NewReader(`{"session_id": "abc", "cwd": ` + quoteJSON(feat) + `}`)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("%v\nstderr: %s", err, stderr.String())
	}
	if stdout.Len() != 0 || stderr.Len() != 0 {
		t.Errorf("stdout %q, stderr %q", stdout.String(), stderr.String())
	}
	r := wt(t, sb, feat, "mark", "@")
	if r.code != 0 || strings.TrimSpace(r.stdout) != "💬" {
		t.Errorf("marker %q, exit %d, stderr %s", r.stdout, r.code, r.stderr)
	}
	rec, err := os.ReadFile(filepath.Join(repo, ".git", "wt", "sessions", "feat", "session.toml"))
	if err != nil || !strings.Contains(string(rec), "resume_ref = 'abc'") {
		t.Errorf("record %s, %v", rec, err)
	}
}

func quoteJSON(s string) string {
	return `"` + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `"`, `\"`) + `"`
}
