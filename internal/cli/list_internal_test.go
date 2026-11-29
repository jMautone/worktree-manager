package cli

import (
	"fmt"
	"testing"
	"time"

	"github.com/jMautone/worktree-manager/internal/worktree"
)

// column returns the cell under header in row i of rows.
func column(t *testing.T, rows [][]cell, i int, header string) string {
	t.Helper()
	for c, h := range rows[0] {
		if h.text == header {
			return rows[i][c].text
		}
	}
	t.Fatalf("no column %s", header)
	return ""
}

// git never reports a locked worktree as prunable (prune skips locked ones),
// so the combined state cannot be produced through a real repository.
func TestListRowsLockedAndPrunable(t *testing.T) {
	rows := listRows([]worktree.Worktree{{Name: "x", Path: "/x", Head: "0123456789", Locked: true, Prunable: true}}, nil, nil, false, time.Now())
	if got := column(t, rows, 1, "STATE"); got != "locked,prunable" {
		t.Errorf("STATE = %q, want locked,prunable", got)
	}
}

func TestListRowsState(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	ws := []worktree.Worktree{{Name: "feat", Branch: "feat", Path: "/feat", Head: "0123456789", Locked: true}}
	states := []worktree.State{{
		Changes:     &worktree.Changes{Staged: 1, Modified: 2, Untracked: 3},
		Base:        "origin/main",
		BaseCounts:  &worktree.Counts{Ahead: 3, Behind: 1},
		Upstream:    &worktree.Upstream{Name: "origin/feat", Counts: worktree.Counts{Ahead: 1}},
		CommitTime:  now.Add(-3*time.Hour - 50*time.Minute),
		Subject:     "add login",
		Operation:   "rebase",
		Integration: worktree.ContentIntegrated,
		Diff:        &worktree.Diff{Added: 12, Deleted: 3},
	}}
	rows := listRows(ws, states, nil, true, now)
	for header, want := range map[string]string{
		"CHANGES":  "+1 ~2 ?3",
		"BASE":     "↑3 ↓1",
		"UPSTREAM": "⇡1",
		"DIFF":     "+12 -3",
		"HEAD":     "0123456",
		"AGE":      "3h",
		"STATE":    "locked,rebasing,integrated",
		"SUBJECT":  "add login",
	} {
		if got := column(t, rows, 1, header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
	var headers []string
	for _, h := range rows[0][1:] {
		headers = append(headers, h.text)
	}
	if got := fmt.Sprint(headers); got != "[NAME BRANCH MARK CHANGES BASE UPSTREAM DIFF HEAD AGE STATE PATH SUBJECT]" {
		t.Errorf("headers with --full: %s", got)
	}
}
