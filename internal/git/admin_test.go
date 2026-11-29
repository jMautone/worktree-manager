package git_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/jMautone/worktree-manager/internal/git"
	"github.com/jMautone/worktree-manager/internal/testutil"
)

// adminIDs maps each admin entry's path, in the form Comparable gives, to
// its id.
func adminIDs(t *testing.T, common string) map[string]string {
	t.Helper()
	entries, err := git.AdminEntries(common)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, e := range entries {
		if strings.Contains(e.Path, `\`) {
			t.Errorf("entry %s has backslashes: %q", e.ID, e.Path)
		}
		out[testutil.Comparable(t, e.Path)] = e.ID
	}
	return out
}

func TestAdminEntries(t *testing.T) {
	sb := testutil.New(t)
	repo := sb.Path("repo")
	sb.InitRepo(repo)
	common := filepath.Join(repo, ".git")

	if got := adminIDs(t, common); len(got) != 0 {
		t.Errorf("no linked worktrees: %v", got)
	}

	feat, fix, gone := sb.Path("wt", "feat"), sb.Path("other", "feat"), sb.Path("wt", "gone")
	sb.AddWorktree(repo, feat, "feat")
	sb.AddWorktree(repo, fix, "fix") // same last component: git picks another id
	sb.AddWorktree(repo, gone, "gone")
	sb.MakePrunable(gone)

	got := adminIDs(t, common)
	if got[testutil.Comparable(t, feat)] != "feat" {
		t.Errorf("feat: %v", got)
	}
	if id := got[testutil.Comparable(t, fix)]; id == "" || id == "feat" {
		t.Errorf("fix: id %q in %v", id, got)
	}
	if got[testutil.Comparable(t, gone)] != "gone" {
		t.Errorf("prunable worktree: %v", got)
	}

	moved := sb.Path("wt", "feat2")
	sb.Git(repo, "worktree", "move", feat, moved)
	if got := adminIDs(t, common); got[testutil.Comparable(t, moved)] != "feat" {
		t.Errorf("moved worktree: %v", got)
	}
}

func TestAdminEntriesRelativePaths(t *testing.T) {
	sb := testutil.New(t)
	repo := sb.Path("repo")
	sb.InitRepo(repo)
	v, err := git.ParseVersion(strings.TrimSpace(sb.Git(repo, "version")))
	if err != nil {
		t.Fatal(err)
	}
	if !v.AtLeast(2, 48) {
		t.Skipf("worktree.useRelativePaths needs git 2.48, have %+v", v)
	}
	sb.Git(repo, "config", "worktree.useRelativePaths", "true")
	feat := sb.Path("wt", "feat")
	sb.AddWorktree(repo, feat, "feat")
	if got := adminIDs(t, filepath.Join(repo, ".git")); got[testutil.Comparable(t, feat)] != "feat" {
		t.Errorf("relative gitdir: %v", got)
	}
}

// TestAdminEntriesRelativeGitdir writes a relative gitdir by hand, as git
// 2.48 does with worktree.useRelativePaths, so that any git checks it.
func TestAdminEntriesRelativeGitdir(t *testing.T) {
	sb := testutil.New(t)
	repo := sb.Path("repo")
	sb.InitRepo(repo)
	feat := sb.Path("wt", "feat")
	sb.AddWorktree(repo, feat, "feat")
	common := filepath.Join(repo, ".git")
	sb.WriteFile(filepath.Join(common, "worktrees", "feat", "gitdir"), "../../../../wt/feat/.git\n")
	if got := adminIDs(t, common); got[testutil.Comparable(t, feat)] != "feat" {
		t.Errorf("relative gitdir: %v", got)
	}
}
