package config

import (
	"reflect"
	"strings"
	"testing"
)

func profiles(entries map[string]any) map[string]any {
	return map[string]any{"profiles": entries}
}

func TestProfileFields(t *testing.T) {
	reg := Keys("darwin")
	user := userLayer(profiles(map[string]any{
		"bugfix": map[string]any{"agent": "claude"},
		"web": map[string]any{"hooks": map[string]any{
			"pre-cd":      []any{"echo in"},
			"post-create": []any{"npm ci", "npm run build"},
		}},
		"win": map[string]any{"terminal": "pwsh"},
	}))
	cfg := mustResolve(t, reg, presetLayer(), user)
	if got := cfg.Entries("profiles"); !reflect.DeepEqual(got, []string{"bugfix", "web", "win"}) {
		t.Errorf("Entries = %v", got)
	}
	assertValue(t, cfg, "profiles.bugfix.agent", "claude", SourceUser)
	assertValue(t, cfg, "profiles.bugfix.terminal", "", SourceDefault)
	assertValue(t, cfg, "profiles.win.terminal", "pwsh", SourceUser)
	v, _ := cfg.Get("profiles.web.hooks")
	want := HookTable{"post-create": {"npm ci", "npm run build"}, "pre-cd": {"echo in"}}
	if !reflect.DeepEqual(v.Value, want) || v.Source != SourceUser {
		t.Errorf("profiles.web.hooks = %+v", v)
	}
	if got := v.Value.(HookTable).Events(); len(got) != 2 || got[0] != "post-create" || got[1] != "pre-cd" {
		t.Errorf("Events = %v", got)
	}
	v, _ = cfg.Get("profiles.bugfix.hooks")
	if !reflect.DeepEqual(v.Value, HookTable{}) {
		t.Errorf("profiles.bugfix.hooks = %#v, want an empty table", v.Value)
	}
	// Fields after launchers, in field order.
	var keys []string
	for _, v := range cfg.Values {
		if strings.HasPrefix(v.Key, "profiles.bugfix.") {
			keys = append(keys, v.Key)
		}
	}
	if !reflect.DeepEqual(keys, []string{"profiles.bugfix.agent", "profiles.bugfix.terminal", "profiles.bugfix.editor", "profiles.bugfix.hooks"}) {
		t.Errorf("fields %v", keys)
	}
	if last := cfg.Values[len(cfg.Values)-1].Key; last != "profiles.win.hooks" {
		t.Errorf("last value %s", last)
	}
}

func TestProfileErrorsAndWarnings(t *testing.T) {
	reg := Keys("darwin")
	for _, tc := range []struct {
		name   string
		values map[string]any
		err    []string // empty: no error
		warn   []string
	}{
		{"command list that is a string", profiles(map[string]any{"web": map[string]any{"hooks": map[string]any{"post-create": "npm ci"}}}),
			[]string{`"profiles.web.hooks.post-create"`, "/u/config.toml", `["npm ci"]`}, nil},
		{"empty command", profiles(map[string]any{"web": map[string]any{"hooks": map[string]any{"pre-cd": []any{" "}}}}),
			[]string{`"profiles.web.hooks.pre-cd"`}, nil},
		{"unknown variable", profiles(map[string]any{"web": map[string]any{"hooks": map[string]any{"pre-cd": []any{"echo {base}"}}}}),
			[]string{`"profiles.web.hooks.pre-cd"`, "base"}, nil},
		{"hooks not a table", profiles(map[string]any{"web": map[string]any{"hooks": []any{"x"}}}),
			[]string{`"profiles.web.hooks"`}, nil},
		{"agent not a string", profiles(map[string]any{"p": map[string]any{"agent": int64(1)}}),
			[]string{`"profiles.p.agent"`}, nil},
		{"invalid name", profiles(map[string]any{"p": map[string]any{"terminal": "Warp"}}),
			[]string{`"profiles.p.terminal"`}, nil},
		{"unknown event", profiles(map[string]any{"web": map[string]any{"hooks": map[string]any{"post-push": []any{"npm test"}}}}),
			nil, []string{`"profiles.web.hooks.post-push"`}},
		{"unknown field", profiles(map[string]any{"web": map[string]any{"base": "x"}}),
			nil, []string{`"profiles.web.base"`}},
		{"terminal at the root", map[string]any{"terminal": "warp"},
			nil, []string{`"terminal"`, "[profiles.<name>]"}},
		{"default profile that does not exist", map[string]any{"default_profile": "bugfx", "profiles": map[string]any{"bugfix": map[string]any{}}},
			[]string{"default_profile", "bugfx", "/u/config.toml", "bugfix"}, nil},
		{"default profile without profiles", map[string]any{"default_profile": "x"},
			[]string{"default_profile", "[profiles.<name>]"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := Resolve(reg, presetLayer(), userLayer(tc.values))
			if len(tc.err) > 0 {
				if err == nil {
					t.Fatal("no error")
				}
				for _, w := range tc.err {
					if !strings.Contains(err.Error(), w) {
						t.Errorf("error %q does not contain %s", err, w)
					}
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			got := strings.Join(cfg.Warnings, "\n")
			for _, w := range tc.warn {
				if !strings.Contains(got, w) {
					t.Errorf("warnings %q do not contain %s", got, w)
				}
			}
		})
	}
}

func TestProfilesInRepositoryFile(t *testing.T) {
	repo := Layer{Source: SourceRepo, Origin: "/r/.wt.toml", Values: map[string]any{
		"profiles":        map[string]any{"x": map[string]any{"agent": "codex"}},
		"default_profile": "x",
	}}
	cfg := mustResolve(t, Keys("darwin"), presetLayer(), repo)
	if len(cfg.Entries("profiles")) != 0 {
		t.Errorf("entries %v", cfg.Entries("profiles"))
	}
	got := strings.Join(cfg.Warnings, "\n")
	for _, w := range []string{`"profiles" in /r/.wt.toml`, `"default_profile" in /r/.wt.toml`} {
		if !strings.Contains(got, w) {
			t.Errorf("warnings %q lack %s", got, w)
		}
	}
	assertValue(t, cfg, "default_profile", "", SourceDefault)
}

func TestDefaultProfileFromEnvironment(t *testing.T) {
	reg := Keys("darwin")
	cfg := mustResolve(t, reg, presetLayer(), userLayer(profiles(map[string]any{"work": map[string]any{}})),
		EnvLayer(reg, env(map[string]string{"WT_DEFAULT_PROFILE": "work"})))
	assertValue(t, cfg, "default_profile", "work", SourceEnv)
}

func TestProfileLayer(t *testing.T) {
	reg := Keys("darwin")
	user := userLayer(map[string]any{
		"agent": "claude",
		"hooks": map[string]any{"post-create": []any{"echo user"}},
		"profiles": map[string]any{
			"p":     map[string]any{"agent": "codex", "hooks": map[string]any{"post-create": []any{"echo profile"}}},
			"ghost": map[string]any{"agent": "aider"},
			"plain": map[string]any{},
		},
		"agents": map[string]any{"codex": map[string]any{"command": []any{"codex"}}},
	})
	repo := Layer{Source: SourceRepo, Origin: "/r/.wt.toml", Values: map[string]any{
		"hooks": map[string]any{"post-create": []any{"echo repo"}},
	}}
	base, err := Resolve(reg, presetLayer(), user, repo, EnvLayer(reg, env(nil)))
	if err != nil {
		t.Fatal(err)
	}
	if base.Profile != "" || base.ProfileHooks != nil {
		t.Errorf("base has a profile: %q %v", base.Profile, base.ProfileHooks)
	}

	cfg, ok, err := base.WithProfile("p")
	if err != nil || !ok {
		t.Fatalf("WithProfile: %v %v", ok, err)
	}
	assertValue(t, cfg, "agent", "codex", SourceProfile)
	if v, _ := cfg.Get("agent"); v.Origin != "/u/config.toml [profiles.p]" {
		t.Errorf("origin %q", v.Origin)
	}
	if cfg.Profile != "p" || !reflect.DeepEqual(cfg.ProfileHooks, map[string][]string{"hooks.post-create": {"echo profile"}}) {
		t.Errorf("profile %q hooks %v", cfg.Profile, cfg.ProfileHooks)
	}
	if v, _ := cfg.Get("hooks.post-create"); !reflect.DeepEqual(v.Value, []string{"echo user"}) {
		t.Errorf("hooks.post-create = %v, want the user's", v.Value)
	}
	if !reflect.DeepEqual(cfg.RepoHooks, base.RepoHooks) || len(cfg.Warnings) != 0 {
		t.Errorf("repo hooks %v, warnings %v", cfg.RepoHooks, cfg.Warnings)
	}

	// The environment beats the profile.
	withEnv, err := Resolve(reg, presetLayer(), user, EnvLayer(reg, env(map[string]string{"WT_AGENT": "claude"})))
	if err != nil {
		t.Fatal(err)
	}
	cfg, _, err = withEnv.WithProfile("p")
	if err != nil {
		t.Fatal(err)
	}
	assertValue(t, cfg, "agent", "claude", SourceEnv)

	// An agent that is not defined stays out of the layer, and does not fail.
	cfg, ok, err = base.WithProfile("ghost")
	if err != nil || !ok {
		t.Fatalf("WithProfile(ghost): %v %v", ok, err)
	}
	assertValue(t, cfg, "agent", "claude", SourceUser)

	cfg, ok, _ = base.WithProfile("plain")
	if !ok || cfg.Profile != "plain" {
		t.Errorf("plain: %v %q", ok, cfg.Profile)
	}
	if _, ok, _ := base.WithProfile("nope"); ok {
		t.Error("WithProfile(nope) applied a profile")
	}
}
