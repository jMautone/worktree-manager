package main

import (
	"strings"
	"testing"
)

func TestParseTarget(t *testing.T) {
	cases := map[string]Target{
		"main":                Main,
		"m1/walking-skeleton": {Milestone: 1, Slug: "walking-skeleton"},
		"m4/session-state":    {Milestone: 4, Slug: "session-state"},
		"m6/orchestration":    {Milestone: 6, Slug: "orchestration"},
		"m7/product":          {Milestone: 7, Slug: "product"},
	}
	for in, want := range cases {
		got, err := ParseTarget(in)
		if err != nil || got != want || got.String() != in {
			t.Errorf("ParseTarget(%q) = %+v, %v; want %+v", in, got, err, want)
		}
	}
	if got := (Target{Milestone: 5, Slug: "sessions"}).Minor(); got != (Minor{1, 0}) {
		t.Errorf("m5 ships %s, want 1.0", got)
	}
	if got := (Target{Milestone: 7, Slug: "product"}).Minor(); got != (Minor{1, 2}) {
		t.Errorf("m7 ships %s, want 1.2", got)
	}
}

func TestParseTargetErrors(t *testing.T) {
	cases := map[string]string{
		"develop":           "merges into main or a milestone branch mN/<slug>",
		"m4":                "merges into main or a milestone branch mN/<slug>",
		"m0/x":              "merges into main or a milestone branch mN/<slug>",
		"m04/x":             "merges into main or a milestone branch mN/<slug>",
		"m4/Session":        "merges into main or a milestone branch mN/<slug>",
		"m4/a/b":            "merges into main or a milestone branch mN/<slug>",
		"v0.4/branch-state": "merges into main or a milestone branch mN/<slug>",
		"m8/later":          "M8 is not in the milestone table",
		"m9/later":          "M9 is not in the milestone table",
	}
	for in, want := range cases {
		if _, err := ParseTarget(in); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("ParseTarget(%q) = %v, want error containing %q", in, err, want)
		}
	}
}

func TestDefaultTarget(t *testing.T) {
	branches := []string{"main", "HEAD", "m4/session-state", "m5/sessions", "v0.4/picker", "m4"}
	cases := map[string]string{
		"v0.4/picker":         "m4/session-state",
		"v1.0/doctor":         "m5/sessions",
		"fix/list-sort-order": "main",
		"release/v0.4.0":      "main",
		"docs/contributing":   "main",
	}
	for branch, want := range cases {
		b, err := ParseBranch(branch)
		if err != nil {
			t.Fatal(err)
		}
		got, err := DefaultTarget(b, branches)
		if err != nil || got.String() != want {
			t.Errorf("DefaultTarget(%s) = %v, %v; want %s", branch, got, err, want)
		}
	}

	errCases := []struct {
		branch   string
		branches []string
		want     string
	}{
		{"v0.9/old", branches, "0.9 is not the minor of a milestone"},
		{"v1.1/mcp", branches, "no milestone branch m6/<slug> exists for v1.1/"},
		{"v1.2/forge", branches, "no milestone branch m7/<slug> exists for v1.2/"},
		{"v1.3/later", branches, "1.3 is not the minor of a milestone"},
		{"v0.4/picker", []string{"m4/session-state", "m4/other"}, "2 milestone branches m4/<slug> exist; pass --into"},
	}
	for _, c := range errCases {
		b, _ := ParseBranch(c.branch)
		if _, err := DefaultTarget(b, c.branches); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("DefaultTarget(%s, %v) = %v, want error containing %q", c.branch, c.branches, err, c.want)
		}
	}
}
