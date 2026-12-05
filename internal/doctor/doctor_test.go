package doctor

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/jMautone/worktree-manager/internal/agent"
	"github.com/jMautone/worktree-manager/internal/config"
	"github.com/jMautone/worktree-manager/internal/launch"
	"github.com/jMautone/worktree-manager/internal/profile"
)

// one returns the only check of checks.
func one(t *testing.T, checks []Check) Check {
	t.Helper()
	if len(checks) != 1 {
		t.Fatalf("checks = %+v, want one", checks)
	}
	return checks[0]
}

func contains(t *testing.T, what, s string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(s, w) {
			t.Errorf("%s %q does not contain %q", what, s, w)
		}
	}
}

func TestGit(t *testing.T) {
	for _, tc := range []struct {
		name   string
		g      GitFact
		status Status
		hint   string
	}{
		{"missing", GitFact{}, Error, "install git"},
		{"recent", GitFact{Found: true, Text: "git version 2.47.1", Parsed: true, Major: 2, Minor: 47}, OK, ""},
		{"too old to tell integration", GitFact{Found: true, Text: "git version 2.37.1", Parsed: true, Major: 2, Minor: 37}, Warning, "2.38"},
		{"2.36", GitFact{Found: true, Text: "git version 2.36.0", Parsed: true, Major: 2, Minor: 36}, Warning, "2.38"},
		{"too old for wt", GitFact{Found: true, Text: "git version 2.30.0", Parsed: true, Major: 2, Minor: 30}, Error, "2.36"},
		{"next major", GitFact{Found: true, Text: "git version 3.0.0", Parsed: true, Major: 3}, OK, ""},
		{"unreadable", GitFact{Found: true, Text: "who knows"}, Warning, "cannot read"},
	} {
		c := one(t, Git(tc.g))
		if c.Status != tc.status || c.Section != SectionGit || c.Subject != "git" {
			t.Errorf("%s: %+v", tc.name, c)
		}
		if tc.hint != "" && (len(c.Hints) != 1 || !strings.Contains(c.Hints[0], tc.hint)) {
			t.Errorf("%s: hints %q, want one with %q", tc.name, c.Hints, tc.hint)
		}
		if tc.g.Found && c.Message != tc.g.Text {
			t.Errorf("%s: message %q", tc.name, c.Message)
		}
	}
	if c := one(t, Git(GitFact{})); c.Message != "git not found" {
		t.Errorf("missing: message %q", c.Message)
	}
}

func TestShell(t *testing.T) {
	if c := one(t, Shell(true, "darwin", "")); c.Status != OK || c.Subject != "function" || c.Message != "active" {
		t.Errorf("active: %+v", c)
	}
	for _, tc := range []struct {
		goos, shell string
		hints       []string
	}{
		{"darwin", "/bin/zsh", []string{`add eval "$(git-wt shell init zsh)" to ~/.zshrc`}},
		{"linux", "/usr/bin/fish", []string{"add git-wt shell init fish | source to ~/.config/fish/config.fish"}},
		{"linux", "/bin/sh", []string{"zsh", "bash", "fish"}},
		{"darwin", "", []string{"zsh", "bash", "fish"}},
		{"windows", `C:\Program Files\Git\bin\bash.exe`, []string{"add Invoke-Expression (& git-wt shell init pwsh | Out-String) to $PROFILE"}},
	} {
		c := one(t, Shell(false, tc.goos, tc.shell))
		if c.Status != Warning || len(c.Hints) != len(tc.hints) {
			t.Errorf("%s %s: %+v", tc.goos, tc.shell, c)
			continue
		}
		for i, h := range tc.hints {
			contains(t, "hint", c.Hints[i], h)
		}
	}
}

func TestConfig(t *testing.T) {
	cs := Config(ConfigFact{UserFile: "/u/config.toml"})
	if c := one(t, cs); c.Status != OK || c.Subject != "user file" || c.Message != "/u/config.toml (not found, using the defaults)" {
		t.Errorf("no file: %+v", c)
	}
	cs = Config(ConfigFact{UserFile: "/u/config.toml", UserExists: true, RepoFile: "/r/.wt.toml", Warnings: []string{`unknown key "terminal"`}})
	if len(cs) != 3 || cs[0].Message != "/u/config.toml" || cs[1].Subject != "repository file" || cs[1].Message != "/r/.wt.toml" ||
		cs[2].Status != Warning || cs[2].Subject != "config" || cs[2].Message != `unknown key "terminal"` {
		t.Errorf("with warnings: %+v", cs)
	}
	cs = Config(ConfigFact{UserFile: "/u/config.toml", UserExists: true, Err: errors.New(`create_cd: invalid`), Warnings: []string{"w"}})
	if len(cs) != 2 || cs[1].Status != Error || cs[1].Message != "create_cd: invalid" || len(cs[1].Hints) != 1 {
		t.Errorf("invalid: %+v", cs)
	}
}

func TestRoots(t *testing.T) {
	cs := Roots([]RootFact{
		{Written: "~/GIT", Expanded: "/Users/me/GIT"},
		{Written: "/Volumes/usb/repos", Expanded: "/Volumes/usb/repos", Problem: "repository root /Volumes/usb/repos does not exist"},
		{Written: "~/x", Problem: "cannot expand ~ in ~/x: HOME is not set"},
	})
	if len(cs) != 3 || cs[0].Status != OK || cs[0].Subject != "~/GIT" || cs[0].Message != "/Users/me/GIT" ||
		cs[1].Status != Warning || !strings.Contains(cs[1].Message, "/Volumes/usb/repos") ||
		cs[2].Status != Warning || !strings.Contains(cs[2].Message, "HOME") {
		t.Errorf("roots: %+v", cs)
	}
	if Roots(nil) != nil {
		t.Error("no roots gives checks")
	}
}

// resolve builds a configuration as the command does: the presets of
// agents and of the launchers of goos, then the user file's values.
func resolve(t *testing.T, goos string, user map[string]any) *config.Config {
	t.Helper()
	defaults := agent.Presets()
	for k, v := range launch.Presets(goos) {
		defaults[k] = v
	}
	cfg, err := config.Resolve(config.Keys(goos),
		config.Layer{Source: config.SourceDefault, Values: defaults},
		config.Layer{Source: config.SourceUser, Origin: "/u/config.toml", Values: user},
	)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	return cfg
}

func TestInUse(t *testing.T) {
	cfg := resolve(t, "darwin", map[string]any{
		"agent": "codex",
		"agents": map[string]any{
			"aider":  map[string]any{"command": []any{"aider"}},
			"claude": map[string]any{"command": []any{"claude", "--model", "opus"}},
		},
		"launchers": map[string]any{"code": map[string]any{"command": []any{"code", "{path}"}}},
		"profiles": map[string]any{
			"spike": map[string]any{"agent": "gemini", "terminal": "warp"},
			"bad":   map[string]any{"agent": "nope", "terminal": "nope"},
		},
	})
	ps := profile.FromConfig(cfg)
	got := AgentsInUse(cfg, ps, []string{"opencode", "codex", "ghost"})
	want := []string{"aider", "claude", "codex", "gemini", "opencode"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("agents in use = %v, want %v (copilot is a preset not in use)", got, want)
	}
	if got := LaunchersInUse(cfg, ps); strings.Join(got, " ") != "code warp" {
		t.Errorf("launchers in use = %v, want code and warp (terminal is a default not in use)", got)
	}
	empty := resolve(t, "darwin", nil)
	if a, l := AgentsInUse(empty, nil, nil), LaunchersInUse(empty, nil); len(a) != 0 || len(l) != 0 {
		t.Errorf("without configuration: agents %v, launchers %v", a, l)
	}
}

func TestAgents(t *testing.T) {
	found := Program{Elem: "fake", Path: "/bin/fake"}
	for _, tc := range []struct {
		name    string
		fact    AgentFact
		status  Status
		message []string
		hint    string
	}{
		{"found", AgentFact{Name: "fake", Command: found}, OK, []string{"/bin/fake"}, ""},
		{"not found", AgentFact{Name: "codex", Command: Program{Elem: "codex"}}, Error, []string{"codex"}, "agents.codex.command"},
		{"template", AgentFact{Name: "local", Command: Program{Elem: "{repo_path}/bin/agent", Template: true}}, Skipped, []string{"{repo_path}/bin/agent"}, ""},
		{"resume not found", AgentFact{Name: "x", Command: found, Resume: &Program{Elem: "x-resume"}}, Error, []string{"x-resume"}, "agents.x.resume"},
		{"detect ok", AgentFact{Name: "fake", Command: found, Detect: &DetectResult{Stdout: "\n  fake 1.2.3  \nmore"}}, OK, []string{"fake 1.2.3"}, ""},
		{"detect long", AgentFact{Name: "fake", Command: found, Detect: &DetectResult{Stdout: strings.Repeat("v", 100)}}, OK, []string{strings.Repeat("v", 80)}, ""},
		{"detect silent", AgentFact{Name: "fake", Command: found, Detect: &DetectResult{}}, OK, []string{"detected"}, ""},
		{"detect fails", AgentFact{Name: "fake", Command: found, Detect: &DetectResult{Code: 1, Stderr: "node 18 is too old\n"}}, Error, []string{"detect", "1", "node 18 is too old"}, "agents.fake.detect"},
		{"detect not found", AgentFact{Name: "fake", Command: found, Detect: &DetectResult{NotFound: true, Program: "fake-v"}}, Error, []string{"fake-v", "detect"}, "agents.fake.detect"},
		{"detect hangs", AgentFact{Name: "fake", Command: found, Detect: &DetectResult{TimedOut: true}}, Error, []string{"detect", "10 seconds"}, "agents.fake.detect"},
	} {
		c := one(t, Agents([]AgentFact{tc.fact}))
		if c.Status != tc.status || c.Subject != tc.fact.Name {
			t.Errorf("%s: %+v", tc.name, c)
		}
		contains(t, tc.name, c.Message, tc.message...)
		if tc.hint != "" && (len(c.Hints) == 0 || !strings.Contains(c.Hints[0], tc.hint)) {
			t.Errorf("%s: hints %q, want %q", tc.name, c.Hints, tc.hint)
		}
	}
	if c := one(t, Agents([]AgentFact{{Name: "x", Command: found, Detect: &DetectResult{Stdout: strings.Repeat("v", 100)}}})); len(c.Message) != 80 {
		t.Errorf("detect cut to %d", len(c.Message))
	}
}

func TestLaunchers(t *testing.T) {
	for _, tc := range []struct {
		name    string
		goos    string
		fact    LauncherFact
		status  Status
		message []string
		hint    string
	}{
		{"preset of another OS", "darwin", LauncherFact{Launcher: launch.Launcher{Name: "win", Preset: "pwsh"}}, Warning, []string{"pwsh", "macOS"}, ""},
		{"terminal", "darwin", LauncherFact{Launcher: launch.Launcher{Name: "terminal", Preset: "terminal"}, Where: "Terminal", Installed: true}, OK, []string{"Terminal"}, ""},
		{"warp installed", "darwin", LauncherFact{Launcher: launch.Launcher{Name: "warp", Preset: "warp"}, Where: "/Applications/Warp.app", Installed: true}, OK, []string{"/Applications/Warp.app"}, ""},
		{"warp missing", "darwin", LauncherFact{Launcher: launch.Launcher{Name: "warp", Preset: "warp"}, Where: "/Applications/Warp.app or ~/Applications/Warp.app"}, Error, []string{"Warp is not installed", "/Applications/Warp.app"}, "launchers.warp"},
		{"pwsh missing", "windows", LauncherFact{Launcher: launch.Launcher{Name: "pwsh", Preset: "pwsh"}, Where: "pwsh"}, Error, []string{"pwsh"}, "PowerShell"},
		{"command found", "linux", LauncherFact{Launcher: launch.Launcher{Name: "code", Command: []string{"code", "{path}"}}, Program: Program{Elem: "code", Path: "/usr/bin/code"}}, OK, []string{"/usr/bin/code"}, ""},
		{"command missing", "linux", LauncherFact{Launcher: launch.Launcher{Name: "code", Command: []string{"wt-no-such-editor", "{path}"}}, Program: Program{Elem: "wt-no-such-editor"}}, Error, []string{"wt-no-such-editor"}, "launchers.code.command"},
		{"command template", "linux", LauncherFact{Launcher: launch.Launcher{Name: "x", Command: []string{"{repo_path}/term"}}, Program: Program{Elem: "{repo_path}/term", Template: true}}, Skipped, []string{"{repo_path}/term"}, ""},
		{"plugin found", "linux", LauncherFact{Launcher: launch.Launcher{Name: "r", Plugin: "rec"}, Program: Program{Elem: "wt-launch-rec", Path: "/bin/wt-launch-rec"}}, OK, []string{"/bin/wt-launch-rec"}, ""},
		{"plugin missing", "linux", LauncherFact{Launcher: launch.Launcher{Name: "n", Plugin: "none"}, Program: Program{Elem: "wt-launch-none"}}, Error, []string{"wt-launch-none"}, "launchers.n.plugin"},
	} {
		c := one(t, Launchers([]LauncherFact{tc.fact}, tc.goos))
		if c.Status != tc.status || c.Subject != tc.fact.Launcher.Name {
			t.Errorf("%s: %+v", tc.name, c)
		}
		contains(t, tc.name, c.Message, tc.message...)
		if tc.hint != "" && (len(c.Hints) == 0 || !strings.Contains(c.Hints[0], tc.hint)) {
			t.Errorf("%s: hints %q, want %q", tc.name, c.Hints, tc.hint)
		}
	}
}

func TestProfiles(t *testing.T) {
	agents := map[string]agent.Agent{"claude": {Name: "claude"}}
	ls := map[string]launch.Launcher{
		"warp": {Name: "warp", Preset: "warp"},
		"pwsh": {Name: "pwsh", Preset: "pwsh"},
		"code": {Name: "code", Command: []string{"code", "{path}"}},
	}
	for _, tc := range []struct {
		name    string
		p       profile.Profile
		def     string
		status  Status
		message []string
	}{
		{"agent that does not exist", profile.Profile{Name: "spike", Agent: "aidr"}, "", Error, []string{"profiles.spike.agent", "aidr"}},
		{"editor as the terminal", profile.Profile{Name: "p", Terminal: "code"}, "", Error, []string{"profiles.p.terminal", "code"}},
		{"terminal that does not exist", profile.Profile{Name: "p", Terminal: "kitty"}, "", Error, []string{"profiles.p.terminal", "kitty"}},
		{"preset as the editor", profile.Profile{Name: "p", Editor: "warp"}, "", Error, []string{"profiles.p.editor", "warp"}},
		{"editor that does not exist", profile.Profile{Name: "p", Editor: "vim"}, "", Error, []string{"profiles.p.editor", "vim"}},
		{"another machine", profile.Profile{Name: "work", Terminal: "pwsh"}, "", Warning, []string{"pwsh", "macOS"}},
		{"default of another machine", profile.Profile{Name: "work", Terminal: "pwsh"}, "work", Error, []string{"pwsh", "default"}},
		{"works", profile.Profile{Name: "bugfix", Agent: "claude", Terminal: "warp", Editor: "code", Hooks: config.HookTable{"post-create": {"npm ci"}}},
			"", OK, []string{"agent claude", "terminal warp", "editor code", "hooks post-create"}},
		{"empty default", profile.Profile{Name: "plain"}, "plain", OK, []string{"default profile", "empty"}},
	} {
		c := one(t, Profiles(map[string]profile.Profile{tc.p.Name: tc.p}, tc.def, agents, ls, "darwin"))
		if c.Status != tc.status || c.Subject != tc.p.Name {
			t.Errorf("%s: %+v", tc.name, c)
		}
		contains(t, tc.name, c.Message, tc.message...)
	}
	cs := Profiles(map[string]profile.Profile{"b": {Name: "b"}, "a": {Name: "a"}}, "", agents, ls, "darwin")
	if len(cs) != 2 || cs[0].Subject != "a" || cs[1].Subject != "b" {
		t.Errorf("order: %+v", cs)
	}
}

func TestRepository(t *testing.T) {
	cs := Repository(RepoFact{Worktrees: 3, Records: 2})
	if len(cs) != 2 || cs[0].Subject != "worktrees" || cs[0].Status != OK || cs[0].Message != "3 worktrees" ||
		cs[1].Subject != "sessions" || cs[1].Status != OK || cs[1].Message != "2 session records" {
		t.Errorf("nothing to report: %+v", cs)
	}
	cs = Repository(RepoFact{Hooks: 2, Worktrees: 1, Records: 1})
	if cs[0].Subject != "hooks" || cs[0].Status != OK || cs[0].Message != "2 repository hook commands approved" {
		t.Errorf("approved: %+v", cs[0])
	}
	cs = Repository(RepoFact{
		Hooks: 2, NotApproved: []HookCommand{{"post-create", "npm ci"}},
		Worktrees: 2, Prunable: []string{"gone"},
		Records:        4,
		Orphans:        []string{"feat"},
		Unreadable:     []Unreadable{{"fix", "/r/.git/wt/sessions/fix/session.toml", "line 1: bad"}},
		MissingProfile: []Named{{"feat2", "old"}},
		MissingAgent:   []Named{{"feat3", "aidr"}},
	})
	want := []struct {
		subject string
		text    []string
		hint    string
	}{
		{"hooks", []string{"1 of 2", "post-create npm ci"}, "wt hook list"},
		{"worktrees", []string{"gone"}, "wt prune"},
		{"sessions", []string{"feat"}, "wt prune"},
		{"sessions", []string{"fix", "session.toml", "line 1: bad"}, ""},
		{"sessions", []string{"feat2", "profile old"}, "--profile"},
		{"sessions", []string{"feat3", "agent aidr"}, "--agent="},
	}
	if len(cs) != len(want) {
		t.Fatalf("checks: %+v", cs)
	}
	for i, w := range want {
		c := cs[i]
		if c.Subject != w.subject || c.Status != Warning || c.Section != SectionRepository {
			t.Errorf("check %d: %+v", i, c)
		}
		contains(t, w.subject, c.Message, w.text...)
		if w.hint != "" && !strings.Contains(strings.Join(c.Hints, "\n"), w.hint) {
			t.Errorf("check %d: hints %q, want %q", i, c.Hints, w.hint)
		}
	}
	if !strings.Contains(strings.Join(cs[0].Hints, "\n"), "wt hook approve") {
		t.Errorf("hooks hints %q", cs[0].Hints)
	}
}

func TestIsTemplate(t *testing.T) {
	for s, want := range map[string]bool{"claude": false, "{repo_path}/bin/x": true, "awk {{print}}": false, "{{{name}}}": true} {
		if IsTemplate(s) != want {
			t.Errorf("IsTemplate(%q) = %v", s, !want)
		}
	}
}

func TestRender(t *testing.T) {
	r := Report{Repo: "/src/api"}
	r.Add(Git(GitFact{Found: true, Text: "git version 2.47.1", Parsed: true, Major: 2, Minor: 47})...)
	r.Add(Check{Section: SectionRepository, Subject: "worktrees", Status: OK, Message: "3 worktrees"})
	r.Add(Check{Section: SectionAgents, Subject: "codex", Status: Error, Message: "cannot find the program codex", Hints: []string{"install codex, or change agents.codex.command"}})
	r.Add(Check{Section: SectionRoots, Subject: "~/x", Status: Warning, Message: "missing"})
	var b strings.Builder
	if err := Render(&b, r, false); err != nil {
		t.Fatal(err)
	}
	want := `git
  ok       git        git version 2.47.1
repos_root
  warning  ~/x        missing
agents
  error    codex      cannot find the program codex
           hint: install codex, or change agents.codex.command
repository /src/api
  ok       worktrees  3 worktrees

1 error, 1 warning
`
	if b.String() != want {
		t.Errorf("report:\n%s\nwant:\n%s", b.String(), want)
	}
	if strings.Contains(b.String(), "\x1b") {
		t.Error("color without color")
	}
	b.Reset()
	_ = Render(&b, r, true)
	contains(t, "colored", b.String(), "\x1b[31merror\x1b[0m", "\x1b[32mok\x1b[0m")

	clean := Report{}
	clean.Add(Shell(true, "darwin", "")...)
	b.Reset()
	_ = Render(&b, clean, false)
	if !strings.HasSuffix(b.String(), "\nno problems found\n") {
		t.Errorf("clean report:\n%s", b.String())
	}
	for _, tc := range []struct {
		checks []Check
		want   string
	}{
		{[]Check{{Status: Warning}, {Status: Warning}, {Status: Warning}}, "3 warnings"},
		{[]Check{{Status: Error}, {Status: Error}, {Status: Skipped}}, "2 errors"},
	} {
		if got := (Report{Checks: tc.checks}).Summary(); got != tc.want {
			t.Errorf("summary %q, want %q", got, tc.want)
		}
	}
}

func TestDoc(t *testing.T) {
	r := Report{}
	r.Add(Check{Section: SectionShell, Subject: "function", Status: OK, Message: "active"})
	r.Add(Git(GitFact{})...)
	data, err := json.Marshal(r.Doc())
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	checks, _ := doc["checks"].([]any)
	if doc["schema"] != "wt.doctor.v1" || doc["errors"] != 1.0 || doc["warnings"] != 0.0 || len(checks) != 2 {
		t.Fatalf("document %s", data)
	}
	first, _ := checks[0].(map[string]any)
	second, _ := checks[1].(map[string]any)
	if first["section"] != "git" || second["section"] != "shell" || second["status"] != "ok" {
		t.Errorf("order: %s", data)
	}
	if h, ok := second["hints"].([]any); !ok || len(h) != 0 {
		t.Errorf("hints of a check without hints: %s", data)
	}
	if empty, _ := json.Marshal(Report{}.Doc()); !strings.Contains(string(empty), `"checks":[]`) {
		t.Errorf("empty document %s", empty)
	}
}
