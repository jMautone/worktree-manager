package cli_test

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/jMautone/worktree-manager/internal/testutil"
)

// echoTaskAgent is the agent echo, whose command prints new and whose
// prompt adds the task.
// echoLine is the line echo prints for args. On Windows, echo is cmd.exe's,
// which prints the quotes Go's argv puts around an argument with spaces.
func echoLine(args ...string) string {
	words := slices.Clone(args)
	if runtime.GOOS == "windows" {
		for i, w := range words {
			if strings.ContainsAny(w, " \t") {
				words[i] = `"` + w + `"`
			}
		}
	}
	return strings.Join(words, " ")
}

const echoTaskAgent = "[agents.echo]\ncommand = [\"echo\", \"new\"]\nresume = [\"echo\", \"again\"]\nprompt = [\"{prompt}\"]\n"

// argsRecorder writes an executable sh script at <sandbox>/bin/<name> that
// writes each of its arguments to out followed by a NUL byte, and returns
// its path and a reader of the arguments it received.
func (h *harness) argsRecorder(name string) (string, func() []string) {
	h.t.Helper()
	if runtime.GOOS == "windows" {
		h.t.Skip("the recorder is an sh script; Windows has its own tests")
	}
	out := h.sb.Path(name + ".args")
	p := h.sb.Path("bin", name)
	h.sb.WriteFile(p, "#!/bin/sh\nprintf '%s\\0' \"$@\" > '"+out+"'\n")
	if err := os.Chmod(p, 0o755); err != nil {
		h.t.Fatal(err)
	}
	return p, func() []string {
		h.t.Helper()
		b, err := os.ReadFile(out)
		if err != nil {
			h.t.Fatal(err)
		}
		return strings.Split(strings.TrimSuffix(string(b), "\x00"), "\x00")
	}
}

// --- agents: Task of an agent; create-worktree: Arguments and flags ---

func TestTaskUsageErrors(t *testing.T) {
	h := newHarness(t)
	repo, _ := cloneRepo(h)
	h.userConfig("fetch_before_create = false\n[agents.aider]\ncommand = [\"aider\"]\n" + echoTaskAgent)
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"--agent=aider", "--prompt=fix it"}, []string{"aider", "agents.aider.prompt"}},
		{[]string{"--agent=claude", "--prompt=--dangerously-skip-permissions"}, []string{"starts with -"}},
		{[]string{"--prompt=fix it"}, []string{"needs an agent"}},
		{[]string{"--agent=echo", "--prompt="}, []string{"empty"}},
		{[]string{"--agent=echo", "--prompt=fix\x1bit"}, []string{"control character"}},
		{[]string{"--agent=echo", "--prompt=" + strings.Repeat("a", 4001)}, []string{"4001", "4000"}},
		{[]string{"--prompt=go", "-x", "echo hi"}, []string{"--prompt", "-x"}},
		{[]string{"--no-agent", "--prompt=go"}, []string{"--prompt", "--no-agent"}},
	} {
		args := append([]string{"create", "feat"}, tc.args...)
		r := h.run(args...)
		if r.code != 2 || r.stdout != "" {
			t.Errorf("wt %q: exit %d, stdout %q", args[:min(len(args), 4)], r.code, r.stdout)
		}
		mustContain(t, strings.Join(args[:min(len(args), 4)], " "), r.stderr, tc.want...)
		if h.branchHead(repo, "feat") != "" || h.worktreeCount(repo) != 1 {
			t.Fatalf("wt %q created something", args)
		}
	}
	// A resume checks the task before any hook runs.
	r := h.run("resume", "feat", "--no-agent", "--prompt=go")
	r.mustCode(t, 2)
	mustContain(t, "stderr", r.stderr, "--no-agent", "--prompt")
}

func TestTaskInThisTerminal(t *testing.T) {
	t.Run("create", func(t *testing.T) {
		h := newHarness(t)
		cloneRepo(h)
		h.activate()
		h.userConfig("fetch_before_create = false\n[agents.echo]\ncommand = [\"echo\", \"start\"]\nprompt = [\"{prompt}\"]\n")
		r := h.run("create", "feat", "--agent=echo", "--prompt=fix it")
		r.mustCode(t, 0)
		if got := lastLine(r.stdout); got != echoLine("start", "fix it") {
			t.Errorf("last line %q", got)
		}
	})
	t.Run("resume starts a new conversation", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		h.activate()
		h.userConfig(echoTaskAgent)
		h.run("resume", "feat", "--agent=echo", "--no-hooks").mustCode(t, 0)
		r := h.run("resume", "feat", "--prompt=go")
		r.mustCode(t, 0)
		if got := lastLine(r.stdout); got != "new go" {
			t.Errorf("last line %q", got)
		}
	})
	t.Run("after the context", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		h.activate()
		h.userConfig("[agents.echo]\ncommand = [\"echo\", \"start\"]\ncontext = [\"with\", \"ctx\"]\nprompt = [\"do\", \"{prompt}\"]\n")
		h.sb.WriteFile(contextPath(repo, "feat"), "## Goal\nFix it.\n")
		r := h.run("resume", "feat", "--agent=echo", "--prompt=fix it")
		r.mustCode(t, 0)
		if got := lastLine(r.stdout); got != echoLine("start", "with", "ctx", "do", "fix it") {
			t.Errorf("last line %q", got)
		}
	})
	t.Run("quotes on two lines", func(t *testing.T) {
		h := newHarness(t)
		cloneRepo(h)
		h.activate()
		rec, args := h.argsRecorder("args")
		h.userConfig("fetch_before_create = false\n[agents.args]\ncommand = " + tomlArray(rec) + "\nprompt = [\"{prompt}\"]\n")
		task := "say \"hi\" && $HOME `x`\nit's done"
		h.run("create", "feat", "--agent=args", "--prompt="+task).mustCode(t, 0)
		if got := args(); !slices.Equal(got, []string{task}) {
			t.Errorf("arguments %q", got)
		}
	})
}

// --- create-worktree, sessions: the task in another terminal ---

func TestTaskInAnotherTerminal(t *testing.T) {
	check := func(t *testing.T, h *harness, repo, out, task string) {
		t.Helper()
		got := waitLines(t, out)
		n := len(got)
		file, ok := strings.CutPrefix(got[n-2], "--prompt-file=")
		if n < 5 || !ok || got[n-4] != "--agent=claude" || got[n-3] != "--fresh" {
			t.Fatalf("rec recorded %q", got)
		}
		if !filepath.IsAbs(file) || testutil.Comparable(t, filepath.Dir(file)) != testutil.Comparable(t, filepath.Join(repo, ".git", "wt", "prompts")) {
			t.Errorf("task file %s", file)
		}
		b, err := os.ReadFile(file)
		if err != nil || string(b) != task {
			t.Errorf("task file holds %q, %v", b, err)
		}
		if runtime.GOOS != "windows" {
			if fi, err := os.Stat(file); err != nil || fi.Mode().Perm() != 0o600 {
				t.Errorf("task file mode %v, %v", fi.Mode(), err)
			}
		}
	}
	t.Run("create", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := cloneRepo(h)
		out := h.sb.Path("rec.txt")
		rec := h.launchRecorder("rec", out)
		h.launchConfig(rec, rec, "fetch_before_create = false")
		h.activate()
		h.run("create", "feat", "--in", "rec", "--agent=claude", "--prompt=fix it").mustCode(t, 0)
		check(t, h, repo, out, "fix it")
	})
	t.Run("resume", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		out := h.sb.Path("rec.txt")
		rec := h.launchRecorder("rec", out)
		h.launchConfig(rec, rec)
		h.activate()
		h.run("resume", "feat", "--in", "rec", "--agent=claude", "--prompt=add the test").mustCode(t, 0)
		check(t, h, repo, out, "add the test")
	})
	t.Run("dry run writes no file", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := cloneRepo(h)
		h.launchConfig("true", "true", "fetch_before_create = false")
		h.run("create", "feat", "--in", "rec", "--agent=claude", "--prompt=fix it", "--dry-run").mustCode(t, 0)
		if fileExists(filepath.Join(repo, ".git", "wt", "prompts")) {
			t.Error("a dry run wrote the prompts directory")
		}
	})
	t.Run("failed launch deletes the file", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := cloneRepo(h)
		bad := h.sb.Path("bin", "wt-launch-bad")
		h.sb.WriteFile(bad, "#!/bin/sh\nexit 3\n")
		if err := os.Chmod(bad, 0o755); err != nil {
			t.Fatal(err)
		}
		if runtime.GOOS == "windows" {
			t.Skip("the plugin is an sh script")
		}
		h.userConfig("fetch_before_create = false\n[launchers.b]\nplugin = \"bad\"\n")
		h.run("create", "feat", "--in", "b", "--agent=claude", "--prompt=fix it").mustCode(t, 1)
		entries, _ := os.ReadDir(filepath.Join(repo, ".git", "wt", "prompts"))
		if len(entries) != 0 {
			t.Errorf("task files left: %v", entries)
		}
	})
}

// --- sessions: Session run command line, Running a session ---

func TestSessionRunWithATask(t *testing.T) {
	h := newHarness(t)
	markRepo(h)
	h.userConfig(echoTaskAgent)
	task := h.sb.Path("task.txt")

	h.sb.WriteFile(task, "fix it\n")
	r := h.run("session", "run", "feat", "--agent=echo", "--prompt-file="+task)
	r.mustCode(t, 0)
	if got := lastLine(r.stdout); got != echoLine("new", "fix it") {
		t.Errorf("last line %q", got)
	}
	if fileExists(task) {
		t.Error("the task file is still there")
	}

	r = h.run("session", "run", "feat", "--agent=echo", "--prompt-file="+h.sb.Path("nope.txt"))
	r.mustCode(t, 1)
	mustContain(t, "stderr", r.stderr, "nope.txt")
	if strings.Contains(r.stdout, "new") {
		t.Errorf("an agent ran:\n%s", r.stdout)
	}

	h.sb.WriteFile(task, "fix it\n")
	r = h.run("session", "run", "feat", "--no-agent", "--prompt-file="+task)
	r.mustCode(t, 2)
	if !fileExists(task) {
		t.Error("a usage error deleted the task file")
	}

	r = h.run("session", "run", "feat", "--agent=echo", "--prompt-file=")
	r.mustCode(t, 2)
	mustContain(t, "stderr", r.stderr, "--prompt-file")

	h.sb.WriteFile(task, "-rf\n")
	r = h.run("session", "run", "feat", "--agent=echo", "--prompt-file="+task)
	r.mustCode(t, 2)
	if fileExists(task) {
		t.Error("an invalid task left its file")
	}
}

// --- launchers: Environment of a launch ---

func TestLaunchEnvironment(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the recorder is an sh script")
	}
	h := newHarness(t)
	markRepo(h)
	record := h.sb.Path("env.txt")
	h.userConfig("[launchers.rec]\ncommand = [\"sh\", \"-c\", \"env > '" + record + "'\", \"{argv}\"]\n")
	h.sb.Setenv("WT_SESSION", "repo:lead")
	h.sb.Setenv("WT_SESSION_DIR", "/x")
	h.sb.Setenv("WT_CONTEXT_FILE", "/x/context.md")
	h.sb.Setenv("WT_KEEP", "yes")
	h.activate()
	h.run("resume", "feat", "--in", "rec").mustCode(t, 0)
	waitContains(t, record, "WT_KEEP=yes")
	b, _ := os.ReadFile(record)
	for _, v := range []string{"WT_SESSION=", "WT_SESSION_DIR=", "WT_CONTEXT_FILE=", "WT_DIRECTIVE_CD_FILE="} {
		if strings.Contains("\n"+string(b), "\n"+v) {
			t.Errorf("the launcher got %s", v)
		}
	}
}

// --- The help of the task ---

func TestTaskHelp(t *testing.T) {
	h := newHarness(t)
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"create", "--help"}, []string{"--prompt"}},
		{[]string{"resume", "--help"}, []string{"--prompt"}},
		{[]string{"session", "run", "--help"}, []string{"--prompt-file"}},
		{[]string{"config", "--help"}, []string{"prompt  = [\"{prompt}\"]", "wt create --prompt"}},
	} {
		r := h.run(tc.args...)
		r.mustCode(t, 0)
		mustContain(t, strings.Join(tc.args, " "), r.stdout, tc.want...)
	}
}
