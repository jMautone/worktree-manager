package cli_test

import (
	"errors"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jMautone/worktree-manager/internal/cli"
	"github.com/jMautone/worktree-manager/internal/testutil"
)

// tomlArray writes words as a TOML array of basic strings.
func tomlArray(words ...string) string {
	quoted := make([]string, len(words))
	for i, w := range words {
		quoted[i] = strconv.Quote(w)
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

// shellArgv is the argv that runs line with the OS's shell: sh on macOS and
// Linux, cmd.exe on Windows.
func shellArgv(unix, windows string) []string {
	if runtime.GOOS == "windows" {
		return []string{"cmd", "/d", "/c", windows}
	}
	return []string{"sh", "-c", unix}
}

// agentConfig writes the user file with one agent, name, whose command is
// argv, plus extra lines.
func (h *harness) agentConfig(name string, argv []string, extra ...string) string {
	h.t.Helper()
	return h.userConfig(strings.Join(append(extra, "[agents."+name+"]", "command = "+tomlArray(argv...)), "\n") + "\n")
}

// Scenarios of "Arguments and flags" of create-worktree with --agent, and of
// "Selecting an agent" of agents: usage errors that create nothing.
func TestCreateAgentUsageErrors(t *testing.T) {
	h := newHarness(t)
	repo, _ := cloneRepo(h)
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"create", "feat", "--agent=claude", "-x", "echo hi"}, []string{"--agent", "-x"}},
		{[]string{"create", "feat", "-a", "-x", "echo hi"}, []string{"--agent", "-x"}},
		{[]string{"create", "feat", "--agent", "codex"}, []string{`unexpected argument "codex"`, "--agent=codex"}},
		{[]string{"create", "feat", "-a", "codex"}, []string{"--agent=codex"}},
		{[]string{"create", "feat", "--agent=cluade"}, []string{`"cluade"`, "claude, codex, copilot, gemini, opencode"}},
		{[]string{"create", "feat", "--agent"}, []string{"no default agent", "agent", "--agent=<name>"}},
		{[]string{"create", "feat", "-a"}, []string{"no default agent"}},
		{[]string{"create", "feat", "--agent="}, []string{"--agent="}},
	} {
		r := h.run(tc.args...)
		if r.code != 2 || r.stdout != "" {
			t.Errorf("wt %q: exit %d, stdout %q, stderr %q; want 2", tc.args, r.code, r.stdout, r.stderr)
		}
		mustContain(t, "stderr of "+strings.Join(tc.args, " "), r.stderr, tc.want...)
	}
	// A separate word that is not an agent's name gets no hint.
	if r := h.run("create", "feat", "--agent", "Not An Agent"); strings.Contains(r.stderr, "--agent=") {
		t.Errorf("hint for a word that is not a name: %q", r.stderr)
	}
	if h.branchHead(repo, "feat") != "" || h.worktreeCount(repo) != 1 {
		t.Error("something was created")
	}

	r := h.run("create", "feat", "--agent=claude", "--json")
	r.mustCode(t, 2)
	if doc := decodeOne(t, r.stderr); doc["schema"] != "wt.error.v1" || doc["code"] != float64(2) {
		t.Errorf("error %v", doc)
	}
}

// Scenario "Unknown agent creates nothing": not even a fetch.
func TestCreateUnknownAgentCreatesNothing(t *testing.T) {
	h := newHarness(t)
	repo, origin := cloneRepo(h)
	other := h.sb.Path("other")
	h.sb.Clone(origin, other)
	h.sb.Commit(other, "new")
	h.sb.Git(other, "push", "origin", "HEAD:main")
	before := h.sb.Git(repo, "rev-parse", "origin/main")

	h.run("create", "feat", "--agent=nope").mustCode(t, 2)
	if h.branchHead(repo, "feat") != "" || h.worktreeCount(repo) != 1 {
		t.Error("something was created")
	}
	if after := h.sb.Git(repo, "rev-parse", "origin/main"); after != before {
		t.Error("origin was fetched")
	}
}

// Scenarios of "Running an agent" of agents and create-worktree.
func TestCreateRunsAnAgent(t *testing.T) {
	t.Run("default agent runs in the worktree", func(t *testing.T) {
		h := newHarness(t)
		cloneRepo(h)
		h.agentConfig("show", []string{"git", "branch", "--show-current"}, `agent = "show"`)
		r := h.run("create", "feat", "-a", "--no-cd")
		r.mustCode(t, 0)
		if !strings.Contains(r.stdout, "\nfeat\n") {
			t.Errorf("stdout = %q", r.stdout)
		}
	})
	t.Run("arguments with spaces", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := cloneRepo(h)
		h.agentConfig("echo", []string{"git", "log", "-1", "--format=%s has spaces"})
		subject := h.sb.Git(repo, "log", "-1", "--format=%s")
		r := h.run("create", "feat", "--agent=echo", "--no-cd")
		r.mustCode(t, 0)
		mustContain(t, "stdout", r.stdout, subject+" has spaces\n")
	})
	t.Run("template in an argument", func(t *testing.T) {
		h := newHarness(t)
		cloneRepo(h)
		h.agentConfig("echo", []string{"git", "rev-parse", "--abbrev-ref", "{branch}"})
		r := h.run("create", "feat", "--agent=echo", "--no-cd")
		r.mustCode(t, 0)
		if !strings.HasSuffix(r.stdout, "\nfeat\n") {
			t.Errorf("stdout = %q", r.stdout)
		}
	})
	t.Run("environment of the agent", func(t *testing.T) {
		h := newHarness(t)
		cloneRepo(h)
		h.activate()
		h.sb.Setenv("WT_PREVIOUS_DIR", h.sb.Root)
		record := h.sb.Path("env.txt")
		h.agentConfig("envtest", shellArgv("env > '"+record+"'", "set > \""+record+"\""),
			"[agents.envtest.env]", `WT_TEST_AGENT = "yes"`)
		h.run("create", "feat", "--agent=envtest").mustCode(t, 0)
		b, err := os.ReadFile(record)
		if err != nil {
			t.Fatal(err)
		}
		env := strings.ToUpper(string(b))
		if strings.Contains(env, "WT_DIRECTIVE_CD_FILE") || strings.Contains(env, "WT_PREVIOUS_DIR") || !strings.Contains(env, "WT_TEST_AGENT=YES") {
			t.Errorf("environment of the agent:\n%s", b)
		}
	})
	t.Run("exit code of the agent", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := cloneRepo(h)
		h.agentConfig("fail", shellArgv("exit 4", "exit /b 4"))
		h.run("create", "feat", "--agent=fail", "--no-cd").mustCode(t, 4)
		if h.branchHead(repo, "feat") == "" {
			t.Error("the worktree was not created")
		}
	})
	t.Run("agent that cannot start", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("macOS and Linux: sh reports 127")
		}
		h := newHarness(t)
		repo, _ := cloneRepo(h)
		h.agentConfig("missing", []string{"wt-no-such-program"})
		h.run("create", "feat", "--agent=missing", "--no-cd").mustCode(t, 127)
		if h.branchHead(repo, "feat") == "" {
			t.Error("the worktree was not created")
		}
	})
	t.Run("agent not run when a hook fails", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := cloneRepo(h)
		h.agentConfig("touch", shellArgv("echo ran > ran.txt", "echo ran> ran.txt"),
			"[hooks]", `post-create = ["exit 1"]`)
		h.run("create", "feat", "--agent=touch", "--no-cd").mustCode(t, 7)
		path := h.sb.Path("repo.worktrees", "feat")
		if h.branchHead(repo, "feat") == "" || exists(path+"/ran.txt") {
			t.Error("the worktree is missing, or the agent ran")
		}
	})
}

func TestCreateAgentThatDoesNotStart(t *testing.T) {
	restore := cli.FailToStart(errors.New("no interpreter"))
	defer restore()
	h := newHarness(t)
	cloneRepo(h)
	r := h.run("create", "feat", "--agent=claude", "--no-cd")
	r.mustCode(t, 1)
	if got := firstLine(r.stderr); got != "wt: cannot run agent claude: no interpreter" {
		t.Errorf("first line = %q", got)
	}
}

// Scenario "Preview with an agent (macOS, Linux)".
func TestCreatePreviewWithAnAgent(t *testing.T) {
	h := newHarness(t)
	repo, _ := cloneRepo(h)
	h.userConfig("fetch_before_create = false\nagent = \"claude\"\n[agents.claude]\ncommand = [\"claude\", \"--title\", \"{name} here\"]\n")
	r := h.run("create", "feat", "--dry-run", "--no-cd", "--agent")
	r.mustCode(t, 0)
	path := testutil.Comparable(t, h.sb.Path("repo.worktrees", "feat"))
	line := "claude --title 'feat here'"
	if runtime.GOOS == "windows" {
		line = `claude --title "feat here"`
	}
	want := "would create worktree " + path + " on new branch feat from origin/main\nwould run " + line + "\n"
	if r.stdout != want {
		t.Errorf("stdout:\n%s\nwant:\n%s", r.stdout, want)
	}
	if h.branchHead(repo, "feat") != "" || exists(path) {
		t.Error("--dry-run changed something")
	}
}

// Scenario "Agents" of "Completions".
func TestCreateCompletesAgents(t *testing.T) {
	h := newHarness(t)
	cloneRepo(h)
	h.agentConfig("aider", []string{"aider"})
	want := []string{"aider", "claude", "codex", "copilot", "gemini", "opencode"}
	got, directive, r := h.complete("create", "feat", "--agent=")
	if !slices.Equal(stripPrefix(got, "--agent="), want) || directive != ":4" || r.stderr != "" {
		t.Errorf("--agent=: offered %q (directive %s, stderr %q)", got, directive, r.stderr)
	}
	if got, _, _ := h.complete("create", "feat", "--agent=co"); !slices.Equal(stripPrefix(got, "--agent="), []string{"codex", "copilot"}) {
		t.Errorf("--agent=co: offered %q", got)
	}

	// A broken configuration offers nothing and writes nothing.
	h.userConfig("agent = \"nope\"\n")
	if got, _, r := h.complete("create", "feat", "--agent="); len(got) != 0 || r.stderr != "" {
		t.Errorf("broken configuration: offered %q, stderr %q", got, r.stderr)
	}
}

// stripPrefix removes prefix from each value that has it: cobra may offer
// the value of a flag with an optional value as --flag=value.
func stripPrefix(values []string, prefix string) []string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = strings.TrimPrefix(v, prefix)
	}
	return out
}

func TestHelpNamesTheAgents(t *testing.T) {
	h := newHarness(t)
	r := h.run("config", "-h")
	r.mustCode(t, 0)
	mustContain(t, "wt config -h", r.stdout, "[agents.<name>]", "command = [", "resume", "env", `agent = "claude"`, "presets")
	r = h.run("create", "-h")
	r.mustCode(t, 0)
	mustContain(t, "wt create -h", r.stdout, "-a, --agent", "--agent=<name>", "default agent")
}
