package cli_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/jMautone/worktree-manager/internal/cli"
)

// --- hooks: Variables of the worktree's state ---

func TestHookStateVariables(t *testing.T) {
	t.Run("marker and variable in a hook", func(t *testing.T) {
		defer cli.RunBackgroundInProcess()()
		h := newHarness(t)
		repo, _ := removeRepo(h)
		h.cwd = repo
		h.run("mark", "feat", "review").mustCode(t, 0)
		h.run("var", "feat", "ticket=ABC-123").mustCode(t, 0)
		h.hooks("", hookLine("pre-remove", "echo {marker} {var.ticket} > {repo_path}/vars.txt"))
		h.run("remove", "feat").mustCode(t, 0)
		if got := fileText(t, filepath.Join(repo, "vars.txt")); got != "review ABC-123" {
			t.Errorf("vars.txt = %q", got)
		}
	})
	t.Run("variable not set", func(t *testing.T) {
		h := newHarness(t)
		repo := h.repo()
		h.cwd = repo
		h.hooks("", hookLine("post-create", "echo [{var.ticket}][{marker}] > t.txt"))
		h.run("create", "feat").mustCode(t, 0)
		if got := fileText(t, filepath.Join(h.sb.Path("repo.worktrees", "feat"), "t.txt")); got != "[][]" {
			t.Errorf("t.txt = %q", got)
		}
	})
	t.Run("values after the archive", func(t *testing.T) {
		defer cli.RunBackgroundInProcess()()
		h := newHarness(t)
		repo, _ := removeRepo(h)
		h.cwd = repo
		h.run("mark", "feat", "review").mustCode(t, 0)
		h.hooks("", hookLine("post-remove", "echo {marker} > gone.txt"))
		h.run("remove", "feat").mustCode(t, 0)
		if got := fileText(t, filepath.Join(repo, "gone.txt")); got != "review" {
			t.Errorf("gone.txt = %q", got)
		}
	})
	t.Run("invalid variable name", func(t *testing.T) {
		h := newHarness(t)
		h.cwd = h.repo()
		cfg := h.userConfig("[hooks]\npre-remove = [\"echo {var.Ticket}\"]\n")
		r := h.run("list")
		r.mustCode(t, 1)
		for _, want := range []string{"hooks.pre-remove", cfg, "var.Ticket"} {
			if !strings.Contains(r.stderr, want) {
				t.Errorf("stderr does not name %q:\n%s", want, r.stderr)
			}
		}
	})
	t.Run("unreadable record", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		h.sb.WriteFile(recordPath(repo, "feat"), "not = [toml")
		h.hooks("", hookLine("pre-cd", "echo [{marker}] > {repo_path}/cd.txt"))
		h.activate()
		r := h.run("cd", "feat")
		r.mustCode(t, 0)
		if !strings.Contains(r.stderr, "warning") || !strings.Contains(r.stderr, "session.toml") {
			t.Errorf("stderr = %q", r.stderr)
		}
		if got := fileText(t, filepath.Join(repo, "cd.txt")); got != "[]" {
			t.Errorf("cd.txt = %q", got)
		}
	})
	t.Run("step and merge", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := removeRepo(h)
		h.cwd = feat
		h.run("var", "@", "ticket=T-1").mustCode(t, 0)
		h.hooks("", hookLine("pre-commit", "echo {var.ticket} > {repo_path}/commit.txt"),
			hookLine("pre-merge", "echo {var.ticket} > {repo_path}/merge.txt"))
		h.sb.WriteFile(filepath.Join(feat, "f.txt"), "x")
		h.run("merge", "-m", "add f").mustCode(t, 0)
		for _, f := range []string{"commit.txt", "merge.txt"} {
			if got := fileText(t, filepath.Join(repo, f)); got != "T-1" {
				t.Errorf("%s = %q", f, got)
			}
		}
	})
}
