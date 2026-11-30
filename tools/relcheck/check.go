package main

import (
	"fmt"
	"strings"
)

// Facts are what CheckPR needs from the repository besides branch and title.
type Facts struct {
	Published        []Version // versions already published on main
	ChangeExists     bool      // ChangeBranch: openspec/changes/<change>/ exists, archived or not
	ChangelogSection bool      // ReleaseBranch: CHANGELOG.md has a non-empty "## [X.Y.0]" section
}

// CheckPR validates a pull request that merges into the target branch,
// against ADR 0002 and ADR 0004. It returns the version the merge publishes
// (nil if none), or every violation found.
func CheckPR(b Branch, t Title, into Target, f Facts) (*Version, []error) {
	var errs []error
	fail := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }

	switch b.Kind {
	case ChangeBranch:
		if t.Scope != b.Change {
			fail("scope %q must be the change name %q", t.Scope, b.Change)
		}
		if !f.ChangeExists {
			fail("openspec/changes/%s/ does not exist, archived or not", b.Change)
		}
	case FixBranch:
		if t.Type != "fix" {
			fail("a fix/ branch needs type fix, not %q", t.Type)
		}
	case ReleaseBranch:
		if t.Type != "chore" || t.Scope != "release" {
			fail("a release/ branch needs chore(release), not %s(%s)", t.Type, t.Scope)
		}
		if !f.ChangelogSection {
			fail("CHANGELOG.md has no \"## [%s]\" section with release notes", strings.TrimPrefix(b.Release.String(), "v"))
		}
	case PlainBranch:
		if t.Type != b.Prefix {
			fail("a %s/ branch needs type %s, not %q", b.Prefix, b.Prefix, t.Type)
		}
	}

	// Where each branch may merge. A change merges into its milestone branch;
	// release/ and dependabot/ only into main.
	switch {
	case b.Kind == ChangeBranch && into == Main:
		if n, err := MilestoneOf(b.Minor); err == nil {
			fail("a v%s/ branch merges into the milestone branch m%d/<slug>, not main", b.Minor, n)
		} else {
			errs = append(errs, err)
		}
	case b.Kind == ChangeBranch && into.Minor() != b.Minor:
		fail("a v%s/ branch cannot merge into %s, the branch of %s", b.Minor, into, into.Minor())
	case (b.Kind == ReleaseBranch || b.Kind == DependabotBranch) && into != Main:
		fail("this branch merges into main, not %s", into)
	}

	publishes := into == Main && b.Publishes()
	switch {
	case into != Main && t.Version != nil:
		fail("merging into %s publishes nothing; remove the version suffix [%s]", into, t.Version)
	case !publishes && t.Version != nil:
		fail("this branch does not publish; remove the version suffix [%s]", t.Version)
	case publishes && t.Version == nil:
		fail("this branch publishes; end the title with \" [%s]\"", suggestion(b, f.Published))
	case publishes:
		v := *t.Version
		switch b.Kind {
		case FixBranch:
			if !v.IsAlpha() {
				fail("a fix/ branch publishes an alpha, not %s", v)
			}
		case ReleaseBranch:
			if v != b.Release {
				fail("release/%s publishes %s, not %s", b.Release, b.Release, v)
			}
		}
		if err := NextCheck(v, f.Published); err != nil {
			errs = append(errs, err)
		}
	}

	if len(errs) > 0 {
		return nil, errs
	}
	return t.Version, nil
}

// suggestion is the version a publishing branch should put in its title.
func suggestion(b Branch, published []Version) string {
	if b.Kind == ReleaseBranch {
		return b.Release.String()
	}
	if v, err := NextAlpha(published); err == nil {
		return v.String()
	}
	return "vX.Y.0-alpha.N"
}
