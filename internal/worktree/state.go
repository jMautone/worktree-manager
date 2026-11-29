package worktree

import (
	"fmt"
	"strings"
	"time"

	"github.com/jMautone/worktree-manager/internal/session"
)

// Changes counts the uncommitted changes of a worktree, as git status lists
// them. A file with staged and unstaged changes counts in both.
type Changes struct {
	Staged, Modified, Untracked, Conflicted int
}

// Counts are the commits on each side of a comparison: Ahead are the
// worktree's own, Behind those of the other side.
type Counts struct {
	Ahead, Behind int
}

// Upstream is the branch's upstream: its name, whether its reference is
// gone, and, when it is not, how far apart they are.
type Upstream struct {
	Name   string
	Gone   bool
	Counts Counts
}

// Integration says whether a branch is in the base: its commits (CommitsMerged) or
// only its changes (ContentIntegrated).
type Integration int

const (
	NotIntegrated Integration = iota
	CommitsMerged
	ContentIntegrated
)

// String is the word of the State column and of the JSON: "merged",
// "integrated", or "".
func (i Integration) String() string {
	switch i {
	case CommitsMerged:
		return "merged"
	case ContentIntegrated:
		return "integrated"
	}
	return ""
}

// State is what wt list reads about one worktree beyond git worktree list.
// A nil pointer or a zero value is a column left blank: the state does not
// apply or could not be read.
type State struct {
	Changes     *Changes
	Base        string // the base compared with; "" when there is none
	BaseCounts  *Counts
	Upstream    *Upstream
	CommitTime  time.Time // zero when unknown
	Subject     string
	Operation   string // "rebase", "merge", "cherry-pick", "revert" or ""
	Integration Integration
	Diff        *Diff // only with --full
	// Session is the worktree's record (the branch-state capability): its
	// marker and variables. nil when the record could not be read, or was
	// not read.
	Session *session.State
}

// Diff is the lines added and deleted by the branch's own commits.
type Diff struct {
	Added, Deleted int
}

// ChangesText is the CHANGES column: "+1 ~2 ?3 !1" without the zeros, ""
// for a clean worktree or one whose changes were not read.
func ChangesText(c *Changes) string {
	if c == nil {
		return ""
	}
	var parts []string
	for _, p := range []struct {
		sign string
		n    int
	}{{"+", c.Staged}, {"~", c.Modified}, {"?", c.Untracked}, {"!", c.Conflicted}} {
		if p.n > 0 {
			parts = append(parts, fmt.Sprintf("%s%d", p.sign, p.n))
		}
	}
	return strings.Join(parts, " ")
}

// CountsText is the BASE column with up and down "↑" and "↓", and the
// UPSTREAM one with "⇡" and "⇣": the counts that are not zero, "=" when
// both are, "" when there is nothing to compare.
func CountsText(c *Counts, up, down string) string {
	if c == nil {
		return ""
	}
	var parts []string
	if c.Ahead > 0 {
		parts = append(parts, fmt.Sprintf("%s%d", up, c.Ahead))
	}
	if c.Behind > 0 {
		parts = append(parts, fmt.Sprintf("%s%d", down, c.Behind))
	}
	if len(parts) == 0 {
		return "="
	}
	return strings.Join(parts, " ")
}

// BaseText is the BASE column.
func BaseText(c *Counts) string { return CountsText(c, "↑", "↓") }

// UpstreamText is the UPSTREAM column: "gone" when its reference no longer
// exists, its counts otherwise, "" without an upstream.
func UpstreamText(u *Upstream) string {
	switch {
	case u == nil:
		return ""
	case u.Gone:
		return "gone"
	}
	return CountsText(&u.Counts, "⇡", "⇣")
}

// DiffText is the DIFF column: "+12 -3", "" when there are no lines.
func DiffText(d *Diff) string {
	if d == nil || (d.Added == 0 && d.Deleted == 0) {
		return ""
	}
	return fmt.Sprintf("+%d -%d", d.Added, d.Deleted)
}

// Age is how long before now t was, rounded down: "now", "5m", "3h", "2d",
// "3w", "4mo", "1y". A zero t is "".
func Age(now, t time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := now.Sub(t)
	const day = 24 * time.Hour
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", d/time.Minute)
	case d < day:
		return fmt.Sprintf("%dh", d/time.Hour)
	case d < 14*day:
		return fmt.Sprintf("%dd", d/day)
	case d < 60*day:
		return fmt.Sprintf("%dw", d/(7*day))
	case d < 365*day:
		return fmt.Sprintf("%dmo", d/(30*day))
	}
	return fmt.Sprintf("%dy", d/(365*day))
}

// operationWords are the STATE words of an operation stopped in a worktree.
var operationWords = map[string]string{
	"rebase":      "rebasing",
	"merge":       "merging",
	"cherry-pick": "cherry-picking",
	"revert":      "reverting",
}

// StateWords is the STATE column, in its order: locked, prunable, the
// operation in progress, and merged or integrated, which the main worktree
// and a detached HEAD never show.
func StateWords(w Worktree, s State) []string {
	var words []string
	if w.Locked {
		words = append(words, "locked")
	}
	if w.Prunable {
		words = append(words, "prunable")
	}
	if op := operationWords[s.Operation]; op != "" {
		words = append(words, op)
	}
	if !w.Main && w.Branch != "" && s.Integration != NotIntegrated {
		words = append(words, s.Integration.String())
	}
	return words
}
