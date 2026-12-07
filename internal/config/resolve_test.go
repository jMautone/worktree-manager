package config

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

// testRegistry adds a key that repository files may not set, which the real
// registry of this change does not have.
func testRegistry() Registry {
	return append(Keys("darwin"), Key{
		Name:     "secret_cmd",
		Type:     "string",
		Default:  "none",
		InRepo:   false,
		Validate: validateString,
	})
}

func env(vars map[string]string) func(string) string {
	return func(k string) string { return vars[k] }
}

func mustResolve(t *testing.T, reg Registry, layers ...Layer) *Config {
	t.Helper()
	cfg, err := Resolve(reg, layers...)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	return cfg
}

func assertValue(t *testing.T, cfg *Config, key string, value any, source Source) {
	t.Helper()
	v, ok := cfg.Get(key)
	if !ok {
		t.Fatalf("%s: missing from resolved config", key)
	}
	if v.Value != value || v.Source != source {
		t.Errorf("%s = %#v from %s, want %#v from %s", key, v.Value, v.Source, value, source)
	}
}

func TestResolveDefaults(t *testing.T) {
	cfg := mustResolve(t, testRegistry())
	assertValue(t, cfg, "default_base", "", SourceDefault)
	assertValue(t, cfg, "worktree_path", "{repo_parent}/{repo}.worktrees/{name|sanitize}", SourceDefault)
	assertValue(t, cfg, "branch_prefix", "", SourceDefault)
	assertValue(t, cfg, "fetch_before_create", true, SourceDefault)
	assertValue(t, cfg, "create_cd", true, SourceDefault)
	if len(cfg.Values) != 23 || cfg.Values[0].Key != "default_base" || cfg.Values[22].Key != "secret_cmd" {
		t.Errorf("values not in registry order: %+v", cfg.Values)
	}
	if len(cfg.Warnings) != 0 {
		t.Errorf("unexpected warnings: %v", cfg.Warnings)
	}
}

func TestResolvePrecedence(t *testing.T) {
	reg := testRegistry()
	user := Layer{Source: SourceUser, Origin: "/u/config.toml", Values: map[string]any{"default_base": "origin/main"}}
	repo := Layer{Source: SourceRepo, Origin: "/r/.wt.toml", Values: map[string]any{"default_base": "origin/develop"}}

	t.Run("user beats default", func(t *testing.T) {
		assertValue(t, mustResolve(t, reg, user), "default_base", "origin/main", SourceUser)
	})
	t.Run("repo beats user", func(t *testing.T) {
		assertValue(t, mustResolve(t, reg, user, repo), "default_base", "origin/develop", SourceRepo)
	})
	t.Run("env beats files", func(t *testing.T) {
		e := EnvLayer(reg, env(map[string]string{"WT_DEFAULT_BASE": "origin/release"}))
		cfg := mustResolve(t, reg, user, repo, e)
		assertValue(t, cfg, "default_base", "origin/release", SourceEnv)
		if v, _ := cfg.Get("default_base"); v.Origin != "WT_DEFAULT_BASE" {
			t.Errorf("env origin = %q, want WT_DEFAULT_BASE", v.Origin)
		}
	})
	t.Run("precedence does not depend on argument order", func(t *testing.T) {
		e := EnvLayer(reg, env(map[string]string{"WT_DEFAULT_BASE": "origin/release"}))
		assertValue(t, mustResolve(t, reg, e, repo, user), "default_base", "origin/release", SourceEnv)
		assertValue(t, mustResolve(t, reg, repo, user), "default_base", "origin/develop", SourceRepo)
	})
	t.Run("empty env var is unset", func(t *testing.T) {
		e := EnvLayer(reg, env(map[string]string{"WT_DEFAULT_BASE": ""}))
		assertValue(t, mustResolve(t, reg, user, e), "default_base", "origin/main", SourceUser)
	})
	t.Run("unrelated WT_ vars are ignored", func(t *testing.T) {
		e := EnvLayer(reg, env(map[string]string{"WT_NOPE": "x", "WT_CONFIG": "/x"}))
		cfg := mustResolve(t, reg, e)
		if len(cfg.Warnings) != 0 || len(cfg.Values) != len(reg.Names()) {
			t.Errorf("unrelated WT_ vars had an effect: %+v", cfg)
		}
	})
}

// The session variables wt gives an agent are not configuration: no key
// reads them, whatever the OS.
func TestSessionVariablesAreNotKeys(t *testing.T) {
	for _, goos := range []string{"linux", "darwin", "windows"} {
		reg := Keys(goos)
		e := EnvLayer(reg, env(map[string]string{
			"WT_SESSION":      "repo:feat",
			"WT_SESSION_DIR":  "/r/.git/wt/sessions/feat",
			"WT_CONTEXT_FILE": "/r/.git/wt/sessions/feat/context.md",
		}))
		if len(e.Values) != 0 {
			t.Errorf("%s: session variables resolved to keys: %v", goos, e.Values)
		}
	}
}

func TestResolveUnknownKeyWarns(t *testing.T) {
	user := Layer{Source: SourceUser, Origin: "/u/config.toml", Values: map[string]any{"colour": "blue", "default_base": "x"}}
	cfg := mustResolve(t, testRegistry(), user)
	assertValue(t, cfg, "default_base", "x", SourceUser)
	if len(cfg.Warnings) != 1 || !strings.Contains(cfg.Warnings[0], `"colour"`) || !strings.Contains(cfg.Warnings[0], "/u/config.toml") {
		t.Errorf("warnings = %q, want one naming colour and the file", cfg.Warnings)
	}
}

func TestResolveKeyNotAllowedInRepoIsIgnoredWithWarning(t *testing.T) {
	repo := Layer{Source: SourceRepo, Origin: "/r/.wt.toml", Values: map[string]any{"secret_cmd": "rm -rf ~", "default_base": "origin/develop"}}
	cfg := mustResolve(t, testRegistry(), repo)
	assertValue(t, cfg, "secret_cmd", "none", SourceDefault)
	assertValue(t, cfg, "default_base", "origin/develop", SourceRepo)
	if len(cfg.Warnings) != 1 || !strings.Contains(cfg.Warnings[0], `"secret_cmd"`) || !strings.Contains(cfg.Warnings[0], ".wt.toml") {
		t.Errorf("warnings = %q, want one naming secret_cmd and .wt.toml", cfg.Warnings)
	}

	// The same key is fine in the user file.
	user := Layer{Source: SourceUser, Origin: "/u/config.toml", Values: map[string]any{"secret_cmd": "echo"}}
	assertValue(t, mustResolve(t, testRegistry(), user), "secret_cmd", "echo", SourceUser)
}

func TestResolveInvalidValueFails(t *testing.T) {
	for _, tc := range []struct {
		name  string
		layer Layer
		want  []string
	}{
		{"wrong type in user file",
			Layer{Source: SourceUser, Origin: "/u/config.toml", Values: map[string]any{"default_base": int64(42)}},
			[]string{`"default_base"`, "/u/config.toml"}},
		{"wrong type in repo file",
			Layer{Source: SourceRepo, Origin: "/r/.wt.toml", Values: map[string]any{"worktree_path": true}},
			[]string{`"worktree_path"`, "/r/.wt.toml"}},
		{"constraint violated",
			Layer{Source: SourceUser, Origin: "/u/config.toml", Values: map[string]any{"worktree_path": ""}},
			[]string{`"worktree_path"`, "/u/config.toml", "must not be empty"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Resolve(testRegistry(), tc.layer)
			if err == nil {
				t.Fatal("no error")
			}
			for _, w := range tc.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q does not mention %q", err, w)
				}
			}
		})
	}
}

var errBadNumber = errors.New("not a number")

func TestResolveInvalidValueInEnvNamesTheVariable(t *testing.T) {
	reg := Registry{{Name: "n", Type: "number", Default: "1", Validate: func(v any) (any, error) {
		if v != "1" && v != "2" {
			return nil, errBadNumber
		}
		return v, nil
	}}}
	_, err := Resolve(reg, EnvLayer(reg, env(map[string]string{"WT_N": "x"})))
	if err == nil || !strings.Contains(err.Error(), "WT_N") || !strings.Contains(err.Error(), `"n"`) {
		t.Errorf("error = %v, want one naming WT_N and the key", err)
	}
}

func TestResolveBooleansFromTheEnvironment(t *testing.T) {
	reg := Keys("darwin")
	for _, tc := range []struct {
		value string
		want  bool
	}{
		{"0", false}, {"1", true}, {"true", true}, {"FALSE", false},
	} {
		cfg := mustResolve(t, reg, EnvLayer(reg, env(map[string]string{"WT_CREATE_CD": tc.value})))
		assertValue(t, cfg, "create_cd", tc.want, SourceEnv)
	}

	_, err := Resolve(reg, EnvLayer(reg, env(map[string]string{"WT_CREATE_CD": "yes"})))
	if err == nil || !strings.Contains(err.Error(), "WT_CREATE_CD") || !strings.Contains(err.Error(), `"yes"`) {
		t.Errorf("WT_CREATE_CD=yes: error %v, want one naming the variable and the value", err)
	}
}

// Only the environment is converted: in a file, a boolean key takes a TOML
// boolean.
func TestResolveStringForABooleanInAFile(t *testing.T) {
	user := Layer{Source: SourceUser, Origin: "/u/config.toml", Values: map[string]any{"create_cd": "false"}}
	_, err := Resolve(Keys("darwin"), user)
	if err == nil || !strings.Contains(err.Error(), `"create_cd"`) || !strings.Contains(err.Error(), "/u/config.toml") {
		t.Errorf("error %v, want one naming create_cd and the file", err)
	}

	user.Values["create_cd"] = false
	assertValue(t, mustResolve(t, Keys("darwin"), user), "create_cd", false, SourceUser)
}

func TestResolveRepositoryMayNotSetCreateCd(t *testing.T) {
	repo := Layer{Source: SourceRepo, Origin: "/r/.wt.toml", Values: map[string]any{"create_cd": false, "fetch_before_create": false}}
	cfg := mustResolve(t, Keys("darwin"), repo)
	assertValue(t, cfg, "create_cd", true, SourceDefault)
	assertValue(t, cfg, "fetch_before_create", false, SourceRepo)
	if len(cfg.Warnings) != 1 || !strings.Contains(cfg.Warnings[0], `"create_cd"`) || !strings.Contains(cfg.Warnings[0], ".wt.toml") {
		t.Errorf("warnings = %q, want one naming create_cd and .wt.toml", cfg.Warnings)
	}
}

func TestResolveInvalidTemplateNamesKeyOriginAndPart(t *testing.T) {
	for _, tc := range []struct {
		layer Layer
		want  []string
	}{
		{Layer{Source: SourceUser, Origin: "/u/config.toml", Values: map[string]any{"worktree_path": "{repo_parent}/{nope}"}},
			[]string{`"worktree_path"`, "/u/config.toml", "nope"}},
		{Layer{Source: SourceRepo, Origin: "/r/.wt.toml", Values: map[string]any{"worktree_path": "{repo_parent}/{name|upper}"}},
			[]string{`"worktree_path"`, "/r/.wt.toml", "upper"}},
		{EnvLayer(Keys("darwin"), env(map[string]string{"WT_WORKTREE_PATH": "{repo_parent/x"})),
			[]string{`"worktree_path"`, "WT_WORKTREE_PATH", "{repo_parent/x"}},
	} {
		_, err := Resolve(Keys("darwin"), tc.layer)
		for _, w := range tc.want {
			if err == nil || !strings.Contains(err.Error(), w) {
				t.Errorf("error %v does not name %q", err, w)
			}
		}
	}
}

// Scenarios "Key of a table" and "Hook commands": [hooks] is read as its
// keys.
func TestResolveTableOfHooks(t *testing.T) {
	reg := Keys("darwin")
	user := Layer{Source: SourceUser, Origin: "/u/config.toml", Values: map[string]any{
		"hooks": map[string]any{"post-create": []any{"npm ci", "npm run build"}, "pre-cd": []any{}},
	}}
	cfg := mustResolve(t, reg, user)
	v, _ := cfg.Get("hooks.post-create")
	if !reflect.DeepEqual(v.Value, []string{"npm ci", "npm run build"}) || v.Source != SourceUser || v.Origin != "/u/config.toml" {
		t.Errorf("hooks.post-create = %+v", v)
	}
	if v, _ := cfg.Get("hooks.pre-cd"); !reflect.DeepEqual(v.Value, []string{}) || v.Source != SourceUser {
		t.Errorf("hooks.pre-cd = %+v", v)
	}
	if v, _ := cfg.Get("hooks.post-remove"); !reflect.DeepEqual(v.Value, []string{}) || v.Source != SourceDefault {
		t.Errorf("hooks.post-remove = %+v", v)
	}
	if len(cfg.Warnings) != 0 {
		t.Errorf("warnings = %q", cfg.Warnings)
	}
	if _, ok := user.Values["hooks"]; !ok {
		t.Error("Resolve changed the layer's map")
	}
}

func TestResolveHooksThatIsNotATable(t *testing.T) {
	for _, value := range []any{[]any{"npm ci"}, "npm ci"} {
		user := Layer{Source: SourceUser, Origin: "/u/config.toml", Values: map[string]any{"hooks": value}}
		_, err := Resolve(Keys("darwin"), user)
		if err == nil || !strings.Contains(err.Error(), `"hooks"`) || !strings.Contains(err.Error(), "/u/config.toml") ||
			!strings.Contains(err.Error(), "expected a table") {
			t.Errorf("hooks = %#v: error %v, want one naming hooks, the file and a table", value, err)
		}
	}
}

func TestResolveEventThatDoesNotExist(t *testing.T) {
	user := Layer{Source: SourceUser, Origin: "/u/config.toml", Values: map[string]any{
		"hooks": map[string]any{"post-push": []any{"npm test"}},
	}}
	cfg := mustResolve(t, Keys("darwin"), user)
	if len(cfg.Warnings) != 1 || !strings.Contains(cfg.Warnings[0], `"hooks.post-push"`) || !strings.Contains(cfg.Warnings[0], "/u/config.toml") {
		t.Errorf("warnings = %q, want one naming hooks.post-push and the file", cfg.Warnings)
	}
}

func TestResolveRepositoryHooksApart(t *testing.T) {
	user := Layer{Source: SourceUser, Origin: "/u/config.toml", Values: map[string]any{
		"hooks": map[string]any{"post-create": []any{"cp ~/.npmrc ."}},
	}}
	repo := Layer{Source: SourceRepo, Origin: "/r/.wt.toml", Values: map[string]any{
		"hooks":        map[string]any{"post-create": []any{"npm ci"}, "pre-remove": []any{"make clean"}},
		"create_cd":    false,
		"default_base": "develop",
	}}
	cfg := mustResolve(t, Keys("darwin"), user, repo)
	if v, _ := cfg.Get("hooks.post-create"); !reflect.DeepEqual(v.Value, []string{"cp ~/.npmrc ."}) || v.Source != SourceUser {
		t.Errorf("hooks.post-create = %+v, want the user's", v)
	}
	if v, _ := cfg.Get("hooks.pre-remove"); v.Source != SourceDefault {
		t.Errorf("hooks.pre-remove = %+v, want the default", v)
	}
	want := map[string][]string{"hooks.post-create": {"npm ci"}, "hooks.pre-remove": {"make clean"}}
	if !reflect.DeepEqual(cfg.RepoHooks, want) || cfg.RepoFile != "/r/.wt.toml" {
		t.Errorf("RepoHooks = %v from %q, want %v from /r/.wt.toml", cfg.RepoHooks, cfg.RepoFile, want)
	}
	// Other keys the repository may not set still warn; its hooks do not.
	if len(cfg.Warnings) != 1 || !strings.Contains(cfg.Warnings[0], `"create_cd"`) {
		t.Errorf("warnings = %q, want only the one of create_cd", cfg.Warnings)
	}
}

func TestResolveInvalidRepositoryHooks(t *testing.T) {
	for name, hooks := range map[string]map[string]any{
		"string":         {"post-create": "npm ci"},
		"blank":          {"post-create": []any{"  "}},
		"base in remove": {"pre-remove": []any{"echo {base}"}},
	} {
		repo := Layer{Source: SourceRepo, Origin: "/r/.wt.toml", Values: map[string]any{"hooks": hooks}}
		_, err := Resolve(Keys("darwin"), repo)
		if err == nil || !strings.Contains(err.Error(), "hooks.") || !strings.Contains(err.Error(), "/r/.wt.toml") {
			t.Errorf("%s: err = %v, want one naming the key and .wt.toml", name, err)
		}
	}
}

func TestResolveNoRepositoryHooks(t *testing.T) {
	cfg := mustResolve(t, Keys("darwin"))
	if cfg.RepoHooks != nil || cfg.RepoFile != "" {
		t.Errorf("RepoHooks = %v, RepoFile = %q; want none", cfg.RepoHooks, cfg.RepoFile)
	}
}

func TestResolveNoEnvironmentVariableForHooks(t *testing.T) {
	reg := Keys("darwin")
	e := EnvLayer(reg, env(map[string]string{
		"WT_HOOKS_POST_CREATE": "npm ci",
		"WT_HOOKS.POST-CREATE": "npm ci",
	}))
	if len(e.Values) != 0 {
		t.Errorf("environment layer = %v, want empty", e.Values)
	}
	cfg := mustResolve(t, reg, e)
	if v, _ := cfg.Get("hooks.post-create"); v.Source != SourceDefault {
		t.Errorf("hooks.post-create = %+v", v)
	}
}

func TestResolveInvalidHookCommands(t *testing.T) {
	for _, tc := range []struct {
		name  string
		hooks map[string]any
		want  []string
	}{
		{"blank element", map[string]any{"pre-remove": []any{"  "}}, []string{`"hooks.pre-remove"`, "/u/config.toml", "empty"}},
		{"single string", map[string]any{"post-create": "npm ci"}, []string{`"hooks.post-create"`, "/u/config.toml", `["npm ci"]`}},
		{"unknown variable", map[string]any{"post-create": []any{"echo {nope}"}}, []string{`"hooks.post-create"`, "/u/config.toml", "nope"}},
		{"base outside create", map[string]any{"pre-remove": []any{"echo {base}"}}, []string{`"hooks.pre-remove"`, "/u/config.toml", "base"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			user := Layer{Source: SourceUser, Origin: "/u/config.toml", Values: map[string]any{"hooks": tc.hooks}}
			_, err := Resolve(Keys("darwin"), user)
			for _, w := range tc.want {
				if err == nil || !strings.Contains(err.Error(), w) {
					t.Errorf("error %v does not name %q", err, w)
				}
			}
		})
	}
}
