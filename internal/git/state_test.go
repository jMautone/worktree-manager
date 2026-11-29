package git_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/jMautone/worktree-manager/internal/git"
	"github.com/jMautone/worktree-manager/internal/testutil"
)

func TestParseStatusV2(t *testing.T) {
	out := "# branch.oid abc\x00# branch.head feat\x00# branch.upstream origin/feat\x00# branch.ab +2 -1\x00" +
		"1 M. N... 100644 100644 100644 a b staged\x00" +
		"1 .M N... 100644 100644 100644 a b modified\x00" +
		"1 MM N... 100644 100644 100644 a b both\x00" +
		"2 R. N... 100644 100644 100644 a b R100 new\x00old\x00" +
		"u UU N... 100644 100644 100644 100644 a b c conflict\x00" +
		"? untracked\x00? other\x00"
	s, err := git.ParseStatusV2([]byte(out))
	if err != nil {
		t.Fatal(err)
	}
	want := git.StatusCounts{Staged: 3, Modified: 2, Untracked: 2, Conflicted: 1,
		Upstream: "origin/feat", HasAB: true, Ahead: 2, Behind: 1}
	if s != want {
		t.Errorf("got %+v, want %+v", s, want)
	}
}

func TestStatusV2(t *testing.T) {
	sb := testutil.New(t)
	repo := sb.Path("repo")
	sb.InitRepo(repo)
	sb.WriteFile(filepath.Join(repo, ".gitignore"), "*.env\n")
	for _, f := range []string{"a", "b", "c"} {
		sb.WriteFile(filepath.Join(repo, f), "one\n")
	}
	sb.Git(repo, "add", ".")
	sb.Git(repo, "commit", "-q", "-m", "files")

	status := func(name string) git.StatusCounts {
		t.Helper()
		s, err := git.StatusV2(ctx, runner(sb), repo)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return s
	}
	if s := status("clean"); s != (git.StatusCounts{}) {
		t.Errorf("clean: %+v", s)
	}

	sb.WriteFile(filepath.Join(repo, "secret.env"), "")
	sb.WriteFile(filepath.Join(repo, "a"), "two\n")
	sb.Git(repo, "add", "a")
	sb.WriteFile(filepath.Join(repo, "b"), "two\n")
	sb.WriteFile(filepath.Join(repo, "c"), "two\n")
	for _, f := range []string{"u1", "u2", "u3"} {
		sb.WriteFile(filepath.Join(repo, f), "")
	}
	if s := status("mixed"); s.Staged != 1 || s.Modified != 2 || s.Untracked != 3 || s.Conflicted != 0 {
		t.Errorf("one staged, two modified, three untracked: %+v", s)
	}

	// A staged file modified again counts in both.
	sb.WriteFile(filepath.Join(repo, "a"), "three\n")
	if s := status("staged and modified"); s.Staged != 1 || s.Modified != 3 {
		t.Errorf("staged and modified: %+v, want 1 staged and 3 modified", s)
	}

	sb.Git(repo, "config", "status.showUntrackedFiles", "no")
	if s := status("untracked hidden"); s.Untracked != 0 {
		t.Errorf("status.showUntrackedFiles = no: %d untracked, want 0", s.Untracked)
	}
}

func TestStatusV2Conflict(t *testing.T) {
	sb := testutil.New(t)
	_, feat, _ := diverged(t, sb, true)
	if _, err := runner(sb).Run(ctx, feat, "rebase", "-q", "main"); err == nil {
		t.Fatal("the rebase did not conflict")
	}
	s, err := git.StatusV2(ctx, runner(sb), feat)
	if err != nil {
		t.Fatal(err)
	}
	if s.Conflicted != 1 {
		t.Errorf("conflict: %+v, want 1 conflicted", s)
	}
}

func TestStatusV2Upstream(t *testing.T) {
	sb := testutil.New(t)
	origin := sb.Path("origin.git")
	sb.InitRemote(origin)
	clone := sb.Path("clone")
	sb.Clone(origin, clone)
	sb.Git(clone, "checkout", "-q", "-b", "feat")
	sb.Commit(clone, "one")
	sb.Push(clone, "origin", "feat")
	sb.SetUpstream(clone, "feat", "origin/feat")
	sb.Commit(clone, "two")

	s, err := git.StatusV2(ctx, runner(sb), clone)
	if err != nil {
		t.Fatal(err)
	}
	if s.Upstream != "origin/feat" || !s.HasAB || s.Ahead != 1 || s.Behind != 0 {
		t.Errorf("one ahead of origin/feat: %+v", s)
	}

	sb.Push(clone, "origin", "--delete", "feat")
	sb.Git(clone, "fetch", "-q", "--prune")
	s, err = git.StatusV2(ctx, runner(sb), clone)
	if err != nil {
		t.Fatal(err)
	}
	if s.Upstream != "origin/feat" || s.HasAB {
		t.Errorf("upstream gone: %+v, want origin/feat without counts", s)
	}
}

func TestAheadBehindLastCommitDiffStat(t *testing.T) {
	sb := testutil.New(t)
	repo := sb.Path("repo")
	sb.InitRepo(repo)
	commitFile(sb, repo, "base.txt", "base\n")
	sb.Git(repo, "branch", "feat")
	commitFile(sb, repo, "main.txt", "main\n")
	sb.Git(repo, "checkout", "-q", "feat")
	commitFile(sb, repo, "one.txt", "a\nb\nc\n")
	commitFile(sb, repo, "two.txt", "x\n")
	sb.WriteFile(filepath.Join(repo, "base.txt"), "changed\n")
	sb.Git(repo, "add", "base.txt")
	sb.Setenv("GIT_COMMITTER_DATE", "2026-11-28T10:00:00Z")
	sb.Git(repo, "commit", "-q", "-m", "add login\n\nwith a body")

	ahead, behind, err := git.AheadBehind(ctx, runner(sb), repo, "HEAD", "main")
	if err != nil || ahead != 3 || behind != 1 {
		t.Errorf("AheadBehind = %d, %d, %v; want 3, 1", ahead, behind, err)
	}

	when, subject, err := git.LastCommit(ctx, runner(sb), repo, "HEAD")
	if err != nil || subject != "add login" || !when.Equal(time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("LastCommit = %v, %q, %v", when, subject, err)
	}

	// Compared with the merge base: main's own commit does not count.
	added, deleted, err := git.DiffStat(ctx, runner(sb), repo, "main", "HEAD")
	if err != nil || added != 5 || deleted != 1 {
		t.Errorf("DiffStat = +%d -%d, %v; want +5 -1", added, deleted, err)
	}
	added, deleted, err = git.DiffStat(ctx, runner(sb), repo, "HEAD", "HEAD")
	if err != nil || added != 0 || deleted != 0 {
		t.Errorf("DiffStat of nothing = +%d -%d, %v", added, deleted, err)
	}
}

func TestParseVersion(t *testing.T) {
	for _, tc := range []struct {
		out          string
		major, minor int
		text         string
	}{
		{"git version 2.43.0\n", 2, 43, "2.43.0"},
		{"git version 2.45.1.windows.1", 2, 45, "2.45.1.windows.1"},
		{"git version 2.39.3 (Apple Git-146)", 2, 39, "2.39.3 (Apple Git-146)"},
		{"git version 2.37", 2, 37, "2.37"},
	} {
		v, err := git.ParseVersion(tc.out)
		if err != nil || v.Major != tc.major || v.Minor != tc.minor || v.Text != tc.text {
			t.Errorf("ParseVersion(%q) = %+v, %v", tc.out, v, err)
		}
	}
	if _, err := git.ParseVersion("hub version 1"); err == nil {
		t.Error("ParseVersion of something else succeeded")
	}
	v, _ := git.ParseVersion("git version 2.38.0")
	if !v.AtLeast(2, 38) || v.AtLeast(2, 39) || !v.AtLeast(1, 99) {
		t.Errorf("AtLeast on 2.38.0 is wrong")
	}
}

func TestVersions(t *testing.T) {
	sb := testutil.New(t)
	var vs git.Versions
	v, err := vs.Get(ctx, runner(sb), sb.Root)
	if err != nil || v.Major < 2 {
		t.Fatalf("Get = %+v, %v", v, err)
	}
	again, _ := vs.Get(ctx, runner(sb), sb.Root)
	if again != v {
		t.Errorf("second Get = %+v, want %+v", again, v)
	}
}

func TestIntegrated(t *testing.T) {
	type setup func(sb *testutil.Sandbox, repo string) (base, tip string)
	// feat has two commits on files of its own, made from main.
	branch := func(sb *testutil.Sandbox, repo string) string {
		sb.Git(repo, "checkout", "-q", "-b", "feat", "main")
		commitFile(sb, repo, "one.txt", "one\n")
		tip := commitFile(sb, repo, "two.txt", "two\n")
		sb.Git(repo, "checkout", "-q", "main")
		return tip
	}
	for _, tc := range []struct {
		name string
		make setup
		want bool
	}{
		{"squash merge", func(sb *testutil.Sandbox, repo string) (string, string) {
			tip := branch(sb, repo)
			return sb.SquashMerge(repo, "feat"), tip
		}, true},
		{"squash merge, then the base moved on", func(sb *testutil.Sandbox, repo string) (string, string) {
			tip := branch(sb, repo)
			sb.SquashMerge(repo, "feat")
			return commitFile(sb, repo, "later.txt", "later\n"), tip
		}, true},
		{"partly integrated", func(sb *testutil.Sandbox, repo string) (string, string) {
			tip := branch(sb, repo)
			sb.Git(repo, "checkout", "-q", "feat~1", "--", "one.txt")
			sb.Git(repo, "commit", "-q", "-m", "only the first")
			return sb.Git(repo, "rev-parse", "HEAD"), tip
		}, false},
		{"reverted in the base", func(sb *testutil.Sandbox, repo string) (string, string) {
			tip := branch(sb, repo)
			squash := sb.SquashMerge(repo, "feat")
			sb.Git(repo, "revert", "--no-edit", squash)
			return sb.Git(repo, "rev-parse", "HEAD"), tip
		}, false},
		{"conflict", func(sb *testutil.Sandbox, repo string) (string, string) {
			sb.Git(repo, "checkout", "-q", "-b", "feat", "main")
			tip := commitFile(sb, repo, "base.txt", "feat\n")
			sb.Git(repo, "checkout", "-q", "main")
			return commitFile(sb, repo, "base.txt", "main\n"), tip
		}, false},
		{"not merged at all", func(sb *testutil.Sandbox, repo string) (string, string) {
			tip := branch(sb, repo)
			return sb.Git(repo, "rev-parse", "main"), tip
		}, false},
		{"same tree", func(sb *testutil.Sandbox, repo string) (string, string) {
			base := sb.Git(repo, "rev-parse", "main")
			return base, sb.Commit(repo, "empty")
		}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sb := testutil.New(t)
			repo := sb.Path("repo")
			sb.InitRepo(repo)
			commitFile(sb, repo, "base.txt", "base\n")
			base, tip := tc.make(sb, repo)
			head := sb.Git(repo, "rev-parse", "HEAD")
			got, err := git.Integrated(ctx, runner(sb), repo, sb.Git(repo, "rev-parse", base), tip)
			if err != nil || got != tc.want {
				t.Errorf("Integrated = %v, %v; want %v", got, err, tc.want)
			}
			if after := sb.Git(repo, "rev-parse", "HEAD"); after != head {
				t.Errorf("HEAD moved from %.7s to %.7s", head, after)
			}
			if st := sb.Git(repo, "status", "--porcelain"); st != "" {
				t.Errorf("the worktree changed: %q", st)
			}
		})
	}
}
