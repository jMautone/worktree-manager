package cli_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/jMautone/worktree-manager/internal/cli"
	"github.com/jMautone/worktree-manager/internal/testutil"
)

// isolatePath leaves on the sandbox's PATH only <sandbox>/bin and the
// directories of sh and git, so that the agents installed on the machine
// that runs the tests are not found. It returns <sandbox>/bin.
func (h *harness) isolatePath() string {
	h.t.Helper()
	bin := h.sb.Path("bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		h.t.Fatal(err)
	}
	dirs := []string{bin}
	for _, prog := range []string{"sh", "git"} {
		if p, err := exec.LookPath(prog); err == nil {
			dirs = append(dirs, filepath.Dir(p))
		}
	}
	h.sb.Setenv("PATH", strings.Join(dirs, string(os.PathListSeparator)))
	return bin
}

// script writes an executable sh script at <sandbox>/bin/<name>.
func (h *harness) script(name, body string) string {
	h.t.Helper()
	if runtime.GOOS == "windows" {
		h.t.Skip("the program is an sh script; Windows has its own tests")
	}
	p := h.sb.Path("bin", name)
	h.sb.WriteFile(p, "#!/bin/sh\n"+body+"\n")
	if err := os.Chmod(p, 0o755); err != nil {
		h.t.Fatal(err)
	}
	return p
}

// sections are the lines of each section of a report, by the section's
// name (the first word of its title), without the title.
func sections(stdout string) map[string][]string {
	out := map[string][]string{}
	current := ""
	for _, line := range strings.Split(stdout, "\n") {
		switch {
		case line == "":
			current = ""
		case !strings.HasPrefix(line, " "):
			current = strings.Fields(line)[0]
			if _, ok := out[current]; !ok {
				out[current] = []string{}
			}
		default:
			out[current] = append(out[current], line)
		}
	}
	return out
}

// mustHaveLine fails unless a line of the section contains every word.
func mustHaveLine(t *testing.T, stdout, section string, words ...string) {
	t.Helper()
	for _, line := range sections(stdout)[section] {
		ok := true
		for _, w := range words {
			if !strings.Contains(line, w) {
				ok = false
				break
			}
		}
		if ok {
			return
		}
	}
	t.Errorf("section %s has no line with %q:\n%s", section, words, stdout)
}

// sectionNames are the sections of a report, in order.
func sectionNames(stdout string) []string {
	var names []string
	for _, line := range strings.Split(strings.TrimSuffix(stdout, "\n"), "\n") {
		if line != "" && !strings.HasPrefix(line, " ") {
			names = append(names, strings.Fields(line)[0])
		}
	}
	// The last one is the summary.
	if len(names) > 0 {
		names = names[:len(names)-1]
	}
	return names
}

// --- doctor: command line, report, exit code ---

func TestDoctorCommandLine(t *testing.T) {
	t.Run("outside a repository", func(t *testing.T) {
		h := newHarness(t)
		h.isolatePath() // no external command on the PATH
		h.activate()
		r := h.run("doctor")
		r.mustCode(t, 0)
		if got := strings.Join(sectionNames(r.stdout), " "); got != "git shell config" {
			t.Errorf("sections %q:\n%s", got, r.stdout)
		}
	})
	t.Run("extra argument", func(t *testing.T) {
		h := newHarness(t)
		r := h.run("doctor", "agents")
		r.mustCode(t, 2)
		mustContain(t, "stderr", r.stderr, `"agents"`)
		if r.stdout != "" {
			t.Errorf("stdout %q", r.stdout)
		}
	})
	t.Run("report of a clean machine", func(t *testing.T) {
		h := newHarness(t)
		h.isolatePath()
		h.activate()
		r := h.run("doctor")
		r.mustCode(t, 0)
		lines := strings.Split(r.stdout, "\n")
		if lines[0] != "git" || !strings.Contains(lines[1], "ok") || !strings.Contains(lines[1], "git version") {
			t.Errorf("report:\n%s", r.stdout)
		}
		if lastLine(r.stdout) != "no problems found" || r.stderr != "" {
			t.Errorf("stdout:\n%s\nstderr %q", r.stdout, r.stderr)
		}
	})
	t.Run("summary with warnings", func(t *testing.T) {
		h := newHarness(t)
		h.activate()
		missing := filepath.Join(h.sb.Root, "does", "not", "exist")
		h.userConfig("repos_root = " + tomlArray(missing) + "\n")
		r := h.run("doctor")
		r.mustCode(t, 0)
		if lastLine(r.stdout) != "1 warning" {
			t.Errorf("report:\n%s", r.stdout)
		}
		mustHaveLine(t, r.stdout, "repos_root", "warning", missing)
	})
	t.Run("one error", func(t *testing.T) {
		h := newHarness(t)
		h.activate()
		h.isolatePath()
		h.userConfig("agent = \"aider\"\n[agents.aider]\ncommand = [\"wt-no-such-agent\"]\n")
		r := h.run("doctor")
		r.mustCode(t, 1)
		mustHaveLine(t, r.stdout, "agents", "error", "aider", "wt-no-such-agent")
		if lastLine(r.stdout) != "1 error" || lastLine(r.stderr) != "wt: 1 error found" {
			t.Errorf("stdout:\n%s\nstderr %q", r.stdout, r.stderr)
		}
	})
	t.Run("nothing is written", func(t *testing.T) {
		h := newHarness(t)
		repo := h.repo()
		feat := h.sb.Path("feat")
		h.sb.AddWorktree(repo, feat, "feat")
		h.cwd = repo
		h.run("mark", "feat", "wip").mustCode(t, 0)
		h.sb.Git(repo, "worktree", "remove", "--force", feat)
		for _, args := range [][]string{{"doctor"}, {"doctor", "--dry-run"}} {
			h.run(args...)
			if ids, _ := os.ReadDir(filepath.Join(repo, ".git", "wt", "sessions")); len(ids) != 1 {
				t.Errorf("%v: records %v", args, ids)
			}
		}
	})
}

func TestDoctorJSON(t *testing.T) {
	t.Run("clean diagnosis", func(t *testing.T) {
		h := newHarness(t)
		h.activate()
		r := h.run("doctor", "--json")
		r.mustCode(t, 0)
		doc := decodeOne(t, r.stdout)
		checks, _ := doc["checks"].([]any)
		if doc["schema"] != "wt.doctor.v1" || doc["errors"] != 0.0 || doc["warnings"] != 0.0 || len(checks) == 0 {
			t.Fatalf("document %v", doc)
		}
		first, _ := checks[0].(map[string]any)
		if first["section"] != "git" || first["subject"] != "git" || first["status"] != "ok" {
			t.Errorf("first check %v", first)
		}
	})
	t.Run("broken configuration", func(t *testing.T) {
		h := newHarness(t)
		h.userConfig("this is = not toml [\n")
		r := h.run("doctor", "--json")
		r.mustCode(t, 1)
		doc := decodeOne(t, r.stdout)
		if doc["schema"] != "wt.doctor.v1" || doc["errors"] != 1.0 || r.stderr != "" {
			t.Fatalf("document %v, stderr %q", doc, r.stderr)
		}
		found := false
		for _, c := range doc["checks"].([]any) {
			c := c.(map[string]any)
			if c["section"] == "config" && c["status"] == "error" {
				found = true
			}
		}
		if !found {
			t.Errorf("no config error in %v", doc)
		}
	})
	// cli-contract: "JSON of a diagnosis with an error".
	t.Run("diagnosis with an error", func(t *testing.T) {
		h := newHarness(t)
		h.isolatePath()
		h.userConfig("agent = \"aider\"\n[agents.aider]\ncommand = [\"wt-no-such-agent\"]\n")
		r := h.run("doctor", "--json")
		r.mustCode(t, 1)
		if doc := decodeOne(t, r.stdout); doc["schema"] != "wt.doctor.v1" || r.stderr != "" {
			t.Errorf("document %v, stderr %q", doc, r.stderr)
		}
	})
}

// --- doctor: git, shell, config ---

// fakeGit puts a git that reports version on the test process's PATH: the
// git runner looks for git there. Any other git command fails.
func fakeGit(t *testing.T, h *harness, version string) {
	t.Helper()
	h.script("git", `if [ "$1" = version ]; then echo "git version `+version+`"; exit 0; fi; exit 1`)
	t.Setenv("PATH", h.sb.Path("bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestDoctorGit(t *testing.T) {
	t.Run("git missing", func(t *testing.T) {
		h := newHarness(t)
		h.cwd = h.repo()
		t.Setenv("PATH", "")
		r := h.run("doctor")
		r.mustCode(t, 1)
		mustHaveLine(t, r.stdout, "git", "error", "git not found")
		if strings.Contains(r.stdout, "\nrepository") {
			t.Errorf("repository section without git:\n%s", r.stdout)
		}
	})
	t.Run("too old to tell integration", func(t *testing.T) {
		h := newHarness(t)
		fakeGit(t, h, "2.37.1")
		r := h.run("doctor")
		r.mustCode(t, 0)
		mustHaveLine(t, r.stdout, "git", "warning", "git version 2.37.1")
		mustHaveLine(t, r.stdout, "git", "hint:", "2.38")
	})
	t.Run("too old for wt", func(t *testing.T) {
		h := newHarness(t)
		fakeGit(t, h, "2.30.0")
		r := h.run("doctor")
		r.mustCode(t, 1)
		mustHaveLine(t, r.stdout, "git", "error", "git version 2.30.0")
		mustHaveLine(t, r.stdout, "git", "hint:", "2.36")
	})
}

func TestDoctorShell(t *testing.T) {
	t.Run("through the function", func(t *testing.T) {
		h := newHarness(t)
		h.activate()
		r := h.run("doctor")
		mustHaveLine(t, r.stdout, "shell", "ok", "function", "active")
	})
	t.Run("without the function (macOS, Linux)", func(t *testing.T) {
		h := newHarness(t)
		h.goos = "darwin"
		h.sb.Setenv("SHELL", "/bin/zsh")
		r := h.run("doctor")
		r.mustCode(t, 0)
		mustHaveLine(t, r.stdout, "shell", "warning", "function")
		mustHaveLine(t, r.stdout, "shell", "hint:", `eval "$(git-wt shell init zsh)"`, "~/.zshrc")
	})
	t.Run("without the function (Windows)", func(t *testing.T) {
		h := newHarness(t)
		h.goos = "windows"
		r := h.run("doctor")
		mustHaveLine(t, r.stdout, "shell", "hint:", "Invoke-Expression (& git-wt shell init pwsh | Out-String)", "$PROFILE")
	})
}

func TestDoctorConfig(t *testing.T) {
	t.Run("no configuration file", func(t *testing.T) {
		h := newHarness(t)
		r := h.run("doctor")
		mustHaveLine(t, r.stdout, "config", "ok", "user file", h.userConfigPath(), "(not found, using the defaults)")
	})
	t.Run("invalid configuration", func(t *testing.T) {
		h := newHarness(t)
		h.cwd = h.repo()
		file := h.userConfig("create_cd = \"false\"\nrepos_root = " + tomlArray(h.sb.Root) + "\n")
		r := h.run("doctor")
		r.mustCode(t, 1)
		mustHaveLine(t, r.stdout, "config", "error", "create_cd", file)
		if got := strings.Join(sectionNames(r.stdout), " "); got != "git shell config" {
			t.Errorf("sections %q:\n%s", got, r.stdout)
		}
	})
	t.Run("warning of the configuration", func(t *testing.T) {
		h := newHarness(t)
		h.userConfig("terminal = \"warp\"\n")
		r := h.run("doctor")
		r.mustCode(t, 0)
		mustHaveLine(t, r.stdout, "config", "warning", "terminal", "[profiles.<name>]")
		if strings.Contains(r.stderr, "wt: warning:") {
			t.Errorf("stderr %q", r.stderr)
		}
	})
	t.Run("repository file", func(t *testing.T) {
		h := newHarness(t)
		repo := h.repo()
		h.sb.WriteFile(filepath.Join(repo, ".wt.toml"), "default_base = \"main\"\n")
		h.cwd = repo
		r := h.run("doctor")
		mustHaveLine(t, r.stdout, "config", "ok", "repository file", ".wt.toml")
	})
}

// --- doctor: roots, agents, launchers ---

func TestDoctorRoots(t *testing.T) {
	h := newHarness(t)
	h.activate()
	existing := h.sb.Path("GIT")
	if err := os.Mkdir(existing, 0o755); err != nil {
		t.Fatal(err)
	}
	missing := h.sb.Path("usb", "repos")
	h.userConfig("repos_root = " + tomlArray(existing, missing) + "\n")
	r := h.run("doctor")
	r.mustCode(t, 0)
	lines := sections(r.stdout)["repos_root"]
	if len(lines) != 2 || !strings.Contains(lines[0], "ok") || !strings.Contains(lines[0], existing) ||
		!strings.Contains(lines[1], "warning") || !strings.Contains(lines[1], missing) {
		t.Errorf("repos_root:\n%s", r.stdout)
	}
}

func TestDoctorAgents(t *testing.T) {
	t.Run("presets that are not used", func(t *testing.T) {
		h := newHarness(t)
		h.isolatePath()
		r := h.run("doctor")
		r.mustCode(t, 0)
		if _, ok := sections(r.stdout)["agents"]; ok {
			t.Errorf("agents section:\n%s", r.stdout)
		}
	})
	t.Run("default agent not installed", func(t *testing.T) {
		h := newHarness(t)
		h.isolatePath()
		h.userConfig("agent = \"codex\"\n")
		r := h.run("doctor")
		r.mustCode(t, 1)
		mustHaveLine(t, r.stdout, "agents", "error", "codex")
		mustHaveLine(t, r.stdout, "agents", "hint:", "agents.codex.command")
	})
	t.Run("agent of a profile", func(t *testing.T) {
		h := newHarness(t)
		h.isolatePath()
		prog := h.script("aider", "exit 0")
		h.userConfig("[profiles.spike]\nagent = \"aider\"\n[agents.aider]\ncommand = [\"aider\"]\n")
		r := h.run("doctor")
		mustHaveLine(t, r.stdout, "agents", "ok", "aider", prog)
	})
	t.Run("agent recorded in a session", func(t *testing.T) {
		h := newHarness(t)
		h.isolatePath()
		repo, _ := cloneRepo(h)
		h.script("fakegemini", "exit 0")
		h.userConfig("[agents.gemini]\ncommand = [\"fakegemini\"]\n")
		h.run("create", "feat", "--agent=gemini", "--no-cd").mustCode(t, 0)
		h.userConfig("")
		h.cwd = repo
		r := h.run("doctor")
		r.mustCode(t, 1)
		mustHaveLine(t, r.stdout, "agents", "error", "gemini")
	})
	t.Run("program written as a template", func(t *testing.T) {
		h := newHarness(t)
		h.userConfig("agent = \"local\"\n[agents.local]\ncommand = [\"{repo_path}/bin/agent\"]\n")
		r := h.run("doctor")
		r.mustCode(t, 0)
		mustHaveLine(t, r.stdout, "agents", "skipped", "local", "{repo_path}/bin/agent")
	})
	t.Run("version of an agent", func(t *testing.T) {
		h := newHarness(t)
		h.isolatePath()
		h.script("fake", "exit 0")
		h.script("fake-version", `echo; echo "  fake 1.2.3  "`)
		h.userConfig("agent = \"fake\"\n[agents.fake]\ncommand = [\"fake\"]\ndetect = [\"fake-version\"]\n")
		r := h.run("doctor")
		r.mustCode(t, 0)
		mustHaveLine(t, r.stdout, "agents", "ok", "fake", "fake 1.2.3")
	})
	t.Run("agent that does not start", func(t *testing.T) {
		h := newHarness(t)
		h.isolatePath()
		h.script("fake", "exit 0")
		h.script("fake-version", `echo "node 18 is too old" >&2; exit 1`)
		h.userConfig("agent = \"fake\"\n[agents.fake]\ncommand = [\"fake\"]\ndetect = [\"fake-version\"]\n")
		r := h.run("doctor")
		r.mustCode(t, 1)
		mustHaveLine(t, r.stdout, "agents", "error", "fake", "detect", "1", "node 18 is too old")
	})
	t.Run("detect with the agent's environment", func(t *testing.T) {
		h := newHarness(t)
		h.isolatePath()
		h.script("fake", "exit 0")
		h.script("fake-home", `echo "$FAKE_HOME"`)
		h.userConfig("agent = \"fake\"\n[agents.fake]\ncommand = [\"fake\"]\ndetect = [\"fake-home\"]\nenv = { FAKE_HOME = \"/opt/fake\" }\n")
		r := h.run("doctor")
		mustHaveLine(t, r.stdout, "agents", "ok", "fake", "/opt/fake")
	})
	t.Run("detect that does not finish (macOS, Linux)", func(t *testing.T) {
		h := newHarness(t)
		h.isolatePath()
		h.script("fake", "exit 0")
		defer cli.SetDetectTimeout(300 * time.Millisecond)()
		h.userConfig("agent = \"fake\"\n[agents.fake]\ncommand = [\"fake\"]\ndetect = [\"sleep\", \"60\"]\n")
		if p, err := exec.LookPath("sleep"); err == nil {
			h.sb.Setenv("PATH", h.sb.Getenv("PATH")+string(os.PathListSeparator)+filepath.Dir(p))
		}
		start := time.Now()
		r := h.run("doctor")
		r.mustCode(t, 1)
		if d := time.Since(start); d > 30*time.Second {
			t.Errorf("took %s", d)
		}
		mustHaveLine(t, r.stdout, "agents", "error", "fake", "did not finish in 10 seconds")
	})
}

func TestDoctorLaunchers(t *testing.T) {
	t.Run("default entries that are not used (macOS)", func(t *testing.T) {
		h := newHarness(t)
		h.goos = "darwin"
		defer cli.HideApplications(h.sb.Root)()
		r := h.run("doctor")
		r.mustCode(t, 0)
		if _, ok := sections(r.stdout)["launchers"]; ok {
			t.Errorf("launchers section:\n%s", r.stdout)
		}
	})
	t.Run("editor not installed", func(t *testing.T) {
		h := newHarness(t)
		h.isolatePath()
		h.userConfig("[launchers.code]\ncommand = [\"wt-no-such-editor\", \"{path}\"]\n")
		r := h.run("doctor")
		r.mustCode(t, 1)
		mustHaveLine(t, r.stdout, "launchers", "error", "code", "wt-no-such-editor")
		mustHaveLine(t, r.stdout, "launchers", "hint:", "launchers.code.command")
	})
	t.Run("plugin not installed", func(t *testing.T) {
		h := newHarness(t)
		h.isolatePath()
		h.userConfig("[launchers.n]\nplugin = \"none\"\n")
		r := h.run("doctor")
		r.mustCode(t, 1)
		mustHaveLine(t, r.stdout, "launchers", "error", "n", "wt-launch-none")
	})
	t.Run("preset of another operating system (macOS)", func(t *testing.T) {
		h := newHarness(t)
		h.goos = "darwin"
		h.userConfig("[launchers.win]\npreset = \"pwsh\"\n")
		r := h.run("doctor")
		r.mustCode(t, 0)
		mustHaveLine(t, r.stdout, "launchers", "warning", "win", "pwsh", "macOS")
	})
	t.Run("warp of a profile not installed (macOS)", func(t *testing.T) {
		h := newHarness(t)
		h.goos = "darwin"
		defer cli.HideApplications(h.sb.Root)()
		h.userConfig("[profiles.bugfix]\nterminal = \"warp\"\n")
		r := h.run("doctor")
		r.mustCode(t, 1)
		mustHaveLine(t, r.stdout, "launchers", "error", "warp", "Warp is not installed")
	})
	t.Run("warp in the user's Applications (macOS)", func(t *testing.T) {
		h := newHarness(t)
		h.goos = "darwin"
		defer cli.HideApplications(h.sb.Root)()
		app := filepath.Join(h.sb.Getenv("HOME"), "Applications", "Warp.app")
		if err := os.MkdirAll(app, 0o755); err != nil {
			t.Fatal(err)
		}
		h.userConfig("[profiles.bugfix]\nterminal = \"warp\"\n")
		r := h.run("doctor")
		mustHaveLine(t, r.stdout, "launchers", "ok", "warp", app)
	})
}

// --- doctor: profiles and the repository ---

func TestDoctorProfiles(t *testing.T) {
	for _, tc := range []struct {
		name   string
		goos   string
		config string
		code   int
		words  []string
	}{
		{"agent that does not exist", "", "[profiles.spike]\nagent = \"aidr\"\n", 1, []string{"error", "spike", "profiles.spike.agent", "aidr"}},
		{"editor as the terminal", "", "[launchers.code]\ncommand = [\"code\", \"{path}\"]\n[profiles.p]\nterminal = \"code\"\n", -1, []string{"error", "p", "profiles.p.terminal"}},
		{"profile of another machine (macOS)", "darwin", "[launchers.win]\npreset = \"pwsh\"\n[profiles.work]\nterminal = \"win\"\n", -1, []string{"warning", "work", "pwsh"}},
		{"default profile of another machine (macOS)", "darwin", "default_profile = \"work\"\n[launchers.win]\npreset = \"pwsh\"\n[profiles.work]\nterminal = \"win\"\n", 1, []string{"error", "work"}},
		{"profile that works", "", "[profiles.bugfix]\nagent = \"claude\"\n", -1, []string{"ok", "bugfix", "agent", "claude"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			h.goos = tc.goos
			h.isolatePath()
			h.userConfig(tc.config)
			r := h.run("doctor")
			if tc.code >= 0 {
				r.mustCode(t, tc.code)
			}
			mustHaveLine(t, r.stdout, "profiles", tc.words...)
		})
	}
	t.Run("profile of another machine exits 0 (macOS)", func(t *testing.T) {
		h := newHarness(t)
		h.goos = "darwin"
		h.userConfig("[launchers.win]\npreset = \"pwsh\"\n[profiles.work]\nterminal = \"win\"\n")
		h.run("doctor").mustCode(t, 0)
	})
}

func TestDoctorRepository(t *testing.T) {
	t.Run("hook not approved", func(t *testing.T) {
		h := newHarness(t)
		repo := h.repo()
		h.sb.WriteFile(filepath.Join(repo, ".wt.toml"), "[hooks]\npost-create = [\"npm ci\"]\n")
		h.cwd = repo
		r := h.run("doctor")
		r.mustCode(t, 0)
		mustHaveLine(t, r.stdout, "repository", "warning", "hooks", "post-create", "npm ci")
		mustHaveLine(t, r.stdout, "repository", "hint:", "wt hook approve")
		h.run("hook", "approve").mustCode(t, 0)
		mustHaveLine(t, h.run("doctor").stdout, "repository", "ok", "hooks", "1 repository hook command approved")
	})
	t.Run("record of a worktree removed by hand", func(t *testing.T) {
		h := newHarness(t)
		repo := h.repo()
		feat := h.sb.Path("feat")
		h.sb.AddWorktree(repo, feat, "feat")
		h.cwd = repo
		h.run("mark", "feat", "wip").mustCode(t, 0)
		h.sb.Git(repo, "worktree", "remove", "--force", feat)
		r := h.run("doctor")
		r.mustCode(t, 0)
		mustHaveLine(t, r.stdout, "repository", "warning", "sessions", "feat")
		mustHaveLine(t, r.stdout, "repository", "hint:", "wt prune")
	})
	t.Run("worktree whose directory is gone", func(t *testing.T) {
		h := newHarness(t)
		repo := h.repo()
		feat := h.sb.Path("feat")
		h.sb.AddWorktree(repo, feat, "feat")
		h.sb.MakePrunable(feat)
		h.cwd = repo
		r := h.run("doctor")
		r.mustCode(t, 0)
		mustHaveLine(t, r.stdout, "repository", "warning", "worktrees", "feat")
		mustHaveLine(t, r.stdout, "repository", "hint:", "wt prune")
	})
	t.Run("recorded profile that no longer exists", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := cloneRepo(h)
		h.userConfig("[profiles.old]\n")
		h.run("create", "feat", "--profile", "old", "--no-cd").mustCode(t, 0)
		h.userConfig("")
		h.cwd = repo
		r := h.run("doctor")
		r.mustCode(t, 0)
		mustHaveLine(t, r.stdout, "repository", "warning", "sessions", "feat", "old")
	})
	t.Run("nothing to report in a repository", func(t *testing.T) {
		h := newHarness(t)
		h.cwd = h.repo()
		r := h.run("doctor")
		r.mustCode(t, 0)
		mustHaveLine(t, r.stdout, "repository", "ok", "worktrees")
		mustHaveLine(t, r.stdout, "repository", "ok", "sessions")
		for _, line := range sections(r.stdout)["repository"] {
			if strings.Contains(line, "hooks") {
				t.Errorf("hooks line %q", line)
			}
		}
		if !strings.Contains(r.stdout, "\nrepository "+testutil.Comparable(t, h.cwd)+"\n") {
			t.Errorf("repository title:\n%s", r.stdout)
		}
	})
}

// cli-contract: "Report of a diagnosis".
func TestDoctorReportOfADiagnosis(t *testing.T) {
	h := newHarness(t)
	h.isolatePath()
	h.userConfig("agent = \"aider\"\n[agents.aider]\ncommand = [\"wt-no-such-agent\"]\n")
	r := h.run("doctor")
	r.mustCode(t, 1)
	mustHaveLine(t, r.stdout, "agents", "aider", "wt-no-such-agent")
	if lastLine(r.stderr) != "wt: 1 error found" {
		t.Errorf("stderr %q", r.stderr)
	}
}

func TestDoctorHelp(t *testing.T) {
	h := newHarness(t)
	r := h.run("doctor", "--help")
	r.mustCode(t, 0)
	mustContain(t, "stdout", r.stdout, "wt.doctor.v1", "detect", "repos_root", "in use", "exit code is 1")
	r = h.run("config", "--help")
	r.mustCode(t, 0)
	mustContain(t, "stdout", r.stdout, `detect  = ["claude", "--version"]`, "wt doctor")
}

// Scenarios "Aliases check" and "External commands check".
func TestDoctorAliasesAndExternalCommands(t *testing.T) {
	t.Run("alias that works", func(t *testing.T) {
		h := newHarness(t)
		h.isolatePath()
		h.aliases(`dev = "npm run dev"`)
		r := h.run("doctor")
		r.mustCode(t, 0)
		mustHaveLine(t, r.stdout, "aliases", "ok", "dev", "npm run dev")
	})
	t.Run("alias hidden by a command", func(t *testing.T) {
		h := newHarness(t)
		h.isolatePath()
		h.aliases(`list = "ls"`)
		r := h.run("doctor")
		r.mustCode(t, 0)
		mustHaveLine(t, r.stdout, "aliases", "warning", "list")
		mustHaveLine(t, r.stdout, "aliases", "hint:", "[aliases]")
	})
	t.Run("no aliases", func(t *testing.T) {
		h := newHarness(t)
		h.isolatePath()
		r := h.run("doctor")
		secs := sections(r.stdout)
		if _, ok := secs["aliases"]; ok {
			t.Errorf("section aliases:\n%s", r.stdout)
		}
		if _, ok := secs["external"]; ok {
			t.Errorf("section external:\n%s", r.stdout)
		}
	})
	t.Run("external command found", func(t *testing.T) {
		h := newHarness(t)
		h.isolatePath()
		ran := h.sb.Path("ran")
		p := h.script("wt-pr", "touch "+ran)
		r := h.run("doctor")
		r.mustCode(t, 0)
		mustHaveLine(t, r.stdout, "external", "ok", "pr", p)
		if exists(ran) {
			t.Error("wt-pr ran")
		}
		names := strings.Join(sectionNames(r.stdout), " ")
		if !strings.HasSuffix(names, "external") {
			t.Errorf("sections %q", names)
		}
	})
	t.Run("external command hidden by an alias", func(t *testing.T) {
		h := newHarness(t)
		h.isolatePath()
		h.script("wt-pr", "true")
		h.aliases(`pr = "gh pr view"`)
		r := h.run("doctor")
		r.mustCode(t, 0)
		mustHaveLine(t, r.stdout, "external", "warning", "pr", "alias")
		if got := strings.Join(sectionNames(r.stdout), " "); !strings.Contains(got, "aliases external") {
			t.Errorf("sections %q", got)
		}
	})
	t.Run("launcher plugins are not listed", func(t *testing.T) {
		h := newHarness(t)
		h.isolatePath()
		h.script("wt-launch-rec", "true")
		r := h.run("doctor")
		if _, ok := sections(r.stdout)["external"]; ok {
			t.Errorf("section external:\n%s", r.stdout)
		}
	})
}
