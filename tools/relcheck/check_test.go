package main

import (
	"strings"
	"testing"
)

// checkPR checks a pull request from branch into into ("main" or "mN/<slug>").
func checkPR(t *testing.T, branch, title, into string, f Facts) (*Version, []error) {
	t.Helper()
	b, err := ParseBranch(branch)
	if err != nil {
		t.Fatal(err)
	}
	ti, err := ParseTitle(title)
	if err != nil {
		t.Fatal(err)
	}
	target, err := ParseTarget(into)
	if err != nil {
		t.Fatal(err)
	}
	return CheckPR(b, ti, target, f)
}

func TestCheckPRValid(t *testing.T) {
	alpha1 := mustVersions(t, "v0.1.0-alpha.1")
	alpha2 := mustVersions(t, "v0.4.0-alpha.1", "v0.4.0-alpha.2")
	cases := []struct {
		branch, title, into string
		facts               Facts
		publishes           string // empty means nothing
	}{
		{"v0.4/branch-state", "feat(branch-state): add wt mark and wt var", "m4/session-state",
			Facts{ChangeExists: true, Published: alpha2}, ""},
		{"v1.0/doctor", "feat(doctor): add wt doctor", "m5/sessions",
			Facts{ChangeExists: true}, ""},
		{"fix/mark-width", "fix(list): measure the marker width", "m4/session-state",
			Facts{Published: alpha2}, ""},
		{"docs/picker-notes", "docs(picker): note the filter keys", "m4/session-state",
			Facts{}, ""},
		{"fix/list-sort-order", "fix(list): sort names case-insensitively [v0.1.0-alpha.2]", "main",
			Facts{Published: alpha1}, "v0.1.0-alpha.2"},
		{"release/v0.1.0", "chore(release): close M1 [v0.1.0]", "main",
			Facts{Published: alpha1, ChangelogSection: true}, "v0.1.0"},
		// A milestone whose changes all went through its branch has no alpha.
		{"release/v1.0.0", "chore(release): close M5 [v1.0.0]", "main",
			Facts{Published: mustVersions(t, "v0.4.0-alpha.1", "v0.4.0"), ChangelogSection: true}, "v1.0.0"},
		{"ci/release-conventions", "ci(release): add branch, title and release conventions", "main",
			Facts{}, ""},
		{"dependabot/go_modules/golang.org/x/sys-0.49.0", "chore(deps): bump golang.org/x/sys from 0.48.0 to 0.49.0", "main",
			Facts{Published: alpha1}, ""},
	}
	for _, c := range cases {
		v, errs := checkPR(t, c.branch, c.title, c.into, c.facts)
		if len(errs) > 0 {
			t.Errorf("%s / %s: unexpected errors %v", c.branch, c.title, errs)
			continue
		}
		got := ""
		if v != nil {
			got = v.String()
		}
		if got != c.publishes {
			t.Errorf("%s: publishes %q, want %q", c.branch, got, c.publishes)
		}
	}
}

func TestCheckPRInvalid(t *testing.T) {
	alpha1 := mustVersions(t, "v0.1.0-alpha.1")
	cases := []struct {
		branch, title, into string
		facts               Facts
		want                string
	}{
		{"v0.1/walking-skeleton", "feat(list): add wt list", "m1/walking-skeleton",
			Facts{ChangeExists: true}, `must be the change name "walking-skeleton"`},
		{"v0.1/walking-skeleton", "feat(walking-skeleton): add wt list", "m1/walking-skeleton",
			Facts{}, "does not exist, archived or not"},
		{"v0.4/branch-state", "feat(branch-state): add wt mark [v0.4.0-alpha.3]", "m4/session-state",
			Facts{ChangeExists: true}, "merging into m4/session-state publishes nothing; remove the version suffix [v0.4.0-alpha.3]"},
		{"v0.4/branch-state", "feat(branch-state): add wt mark", "main",
			Facts{ChangeExists: true}, "a v0.4/ branch merges into the milestone branch m4/<slug>, not main"},
		{"v0.4/branch-state", "feat(branch-state): add wt mark", "m5/sessions",
			Facts{ChangeExists: true}, "a v0.4/ branch cannot merge into m5/sessions, the branch of 1.0"},
		{"fix/list-sort-order", "fix(list): sort names [v0.4.0-alpha.3]", "m4/session-state",
			Facts{Published: alpha1}, "merging into m4/session-state publishes nothing"},
		{"release/v0.4.0", "chore(release): close M4 [v0.4.0]", "m4/session-state",
			Facts{ChangelogSection: true}, "this branch merges into main, not m4/session-state"},
		{"dependabot/github_actions/actions/checkout-7", "chore(ci): bump actions/checkout", "m4/session-state",
			Facts{}, "this branch merges into main, not m4/session-state"},
		{"fix/list-sort-order", "fix(list): sort names", "main",
			Facts{Published: alpha1}, `end the title with " [v0.1.0-alpha.2]"`},
		// Two PRs took the same alpha; the second must update its title.
		{"fix/list-sort-order", "fix(list): sort names [v0.1.0-alpha.1]", "main",
			Facts{Published: alpha1}, "already published"},
		{"fix/list-sort-order", "feat(list): sort names [v0.1.0-alpha.2]", "main",
			Facts{Published: alpha1}, "needs type fix"},
		{"fix/list-sort-order", "fix(list): sort names [v0.1.0]", "main",
			Facts{Published: alpha1}, "publishes an alpha, not v0.1.0"},
		{"release/v0.1.0", "chore(release): close M1 [v0.1.0]", "main",
			Facts{Published: alpha1}, `no "## [0.1.0]" section`},
		{"release/v0.2.0", "chore(release): close M2 [v0.2.0]", "main",
			Facts{Published: alpha1, ChangelogSection: true}, "open minor is 0.1"},
		{"release/v0.1.0", "feat(release): close M1 [v0.1.0]", "main",
			Facts{Published: alpha1, ChangelogSection: true}, "needs chore(release)"},
		{"ci/release-conventions", "ci(release): add conventions [v0.1.0-alpha.1]", "main",
			Facts{}, "does not publish; remove the version suffix"},
		{"ci/release-conventions", "docs(release): add conventions", "main",
			Facts{}, "needs type ci"},
		{"dependabot/github_actions/actions/checkout-7", "chore(ci): bump actions/checkout [v0.1.0-alpha.2]", "main",
			Facts{Published: alpha1}, "does not publish"},
	}
	for _, c := range cases {
		v, errs := checkPR(t, c.branch, c.title, c.into, c.facts)
		if v != nil {
			t.Errorf("%s / %s: publishes %s despite errors", c.branch, c.title, v)
		}
		var msgs []string
		for _, e := range errs {
			msgs = append(msgs, e.Error())
		}
		if all := strings.Join(msgs, "\n"); !strings.Contains(all, c.want) {
			t.Errorf("%s / %s -> %s: errors %q, want one containing %q", c.branch, c.title, c.into, all, c.want)
		}
	}
}

func TestCheckPRReportsEveryViolation(t *testing.T) {
	_, errs := checkPR(t, "v0.1/walking-skeleton", "docs(list): add wt list [v0.1.0-alpha.1]", "main", Facts{})
	if len(errs) != 4 { // wrong scope, missing change, wrong target, version suffix
		t.Errorf("got %d errors, want 3: %v", len(errs), errs)
	}
}
