package worktree

import (
	"testing"

	"github.com/jMautone/worktree-manager/internal/git"
)

func TestAssignIDs(t *testing.T) {
	for _, tc := range []struct {
		name, goos string
		ws         []Worktree
		entries    []git.AdminEntry
		want       []string
	}{
		{
			name: "by path", goos: "linux",
			ws:      []Worktree{{Main: true, Path: "/src/repo"}, {Path: "/src/repo.worktrees/feat"}, {Path: "/src/repo.worktrees/fix"}},
			entries: []git.AdminEntry{{ID: "fix1", Path: "/src/repo.worktrees/fix"}, {ID: "feat", Path: "/src/repo.worktrees/feat"}},
			want:    []string{"main", "feat", "fix1"},
		},
		{
			name: "case on linux", goos: "linux",
			ws:      []Worktree{{Main: true, Path: "/src/repo"}, {Path: "/src/Feat"}},
			entries: []git.AdminEntry{{ID: "feat", Path: "/src/feat"}},
			want:    []string{"main", ""},
		},
		{
			name: "case on darwin", goos: "darwin",
			ws:      []Worktree{{Main: true, Path: "/src/repo"}, {Path: "/src/Feat"}},
			entries: []git.AdminEntry{{ID: "feat", Path: "/src/feat"}},
			want:    []string{"main", "feat"},
		},
		{
			name: "windows", goos: "windows",
			ws:      []Worktree{{Main: true, Path: `C:\src\repo`}, {Path: `C:\src\Feat`}},
			entries: []git.AdminEntry{{ID: "feat", Path: "c:/src/feat"}},
			want:    []string{"main", "feat"},
		},
		{
			name: "prefix is not a match", goos: "linux",
			ws:      []Worktree{{Main: true, Path: "/src/repo"}, {Path: "/src/feat"}},
			entries: []git.AdminEntry{{ID: "x", Path: "/src/feat/sub"}, {ID: "y", Path: "/src"}},
			want:    []string{"main", ""},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			AssignIDs(tc.ws, tc.entries, tc.goos)
			for i, w := range tc.ws {
				if w.ID != tc.want[i] {
					t.Errorf("%s: ID = %q, want %q", w.Path, w.ID, tc.want[i])
				}
			}
		})
	}
}
