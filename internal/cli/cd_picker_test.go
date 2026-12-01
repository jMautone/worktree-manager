package cli_test

import (
	"bytes"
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

// syncBuffer is an output read while wt writes it.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// Keys as a terminal sends them.
const (
	keyDown  = "\x1b[B"
	keyEnter = "\r"
	keyEsc   = "\x1b"
	keyCtrlC = "\x03"
	keyCtrlU = "\x15"
)

// picked is the result of a run of wt that opened the picker. stdout holds
// everything written to stdout, the picker's drawing included.
type picked struct {
	code           int
	stdout, stderr string
}

// pick runs wt with args in a terminal: stdin and stdout are terminals for
// wt, keys go to its stdin, and drive sends them once the picker is drawn.
// drive gets the output so far, to wait for something to be drawn.
func (h *harness) pick(drive func(keys io.Writer, out *syncBuffer), args ...string) picked {
	h.t.Helper()
	h.tty, h.stdinTTY = true, true
	// An *os.File, as a terminal is: a command that wt starts gets it as
	// its stdin directly, without a copy that would wait for its end.
	r, w, err := os.Pipe()
	if err != nil {
		h.t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	var stdout, stderr syncBuffer
	var errOut io.Writer = &stderr
	if h.combined {
		errOut = &stdout
	}
	done, ended := make(chan int, 1), make(chan struct{})
	go func() {
		defer close(ended)
		done <- h.runWith(r, &stdout, errOut, args...)
	}()
	drove := make(chan struct{})
	go func() {
		defer close(drove)
		if waitDrawn(&stdout, ended) {
			drive(w, &stdout)
		}
	}()
	select {
	case code := <-done:
		w.Close()
		<-drove
		return picked{code, stdout.String(), stderr.String()}
	case <-time.After(30 * time.Second):
		h.t.Fatalf("wt %v did not end\nstdout: %q\nstderr: %q", args, stdout.String(), stderr.String())
		return picked{}
	}
}

// waitDrawn waits until the picker's prompt is on the output; false when
// wt ended first.
func waitDrawn(out *syncBuffer, ended <-chan struct{}) bool {
	for !strings.Contains(out.String(), "cd>") {
		select {
		case <-ended:
			return false
		case <-time.After(5 * time.Millisecond):
		}
	}
	return true
}

// waitFor waits until s is on the output.
func waitFor(t *testing.T, out *syncBuffer, s string) {
	deadline := time.Now().Add(20 * time.Second)
	for !strings.Contains(out.String(), s) {
		if time.Now().After(deadline) {
			t.Errorf("%q never drawn: %q", s, out.String())
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// send returns a drive that sends keys.
func send(keys ...string) func(io.Writer, *syncBuffer) {
	return func(w io.Writer, _ *syncBuffer) {
		for _, k := range keys {
			io.WriteString(w, k)
		}
	}
}

// escapes matches the control sequences a terminal does not show.
var escapes = regexp.MustCompile(`\x1b\[[0-9;?<>=$]*[A-Za-z~]|\x1b\][^\x07\x1b]*(\x07|\x1b\\)|\x1b[()][A-Za-z0-9]|\x1b[=>]`)

// afterPicker is what stdout shows after the picker left the alternate
// screen: what wt printed once it closed.
func afterPicker(t *testing.T, stdout string) string {
	t.Helper()
	i := strings.LastIndex(stdout, "\x1b[?1049l")
	if i < 0 {
		t.Fatalf("the picker never left the alternate screen: %q", stdout)
	}
	return escapes.ReplaceAllString(stdout[i:], "")
}

func (p picked) mustCode(t *testing.T, code int) {
	t.Helper()
	if p.code != code {
		t.Fatalf("exit code %d, want %d\nstdout: %q\nstderr:\n%s", p.code, code, p.stdout, p.stderr)
	}
}

// Requirement "Opening the picker" and the scenarios of navigate without a
// target: no picker without a terminal, with --json or without the
// function.
func TestCdPickerDoesNotOpen(t *testing.T) {
	for _, tc := range []struct {
		name          string
		tty, stdinTTY bool
		activate      bool
		args          []string
		code          int
		stderr        string
	}{
		{"not a terminal", true, false, true, []string{"cd"}, 2, "missing argument <target>"},
		{"output to a pipe", false, true, true, []string{"cd"}, 2, "missing argument <target>"},
		{"neither", false, false, true, []string{"cd"}, 2, "missing argument <target>"},
		{"without the function", true, true, false, []string{"cd"}, 1, "wt: shell integration is not active"},
		{"all repositories with a target", true, true, true, []string{"cd", "--all-repos", "feat"}, 2, "--all-repos cannot be used with a <target>"},
		{"all repositories without a terminal", false, false, true, []string{"cd", "--all-repos"}, 2, "missing argument <target>"},
		{"two targets", true, true, true, []string{"cd", "feat", "fix"}, 2, `unexpected argument "fix"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			cdRepo(h)
			directive := ""
			if tc.activate {
				directive = h.activate()
			}
			h.tty, h.stdinTTY = tc.tty, tc.stdinTTY
			r := h.run(tc.args...)
			r.mustCode(t, tc.code)
			if !strings.Contains(firstLine(r.stderr), tc.stderr) {
				t.Errorf("stderr = %q, want %q", r.stderr, tc.stderr)
			}
			if r.stdout != "" {
				t.Errorf("stdout = %q: the picker opened", r.stdout)
			}
			if directive != "" && readDirective(t, directive) != "" {
				t.Errorf("directive written")
			}
		})
	}
}

// Scenario "JSON without a target".
func TestCdPickerJSON(t *testing.T) {
	h := newHarness(t)
	cdRepo(h)
	h.activate()
	h.tty, h.stdinTTY = true, true
	r := h.run("cd", "--json")
	r.mustCode(t, 2)
	if r.stdout != "" {
		t.Errorf("stdout = %q", r.stdout)
	}
	doc := decodeOne(t, r.stderr)
	if doc["schema"] != "wt.error.v1" || doc["code"] != float64(2) {
		t.Errorf("error = %v", doc)
	}
}

// Scenarios "Picker in a terminal" and "Choose a worktree".
func TestCdPickerChoose(t *testing.T) {
	h := newHarness(t)
	_, feat := cdRepo(h)
	directive := h.activate()
	p := h.pick(func(w io.Writer, out *syncBuffer) {
		waitFor(t, out, "feat")
		io.WriteString(w, "feat"+keyEnter)
	}, "cd")
	p.mustCode(t, 0)
	mustDirective(t, directive, feat)
	if got := afterPicker(t, p.stdout); got != "" {
		t.Errorf("stdout after the picker = %q", got)
	}
	if p.stderr != "" {
		t.Errorf("stderr = %q", p.stderr)
	}
}

// Requirement "Rows": the rows of wt list, in its order, and only the
// current repository's.
func TestCdPickerRowsOfTheCurrentRepository(t *testing.T) {
	h := newHarness(t)
	repo := h.repo()
	for _, name := range []string{"zeta", "alpha"} {
		h.sb.AddWorktree(repo, h.sb.Path("repo.worktrees", name), name)
	}
	other := h.mkdir(h.sb.Path("root"))
	h.sb.InitRepo(filepath.Join(other, "elsewhere"))
	h.roots(0, other)
	h.cwd = repo
	directive := h.activate()
	for i, want := range []string{repo, h.sb.Path("repo.worktrees", "alpha"), h.sb.Path("repo.worktrees", "zeta")} {
		os.WriteFile(directive, nil, 0o644)
		h.pick(send(strings.Repeat(keyDown, i), keyEnter), "cd").mustCode(t, 0)
		mustDirective(t, directive, want)
	}
	os.WriteFile(directive, nil, 0o644)
	// Keys are handled in order: Enter with no row shown does nothing,
	// and Esc then closes the picker.
	p := h.pick(send("elsewhere"+keyEnter+keyEsc), "cd")
	p.mustCode(t, 130)
	if readDirective(t, directive) != "" {
		t.Errorf("a row of another repository was chosen")
	}
}

// Scenarios "Every repository from outside" and "Every repository from
// inside", and -C.
func TestCdPickerEveryRepository(t *testing.T) {
	h := newHarness(t)
	root, feat := crossWorkspace(h)
	directive := h.activate()
	for i, want := range []string{filepath.Join(root, "api"), feat, filepath.Join(root, "web")} {
		os.WriteFile(directive, nil, 0o644)
		h.pick(send(strings.Repeat(keyDown, i), keyEnter), "cd").mustCode(t, 0)
		mustDirective(t, directive, want)
	}

	h.cwd = filepath.Join(root, "api")
	os.WriteFile(directive, nil, 0o644)
	h.pick(send("web"+keyEnter), "cd", "--all-repos").mustCode(t, 0)
	mustDirective(t, directive, filepath.Join(root, "web"))

	// Two words: the repository and the name.
	os.WriteFile(directive, nil, 0o644)
	h.pick(send("api fea"+keyEnter), "cd", "--all-repos").mustCode(t, 0)
	mustDirective(t, directive, feat)

	h.cwd = h.sb.Path("outside")
	os.WriteFile(directive, nil, 0o644)
	h.pick(send(keyEnter), "-C", filepath.Join(root, "web"), "cd").mustCode(t, 0)
	mustDirective(t, directive, filepath.Join(root, "web"))
}

// The REPO column shows only with every repository.
func TestCdPickerHeader(t *testing.T) {
	h := newHarness(t)
	root, _ := crossWorkspace(h)
	h.activate()
	h.cwd = filepath.Join(root, "api")
	p := h.pick(func(w io.Writer, out *syncBuffer) {
		waitFor(t, out, "STATE")
		io.WriteString(w, keyEsc)
	}, "cd")
	if strings.Contains(p.stdout, "REPO") || strings.Contains(p.stdout, "PATH") || !strings.Contains(p.stdout, "UPSTREAM") {
		t.Errorf("header of the current repository: %q", p.stdout)
	}
	p = h.pick(func(w io.Writer, out *syncBuffer) {
		waitFor(t, out, "STATE")
		io.WriteString(w, keyEsc)
	}, "cd", "--all-repos")
	if !strings.Contains(p.stdout, "REPO") {
		t.Errorf("header of every repository: %q", p.stdout)
	}
}

// The errors of "Rows", before the picker opens.
func TestCdPickerRowsErrors(t *testing.T) {
	t.Run("outside a repository without roots", func(t *testing.T) {
		h := newHarness(t)
		h.activate()
		p := h.pick(send(keyEsc), "cd")
		p.mustCode(t, 3)
		if !strings.HasPrefix(p.stderr, "wt: not a git repository: ") || !strings.Contains(p.stderr, "repos_root") || p.stdout != "" {
			t.Errorf("stdout %q, stderr %q", p.stdout, p.stderr)
		}
	})
	t.Run("every repository without roots", func(t *testing.T) {
		h := newHarness(t)
		cdRepo(h)
		h.activate()
		p := h.pick(send(keyEsc), "cd", "--all-repos")
		p.mustCode(t, 1)
		if firstLine(p.stderr) != "wt: no repository roots configured" || p.stdout != "" {
			t.Errorf("stdout %q, stderr %q", p.stdout, p.stderr)
		}
	})
	t.Run("no repository under the roots", func(t *testing.T) {
		h := newHarness(t)
		h.roots(0, h.mkdir(h.sb.Path("empty")))
		h.activate()
		p := h.pick(send(keyEsc), "cd")
		p.mustCode(t, 3)
		if firstLine(p.stderr) != "wt: no repositories found under the roots" || p.stdout != "" {
			t.Errorf("stdout %q, stderr %q", p.stdout, p.stderr)
		}
	})
	t.Run("repository that git cannot read", func(t *testing.T) {
		h := newHarness(t)
		root, _ := crossWorkspace(h)
		broken := filepath.Join(root, "broken")
		h.sb.InitRepo(broken)
		h.sb.BreakHEAD(broken)
		directive := h.activate()
		p := h.pick(send("broken"+keyEnter+keyCtrlU+"web"+keyEnter), "cd")
		p.mustCode(t, 0)
		mustDirective(t, directive, filepath.Join(root, "web"))
		if !strings.Contains(p.stderr, "cannot read the worktrees of broken") {
			t.Errorf("stderr = %q", p.stderr)
		}
	})
}

// Scenario "Hooks around the jump" through the picker.
func TestCdPickerHooks(t *testing.T) {
	h := newHarness(t)
	repo, feat := cdRepo(h)
	h.hooks("", hookLine("pre-cd", "echo {name}> {repo_path}/pre.txt"))
	directive := h.activate()
	h.pick(send("feat"+keyEnter), "cd").mustCode(t, 0)
	mustDirective(t, directive, feat)
	if got := fileText(t, filepath.Join(repo, "pre.txt")); got != "feat" {
		t.Errorf("pre.txt = %q", got)
	}
}

// Scenario "Dry run" through the picker.
func TestCdPickerDryRun(t *testing.T) {
	h := newHarness(t)
	_, feat := cdRepo(h)
	directive := h.activate()
	p := h.pick(send("feat"+keyEnter), "cd", "--dry-run")
	p.mustCode(t, 0)
	got := afterPicker(t, p.stdout)
	path, ok := strings.CutPrefix(strings.TrimSuffix(got, "\n"), "would change directory to ")
	if !ok || !strings.HasSuffix(got, "\n") {
		t.Fatalf("stdout after the picker = %q, want would change directory to %s", got, feat)
	}
	mustSamePath(t, path, feat)
	if readDirective(t, directive) != "" {
		t.Errorf("directive written")
	}
}

// Scenario "Directory gone".
func TestCdPickerDirectoryGone(t *testing.T) {
	h := newHarness(t)
	_, feat := cdRepo(h)
	h.sb.MakePrunable(feat)
	directive := h.activate()
	p := h.pick(send("feat"+keyEnter), "cd")
	p.mustCode(t, 3)
	_, rest, ok := strings.Cut(p.stderr, "wt: directory does not exist: ")
	path, _, _ := strings.Cut(rest, "\n")
	if !ok || testutil.Comparable(t, path) != testutil.Comparable(t, feat) {
		t.Errorf("stderr %q, want directory does not exist: %s", p.stderr, feat)
	}
	if readDirective(t, directive) != "" {
		t.Errorf("directive written")
	}
}

// Scenario "Same name in two places": the row is the destination, never a
// name to resolve.
func TestCdPickerSameName(t *testing.T) {
	h := newHarness(t)
	repo := h.repo()
	a, b := h.sb.Path("a", "x"), h.sb.Path("b", "x")
	h.sb.AddWorktree(repo, a, "x1")
	h.sb.AddWorktree(repo, b, "x2")
	h.cwd = repo
	directive := h.activate()
	h.pick(send(keyDown+keyDown+keyEnter), "cd").mustCode(t, 0)
	mustDirective(t, directive, b)
}

// Requirement "Cancelling".
func TestCdPickerCancel(t *testing.T) {
	for _, tc := range []struct{ name, key string }{{"escape", keyEsc}, {"ctrl-c", keyCtrlC}} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			repo, _ := cdRepo(h)
			h.hooks("", hookLine("pre-cd", "echo ran> {repo_path}/pre.txt"))
			directive := h.activate()
			p := h.pick(send(tc.key), "cd")
			p.mustCode(t, 130)
			if got := afterPicker(t, p.stdout); got != "" {
				t.Errorf("stdout after the picker = %q", got)
			}
			if p.stderr != "" {
				t.Errorf("stderr = %q", p.stderr)
			}
			if readDirective(t, directive) != "" {
				t.Errorf("directive written")
			}
			if _, err := os.Stat(filepath.Join(repo, "pre.txt")); err == nil {
				t.Errorf("pre-cd ran")
			}
		})
	}
}

// Scenario "Enter with no row": the picker stays open.
func TestCdPickerEnterWithoutRows(t *testing.T) {
	h := newHarness(t)
	_, feat := cdRepo(h)
	directive := h.activate()
	p := h.pick(send("zzz"+keyEnter+keyCtrlU+"feat"+keyEnter), "cd")
	p.mustCode(t, 0)
	mustDirective(t, directive, feat)
}

// Scenario "State filled in".
func TestCdPickerStateFilledIn(t *testing.T) {
	h := newHarness(t)
	_, feat := cdRepo(h)
	h.sb.WriteFile(filepath.Join(feat, "a.txt"), "a")
	h.sb.WriteFile(filepath.Join(feat, "b.txt"), "b")
	h.activate()
	p := h.pick(func(w io.Writer, out *syncBuffer) {
		waitFor(t, out, "?2")
		io.WriteString(w, keyEsc)
	}, "cd")
	p.mustCode(t, 130)
}

// Scenario "Choosing before the state is read".
func TestCdPickerBeforeTheState(t *testing.T) {
	release, restore := cli.BlockGit("status")
	defer restore()
	defer release()
	h := newHarness(t)
	_, feat := cdRepo(h)
	directive := h.activate()
	p := h.pick(send("feat"+keyEnter), "cd")
	p.mustCode(t, 0)
	mustDirective(t, directive, feat)
	if p.stderr != "" {
		t.Errorf("stderr = %q: a read cut short is no warning", p.stderr)
	}
}

// Scenario "Warning after closing".
func TestCdPickerWarningAfterClosing(t *testing.T) {
	h := newHarness(t)
	repo, _ := markRepo(h)
	h.sb.WriteFile(recordPath(repo, "feat"), "not = [toml")
	h.combined = true
	directive := h.activate()
	p := h.pick(send(keyEnter), "cd")
	p.mustCode(t, 0)
	mustDirective(t, directive, repo)
	closed := strings.LastIndex(p.stdout, "\x1b[?1049l")
	warning := strings.Index(p.stdout, "warning")
	if warning < 0 || warning < closed || !strings.Contains(p.stdout[warning:], "feat") {
		t.Errorf("warning at %d, picker closed at %d: %q", warning, closed, p.stdout)
	}
}

// Scenario "Marked worktree": the marker is on the first drawing, before
// any state is read.
func TestCdPickerMarker(t *testing.T) {
	release, restore := cli.BlockGit("status")
	defer restore()
	defer release()
	h := newHarness(t)
	markRepo(h)
	h.run("mark", "feat", "review PR 12").mustCode(t, 0)
	directive := h.activate()
	p := h.pick(func(w io.Writer, out *syncBuffer) {
		waitFor(t, out, "review PR 12")
		io.WriteString(w, "review"+keyEnter)
	}, "cd")
	p.mustCode(t, 0)
	mustDirective(t, directive, h.sb.Path("repo.worktrees", "feat"))
}
