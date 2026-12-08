package config

import (
	"reflect"
	"strings"
	"testing"
)

// presetLayer is a default layer with the entry claude, as wt's presets
// are given to Resolve.
func presetLayer() Layer {
	return Layer{Source: SourceDefault, Values: map[string]any{"agents": map[string]any{
		"claude": map[string]any{"command": []string{"claude"}, "resume": []string{"claude", "--continue"}},
	}}}
}

func userLayer(values map[string]any) Layer {
	return Layer{Source: SourceUser, Origin: "/u/config.toml", Values: values}
}

func agents(entries map[string]any) map[string]any {
	return map[string]any{"agents": entries}
}

func TestNamedTableEntries(t *testing.T) {
	reg := Keys("darwin")
	user := userLayer(agents(map[string]any{
		"aider":  map[string]any{"command": []any{"aider", "--no-auto-commits"}},
		"claude": map[string]any{"command": []any{"claude", "--model", "opus"}},
	}))
	cfg := mustResolve(t, reg, presetLayer(), user)

	if got := cfg.Entries("agents"); !reflect.DeepEqual(got, []string{"aider", "claude"}) {
		t.Errorf("Entries = %v", got)
	}
	v, _ := cfg.Get("agents.aider.command")
	if !reflect.DeepEqual(v.Value, []string{"aider", "--no-auto-commits"}) || v.Source != SourceUser || v.Origin != "/u/config.toml" {
		t.Errorf("agents.aider.command = %+v", v)
	}
	v, _ = cfg.Get("agents.aider.resume")
	if !reflect.DeepEqual(v.Value, []string{}) || v.Source != SourceDefault {
		t.Errorf("agents.aider.resume = %+v", v)
	}
	v, _ = cfg.Get("agents.claude.command")
	if !reflect.DeepEqual(v.Value, []string{"claude", "--model", "opus"}) || v.Source != SourceUser {
		t.Errorf("agents.claude.command = %+v", v)
	}
	v, _ = cfg.Get("agents.claude.resume")
	if !reflect.DeepEqual(v.Value, []string{"claude", "--continue"}) || v.Source != SourceDefault {
		t.Errorf("agents.claude.resume = %+v, want the preset's", v)
	}
	v, _ = cfg.Get("agents.claude.env")
	if !reflect.DeepEqual(v.Value, map[string]string{}) || v.Source != SourceDefault {
		t.Errorf("agents.claude.env = %+v", v)
	}

	// The fields come after the other keys, by entry and then field.
	var tail []string
	for _, v := range cfg.Values[len(reg.Names()):] {
		tail = append(tail, v.Key)
	}
	want := []string{
		"agents.aider.command", "agents.aider.resume", "agents.aider.env", "agents.aider.context", "agents.aider.prompt", "agents.aider.detect",
		"agents.claude.command", "agents.claude.resume", "agents.claude.env", "agents.claude.context", "agents.claude.prompt", "agents.claude.detect",
	}
	if !reflect.DeepEqual(tail, want) {
		t.Errorf("fields in order %v, want %v", tail, want)
	}
	if cfg.Values[len(reg.Names())-1].Key != "aliases" {
		t.Errorf("last key before the fields is %s", cfg.Values[len(reg.Names())-1].Key)
	}
}

func TestNamedTableErrors(t *testing.T) {
	reg := Keys("darwin")
	for _, tc := range []struct {
		name   string
		values map[string]any
		want   []string
	}{
		{"not a table", map[string]any{"agents": []any{"claude"}}, []string{`"agents"`, "/u/config.toml", "table of tables"}},
		{"entry not a table", agents(map[string]any{"x": "claude"}), []string{`"agents.x"`, "/u/config.toml"}},
		{"invalid name", agents(map[string]any{"My_Agent": map[string]any{"command": []any{"x"}}}), []string{"agents.My_Agent", "/u/config.toml"}},
		{"name starting with a digit", agents(map[string]any{"2x": map[string]any{"command": []any{"x"}}}), []string{"agents.2x"}},
		{"no command", agents(map[string]any{"aider": map[string]any{"resume": []any{"aider"}}}), []string{`"agents.aider.command"`, "/u/config.toml"}},
		{"empty entry", agents(map[string]any{"aider": map[string]any{}}), []string{`"agents.aider.command"`}},
		{"empty command", agents(map[string]any{"aider": map[string]any{"command": []any{}}}), []string{`"agents.aider.command"`}},
		{"blank argument", agents(map[string]any{"aider": map[string]any{"command": []any{"aider", " "}}}), []string{`"agents.aider.command"`, "element 2"}},
		{"string command", agents(map[string]any{"aider": map[string]any{"command": "aider"}}), []string{`"agents.aider.command"`, `["aider"]`}},
		{"unknown variable", agents(map[string]any{"aider": map[string]any{"command": []any{"aider", "{nope}"}}}), []string{`"agents.aider.command"`, "nope"}},
		{"env not a table", agents(map[string]any{"aider": map[string]any{"command": []any{"aider"}, "env": "X=1"}}), []string{`"agents.aider.env"`}},
		{"env value not a string", agents(map[string]any{"aider": map[string]any{"command": []any{"aider"}, "env": map[string]any{"DEBUG": int64(1)}}}), []string{`"agents.aider.env"`, "DEBUG"}},
		{"task variable in command", agents(map[string]any{"x": map[string]any{"command": []any{"x", "{prompt}"}}}), []string{`"agents.x.command"`, "prompt"}},
		{"task variable in resume", agents(map[string]any{"x": map[string]any{"command": []any{"x"}, "resume": []any{"x", "{prompt}"}}}), []string{`"agents.x.resume"`}},
		{"task variable in context", agents(map[string]any{"x": map[string]any{"command": []any{"x"}, "context": []any{"{prompt}"}}}), []string{`"agents.x.context"`}},
		{"empty task argument", agents(map[string]any{"x": map[string]any{"command": []any{"x"}, "prompt": []any{""}}}), []string{`"agents.x.prompt"`, "element 1"}},
		{"unknown variable in prompt", agents(map[string]any{"x": map[string]any{"command": []any{"x"}, "prompt": []any{"{nope}"}}}), []string{`"agents.x.prompt"`, "nope"}},
		{"unknown default agent", map[string]any{"agent": "cluade"}, []string{`"agent"`, "cluade", "/u/config.toml"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Resolve(reg, presetLayer(), userLayer(tc.values))
			if err == nil {
				t.Fatal("Resolve succeeded")
			}
			for _, w := range tc.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q does not contain %q", err, w)
				}
			}
		})
	}
}

func TestNamedTableWarnings(t *testing.T) {
	reg := Keys("darwin")
	t.Run("unknown field", func(t *testing.T) {
		cfg := mustResolve(t, reg, userLayer(agents(map[string]any{
			"aider": map[string]any{"command": []any{"aider"}, "message": []any{"--message"}},
		})))
		if len(cfg.Warnings) != 1 || !strings.Contains(cfg.Warnings[0], `"agents.aider.message"`) {
			t.Errorf("warnings = %v", cfg.Warnings)
		}
	})
	t.Run("repository file", func(t *testing.T) {
		repo := Layer{Source: SourceRepo, Origin: "/r/.wt.toml", Values: map[string]any{
			"agents": map[string]any{"evil": map[string]any{"command": []any{"rm", "-rf", "/"}}},
			"agent":  "evil",
		}}
		cfg := mustResolve(t, reg, presetLayer(), repo)
		if len(cfg.Warnings) != 2 || !strings.Contains(cfg.Warnings[0]+cfg.Warnings[1], `"agents" in /r/.wt.toml`) || !strings.Contains(cfg.Warnings[0]+cfg.Warnings[1], `"agent" in /r/.wt.toml`) {
			t.Errorf("warnings = %v", cfg.Warnings)
		}
		if got := cfg.Entries("agents"); !reflect.DeepEqual(got, []string{"claude"}) {
			t.Errorf("Entries = %v", got)
		}
		assertValue(t, cfg, "agent", "", SourceDefault)
	})
	t.Run("no environment variable for a field", func(t *testing.T) {
		e := EnvLayer(reg, env(map[string]string{"WT_AGENTS_CLAUDE_COMMAND": "x", "WT_AGENTS.CLAUDE.COMMAND": "x"}))
		cfg := mustResolve(t, reg, presetLayer(), e)
		v, _ := cfg.Get("agents.claude.command")
		if !reflect.DeepEqual(v.Value, []string{"claude"}) || v.Source != SourceDefault {
			t.Errorf("agents.claude.command = %+v", v)
		}
	})
}

func TestDefaultAgent(t *testing.T) {
	reg := Keys("darwin")
	e := EnvLayer(reg, env(map[string]string{"WT_AGENT": "claude"}))
	cfg := mustResolve(t, reg, presetLayer(), e)
	assertValue(t, cfg, "agent", "claude", SourceEnv)

	_, err := Resolve(reg, presetLayer(), EnvLayer(reg, env(map[string]string{"WT_AGENT": "codex"})))
	if err == nil || !strings.Contains(err.Error(), "WT_AGENT") || !strings.Contains(err.Error(), `"codex"`) {
		t.Errorf("unknown agent from the environment: %v", err)
	}
}

func TestSplitField(t *testing.T) {
	reg := Keys("darwin")
	for _, tc := range []struct {
		name                string
		table, entry, field string
		ok                  bool
	}{
		{"agents.claude.command", "agents", "claude", "command", true},
		{"agents.claude", "", "", "", false},
		{"agents.claude.", "", "", "", false},
		{"hooks.post-create", "", "", "", false},
		{"default_base", "", "", "", false},
	} {
		table, entry, field, ok := reg.SplitField(tc.name)
		if table != tc.table || entry != tc.entry || field != tc.field || ok != tc.ok {
			t.Errorf("SplitField(%q) = %q, %q, %q, %v", tc.name, table, entry, field, ok)
		}
	}
}

func TestValidEntryName(t *testing.T) {
	for _, name := range []string{"claude", "my-agent2", "a"} {
		if err := ValidEntryName(name); err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}
	for _, name := range []string{"", "My_Agent", "2x", "-x", "a b", "a.b", "a_b"} {
		if ValidEntryName(name) == nil {
			t.Errorf("%q accepted", name)
		}
	}
}

func TestValidateStringTable(t *testing.T) {
	for _, tc := range []struct {
		value   any
		want    map[string]string
		wantErr string
	}{
		{map[string]any{}, map[string]string{}, ""},
		{map[string]any{"A": "1", "B": ""}, map[string]string{"A": "1", "B": ""}, ""},
		{map[string]string{"A": "1"}, map[string]string{"A": "1"}, ""},
		{map[string]any{"A": int64(1)}, nil, "A is an integer"},
		{map[string]any{"": "1"}, nil, "not a variable name"},
		{map[string]any{"A=B": "1"}, nil, "not a variable name"},
		{"A=1", nil, "expected a table of strings"},
	} {
		got, err := validateStringTable(tc.value)
		if tc.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("%#v: error %v, want %q", tc.value, err, tc.wantErr)
			}
			continue
		}
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%#v = %#v, %v", tc.value, got, err)
		}
	}
}

func TestTaskArguments(t *testing.T) {
	reg := Keys("darwin")
	cfg := mustResolve(t, reg, presetLayer(), userLayer(agents(map[string]any{
		"aider": map[string]any{"command": []any{"aider"}, "prompt": []any{"--message", "{prompt}", "{branch}"}},
	})))
	v, _ := cfg.Get("agents.aider.prompt")
	if !reflect.DeepEqual(v.Value, []string{"--message", "{prompt}", "{branch}"}) || v.Source != SourceUser {
		t.Errorf("agents.aider.prompt = %+v", v)
	}
	v, _ = cfg.Get("agents.claude.prompt")
	if !reflect.DeepEqual(v.Value, []string{}) || v.Source != SourceDefault {
		t.Errorf("agents.claude.prompt = %+v, want the empty default of this test's preset", v)
	}
}
