package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jMautone/worktree-manager/internal/testutil"
)

// archived lists the directories of <repo>/.git/wt/archive.
func archived(t *testing.T, repo string) []string {
	t.Helper()
	des, err := os.ReadDir(filepath.Join(repo, ".git", "wt", "archive"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, de := range des {
		names = append(names, de.Name())
	}
	return names
}

func sessionDir(repo, id string) string {
	return filepath.Join(repo, ".git", "wt", "sessions", id)
}

// --- branch-state: Archiving a record; remove-worktree: State of a removed worktree ---

func TestRemoveArchivesState(t *testing.T) {
	t.Run("remove a marked worktree", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := removeRepo(h)
		h.cwd = repo
		h.now = time.Date(2026, 11, 29, 22, 30, 0, 0, time.UTC)
		h.run("mark", "feat", "review").mustCode(t, 0)
		r := h.run("remove", "feat")
		r.mustCode(t, 0)
		if !strings.HasPrefix(r.stdout, "removed worktree ") || !strings.Contains(firstLine(r.stdout), filepath.Base(feat)) {
			t.Errorf("stdout %q", r.stdout)
		}
		if fileExists(sessionDir(repo, "feat")) {
			t.Error("the record is still in sessions")
		}
		got := archived(t, repo)
		if len(got) != 1 || got[0] != "feat-20261129T223000Z" {
			t.Fatalf("archive holds %q", got)
		}
		doc := readRecord(t, filepath.Join(repo, ".git", "wt", "archive", got[0], "session.toml"))
		if doc["marker"].(map[string]any)["text"] != "review" {
			t.Errorf("archived record %v", doc)
		}
	})
	t.Run("same name again", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := removeRepo(h)
		h.cwd = repo
		h.run("mark", "feat", "review").mustCode(t, 0)
		h.run("remove", "feat").mustCode(t, 0)
		h.run("create", "feat").mustCode(t, 0)
		h.stdoutIs(nil, "mark", "feat")
	})
	t.Run("directory already gone", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := removeRepo(h)
		h.cwd = repo
		h.run("mark", "feat", "review").mustCode(t, 0)
		h.sb.MakePrunable(feat)
		h.run("remove", "feat").mustCode(t, 0)
		if fileExists(sessionDir(repo, "feat")) || len(archived(t, repo)) != 1 {
			t.Errorf("record not archived: %q", archived(t, repo))
		}
	})
	t.Run("merge that removes", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := removeRepo(h)
		h.cwd = feat
		h.run("var", "@", "ticket=ABC-123").mustCode(t, 0)
		h.run("merge").mustCode(t, 0)
		if fileExists(sessionDir(repo, "feat")) || len(archived(t, repo)) != 1 {
			t.Errorf("record not archived: %q", archived(t, repo))
		}
	})
	t.Run("merge that keeps", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := removeRepo(h)
		h.cwd = feat
		h.run("var", "@", "ticket=ABC-123").mustCode(t, 0)
		h.run("merge", "--no-remove").mustCode(t, 0)
		if !fileExists(sessionDir(repo, "feat")) {
			t.Error("--no-remove archived the record")
		}
	})
	t.Run("preview a removal", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := removeRepo(h)
		h.cwd = repo
		h.run("mark", "feat", "review").mustCode(t, 0)
		h.run("remove", "feat", "--dry-run").mustCode(t, 0)
		h.stdoutIs([]string{"review"}, "mark", "feat")
	})
	t.Run("git fails while removing", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := removeRepo(h)
		h.cwd = repo
		h.commitFile(feat, filepath.Join("sub", "file.txt"), "x")
		h.sb.Push(feat, "origin", "HEAD:main")
		h.sb.ReadOnlyDir(t, filepath.Join(feat, "sub"))
		h.run("mark", "feat", "review").mustCode(t, 0)
		h.run("remove", "feat").mustCode(t, 1)
		if !fileExists(sessionDir(repo, "feat")) {
			t.Error("a failed removal archived the record")
		}
	})
}

// --- remove-worktree: State of pruned worktrees ---

func TestPruneArchivesState(t *testing.T) {
	t.Run("prune a marked worktree", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		h.run("mark", "feat", "review").mustCode(t, 0)
		h.run("mark", "^", "main stays").mustCode(t, 0)
		h.sb.MakePrunable(feat)
		h.run("prune", "--dry-run").mustCode(t, 0)
		if !fileExists(sessionDir(repo, "feat")) {
			t.Error("a dry run archived the record")
		}
		h.stdoutIs([]string{"pruned worktree " + testutil.Comparable(t, feat)}, "prune")
		if fileExists(sessionDir(repo, "feat")) {
			t.Error("the record is still in sessions")
		}
		if !fileExists(sessionDir(repo, "main")) {
			t.Error("prune archived the main worktree's record")
		}
	})
	t.Run("record of a worktree removed by git", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		h.run("mark", "feat", "review").mustCode(t, 0)
		h.sb.Git(repo, "worktree", "remove", feat)
		h.stdoutIs([]string{"nothing to prune"}, "prune")
		if fileExists(sessionDir(repo, "feat")) || len(archived(t, repo)) != 1 {
			t.Errorf("record not archived: %q", archived(t, repo))
		}
	})
	t.Run("live worktrees are kept", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		h.run("mark", "feat", "review").mustCode(t, 0)
		h.stdoutIs([]string{"nothing to prune"}, "prune")
		if !fileExists(sessionDir(repo, "feat")) {
			t.Error("prune archived a live worktree's record")
		}
	})
}

// --- create-worktree: State of a new worktree ---

func TestCreateArchivesLeftover(t *testing.T) {
	h := newHarness(t)
	repo, feat := markRepo(h)
	h.run("mark", "feat", "review").mustCode(t, 0)
	h.sb.Git(repo, "worktree", "remove", feat)
	h.run("create", "feat", "-b", "feat-2", "--dry-run").mustCode(t, 0)
	if !fileExists(sessionDir(repo, "feat")) {
		t.Error("a dry run archived the record")
	}
	h.run("create", "feat", "-b", "feat-2").mustCode(t, 0)
	h.stdoutIs(nil, "mark", "feat")
	got := archived(t, repo)
	if len(got) != 1 || !strings.HasPrefix(got[0], "feat-") {
		t.Errorf("archive holds %q", got)
	}
}
