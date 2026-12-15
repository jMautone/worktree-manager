// Package statusline decides the line that wt statusline prints: the
// default line, the variables of --format, how a rendered line is cleaned,
// and the --timeout budget. It reads nothing: the command fills Parts.
package statusline

import (
	"errors"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/jMautone/worktree-manager/internal/hook"
	"github.com/jMautone/worktree-manager/internal/session"
	"github.com/jMautone/worktree-manager/internal/template"
)

// Parts is what the line can show, already as text, the texts of the
// columns of wt list included: what does not apply, or was not read, is "".
type Parts struct {
	Repo   string // the last component of the main worktree's path
	Name   string // the worktree's NAME
	Branch string // the branch; "" when detached or bare
	// BranchColumn is the BRANCH column: the branch, (detached) or (bare).
	BranchColumn   string
	Head           string // the first 7 characters of HEAD
	Path           string
	Marker         string
	LooseEnd       string // the text of the shown loose end
	Vars           map[string]string
	Changes        string // CHANGES
	Base           string // the base's name
	BaseCounts     string // BASE, = included
	Upstream       string // the upstream's name
	UpstreamCounts string // UPSTREAM, = and gone included
	Age            string // AGE
	State          string // STATE
	Subject        string
}

// DefaultTimeout is the budget without --timeout.
const DefaultTimeout = 500 * time.Millisecond

// Partial is what ends a line when the budget ran out before every part
// was read.
const Partial = "…"

// Default is the line without --format: the branch, the marker, the
// changes, the base and the upstream unless they are even, and the state,
// leaving out what is empty.
func Default(p Parts) string {
	var parts []string
	for _, s := range []string{p.BranchColumn, p.Marker, p.Changes, uneven(p.BaseCounts), uneven(p.UpstreamCounts), p.State} {
		if s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, " ")
}

func uneven(counts string) string {
	if counts == "=" {
		return ""
	}
	return counts
}

// names are the variables of --format other than {var.<key>}, in the
// order the help lists them.
var names = []string{"repo", "name", "branch", "head", "path", "marker", "loose_end", "changes", "base", "base_counts", "upstream", "upstream_counts", "age", "state", "subject"}

// Vars are the variables --format may use.
var Vars = template.Vars{
	Names:    names,
	Prefixes: map[string]func(string) error{hook.VarPrefix: session.ValidKey},
}

// Values are the values of Vars for p.
func Values(p Parts) map[string]string {
	v := map[string]string{
		"repo":            p.Repo,
		"name":            p.Name,
		"branch":          p.Branch,
		"head":            p.Head,
		"path":            p.Path,
		"marker":          p.Marker,
		"loose_end":       p.LooseEnd,
		"changes":         p.Changes,
		"base":            p.Base,
		"base_counts":     p.BaseCounts,
		"upstream":        p.Upstream,
		"upstream_counts": p.UpstreamCounts,
		"age":             p.Age,
		"state":           p.State,
		"subject":         p.Subject,
	}
	for k, val := range p.Vars {
		v[hook.VarPrefix+k] = val
	}
	return v
}

// Clean cleans a line rendered from a template: every run of spaces
// becomes one, and the spaces at both ends go.
func Clean(line string) string {
	var b strings.Builder
	space := false
	for _, r := range line {
		if r == ' ' {
			space = true
			continue
		}
		if space && b.Len() > 0 {
			b.WriteByte(' ')
		}
		space = false
		b.WriteRune(r)
	}
	return b.String()
}

// Finish ends a line whose reads did not all end in time with " …", or
// makes it "…" when it is empty; otherwise it returns the line as is.
func Finish(line string, partial bool) string {
	switch {
	case !partial:
		return line
	case line == "":
		return Partial
	}
	return line + " " + Partial
}

// ErrTimeout is the reason a --timeout is rejected.
var ErrTimeout = errors.New("a positive whole number followed by ms or s, such as 500ms or 2s")

// ParseTimeout reads a --timeout: a positive whole number followed by ms
// or s.
func ParseTimeout(s string) (time.Duration, error) {
	unit := time.Second
	digits, ok := strings.CutSuffix(s, "ms")
	if ok {
		unit = time.Millisecond
	} else if digits, ok = strings.CutSuffix(s, "s"); !ok {
		return 0, ErrTimeout
	}
	if digits == "" || strings.Trim(digits, "0123456789") != "" {
		return 0, ErrTimeout
	}
	n, err := strconv.ParseInt(digits, 10, 64)
	if err != nil || n <= 0 || n > math.MaxInt64/int64(unit) {
		return 0, ErrTimeout
	}
	return time.Duration(n) * unit, nil
}
