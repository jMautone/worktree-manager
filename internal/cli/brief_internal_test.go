package cli

import (
	"strings"
	"testing"
	"time"

	"github.com/jMautone/worktree-manager/internal/session"
	"github.com/jMautone/worktree-manager/internal/worktree"
)

func TestBrief(t *testing.T) {
	now := time.Date(2026, 12, 2, 18, 0, 0, 0, time.UTC)
	feat := worktree.Worktree{Name: "feat", Path: "/src/repo.worktrees/feat", Branch: "feat", ID: "feat"}
	store := session.Store{Common: "/src/repo/.git"}
	for _, tc := range []struct {
		name string
		v    sessionView
		full bool
		want []string
	}{
		{
			name: "brief of a session",
			v: sessionView{
				title: "feat", w: feat, store: store,
				state: worktree.State{
					Changes: &worktree.Changes{Modified: 2}, Base: "origin/main", BaseCounts: &worktree.Counts{Ahead: 3},
					CommitTime: now.Add(-3*time.Hour - 10*time.Minute), Subject: "fix the token test",
				},
				record: session.State{Marker: &session.Marker{Text: "review"}, Agent: "claude"},
			},
			want: []string{
				"feat",
				"path      /src/repo.worktrees/feat",
				"branch    feat",
				"changes   ~2",
				"base      origin/main ↑3",
				"commit    3h fix the token test",
				"marker    review",
				"agent     claude",
			},
		},
		{
			name: "clean worktree without agent",
			v: sessionView{
				title: "api:feat", w: feat, store: store,
				state: worktree.State{Changes: &worktree.Changes{}, Base: "origin/main", BaseCounts: &worktree.Counts{}},
			},
			want: []string{"api:feat", "path      /src/repo.worktrees/feat", "branch    feat", "changes   clean", "base      origin/main =", "agent     none"},
		},
		{
			name: "detached, gone upstream, state unknown",
			v: sessionView{
				title: "x", w: worktree.Worktree{Name: "x", Path: "/p", Detached: true, Locked: true},
				state: worktree.State{Upstream: &worktree.Upstream{Name: "origin/x", Gone: true}},
			},
			want: []string{"x", "path      /p", "branch    (detached)", "upstream  origin/x gone", "state     locked", "agent     none"},
		},
		{
			name: "full",
			v: sessionView{
				title: "feat", w: feat, store: store,
				record: session.State{
					Vars:    map[string]string{"ticket": "ABC-123", "owner": "nacho"},
					Created: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC), LastUsed: now,
				},
			},
			full: true,
			want: []string{
				"feat", "path      /src/repo.worktrees/feat", "branch    feat", "agent     none",
				"vars      owner=nacho ticket=ABC-123",
				"created   2026-12-01T10:00:00Z",
				"last used 2026-12-02T18:00:00Z",
				"record    " + store.Path("feat"),
				"context   " + store.ContextPath("feat"),
				"journal   " + store.JournalPath("feat"),
			},
		},
		{
			name: "next step after the marker",
			v: sessionView{
				title: "feat", w: feat, store: store,
				record:  session.State{Marker: &session.Marker{Text: "review"}, Agent: "claude"},
				context: "## Goal\nFix it.\n## Next step\n\n- Write the expiry test\n- Ask about the clock skew\n## Links\n",
			},
			want: []string{"feat", "path      /src/repo.worktrees/feat", "branch    feat", "marker    review", "next      Write the expiry test", "agent     claude"},
		},
		{
			name: "context without a next step",
			v: sessionView{
				title: "feat", w: feat, store: store,
				context: "## Goal\nFix it.\n",
			},
			want: []string{"feat", "path      /src/repo.worktrees/feat", "branch    feat", "agent     none"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.Split(strings.TrimSuffix(briefOf(tc.v, now, tc.full).render(), "\n"), "\n")
			if strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
				t.Errorf("brief:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
			}
		})
	}
}
