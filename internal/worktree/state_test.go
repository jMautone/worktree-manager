package worktree

import (
	"reflect"
	"testing"
	"time"
)

func TestChangesText(t *testing.T) {
	for _, tc := range []struct {
		c    *Changes
		want string
	}{
		{nil, ""},
		{&Changes{}, ""},
		{&Changes{Staged: 1, Modified: 2, Untracked: 3}, "+1 ~2 ?3"},
		{&Changes{Staged: 1, Modified: 2, Untracked: 3, Conflicted: 4}, "+1 ~2 ?3 !4"},
		{&Changes{Untracked: 5}, "?5"},
		{&Changes{Conflicted: 1, Staged: 2}, "+2 !1"},
	} {
		if got := ChangesText(tc.c); got != tc.want {
			t.Errorf("ChangesText(%+v) = %q, want %q", tc.c, got, tc.want)
		}
	}
}

func TestCountsText(t *testing.T) {
	for _, tc := range []struct {
		c    *Counts
		want string
	}{
		{nil, ""},
		{&Counts{}, "="},
		{&Counts{Ahead: 3, Behind: 1}, "↑3 ↓1"},
		{&Counts{Ahead: 3}, "↑3"},
		{&Counts{Behind: 1}, "↓1"},
	} {
		if got := BaseText(tc.c); got != tc.want {
			t.Errorf("BaseText(%+v) = %q, want %q", tc.c, got, tc.want)
		}
	}
	if got := CountsText(&Counts{Ahead: 1, Behind: 2}, "⇡", "⇣"); got != "⇡1 ⇣2" {
		t.Errorf("CountsText with the upstream arrows = %q", got)
	}
}

func TestUpstreamText(t *testing.T) {
	for _, tc := range []struct {
		u    *Upstream
		want string
	}{
		{nil, ""},
		{&Upstream{Name: "origin/feat", Gone: true}, "gone"},
		{&Upstream{Name: "origin/feat"}, "="},
		{&Upstream{Name: "origin/feat", Counts: Counts{Ahead: 1}}, "⇡1"},
		{&Upstream{Name: "origin/feat", Counts: Counts{Ahead: 1, Behind: 2}}, "⇡1 ⇣2"},
	} {
		if got := UpstreamText(tc.u); got != tc.want {
			t.Errorf("UpstreamText(%+v) = %q, want %q", tc.u, got, tc.want)
		}
	}
}

func TestDiffText(t *testing.T) {
	for _, tc := range []struct {
		d    *Diff
		want string
	}{
		{nil, ""},
		{&Diff{}, ""},
		{&Diff{Added: 12, Deleted: 3}, "+12 -3"},
		{&Diff{Deleted: 3}, "+0 -3"},
	} {
		if got := DiffText(tc.d); got != tc.want {
			t.Errorf("DiffText(%+v) = %q, want %q", tc.d, got, tc.want)
		}
	}
}

func TestAge(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	const day = 24 * time.Hour
	for _, tc := range []struct {
		ago  time.Duration
		want string
	}{
		{-time.Hour, "now"},
		{0, "now"},
		{59 * time.Second, "now"},
		{time.Minute, "1m"},
		{59 * time.Minute, "59m"},
		{time.Hour, "1h"},
		{3*time.Hour + 50*time.Minute, "3h"},
		{day - time.Minute, "23h"},
		{day, "1d"},
		{13 * day, "13d"},
		{14 * day, "2w"},
		{20 * day, "2w"},
		{59 * day, "8w"},
		{60 * day, "2mo"},
		{364 * day, "12mo"},
		{365 * day, "1y"},
		{800 * day, "2y"},
	} {
		if got := Age(now, now.Add(-tc.ago)); got != tc.want {
			t.Errorf("Age(%v ago) = %q, want %q", tc.ago, got, tc.want)
		}
	}
	if got := Age(now, time.Time{}); got != "" {
		t.Errorf("Age of a zero time = %q, want empty", got)
	}
}

func TestStateWords(t *testing.T) {
	feat := Worktree{Name: "feat", Branch: "feat", Head: "abc"}
	for _, tc := range []struct {
		name string
		w    Worktree
		s    State
		want []string
	}{
		{"nothing", feat, State{}, nil},
		{"merged", feat, State{Integration: CommitsMerged}, []string{"merged"}},
		{"integrated", feat, State{Integration: ContentIntegrated}, []string{"integrated"}},
		{"all in order", Worktree{Branch: "feat", Locked: true, Prunable: true}, State{Operation: "rebase", Integration: CommitsMerged},
			[]string{"locked", "prunable", "rebasing", "merged"}},
		{"locked and rebasing", Worktree{Branch: "feat", Locked: true}, State{Operation: "rebase"}, []string{"locked", "rebasing"}},
		{"merging", feat, State{Operation: "merge"}, []string{"merging"}},
		{"cherry-picking", feat, State{Operation: "cherry-pick"}, []string{"cherry-picking"}},
		{"reverting", feat, State{Operation: "revert"}, []string{"reverting"}},
		{"main is never merged", Worktree{Branch: "main", Main: true}, State{Integration: CommitsMerged}, nil},
		{"detached is never merged", Worktree{Detached: true}, State{Integration: ContentIntegrated}, nil},
	} {
		if got := StateWords(tc.w, tc.s); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}
