package cli_test

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/jMautone/worktree-manager/internal/testutil"
)

// Scenarios of the session-context capability.

func contextPath(repo, id string) string {
	return filepath.Join(repo, ".git", "wt", "sessions", id, "context.md")
}

func journalPath(repo, id string) string {
	return filepath.Join(repo, ".git", "wt", "sessions", id, "journal.md")
}

const contextTemplate = "## Goal\n\n## Decisions\n\n## Next step\n\n## Links\n"

var noteLine = regexp.MustCompile(`^- \d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(Z|[+-]\d\d:\d\d) `)

// --- Adding a note, Journal ---

func TestSessionNote(t *testing.T) {
	t.Run("add a note", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		r := h.run("session", "note", "feat", "token test written")
		r.mustCode(t, 0)
		if want := "noted worktree " + testutil.Comparable(t, feat) + "\n"; testutil.Comparable(t, r.stdout) != want && r.stdout != "noted worktree "+feat+"\n" {
			t.Errorf("stdout %q", r.stdout)
		}
		r = h.run("session", "note", "feat")
		r.mustCode(t, 0)
		lines := strings.Split(strings.TrimSuffix(r.stdout, "\n"), "\n")
		if len(lines) != 1 || !noteLine.MatchString(lines[0]) || !strings.HasSuffix(lines[0], " token test written") {
			t.Errorf("journal %q", r.stdout)
		}
		if fileExists(recordPath(repo, "feat")) {
			t.Error("a note wrote session.toml")
		}
	})
	t.Run("two notes", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		h.run("session", "note", "feat", "token test written").mustCode(t, 0)
		h.run("session", "note", "feat", "waiting on review").mustCode(t, 0)
		data, err := os.ReadFile(journalPath(repo, "feat"))
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
		if len(lines) != 2 || !strings.HasSuffix(lines[0], " token test written") || !strings.HasSuffix(lines[1], " waiting on review") {
			t.Fatalf("journal %q", data)
		}
		for _, l := range lines {
			if !noteLine.MatchString(l) {
				t.Errorf("line %q", l)
			}
		}
	})
	t.Run("keeps the record", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		h.run("mark", "feat", "review").mustCode(t, 0)
		before, _ := os.ReadFile(recordPath(repo, "feat"))
		h.run("session", "note", "feat", "x").mustCode(t, 0)
		after, _ := os.ReadFile(recordPath(repo, "feat"))
		if string(before) != string(after) {
			t.Error("session.toml changed")
		}
	})
	t.Run("read without a journal", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		h.stdoutIs(nil, "session", "note", "feat")
	})
	for name, text := range map[string]string{"line break": "a\nb", "empty": "", "tab": "a\tb"} {
		t.Run("note with "+name, func(t *testing.T) {
			h := newHarness(t)
			repo, _ := markRepo(h)
			h.run("session", "note", "feat", text).mustCode(t, 2)
			if fileExists(journalPath(repo, "feat")) {
				t.Error("journal written")
			}
		})
	}
	t.Run("third argument", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		h.run("session", "note", "feat", "a", "b").mustCode(t, 2)
	})
	t.Run("missing target", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		h.run("session", "note").mustCode(t, 2)
	})
	t.Run("unknown target", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		h.run("session", "note", "nope", "x").mustCode(t, 3)
	})
	t.Run("worktree of another repository", func(t *testing.T) {
		h := newHarness(t)
		root, _ := crossWorkspace(h)
		h.cwd = filepath.Join(root, "web")
		h.run("session", "note", "api:feat", "ask about the API").mustCode(t, 0)
		if !fileExists(journalPath(filepath.Join(root, "api"), "feat")) {
			t.Error("no journal in api's git directory")
		}
	})
	t.Run("preview a note", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		r := h.run("session", "note", "feat", "later", "--dry-run")
		r.mustCode(t, 0)
		if r.stdout != "would note worktree "+feat+"\n" && testutil.Comparable(t, r.stdout) != "would note worktree "+testutil.Comparable(t, feat)+"\n" {
			t.Errorf("stdout %q", r.stdout)
		}
		if fileExists(journalPath(repo, "feat")) {
			t.Error("journal written")
		}
	})
	t.Run("note as JSON", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		doc := decodeOne(t, h.run("session", "note", "feat", "later", "--json").stdout)
		if doc["schema"] != "wt.session.v1" || doc["name"] != "feat" {
			t.Errorf("document %v", doc)
		}
		if !fileExists(journalPath(repo, "feat")) {
			t.Error("journal not written")
		}
	})
}

// --- Editing the context, Context file ---

func TestSessionEdit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the editor runs through cmd.exe on Windows: see TestSessionEditWindows")
	}
	t.Run("write a context", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		h.gitEditor(`sed 's/^## Goal$/## Goal\nFix the token refresh./' "$1" > "$1.new" && mv "$1.new" "$1"`)
		h.tty = true
		r := h.run("session", "edit", "feat")
		r.mustCode(t, 0)
		if want := "updated context " + contextPath(repo, "feat") + "\n"; testutil.Comparable(t, r.stdout) != testutil.Comparable(t, want) && r.stdout != want {
			t.Errorf("stdout %q, want %q", r.stdout, want)
		}
		data, err := os.ReadFile(contextPath(repo, "feat"))
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range []string{"Fix the token refresh.", "## Goal", "## Decisions", "## Next step", "## Links"} {
			if !strings.Contains(string(data), s) {
				t.Errorf("context %q lacks %q", data, s)
			}
		}
	})
	t.Run("context left as the template", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		h.gitEditor("true")
		h.tty = true
		r := h.run("session", "edit", "feat")
		r.mustCode(t, 0)
		if !strings.HasPrefix(r.stdout, "context unchanged ") {
			t.Errorf("stdout %q", r.stdout)
		}
		if fileExists(contextPath(repo, "feat")) || fileExists(filepath.Dir(contextPath(repo, "feat"))) {
			t.Error("the template was kept")
		}
	})
	t.Run("delete a context", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		h.sb.WriteFile(contextPath(repo, "feat"), "## Goal\nFix it.\n")
		h.gitEditor(`: > "$1"`)
		h.tty = true
		r := h.run("session", "edit", "feat")
		r.mustCode(t, 0)
		if !strings.HasPrefix(r.stdout, "deleted context ") {
			t.Errorf("stdout %q", r.stdout)
		}
		if fileExists(contextPath(repo, "feat")) {
			t.Error("context kept")
		}
	})
	t.Run("context unchanged", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		h.sb.WriteFile(contextPath(repo, "feat"), "## Goal\nFix it.\n")
		h.gitEditor("true")
		h.tty = true
		r := h.run("session", "edit", "feat")
		r.mustCode(t, 0)
		if !strings.HasPrefix(r.stdout, "context unchanged ") {
			t.Errorf("stdout %q", r.stdout)
		}
	})
	t.Run("editor that fails", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		h.sb.WriteFile(contextPath(repo, "feat"), "## Goal\nFix it.\n")
		h.gitEditor(`: > "$1"; exit 1`)
		h.tty = true
		r := h.run("session", "edit", "feat")
		r.mustCode(t, 1)
		if data, _ := os.ReadFile(contextPath(repo, "feat")); string(data) != "## Goal\nFix it.\n" {
			t.Errorf("context %q", data)
		}
		if !strings.Contains(r.stderr, "editor") {
			t.Errorf("stderr %q", r.stderr)
		}
	})
	t.Run("edit without a terminal", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		h.gitEditor("true")
		h.stdinTTY = false
		r := h.run("session", "edit", "feat")
		r.mustCode(t, 2)
		if !strings.Contains(r.stderr, "hint:") || !strings.Contains(r.stderr, "wt session note") {
			t.Errorf("stderr %q", r.stderr)
		}
	})
	t.Run("editor from git's configuration", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		args := h.sb.Path("editor-args.txt")
		// The sandbox drops GIT_EDITOR, and core.editor wins over VISUAL
		// and EDITOR.
		h.sb.Git(repo, "config", "core.editor", `f() { printf '%s\n' "$#" "$@" > `+args+`; }; f`)
		h.stdinTTY, h.tty = true, true
		h.run("session", "edit", "feat").mustCode(t, 0)
		data, err := os.ReadFile(args)
		if err != nil {
			t.Fatal(err)
		}
		got := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
		if len(got) != 2 || got[0] != "1" || filepath.Base(got[1]) != "context.md" || strings.HasPrefix(got[1], repo) {
			t.Errorf("editor arguments %q", got)
		}
		if fileExists(got[len(got)-1]) {
			t.Error("the temporary copy was left")
		}
	})
	t.Run("unreadable record does not stop the edit", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		h.sb.WriteFile(recordPath(repo, "feat"), "not = [toml")
		h.gitEditor(`echo extra >> "$1"`)
		h.tty = true
		h.run("session", "edit", "feat").mustCode(t, 0)
		if !fileExists(contextPath(repo, "feat")) {
			t.Error("no context")
		}
	})
	t.Run("preview an edit", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		marker := h.sb.Path("ran")
		h.gitEditor("touch " + marker)
		h.tty = true
		r := h.run("session", "edit", "feat", "--dry-run")
		r.mustCode(t, 0)
		if !strings.HasPrefix(r.stdout, "would edit context ") || fileExists(marker) || fileExists(contextPath(repo, "feat")) {
			t.Errorf("stdout %q", r.stdout)
		}
	})
	t.Run("edit as JSON", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		h.gitEditor(`printf '## Goal\nship\n## Next step\n- ship it\n' > "$1"`)
		h.tty = true
		doc := decodeOne(t, h.run("session", "edit", "feat", "--json").stdout)
		if doc["schema"] != "wt.session.v1" || doc["next_step"] != "- ship it" {
			t.Errorf("document %v", doc)
		}
	})
	t.Run("new worktree without context", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := cloneRepo(h)
		h.quietClaude("fetch_before_create = false")
		h.run("create", "feat", "--agent=claude", "--no-cd").mustCode(t, 0)
		if fileExists(contextPath(repo, "feat")) {
			t.Error("create wrote a context")
		}
	})
	t.Run("archived with the record", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		h.run("session", "note", "feat", "n").mustCode(t, 0)
		h.sb.WriteFile(contextPath(repo, "feat"), "## Goal\nFix it.\n")
		h.run("remove", "feat").mustCode(t, 0)
		got, _ := filepath.Glob(filepath.Join(repo, ".git", "wt", "archive", "feat-*", "context.md"))
		journals, _ := filepath.Glob(filepath.Join(repo, ".git", "wt", "archive", "feat-*", "journal.md"))
		if len(got) != 1 || len(journals) != 1 {
			t.Errorf("archive has %v and %v", got, journals)
		}
	})
}

// --- sessions: Brief, Showing a session, Session document ---

func TestSessionContextInBrief(t *testing.T) {
	record := "schema = \"wt.session.v1\"\nagent = \"claude\"\n[marker]\ntext = \"review\"\nsource = \"user\"\n"
	nextStep := "## Goal\nFix it.\n## Next step\n\n- Write the expiry test\n- Ask about the clock skew\n## Links\n"
	t.Run("brief with a next step", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		h.sb.WriteFile(recordPath(repo, "feat"), record)
		h.sb.WriteFile(contextPath(repo, "feat"), nextStep)
		r := h.run("session", "show", "feat")
		r.mustCode(t, 0)
		if !strings.Contains(r.stdout, "\nmarker    review\nnext      Write the expiry test\nagent     claude\n") {
			t.Errorf("stdout:\n%s", r.stdout)
		}
		for _, l := range []string{"\ncontext   " + contextPath(repo, "feat") + "\n", "\njournal   " + journalPath(repo, "feat") + "\n"} {
			if !strings.Contains(testutil.Comparable(t, r.stdout), testutil.Comparable(t, l)) && !strings.Contains(r.stdout, l) {
				t.Errorf("stdout lacks %q:\n%s", l, r.stdout)
			}
		}
	})
	t.Run("resume prints the next step", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		h.sb.WriteFile(recordPath(repo, "feat"), record)
		h.sb.WriteFile(contextPath(repo, "feat"), nextStep)
		h.activate()
		r := h.run("resume", "feat", "--no-agent")
		r.mustCode(t, 0)
		if !strings.Contains(r.stdout, "\nnext      Write the expiry test\n") {
			t.Errorf("stdout:\n%s", r.stdout)
		}
	})
	t.Run("brief without context", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		r := h.run("session", "show", "feat")
		r.mustCode(t, 0)
		if strings.Contains(r.stdout, "\nnext ") {
			t.Errorf("stdout:\n%s", r.stdout)
		}
	})
	t.Run("next step as JSON", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		h.sb.WriteFile(contextPath(repo, "feat"), nextStep)
		doc := decodeOne(t, h.run("session", "show", "feat", "--json").stdout)
		if doc["next_step"] != "- Write the expiry test\n- Ask about the clock skew" {
			t.Errorf("next_step %q", doc["next_step"])
		}
		if s, _ := doc["context_file"].(string); !strings.HasSuffix(s, "context.md") {
			t.Errorf("context_file %v", doc["context_file"])
		}
		if s, _ := doc["journal_file"].(string); !strings.HasSuffix(s, "journal.md") {
			t.Errorf("journal_file %v", doc["journal_file"])
		}
	})
	t.Run("context without a next step", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		h.sb.WriteFile(contextPath(repo, "feat"), "## Goal\nFix the token refresh.\n")
		doc := decodeOne(t, h.run("session", "show", "feat", "--json").stdout)
		if v, ok := doc["next_step"]; !ok || v != nil {
			t.Errorf("next_step %v", v)
		}
	})
	t.Run("worktree created before sessions", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		doc := decodeOne(t, h.run("session", "show", "feat", "--json").stdout)
		if v, ok := doc["next_step"]; !ok || v != nil {
			t.Errorf("next_step %v", v)
		}
		if _, ok := doc["context_file"].(string); !ok {
			t.Errorf("context_file %v", doc["context_file"])
		}
	})
	t.Run("unreadable context", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("a directory in place of the file is enough elsewhere")
		}
		h := newHarness(t)
		repo, _ := markRepo(h)
		if err := os.MkdirAll(contextPath(repo, "feat"), 0o755); err != nil {
			t.Fatal(err)
		}
		r := h.run("session", "show", "feat")
		r.mustCode(t, 0)
		if !strings.Contains(r.stderr, "context.md") || strings.Contains(r.stdout, "\nnext ") {
			t.Errorf("stdout:\n%s\nstderr:\n%s", r.stdout, r.stderr)
		}
	})
}

// --- Session environment ---

// envLines records, with the OS's shell, the environment of what runs it
// into a file, and returns the argv and a reader of its variables.
func envRecorder(h *harness) ([]string, func() map[string]string) {
	record := h.sb.Path("env.txt")
	argv := shellArgv("env > '"+record+"'", "set > "+record)
	return argv, func() map[string]string {
		h.t.Helper()
		b, err := os.ReadFile(record)
		if err != nil {
			h.t.Fatal(err)
		}
		vars := map[string]string{}
		for _, l := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n") {
			if k, v, ok := strings.Cut(l, "="); ok {
				vars[strings.ToUpper(k)] = v
			}
		}
		return vars
	}
}

func mustBeSessionEnv(t *testing.T, env map[string]string, repo string) {
	t.Helper()
	if env["WT_SESSION"] != "repo:feat" {
		t.Errorf("WT_SESSION = %q", env["WT_SESSION"])
	}
	if got, want := testutil.Comparable(t, env["WT_SESSION_DIR"]), testutil.Comparable(t, filepath.Dir(contextPath(repo, "feat"))); got != want {
		t.Errorf("WT_SESSION_DIR = %q, want %q", got, want)
	}
	if got, want := testutil.Comparable(t, env["WT_CONTEXT_FILE"]), testutil.Comparable(t, contextPath(repo, "feat")); got != want {
		t.Errorf("WT_CONTEXT_FILE = %q, want %q", got, want)
	}
}

func TestSessionEnvironment(t *testing.T) {
	t.Run("environment of an agent", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := cloneRepo(h)
		h.activate()
		argv, env := envRecorder(h)
		h.agentConfig("envtest", argv, "fetch_before_create = false")
		h.run("create", "feat", "--agent=envtest").mustCode(t, 0)
		mustBeSessionEnv(t, env(), repo)
	})
	t.Run("environment of a command", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := cloneRepo(h)
		h.userConfig("fetch_before_create = false\n")
		argv, env := envRecorder(h)
		h.run("create", "feat", "-x", strings.Join(argv[len(argv)-1:], "")).mustCode(t, 0)
		mustBeSessionEnv(t, env(), repo)
	})
	t.Run("no session variables in hooks", func(t *testing.T) {
		h := newHarness(t)
		cloneRepo(h)
		argv, env := envRecorder(h)
		h.userConfig("fetch_before_create = false\n[hooks]\n" + hookLine("post-create", argv[len(argv)-1]))
		h.run("create", "feat", "--no-cd").mustCode(t, 0)
		if _, ok := env()["WT_SESSION"]; ok {
			t.Error("a hook got WT_SESSION")
		}
	})
	t.Run("the agent's env replaces a session variable", func(t *testing.T) {
		h := newHarness(t)
		cloneRepo(h)
		h.activate()
		argv, env := envRecorder(h)
		h.agentConfig("envtest", argv, "fetch_before_create = false", "[agents.envtest.env]", `WT_SESSION = "mine"`)
		h.run("create", "feat", "--agent=envtest").mustCode(t, 0)
		if got := env()["WT_SESSION"]; got != "mine" {
			t.Errorf("WT_SESSION = %q", got)
		}
	})
	t.Run("resume and session run", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		h.activate()
		argv, env := envRecorder(h)
		h.agentConfig("envtest", argv)
		h.run("resume", "feat", "--agent=envtest").mustCode(t, 0)
		mustBeSessionEnv(t, env(), repo)
		if err := os.Remove(h.sb.Path("env.txt")); err != nil {
			t.Fatal(err)
		}
		h.run("session", "run", "feat", "--agent=envtest").mustCode(t, 0)
		mustBeSessionEnv(t, env(), repo)
	})
}

// --- hooks: Variables of hook commands; agents: Running an agent ---

func TestContextFileVariable(t *testing.T) {
	t.Run("context file in a hook", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := cloneRepo(h)
		h.userConfig("fetch_before_create = false\n[hooks]\n" + hookLine("post-create", "echo {context_file}> ctx.txt"))
		path := h.mustCreate("feat", "feat", "--no-cd")
		got := strings.TrimSpace(fileText(t, filepath.Join(path, "ctx.txt")))
		if testutil.Comparable(t, got) != testutil.Comparable(t, contextPath(repo, "feat")) {
			t.Errorf("ctx.txt %q, want %q", got, contextPath(repo, "feat"))
		}
	})
	t.Run("context file before create", func(t *testing.T) {
		h := newHarness(t)
		cloneRepo(h)
		h.userConfig("[hooks]\n" + hookLine("pre-create", "echo {context_file}"))
		r := h.run("list")
		r.mustCode(t, 1)
		mustContain(t, "stderr", r.stderr, "hooks.pre-create", "context_file")
	})
	t.Run("alias", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		h.cwd = feat
		h.aliases(`ctx = "echo {context_file}"`)
		r := h.run("ctx")
		r.mustCode(t, 0)
		if testutil.Comparable(t, strings.TrimSpace(r.stdout)) != testutil.Comparable(t, contextPath(repo, "feat")) {
			t.Errorf("stdout %q", r.stdout)
		}
	})
	t.Run("resume of an agent", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		h.activate()
		h.userConfig("[agents.echo]\ncommand = [\"echo\", \"new\"]\nresume = [\"echo\", \"{context_file}\"]\n")
		r := h.run("resume", "feat", "--agent=echo")
		r.mustCode(t, 0)
		last := lastLine(r.stdout)
		if testutil.Comparable(t, last) != testutil.Comparable(t, contextPath(repo, "feat")) {
			t.Errorf("last line %q", last)
		}
	})
}

func TestAgentContextArguments(t *testing.T) {
	agentWithContext := "[agents.echo]\ncommand = [\"echo\", \"start\"]\ncontext = [\"with\", \"{context_file}\"]\n"
	t.Run("with a context", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		h.activate()
		h.userConfig(agentWithContext)
		h.sb.WriteFile(contextPath(repo, "feat"), "## Goal\nFix it.\n")
		for _, args := range [][]string{{"resume", "feat", "--agent=echo", "--fresh"}, {"session", "run", "feat", "--agent=echo", "--fresh"}} {
			r := h.run(args...)
			r.mustCode(t, 0)
			last := lastLine(r.stdout)
			arg, ok := strings.CutPrefix(last, "start with ")
			if !ok || testutil.Comparable(t, arg) != testutil.Comparable(t, contextPath(repo, "feat")) {
				t.Errorf("wt %v: last line %q, want start with %s", args, last, contextPath(repo, "feat"))
			}
		}
	})
	t.Run("without a context", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		h.activate()
		h.userConfig(agentWithContext)
		for _, args := range [][]string{{"resume", "feat", "--agent=echo", "--fresh"}, {"session", "run", "feat", "--agent=echo", "--fresh"}} {
			r := h.run(args...)
			r.mustCode(t, 0)
			if got := lastLine(r.stdout); got != "start" {
				t.Errorf("wt %v: last line %q", args, got)
			}
		}
	})
	t.Run("create has no context yet", func(t *testing.T) {
		h := newHarness(t)
		cloneRepo(h)
		h.activate()
		h.userConfig("fetch_before_create = false\n" + agentWithContext)
		r := h.run("create", "feat", "--agent=echo")
		r.mustCode(t, 0)
		if got := lastLine(r.stdout); got != "start" {
			t.Errorf("last line %q", got)
		}
	})
}

func TestHelpNamesTheSessionContext(t *testing.T) {
	h := newHarness(t)
	r := h.run("session", "--help")
	r.mustCode(t, 0)
	mustContain(t, "wt session -h", r.stdout, "context.md", "journal.md", "wt session edit", "wt session note", "WT_CONTEXT_FILE")
	r = h.run("session", "note", "--help")
	r.mustCode(t, 0)
	mustContain(t, "wt session note -h", r.stdout, "journal.md", "- <time> <text>", "local time")
	r = h.run("session", "edit", "--help")
	r.mustCode(t, 0)
	mustContain(t, "wt session edit -h", r.stdout, "## Goal", "## Next step", "git var GIT_EDITOR", "--append-system-prompt-file", "--continue")
	r = h.run("session", "show", "--help")
	r.mustCode(t, 0)
	mustContain(t, "wt session show -h", r.stdout, "next", "context_file", "journal_file", "next_step")
	r = h.run("config", "--help")
	r.mustCode(t, 0)
	mustContain(t, "wt config -h", r.stdout, "context = [", "{context_file}", "WT_SESSION_DIR")
}

// --- sessions: Subcommands of session ---

func TestSessionSubcommandCompletions(t *testing.T) {
	h := newHarness(t)
	values, _, _ := h.complete("session", "")
	want := []string{"edit", "note", "run", "show"}
	for _, w := range want {
		if !slices.Contains(values, w) {
			t.Errorf("completions of wt session = %v, want %v", values, want)
		}
	}
}
