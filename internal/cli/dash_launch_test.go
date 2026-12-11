package cli_test

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jMautone/worktree-manager/internal/testutil"
)

// onFeat opens the filter, keeps only feat and closes the filter, so that
// feat is the highlighted row.
func onFeat(t *testing.T, w io.Writer, sc *dashScreen) {
	t.Helper()
	keysThen(t, w, sc, `feat`, "/feat\r", ` 1/\d+`, "")
}

// chooseIn moves the cursor of the list of l to name and presses Enter.
func chooseIn(t *testing.T, w io.Writer, sc *dashScreen, name string) {
	t.Helper()
	waitScreen(t, sc, `launch in:`)
	for range 20 {
		status := statusOf(sc.String())
		if strings.Contains(status, "["+name+"]") {
			io.WriteString(w, "\r")
			return
		}
		io.WriteString(w, "j")
		deadline := time.Now().Add(2 * time.Second)
		for statusOf(sc.String()) == status {
			if time.Now().After(deadline) {
				t.Fatalf("no %s in the list: %q", name, status)
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	t.Fatalf("no %s in the list: %q", name, statusOf(sc.String()))
}

// dashLaunchRepo is resumeLaunchRepo with the editor ed writing to its
// own file, and extra lines first in the user file. It returns the files
// of rec and ed.
func dashLaunchRepo(h *harness, extra ...string) (repo, feat, out, edOut string) {
	h.t.Helper()
	repo, feat, _ = resumeRepo(h)
	out, edOut = h.sb.Path("rec.txt"), h.sb.Path("ed.txt")
	rec := h.launchRecorder("rec", out)
	ed := h.launchRecorder("ed", edOut)
	h.launchConfig(rec, ed, append(extra, strings.TrimSuffix(echoAgent, "\n"))...)
	h.sb.WriteFile(recordPath(repo, "feat"), "schema = \"wt.session.v1\"\nagent = \"echo\"\n")
	return repo, feat, out, edOut
}

// --- dashboard: Launching from the dashboard ---

// Scenarios "Launch a session", "Terminal of the profile first" and "No
// editor from the dashboard".
func TestDashLaunch(t *testing.T) {
	h := newHarness(t)
	h.goos = "linux"
	a := h.sb.Path("bin", "a")
	h.sb.WriteFile(a, "#!/bin/sh\n")
	os.Chmod(a, 0o755)
	_, feat, out, edOut := dashLaunchRepo(h,
		`default_profile = "p"`,
		"[profiles.p]", `terminal = "rec"`, `editor = "ed"`,
		"[launchers.a]", "command = "+tomlArray(a, "{argv}"))
	var list, status string
	h.dash(func(w io.Writer, sc *dashScreen) {
		onFeat(t, w, sc)
		io.WriteString(w, "l")
		waitScreen(t, sc, `launch in:`)
		list = statusOf(sc.String())
		chooseIn(t, w, sc, "rec")
		waitScreen(t, sc, `launched`)
		status = statusOf(sc.String())
		io.WriteString(w, "q")
	}).mustCode(t, 0)
	if !strings.Contains(list, "[rec]") || !strings.Contains(list, " a ") || strings.Contains(list, "ed") {
		t.Errorf("list %q, want a and rec, on rec", list)
	}
	if !strings.Contains(status, "launched repo:feat in rec") {
		t.Errorf("status %q", status)
	}
	got := waitLines(t, out)
	if got[2] != feat || got[len(got)-2] != "--agent=echo" {
		t.Errorf("rec recorded %q", got)
	}
	time.Sleep(200 * time.Millisecond)
	if exists(edOut) {
		t.Error("the editor of the profile ran")
	}
}

// The list without a profile starts on the first terminal, and the
// dashboard stays open after launching.
func TestDashLaunchStaysOpen(t *testing.T) {
	h := newHarness(t)
	h.goos = "linux"
	_, _, out, _ := dashLaunchRepo(h)
	var after string
	h.dash(func(w io.Writer, sc *dashScreen) {
		onFeat(t, w, sc)
		io.WriteString(w, "l")
		chooseIn(t, w, sc, "rec")
		waitScreen(t, sc, `launched repo:feat in rec`)
		// Esc closes the list without launching.
		io.WriteString(w, "l")
		waitScreen(t, sc, `launch in:`)
		io.WriteString(w, "\x1b")
		waitScreen(t, sc, `enter resume`)
		after = sc.String()
		io.WriteString(w, "q")
	}).mustCode(t, 0)
	if rowOf(after, "feat") == "" {
		t.Errorf("the dashboard closed:\n%s", after)
	}
	waitLines(t, out)
}

// Scenario "Launch fails".
func TestDashLaunchFails(t *testing.T) {
	h := newHarness(t)
	h.goos = "linux"
	repo, _, _ := resumeRepo(h)
	bin := h.sb.Path("plugins")
	h.sb.WriteFile(filepath.Join(bin, "wt-launch-bad"), "#!/bin/sh\nexit 3\n")
	if err := os.Chmod(filepath.Join(bin, "wt-launch-bad"), 0o755); err != nil {
		t.Fatal(err)
	}
	h.sb.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	h.userConfig(echoAgent + "[launchers.b]\nplugin = \"bad\"\n")
	h.sb.WriteFile(recordPath(repo, "feat"), "schema = \"wt.session.v1\"\nagent = \"echo\"\n")
	var status, screen string
	h.dash(func(w io.Writer, sc *dashScreen) {
		onFeat(t, w, sc)
		io.WriteString(w, "l")
		chooseIn(t, w, sc, "b")
		waitScreen(t, sc, `wt-launch-bad|exit`)
		screen = sc.String()
		status = statusOf(screen)
		io.WriteString(w, "q")
	}).mustCode(t, 0)
	if !strings.Contains(status, "b") || strings.Contains(status, "launched") {
		t.Errorf("status %q", status)
	}
	// On Windows, the faked linux splits paths on / only, so the row names
	// feat by its whole path.
	if rowOf(screen, "feat") == "" && !regexp.MustCompile(`(?m)^> .*[\\/]feat\s`).MatchString(screen) {
		t.Errorf("the dashboard closed:\n%s", screen)
	}
}

// With no terminal defined, l says so and names [launchers].
func TestDashLaunchNoTerminal(t *testing.T) {
	h := newHarness(t)
	h.goos = "linux"
	resumeRepo(h)
	var status string
	h.dash(func(w io.Writer, sc *dashScreen) {
		onFeat(t, w, sc)
		io.WriteString(w, "l")
		waitScreen(t, sc, `no terminal launcher`)
		status = statusOf(sc.String())
		io.WriteString(w, "q")
	}).mustCode(t, 0)
	if !strings.Contains(status, "[launchers]") {
		t.Errorf("status %q", status)
	}
}

// Scenario "Hook output in its log", and --dry-run: would launch, and
// nothing runs.
func TestDashLaunchHooks(t *testing.T) {
	h := newHarness(t)
	h.goos = "linux"
	repo, _, out, _ := dashLaunchRepo(h, `hooks.pre-cd = ["echo hello"]`)
	var dry, screen string
	h.dash(func(w io.Writer, sc *dashScreen) {
		onFeat(t, w, sc)
		io.WriteString(w, "l")
		chooseIn(t, w, sc, "rec")
		waitScreen(t, sc, `would launch`)
		dry = statusOf(sc.String())
		io.WriteString(w, "q")
	}, "--dry-run").mustCode(t, 0)
	if !strings.Contains(dry, "would launch repo:feat in rec") {
		t.Errorf("dry run: status %q", dry)
	}
	time.Sleep(200 * time.Millisecond)
	if exists(out) || exists(logPath(filepath.Join(repo, ".git"), "feat", "pre-cd")) {
		t.Error("the dry run launched or ran a hook")
	}

	h.dash(func(w io.Writer, sc *dashScreen) {
		onFeat(t, w, sc)
		io.WriteString(w, "l")
		chooseIn(t, w, sc, "rec")
		waitScreen(t, sc, `launched`)
		screen = sc.String()
		io.WriteString(w, "q")
	}).mustCode(t, 0)
	if strings.Contains(screen, "hello") {
		t.Errorf("the hook's output is on the screen:\n%s", screen)
	}
	waitLines(t, out)
	if log := fileText(t, logPath(filepath.Join(repo, ".git"), "feat", "pre-cd")); !strings.Contains(log, "hello") {
		t.Errorf("log of pre-cd: %q", log)
	}
}

// --- dashboard: Leaving the dashboard ---

// An action that is still running when the user leaves ends first.
func TestDashLeaveWhileBusy(t *testing.T) {
	h := newHarness(t)
	h.goos = "linux"
	done := h.sb.Path("done.txt")
	_, _, out, _ := dashLaunchRepo(h, `hooks.pre-cd = ["sleep 1", "touch '`+done+`'"]`)
	h.dash(func(w io.Writer, sc *dashScreen) {
		onFeat(t, w, sc)
		io.WriteString(w, "l")
		chooseIn(t, w, sc, "rec")
		io.WriteString(w, "\x03")
	}).mustCode(t, 130)
	if !exists(done) {
		t.Error("wt dash exited before the hook ended")
	}
	waitLines(t, out)
}

// --- dashboard: Noting from the dashboard ---

// Scenarios "Note a session" and "Cancel a note", and --dry-run.
func TestDashNote(t *testing.T) {
	h := newHarness(t)
	repo, _ := markRepo(h)
	journal := filepath.Join(repo, ".git", "wt", "sessions", "feat", "journal.md")

	h.dash(func(w io.Writer, sc *dashScreen) {
		onFeat(t, w, sc)
		keysThen(t, w, sc, "", "n", `note> `, "draft", `note> draft`, "\x1b", `enter resume`, "q")
	}).mustCode(t, 0)
	if exists(journal) {
		t.Error("Esc wrote the note")
	}

	var status string
	h.dash(func(w io.Writer, sc *dashScreen) {
		onFeat(t, w, sc)
		keysThen(t, w, sc, "", "n", `note> `, "waiting for review", `note> waiting for review`, "\r")
		waitScreen(t, sc, `would note`)
		status = statusOf(sc.String())
		io.WriteString(w, "q")
	}, "--dry-run").mustCode(t, 0)
	if !strings.Contains(status, "would note feat") || exists(journal) {
		t.Errorf("dry run: status %q, journal %v", status, exists(journal))
	}

	h.dash(func(w io.Writer, sc *dashScreen) {
		onFeat(t, w, sc)
		keysThen(t, w, sc, "", "n", `note> `, "waiting for review", `note> waiting for review`, "\r")
		waitScreen(t, sc, `noted`)
		status = statusOf(sc.String())
		io.WriteString(w, "q")
	}).mustCode(t, 0)
	if !strings.Contains(status, "noted feat") {
		t.Errorf("status %q", status)
	}
	r := h.run("session", "note", "feat")
	r.mustCode(t, 0)
	if !strings.HasSuffix(strings.TrimSpace(r.stdout), "waiting for review") {
		t.Errorf("wt session note feat:\n%s", r.stdout)
	}
}

// --- dashboard: Closing from the dashboard ---

// Scenarios "Close a merged session" and "Cancel the close".
func TestDashClose(t *testing.T) {
	h := newHarness(t)
	repo, feat := removeRepo(h)
	var question, status, after string
	h.dash(func(w io.Writer, sc *dashScreen) {
		onFeat(t, w, sc)
		keysThen(t, w, sc, "", "x", `\[y/N\]`, "n", `enter resume`, "q")
	}).mustCode(t, 0)
	h.mustBeIntact(repo, feat, "feat")

	h.dash(func(w io.Writer, sc *dashScreen) {
		onFeat(t, w, sc)
		io.WriteString(w, "x")
		waitScreen(t, sc, `\[y/N\]`)
		question = statusOf(sc.String())
		io.WriteString(w, "y")
		waitScreen(t, sc, `removed`)
		status = statusOf(sc.String())
		// The filter still holds feat: clear it to see every row.
		keysThen(t, w, sc, "", "/", `esc clear`, "\x1b")
		waitScreen(t, sc, `enter resume`)
		// The board reads the worktrees again after the close, which can
		// end after the status (slow on Windows): wait for one row.
		waitScreen(t, sc, `(?m)^wt dash.* 1/1\s*$`)
		after = sc.String()
		io.WriteString(w, "q")
	}).mustCode(t, 0)
	if question != "remove feat and delete its merged branch feat? [y/N]" {
		t.Errorf("question %q", question)
	}
	if !strings.Contains(status, "removed feat") {
		t.Errorf("status %q", status)
	}
	h.mustBeRemoved(repo, feat)
	if h.branchHead(repo, "feat") != "" {
		t.Error("the merged branch feat still exists")
	}
	if rowOf(after, "feat") != "" {
		t.Errorf("feat is still on the dashboard:\n%s", after)
	}
}

// Scenarios "Close with changes", "Agent running", the main worktree and
// "Preview a close".
func TestDashCloseChecks(t *testing.T) {
	h := newHarness(t)
	repo, feat := removeRepo(h)
	writeRunFile(t, filepath.Join(repo), "feat", "claude", os.Getpid())
	var question, status string
	h.dash(func(w io.Writer, sc *dashScreen) {
		onFeat(t, w, sc)
		io.WriteString(w, "x")
		waitScreen(t, sc, `\[y/N\]`)
		question = statusOf(sc.String())
		io.WriteString(w, "n")
		waitScreen(t, sc, `enter resume`)
		io.WriteString(w, "q")
	}).mustCode(t, 0)
	if !strings.HasSuffix(question, "an agent is running there [y/N]") {
		t.Errorf("question %q", question)
	}

	// Preview a close.
	h.dash(func(w io.Writer, sc *dashScreen) {
		onFeat(t, w, sc)
		keysThen(t, w, sc, "", "x", `\[y/N\]`, "y")
		waitScreen(t, sc, `would remove`)
		status = statusOf(sc.String())
		io.WriteString(w, "q")
	}, "--dry-run").mustCode(t, 0)
	if !strings.Contains(status, "would remove feat") {
		t.Errorf("dry run: status %q", status)
	}
	h.mustBeIntact(repo, feat, "feat")

	// The main worktree: the message of wt remove, without asking. From
	// feat, so that the main worktree is not the dashboard's own.
	h.cwd = feat
	h.dash(func(w io.Writer, sc *dashScreen) {
		keysThen(t, w, sc, `feat`, "/repo\r", ` 1/\d+`, "x")
		waitScreen(t, sc, `main worktree`)
		status = statusOf(sc.String())
		io.WriteString(w, "q")
	}).mustCode(t, 0)
	if !strings.Contains(status, "cannot remove the main worktree") || strings.Contains(status, "[y/N]") {
		t.Errorf("main worktree: status %q", status)
	}
	h.cwd = repo

	// Close with changes.
	h.sb.WriteFile(filepath.Join(feat, "new.txt"), "new\n")
	var screen string
	h.dash(func(w io.Writer, sc *dashScreen) {
		onFeat(t, w, sc)
		io.WriteString(w, "x")
		waitScreen(t, sc, `modified or untracked`)
		io.WriteString(w, "y")
		time.Sleep(100 * time.Millisecond)
		screen = sc.String()
		io.WriteString(w, "q")
	}).mustCode(t, 0)
	if strings.Contains(statusOf(screen), "[y/N]") || rowOf(screen, "feat") == "" {
		t.Errorf("with changes:\n%s", screen)
	}
	h.mustBeIntact(repo, feat, "feat")
}

// Scenario "Own worktree", from inside it and with -C.
func TestDashCloseOwnWorktree(t *testing.T) {
	h := newHarness(t)
	repo, feat := removeRepo(h)
	for _, tc := range []struct {
		cwd  string
		args []string
	}{
		{feat, nil},
		{repo, []string{"-C", feat}},
	} {
		h.cwd = tc.cwd
		var status string
		h.dash(func(w io.Writer, sc *dashScreen) {
			onFeat(t, w, sc)
			io.WriteString(w, "x")
			waitScreen(t, sc, `wt remove @`)
			status = statusOf(sc.String())
			io.WriteString(w, "y")
			time.Sleep(100 * time.Millisecond)
			io.WriteString(w, "q")
		}, tc.args...).mustCode(t, 0)
		if strings.Contains(status, "[y/N]") {
			t.Errorf("%v: status %q", tc.args, status)
		}
		h.mustBeIntact(repo, feat, "feat")
	}
}

// Scenario "Hook fails during a close", and a hook of the repository that
// is not approved.
func TestDashCloseHooks(t *testing.T) {
	h := newHarness(t)
	repo, feat := removeRepo(h)
	h.userConfig(`hooks.pre-remove = ["exit 1"]` + "\n")
	var status string
	h.dash(func(w io.Writer, sc *dashScreen) {
		onFeat(t, w, sc)
		keysThen(t, w, sc, "", "x", `\[y/N\]`, "y")
		waitScreen(t, sc, `pre-remove`)
		status = statusOf(sc.String())
		io.WriteString(w, "q")
	}).mustCode(t, 0)
	// The status names the log, cut at the board's width when the path is
	// long (macOS temporary directories are).
	log := filepath.Join(repo, ".git", "wt", "logs", "feat", "pre-remove.log")
	const in = "the output of the hook is in "
	named := ""
	if i := strings.Index(status, in); i >= 0 {
		named = strings.TrimSuffix(status[i+len(in):], "…")
	}
	if named == "" || !strings.HasPrefix(log, named) && !strings.HasPrefix(testutil.Comparable(t, log), named) {
		t.Errorf("status %q, want the log of pre-remove %s", status, log)
	}
	h.mustBeIntact(repo, feat, "feat")

	h.userConfig("")
	h.repoHooks(repo, hookLine("pre-remove", "echo hi"))
	h.dash(func(w io.Writer, sc *dashScreen) {
		onFeat(t, w, sc)
		io.WriteString(w, "x")
		waitScreen(t, sc, `wt hook approve|\[y/N\]`)
		status = statusOf(sc.String())
		if strings.Contains(status, "[y/N]") {
			io.WriteString(w, "y")
			waitScreen(t, sc, `wt hook approve`)
			status = statusOf(sc.String())
		}
		io.WriteString(w, "q")
	}).mustCode(t, 0)
	if !strings.Contains(status, "wt hook approve") {
		t.Errorf("status %q", status)
	}
	h.mustBeIntact(repo, feat, "feat")
}
