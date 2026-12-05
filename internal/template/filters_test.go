package template

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The table of the spec "hash_port filter".
func TestHashPort(t *testing.T) {
	for in, want := range map[string]string{
		"feat":      "15681",
		"main":      "13592",
		"feature/x": "12842",
		"":          "16261",
	} {
		if got := HashPort(in); got != want {
			t.Errorf("HashPort(%q) = %s, want %s", in, got, want)
		}
	}
}

// The table of the spec "codename filter".
func TestCodename(t *testing.T) {
	for _, tc := range []struct {
		in   string
		n    int
		want string
	}{
		{"feat", 1, "narwhal"},
		{"feat", 2, "pink-gorilla"},
		{"feat", 3, "pink-good-oyster"},
		{"main", 1, "bee"},
		{"main", 2, "brassy-ibis"},
		{"main", 3, "brassy-ideal-dunnock"},
		{"feature/x", 1, "cat"},
		{"feature/x", 2, "cosmic-kookaburra"},
		{"feature/x", 3, "cosmic-lively-cobra"},
	} {
		if got := Codename(tc.in, tc.n); got != tc.want {
			t.Errorf("Codename(%q, %d) = %s, want %s", tc.in, tc.n, got, tc.want)
		}
	}
}

// Eight words never repeat an adjective, whatever the digest.
func TestCodenameNeverRepeats(t *testing.T) {
	for _, in := range []string{"", "a", "feat", "main", "x/y/z", "café"} {
		words := strings.Split(Codename(in, CodenameMaxWords), "-")
		if len(words) != CodenameMaxWords {
			t.Fatalf("Codename(%q, 8) has %d words", in, len(words))
		}
		seen := map[string]bool{}
		for _, w := range words {
			if seen[w] {
				t.Errorf("Codename(%q, 8) repeats %q: %v", in, w, words)
			}
			seen[w] = true
		}
	}
}

// The lists are a contract: 256 unique lowercase words each, sorted, with
// no word in both, so that a codename needs no sanitize and never repeats a
// word.
func TestCodenameWords(t *testing.T) {
	word := regexp.MustCompile(`^[a-z]+$`)
	inAdjectives := map[string]bool{}
	for name, list := range map[string][256]string{"adjectives": adjectives, "nouns": nouns} {
		s := list[:]
		if !slices.IsSorted(s) {
			t.Errorf("%s are not sorted", name)
		}
		if len(slices.Compact(slices.Clone(s))) != 256 {
			t.Errorf("%s repeat a word", name)
		}
		for _, w := range s {
			if !word.MatchString(w) {
				t.Errorf("%s: %q is not lowercase ASCII letters", name, w)
			}
		}
	}
	for _, w := range adjectives {
		inAdjectives[w] = true
	}
	for _, w := range nouns {
		if inAdjectives[w] {
			t.Errorf("%q is both an adjective and a noun", w)
		}
	}
}

// Scenarios "Argument of a filter" and the filters through Parse.
func TestFiltersThroughParse(t *testing.T) {
	values := map[string]string{"branch": "feat", "repo_parent": "/src"}
	for _, tc := range []struct{ src, want string }{
		{"{repo_parent}/{ branch | codename( 1 ) }", "/src/narwhal"},
		{"{branch|codename}", "pink-gorilla"},
		{"{branch|codename(2)}", "pink-gorilla"},
		{"{branch|hash_port}", "15681"},
		{"{branch|codename|lower}", "pink-gorilla"},
	} {
		tmpl, err := Parse(tc.src, WorktreePathVars)
		if err != nil {
			t.Fatalf("Parse(%q): %v", tc.src, err)
		}
		if got := tmpl.Render(values); got != tc.want {
			t.Errorf("Render(%q) = %q, want %q", tc.src, got, tc.want)
		}
	}
}

func TestUnknownFilterListsTheFilters(t *testing.T) {
	_, err := Parse("{name|upper}", WorktreePathVars)
	if err == nil || !strings.Contains(err.Error(), "codename, hash_port, lower, sanitize") {
		t.Errorf("err = %v, want the list of filters", err)
	}
}

func TestRenderLists(t *testing.T) {
	vars := Vars{Names: []string{"args", "branch"}}
	join := func(ws []string) string { return "<" + strings.Join(ws, "|") + ">" }
	for _, tc := range []struct {
		src  string
		args []string
		want string
	}{
		{"echo {args}", []string{"A", "b c"}, "echo <A|b c>"},
		{"echo {args|lower}", []string{"A", "B"}, "echo <a|b>"},
		{"echo {args}", nil, "echo <>"},
		{"{args} {args}", []string{"x"}, "<x> <x>"},
		{"{branch} {args}", []string{"x"}, "feat <x>"},
	} {
		tmpl, err := ParseVars(tc.src, vars)
		if err != nil {
			t.Fatal(err)
		}
		got := tmpl.RenderLists(map[string]string{"branch": "feat", "args": "ignored"}, map[string][]string{"args": tc.args}, join)
		if got != tc.want {
			t.Errorf("RenderLists(%q, %q) = %q, want %q", tc.src, tc.args, got, tc.want)
		}
	}
	// Render without lists is unchanged.
	tmpl, _ := ParseVars("{branch}-{args}", vars)
	if got := tmpl.Render(map[string]string{"branch": "b", "args": "a"}); got != "b-a" {
		t.Errorf("Render = %q", got)
	}
}

func TestUses(t *testing.T) {
	vars := Vars{Names: []string{"args", "branch"}}
	tmpl, _ := ParseVars("echo {{branch}} {args|lower}", vars)
	if !tmpl.Uses("args") || tmpl.Uses("branch") {
		t.Errorf("Uses: args %v, branch %v", tmpl.Uses("args"), tmpl.Uses("branch"))
	}
	if tmpl.UsesOther("args") {
		t.Error("UsesOther(args) = true for a template with only args")
	}
	tmpl, _ = ParseVars("echo {branch}", vars)
	if !tmpl.UsesOther("args") {
		t.Error("UsesOther(args) = false for a template with branch")
	}
}
