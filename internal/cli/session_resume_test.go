package cli_test

import (
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jMautone/worktree-manager/internal/testutil"
)

// resumeRepo is a repository with the linked worktree feat, created with
// git, the shell integration active, and h in the main worktree. It
// returns the directive file.
func resumeRepo(h *harness) (repo, feat, directive string) {
	h.t.Helper()
	repo, feat = markRepo(h)
	// The path git reports, symbolic links resolved (macOS's /var), is the
	// one wt prints, records and moves the shell to.
	return repo, testutil.Comparable(h.t, feat), h.activate()
}

// echoAgent is the user file with the agent echo: its command prints new,
// its resume again and the worktree's name.
const echoAgent = "[agents.echo]\ncommand = [\"echo\", \"new\"]\nresume = [\"echo\", \"again\", \"{name}\"]\n"

// --- sessions: Resume command line ---

func TestResumeCommandLine(t *testing.T) {
	h := newHarness(t)
	_, _, directive := resumeRepo(h)
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"resume", "feat", "--agent", "--no-agent"}, []string{"--no-agent", "--agent"}},
		{[]string{"resume", "feat", "--fresh", "--no-agent"}, []string{"--no-agent", "--fresh"}},
		{[]string{"resume", "feat", "--agent", "codex"}, []string{"--agent=codex"}},
		{[]string{"resume", "feat", "--all-repos"}, []string{"--all-repos"}},
		{[]string{"resume", "-"}, []string{"-"}},
		{[]string{"resume", "feat", "fix"}, []string{`"fix"`}},
	} {
		r := h.run(tc.args...)
		if r.code != 2 || r.stdout != "" {
			t.Errorf("wt %v: exit %d, stdout %q", tc.args, r.code, r.stdout)
		}
		mustContain(t, "stderr", r.stderr, tc.want...)
	}
	r := h.run("resume", "feat", "--json")
	r.mustCode(t, 2)
	doc := decodeOne(t, r.stderr)
	if doc["schema"] != "wt.error.v1" || doc["code"] != float64(2) {
		t.Errorf("error %v", doc)
	}
	mustContain(t, "hints", r.stderr, "--no-agent", "wt session show")
	if readDirective(t, directive) != "" {
		t.Error("a usage error moved the shell")
	}
}

// --- sessions: Resume target ---

func TestResumeTarget(t *testing.T) {
	t.Run("worktree of another repository", func(t *testing.T) {
		h := newHarness(t)
		root, feat := crossWorkspace(h)
		h.cwd = filepath.Join(root, "web")
		directive := h.activate()
		r := h.run("resume", "api:feat", "--no-agent")
		r.mustCode(t, 0)
		if got := readDirective(t, directive); got != testutil.Comparable(t, feat) && got != feat {
			t.Errorf("directive %q", got)
		}
		if firstLine(r.stdout) != "api:feat" {
			t.Errorf("title %q", firstLine(r.stdout))
		}
	})
	t.Run("repository is its main worktree", func(t *testing.T) {
		h := newHarness(t)
		root, _ := crossWorkspace(h)
		h.cwd = filepath.Join(root, "web")
		directive := h.activate()
		r := h.run("resume", "api", "--no-agent")
		r.mustCode(t, 0)
		if got := readDirective(t, directive); filepath.Base(got) != "api" {
			t.Errorf("directive %q", got)
		}
	})
	t.Run("unknown target", func(t *testing.T) {
		h := newHarness(t)
		resumeRepo(h)
		h.run("resume", "nope").mustCode(t, 3)
	})
	t.Run("directory gone", func(t *testing.T) {
		h := newHarness(t)
		_, feat, _ := resumeRepo(h)
		h.sb.MakePrunable(feat)
		h.run("resume", "feat").mustCode(t, 3)
	})
	t.Run("without the function", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		r := h.run("resume", "feat")
		r.mustCode(t, 1)
		if firstLine(r.stderr) != "wt: shell integration is not active" {
			t.Errorf("stderr %q", r.stderr)
		}
	})
}

// --- sessions: Resuming a session, Brief ---

func TestResumeSession(t *testing.T) {
	t.Run("resume without an agent", func(t *testing.T) {
		h := newHarness(t)
		repo, feat, directive := resumeRepo(h)
		h.now = time.Date(2026, 12, 2, 17, 0, 0, 0, time.UTC)
		r := h.run("resume", "feat")
		r.mustCode(t, 0)
		if got := readDirective(t, directive); got != feat {
			t.Errorf("directive %q", got)
		}
		want := "feat\npath      " + feat + "\nbranch    feat\nchanges   clean\n"
		if !strings.HasPrefix(r.stdout, want) || !strings.HasSuffix(r.stdout, "\nagent     none\n") {
			t.Errorf("stdout:\n%s", r.stdout)
		}
		if got := lastUsed(t, repo, "feat"); !got.Equal(h.now) {
			t.Errorf("last_used %v", got)
		}
	})
	t.Run("hooks around the resume", func(t *testing.T) {
		h := newHarness(t)
		repo, _, _ := resumeRepo(h)
		h.hooks("", hookLine("pre-cd", "echo {name}> {repo_path}/pre.txt"))
		h.run("resume", "feat", "--no-agent").mustCode(t, 0)
		if got := fileText(t, filepath.Join(repo, "pre.txt")); got != "feat" {
			t.Errorf("pre.txt %q", got)
		}
	})
	t.Run("pre-cd hook fails", func(t *testing.T) {
		h := newHarness(t)
		repo, _, directive := resumeRepo(h)
		h.userConfig(echoAgent + "[hooks]\n" + hookLine("pre-cd", "exit 1"))
		h.sb.WriteFile(recordPath(repo, "feat"), "schema = \"wt.session.v1\"\nagent = \"echo\"\n")
		r := h.run("resume", "feat")
		r.mustCode(t, 7)
		if strings.Contains(r.stdout, "again") || readDirective(t, directive) != "" {
			t.Errorf("stdout %q, directive %q", r.stdout, readDirective(t, directive))
		}
		if _, ok := readRecord(t, recordPath(repo, "feat"))["last_used"]; ok {
			t.Error("the use was recorded")
		}
	})
	t.Run("unreadable record", func(t *testing.T) {
		h := newHarness(t)
		repo, _, directive := resumeRepo(h)
		h.hooks("", hookLine("pre-cd", "echo ran> {repo_path}/pre.txt"))
		h.sb.WriteFile(recordPath(repo, "feat"), "not = [toml")
		r := h.run("resume", "feat")
		r.mustCode(t, 1)
		mustContainPath(t, "stderr", firstLine(r.stderr), recordPath(repo, "feat"))
		if readDirective(t, directive) != "" || fileExists(filepath.Join(repo, "pre.txt")) {
			t.Error("moved or ran a hook")
		}
	})
	t.Run("marker and agent in the brief", func(t *testing.T) {
		h := newHarness(t)
		repo, _, _ := resumeRepo(h)
		h.userConfig(echoAgent)
		h.sb.WriteFile(recordPath(repo, "feat"), "schema = \"wt.session.v1\"\nagent = \"echo\"\n[marker]\ntext = \"review\"\n")
		r := h.run("resume", "feat", "--no-agent")
		r.mustCode(t, 0)
		mustContain(t, "stdout", r.stdout, "\nmarker    review\nagent     echo\n")
		if strings.Contains(r.stdout, "again") {
			t.Error("--no-agent ran the agent")
		}
	})
}

// --- sessions: Agent of a resume ---

func TestResumeAgent(t *testing.T) {
	t.Run("resume the session's agent", func(t *testing.T) {
		h := newHarness(t)
		cloneRepo(h)
		h.userConfig("fetch_before_create = false\n" + echoAgent)
		h.activate()
		h.run("create", "feat", "--agent=echo").mustCode(t, 0)
		r := h.run("resume", "feat")
		r.mustCode(t, 0)
		if !strings.HasSuffix(strings.TrimRight(r.stdout, "\r\n "), "again feat") {
			t.Errorf("stdout %q", r.stdout)
		}
		r = h.run("resume", "feat", "--fresh")
		r.mustCode(t, 0)
		if !strings.HasSuffix(strings.TrimRight(r.stdout, "\r\n "), "new") {
			t.Errorf("fresh: stdout %q", r.stdout)
		}
	})
	t.Run("agent without resume", func(t *testing.T) {
		h := newHarness(t)
		repo, _, _ := resumeRepo(h)
		h.userConfig("[agents.once]\ncommand = [\"echo\", \"started\"]\n")
		h.sb.WriteFile(recordPath(repo, "feat"), "schema = \"wt.session.v1\"\nagent = \"once\"\n")
		r := h.run("resume", "feat")
		r.mustCode(t, 0)
		if !strings.HasSuffix(strings.TrimRight(r.stdout, "\r\n "), "started") {
			t.Errorf("stdout %q", r.stdout)
		}
	})
	t.Run("give an agent to an existing worktree", func(t *testing.T) {
		h := newHarness(t)
		repo, _, _ := resumeRepo(h)
		h.userConfig("agent = \"echo\"\n" + echoAgent)
		r := h.run("resume", "feat", "--agent")
		r.mustCode(t, 0)
		if !strings.HasSuffix(strings.TrimRight(r.stdout, "\r\n "), "again feat") {
			t.Errorf("stdout %q", r.stdout)
		}
		if doc := readRecord(t, recordPath(repo, "feat")); doc["agent"] != "echo" {
			t.Errorf("record %v", doc)
		}
		// And from then on, without --agent.
		r = h.run("resume", "feat")
		if !strings.HasSuffix(strings.TrimRight(r.stdout, "\r\n "), "again feat") {
			t.Errorf("second resume: stdout %q", r.stdout)
		}
	})
	t.Run("agent removed from the configuration", func(t *testing.T) {
		h := newHarness(t)
		repo, _, directive := resumeRepo(h)
		h.sb.WriteFile(recordPath(repo, "feat"), "schema = \"wt.session.v1\"\nagent = \"aider\"\n")
		r := h.run("resume", "feat")
		r.mustCode(t, 1)
		mustContain(t, "stderr", firstLine(r.stderr), "aider", "feat")
		mustContain(t, "stderr", r.stderr, "hint: ", "--agent=<name>", "--no-agent", "claude, codex")
		if readDirective(t, directive) != "" {
			t.Error("the shell moved")
		}
	})
	t.Run("unknown agent flag", func(t *testing.T) {
		h := newHarness(t)
		resumeRepo(h)
		r := h.run("resume", "feat", "--agent=cluade")
		r.mustCode(t, 2)
		mustContain(t, "stderr", r.stderr, "cluade")
	})
	t.Run("exit code of the agent", func(t *testing.T) {
		h := newHarness(t)
		repo, feat, directive := resumeRepo(h)
		h.agentConfig("fail", shellArgv("exit 4", "exit /b 4"))
		h.sb.WriteFile(recordPath(repo, "feat"), "schema = \"wt.session.v1\"\nagent = \"fail\"\n")
		h.run("resume", "feat").mustCode(t, 4)
		if got := readDirective(t, directive); got != feat {
			t.Errorf("directive %q", got)
		}
	})
}

// --- sessions: Dry run of resume, Session document ---

func TestResumeDryRunAndJSON(t *testing.T) {
	t.Run("preview a resume", func(t *testing.T) {
		h := newHarness(t)
		repo, feat, directive := resumeRepo(h)
		h.sb.WriteFile(recordPath(repo, "feat"), "schema = \"wt.session.v1\"\nagent = \"claude\"\nlast_used = 2026-12-01T10:00:00Z\n")
		r := h.run("resume", "feat", "--dry-run")
		r.mustCode(t, 0)
		lines := strings.Split(strings.TrimSuffix(r.stdout, "\n"), "\n")
		if lines[0] != "would change directory to "+feat || lines[len(lines)-1] != "would run claude --continue" {
			t.Errorf("stdout:\n%s", r.stdout)
		}
		if readDirective(t, directive) != "" {
			t.Error("the shell moved")
		}
		if got := lastUsed(t, repo, "feat"); !got.Equal(time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)) {
			t.Errorf("last_used %v", got)
		}
	})
	t.Run("resume as JSON", func(t *testing.T) {
		h := newHarness(t)
		_, feat, directive := resumeRepo(h)
		h.now = time.Date(2026, 12, 2, 17, 0, 0, 0, time.UTC)
		r := h.run("resume", "feat", "--no-agent", "--json")
		r.mustCode(t, 0)
		doc := decodeOne(t, r.stdout)
		if doc["schema"] != "wt.session.v1" || doc["name"] != "feat" || doc["last_used"] != "2026-12-02T17:00:00Z" {
			t.Errorf("document %v", doc)
		}
		if got := readDirective(t, directive); got != feat {
			t.Errorf("directive %q", got)
		}
		r = h.run("resume", "feat", "--no-agent", "--json", "--dry-run")
		r.mustCode(t, 0)
		if decodeOne(t, r.stdout)["schema"] != "wt.session.v1" {
			t.Errorf("dry run: %q", r.stdout)
		}
	})
}

// --- sessions: Resume picker ---

func TestResumePicker(t *testing.T) {
	t.Run("most recent first", func(t *testing.T) {
		h := newHarness(t)
		repo := h.repo()
		alpha, zeta := h.sb.Path("repo.worktrees", "alpha"), h.sb.Path("repo.worktrees", "zeta")
		h.sb.AddWorktree(repo, alpha, "alpha")
		h.sb.AddWorktree(repo, zeta, "zeta")
		h.cwd = repo
		directive := h.activate()
		h.now = time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
		h.run("cd", "zeta").mustCode(t, 0)
		h.now = h.now.Add(time.Hour)
		h.run("cd", "alpha").mustCode(t, 0)
		// The first row is highlighted: Enter resumes alpha.
		p := h.pick(func(w io.Writer, out *syncBuffer) {
			waitFor(t, out, "zeta")
			io.WriteString(w, keyEnter)
		}, "resume", "--no-agent")
		p.mustCode(t, 0)
		mustDirective(t, directive, alpha)
	})
	t.Run("cancel", func(t *testing.T) {
		h := newHarness(t)
		_, _, directive := resumeRepo(h)
		h.userConfig(echoAgent)
		p := h.pick(func(w io.Writer, out *syncBuffer) {
			waitFor(t, out, "feat")
			io.WriteString(w, keyEsc)
		}, "resume")
		p.mustCode(t, 130)
		if readDirective(t, directive) != "" {
			t.Error("the shell moved")
		}
	})
	t.Run("no terminal", func(t *testing.T) {
		h := newHarness(t)
		resumeRepo(h)
		r := h.run("resume")
		r.mustCode(t, 2)
		mustContain(t, "stderr", r.stderr, "<target>")
	})
}

// --- sessions: Completions of resume and session ---

func TestResumeAndSessionCompletions(t *testing.T) {
	h := newHarness(t)
	repo, _ := cdRepo(h)
	h.sb.WriteFile(recordPath(repo, "feat"), "not = [toml")
	values, _, r := h.complete("resume", "feat", "--agent=")
	if r.stderr != "" {
		t.Errorf("stderr %q", r.stderr)
	}
	for _, want := range []string{"claude", "codex", "copilot", "gemini", "opencode"} {
		if !slices.Contains(values, "--agent="+want) && !slices.Contains(values, want) {
			t.Errorf("agents offered %q lack %s", values, want)
		}
	}
	values, _, _ = h.complete("resume", "")
	if !slices.Contains(values, "feat") || slices.Contains(values, "-") {
		t.Errorf("targets of resume %q", values)
	}
	values, _, _ = h.complete("session", "")
	if !slices.Contains(values, "show") {
		t.Errorf("subcommands of session %q", values)
	}
	values, _, _ = h.complete("session", "show", "")
	if !slices.Contains(values, "feat") {
		t.Errorf("targets of session show %q", values)
	}
	if fileText(t, recordPath(repo, "feat")) != "not = [toml" {
		t.Error("a completion changed a record")
	}
}
