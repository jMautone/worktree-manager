package cli_test

import (
	"path/filepath"
	"testing"
)

// Scenarios of "Configuration keys" and "Layer precedence" of config-layers
// for session.archive.
func TestConfigSessionArchive(t *testing.T) {
	t.Run("session archive", func(t *testing.T) {
		h := newHarness(t)
		h.userConfig("[session]\narchive = false\n")
		if r := h.run("config", "get", "session.archive"); r.code != 0 || r.stdout != "false\n" {
			t.Errorf("get: exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
		}
		if f := configLine(t, h.run("config", "list").stdout, "session.archive"); len(f) != 3 || f[1] != "false" || f[2] != "user" {
			t.Errorf("list line %q", f)
		}
	})
	t.Run("default", func(t *testing.T) {
		h := newHarness(t)
		if r := h.run("config", "get", "session.archive"); r.stdout != "true\n" {
			t.Errorf("get: %q", r.stdout)
		}
	})
	t.Run("repository sets session.archive", func(t *testing.T) {
		h := newHarness(t)
		repo := h.repo()
		h.sb.WriteFile(filepath.Join(repo, ".wt.toml"), "[session]\narchive = false\n")
		h.cwd = repo
		r := h.run("config", "get", "session.archive")
		if r.stdout != "true\n" {
			t.Errorf("get: %q", r.stdout)
		}
		mustContain(t, "stderr", r.stderr, "session.archive", ".wt.toml")
	})
	t.Run("key of a table from the environment", func(t *testing.T) {
		h := newHarness(t)
		h.userConfig("[session]\narchive = false\n")
		h.sb.Setenv("WT_SESSION_ARCHIVE", "true")
		if r := h.run("config", "get", "session.archive"); r.stdout != "true\n" {
			t.Errorf("get: %q", r.stdout)
		}
		if f := configLine(t, h.run("config", "list").stdout, "session.archive"); len(f) != 3 || f[1] != "true" || f[2] != "env" {
			t.Errorf("list line %q", f)
		}
	})
	t.Run("hooks still have no variable", func(t *testing.T) {
		h := newHarness(t)
		h.sb.Setenv("WT_HOOKS_POST_CREATE", "echo hi")
		if r := h.run("config", "get", "hooks.post-create"); r.stdout != "" {
			t.Errorf("get: %q", r.stdout)
		}
	})
}

// Scenario "Delete instead of archiving" of branch-state, through every
// command that ends a worktree.
func TestSessionArchiveFalseDeletes(t *testing.T) {
	gone := func(t *testing.T, repo string) {
		t.Helper()
		if fileExists(sessionDir(repo, "feat")) {
			t.Error("the record is still in sessions")
		}
		if got := archived(t, repo); len(got) != 0 {
			t.Errorf("archive holds %q", got)
		}
	}
	t.Run("remove", func(t *testing.T) {
		h := newHarness(t)
		h.userConfig("[session]\narchive = false\n")
		repo, _ := removeRepo(h)
		h.cwd = repo
		h.run("mark", "feat", "review").mustCode(t, 0)
		h.run("remove", "feat").mustCode(t, 0)
		gone(t, repo)
	})
	t.Run("merge", func(t *testing.T) {
		h := newHarness(t)
		h.userConfig("[session]\narchive = false\n")
		repo, feat := removeRepo(h)
		h.cwd = feat
		h.run("var", "@", "ticket=ABC-123").mustCode(t, 0)
		h.run("merge").mustCode(t, 0)
		gone(t, repo)
	})
	t.Run("prune", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		h.userConfig("[session]\narchive = false\n")
		h.run("mark", "feat", "review").mustCode(t, 0)
		h.sb.Git(repo, "worktree", "remove", feat)
		h.stdoutIs([]string{"nothing to prune"}, "prune")
		gone(t, repo)
	})
	t.Run("create over a leftover", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		h.sb.Setenv("WT_SESSION_ARCHIVE", "false")
		h.run("mark", "feat", "review").mustCode(t, 0)
		h.sb.Git(repo, "worktree", "remove", feat)
		h.run("create", "feat", "-b", "feat-2").mustCode(t, 0)
		h.stdoutIs(nil, "mark", "feat")
		if got := archived(t, repo); len(got) != 0 {
			t.Errorf("archive holds %q", got)
		}
	})
}
