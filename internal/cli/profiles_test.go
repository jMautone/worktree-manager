package cli_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jMautone/worktree-manager/internal/shell"
)

// profileShow is the agent and the profile of wt session show <name> --json.
func (h *harness) profileShow(name string) (agent, profile any) {
	h.t.Helper()
	r := h.run("session", "show", name, "--json")
	r.mustCode(h.t, 0)
	doc := decodeOne(h.t, r.stdout)
	return doc["agent"], doc["profile"]
}

// --- profiles: Selecting a profile, and the usage errors of create and resume ---

func TestProfileUsageErrors(t *testing.T) {
	h := newHarness(t)
	repo, _ := cloneRepo(h)
	h.userConfig("[profiles.bugfix]\n[launchers.rec]\ncommand = [\"true\", \"{argv}\"]\n")
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"create", "feat", "--profile", "bugfx"}, []string{`"bugfx"`, "hint: defined profiles: bugfix"}},
		{[]string{"create", "feat", "--no-agent", "-x", "echo hi"}, []string{"--no-agent", "-x"}},
		{[]string{"create", "feat", "--no-agent", "--agent=claude"}, []string{"--no-agent", "--agent"}},
		{[]string{"create", "feat", "--no-launch", "--in", "rec"}, []string{"--no-launch", "--in"}},
		{[]string{"create", "feat", "--no-launch", "--editor=rec"}, []string{"--no-launch", "--editor"}},
		{[]string{"resume", "feat", "--no-launch", "--in", "warp"}, []string{"--no-launch", "--in"}},
	} {
		r := h.run(tc.args...)
		if r.code != 2 || r.stdout != "" {
			t.Errorf("wt %q: exit %d, stdout %q", tc.args, r.code, r.stdout)
		}
		mustContain(t, strings.Join(tc.args, " "), r.stderr, tc.want...)
		if h.branchHead(repo, "feat") != "" || h.worktreeCount(repo) != 1 {
			t.Fatalf("wt %q created something", tc.args)
		}
	}
}

// --- profiles: Profile of a session ---

// "Recorded profile wins", "Default profile is not recorded" and "Record
// of a profile".
func TestProfileOfASession(t *testing.T) {
	h := newHarness(t)
	repo, _ := cloneRepo(h)
	cfg := "[profiles.work]\n[profiles.spike]\n"
	h.userConfig("default_profile = \"work\"\n" + cfg)

	h.run("create", "feat", "--profile", "spike", "--no-cd").mustCode(t, 0)
	if _, p := h.profileShow("feat"); p != "spike" {
		t.Errorf("profile of feat %v", p)
	}
	if rec := readRecord(t, recordPath(repo, "feat")); rec["profile"] != "spike" {
		t.Errorf("record of feat %v", rec)
	}
	h.run("create", "fix", "--no-cd").mustCode(t, 0)
	if rec := readRecord(t, recordPath(repo, "fix")); rec["profile"] != nil {
		t.Errorf("default profile recorded: %v", rec)
	}
	if _, p := h.profileShow("fix"); p != "work" {
		t.Errorf("profile of fix %v", p)
	}
	h.userConfig("default_profile = \"spike\"\n" + cfg)
	if _, p := h.profileShow("fix"); p != "spike" {
		t.Errorf("profile of fix after the change %v", p)
	}
}

// "Worktree created before profiles", "Profile as JSON" and "Brief of a
// session with a profile".
func TestProfileOfAWorktreeWithoutRecord(t *testing.T) {
	h := newHarness(t)
	repo, _ := markRepo(h)
	h.userConfig("default_profile = \"work\"\n[profiles.work]\nagent = \"codex\"\n")

	agent, p := h.profileShow("feat")
	if p != "work" || agent != "codex" {
		t.Errorf("session show: agent %v, profile %v", agent, p)
	}
	if exists(recordPath(repo, "feat")) {
		t.Error("session show wrote a record")
	}
	r := h.run("list", "--json")
	r.mustCode(t, 0)
	for _, w := range decodeOne(t, r.stdout)["worktrees"].([]any) {
		m := w.(map[string]any)
		if m["profile"] != "work" || m["agent"] != "codex" {
			t.Errorf("element %v: profile %v, agent %v", m["name"], m["profile"], m["agent"])
		}
	}
	h.activate()
	r = h.run("resume", "feat", "--no-agent")
	r.mustCode(t, 0)
	mustContain(t, "brief", r.stdout, "\nprofile   work\nagent     codex\n")

	// Without default_profile, nothing.
	h.userConfig("[profiles.work]\nagent = \"codex\"\n")
	if agent, p := h.profileShow("feat"); agent != nil || p != nil {
		t.Errorf("without a default: agent %v, profile %v", agent, p)
	}
}

// "Recorded profile removed from the configuration".
func TestRecordedProfileRemoved(t *testing.T) {
	h := newHarness(t)
	repo, feat := markRepo(h)
	h.userConfig("[profiles.old]\n")
	h.run("resume", "feat", "--profile", "old", "--no-agent", "--in", "nope").mustCode(t, 2)
	h.activate()
	h.run("resume", "feat", "--profile", "old", "--no-agent").mustCode(t, 0)
	h.userConfig("[profiles.other]\n")
	r := h.run("remove", "feat")
	r.mustCode(t, 0)
	mustContain(t, "stderr", r.stderr, "profile old", "feat")
	if exists(feat) {
		t.Error("feat still exists")
	}
	_ = repo
}

// --- profiles: Profile layer ---

// "Hooks of a profile run last" and, in hooks, "A failing repository
// command stops the profile's".
func TestProfileHooksRunLast(t *testing.T) {
	h := newHarness(t)
	repo, _ := cloneRepo(h)
	h.userConfig("[hooks]\npost-create = [\"echo user> order.txt\"]\n[profiles.web.hooks]\npost-create = [\"echo profile>> order.txt\"]\n")
	h.repoHooks(repo, `post-create = ["echo repo>> order.txt"]`+"\n")
	h.approve(repo)
	r := h.run("create", "feat", "--profile", "web", "--no-cd")
	r.mustCode(t, 0)
	got := lines(t, filepath.Join(createdPath(t, r.stdout), "order.txt"))
	for i := range got {
		got[i] = strings.TrimSpace(got[i])
	}
	if !slices.Equal(got, []string{"user", "repo", "profile"}) {
		t.Errorf("order.txt %q", got)
	}

	h.userConfig("[profiles.web.hooks]\npost-create = [\"echo profile> profile.txt\"]\n")
	h.repoHooks(repo, `post-create = ["exit 1"]`+"\n")
	h.approve(repo)
	r = h.run("create", "fix", "--profile", "web", "--no-cd")
	r.mustCode(t, 7)
	if exists(h.sb.Path("repo.worktrees", "fix", "profile.txt")) {
		t.Error("the profile's command ran")
	}
}

// "Hook of a profile on remove", "Hook of the default profile on a jump",
// "Session without a profile", and a pre-commit of a profile in wt step.
func TestProfileHooksInOtherCommands(t *testing.T) {
	h := newHarness(t)
	repo, feat := markRepo(h)
	h.activate()
	h.userConfig("[profiles.web.hooks]\npre-cd = [\"exit 1\"]\n")
	h.run("cd", "feat").mustCode(t, 0)

	h.userConfig("default_profile = \"web\"\n[profiles.web.hooks]\npre-cd = [\"echo {name}> {repo_path}/pre.txt\"]\n" +
		"pre-commit = [\"echo {name}> {repo_path}/commit.txt\"]\npre-remove = [\"echo {name}> {repo_path}/removed.txt\"]\n")
	h.run("cd", "feat").mustCode(t, 0)
	if got := strings.TrimSpace(fileText(t, filepath.Join(repo, "pre.txt"))); got != "feat" {
		t.Errorf("pre.txt %q", got)
	}
	h.sb.WriteFile(filepath.Join(feat, "new.txt"), "x\n")
	h.cwd = feat
	h.run("step", "commit", "-m", "add new").mustCode(t, 0)
	if got := strings.TrimSpace(fileText(t, filepath.Join(repo, "commit.txt"))); got != "feat" {
		t.Errorf("commit.txt %q", got)
	}
	h.cwd = repo
	h.run("remove", "feat", "-D").mustCode(t, 0)
	if got := strings.TrimSpace(fileText(t, filepath.Join(repo, "removed.txt"))); got != "feat" {
		t.Errorf("removed.txt %q", got)
	}
}

// --- profiles: Agent of a profile ---

func TestProfileAgentOnCreate(t *testing.T) {
	h := newHarness(t)
	repo, _ := cloneRepo(h)
	h.userConfig("[agents.show]\ncommand = [\"git\", \"branch\", \"--show-current\"]\n[profiles.p]\nagent = \"show\"\n" +
		"[profiles.ghost]\nagent = \"aider\"\n")

	// "Create starts the profile's agent".
	r := h.run("create", "feat", "--profile", "p")
	r.mustCode(t, 0)
	if lastLine(r.stdout) != "feat" {
		t.Errorf("stdout:\n%s", r.stdout)
	}
	if agent, p := h.profileShow("feat"); agent != "show" || p != "p" {
		t.Errorf("session show: agent %v, profile %v", agent, p)
	}
	if rec := readRecord(t, recordPath(repo, "feat")); rec["agent"] != nil {
		t.Errorf("the profile's agent was recorded: %v", rec)
	}

	// "Explicit agent wins".
	r = h.run("create", "x", "--profile", "p", "--agent=codex", "--dry-run")
	r.mustCode(t, 0)
	if lastLine(r.stdout) != "would run codex" {
		t.Errorf("dry run:\n%s", r.stdout)
	}
	// --no-agent and -x run none of the profile's.
	r = h.run("create", "y", "--profile", "p", "--no-agent", "--dry-run")
	if r.mustCode(t, 0); strings.Contains(r.stdout, "would run") {
		t.Errorf("--no-agent ran an agent:\n%s", r.stdout)
	}

	// "Profile's agent not defined", and "Profile's agent not needed".
	r = h.run("create", "ghost", "--profile", "ghost")
	r.mustCode(t, 1)
	mustContain(t, "stderr", r.stderr, "profiles.ghost.agent", "aider", h.userConfigPath())
	if h.branchHead(repo, "ghost") != "" {
		t.Error("ghost was created")
	}
	h.run("create", "ghost", "--profile", "ghost", "-x", "echo hi").mustCode(t, 0)

	// "Profile's agent edited later".
	h.run("create", "later", "--profile", "p", "--no-agent", "--no-cd").mustCode(t, 0)
	h.userConfig("[agents.show]\ncommand = [\"true\"]\n[profiles.p]\nagent = \"codex\"\n")
	if agent, _ := h.profileShow("later"); agent != "codex" {
		t.Errorf("agent after the edit %v", agent)
	}
}

// "Agent of the session's profile" (sessions) and "Change the profile of a
// session".
func TestProfileAgentOnResume(t *testing.T) {
	h := newHarness(t)
	repo, _ := markRepo(h)
	h.activate()
	h.userConfig(echoAgent + "[profiles.p]\nagent = \"echo\"\n[profiles.spike]\n")
	h.run("resume", "feat", "--profile", "p", "--no-agent").mustCode(t, 0)
	r := h.run("resume", "feat")
	r.mustCode(t, 0)
	if lastLine(r.stdout) != "again feat" {
		t.Errorf("stdout:\n%s", r.stdout)
	}
	h.run("resume", "feat", "--profile", "spike", "--no-agent").mustCode(t, 0)
	if rec := readRecord(t, recordPath(repo, "feat")); rec["profile"] != "spike" || rec["agent"] != nil {
		t.Errorf("record %v", rec)
	}
	// wt session run chooses the same agent.
	h.run("resume", "feat", "--profile", "p", "--no-agent").mustCode(t, 0)
	r = h.run("session", "run", "feat")
	r.mustCode(t, 0)
	if lastLine(r.stdout) != "again feat" {
		t.Errorf("session run:\n%s", r.stdout)
	}
}

// --- profiles: Opening a session from a profile ---

func TestProfileOpensOnCreate(t *testing.T) {
	h := newHarness(t)
	repo, _ := cloneRepo(h)
	recOut, edOut, rec2Out := h.sb.Path("rec.txt"), h.sb.Path("ed.txt"), h.sb.Path("rec2.txt")
	rec := h.launchRecorder("rec", recOut)
	ed := h.launchRecorder("ed", edOut)
	rec2 := h.launchRecorder("rec2", rec2Out)
	h.launchConfig(rec, ed,
		"[launchers.rec2]", "command = "+tomlArray(rec2, "{argv}"),
		"[launchers.code]", `command = ["code", "{path}"]`,
		"[agents.show]", `command = ["git", "branch", "--show-current"]`,
		"[profiles.p]", `agent = "show"`, `terminal = "rec"`, `editor = "ed"`,
		"[profiles.bad]", `terminal = "code"`)
	directive := h.activate()

	// --dry-run prints the profile's launches and runs none.
	r := h.run("create", "dry", "--profile", "p", "--no-agent", "--dry-run")
	r.mustCode(t, 0)
	if got := lastLines(r.stdout, 2); !slices.Equal(got, []string{"would launch repo:dry in ed", "would launch repo:dry in rec"}) {
		t.Errorf("dry run:\n%s", r.stdout)
	}
	time.Sleep(200 * time.Millisecond)
	if exists(recOut) || exists(edOut) {
		t.Error("--dry-run launched")
	}

	// "Create opens the profile's terminal and editor".
	r = h.run("create", "feat", "--profile", "p")
	r.mustCode(t, 0)
	path := createdPath(t, r.stdout)
	if got := lastLines(r.stdout, 2); !slices.Equal(got, []string{"launched repo:feat in ed", "launched repo:feat in rec"}) {
		t.Errorf("stdout:\n%s", r.stdout)
	}
	if got := waitLines(t, recOut); !slices.Equal(got[len(got)-3:len(got)-1], []string{"--agent=show", "--fresh"}) {
		t.Errorf("rec recorded %q", got)
	}
	if got := waitLines(t, edOut); got[0] != path {
		t.Errorf("ed recorded %q", got)
	}
	if readDirective(t, directive) != "" {
		t.Error("the shell moved")
	}

	// "A flag replaces the profile's terminal".
	os.Remove(recOut)
	os.Remove(edOut)
	h.run("create", "flag", "--profile", "p", "--in", "rec2", "--no-agent").mustCode(t, 0)
	waitLines(t, rec2Out)
	waitLines(t, edOut)
	time.Sleep(200 * time.Millisecond)
	if exists(recOut) {
		t.Error("the profile's terminal ran")
	}

	// "A command keeps the session here".
	os.Remove(recOut)
	os.Remove(edOut)
	r = h.run("create", "cmd", "--profile", "p", "-x", "git branch --show-current")
	r.mustCode(t, 0)
	waitLines(t, edOut) // the editor still opens
	if lastLine(r.stdout) != "cmd" {
		t.Errorf("stdout:\n%s", r.stdout)
	}
	mustDirective(t, directive, createdPath(t, r.stdout))

	// "Create without opening anything".
	os.Remove(edOut)
	r = h.run("create", "here", "--profile", "p", "--no-launch", "--no-agent")
	r.mustCode(t, 0)
	mustDirective(t, directive, createdPath(t, r.stdout))
	if strings.Contains(r.stdout, "launched") {
		t.Errorf("stdout:\n%s", r.stdout)
	}
	if _, p := h.profileShow("here"); p != "p" {
		t.Errorf("profile %v", p)
	}
	time.Sleep(200 * time.Millisecond)
	if exists(recOut) || exists(edOut) {
		t.Error("a launcher ran")
	}

	// "Profile's terminal is an editor".
	r = h.run("create", "bad", "--profile", "bad")
	r.mustCode(t, 1)
	mustContain(t, "stderr", r.stderr, "profiles.bad.terminal", "code", "--no-launch")
	if h.branchHead(repo, "bad") != "" {
		t.Error("bad was created")
	}
}

func TestProfileOpensOnResume(t *testing.T) {
	h := newHarness(t)
	_, _ = markRepo(h)
	recOut := h.sb.Path("rec.txt")
	rec := h.launchRecorder("rec", recOut)
	h.launchConfig(rec, rec, "[profiles.p]", `terminal = "rec"`,
		"[profiles.other]", `terminal = "`+otherPreset()+`"`)

	// "Preview of a profile's launches".
	h.activate()
	r := h.run("resume", "feat", "--profile", "p", "--dry-run")
	r.mustCode(t, 0)
	if r.stdout != "would launch repo:feat in rec\n" {
		t.Errorf("dry run:\n%s", r.stdout)
	}
	h.run("resume", "feat", "--profile", "p", "--no-launch", "--no-agent").mustCode(t, 0)

	// "Resume opens the session's terminal" without the function.
	h.sb.Setenv(shell.DirectiveVar, "")
	r = h.run("resume", "feat")
	r.mustCode(t, 0)
	if r.stdout != "launched repo:feat in rec\n" {
		t.Errorf("stdout:\n%s", r.stdout)
	}
	if got := waitLines(t, recOut); got[len(got)-2] != "--no-agent" {
		t.Errorf("rec recorded %q", got)
	}
	// With --no-launch, the function is needed again.
	r = h.run("resume", "feat", "--no-launch")
	r.mustCode(t, 1)
	if firstLine(r.stderr) != "wt: shell integration is not active" {
		t.Errorf("stderr:\n%s", r.stderr)
	}

	// "Preset of another operating system in a profile".
	h.activate()
	r = h.run("resume", "feat", "--profile", "other", "--no-agent")
	r.mustCode(t, 1)
	mustContain(t, "stderr", r.stderr, "profiles.other.terminal", otherPreset())
}

// --- profiles: Inspecting a profile, and Completions of profiles ---

func TestConfigWithAProfile(t *testing.T) {
	h := newHarness(t)
	h.userConfig("agent = \"claude\"\n[profiles.p]\nagent = \"codex\"\n[profiles.web.hooks]\npre-cd = [\"echo in\"]\n" +
		"post-create = [\"npm ci\", \"npm run build\"]\npost-push = [\"x\"]\n")

	r := h.run("config", "get", "agent", "--profile", "p")
	if r.mustCode(t, 0); r.stdout != "codex\n" {
		t.Errorf("get agent --profile p = %q", r.stdout)
	}
	if r := h.run("config", "get", "agent"); r.stdout != "claude\n" {
		t.Errorf("get agent = %q", r.stdout)
	}
	r = h.run("config", "list", "--profile", "p")
	r.mustCode(t, 0)
	if f := configLine(t, r.stdout, "agent"); len(f) != 3 || f[1] != "codex" || f[2] != "profile" {
		t.Errorf("agent line %q", f)
	}
	r = h.run("config", "get", "agent", "--profile", "p", "--json")
	if doc := decodeOne(t, r.stdout); doc["source"] != "profile" {
		t.Errorf("json %v", doc)
	}
	h.sb.Setenv("WT_AGENT", "gemini")
	if r := h.run("config", "get", "agent", "--profile", "p"); r.stdout != "gemini\n" {
		t.Errorf("env loses to the profile: %q", r.stdout)
	}
	h.sb.Setenv("WT_AGENT", "")
	h.run("config", "get", "agent", "--profile", "nope").mustCode(t, 2)

	// "Hooks of a profile" and "Event that does not exist in a profile".
	r = h.run("config", "get", "profiles.web.hooks")
	r.mustCode(t, 0)
	if r.stdout != "post-create=npm ci\npost-create=npm run build\npre-cd=echo in\n" {
		t.Errorf("get hooks:\n%s", r.stdout)
	}
	mustContain(t, "stderr", r.stderr, "profiles.web.hooks.post-push")
	r = h.run("config", "list")
	mustContain(t, "list", r.stdout, `{ post-create = ["npm ci", "npm run build"], pre-cd = ["echo in"] }`)
	keys := listKeys(r.stdout)
	if got := keys[len(keys)-8:]; !slices.Equal(got, []string{"profiles.p.agent", "profiles.p.terminal", "profiles.p.editor", "profiles.p.hooks",
		"profiles.web.agent", "profiles.web.terminal", "profiles.web.editor", "profiles.web.hooks"}) {
		t.Errorf("last keys %q", got)
	}
	// "Profile of two lines" and "Terminal at the root".
	if r := h.run("config", "get", "profiles.p.terminal"); r.stdout != "\n" {
		t.Errorf("terminal %q", r.stdout)
	}
	h.userConfig("terminal = \"warp\"\n")
	r = h.run("config", "list")
	r.mustCode(t, 0)
	mustContain(t, "stderr", r.stderr, `"terminal"`, "[profiles.<name>]")
}

func TestProfileCompletions(t *testing.T) {
	h := newHarness(t)
	cloneRepo(h)
	h.userConfig("[profiles.bugfix]\n[profiles.spike]\n")
	for _, args := range [][]string{
		{"create", "feat", "--profile", ""},
		{"resume", "feat", "--profile", ""},
		{"config", "list", "--profile", ""},
		{"config", "get", "agent", "--profile", ""},
	} {
		values, _, r := h.complete(args...)
		if !slices.Equal(values, []string{"bugfix", "spike"}) || r.stderr != "" {
			t.Errorf("%q: %q, stderr %q", args, values, r.stderr)
		}
	}
	if values, _, _ := h.complete("create", "feat", "--profile", "s"); !slices.Equal(values, []string{"spike"}) {
		t.Errorf("prefix: %q", values)
	}
	h.userConfig("[profiles.bugfix\n")
	if values, _, r := h.complete("create", "feat", "--profile", ""); len(values) != 0 || r.stderr != "" {
		t.Errorf("broken config: %q, stderr %q", values, r.stderr)
	}
}

func TestProfilesHelp(t *testing.T) {
	h := newHarness(t)
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"create", "-h"}, []string{"--profile profile", "--no-launch", "--no-agent", "[profiles.<name>]", "default_profile"}},
		{[]string{"resume", "-h"}, []string{"--profile profile", "--no-launch", "[profiles.<name>]", "default_profile", "profile and agent"}},
		{[]string{"config", "-h"}, []string{"[profiles.<name>]", "default_profile", "--no-launch", "the session's profile", "WT_AGENT"}},
		{[]string{"config", "list", "-h"}, []string{"--profile profile"}},
		{[]string{"config", "get", "-h"}, []string{"--profile profile"}},
	} {
		r := h.run(tc.args...)
		r.mustCode(t, 0)
		mustContain(t, strings.Join(tc.args, " "), r.stdout, tc.want...)
	}
}
