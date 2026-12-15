package cli_test

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jMautone/worktree-manager/internal/cli"
	"github.com/jMautone/worktree-manager/internal/testutil"
)

// fastDash makes wt dash read again every 20 and 60 milliseconds.
func fastDash(t *testing.T) {
	t.Cleanup(cli.SetDashIntervals(20*time.Millisecond, 60*time.Millisecond))
}

// rowOf is the line of the screen of the session name, "" for none.
func rowOf(sc string, name string) string {
	re := regexp.MustCompile(`(?m)^[> ] [@^ ]*\s+` + regexp.QuoteMeta(name) + `\s.*$|(?m)^[> ] [@^ ]*\s+` + regexp.QuoteMeta(name) + `$`)
	return re.FindString(sc)
}

// statusOf is the status line of the screen: the line before the last.
func statusOf(sc string) string {
	lines := strings.Split(sc, "\n")
	if len(lines) < 2 {
		return ""
	}
	return lines[len(lines)-2]
}

// Scenarios "Next step and last use" and "Loose end in the row".
func TestDashRowContent(t *testing.T) {
	h := newHarness(t)
	repo, feat := markRepo(h)
	h.now = time.Now().Add(-3*time.Hour - time.Minute)
	h.activate()
	h.run("cd", "feat").mustCode(t, 0)
	h.sb.Setenv("WT_DIRECTIVE_CD_FILE", "")
	h.now = time.Time{}
	ctxFile := filepath.Join(repo, ".git", "wt", "sessions", "feat", "context.md")
	if err := os.WriteFile(ctxFile, []byte("## Goal\n\nFix it.\n\n## Next step\n\n- Write the expiry test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	closeWith(t, h, testutil.Comparable(t, feat), "Queda pendiente el test de expiración del token.")
	var row string
	h.dash(func(w io.Writer, sc *dashScreen) {
		waitScreen(t, sc, `Write the expiry test`)
		row = rowOf(sc.String(), "feat")
		io.WriteString(w, "q")
	}).mustCode(t, 0)
	for _, want := range []string{`⏸️ "Queda pendiente`, "Write the expiry test"} {
		if !strings.Contains(row, want) {
			t.Errorf("row of feat %q has no %q", row, want)
		}
	}
	if f := strings.Fields(row); len(f) == 0 || f[len(f)-1] != "3h" {
		t.Errorf("row of feat %q does not end with USED 3h", row)
	}
}

// Scenario "Every repository from outside" and "Header of every
// repository".
func TestDashAllRepos(t *testing.T) {
	h := newHarness(t)
	root, _ := crossWorkspace(h)
	h.cwd = root
	var sc string
	h.dash(func(w io.Writer, s *dashScreen) {
		waitScreen(t, s, `REPO\s+NAME`)
		sc = s.String()
		io.WriteString(w, "q")
	}).mustCode(t, 0)
	for _, want := range []string{`api\s+api`, `api\s+feat`, `web\s+web`} {
		if !regexp.MustCompile(want).MatchString(sc) {
			t.Errorf("no %q in\n%s", want, sc)
		}
	}
}

// Scenarios "Marker appears", "New worktree", "Refresh at once" and
// "Warning after closing"; reading changes no file.
func TestDashRefresh(t *testing.T) {
	fastDash(t)
	h := newHarness(t)
	repo, _ := markRepo(h)
	h.run("mark", "feat", "first").mustCode(t, 0)
	rec := recordPath(repo, "feat")
	before, _ := os.Stat(rec)
	bad := h.sb.Path("repo.worktrees", "bad")
	h.sb.AddWorktree(repo, bad, "bad")
	if err := os.MkdirAll(filepath.Dir(recordPath(repo, "bad")), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(recordPath(repo, "bad"), []byte("not = [toml"), 0o644); err != nil {
		t.Fatal(err)
	}
	p := h.dash(func(w io.Writer, sc *dashScreen) {
		waitScreen(t, sc, `first`)
		if err := os.WriteFile(recordPath(repo, "feat"), []byte("schema = \"wt.session.v1\"\n[marker]\ntext = \"review\"\nsource = \"user\"\ntime = 2026-12-09T21:00:00Z\n"), 0o644); err != nil {
			t.Error(err)
		}
		waitScreen(t, sc, `feat\s+review`)
		h.sb.AddWorktree(repo, h.sb.Path("repo.worktrees", "extra"), "extra")
		waitScreen(t, sc, `extra`)
		h.sb.AddWorktree(repo, h.sb.Path("repo.worktrees", "more"), "more")
		io.WriteString(w, "r")
		waitScreen(t, sc, `more`)
		time.Sleep(150 * time.Millisecond) // several reads of the bad record
		io.WriteString(w, "q")
	})
	p.mustCode(t, 0)
	if n := strings.Count(p.stderr, "\n"); n != 1 || !strings.Contains(p.stderr, "wt: warning: ignoring the state of worktree bad") {
		t.Errorf("stderr %q: want one warning naming bad", p.stderr)
	}
	_ = before
}

// Reading changes no record.
func TestDashReadsOnly(t *testing.T) {
	fastDash(t)
	h := newHarness(t)
	repo, _ := markRepo(h)
	h.run("mark", "feat", "first").mustCode(t, 0)
	rec := recordPath(repo, "feat")
	data, _ := os.ReadFile(rec)
	before, _ := os.Stat(rec)
	h.dash(func(w io.Writer, sc *dashScreen) {
		waitScreen(t, sc, `first`)
		time.Sleep(200 * time.Millisecond)
		io.WriteString(w, "q")
	}).mustCode(t, 0)
	after, _ := os.Stat(rec)
	got, _ := os.ReadFile(rec)
	if !after.ModTime().Equal(before.ModTime()) || string(got) != string(data) {
		t.Error("the dashboard changed a record")
	}
}

// Scenarios "Agent waiting", "Agent running without hooks" and "Terminal
// closed while working".
func TestDashAgentColumn(t *testing.T) {
	h := newHarness(t)
	repo, feat := markRepo(h)
	fix := h.sb.Path("repo.worktrees", "fix")
	h.sb.AddWorktree(repo, fix, "fix")
	run := h.sb.Path("repo.worktrees", "run")
	h.sb.AddWorktree(repo, run, "run")
	mustBeSilent(t, h.hook(hookInput("abc", testutil.Comparable(t, feat)), "claude", "prompt"))
	mustBeSilent(t, h.hook(hookInput("abc", testutil.Comparable(t, feat)), "claude", "stop"))
	mustBeSilent(t, h.hook(hookInput("def", testutil.Comparable(t, fix)), "claude", "prompt"))
	writeRunFile(t, repo, "fix", "claude", deadPID(t))
	writeRunFile(t, repo, "run", "codex", os.Getpid())
	var sc string
	h.dash(func(w io.Writer, s *dashScreen) {
		waitScreen(t, s, `codex running`)
		sc = s.String()
		io.WriteString(w, "q")
	}).mustCode(t, 0)
	for name, want := range map[string]string{"feat": "claude waiting", "fix": "claude stopped", "run": "codex running"} {
		if row := rowOf(sc, name); !strings.Contains(row, want) {
			t.Errorf("row of %s %q, want %q", name, row, want)
		}
	}
}

// Scenarios "Filter by agent" and "Letters in the filter".
func TestDashFilter(t *testing.T) {
	h := newHarness(t)
	repo, _ := markRepo(h)
	writeRunFile(t, repo, "feat", "codex", os.Getpid())
	var sc string
	h.dash(func(w io.Writer, s *dashScreen) {
		keysThen(t, w, s, `codex`, "/codex\r")
		waitScreen(t, s, `1/2`)
		sc = s.String()
		io.WriteString(w, "/xl")
		waitScreen(t, s, `/codexxl`)
		io.WriteString(w, keyEsc)
		waitScreen(t, s, `2/2`)
		io.WriteString(w, "q")
	}).mustCode(t, 0)
	if rowOf(sc, "feat") == "" || rowOf(sc, "repo") != "" {
		t.Errorf("filtered:\n%s", sc)
	}
}

// Scenarios "Resume a session" and "Exit code of the agent".
func TestDashResume(t *testing.T) {
	h := newHarness(t)
	_, feat, directive := resumeRepo(h)
	p := h.dash(func(w io.Writer, sc *dashScreen) {
		keysThen(t, w, sc, `feat`, "/feat\r", `1/2`, keyEnter)
	})
	p.mustCode(t, 0)
	if got := readDirective(t, directive); got != feat {
		t.Errorf("directive %q, want %q", got, feat)
	}
	out := afterPicker(t, p.stdout)
	if !strings.Contains(out, "path      "+feat) {
		t.Errorf("no brief after the dashboard: %q", out)
	}

	h.userConfig("[agents.four]\ncommand = " + tomlArray(shellArgv("exit 4", "exit /b 4")...) + "\n")
	h.run("mark", "feat", "--clear")
	writeRecordAgent(t, h, "feat", "four")
	p = h.dash(func(w io.Writer, sc *dashScreen) {
		keysThen(t, w, sc, `feat`, "/feat\r", `1/2`, keyEnter)
	})
	p.mustCode(t, 4)

	// With --dry-run, what wt resume --dry-run prints.
	p = h.dash(func(w io.Writer, sc *dashScreen) {
		keysThen(t, w, sc, `feat`, "/feat\r", `1/2`, keyEnter)
	}, "--dry-run")
	p.mustCode(t, 0)
	if out := afterPicker(t, p.stdout); !strings.Contains(out, "would change directory to "+feat) {
		t.Errorf("dry run: %q", out)
	}
}

// writeRecordAgent gives the session name the agent, as wt resume
// --agent does, without running it.
func writeRecordAgent(t *testing.T, h *harness, name, agent string) {
	t.Helper()
	h.run("resume", name, "--agent="+agent, "--dry-run").mustCode(t, 0)
	r := h.run("session", "show", name, "--json")
	if !strings.Contains(r.stdout, `"agent"`) {
		t.Fatal(r.stdout)
	}
	repo := h.repo()
	path := recordPath(repo, name)
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "agent = ") {
		data = append(data, []byte("agent = \""+agent+"\"\n")...)
		if !strings.Contains(string(data), "schema") {
			data = append([]byte("schema = \"wt.session.v1\"\n"), data...)
		}
		os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// Scenario "Resume without the function".
func TestDashResumeWithoutFunction(t *testing.T) {
	h := newHarness(t)
	markRepo(h)
	var status string
	h.dash(func(w io.Writer, sc *dashScreen) {
		keysThen(t, w, sc, `feat`, "/feat\r", `1/2`, keyEnter)
		waitScreen(t, sc, `shell integration is not active`)
		status = statusOf(sc.String())
		io.WriteString(w, "q")
	}).mustCode(t, 0)
	if !strings.Contains(status, "shell integration is not active") {
		t.Errorf("status %q", status)
	}
}
