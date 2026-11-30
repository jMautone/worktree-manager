package main

import (
	"fmt"
	"regexp"
	"strconv"
)

// Target is the branch a pull request merges into: main, or the milestone
// branch mN/<slug> that collects the changes of milestone N until it closes
// (ADR 0004).
type Target struct {
	Milestone int    // 0 for main; N for mN/<slug>
	Slug      string // the milestone branch's slug, such as session-state
}

// Main is the default branch, the only one that publishes.
var Main = Target{}

var milestoneBranchRE = regexp.MustCompile(`^m([1-9][0-9]*)/([a-z0-9]+(?:-[a-z0-9]+)*)$`)

// ParseTarget parses "main" or "mN/<slug>", where N is a milestone in
// Milestones and <slug> is kebab-case.
func ParseTarget(s string) (Target, error) {
	if s == "main" {
		return Main, nil
	}
	m := milestoneBranchRE.FindStringSubmatch(s)
	if m == nil {
		return Target{}, fmt.Errorf("base branch %q: a pull request merges into main or a milestone branch mN/<slug> (see CONTRIBUTING.md)", s)
	}
	n, _ := strconv.Atoi(m[1])
	if n > len(Milestones) {
		return Target{}, fmt.Errorf("base branch %q: M%d is not in the milestone table; extend Milestones and ADR 0002", s, n)
	}
	return Target{Milestone: n, Slug: m[2]}, nil
}

func (t Target) String() string {
	if t == Main {
		return "main"
	}
	return fmt.Sprintf("m%d/%s", t.Milestone, t.Slug)
}

// Minor is the minor the milestone of a milestone branch ships as.
func (t Target) Minor() Minor { return Milestones[t.Milestone-1] }

// MilestoneOf returns N, the milestone that ships as m: the changes of a
// vX.Y/ branch merge into mN/<slug>.
func MilestoneOf(m Minor) (int, error) {
	for i, ms := range Milestones {
		if ms == m {
			return i + 1, nil
		}
	}
	return 0, fmt.Errorf("%s is not the minor of a milestone in the table (ADR 0002)", m)
}

// DefaultTarget is where a branch merges when the caller does not say: a
// change branch into the milestone branch of its milestone, among the
// branches the repository has, and everything else into main. branches are
// the names of the repository's branches.
func DefaultTarget(b Branch, branches []string) (Target, error) {
	if b.Kind != ChangeBranch {
		return Main, nil
	}
	n, err := MilestoneOf(b.Minor)
	if err != nil {
		return Target{}, err
	}
	var found []Target
	for _, name := range branches {
		if t, err := ParseTarget(name); err == nil && t.Milestone == n {
			found = append(found, t)
		}
	}
	switch len(found) {
	case 0:
		return Target{}, fmt.Errorf("no milestone branch m%d/<slug> exists for v%s/; create it from main (see CONTRIBUTING.md)", n, b.Minor)
	case 1:
		return found[0], nil
	}
	return Target{}, fmt.Errorf("%d milestone branches m%d/<slug> exist; pass --into with the one this pull request merges into", len(found), n)
}
