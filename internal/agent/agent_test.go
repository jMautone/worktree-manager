package agent

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/jMautone/worktree-manager/internal/config"
)

func resolve(t *testing.T, user map[string]any) *config.Config {
	t.Helper()
	cfg, err := config.Resolve(config.Keys("darwin"),
		config.Layer{Source: config.SourceDefault, Values: Presets()},
		config.Layer{Source: config.SourceUser, Origin: "/u/config.toml", Values: user},
	)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	return cfg
}

func TestPresets(t *testing.T) {
	cfg := resolve(t, nil)
	agents := FromConfig(cfg)
	want := map[string][2][]string{
		"claude":   {{"claude"}, {"claude", "--continue"}},
		"codex":    {{"codex"}, {"codex", "resume", "--last"}},
		"copilot":  {{"copilot"}, {"copilot", "--continue"}},
		"gemini":   {{"gemini"}, {"gemini", "--resume"}},
		"opencode": {{"opencode"}, {"opencode", "--continue"}},
	}
	if len(agents) != len(want) {
		t.Errorf("agents = %v", agents)
	}
	for name, w := range want {
		a := agents[name]
		if !reflect.DeepEqual(a.Command, w[0]) || !reflect.DeepEqual(a.Resume, w[1]) || len(a.Env) != 0 || a.Name != name {
			t.Errorf("%s = %+v", name, a)
		}
		if !reflect.DeepEqual(a.Detect, []string{name, "--version"}) {
			t.Errorf("%s: detect %v", name, a.Detect)
		}
		wantContext := []string{}
		if name == "claude" {
			wantContext = []string{"--append-system-prompt-file", "{context_file}"}
		}
		if !reflect.DeepEqual(a.Context, wantContext) {
			t.Errorf("%s: context %#v, want %#v", name, a.Context, wantContext)
		}
		if v, _ := cfg.Get("agents." + name + ".command"); v.Source != config.SourceDefault {
			t.Errorf("%s: source %s", name, v.Source)
		}
	}
	// Presets returns fresh values: changing one does not change the next.
	p := Presets()
	p[Table].(map[string]any)["claude"].(map[string]any)["command"].([]string)[0] = "x"
	if FromConfig(resolve(t, nil))["claude"].Command[0] != "claude" {
		t.Error("Presets shares its slices")
	}
}

func TestOverridingOneFieldOfAPreset(t *testing.T) {
	cfg := resolve(t, map[string]any{"agents": map[string]any{
		"claude": map[string]any{"command": []any{"claude", "--model", "opus"}, "env": map[string]any{"B": "2", "A": "1"}},
	}})
	a := FromConfig(cfg)["claude"]
	if !reflect.DeepEqual(a.Command, []string{"claude", "--model", "opus"}) || !reflect.DeepEqual(a.Resume, []string{"claude", "--continue"}) {
		t.Errorf("claude = %+v", a)
	}
	if !reflect.DeepEqual(a.Env, map[string]string{"A": "1", "B": "2"}) {
		t.Errorf("env = %v", a.Env)
	}
}

func TestValidName(t *testing.T) {
	for _, name := range []string{"claude", "my-agent2"} {
		if err := ValidName(name); err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}
	for _, name := range []string{"My_Agent", "2x", "-x", ""} {
		if ValidName(name) == nil {
			t.Errorf("%q accepted", name)
		}
	}
}

func TestSelect(t *testing.T) {
	agents := FromConfig(resolve(t, nil))
	for _, tc := range []struct {
		name     string
		flag     string
		bare     bool
		def      string
		want     string
		wantMsg  string
		wantHint []string
	}{
		{name: "named", flag: "codex", want: "codex"},
		{name: "named beats the default", flag: "codex", def: "claude", want: "codex"},
		{name: "bare uses the default", bare: true, def: "gemini", want: "gemini"},
		{name: "unknown", flag: "cluade", wantMsg: `"cluade"`, wantHint: []string{"claude, codex, copilot, gemini, opencode"}},
		{name: "bare without a default", bare: true, wantMsg: "no default agent", wantHint: []string{"agent", "--agent=<name>"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, err := Select(agents, tc.flag, tc.bare, tc.def)
			if tc.wantMsg == "" {
				if err != nil || a.Name != tc.want {
					t.Errorf("Select = %q, %v; want %q", a.Name, err, tc.want)
				}
				return
			}
			var uerr *UsageError
			if !errors.As(err, &uerr) || !strings.Contains(uerr.Msg, tc.wantMsg) {
				t.Fatalf("Select error = %v", err)
			}
			for _, h := range tc.wantHint {
				if !strings.Contains(uerr.Hint, h) {
					t.Errorf("hint %q does not contain %q", uerr.Hint, h)
				}
			}
		})
	}
}

func TestArgv(t *testing.T) {
	values := map[string]string{"branch": "feat/x", "name": "x", "path": "/w/x"}
	got, err := Argv([]string{"claude", "--title", "{name}", "{branch|sanitize}", "{{literal}}"}, values)
	want := []string{"claude", "--title", "x", "feat-x", "{literal}"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Argv = %v, %v; want %v", got, err, want)
	}
	if _, err := Argv([]string{"{nope}"}, values); err == nil {
		t.Error("Argv accepted an unknown variable")
	}
}

func TestEnviron(t *testing.T) {
	base := []string{"HOME=/h", "Path=/bin", "X=old"}
	env := map[string]string{"X": "new", "PATH": "/usr/bin", "A": "1"}

	got := Environ(base, env, "darwin")
	want := []string{"HOME=/h", "Path=/bin", "A=1", "PATH=/usr/bin", "X=new"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("darwin: %v, want %v", got, want)
	}
	got = Environ(base, env, "windows")
	want = []string{"HOME=/h", "A=1", "PATH=/usr/bin", "X=new"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("windows: %v, want %v", got, want)
	}
	if got := Environ(base, nil, "darwin"); !reflect.DeepEqual(got, base) {
		t.Errorf("no env: %v", got)
	}
}

func TestWithContext(t *testing.T) {
	a := Agent{Name: "claude", Context: []string{"--append-system-prompt-file", "/s/context.md"}}
	argv := []string{"claude", "--continue"}
	got := WithContext(argv, a, true)
	want := []string{"claude", "--continue", "--append-system-prompt-file", "/s/context.md"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("with a context = %v, want %v", got, want)
	}
	if !reflect.DeepEqual(argv, []string{"claude", "--continue"}) {
		t.Errorf("WithContext changed its argument: %v", argv)
	}
	if got := WithContext(argv, a, false); !reflect.DeepEqual(got, argv) {
		t.Errorf("without a context = %v", got)
	}
	if got := WithContext(argv, Agent{Name: "codex"}, true); !reflect.DeepEqual(got, argv) {
		t.Errorf("agent without context arguments = %v", got)
	}
}

func TestResumeRef(t *testing.T) {
	a := Agent{Name: "claude", Command: []string{"claude"}, Resume: []string{"claude", "--resume", "{agent_state.resume_ref}"}}
	if !UsesResumeRef(a.Resume) || UsesResumeRef(a.Command) {
		t.Error("UsesResumeRef")
	}
	plan := ResumePlan{Agent: &a, Argv: a.Resume}
	if p, fell := plan.WithResumeRef("abc"); fell || !reflect.DeepEqual(p.Argv, a.Resume) {
		t.Errorf("with an id: %v, %v", p.Argv, fell)
	}
	if p, fell := plan.WithResumeRef(""); !fell || !reflect.DeepEqual(p.Argv, a.Command) {
		t.Errorf("without an id: %v, %v", p.Argv, fell)
	}
	fresh := ResumePlan{Agent: &a, Argv: a.Command}
	if _, fell := fresh.WithResumeRef(""); fell {
		t.Error("--fresh fell back")
	}
	plain := Agent{Name: "codex", Command: []string{"codex"}, Resume: []string{"codex", "resume", "--last"}}
	if _, fell := (ResumePlan{Agent: &plain, Argv: plain.Resume}).WithResumeRef(""); fell {
		t.Error("a resume without the variable fell back")
	}
	if _, fell := (ResumePlan{}).WithResumeRef(""); fell {
		t.Error("no agent fell back")
	}
	got, err := Argv(a.Resume, map[string]string{"agent_state.resume_ref": "abc"})
	if err != nil || !reflect.DeepEqual(got, []string{"claude", "--resume", "abc"}) {
		t.Errorf("Argv = %v, %v", got, err)
	}
	// No preset uses it.
	for name, p := range FromConfig(resolve(t, nil)) {
		if UsesResumeRef(p.Resume) || UsesResumeRef(p.Command) {
			t.Errorf("preset %s uses the conversation id", name)
		}
	}
}
