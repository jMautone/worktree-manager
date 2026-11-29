package main

import (
	"strings"
	"testing"
)

func TestParseTarget(t *testing.T) {
	cases := map[string]Target{"main": Main, "m1": {Milestone: 1}, "m4": {Milestone: 4}, "m6": {Milestone: 6}}
	for in, want := range cases {
		got, err := ParseTarget(in)
		if err != nil || got != want || got.String() != in {
			t.Errorf("ParseTarget(%q) = %+v, %v; want %+v", in, got, err, want)
		}
	}
	if got := (Target{Milestone: 5}).Minor(); got != (Minor{1, 0}) {
		t.Errorf("m5 ships %s, want 1.0", got)
	}
}

func TestParseTargetErrors(t *testing.T) {
	cases := map[string]string{
		"develop":           "merges into main or a milestone branch mN",
		"m0":                "merges into main or a milestone branch mN",
		"m04":               "merges into main or a milestone branch mN",
		"v0.4/branch-state": "merges into main or a milestone branch mN",
		"m9":                "M9 is not in the milestone table",
	}
	for in, want := range cases {
		if _, err := ParseTarget(in); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("ParseTarget(%q) = %v, want error containing %q", in, err, want)
		}
	}
}

func TestDefaultTarget(t *testing.T) {
	cases := map[string]string{
		"v0.4/branch-state":   "m4",
		"v1.0/doctor":         "m5",
		"fix/list-sort-order": "main",
		"release/v0.4.0":      "main",
		"docs/contributing":   "main",
	}
	for branch, want := range cases {
		b, err := ParseBranch(branch)
		if err != nil {
			t.Fatal(err)
		}
		got, err := DefaultTarget(b)
		if err != nil || got.String() != want {
			t.Errorf("DefaultTarget(%s) = %v, %v; want %s", branch, got, err, want)
		}
	}
	b, _ := ParseBranch("v0.9/old")
	if _, err := DefaultTarget(b); err == nil || !strings.Contains(err.Error(), "0.9 is not the minor of a milestone") {
		t.Errorf("DefaultTarget(v0.9/old) = %v, want an error", err)
	}
}
