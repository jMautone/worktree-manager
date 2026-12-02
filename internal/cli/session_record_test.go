package cli_test

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// quietClaude overrides the claude preset with a program every OS has, so
// that --agent=claude runs and exits 0.
func (h *harness) quietClaude(extra ...string) {
	h.t.Helper()
	h.agentConfig("claude", []string{"git", "--version"}, extra...)
}

// --- create-worktree: State of a new worktree; branch-state: Record format ---

func TestCreateWritesTheRecord(t *testing.T) {
	t.Run("record of a new worktree", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := cloneRepo(h)
		h.quietClaude("fetch_before_create = false")
		h.now = time.Date(2026, 12, 2, 15, 4, 5, 0, time.UTC)
		h.run("create", "feat", "--agent=claude").mustCode(t, 0)
		doc := readRecord(t, recordPath(repo, "feat"))
		want := time.Date(2026, 12, 2, 15, 4, 5, 0, time.UTC)
		if doc["agent"] != "claude" || doc["schema"] != "wt.session.v1" {
			t.Errorf("record %v", doc)
		}
		for _, k := range []string{"created", "last_used"} {
			if tm, ok := doc[k].(time.Time); !ok || !tm.Equal(want) {
				t.Errorf("%s = %v", k, doc[k])
			}
		}
		if _, ok := doc["marker"]; ok {
			t.Error("new worktree has a marker")
		}
	})
	t.Run("raw command records no agent", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := cloneRepo(h)
		h.userConfig("fetch_before_create = false\n")
		h.run("create", "feat", "-x", "git --version").mustCode(t, 0)
		doc := readRecord(t, recordPath(repo, "feat"))
		if _, ok := doc["agent"]; ok {
			t.Errorf("record %v", doc)
		}
		if _, ok := doc["created"].(time.Time); !ok {
			t.Errorf("record without created: %v", doc)
		}
	})
	t.Run("no-cd still records", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := cloneRepo(h)
		h.userConfig("fetch_before_create = false\ncreate_cd = false\n")
		h.run("create", "feat").mustCode(t, 0)
		if !fileExists(recordPath(repo, "feat")) {
			t.Error("no record")
		}
	})
	t.Run("preview writes no record", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := cloneRepo(h)
		h.quietClaude("fetch_before_create = false")
		h.run("create", "feat", "--agent=claude", "--dry-run").mustCode(t, 0)
		if fileExists(filepath.Join(repo, ".git", "wt", "sessions")) {
			t.Error("a dry run wrote under sessions")
		}
	})
	t.Run("post-create sees the record", func(t *testing.T) {
		h := newHarness(t)
		cloneRepo(h)
		cmd := "cat {repo_path}/.git/wt/sessions/{name}/session.toml > seen.txt"
		if runtime.GOOS == "windows" {
			cmd = `type "{repo_path}\.git\wt\sessions\{name}\session.toml" > seen.txt`
		}
		h.hooks("fetch_before_create = false\n", hookLine("post-create", cmd))
		path := h.mustCreate("feat", "feat")
		mustContain(t, "seen.txt", fileText(t, filepath.Join(path, "seen.txt")), "created")
	})
	t.Run("session keys keep the record", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := cloneRepo(h)
		h.quietClaude("fetch_before_create = false")
		h.run("create", "feat", "--agent=claude", "--no-cd").mustCode(t, 0)
		h.run("mark", "feat", "review").mustCode(t, 0)
		h.run("mark", "feat", "--clear").mustCode(t, 0)
		doc := readRecord(t, recordPath(repo, "feat"))
		if _, ok := doc["marker"]; ok || doc["agent"] != "claude" {
			t.Errorf("record %v", doc)
		}
	})
	t.Run("unwritable record warns", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := cloneRepo(h)
		h.userConfig("fetch_before_create = false\n")
		// A file where the sessions directory goes.
		h.sb.WriteFile(filepath.Join(repo, ".git", "wt", "sessions"), "x")
		r := h.run("create", "feat")
		r.mustCode(t, 0)
		mustContain(t, "stderr", r.stderr, "cannot record the session of worktree feat")
		if _, err := os.Stat(h.sb.Path("repo.worktrees", "feat")); err != nil {
			t.Error(err)
		}
	})
}

// lastUsed is the last_used of the record of id in repo; zero when none.
func lastUsed(t *testing.T, repo, id string) time.Time {
	t.Helper()
	if !fileExists(recordPath(repo, id)) {
		return time.Time{}
	}
	tm, _ := readRecord(t, recordPath(repo, id))["last_used"].(time.Time)
	return tm
}

// --- sessions: Last use ---

func TestCdRecordsTheUse(t *testing.T) {
	now := time.Date(2026, 12, 2, 16, 0, 0, 0, time.UTC)
	t.Run("jump records the use", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := cdRepo(h)
		h.activate()
		h.now = now
		r := h.run("cd", "feat")
		r.mustCode(t, 0)
		if r.stdout != "" || r.stderr != "" {
			t.Errorf("stdout %q, stderr %q", r.stdout, r.stderr)
		}
		if got := lastUsed(t, repo, "feat"); !got.Equal(now) {
			t.Errorf("last_used = %v", got)
		}
	})
	t.Run("main worktree, repository target and previous directory", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := cdRepo(h)
		h.activate()
		h.now = now
		h.run("cd", "^").mustCode(t, 0)
		if got := lastUsed(t, repo, "main"); !got.Equal(now) {
			t.Errorf("main: last_used = %v", got)
		}
		h.sb.Setenv("WT_PREVIOUS_DIR", filepath.Join(feat))
		h.now = now.Add(time.Minute)
		h.run("cd", "-", "--no-hooks").mustCode(t, 0)
		if got := lastUsed(t, repo, "feat"); !got.Equal(now.Add(time.Minute)) {
			t.Errorf("previous: last_used = %v", got)
		}
	})
	t.Run("jump with an unreadable record", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := cdRepo(h)
		directive := h.activate()
		h.sb.WriteFile(recordPath(repo, "feat"), "not = [toml")
		r := h.run("cd", "feat")
		r.mustCode(t, 0)
		mustContain(t, "stderr", r.stderr, "feat", recordPath(repo, "feat"))
		if got := readDirective(t, directive); got != feat {
			t.Errorf("directive %q", got)
		}
		if fileText(t, recordPath(repo, "feat")) != "not = [toml" {
			t.Error("the record changed")
		}
	})
	t.Run("jump outside any worktree", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := cdRepo(h)
		h.activate()
		h.sb.Setenv("WT_PREVIOUS_DIR", h.sb.Path("outside"))
		h.run("cd", "-").mustCode(t, 0)
		if fileExists(filepath.Join(repo, ".git", "wt", "sessions")) {
			t.Error("a record was written")
		}
	})
	t.Run("preview a jump", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := cdRepo(h)
		h.activate()
		h.run("cd", "--dry-run", "feat").mustCode(t, 0)
		h.run("cd", "--json", "--dry-run", "feat").mustCode(t, 0)
		if fileExists(recordPath(repo, "feat")) {
			t.Error("a dry run wrote the record")
		}
	})
}

func TestCdPickerRecordsTheUse(t *testing.T) {
	h := newHarness(t)
	repo, _ := cdRepo(h)
	h.activate()
	h.now = time.Date(2026, 12, 2, 16, 0, 0, 0, time.UTC)
	p := h.pick(func(w io.Writer, out *syncBuffer) {
		waitFor(t, out, "feat")
		io.WriteString(w, "feat"+keyEnter)
	}, "cd")
	p.mustCode(t, 0)
	if got := lastUsed(t, repo, "feat"); !got.Equal(h.now) {
		t.Errorf("last_used = %v", got)
	}
}

// element is the element of the worktree name in a wt.list.v1 document.
func element(t *testing.T, stdout, name string) map[string]any {
	t.Helper()
	for _, w := range decodeOne(t, stdout)["worktrees"].([]any) {
		if m := w.(map[string]any); m["name"] == name {
			return m
		}
	}
	t.Fatalf("no element %s in %s", name, stdout)
	return nil
}

// --- list-worktrees: JSON state ---

func TestListSessionFields(t *testing.T) {
	t.Run("session fields as JSON", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := cloneRepo(h)
		h.quietClaude("fetch_before_create = false")
		h.now = time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC)
		h.run("create", "feat", "--agent=claude", "--no-cd").mustCode(t, 0)
		h.sb.AddWorktree(repo, h.sb.Path("old"), "old")
		r := h.run("list", "--json")
		r.mustCode(t, 0)
		feat := element(t, r.stdout, "feat")
		if feat["agent"] != "claude" || feat["last_used"] != "2026-12-02T15:00:00Z" || feat["created"] != "2026-12-02T15:00:00Z" {
			t.Errorf("feat = %v", feat)
		}
		old := element(t, r.stdout, "old")
		for _, k := range []string{"agent", "created", "last_used"} {
			if v, ok := old[k]; !ok || v != nil {
				t.Errorf("old: %s = %v (present %v)", k, v, ok)
			}
		}
	})
	t.Run("every repository", func(t *testing.T) {
		h := newHarness(t)
		crossWorkspace(h)
		h.activate()
		h.now = time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC)
		h.run("cd", "api:feat").mustCode(t, 0)
		r := h.run("list", "--all-repos", "--json")
		r.mustCode(t, 0)
		if feat := element(t, r.stdout, "feat"); feat["last_used"] != "2026-12-02T15:00:00Z" || feat["agent"] != nil {
			t.Errorf("feat = %v", feat)
		}
	})
	t.Run("unreadable record", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		h.sb.WriteFile(recordPath(repo, "feat"), "not = [toml")
		r := h.run("list", "--json")
		r.mustCode(t, 0)
		feat := element(t, r.stdout, "feat")
		if feat["agent"] != nil || feat["last_used"] != nil || feat["vars"] != nil {
			t.Errorf("feat = %v", feat)
		}
	})
}
