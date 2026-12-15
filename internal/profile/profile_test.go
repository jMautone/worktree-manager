package profile

import (
	"reflect"
	"strings"
	"testing"
)

func TestSelect(t *testing.T) {
	ps := map[string]Profile{"spike": {Name: "spike"}, "bugfix": {Name: "bugfix"}}
	if p, err := Select(ps, "spike"); err != nil || p.Name != "spike" {
		t.Errorf("Select(spike) = %+v, %v", p, err)
	}
	_, err := Select(ps, "bugfx")
	ue, ok := err.(*UsageError)
	if !ok || !strings.Contains(ue.Msg, "bugfx") || ue.Hint != "defined profiles: bugfix, spike" {
		t.Errorf("Select(bugfx) = %#v", err)
	}
	_, err = Select(nil, "x")
	if ue, ok := err.(*UsageError); !ok || !strings.Contains(ue.Hint, "[profiles.<name>]") {
		t.Errorf("Select without profiles = %#v", err)
	}
}

func TestOfSession(t *testing.T) {
	ps := map[string]Profile{"work": {Name: "work"}, "spike": {Name: "spike"}}
	for _, tc := range []struct {
		name, recorded, def, want string
		warns                     bool
	}{
		{"recorded wins", "spike", "work", "spike", false},
		{"default when none recorded", "", "work", "work", false},
		{"none", "", "", "", false},
		{"recorded removed", "old", "work", "", true},
		{"default removed", "", "gone", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, w := OfSession(ps, tc.recorded, tc.def, "feat")
			if Name(p) != tc.want || (w != "") != tc.warns {
				t.Errorf("OfSession = %q, %q", Name(p), w)
			}
			if tc.warns && (!strings.Contains(w, tc.recorded) || !strings.Contains(w, "feat")) {
				t.Errorf("warning %q", w)
			}
		})
	}
}

func TestLaunches(t *testing.T) {
	p := &Profile{Name: "p", Terminal: "warp", Editor: "code"}
	fromP := func(f, n string) Choice { return Choice{Name: n, Field: "profiles.p." + f} }
	for _, tc := range []struct {
		name     string
		p        *Profile
		f        LaunchFlags
		ed, term Choice
	}{
		{"no profile", nil, LaunchFlags{}, Choice{}, Choice{}},
		{"no profile, flags", nil, LaunchFlags{In: "pwsh", Editor: "vim"}, Choice{Name: "vim"}, Choice{Name: "pwsh"}},
		{"profile", p, LaunchFlags{}, fromP("editor", "code"), fromP("terminal", "warp")},
		{"flags replace", p, LaunchFlags{In: "rec", Editor: "ed"}, Choice{Name: "ed"}, Choice{Name: "rec"}},
		{"no launch", p, LaunchFlags{NoLaunch: true}, Choice{}, Choice{}},
		{"stay keeps the editor", p, LaunchFlags{Stay: true}, fromP("editor", "code"), Choice{}},
		{"no editor keeps the terminal", p, LaunchFlags{NoEditor: true}, Choice{}, fromP("terminal", "warp")},
		{"only a terminal", &Profile{Name: "p", Terminal: "warp"}, LaunchFlags{}, Choice{}, fromP("terminal", "warp")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ed, term := Launches(tc.p, tc.f)
			if !reflect.DeepEqual(ed, tc.ed) || !reflect.DeepEqual(term, tc.term) {
				t.Errorf("Launches = %+v, %+v; want %+v, %+v", ed, term, tc.ed, tc.term)
			}
			if got := OpensElsewhere(tc.p, tc.f); got != (tc.term.Name != "") {
				t.Errorf("OpensElsewhere = %v", got)
			}
		})
	}
}

func TestStartsAgent(t *testing.T) {
	p := &Profile{Name: "p", Agent: "claude"}
	for _, tc := range []struct {
		name string
		p    *Profile
		f    AgentFlags
		want bool
	}{
		{"profile's agent", p, AgentFlags{}, true},
		{"no profile", nil, AgentFlags{}, false},
		{"profile without agent", &Profile{Name: "p"}, AgentFlags{}, false},
		{"--agent", p, AgentFlags{Agent: true}, false},
		{"-x", p, AgentFlags{Exec: true}, false},
		{"--no-agent", p, AgentFlags{NoAgent: true}, false},
		{"--json", p, AgentFlags{JSON: true}, false},
	} {
		if got := StartsAgent(tc.p, tc.f); got != tc.want {
			t.Errorf("%s: StartsAgent = %v", tc.name, got)
		}
	}
}

func TestSessionAgent(t *testing.T) {
	p := &Profile{Name: "p", Agent: "codex"}
	for _, tc := range []struct {
		recorded, env string
		p             *Profile
		want          string
	}{
		{"claude", "", p, "claude"},
		{"", "", p, "codex"},
		{"", "gemini", p, "gemini"},
		{"", "gemini", &Profile{Name: "p"}, ""},
		{"", "", nil, ""},
	} {
		if got := SessionAgent(tc.recorded, tc.p, tc.env); got != tc.want {
			t.Errorf("SessionAgent(%q, %v, %q) = %q, want %q", tc.recorded, tc.p, tc.env, got, tc.want)
		}
	}
}
