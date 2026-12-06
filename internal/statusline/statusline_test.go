package statusline_test

import (
	"errors"
	"maps"
	"testing"
	"time"

	"github.com/jMautone/worktree-manager/internal/statusline"
	"github.com/jMautone/worktree-manager/internal/template"
)

func TestDefault(t *testing.T) {
	tests := []struct {
		name string
		p    statusline.Parts
		want string
	}{
		{"busy worktree", statusline.Parts{BranchColumn: "feat", Marker: "🤖 refactor", Changes: "+1 ~2", BaseCounts: "↑3 ↓1", UpstreamCounts: "⇡1"}, "feat 🤖 refactor +1 ~2 ↑3 ↓1 ⇡1"},
		{"detached", statusline.Parts{BranchColumn: "(detached)", BaseCounts: "↑1"}, "(detached) ↑1"},
		{"bare", statusline.Parts{BranchColumn: "(bare)"}, "(bare)"},
		{"gone and rebasing in order", statusline.Parts{BranchColumn: "feat", Changes: "!1", UpstreamCounts: "gone", State: "rebasing"}, "feat !1 gone rebasing"},
		{"even base and upstream left out", statusline.Parts{BranchColumn: "feat", BaseCounts: "=", UpstreamCounts: "="}, "feat"},
		{"locked", statusline.Parts{BranchColumn: "feat", State: "locked,rebasing"}, "feat locked,rebasing"},
		{"nothing", statusline.Parts{}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := statusline.Default(tt.p); got != tt.want {
				t.Errorf("Default = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestClean(t *testing.T) {
	tests := map[string]string{
		"feat  =":       "feat =",
		"  feat   ~1  ": "feat ~1",
		"[]":            "[]",
		"a\tb":          "a\tb",
		"   ":           "",
		"":              "",
		"🤖  refactor ":  "🤖 refactor",
	}
	for line, want := range tests {
		if got := statusline.Clean(line); got != want {
			t.Errorf("Clean(%q) = %q, want %q", line, got, want)
		}
	}
}

func TestFinish(t *testing.T) {
	tests := []struct {
		line    string
		partial bool
		want    string
	}{
		{"feat ↑3", true, "feat ↑3 …"},
		{"", true, "…"},
		{"feat", false, "feat"},
		{"", false, ""},
	}
	for _, tt := range tests {
		if got := statusline.Finish(tt.line, tt.partial); got != tt.want {
			t.Errorf("Finish(%q, %v) = %q, want %q", tt.line, tt.partial, got, tt.want)
		}
	}
}

func TestValues(t *testing.T) {
	p := statusline.Parts{
		Repo: "api", Name: "feat", Branch: "jm/feat", BranchColumn: "jm/feat", Head: "abc1234", Path: "/src/api.worktrees/feat",
		Marker: "💬", LooseEnd: "¿Sigo?", Vars: map[string]string{"ticket": "ABC-123"}, Changes: "?1", Base: "origin/main", BaseCounts: "=",
		Upstream: "origin/feat", UpstreamCounts: "=", Age: "3h", State: "locked", Subject: "add login",
	}
	want := map[string]string{
		"repo": "api", "name": "feat", "branch": "jm/feat", "head": "abc1234", "path": "/src/api.worktrees/feat",
		"marker": "💬", "loose_end": "¿Sigo?", "var.ticket": "ABC-123", "changes": "?1", "base": "origin/main", "base_counts": "=",
		"upstream": "origin/feat", "upstream_counts": "=", "age": "3h", "state": "locked", "subject": "add login",
	}
	if got := statusline.Values(p); !maps.Equal(got, want) {
		t.Errorf("Values =\n%v\nwant\n%v", got, want)
	}

	// Every variable of the spec parses, and renders its value.
	for name, value := range want {
		tpl, err := template.ParseVars("{"+name+"}", statusline.Vars)
		if err != nil {
			t.Errorf("{%s}: %v", name, err)
			continue
		}
		if got := tpl.Render(statusline.Values(p)); got != value {
			t.Errorf("{%s} = %q, want %q", name, got, value)
		}
	}

	// A variable that is not set renders empty.
	tpl, err := template.ParseVars("[{var.owner}]", statusline.Vars)
	if err != nil {
		t.Fatal(err)
	}
	if got := tpl.Render(statusline.Values(p)); got != "[]" {
		t.Errorf("unset variable = %q, want []", got)
	}
}

func TestVarsRejected(t *testing.T) {
	for _, src := range []string{"{nope}", "{var.Ticket}", "{target}", "{name", "{name|upper}"} {
		_, err := template.ParseVars(src, statusline.Vars)
		var syntax *template.SyntaxError
		if !errors.As(err, &syntax) {
			t.Errorf("%s: err = %v, want a SyntaxError", src, err)
		}
	}
}

func TestParseTimeout(t *testing.T) {
	valid := map[string]time.Duration{"500ms": 500 * time.Millisecond, "2s": 2 * time.Second, "1500ms": 1500 * time.Millisecond, "1ms": time.Millisecond}
	for s, want := range valid {
		got, err := statusline.ParseTimeout(s)
		if err != nil || got != want {
			t.Errorf("ParseTimeout(%q) = %v, %v; want %v", s, got, err, want)
		}
	}
	for _, s := range []string{"2", "0ms", "0s", "-1s", "+1s", "1.5s", "1m", "", "ms", "s", " 1s", "99999999999999999999s", "9999999999999s"} {
		if _, err := statusline.ParseTimeout(s); err == nil {
			t.Errorf("ParseTimeout(%q) accepted", s)
		}
	}
}
