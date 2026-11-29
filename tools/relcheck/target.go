package main

import (
	"fmt"
	"regexp"
	"strconv"
)

// Target is the branch a pull request merges into: main, or the milestone
// branch mN that collects the changes of milestone N until it closes (ADR
// 0004).
type Target struct {
	Milestone int // 0 for main; N for mN
}

// Main is the default branch, the only one that publishes.
var Main = Target{}

var milestoneBranchRE = regexp.MustCompile(`^m([1-9][0-9]*)$`)

// ParseTarget parses "main" or "mN", where N is a milestone in Milestones.
func ParseTarget(s string) (Target, error) {
	if s == "main" {
		return Main, nil
	}
	m := milestoneBranchRE.FindStringSubmatch(s)
	if m == nil {
		return Target{}, fmt.Errorf("base branch %q: a pull request merges into main or a milestone branch mN (see CONTRIBUTING.md)", s)
	}
	n, _ := strconv.Atoi(m[1])
	if n > len(Milestones) {
		return Target{}, fmt.Errorf("base branch %q: M%d is not in the milestone table; extend Milestones and ADR 0002", s, n)
	}
	return Target{Milestone: n}, nil
}

func (t Target) String() string {
	if t == Main {
		return "main"
	}
	return fmt.Sprintf("m%d", t.Milestone)
}

// Minor is the minor the milestone of a milestone branch ships as.
func (t Target) Minor() Minor { return Milestones[t.Milestone-1] }

// MilestoneTarget returns the milestone branch whose milestone ships as m.
func MilestoneTarget(m Minor) (Target, error) {
	for i, ms := range Milestones {
		if ms == m {
			return Target{Milestone: i + 1}, nil
		}
	}
	return Target{}, fmt.Errorf("%s is not the minor of a milestone in the table (ADR 0002)", m)
}

// DefaultTarget is where a branch merges when the caller does not say: a
// change branch into its milestone branch, everything else into main.
func DefaultTarget(b Branch) (Target, error) {
	if b.Kind == ChangeBranch {
		return MilestoneTarget(b.Minor)
	}
	return Main, nil
}
