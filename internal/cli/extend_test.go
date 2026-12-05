package cli_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jMautone/worktree-manager/internal/testutil"
)

// The tests of the aliases-plugins capability. Aliases run with the
// interpreter of -x, so the command lines here are sh's; the Windows forms
// are in extend_windows_test.go.

func skipOnWindows(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("sh command lines; Windows has its own tests")
	}
}

// aliases writes the user file with an [aliases] table of lines, each
// name = "line" already quoted as TOML.
func (h *harness) aliases(lines ...string) {
	h.t.Helper()
	h.userConfig("[aliases]\n" + strings.Join(lines, "\n") + "\n")
}

// args is an external command that prints each argument on its own line.
func (h *harness) argsProgram(name string) string {
	return h.script(name, `for a in "$@"; do printf '%s\n' "$a"; done`)
}

// --- Alias definitions and resolution ---

func TestAliasOfTheUserFile(t *testing.T) {
	h := newHarness(t)
	h.aliases(`dev = "npm run dev -- --port {branch|hash_port}"`)
	r := h.run("config", "get", "aliases")
	r.mustCode(t, 0)
	if r.stdout != "dev=npm run dev -- --port {branch|hash_port}\n" {
		t.Errorf("stdout = %q", r.stdout)
	}
}

func TestAliasConfigListAndGet(t *testing.T) {
	h := newHarness(t)
	h.aliases(`up = "docker compose up"`, `dev = "npm run dev"`)
	r := h.run("config", "get", "aliases")
	r.mustCode(t, 0)
	if r.stdout != "dev=npm run dev\nup=docker compose up\n" {
		t.Errorf("get = %q", r.stdout)
	}
	r = h.run("config", "list")
	r.mustCode(t, 0)
	line := configListLine(t, r.stdout, "aliases")
	mustContain(t, "line", line, `{ dev = "npm run dev", up = "docker compose up" }`, "user")
}

func TestInvalidAliasName(t *testing.T) {
	h := newHarness(t)
	h.cwd = h.repo()
	h.aliases(`Dev = "echo hi"`)
	r := h.run("list")
	r.mustCode(t, 1)
	mustContain(t, "stderr", r.stderr, "aliases.Dev", h.userConfigPath())
}

func TestAliasUnknownVariable(t *testing.T) {
	h := newHarness(t)
	h.cwd = h.repo()
	h.aliases(`t = "echo {target}"`)
	r := h.run("list")
	r.mustCode(t, 1)
	mustContain(t, "stderr", r.stderr, "aliases.t", h.userConfigPath(), "target")
}

func TestAliasesOfARepositoryAreIgnored(t *testing.T) {
	h := newHarness(t)
	repo := h.repo()
	h.cwd = repo
	h.sb.WriteFile(filepath.Join(repo, ".wt.toml"), "[aliases]\npwn = \"touch pwned\"\n")
	r := h.run("pwn")
	r.mustCode(t, 2)
	mustContain(t, "stderr", r.stderr, `"aliases"`, ".wt.toml", `unknown command "pwn"`)
	if exists(filepath.Join(repo, "pwned")) {
		t.Error("the repository's alias ran")
	}
	r = h.run("config", "get", "aliases")
	r.mustCode(t, 0)
	if r.stdout != "" {
		t.Errorf("config get aliases = %q", r.stdout)
	}
}

func TestAliasWithTheNameOfACommand(t *testing.T) {
	h := newHarness(t)
	h.cwd = h.repo()
	h.aliases(`list = "echo mine"`)
	r := h.run("list")
	r.mustCode(t, 0)
	if strings.Contains(r.stdout, "mine") {
		t.Errorf("the alias ran: %q", r.stdout)
	}
}

func TestAliasBeforeAnExternalCommand(t *testing.T) {
	skipOnWindows(t)
	h := newHarness(t)
	h.isolatePath()
	h.script("wt-hi", "echo external")
	h.aliases(`hi = "echo alias"`)
	r := h.run("hi")
	r.mustCode(t, 0)
	if r.stdout != "alias\n" {
		t.Errorf("stdout = %q", r.stdout)
	}
}

func TestLauncherPluginIsNotACommand(t *testing.T) {
	skipOnWindows(t)
	h := newHarness(t)
	h.isolatePath()
	ran := h.sb.Path("ran")
	h.script("wt-launch-rec", "touch "+ran)
	r := h.run("launch-rec")
	r.mustCode(t, 2)
	mustContain(t, "stderr", r.stderr, `unknown command "launch-rec"`)
	if exists(ran) {
		t.Error("wt-launch-rec ran")
	}
}

func TestNameWithUpperCase(t *testing.T) {
	skipOnWindows(t)
	h := newHarness(t)
	h.isolatePath()
	h.script("wt-hi", "echo hi")
	h.script("wt-Hi", "echo upper")
	r := h.run("Hi")
	r.mustCode(t, 2)
	mustContain(t, "stderr", r.stderr, `unknown command "Hi"`)
}

func TestUnknownNameWithAnInvalidConfiguration(t *testing.T) {
	h := newHarness(t)
	h.userConfig("not toml [\n")
	r := h.run("nope")
	r.mustCode(t, 1)
	mustContain(t, "stderr", r.stderr, h.userConfigPath())

	r = h.run("version")
	r.mustCode(t, 0)
}

func TestUnknownCommandsKeepTheirErrors(t *testing.T) {
	h := newHarness(t)
	h.isolatePath()
	r := h.run("lsit")
	r.mustCode(t, 2)
	mustContain(t, "stderr", r.stderr, `unknown command "lsit"`, `did you mean "list"?`)
	if r.stdout != "" {
		t.Errorf("stdout = %q", r.stdout)
	}
	r = h.run("--bogus", "x")
	r.mustCode(t, 2)
	mustContain(t, "stderr", r.stderr, "--bogus")
	r = h.run("nope")
	r.mustCode(t, 2)
	mustContain(t, "stderr", r.stderr, `unknown command "nope"`)
}

func TestUnknownCommandCloseToAnAlias(t *testing.T) {
	h := newHarness(t)
	h.aliases(`deploy = "echo deploy"`)
	r := h.run("deplyo")
	r.mustCode(t, 2)
	mustContain(t, "stderr", r.stderr, `unknown command "deplyo"`, `did you mean "deploy"?`)
}

// --- Arguments and running ---

func TestAliasArgumentsKeptWhole(t *testing.T) {
	skipOnWindows(t)
	h := newHarness(t)
	h.isolatePath()
	p := h.argsProgram("p-args")
	h.aliases(`p = "` + p + ` {args}"`)
	r := h.run("p", "a b", "$HOME", "it's", "--json")
	r.mustCode(t, 0)
	if r.stdout != "a b\n$HOME\nit's\n--json\n" {
		t.Errorf("stdout = %q", r.stdout)
	}
}

func TestAliasArguments(t *testing.T) {
	skipOnWindows(t)
	for _, tc := range []struct {
		name, alias string
		args        []string
		want        string
	}{
		{"appended", `say = "echo said"`, []string{"say", "hi"}, "said hi\n"},
		{"filter on the arguments", `low = "echo {args|lower}"`, []string{"low", "A", "B"}, "a b\n"},
		{"no arguments", `e = "echo [{args}]"`, []string{"e"}, "[]\n"},
		{"global flag after an alias", `say = "echo {args}"`, []string{"say", "--dry-run"}, "--dry-run\n"},
		{"help flag after an alias", `say = "echo {args}"`, []string{"say", "-h"}, "-h\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			h.aliases(tc.alias)
			r := h.run(tc.args...)
			r.mustCode(t, 0)
			if r.stdout != tc.want {
				t.Errorf("stdout = %q, want %q", r.stdout, tc.want)
			}
		})
	}
}

func TestAliasVariablesOfTheWorktree(t *testing.T) {
	skipOnWindows(t)
	h := newHarness(t)
	repo := h.repo()
	h.cwd = repo
	h.userConfig("create_cd = false\n[aliases]\nport = \"echo {branch} {branch|hash_port} {name} {marker} {var.ticket}\"\n")
	feat := h.mustCreate("feat", "feat")
	h.cwd = feat
	h.run("mark", "feat", "review").mustCode(t, 0)
	h.run("var", "feat", "ticket=ABC-1").mustCode(t, 0)
	r := h.run("port")
	r.mustCode(t, 0)
	if r.stdout != "feat 15681 feat review ABC-1\n" {
		t.Errorf("stdout = %q", r.stdout)
	}
}

func TestAliasWorkingDirectory(t *testing.T) {
	skipOnWindows(t)
	h := newHarness(t)
	repo := h.repo()
	docs := filepath.Join(repo, "docs")
	if err := os.Mkdir(docs, 0o755); err != nil {
		t.Fatal(err)
	}
	h.aliases(`here = "pwd -P"`)
	h.cwd = docs
	r := h.run("here")
	r.mustCode(t, 0)
	if got := strings.TrimSpace(r.stdout); testutil.Comparable(t, got) != testutil.Comparable(t, docs) {
		t.Errorf("pwd = %q, want %q", got, docs)
	}
	h.cwd = h.sb.Path("outside")
	r = h.run("-C", repo, "here")
	r.mustCode(t, 0)
	if got := strings.TrimSpace(r.stdout); testutil.Comparable(t, got) != testutil.Comparable(t, repo) {
		t.Errorf("pwd with -C = %q, want %q", got, repo)
	}
}

func TestAliasExitCode(t *testing.T) {
	skipOnWindows(t)
	h := newHarness(t)
	h.aliases(`fail = "exit 4"`, `sig = "kill -INT $$"`)
	h.run("fail").mustCode(t, 4)
	h.run("sig").mustCode(t, 130)
}

func TestAliasOutsideARepository(t *testing.T) {
	h := newHarness(t)
	h.aliases(`hi = "echo hi"`, `b = "echo {branch}"`)
	r := h.run("hi")
	r.mustCode(t, 0)
	if strings.TrimSpace(r.stdout) != "hi" {
		t.Errorf("stdout = %q", r.stdout)
	}
	ran := h.sb.Path("outside", "ran")
	h.aliases(`b = "echo {branch} > ` + filepath.ToSlash(ran) + `"`)
	r = h.run("b")
	r.mustCode(t, 3)
	mustContain(t, "stderr", r.stderr, "alias b")
	if exists(ran) {
		t.Error("the alias ran outside a repository")
	}
}

func TestAliasShellStaysWhereItIs(t *testing.T) {
	skipOnWindows(t)
	h := newHarness(t)
	h.cwd = h.repo()
	directive := h.activate()
	env := h.sb.Path("env.txt")
	h.aliases(`go = "cd .. && env > ` + env + `"`)
	h.run("go").mustCode(t, 0)
	if got := readDirective(t, directive); got != "" {
		t.Errorf("directive = %q, want nothing", got)
	}
	b, err := os.ReadFile(env)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"WT_DIRECTIVE_CD_FILE", "WT_PREVIOUS_DIR"} {
		if strings.Contains(string(b), v+"=") {
			t.Errorf("the alias received %s", v)
		}
	}
}

// --- External commands ---

func TestExternalCommandArguments(t *testing.T) {
	skipOnWindows(t)
	h := newHarness(t)
	h.isolatePath()
	h.argsProgram("wt-args")
	r := h.run("args", "a b", "--dry-run", "-C", "x")
	r.mustCode(t, 0)
	if r.stdout != "a b\n--dry-run\n-C\nx\n" {
		t.Errorf("stdout = %q", r.stdout)
	}
	r = h.run("args", "-h")
	r.mustCode(t, 0)
	if r.stdout != "-h\n" {
		t.Errorf("stdout of -h = %q", r.stdout)
	}
}

func TestExternalCommandExitCode(t *testing.T) {
	skipOnWindows(t)
	h := newHarness(t)
	h.isolatePath()
	h.script("wt-fail", "exit 5")
	h.run("fail").mustCode(t, 5)
}

func TestExternalCommandProtocolVariables(t *testing.T) {
	skipOnWindows(t)
	h := newHarness(t)
	h.isolatePath()
	h.activate()
	env := h.sb.Path("env.txt")
	// export -p, a builtin: the isolated PATH has no env on macOS.
	h.script("wt-env", "export -p > "+env)
	h.run("env").mustCode(t, 0)
	b, err := os.ReadFile(env)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "WT_DIRECTIVE_CD_FILE=") || strings.Contains(string(b), "WT_PREVIOUS_DIR=") {
		t.Errorf("the external command received a protocol variable:\n%s", b)
	}
}

// --- Global flags before the name ---

func TestDryRunOfAnAlias(t *testing.T) {
	skipOnWindows(t)
	h := newHarness(t)
	repo := h.repo()
	h.cwd = repo
	ran := filepath.Join(repo, "ran")
	h.aliases(`say = "echo {args} > ` + ran + `"`)
	r := h.run("--dry-run", "say", "a b")
	r.mustCode(t, 0)
	if want := "would run echo 'a b' > " + ran + " in " + repo + "\n"; r.stdout != want {
		t.Errorf("stdout = %q, want %q", r.stdout, want)
	}
	if exists(ran) {
		t.Error("the alias ran")
	}
}

func TestDryRunOfAnExternalCommand(t *testing.T) {
	skipOnWindows(t)
	h := newHarness(t)
	bin := h.isolatePath()
	ran := h.sb.Path("ran")
	h.script("wt-hi", "touch "+ran)
	r := h.run("--dry-run", "hi", "x")
	r.mustCode(t, 0)
	if want := "would run " + filepath.Join(bin, "wt-hi") + " x in " + h.cwd + "\n"; r.stdout != want {
		t.Errorf("stdout = %q, want %q", r.stdout, want)
	}
	if exists(ran) {
		t.Error("wt-hi ran")
	}
}

func TestJSONBeforeAnAlias(t *testing.T) {
	h := newHarness(t)
	h.aliases(`hi = "echo hi"`)
	r := h.run("--json", "hi")
	r.mustCode(t, 2)
	if r.stdout != "" {
		t.Errorf("stdout = %q", r.stdout)
	}
	doc := decodeOne(t, r.stderr)
	if doc["schema"] != "wt.error.v1" || doc["code"] != float64(2) {
		t.Errorf("stderr = %v", doc)
	}
}

func TestNoColorBeforeAnAlias(t *testing.T) {
	skipOnWindows(t)
	h := newHarness(t)
	h.sb.Setenv("NO_COLOR", "")
	env := h.sb.Path("env.txt")
	h.aliases(`env = "env > ` + env + `"`)
	h.run("--no-color", "env").mustCode(t, 0)
	b, err := os.ReadFile(env)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "NO_COLOR=1\n") {
		t.Errorf("NO_COLOR=1 not in the environment:\n%s", b)
	}
}

// --- wt help ---

func TestHelpOfAnAlias(t *testing.T) {
	h := newHarness(t)
	h.aliases(`dev = "npm run dev"`)
	r := h.run("help", "dev")
	r.mustCode(t, 0)
	if r.stdout != "dev is an alias for: npm run dev\n" {
		t.Errorf("stdout = %q", r.stdout)
	}
}

func TestHelpOfAnExternalCommand(t *testing.T) {
	skipOnWindows(t)
	h := newHarness(t)
	bin := h.isolatePath()
	ran := h.sb.Path("ran")
	h.script("wt-hi", "touch "+ran)
	r := h.run("help", "hi")
	r.mustCode(t, 0)
	if want := "hi is the external command " + filepath.Join(bin, "wt-hi") + "\n"; r.stdout != want {
		t.Errorf("stdout = %q, want %q", r.stdout, want)
	}
	if exists(ran) {
		t.Error("wt-hi ran")
	}
}

func TestUnknownHelpTopic(t *testing.T) {
	h := newHarness(t)
	h.isolatePath()
	r := h.run("help", "nope")
	r.mustCode(t, 2)
	mustContain(t, "stderr", r.stderr, `unknown help topic "nope"`)
}

// --- Filters through the commands (path-templates) ---

func TestFiltersInCommands(t *testing.T) {
	skipOnWindows(t)
	t.Run("port of a branch", func(t *testing.T) {
		h := newHarness(t)
		h.cwd = h.repo()
		h.userConfig("create_cd = false\n[hooks]\npost-create = [\"echo {branch|hash_port} > port.txt\"]\n")
		p := h.mustCreate("feat", "feat")
		mustFile(t, filepath.Join(p, "port.txt"), "15681\n")
	})
	t.Run("same port on every OS", func(t *testing.T) {
		h := newHarness(t)
		h.cwd = h.repo()
		h.userConfig("create_cd = false\nworktree_path = \"{repo_parent}/{name}-{branch|hash_port}\"\n")
		p := h.mustCreate("feat", "feat")
		if filepath.Base(p) != "feat-15681" {
			t.Errorf("path = %q", p)
		}
	})
	t.Run("codename of a branch", func(t *testing.T) {
		h := newHarness(t)
		h.cwd = h.repo()
		h.userConfig("create_cd = false\nworktree_path = \"{repo_parent}/{repo}.worktrees/{branch|codename(2)}\"\n")
		p := h.mustCreate("feat", "feat")
		if filepath.Base(p) != "pink-gorilla" || filepath.Base(filepath.Dir(p)) != "repo.worktrees" {
			t.Errorf("path = %q", p)
		}
	})
	t.Run("default number of words", func(t *testing.T) {
		h := newHarness(t)
		h.cwd = h.repo()
		h.userConfig("create_cd = false\n[hooks]\npost-create = [\"echo {branch|codename} > name.txt\"]\n")
		p := h.mustCreate("feat", "feat")
		mustFile(t, filepath.Join(p, "name.txt"), "pink-gorilla\n")
	})
	t.Run("number of words out of range", func(t *testing.T) {
		h := newHarness(t)
		h.cwd = h.repo()
		h.userConfig("worktree_path = \"{repo_parent}/{name|codename(9)}\"\n")
		r := h.run("list")
		r.mustCode(t, 1)
		mustContain(t, "stderr", r.stderr, "worktree_path", h.userConfigPath(), "codename(9)")
	})
	t.Run("argument to a filter that takes none", func(t *testing.T) {
		h := newHarness(t)
		h.cwd = h.repo()
		h.userConfig("worktree_path = \"{repo_parent}/{name|sanitize(2)}\"\n")
		r := h.run("list")
		r.mustCode(t, 1)
		mustContain(t, "stderr", r.stderr, "worktree_path", h.userConfigPath(), "sanitize(2)")
	})
}

func mustFile(t *testing.T, path, want string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != want {
		t.Errorf("%s = %q, want %q", path, b, want)
	}
}

// --- Completions (shell-integration) ---

func TestCompletionOfAliasesAndExternalCommands(t *testing.T) {
	skipOnWindows(t)
	h := newHarness(t)
	h.isolatePath()
	h.script("wt-doc", "true")
	h.script("wt-launch-rec", "true")
	h.script("wt-list", "true")
	h.aliases(`deploy = "echo deploy"`, `list = "echo mine"`)
	offered, _, directive := h.completeDesc("d")
	if offered["deploy"] != "alias" || offered["doc"] != "external command" {
		t.Errorf("offered = %v", offered)
	}
	if _, ok := offered["doctor"]; !ok {
		t.Errorf("doctor not offered: %v", offered)
	}
	if directive != ":4" {
		t.Errorf("directive = %s", directive)
	}
	offered, _, _ = h.completeDesc("l")
	if d, ok := offered["list"]; !ok || d == "alias" || d == "external command" {
		t.Errorf("list = %q, %v, want the command of wt once", d, ok)
	}
	offered, _, _ = h.completeDesc("")
	if _, ok := offered["launch-rec"]; ok {
		t.Error("launch-rec offered")
	}
}

func TestCompletionOfTheArgumentsOfAnAlias(t *testing.T) {
	h := newHarness(t)
	h.aliases(`dev = "npm run dev"`)
	_, order, directive := h.completeDesc("dev", "no")
	if len(order) != 0 || directive != ":0" {
		t.Errorf("offered %q with directive %s, want the shell's default (:0)", order, directive)
	}
}

func TestCompletionWithAnInvalidConfiguration(t *testing.T) {
	skipOnWindows(t)
	h := newHarness(t)
	h.isolatePath()
	h.script("wt-doc", "true")
	h.userConfig("not toml [\n")
	offered, _, _ := h.completeDesc("d")
	if offered["doc"] != "external command" {
		t.Errorf("offered = %v", offered)
	}
}

func TestHelpMentionsAliasesAndExternalCommands(t *testing.T) {
	h := newHarness(t)
	r := h.run("--help")
	r.mustCode(t, 0)
	mustContain(t, "wt --help", r.stdout, "[aliases]", "wt-<name>", `"wt help <name>"`)
	r = h.run("config", "--help")
	r.mustCode(t, 0)
	mustContain(t, "wt config --help", r.stdout, "[aliases]", "{args}", "hash_port", "codename(n)")
}
