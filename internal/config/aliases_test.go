package config

import (
	"reflect"
	"strings"
	"testing"
)

// Scenarios "Alias of the user file" and "Aliases" of config-layers.
func TestAliasesOfTheUserFile(t *testing.T) {
	cfg := mustResolve(t, Keys("darwin"), userLayer(map[string]any{
		"aliases": map[string]any{
			"dev": "npm run dev -- --port {branch|hash_port}",
			"up":  "docker compose up {args}",
			"t":   "echo {marker} {var.ticket} {path}",
		},
	}))
	v, ok := cfg.Get("aliases")
	if !ok || v.Source != SourceUser {
		t.Fatalf("aliases = %+v, %v", v, ok)
	}
	want := map[string]string{
		"dev": "npm run dev -- --port {branch|hash_port}",
		"up":  "docker compose up {args}",
		"t":   "echo {marker} {var.ticket} {path}",
	}
	if !reflect.DeepEqual(v.Value, want) {
		t.Errorf("aliases = %#v, want %#v", v.Value, want)
	}
}

func TestAliasesDefault(t *testing.T) {
	cfg := mustResolve(t, Keys("darwin"))
	v, _ := cfg.Get("aliases")
	if !reflect.DeepEqual(v.Value, map[string]string{}) || v.Source != SourceDefault {
		t.Errorf("aliases = %#v from %s", v.Value, v.Source)
	}
}

// Scenarios "Invalid name" and "Unknown variable" of aliases-plugins.
func TestAliasErrors(t *testing.T) {
	for _, tc := range []struct {
		name    string
		aliases any
		want    []string
	}{
		{"invalid name", map[string]any{"Dev": "echo hi"}, []string{`"aliases.Dev"`, "/u/config.toml"}},
		{"name starting with a digit", map[string]any{"2x": "echo"}, []string{`"aliases.2x"`}},
		{"unknown variable", map[string]any{"t": "echo {target}"}, []string{`"aliases.t"`, "/u/config.toml", "target"}},
		{"base is a create variable", map[string]any{"t": "echo {base}"}, []string{`"aliases.t"`, "base"}},
		{"invalid state variable", map[string]any{"t": "echo {var.Ticket}"}, []string{`"aliases.t"`, "var.Ticket"}},
		{"empty", map[string]any{"e": ""}, []string{`"aliases.e"`, "empty"}},
		{"blank", map[string]any{"e": "  "}, []string{`"aliases.e"`, "empty"}},
		{"not a string", map[string]any{"e": int64(1)}, []string{`"aliases"`, "e"}},
		{"not a table", "echo", []string{`"aliases"`, "table of strings"}},
		{"invalid filter", map[string]any{"c": "echo {branch|codename(9)}"}, []string{`"aliases.c"`, "codename(9)"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Resolve(Keys("darwin"), userLayer(map[string]any{"aliases": tc.aliases}))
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

// Scenario "Repository sets aliases" of config-layers.
func TestAliasesOfTheRepositoryAreIgnored(t *testing.T) {
	cfg := mustResolve(t, Keys("darwin"), Layer{Source: SourceRepo, Origin: "/r/.wt.toml", Values: map[string]any{
		"aliases": map[string]any{"x": "echo x"},
	}})
	v, _ := cfg.Get("aliases")
	if len(v.Value.(map[string]string)) != 0 {
		t.Errorf("aliases = %#v", v.Value)
	}
	if len(cfg.Warnings) != 1 || !strings.Contains(cfg.Warnings[0], `"aliases"`) || !strings.Contains(cfg.Warnings[0], "/r/.wt.toml") {
		t.Errorf("warnings = %q", cfg.Warnings)
	}
}

// Scenario "No environment variable for aliases".
func TestNoEnvironmentVariableForAliases(t *testing.T) {
	env := EnvLayer(Keys("darwin"), func(k string) string {
		if k == "WT_ALIASES" {
			return "x"
		}
		return ""
	})
	if len(env.Values) != 0 {
		t.Errorf("environment layer = %#v", env.Values)
	}
}
