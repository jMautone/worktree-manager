package cli_test

import (
	"context"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jMautone/worktree-manager/internal/cli"
	"github.com/jMautone/worktree-manager/internal/git"
)

// Scenarios of the state columns of wt list (list-worktrees).

// sgr matches the color sequences wt writes.
var sgr = regexp.MustCompile("\x1b\\[[0-9;]*m")

var listFullColumns = []string{"NAME", "BRANCH", "MARK", "CHANGES", "BASE", "UPSTREAM", "DIFF", "HEAD", "AGE", "STATE", "PATH", "SUBJECT"}

// listState runs wt list in h.cwd and returns the row of the worktree name.
func (h *harness) listState(name string, args ...string) (row, result) {
	h.t.Helper()
	r := h.run(append([]string{"list"}, args...)...)
	r.mustCode(h.t, 0)
	columns := listColumns
	for _, a := range args {
		if a == "--full" {
			columns = listFullColumns
		}
	}
	return findRow(h.t, parseColumns(h.t, r.stdout, columns), name), r
}

// stateRepo is removeRepo with the base, origin/main, having a file to
// change: base.txt.
func stateRepo(h *harness) (repo, feat string) {
	h.t.Helper()
	repo, _ = cloneRepo(h)
	h.commitFile(repo, "base.txt", "base\n")
	h.sb.Push(repo, "origin", "main")
	feat = h.sb.Path("repo.worktrees", "feat")
	h.sb.AddWorktree(repo, feat, "feat")
	return repo, feat
}

func TestListChanges(t *testing.T) {
	h := newHarness(t)
	_, feat := stateRepo(h)
	h.commitFile(feat, ".gitignore", "*.env\n")
	h.commitFile(feat, "a.txt", "a\n")
	h.commitFile(feat, "b.txt", "b\n")

	t.Run("clean worktree", func(t *testing.T) {
		h.sb.WriteFile(filepath.Join(feat, "secret.env"), "")
		if r, _ := h.listState("feat"); r.cols["CHANGES"] != "" {
			t.Errorf("CHANGES = %q, want blank", r.cols["CHANGES"])
		}
	})
	t.Run("mixed changes", func(t *testing.T) {
		h.sb.WriteFile(filepath.Join(feat, "base.txt"), "staged\n")
		h.sb.Git(feat, "add", "base.txt")
		h.sb.WriteFile(filepath.Join(feat, "a.txt"), "modified\n")
		h.sb.WriteFile(filepath.Join(feat, "b.txt"), "modified\n")
		for _, f := range []string{"u1", "u2", "u3"} {
			h.sb.WriteFile(filepath.Join(feat, f), "")
		}
		if r, _ := h.listState("feat"); r.cols["CHANGES"] != "+1 ~2 ?3" {
			t.Errorf("CHANGES = %q, want +1 ~2 ?3", r.cols["CHANGES"])
		}
	})
}

func TestListRebaseStopped(t *testing.T) {
	h := newHarness(t)
	repo, feat := stateRepo(h)
	h.commitFile(feat, "base.txt", "feat\n")
	h.commitFile(repo, "base.txt", "main\n")
	h.sb.LockWorktree(repo, feat, "")
	if _, err := (gitIn{h}).run(feat, "rebase", "-q", "main"); err == nil {
		t.Fatal("the rebase did not stop")
	}
	r, _ := h.listState("feat")
	if !strings.Contains(r.cols["CHANGES"], "!1") {
		t.Errorf("CHANGES = %q, want !1", r.cols["CHANGES"])
	}
	if r.cols["STATE"] != "locked,rebasing" {
		t.Errorf("STATE = %q, want locked,rebasing", r.cols["STATE"])
	}
}

func TestListBase(t *testing.T) {
	t.Run("ahead and behind", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := stateRepo(h)
		for _, f := range []string{"one", "two", "three"} {
			h.commitFile(feat, f+".txt", f+"\n")
		}
		h.commitFile(repo, "main.txt", "main\n")
		h.sb.Push(repo, "origin", "main")
		if r, _ := h.listState("feat"); r.cols["BASE"] != "↑3 ↓1" {
			t.Errorf("BASE = %q, want ↑3 ↓1", r.cols["BASE"])
		}

		// With color, the arrows still align: parseColumns checks every
		// row against the header's offsets, counted in runes.
		h.tty = true
		r := h.run("list")
		h.tty = false
		plain := sgr.ReplaceAllString(r.stdout, "")
		if plain == r.stdout {
			t.Fatal("no color on a terminal")
		}
		if row := findRow(t, parseColumns(t, plain, listColumns), "feat"); row.cols["BASE"] != "↑3 ↓1" {
			t.Errorf("BASE with color = %q", row.cols["BASE"])
		}
	})
	t.Run("branch just created", func(t *testing.T) {
		h := newHarness(t)
		stateRepo(h)
		r, _ := h.listState("feat")
		if r.cols["BASE"] != "=" || r.cols["STATE"] != "" {
			t.Errorf("BASE = %q, STATE = %q; want = and blank", r.cols["BASE"], r.cols["STATE"])
		}
	})
	t.Run("base not found", func(t *testing.T) {
		h := newHarness(t)
		stateRepo(h)
		h.userConfig("default_base = \"nope\"\n")
		r := h.run("list")
		r.mustCode(t, 0)
		for _, row := range parseTable(t, r.stdout) {
			if row.cols["BASE"] != "" {
				t.Errorf("BASE of %s = %q, want blank", row.cols["NAME"], row.cols["BASE"])
			}
		}
		if strings.Count(r.stderr, "warning") != 1 || !strings.Contains(r.stderr, "nope") {
			t.Errorf("stderr %q, want one warning naming nope", r.stderr)
		}
	})
}

func TestListUpstream(t *testing.T) {
	h := newHarness(t)
	_, feat := stateRepo(h)

	if r, _ := h.listState("feat"); r.cols["UPSTREAM"] != "" {
		t.Errorf("no upstream: UPSTREAM = %q, want blank", r.cols["UPSTREAM"])
	}
	h.commitFile(feat, "one.txt", "one\n")
	h.sb.Push(feat, "origin", "feat")
	h.sb.SetUpstream(feat, "feat", "origin/feat")
	h.commitFile(feat, "two.txt", "two\n")
	if r, _ := h.listState("feat"); r.cols["UPSTREAM"] != "⇡1" {
		t.Errorf("ahead of the upstream: UPSTREAM = %q, want ⇡1", r.cols["UPSTREAM"])
	}
	h.sb.Push(feat, "origin", "--delete", "feat")
	h.sb.Git(feat, "fetch", "-q", "--prune")
	if r, _ := h.listState("feat"); r.cols["UPSTREAM"] != "gone" {
		t.Errorf("upstream deleted: UPSTREAM = %q, want gone", r.cols["UPSTREAM"])
	}
}

func TestListAge(t *testing.T) {
	h := newHarness(t)
	_, feat := stateRepo(h)
	h.now = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	commitAt := func(ago time.Duration) {
		h.sb.Setenv("GIT_COMMITTER_DATE", h.now.Add(-ago).Format(time.RFC3339))
		h.sb.Git(feat, "commit", "-q", "--allow-empty", "-m", "at "+ago.String())
	}
	commitAt(3*time.Hour + 50*time.Minute)
	if r, _ := h.listState("feat"); r.cols["AGE"] != "3h" {
		t.Errorf("AGE = %q, want 3h", r.cols["AGE"])
	}
	commitAt(20 * 24 * time.Hour)
	if r, _ := h.listState("feat"); r.cols["AGE"] != "2w" {
		t.Errorf("AGE = %q, want 2w", r.cols["AGE"])
	}
}

func TestListMerged(t *testing.T) {
	t.Run("merged branch", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := stateRepo(h)
		h.commitFile(feat, "feat.txt", "feat\n")
		h.sb.Git(repo, "merge", "-q", "--ff-only", "feat")
		h.commitFile(repo, "later.txt", "later\n")
		h.sb.Push(repo, "origin", "main")
		if r, _ := h.listState("feat"); r.cols["STATE"] != "merged" {
			t.Errorf("STATE = %q, want merged", r.cols["STATE"])
		}
	})
	t.Run("squash-merged branch", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := stateRepo(h)
		h.commitFile(feat, "feat.txt", "feat\n")
		h.sb.SquashMerge(repo, "feat")
		h.sb.Push(repo, "origin", "main")
		if r, _ := h.listState("feat"); r.cols["STATE"] != "integrated" {
			t.Errorf("STATE = %q, want integrated", r.cols["STATE"])
		}
	})
	t.Run("old git", func(t *testing.T) {
		defer cli.FakeGitVersion("2.37.1")()
		h := newHarness(t)
		repo, feat := stateRepo(h)
		h.commitFile(feat, "feat.txt", "feat\n")
		h.sb.SquashMerge(repo, "feat")
		h.sb.Push(repo, "origin", "main")
		r, res := h.listState("feat")
		if r.cols["STATE"] != "" {
			t.Errorf("STATE = %q, want blank", r.cols["STATE"])
		}
		if strings.Count(res.stderr, "git 2.37.1 is older than 2.38") != 1 {
			t.Errorf("stderr %q, want the warning once", res.stderr)
		}
	})
}

func TestListUnreadableState(t *testing.T) {
	h := newHarness(t)
	repo, feat := stateRepo(h)
	gone := h.sb.Path("repo.worktrees", "old")
	h.sb.AddWorktree(repo, gone, "old")
	h.sb.MakePrunable(gone)

	t.Run("directory gone", func(t *testing.T) {
		r, res := h.listState("old")
		if r.cols["STATE"] != "prunable" || r.cols["CHANGES"] != "" {
			t.Errorf("STATE = %q, CHANGES = %q", r.cols["STATE"], r.cols["CHANGES"])
		}
		if r.cols["BASE"] != "=" {
			t.Errorf("BASE of a prunable worktree = %q, want =", r.cols["BASE"])
		}
		if res.stderr != "" {
			t.Errorf("stderr %q, want none", res.stderr)
		}
	})
	t.Run("git cannot read it", func(t *testing.T) {
		// The worktree's .git file points nowhere: git status fails there,
		// on every OS, while git worktree list still reports it.
		h.sb.WriteFile(filepath.Join(feat, ".git"), "gitdir: "+h.sb.Path("nowhere")+"\n")
		r, res := h.listState("feat")
		if r.cols["CHANGES"] != "" || r.cols["BASE"] != "" {
			t.Errorf("CHANGES = %q, BASE = %q; want both blank", r.cols["CHANGES"], r.cols["BASE"])
		}
		if !strings.Contains(res.stderr, "wt: warning: cannot read the state of worktree feat: ") {
			t.Errorf("stderr %q, want a warning naming feat", res.stderr)
		}
		if again := h.run("list"); again.stdout != res.stdout || again.stderr != res.stderr {
			t.Errorf("a second run differs:\n%s%s\nvs\n%s%s", again.stdout, again.stderr, res.stdout, res.stderr)
		}
	})
}

func TestListFull(t *testing.T) {
	h := newHarness(t)
	_, feat := stateRepo(h)
	h.sb.WriteFile(filepath.Join(feat, "login.txt"), strings.Repeat("line\n", 12))
	h.sb.WriteFile(filepath.Join(feat, "base.txt"), "")
	h.sb.Git(feat, "add", ".")
	h.sb.Git(feat, "commit", "-q", "-m", "add login")

	r, _ := h.listState("feat", "--full")
	if r.cols["DIFF"] != "+12 -1" || r.cols["SUBJECT"] != "add login" {
		t.Errorf("DIFF = %q, SUBJECT = %q; want +12 -1 and add login", r.cols["DIFF"], r.cols["SUBJECT"])
	}
	plain := h.run("list")
	header := strings.SplitN(plain.stdout, "\n", 2)[0]
	if strings.Contains(header, "DIFF") || strings.Contains(header, "SUBJECT") {
		t.Errorf("header without --full: %q", header)
	}
}

func TestListFullAllRepos(t *testing.T) {
	h := newHarness(t)
	crossWorkspace(h)
	r := h.run("list", "--all-repos", "--full")
	r.mustCode(t, 0)
	rows := parseColumns(t, r.stdout, append([]string{"REPO"}, listFullColumns...))
	if len(rows) != 3 || rows[0].cols["SUBJECT"] != "initial commit" {
		t.Errorf("rows %+v", rows)
	}
}

func TestListBaseOfEachRepository(t *testing.T) {
	h := newHarness(t)
	root, feat := crossWorkspace(h)
	api := filepath.Join(root, "api")
	h.sb.Git(api, "branch", "develop")
	h.commitFile(feat, "feat.txt", "feat\n")
	h.sb.WriteFile(filepath.Join(api, ".wt.toml"), "default_base = \"develop\"\n")
	h.sb.Git(api, "add", ".wt.toml")
	h.sb.Git(api, "commit", "-q", "-m", "wt config")
	rows, r := h.listAll()
	if r.stderr != "" {
		t.Errorf("stderr %q", r.stderr)
	}
	if got := column(rows, "BASE"); !reflect.DeepEqual(got, []string{"↑1", "↑1", "="}) {
		t.Errorf("BASE = %q: api compares with develop, web with main", got)
	}
}

func TestListStateJSON(t *testing.T) {
	h := newHarness(t)
	_, feat := stateRepo(h)
	for _, f := range []string{"one", "two", "three"} {
		h.commitFile(feat, f+".txt", f+"\n")
	}
	h.sb.WriteFile(filepath.Join(feat, "new.txt"), "")

	element := func(args ...string) map[string]any {
		t.Helper()
		r := h.run(append([]string{"list", "--json"}, args...)...)
		r.mustCode(t, 0)
		for _, w := range decodeOne(t, r.stdout)["worktrees"].([]any) {
			if m := w.(map[string]any); m["name"] == "feat" {
				return m
			}
		}
		t.Fatal("no element feat")
		return nil
	}
	m := element()
	want := map[string]any{
		"changes":     map[string]any{"staged": 0.0, "modified": 0.0, "untracked": 1.0, "conflicted": 0.0},
		"base":        map[string]any{"name": "origin/main", "ahead": 3.0, "behind": 0.0},
		"upstream":    nil,
		"diff":        nil,
		"operation":   nil,
		"integration": nil,
	}
	for k, v := range want {
		if !reflect.DeepEqual(m[k], v) {
			t.Errorf("%s = %v, want %v", k, m[k], v)
		}
	}
	if lc := m["last_commit"].(map[string]any); lc["subject"] != "add three.txt" || !strings.HasSuffix(lc["time"].(string), "Z") {
		t.Errorf("last_commit = %v", lc)
	}
	if d := element("--full")["diff"]; !reflect.DeepEqual(d, map[string]any{"added": 3.0, "deleted": 0.0}) {
		t.Errorf("diff with --full = %v", d)
	}

	h.sb.Push(feat, "origin", "feat")
	h.sb.SetUpstream(feat, "feat", "origin/feat")
	h.sb.Push(feat, "origin", "--delete", "feat")
	h.sb.Git(feat, "fetch", "-q", "--prune")
	if u := element()["upstream"]; !reflect.DeepEqual(u, map[string]any{"name": "origin/feat", "gone": true, "ahead": nil, "behind": nil}) {
		t.Errorf("gone upstream = %v", u)
	}
}

func TestListNoNetwork(t *testing.T) {
	h := newHarness(t)
	repo, _ := stateRepo(h)
	h.sb.BreakRemote(repo, "origin")
	r := h.run("list")
	r.mustCode(t, 0)
	if r.stderr != "" {
		t.Errorf("stderr %q, want none: wt list does not contact the remote", r.stderr)
	}
}

// gitIn runs git in a directory and returns its error, for steps that are
// expected to fail.
type gitIn struct{ h *harness }

func (g gitIn) run(dir string, args ...string) (string, error) {
	out, err := git.Exec{Env: g.h.sb.Environ()}.Run(context.Background(), dir, args...)
	return string(out), err
}
