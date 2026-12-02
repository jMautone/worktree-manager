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
)

// resumeLaunchRepo is resumeRepo with the recorder as the terminal
// launcher rec and the editor launcher ed, and the agent echo. It returns
// the file the recorder writes.
func resumeLaunchRepo(h *harness, extra ...string) (repo, feat, directive, out string) {
	h.t.Helper()
	repo, feat, directive = resumeRepo(h)
	out = h.sb.Path("rec.txt")
	rec := h.launchRecorder("rec", out)
	h.launchConfig(rec, rec, append(extra, strings.TrimSuffix(echoAgent, "\n"))...)
	return repo, feat, directive, out
}

// "Unknown launcher for resume" and the other launcher errors: no hook runs,
// the shell stays.
func TestResumeLaunchErrors(t *testing.T) {
	h := newHarness(t)
	repo, feat, directive, _ := resumeLaunchRepo(h,
		`hooks.pre-cd = ["echo ran > pre.txt"]`,
		"[launchers.p]", `preset = "warp"`,
		"[launchers.pl]", `plugin = "nope"`)
	for _, tc := range []struct {
		args []string
		code int
		want []string
	}{
		{[]string{"--in", "nope"}, 2, []string{`"nope"`, "ed, p, pl, rec"}},
		{[]string{"--in", "ed"}, 2, []string{"--editor=ed"}},
		{[]string{"--editor=p"}, 2, []string{"--in p"}},
		{[]string{"--editor"}, 2, []string{"--editor=<launcher>"}},
		{[]string{"--in", "pl"}, 1, []string{"pl", "wt-launch-nope"}},
	} {
		args := append([]string{"resume", "feat", "--no-agent"}, tc.args...)
		r := h.run(args...)
		if r.code != tc.code || r.stdout != "" {
			t.Errorf("wt %q: exit %d, stdout %q, want exit %d", args, r.code, r.stdout, tc.code)
		}
		mustContain(t, strings.Join(args, " "), r.stderr, tc.want...)
	}
	if readDirective(t, directive) != "" || exists(filepath.Join(repo, "pre.txt")) || exists(filepath.Join(feat, "pre.txt")) || exists(recordPath(repo, "feat")) {
		t.Error("an error moved the shell, ran a hook or wrote the record")
	}
}

// "Resume in another terminal" and "Argv of a resume".
func TestResumeInAnotherTerminal(t *testing.T) {
	h := newHarness(t)
	repo, feat, directive, out := resumeLaunchRepo(h)
	h.sb.WriteFile(recordPath(repo, "feat"), "schema = \"wt.session.v1\"\nagent = \"echo\"\n")
	r := h.run("resume", "feat", "--in", "rec")
	r.mustCode(t, 0)
	if r.stdout != "launched repo:feat in rec\n" {
		t.Errorf("stdout:\n%s", r.stdout)
	}
	if got := readDirective(t, directive); got != "" {
		t.Errorf("directive %q", got)
	}
	got := waitLines(t, out)
	if len(got) != 8 || got[2] != feat || !slices.Equal(got[3:7], []string{"session", "run", "@", "--agent=echo"}) {
		t.Errorf("rec recorded %q", got)
	}
	if rec := readRecord(t, recordPath(repo, "feat")); rec["last_used"] == nil {
		t.Errorf("record %v", rec)
	}

	os.Remove(out)
	h.run("resume", "feat", "--in", "rec", "--fresh").mustCode(t, 0)
	if got := waitLines(t, out); !slices.Equal(got[len(got)-3:len(got)-1], []string{"--agent=echo", "--fresh"}) {
		t.Errorf("--fresh: rec recorded %q", got)
	}
	os.Remove(out)
	h.run("resume", "feat", "--in", "rec", "--no-agent").mustCode(t, 0)
	if got := waitLines(t, out); got[len(got)-2] != "--no-agent" {
		t.Errorf("--no-agent: rec recorded %q", got)
	}
}

// "Another terminal without the function".
func TestResumeInAnotherTerminalWithoutTheFunction(t *testing.T) {
	h := newHarness(t)
	_, feat, _, out := resumeLaunchRepo(h)
	h.sb.Setenv("WT_DIRECTIVE_CD_FILE", "")
	h.run("resume", "feat", "--in", "rec").mustCode(t, 0)
	if got := waitLines(t, out); got[2] != feat {
		t.Errorf("rec recorded %q", got)
	}
}

// "Resume with an editor".
func TestResumeWithAnEditor(t *testing.T) {
	h := newHarness(t)
	_, feat, directive, out := resumeLaunchRepo(h)
	r := h.run("resume", "feat", "--editor=ed", "--no-agent")
	r.mustCode(t, 0)
	if !strings.HasPrefix(r.stdout, "feat\n") || !strings.HasSuffix(r.stdout, "\nlaunched repo:feat in ed\n") {
		t.Errorf("stdout:\n%s", r.stdout)
	}
	if got := readDirective(t, directive); got != feat {
		t.Errorf("directive %q", got)
	}
	if got := waitLines(t, out); got[0] != feat {
		t.Errorf("ed recorded %q", got)
	}
}

// "Launch fails during a resume", "Plugin as an editor" and "Session in the
// document".
func TestResumeWithAPlugin(t *testing.T) {
	h := newHarness(t)
	repo, feat, directive := resumeRepo(h)
	if runtime.GOOS == "windows" {
		t.Skip("sh scripts")
	}
	bin := h.sb.Path("plugins")
	doc := h.sb.Path("doc.json")
	h.sb.WriteFile(filepath.Join(bin, "wt-launch-rec"), "#!/bin/sh\ncat > '"+doc+"'\n")
	h.sb.WriteFile(filepath.Join(bin, "wt-launch-bad"), "#!/bin/sh\nexit 3\n")
	for _, n := range []string{"wt-launch-rec", "wt-launch-bad"} {
		if err := os.Chmod(filepath.Join(bin, n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	h.sb.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	h.userConfig(echoAgent + "[launchers.pl]\nplugin = \"rec\"\n[launchers.b]\nplugin = \"bad\"\n")
	h.sb.WriteFile(recordPath(repo, "feat"), "schema = \"wt.session.v1\"\nagent = \"echo\"\n")

	r := h.run("resume", "feat", "--editor=pl")
	r.mustCode(t, 0)
	if lastLine(r.stdout) != "again feat" {
		t.Errorf("stdout:\n%s", r.stdout)
	}
	var got struct {
		Path, Title string
		Argv        []string
		Session     map[string]any
	}
	if err := json.Unmarshal([]byte(fileText(t, doc)), &got); err != nil {
		t.Fatal(err)
	}
	if got.Path != feat || got.Title != "repo:feat" || len(got.Argv) != 0 || got.Session["name"] != "feat" || got.Session["agent"] != "echo" || got.Session["last_used"] == nil {
		t.Errorf("document %+v", got)
	}

	h.activate()
	directive = h.sb.Getenv("WT_DIRECTIVE_CD_FILE")
	r = h.run("resume", "feat", "--editor=b")
	r.mustCode(t, 1)
	mustContain(t, "stderr", r.stderr, "b", "3")
	if strings.Contains(r.stdout, "again") {
		t.Errorf("the agent ran:\n%s", r.stdout)
	}
	if got := readDirective(t, directive); got != feat {
		t.Errorf("directive %q", got)
	}
}

// "Preview a resume in another terminal", and a preview with an editor.
func TestResumeLaunchPreview(t *testing.T) {
	h := newHarness(t)
	repo, feat, directive, out := resumeLaunchRepo(h)
	before := "schema = \"wt.session.v1\"\nagent = \"echo\"\nlast_used = 2026-11-01T10:00:00Z\n"
	h.sb.WriteFile(recordPath(repo, "feat"), before)
	r := h.run("resume", "feat", "--in", "rec", "--dry-run")
	r.mustCode(t, 0)
	if r.stdout != "would launch repo:feat in rec\n" {
		t.Errorf("stdout:\n%s", r.stdout)
	}
	r = h.run("resume", "feat", "--editor=ed", "--dry-run")
	r.mustCode(t, 0)
	if firstLine(r.stdout) != "would change directory to "+feat || !strings.HasSuffix(r.stdout, "\nwould launch repo:feat in ed\nwould run echo again feat\n") {
		t.Errorf("stdout:\n%s", r.stdout)
	}
	time.Sleep(200 * time.Millisecond)
	if exists(out) || readDirective(t, directive) != "" || readRecord(t, recordPath(repo, "feat"))["last_used"] != time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC) {
		t.Error("the dry run launched, moved the shell or changed the record")
	}
}

// "Launchers for resume", "Editors for resume" and the subcommands of
// wt session.
func TestResumeLaunchCompletions(t *testing.T) {
	h := newHarness(t)
	markRepo(h)
	h.userConfig("[launchers.code]\ncommand = [\"code\", \"{path}\"]\n[launchers.rec]\ncommand = [\"rec\", \"{argv}\"]\n")
	if got, _, _ := h.complete("resume", "feat", "--in", ""); !slices.Contains(got, "rec") || slices.Contains(got, "code") {
		t.Errorf("--in: offered %q", got)
	}
	if got, _, _ := h.complete("resume", "feat", "--editor="); !slices.Equal(got, []string{"code", "rec"}) {
		t.Errorf("--editor=: offered %q", got)
	}
	if got, _, _ := h.complete("session", ""); !slices.Contains(got, "run") || !slices.Contains(got, "show") {
		t.Errorf("session: offered %q", got)
	}
	if got, _, _ := h.complete("session", "run", "feat", "--agent="); !slices.Contains(got, "claude") {
		t.Errorf("session run --agent=: offered %q", got)
	}
}
