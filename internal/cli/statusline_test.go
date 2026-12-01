package cli_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jMautone/worktree-manager/internal/cli"
)

// Scenarios of the statusline capability.

// statusline runs wt statusline in h.cwd and returns its result, checking
// that it wrote no warning.
func (h *harness) statusline(args ...string) result {
	h.t.Helper()
	r := h.run(append([]string{"statusline"}, args...)...)
	r.mustCode(h.t, 0)
	if r.stderr != "" {
		h.t.Errorf("stderr %q, want none", r.stderr)
	}
	return r
}

// line is the line wt statusline printed, without its line break.
func line(t *testing.T, r result) string {
	t.Helper()
	l, ok := strings.CutSuffix(r.stdout, "\n")
	if !ok || strings.Contains(l, "\n") {
		t.Fatalf("stdout %q, want one line", r.stdout)
	}
	return l
}

// slowStatus makes git status in dir take seconds, for real, on every OS:
// git asks the fsmonitor hook, which sleeps, before it reports.
func slowStatus(h *harness, dir string) {
	h.t.Helper()
	hook := h.sb.Path("slow-fsmonitor.sh")
	runs := h.sb.Path("fsmonitor-runs")
	if err := os.MkdirAll(runs, 0o755); err != nil {
		h.t.Fatal(err)
	}
	// Each run leaves <pid>.start and, when it ends, <pid>.done. Ending the
	// read stops git, not the hook git started, which keeps running with
	// the worktree as its working directory; on Windows that keeps the
	// sandbox from being removed until the hook ends.
	r := filepath.ToSlash(runs)
	h.sb.WriteFile(hook, "#!/bin/sh\ntouch \""+r+"/$$.start\"\nsleep 5\ntouch \""+r+"/$$.done\"\n")
	if err := os.Chmod(hook, 0o755); err != nil {
		h.t.Fatal(err)
	}
	h.sb.Git(dir, "config", "core.fsmonitor", filepath.ToSlash(hook))
	h.t.Cleanup(func() { waitHooks(h.t, runs) })
}

// waitHooks waits until every run of the slow hook in runs has ended.
func waitHooks(t *testing.T, runs string) {
	t.Helper()
	starts, err := filepath.Glob(filepath.Join(runs, "*.start"))
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(20 * time.Second)
	for _, start := range starts {
		done := strings.TrimSuffix(start, ".start") + ".done"
		for {
			if _, err := os.Stat(done); err == nil {
				break
			}
			if time.Now().After(deadline) {
				t.Errorf("the slow hook %s did not end", filepath.Base(start))
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
}

func TestStatuslineWorktreeDescribed(t *testing.T) {
	h := newHarness(t)
	_, feat := stateRepo(h)
	h.cwd = feat

	t.Run("inside a linked worktree", func(t *testing.T) {
		if got := h.statusline().stdout; got != "feat\n" {
			t.Errorf("stdout %q, want feat", got)
		}
	})
	t.Run("outside a repository", func(t *testing.T) {
		h.cwd = h.sb.Path("outside")
		defer func() { h.cwd = feat }()
		if got := h.statusline().stdout; got != "\n" {
			t.Errorf("stdout %q, want a line break", got)
		}
	})
	t.Run("another directory", func(t *testing.T) {
		h.cwd = h.sb.Path("outside")
		defer func() { h.cwd = feat }()
		if got := h.statusline("-C", feat).stdout; got != "feat\n" {
			t.Errorf("stdout %q, want feat", got)
		}
	})
	t.Run("positional argument", func(t *testing.T) {
		h.run("statusline", "feat").mustCode(t, 2)
	})
}

func TestStatuslineDefaultLine(t *testing.T) {
	t.Run("busy worktree", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := stateRepo(h)
		h.cwd = feat
		h.commitFile(feat, "a.txt", "a\n")
		h.commitFile(feat, "b.txt", "b\n")
		h.sb.Push(feat, "origin", "feat")
		h.sb.SetUpstream(feat, "feat", "origin/feat")
		h.commitFile(feat, "c.txt", "c\n")
		h.commitFile(repo, "main.txt", "main\n")
		h.sb.Push(repo, "origin", "main")
		h.run("mark", "feat", "🤖 refactor").mustCode(t, 0)
		h.sb.WriteFile(filepath.Join(feat, "c.txt"), "staged\n")
		h.sb.Git(feat, "add", "c.txt")
		h.sb.WriteFile(filepath.Join(feat, "a.txt"), "modified\n")
		h.sb.WriteFile(filepath.Join(feat, "b.txt"), "modified\n")

		if got := line(t, h.statusline()); got != "feat 🤖 refactor +1 ~2 ↑3 ↓1 ⇡1" {
			t.Errorf("line %q, want feat 🤖 refactor +1 ~2 ↑3 ↓1 ⇡1", got)
		}
	})
	t.Run("detached HEAD", func(t *testing.T) {
		h := newHarness(t)
		_, feat := stateRepo(h)
		h.cwd = feat
		h.sb.Git(feat, "checkout", "-q", "--detach")
		if got := line(t, h.statusline()); !strings.HasPrefix(got, "(detached)") {
			t.Errorf("line %q, want it to start with (detached)", got)
		}
	})
	t.Run("upstream gone and merge stopped", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := stateRepo(h)
		h.cwd = feat
		h.commitFile(feat, "base.txt", "feat\n")
		h.sb.Push(feat, "origin", "feat")
		h.sb.SetUpstream(feat, "feat", "origin/feat")
		h.sb.Push(feat, "origin", "--delete", "feat")
		h.sb.Git(feat, "fetch", "-q", "--prune")
		h.commitFile(repo, "base.txt", "main\n")
		if _, err := (gitIn{h}).run(feat, "merge", "-q", "main"); err == nil {
			t.Fatal("the merge did not stop")
		}
		got := line(t, h.statusline())
		i, j, k := strings.Index(got, "!1"), strings.Index(got, "gone"), strings.Index(got, "merging")
		if i < 0 || j < i || k < j {
			t.Errorf("line %q, want !1, gone and merging in that order", got)
		}
	})
}

func TestStatuslineTemplate(t *testing.T) {
	h := newHarness(t)
	repo, _ := stateRepo(h)
	jm := h.sb.Path("repo.worktrees", "jm")
	h.sb.AddWorktree(repo, jm, "jm/feat")
	feat := h.sb.Path("repo.worktrees", "feat")
	h.cwd = feat

	t.Run("name and branch", func(t *testing.T) {
		h.cwd = jm
		defer func() { h.cwd = feat }()
		if got := line(t, h.statusline("--format", "{repo}:{name} {branch}")); got != "repo:jm jm/feat" {
			t.Errorf("line %q, want repo:jm jm/feat", got)
		}
	})
	t.Run("empty variable leaves no gap", func(t *testing.T) {
		if got := line(t, h.statusline("--format", "{name} {marker} {changes} {base_counts}")); got != "feat =" {
			t.Errorf("line %q, want feat =", got)
		}
	})
	t.Run("variable of the record", func(t *testing.T) {
		h.run("var", "feat", "ticket=ABC-123").mustCode(t, 0)
		if got := line(t, h.statusline("--format", "[{var.ticket}]")); got != "[ABC-123]" {
			t.Errorf("line %q, want [ABC-123]", got)
		}
		if got := line(t, h.statusline("--format", "[{var.owner}]")); got != "[]" {
			t.Errorf("line %q, want []", got)
		}
	})
	t.Run("every variable", func(t *testing.T) {
		head := h.sb.Git(feat, "rev-parse", "HEAD")
		got := line(t, h.statusline("--format", "{head}|{path}|{base}|{upstream}|{upstream_counts}|{state}|{subject}"))
		want := head[:7] + "|" + feat + "|origin/main|||" + "|add base.txt"
		if runtime.GOOS != "linux" {
			// The path is the one git reports, symbolic links resolved.
			_, rest, _ := strings.Cut(got, "|")
			_, rest, _ = strings.Cut(rest, "|")
			got, want = head[:7]+"|"+rest, head[:7]+"|origin/main|||"+"|add base.txt"
		}
		if got != want {
			t.Errorf("line %q, want %q", got, want)
		}
	})
	t.Run("unknown variable", func(t *testing.T) {
		r := h.run("statusline", "--format", "{nope}")
		r.mustCode(t, 2)
		if first := firstLine(r.stderr); !strings.Contains(first, "--format") || !strings.Contains(first, "nope") {
			t.Errorf("stderr %q, want --format and nope", first)
		}
		if r.stdout != "" {
			t.Errorf("stdout %q, want none", r.stdout)
		}
	})
	t.Run("invalid variable name", func(t *testing.T) {
		h.run("statusline", "--format", "{var.Ticket}").mustCode(t, 2)
	})
	t.Run("invalid template outside a repository", func(t *testing.T) {
		h.cwd = h.sb.Path("outside")
		defer func() { h.cwd = feat }()
		h.run("statusline", "--format", "{name").mustCode(t, 2)
	})
}

func TestStatuslineTimeBudget(t *testing.T) {
	t.Run("changes too slow", func(t *testing.T) {
		h := newHarness(t)
		_, feat := stateRepo(h)
		h.cwd = feat
		for _, f := range []string{"one", "two", "three"} {
			h.commitFile(feat, f+".txt", f+"\n")
		}
		release, restore := cli.BlockGit("status")
		defer restore()
		defer release()
		start := time.Now()
		// The budget leaves room for the reads of the base on a loaded
		// Windows runner; git status stays blocked whatever it is.
		got := line(t, h.statusline("--timeout", "2s"))
		if d := time.Since(start); d > 4*time.Second {
			t.Errorf("took %v, want under 4s", d)
		}
		if got != "feat ↑3 …" {
			t.Errorf("line %q, want feat ↑3 …", got)
		}
	})
	t.Run("everything read in time", func(t *testing.T) {
		h := newHarness(t)
		_, feat := stateRepo(h)
		h.cwd = feat
		if got := line(t, h.statusline("--timeout", "10s")); strings.HasSuffix(got, "…") {
			t.Errorf("line %q ends with …", got)
		}
	})
	t.Run("slow git status for real", func(t *testing.T) {
		h := newHarness(t)
		_, feat := stateRepo(h)
		h.cwd = feat
		slowStatus(h, feat)
		start := time.Now()
		got := line(t, h.statusline("--timeout", "300ms"))
		if d := time.Since(start); d > 2*time.Second {
			t.Errorf("took %v, want under 2s", d)
		}
		if !strings.HasSuffix(got, " …") {
			t.Errorf("line %q, want it to end with …", got)
		}
		gitDir := strings.TrimSpace(h.sb.Git(feat, "rev-parse", "--absolute-git-dir"))
		if _, err := os.Stat(filepath.Join(gitDir, "index.lock")); err == nil {
			t.Errorf("index.lock left behind in %s", gitDir)
		}
		noGitChildren(t)
	})
	t.Run("budget run out at once", func(t *testing.T) {
		h := newHarness(t)
		_, feat := stateRepo(h)
		h.cwd = feat
		got := line(t, h.statusline("--timeout", "1ms"))
		if !strings.HasSuffix(got, "…") {
			t.Errorf("line %q, want it to end with …", got)
		}
		gitDir := strings.TrimSpace(h.sb.Git(feat, "rev-parse", "--absolute-git-dir"))
		if _, err := os.Stat(filepath.Join(gitDir, "index.lock")); err == nil {
			t.Errorf("index.lock left behind in %s", gitDir)
		}
		noGitChildren(t)
	})
	t.Run("invalid timeout", func(t *testing.T) {
		h := newHarness(t)
		for _, v := range []string{"2", "0ms", "1.5s"} {
			r := h.run("statusline", "--timeout", v)
			r.mustCode(t, 2)
			if !strings.Contains(firstLine(r.stderr), "--timeout") {
				t.Errorf("--timeout %s: stderr %q, want --timeout", v, r.stderr)
			}
		}
	})
}

// noGitChildren fails when a git process started by this test process is
// still running.
func noGitChildren(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		return // statusline_windows_test.go checks it there
	}
	out, err := exec.Command("pgrep", "-P", strconv.Itoa(os.Getpid()), "-x", "git").Output()
	if err == nil && strings.TrimSpace(string(out)) != "" {
		t.Errorf("git processes still running: %s", out)
	}
}

func TestStatuslineNoRemoteContacted(t *testing.T) {
	h := newHarness(t)
	repo, feat := stateRepo(h)
	h.cwd = feat
	h.sb.PushFromAnotherClone(h.sb.Path("origin.git"), "main")
	h.sb.BreakRemote(repo, "origin")
	if got := line(t, h.statusline()); got != "feat" {
		t.Errorf("line %q, want feat: the commit pushed after the last fetch does not count", got)
	}
}

func TestStatuslineQuiet(t *testing.T) {
	t.Run("unreadable record", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := stateRepo(h)
		h.cwd = feat
		h.sb.WriteFile(filepath.Join(repo, ".git", "wt", "sessions", "feat", "session.toml"), "not = [toml")
		if got := line(t, h.statusline()); got != "feat" {
			t.Errorf("line %q, want feat", got)
		}
	})
	t.Run("base not found", func(t *testing.T) {
		h := newHarness(t)
		_, feat := stateRepo(h)
		h.cwd = feat
		h.userConfig("default_base = \"nope\"\n")
		h.sb.WriteFile(filepath.Join(feat, "base.txt"), "modified\n")
		if got := line(t, h.statusline()); got != "feat ~1" {
			t.Errorf("line %q, want feat ~1", got)
		}
	})
	t.Run("old git", func(t *testing.T) {
		defer cli.FakeGitVersion("2.37.1")()
		h := newHarness(t)
		repo, feat := stateRepo(h)
		h.cwd = feat
		h.commitFile(feat, "feat.txt", "feat\n")
		h.sb.SquashMerge(repo, "feat")
		h.sb.Push(repo, "origin", "main")
		if got := line(t, h.statusline()); got != "feat ↑1 ↓1" {
			t.Errorf("line %q, want feat ↑1 ↓1", got)
		}
	})
	t.Run("integrated", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := stateRepo(h)
		h.cwd = feat
		h.commitFile(feat, "feat.txt", "feat\n")
		h.sb.SquashMerge(repo, "feat")
		h.sb.Push(repo, "origin", "main")
		if got := line(t, h.statusline()); got != "feat ↑1 ↓1 integrated" {
			t.Errorf("line %q, want feat ↑1 ↓1 integrated", got)
		}
	})
	t.Run("no color in a terminal", func(t *testing.T) {
		h := newHarness(t)
		_, feat := stateRepo(h)
		h.cwd = feat
		h.tty = true
		h.commitFile(feat, "one.txt", "one\n")
		h.sb.WriteFile(filepath.Join(feat, "new.txt"), "")
		if got := h.statusline().stdout; strings.Contains(got, "\x1b") {
			t.Errorf("stdout %q has an escape sequence", got)
		}
	})
	t.Run("invalid configuration", func(t *testing.T) {
		h := newHarness(t)
		_, feat := stateRepo(h)
		file := h.userConfig("not = [toml")
		for _, dir := range []string{feat, h.sb.Path("outside")} {
			h.cwd = dir
			r := h.run("statusline")
			r.mustCode(t, 1)
			if !strings.Contains(r.stderr, filepath.Base(file)) {
				t.Errorf("in %s: stderr %q, want the user file", dir, r.stderr)
			}
		}
	})
}

func TestStatuslineJSON(t *testing.T) {
	t.Run("statusline as JSON", func(t *testing.T) {
		h := newHarness(t)
		_, feat := stateRepo(h)
		h.cwd = feat
		h.sb.WriteFile(filepath.Join(feat, "new.txt"), "")
		doc := decodeOne(t, h.statusline("--json").stdout)
		if doc["schema"] != "wt.statusline.v1" || doc["line"] != "feat ?1" || doc["complete"] != true {
			t.Errorf("doc %v", doc)
		}
		w, _ := doc["worktree"].(map[string]any)
		changes, _ := w["changes"].(map[string]any)
		if w["name"] != "feat" || changes["untracked"] != 1.0 || changes["staged"] != 0.0 {
			t.Errorf("worktree %v", w)
		}
	})
	t.Run("outside a repository as JSON", func(t *testing.T) {
		h := newHarness(t)
		doc := decodeOne(t, h.statusline("--json").stdout)
		if doc["line"] != "" || doc["complete"] != true || doc["worktree"] != nil {
			t.Errorf("doc %v", doc)
		}
		if _, ok := doc["worktree"]; !ok {
			t.Error("no worktree field")
		}
	})
	t.Run("budget run out as JSON", func(t *testing.T) {
		h := newHarness(t)
		_, feat := stateRepo(h)
		h.cwd = feat
		release, restore := cli.BlockGit("status")
		defer restore()
		defer release()
		doc := decodeOne(t, h.statusline("--json", "--timeout", "200ms").stdout)
		w, _ := doc["worktree"].(map[string]any)
		if doc["complete"] != false || w == nil || w["changes"] != nil {
			t.Errorf("doc %v", doc)
		}
	})
}

func TestStatuslineDryRun(t *testing.T) {
	h := newHarness(t)
	_, feat := stateRepo(h)
	h.cwd = feat
	if got := h.statusline("--dry-run").stdout; got != "feat\n" {
		t.Errorf("stdout %q, want feat", got)
	}
}

func TestStatuslineHelp(t *testing.T) {
	h := newHarness(t)
	r := h.run("statusline", "--help")
	r.mustCode(t, 0)
	for _, want := range []string{"{base_counts}", "--timeout", "…", "git-wt statusline"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("help lacks %q:\n%s", want, r.stdout)
		}
	}
}
