package cli_test

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jMautone/worktree-manager/internal/cli"
	"github.com/jMautone/worktree-manager/internal/testutil"
)

// dashScreen is what the dashboard shows: its last frame.
type dashScreen struct {
	mu    sync.Mutex
	frame string
	n     int
}

func (d *dashScreen) set(f string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.frame = sgrRe.ReplaceAllString(f, "")
	d.n++
}

// String is the last frame, without color.
func (d *dashScreen) String() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.frame
}

var sgrRe = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// dash runs wt dash with args in a terminal, as pick runs the picker:
// drive gets the keys and the screen once the dashboard is drawn.
func (h *harness) dash(drive func(keys io.Writer, sc *dashScreen), args ...string) picked {
	h.t.Helper()
	h.tty, h.stdinTTY = true, true
	sc := &dashScreen{}
	defer cli.WatchDash(sc.set)()
	r, w, err := os.Pipe()
	if err != nil {
		h.t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	var stdout, stderr syncBuffer
	done, ended := make(chan int, 1), make(chan struct{})
	go func() {
		defer close(ended)
		done <- h.runWith(r, &stdout, &stderr, append([]string{"dash"}, args...)...)
	}()
	drove := make(chan struct{})
	go func() {
		defer close(drove)
		for !strings.Contains(sc.String(), "wt dash") {
			select {
			case <-ended:
				return
			case <-time.After(5 * time.Millisecond):
			}
		}
		drive(w, sc)
	}()
	select {
	case code := <-done:
		w.Close()
		<-drove
		return picked{code, stdout.String(), stderr.String()}
	case <-time.After(60 * time.Second):
		h.t.Fatalf("wt dash %v did not end\nscreen: %q\nstderr: %q", args, sc.String(), stderr.String())
		return picked{}
	}
}

// waitScreen waits until re matches the screen.
func waitScreen(t *testing.T, sc *dashScreen, re string) {
	t.Helper()
	r := regexp.MustCompile(re)
	deadline := time.Now().Add(20 * time.Second)
	for !r.MatchString(sc.String()) {
		if time.Now().After(deadline) {
			t.Errorf("%q never drawn:\n%s", re, sc.String())
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// keysThen sends keys, each once what precedes it is on the screen: the
// steps are pairs of a pattern ("" for none) and keys.
func keysThen(t *testing.T, w io.Writer, sc *dashScreen, steps ...string) {
	t.Helper()
	for i := 0; i+1 < len(steps); i += 2 {
		if steps[i] != "" {
			waitScreen(t, sc, steps[i])
		}
		io.WriteString(w, steps[i+1])
	}
}

// --- dashboard: Dashboard command line ---

func TestDashCommandLine(t *testing.T) {
	for _, tc := range []struct {
		name          string
		tty, stdinTTY bool
		args          []string
		want          string
	}{
		{"not a terminal", true, false, []string{"dash"}, "needs a terminal"},
		{"output to a pipe", false, true, []string{"dash"}, "needs a terminal"},
		{"an argument", true, true, []string{"dash", "feat"}, `unexpected argument "feat"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			markRepo(h)
			h.tty, h.stdinTTY = tc.tty, tc.stdinTTY
			r := h.run(tc.args...)
			r.mustCode(t, 2)
			if !strings.Contains(r.stderr, tc.want) || r.stdout != "" {
				t.Errorf("stdout %q, stderr %q", r.stdout, r.stderr)
			}
		})
	}
	h := newHarness(t)
	markRepo(h)
	h.tty, h.stdinTTY = true, true
	r := h.run("dash", "--json")
	r.mustCode(t, 2)
	doc := decodeOne(t, r.stderr)
	if doc["schema"] != "wt.error.v1" || doc["code"] != float64(2) || r.stdout != "" {
		t.Errorf("error %v, stdout %q", doc, r.stdout)
	}
	mustContain(t, "hints", r.stderr, "wt list --json")
}

// Scenarios "Without the function", "Quit", "Header" and "Most recent
// first".
func TestDashOpensAndQuits(t *testing.T) {
	h := newHarness(t)
	repo, _ := markRepo(h)
	h.sb.AddWorktree(repo, h.sb.Path("repo.worktrees", "alpha"), "alpha")
	h.sb.AddWorktree(repo, h.sb.Path("repo.worktrees", "zeta"), "zeta")
	h.activate()
	h.now = time.Now().Add(-time.Hour)
	h.run("cd", "alpha").mustCode(t, 0)
	h.now = time.Now().Add(-3 * time.Hour)
	h.run("cd", "zeta").mustCode(t, 0)
	h.now = time.Now()
	h.sb.Setenv("WT_DIRECTIVE_CD_FILE", "")
	last := ""
	p := h.dash(func(w io.Writer, sc *dashScreen) {
		waitScreen(t, sc, `NAME\s+AGENT\s+MARK\s+NEXT\s+USED\s+CHANGES\s+BASE\s+STATE`)
		last = sc.String()
		io.WriteString(w, "q")
	})
	p.mustCode(t, 0)
	s := last
	if strings.Contains(s, "REPO") {
		t.Error("REPO without --all-repos")
	}
	if !regexp.MustCompile(`(?s)alpha\s+1h.*zeta\s+3h.*feat`).MatchString(s) {
		t.Errorf("order: %q", s)
	}
	if p.stderr != "" {
		t.Errorf("stderr %q", p.stderr)
	}
}

// Scenario "Ctrl-C".
func TestDashInterrupted(t *testing.T) {
	h := newHarness(t)
	markRepo(h)
	p := h.dash(func(w io.Writer, sc *dashScreen) { keysThen(t, w, sc, "feat", keyCtrlC) })
	p.mustCode(t, 130)
}

// Scenario "Outside a repository without roots".
func TestDashOutsideRepo(t *testing.T) {
	h := newHarness(t)
	h.cwd = h.sb.Root
	h.tty, h.stdinTTY = true, true
	r := h.run("dash")
	r.mustCode(t, 3)
	if !strings.HasPrefix(r.stderr, "wt: not a git repository") {
		t.Errorf("stderr %q", r.stderr)
	}
}

var _ = cli.SetDashIntervals
var _ = filepath.Join
var _ = testutil.Comparable

// The help of wt dash names its keys and the run file; wt list and wt
// session show name run.
func TestDashHelp(t *testing.T) {
	h := newHarness(t)
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"dash", "--help"}, []string{"enter", "launch", "note", "remove", "filter", "--all-repos", "--no-hooks", "running", "stopped", "run file", "wt list --json"}},
		{[]string{"list", "--help"}, []string{"run:", "run file", "wt dash --help"}},
		{[]string{"session", "show", "--help"}, []string{"next_step, run,", "still alive"}},
	} {
		r := h.run(tc.args...)
		r.mustCode(t, 0)
		mustContain(t, strings.Join(tc.args, " "), r.stdout, tc.want...)
	}
	r := h.run("--help")
	mustContain(t, "wt --help", r.stdout, "dash")
}
