package cli_test

import (
	"os"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/jMautone/worktree-manager/internal/testutil"
)

// recorder writes an executable sh script at <sandbox>/bin/<name> that
// writes its arguments, one per line, then its working directory, to out,
// and exits with code. It returns the script's path.
func (h *harness) recorder(name, out string, code int) string {
	h.t.Helper()
	if runtime.GOOS == "windows" {
		h.t.Skip("the recorder is an sh script; Windows has its own tests")
	}
	p := h.sb.Path("bin", name)
	h.sb.WriteFile(p, "#!/bin/sh\nprintf '%s\\n' \"$@\" > '"+out+"'\npwd >> '"+out+"'\nexit "+strconv.Itoa(code)+"\n")
	if err := os.Chmod(p, 0o755); err != nil {
		h.t.Fatal(err)
	}
	return p
}

// lines are the lines of the file at path, without a last empty one.
func lines(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

// --- sessions: Session run command line ---

func TestSessionRunCommandLine(t *testing.T) {
	h := newHarness(t)
	markRepo(h)
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"session", "run"}, []string{"<target>"}},
		{[]string{"session", "run", "feat", "fix"}, []string{`"fix"`}},
		{[]string{"session", "run", "feat", "--json"}, []string{"--json"}},
		{[]string{"session", "run", "feat", "--agent", "--no-agent"}, []string{"--no-agent", "--agent"}},
		{[]string{"session", "run", "feat", "--fresh", "--no-agent"}, []string{"--no-agent", "--fresh"}},
		{[]string{"session", "run", "feat", "--agent=nope"}, []string{"nope"}},
	} {
		r := h.run(tc.args...)
		if r.code != 2 || r.stdout != "" {
			t.Errorf("wt %v: exit %d, stdout %q", tc.args, r.code, r.stdout)
		}
		if tc.args[len(tc.args)-1] != "--json" {
			mustContain(t, "stderr", r.stderr, tc.want...)
		}
	}
}

// --- sessions: Running a session ---

func TestSessionRun(t *testing.T) {
	t.Run("run the session's agent", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		h.userConfig(echoAgent)
		h.sb.WriteFile(recordPath(repo, "feat"), "schema = \"wt.session.v1\"\nagent = \"echo\"\n")
		r := h.run("-C", feat, "session", "run", "@")
		r.mustCode(t, 0)
		if !strings.HasPrefix(r.stdout, "feat\npath      "+testutil.Comparable(t, feat)+"\n") || strings.TrimSpace(lastLine(r.stdout)) != "again feat" {
			t.Errorf("stdout:\n%s", r.stdout)
		}
	})
	t.Run("run a new conversation", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		h.userConfig(echoAgent)
		before := "schema = \"wt.session.v1\"\nagent = \"echo\"\nlast_used = 2026-11-01T10:00:00Z\n"
		h.sb.WriteFile(recordPath(repo, "feat"), before)
		r := h.run("session", "run", "feat", "--agent=echo", "--fresh")
		r.mustCode(t, 0)
		if strings.TrimSpace(lastLine(r.stdout)) != "new" {
			t.Errorf("stdout:\n%s", r.stdout)
		}
		if b, _ := os.ReadFile(recordPath(repo, "feat")); string(b) != before {
			t.Errorf("record changed:\n%s", b)
		}
	})
	t.Run("run without an agent", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		r := h.run("session", "run", "feat", "--no-agent")
		r.mustCode(t, 0)
		if !strings.HasPrefix(r.stdout, "feat\n") || !strings.HasSuffix(r.stdout, "agent     none\n") {
			t.Errorf("stdout:\n%s", r.stdout)
		}
	})
	t.Run("exit code of the agent", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		h.agentConfig("fail", shellArgv("exit 4", "exit /b 4"))
		h.run("session", "run", "feat", "--agent=fail").mustCode(t, 4)
	})
	t.Run("run in a missing worktree", func(t *testing.T) {
		h := newHarness(t)
		_, feat := markRepo(h)
		h.sb.MakePrunable(feat)
		h.run("session", "run", "feat").mustCode(t, 3)
	})
}

// --- sessions: Shell after a session ---

func TestShellAfterASession(t *testing.T) {
	t.Run("shell after the agent", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		out := h.sb.Path("shell.txt")
		h.sb.Setenv("SHELL", h.recorder("fakeshell", out, 0))
		order := h.sb.Path("order.txt")
		h.agentConfig("fail", shellArgv("echo agent > '"+order+"'; exit 4", ""))
		h.sb.WriteFile(recordPath(repo, "feat"), "schema = \"wt.session.v1\"\nagent = \"fail\"\n")
		h.tty, h.stdinTTY = true, true
		h.run("session", "run", "feat").mustCode(t, 0)
		got := lines(t, out)
		if len(got) != 2 || got[0] != "-l" || got[1] != testutil.Comparable(t, feat) && got[1] != feat {
			t.Errorf("shell recorded %q", got)
		}
		if fileText(t, order) != "agent" {
			t.Error("the agent did not run first")
		}
	})
	t.Run("shell's exit code", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		h.sb.Setenv("SHELL", h.recorder("fakeshell", h.sb.Path("shell.txt"), 5))
		h.tty, h.stdinTTY = true, true
		h.run("session", "run", "feat", "--no-agent").mustCode(t, 5)
	})
	t.Run("shell after a failure", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		out := h.sb.Path("shell.txt")
		h.sb.Setenv("SHELL", h.recorder("fakeshell", out, 0))
		h.sb.WriteFile(recordPath(repo, "feat"), "schema = \"wt.session.v1\"\nagent = \"aider\"\n")
		h.tty, h.stdinTTY = true, true
		r := h.run("session", "run", "feat")
		mustContain(t, "stderr", r.stderr, "aider", "feat")
		got := lines(t, out)
		if got[len(got)-1] != testutil.Comparable(t, feat) && got[len(got)-1] != feat {
			t.Errorf("shell recorded %q", got)
		}
	})
	t.Run("shell after a usage error opens where wt runs", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		out := h.sb.Path("shell.txt")
		h.sb.Setenv("SHELL", h.recorder("fakeshell", out, 0))
		h.tty, h.stdinTTY = true, true
		r := h.run("session", "run", "nope")
		mustContain(t, "stderr", r.stderr, "nope")
		got := lines(t, out)
		if got[len(got)-1] != testutil.Comparable(t, repo) && got[len(got)-1] != repo {
			t.Errorf("shell recorded %q", got)
		}
	})
	t.Run("no terminal, no shell", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		out := h.sb.Path("shell.txt")
		h.sb.Setenv("SHELL", h.recorder("fakeshell", out, 0))
		h.run("session", "run", "feat", "--no-agent").mustCode(t, 0)
		if _, err := os.Stat(out); err == nil {
			t.Error("the shell ran")
		}
	})
	t.Run("protocol variables not passed", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("the shell is $SHELL, an sh script; Windows opens pwsh")
		}
		h := newHarness(t)
		markRepo(h)
		out := h.sb.Path("env.txt")
		p := h.sb.Path("bin", "envshell")
		h.sb.WriteFile(p, "#!/bin/sh\nenv > '"+out+"'\n")
		if err := os.Chmod(p, 0o755); err != nil {
			t.Fatal(err)
		}
		h.sb.Setenv("SHELL", p)
		h.activate()
		h.sb.Setenv("WT_PREVIOUS_DIR", h.sb.Root)
		h.tty, h.stdinTTY = true, true
		h.run("session", "run", "feat", "--no-agent").mustCode(t, 0)
		env := fileText(t, out)
		if strings.Contains(env, "WT_DIRECTIVE_CD_FILE") || strings.Contains(env, "WT_PREVIOUS_DIR") {
			t.Errorf("shell environment:\n%s", env)
		}
	})
}

func lastLine(s string) string {
	s = strings.TrimRight(s, "\r\n")
	return s[strings.LastIndex(s, "\n")+1:]
}
