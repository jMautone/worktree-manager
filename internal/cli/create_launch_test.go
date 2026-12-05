package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jMautone/worktree-manager/internal/launch"
	"github.com/jMautone/worktree-manager/internal/testutil"
)

// launchRecorder writes an executable sh script at <sandbox>/bin/<name>
// that writes its arguments, one per line, then its working directory, to
// out, at once: a launch is detached, and the test waits for out to exist.
func (h *harness) launchRecorder(name, out string) string {
	h.t.Helper()
	if runtime.GOOS == "windows" {
		h.t.Skip("the recorder is an sh script; Windows has its own tests")
	}
	p := h.sb.Path("bin", name)
	h.sb.WriteFile(p, "#!/bin/sh\n{ printf '%s\\n' \"$@\"; pwd; } > '"+out+".tmp'\nmv '"+out+".tmp' '"+out+"'\n")
	if err := os.Chmod(p, 0o755); err != nil {
		h.t.Fatal(err)
	}
	return p
}

// waitLines waits for the file at path, written by a detached launch, and
// returns its lines.
func waitLines(t *testing.T, path string) []string {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(path); err == nil {
			return lines(t, path)
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s was not written", path)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// waitContains waits for the file at path to contain want.
func waitContains(t *testing.T, path, want string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		b, _ := os.ReadFile(path)
		if strings.Contains(string(b), want) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s has %q, want %q", path, b, want)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// launchConfig writes the user file with the terminal launcher rec and the
// editor launcher ed, both the recorder, plus extra lines.
func (h *harness) launchConfig(rec, ed string, extra ...string) {
	h.t.Helper()
	lines := append(extra,
		"[launchers.rec]", "command = "+tomlArray(rec, "{argv}"),
		"[launchers.ed]", "command = "+tomlArray(ed, "{path}"))
	h.userConfig(strings.Join(lines, "\n") + "\n")
}

// otherPreset is a preset that is not available on the OS the test runs on.
func otherPreset() string {
	if runtime.GOOS == "darwin" {
		return "pwsh"
	}
	return "terminal"
}

// launcherNames is the hint's list of launchers: names, plus the presets
// available on the OS the test runs on, sorted.
func launcherNames(names ...string) string {
	presets, _ := launch.Presets(runtime.GOOS)[launch.Table].(map[string]any)
	for p := range presets {
		if !slices.Contains(names, p) {
			names = append(names, p)
		}
	}
	slices.Sort(names)
	return strings.Join(names, ", ")
}

// Scenarios of "Arguments and flags" with --in and --editor, and of
// "Terminals and editors" and "Launch failures" of launchers: nothing is
// created.
func TestCreateLaunchErrors(t *testing.T) {
	h := newHarness(t)
	repo, _ := cloneRepo(h)
	h.userConfig(strings.Join([]string{
		"[launchers.rec]", `command = ["true", "{argv}"]`,
		"[launchers.ed]", `command = ["true", "{path}"]`,
		"[launchers.p]", `preset = "warp"`,
		"[launchers.missing]", `command = ["/nonexistent/prog", "{argv}"]`,
		"[launchers.pl]", `plugin = "nope"`,
		"[launchers.other]", `preset = "` + otherPreset() + `"`,
	}, "\n") + "\n")
	for _, tc := range []struct {
		args []string
		code int
		want []string
	}{
		{[]string{"--in", "rec", "-x", "echo hi"}, 2, []string{"--in", "-x"}},
		{[]string{"--in", "rec", "--cd"}, 2, []string{"--in", "--cd"}},
		{[]string{"--in", "nope"}, 2, []string{`"nope"`, launcherNames("ed", "missing", "other", "p", "pl", "rec")}},
		{[]string{"--in", "ed"}, 2, []string{"ed", "--editor=ed"}},
		{[]string{"--editor=p"}, 2, []string{"p", "--in p"}},
		{[]string{"--editor"}, 2, []string{"--editor=<launcher>"}},
		{[]string{"--in", "missing"}, 1, []string{"missing", "/nonexistent/prog"}},
		{[]string{"--editor=missing"}, 1, []string{"missing", "/nonexistent/prog"}},
		{[]string{"--in", "pl"}, 1, []string{"pl", "wt-launch-nope"}},
		{[]string{"--in", "other"}, 1, []string{"other", "is not available on"}},
	} {
		args := append([]string{"create", "feat"}, tc.args...)
		r := h.run(args...)
		if r.code != tc.code || r.stdout != "" {
			t.Errorf("wt %q: exit %d, stdout %q, want exit %d", args, r.code, r.stdout, tc.code)
		}
		mustContain(t, strings.Join(args, " "), r.stderr, tc.want...)
		if h.branchHead(repo, "feat") != "" || h.worktreeCount(repo) != 1 {
			t.Fatalf("wt %q created something", args)
		}
	}
}

// "Create in another terminal with an agent", "Another terminal leaves the
// shell where it was" and "Session argv" of launchers.
func TestCreateInAnotherTerminal(t *testing.T) {
	h := newHarness(t)
	cloneRepo(h)
	out := h.sb.Path("rec.txt")
	rec := h.launchRecorder("rec", out)
	h.launchConfig(rec, rec)
	directive := h.activate()

	r := h.run("create", "feat", "--in", "rec", "--agent=claude")
	r.mustCode(t, 0)
	if lastLine(r.stdout) != "launched repo:feat in rec" {
		t.Errorf("stdout:\n%s", r.stdout)
	}
	if got := readDirective(t, directive); got != "" {
		t.Errorf("directive %q", got)
	}
	path := createdPath(t, r.stdout)
	got := waitLines(t, out)
	if len(got) != 9 || got[1] != "-C" || got[2] != path || !slices.Equal(got[3:8], []string{"session", "run", "@", "--agent=claude", "--fresh"}) {
		t.Errorf("rec recorded %q", got)
	}
	if !filepath.IsAbs(got[0]) {
		t.Errorf("argv[0] %q is not absolute", got[0])
	}
	if got[8] != testutil.Comparable(t, path) && got[8] != path {
		t.Errorf("rec ran in %q", got[8])
	}
	show := h.run("session", "show", "feat", "--json")
	show.mustCode(t, 0)
	if decodeOne(t, show.stdout)["agent"] != "claude" {
		t.Errorf("session show:\n%s", show.stdout)
	}

	// Without --agent, the terminal runs no agent.
	os.Remove(out)
	h.run("create", "fix", "--in", "rec").mustCode(t, 0)
	if got := waitLines(t, out); got[len(got)-2] != "--no-agent" {
		t.Errorf("rec recorded %q", got)
	}
}

// "Editor and agent in this terminal" and "Editor opens the folder".
func TestCreateWithAnEditor(t *testing.T) {
	h := newHarness(t)
	cloneRepo(h)
	out := h.sb.Path("ed.txt")
	ed := h.launchRecorder("ed", out)
	h.launchConfig(ed, ed, "[agents.show]", `command = ["git", "branch", "--show-current"]`)
	directive := h.activate()

	r := h.run("create", "feat", "--editor=ed", "--agent=show")
	r.mustCode(t, 0)
	path := createdPath(t, r.stdout)
	if !strings.Contains(r.stdout, "\nlaunched repo:feat in ed\n") || lastLine(r.stdout) != "feat" {
		t.Errorf("stdout:\n%s", r.stdout)
	}
	mustDirective(t, directive, path)
	if got := waitLines(t, out); len(got) != 2 || got[0] != path {
		t.Errorf("ed recorded %q", got)
	}
}

// "Editor before the terminal", and --json: the document, no launched line.
func TestCreateEditorThenTerminal(t *testing.T) {
	h := newHarness(t)
	cloneRepo(h)
	if runtime.GOOS == "windows" {
		t.Skip("sh")
	}
	h.userConfig("[launchers.rec]\ncommand = [\"true\", \"{argv}\"]\n[launchers.ed]\ncommand = [\"true\"]\n")
	r := h.run("create", "feat", "--in", "rec", "--editor=ed")
	r.mustCode(t, 0)
	if !strings.HasSuffix(r.stdout, "\nlaunched repo:feat in ed\nlaunched repo:feat in rec\n") {
		t.Errorf("stdout:\n%s", r.stdout)
	}
	r = h.run("create", "fix", "--in", "rec", "--editor=ed", "--json")
	r.mustCode(t, 0)
	if doc := decodeOne(t, r.stdout); doc["schema"] != "wt.create.v1" {
		t.Errorf("stdout:\n%s", r.stdout)
	}
}

// "Nothing launched when a hook fails".
func TestCreateNothingLaunchedWhenAHookFails(t *testing.T) {
	h := newHarness(t)
	repo, _ := cloneRepo(h)
	out := h.sb.Path("rec.txt")
	rec := h.launchRecorder("rec", out)
	h.launchConfig(rec, rec, `hooks.post-create = ["exit 1"]`)
	r := h.run("create", "feat", "--in", "rec", "--editor=ed")
	r.mustCode(t, 7)
	if h.branchHead(repo, "feat") == "" || strings.Contains(r.stdout, "launched") {
		t.Errorf("stdout:\n%s", r.stdout)
	}
	time.Sleep(200 * time.Millisecond)
	if exists(out) {
		t.Error("a launcher ran")
	}
}

// "Plugin receives the document", "Plugin that fails" and "Session in the
// document".
func TestCreateWithAPlugin(t *testing.T) {
	h := newHarness(t)
	repo, _ := cloneRepo(h)
	if runtime.GOOS == "windows" {
		t.Skip("sh scripts")
	}
	bin := h.sb.Path("plugins")
	doc := h.sb.Path("doc.json")
	h.sb.WriteFile(filepath.Join(bin, "wt-launch-rec"), "#!/bin/sh\ncat > '"+doc+"'\necho plugin says hi\n")
	h.sb.WriteFile(filepath.Join(bin, "wt-launch-bad"), "#!/bin/sh\nexit 3\n")
	for _, n := range []string{"wt-launch-rec", "wt-launch-bad"} {
		if err := os.Chmod(filepath.Join(bin, n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	h.sb.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	h.userConfig("[launchers.rec]\nplugin = \"rec\"\n[launchers.bad]\nplugin = \"bad\"\n")

	r := h.run("create", "feat", "--in", "rec", "--no-cd")
	r.mustCode(t, 0)
	path := createdPath(t, r.stdout)
	if lastLine(r.stdout) != "launched repo:feat in rec" || !strings.Contains(r.stderr, "plugin says hi") {
		t.Errorf("stdout:\n%s\nstderr:\n%s", r.stdout, r.stderr)
	}
	var got struct {
		Schema, Launcher, Path, Title string
		Argv                          []string
		Env                           map[string]string
		Session                       map[string]any
	}
	if err := json.Unmarshal([]byte(fileText(t, doc)), &got); err != nil {
		t.Fatal(err)
	}
	if got.Schema != "wt.launch.v1" || got.Launcher != "rec" || got.Path != path || got.Title != "repo:feat" ||
		len(got.Argv) != 7 || got.Argv[6] != "--no-agent" || got.Env == nil || got.Session["name"] != "feat" {
		t.Errorf("document %+v", got)
	}

	// An editor plugin receives no argv.
	r = h.run("create", "ed", "--editor=rec", "--no-cd")
	r.mustCode(t, 0)
	if err := json.Unmarshal([]byte(fileText(t, doc)), &got); err != nil || len(got.Argv) != 0 {
		t.Errorf("editor document: %v, argv %q", err, got.Argv)
	}

	r = h.run("create", "fix", "--in", "bad", "--no-cd")
	r.mustCode(t, 1)
	mustContain(t, "stderr", r.stderr, "bad", "3")
	if h.branchHead(repo, "fix") == "" {
		t.Error("the worktree did not remain created")
	}
}

// "wt does not wait for the launcher" and "Output of the launcher".
func TestCreateCommandLauncherIsDetached(t *testing.T) {
	h := newHarness(t)
	repo, _ := cloneRepo(h)
	if runtime.GOOS == "windows" {
		t.Skip("sh")
	}
	h.userConfig("[launchers.slow]\ncommand = [\"sh\", \"-c\", \"echo hello {name}; sleep 5\"]\n")
	start := time.Now()
	h.run("create", "feat", "--editor=slow", "--no-cd").mustCode(t, 0)
	if d := time.Since(start); d > 4*time.Second {
		t.Errorf("wt waited %v", d)
	}
	waitContains(t, filepath.Join(repo, ".git", "wt", "logs", "feat", "launch.log"), "hello feat")
}

// "Preview in another terminal" and "Preset in a dry run".
func TestCreateLaunchPreview(t *testing.T) {
	h := newHarness(t)
	repo, _ := cloneRepo(h)
	out := h.sb.Path("rec.txt")
	rec := h.launchRecorder("rec", out)
	h.launchConfig(rec, rec)
	h.sb.Setenv("WT_FETCH_BEFORE_CREATE", "0")
	h.activate()
	r := h.run("create", "feat", "--dry-run", "--in", "rec", "--editor=ed", "--agent=claude")
	r.mustCode(t, 0)
	got := strings.Split(strings.TrimSuffix(r.stdout, "\n"), "\n")
	if len(got) != 3 || !strings.HasPrefix(got[0], "would create worktree ") || got[1] != "would launch repo:feat in ed" || got[2] != "would launch repo:feat in rec" {
		t.Errorf("stdout:\n%s", r.stdout)
	}
	time.Sleep(200 * time.Millisecond)
	if exists(out) || h.branchHead(repo, "feat") != "" {
		t.Error("the dry run launched or created")
	}

	// A preset plans its files and writes none.
	h.goos = "darwin"
	r = h.run("create", "feat", "--dry-run", "--in", "warp")
	r.mustCode(t, 0)
	if lastLine(r.stdout) != "would launch repo:feat in warp" {
		t.Errorf("stdout:\n%s", r.stdout)
	}
	if exists(filepath.Join(h.sb.Getenv("HOME"), ".warp")) {
		t.Error("the dry run wrote the preset's file")
	}
}

// "Completions" of create with --in and --editor, and "Launchers (Windows)".
func TestCreateLaunchCompletions(t *testing.T) {
	h := newHarness(t)
	cloneRepo(h)
	h.userConfig("[launchers.code]\ncommand = [\"code\", \"{path}\"]\n[launchers.rec]\ncommand = [\"rec\", \"{argv}\"]\n[launchers.pl]\nplugin = \"x\"\n")
	presets := launch.Presets(runtime.GOOS)[launch.Table].(map[string]any)
	wantIn := []string{"pl", "rec"}
	for n := range presets {
		wantIn = append(wantIn, n)
	}
	slices.Sort(wantIn)
	if got, _, _ := h.complete("create", "feat", "--in", ""); !slices.Equal(got, wantIn) {
		t.Errorf("--in: offered %q, want %q", got, wantIn)
	}
	if got, _, _ := h.complete("create", "feat", "--editor="); !slices.Equal(got, []string{"code", "pl", "rec"}) {
		t.Errorf("--editor=: offered %q", got)
	}
}

// The help of the launchers: create, resume, session run and config.
func TestLaunchersHelp(t *testing.T) {
	h := newHarness(t)
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"create", "-h"}, []string{"--in launcher", "--editor=<launcher>", "[launchers.code]", "wt session run", "terminal (macOS)"}},
		{[]string{"resume", "-h"}, []string{"--in launcher", "--editor=<launcher>", "wt session run"}},
		{[]string{"session", "-h"}, []string{"run ", "wt session run"}},
		{[]string{"session", "run", "-h"}, []string{"--fresh", "--no-agent", "session run @", "your shell", "$SHELL -l", "pwsh -NoLogo"}},
		{[]string{"config", "-h"}, []string{"[launchers.<name>]", "{argv}", "wt-launch-tmux", "wt.launch.v1", "launch.log", "pwsh (Windows)", "may not define launchers"}},
	} {
		r := h.run(tc.args...)
		r.mustCode(t, 0)
		mustContain(t, strings.Join(tc.args, " "), r.stdout, tc.want...)
	}
}
