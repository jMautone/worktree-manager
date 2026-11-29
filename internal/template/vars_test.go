package template_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/jMautone/worktree-manager/internal/template"
)

func TestParseVars(t *testing.T) {
	key := func(k string) error {
		if k == "" || strings.ToLower(k) != k {
			return errors.New("bad key")
		}
		return nil
	}
	vars := template.Vars{Names: []string{"name", "marker"}, Prefixes: map[string]func(string) error{"var.": key}}

	tmpl, err := template.ParseVars("{name}:{marker}:{var.ticket}:{ var.ticket | lower }:{var.none}", vars)
	if err != nil {
		t.Fatal(err)
	}
	got := tmpl.Render(map[string]string{"name": "feat", "marker": "🤖", "var.ticket": "ABC"})
	if want := "feat:🤖:ABC:abc:"; got != want {
		t.Errorf("Render = %q, want %q", got, want)
	}

	for _, tc := range []struct{ src, part string }{
		{"{var.Ticket}", "var.Ticket"},
		{"{var.}", "var."},
		{"{nope}", "nope"},
	} {
		_, err := template.ParseVars(tc.src, vars)
		var se *template.SyntaxError
		if !errors.As(err, &se) || se.Part != tc.part || !strings.Contains(se.Msg, tc.part) {
			t.Errorf("%s: err = %v, want a SyntaxError naming %q", tc.src, err, tc.part)
		}
	}
	_, err = template.ParseVars("{nope}", vars)
	if !strings.Contains(err.Error(), "var.<key>") {
		t.Errorf("unknown variable message does not list the prefix: %v", err)
	}

	// worktree_path knows no families.
	if _, err := template.Parse("{var.x}", template.WorktreePathVars); err == nil {
		t.Error("worktree_path accepts {var.x}")
	}
}
