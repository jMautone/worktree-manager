package config

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
)

// Source names the layer an effective value came from.
type Source string

// The layers, from lowest to highest precedence.
const (
	SourceDefault Source = "default"
	SourceUser    Source = "user"
	SourceRepo    Source = "repo"
	// SourceProfile is the layer of a session's profile: its agent. Its
	// hooks are kept apart, in Config.ProfileHooks.
	SourceProfile Source = "profile"
	SourceEnv     Source = "env"
)

var precedence = []Source{SourceDefault, SourceUser, SourceRepo, SourceProfile, SourceEnv}

// Layer is one source of values, already read and decoded.
type Layer struct {
	Source Source
	Origin string // the file the values came from; unused for SourceEnv
	Values map[string]any
	// Profile names the profile of a SourceProfile layer, whose Values are
	// keys of the registry, already flat: agent and hooks.<event>.
	Profile string
}

// Value is the effective value of one key.
type Value struct {
	Key    string
	Value  any
	Source Source
	Origin string // file path or environment variable; empty for defaults
}

// Config is the resolved configuration.
type Config struct {
	Values   []Value // in registry order
	Warnings []string
	// RepoHooks are the values the repository file sets for keys marked
	// RepoApart, validated, by key; RepoFile is that file. Nil when the
	// repository file sets none.
	RepoHooks map[string][]string
	RepoFile  string
	// Profile is the profile whose layer this configuration has, "" for
	// none, and ProfileHooks its hooks by key (hooks.<event>), which run
	// after the repository's.
	Profile      string
	ProfileHooks map[string][]string

	entries map[string][]string // named table -> entry names, sorted
	reg     Registry
	layers  []Layer // as given to Resolve, for WithProfile
}

// Entries returns the names of the entries of a named table, sorted.
func (c *Config) Entries(table string) []string {
	return slices.Clone(c.entries[table])
}

// Get returns the effective value of key.
func (c *Config) Get(key string) (Value, bool) {
	for _, v := range c.Values {
		if v.Key == key {
			return v, true
		}
	}
	return Value{}, false
}

// EnvVar is the environment variable that sets key: WT_ and the key in upper
// case, with each . as _ (WT_SESSION_ARCHIVE).
func EnvVar(key string) string {
	return "WT_" + strings.ToUpper(strings.ReplaceAll(key, ".", "_"))
}

// EnvLayer reads the environment layer: WT_<KEY> for every registered key
// but those marked NoEnv. A variable set to the empty string counts as
// unset, and WT_ variables that match no key are not read at all.
func EnvLayer(reg Registry, getenv func(string) string) Layer {
	values := map[string]any{}
	for _, k := range reg {
		if k.NoEnv {
			continue
		}
		if v := getenv(EnvVar(k.Name)); v != "" {
			values[k.Name] = v
		}
	}
	return Layer{Source: SourceEnv, Values: values}
}

// Resolve computes the effective configuration. Precedence comes from each
// layer's Source (default < user < repo < env), not from argument order.
//
// A value from the environment goes through the key's FromEnv, when it has
// one, before Validate: WT_CREATE_CD=0 is a boolean, while create_cd = "0" in
// a file is a string, and an error.
//
// A key whose name has a . is written in a file as a key of the table named
// by the part before the .: hooks.post-create is post-create in [hooks].
// Such a table is read as its keys, so an unknown key of it is named
// hooks.<key> in its warning.
//
// An unknown key in a file, and a key the repository file may not set, are
// ignored with a warning. A value of the wrong type fails with an error naming
// the key and where it was set, even when a higher layer overrides it: a
// broken file should be fixed, not silently shadowed.
func Resolve(reg Registry, layers ...Layer) (*Config, error) {
	layers = slices.Clone(layers)
	sort.SliceStable(layers, func(i, j int) bool {
		return slices.Index(precedence, layers[i].Source) < slices.Index(precedence, layers[j].Source)
	})

	cfg := &Config{entries: map[string][]string{}, reg: reg, layers: slices.Clone(layers)}
	for _, k := range reg {
		if k.Table == "" {
			cfg.Values = append(cfg.Values, Value{Key: k.Name, Value: k.Default, Source: SourceDefault})
		}
	}
	// The fields of the entries of named tables, by key, and the origin of
	// the first layer that defined each entry, by <table>.<entry>.
	fields := map[string]Value{}
	entryOrigin := map[string]string{}
	for _, layer := range layers {
		if layer.Source == SourceProfile {
			if err := cfg.applyProfile(reg, layer); err != nil {
				return nil, err
			}
			continue
		}
		if layer.Source != SourceEnv {
			flat, entries, warnings, err := flattenTables(reg, layer)
			if err != nil {
				return nil, err
			}
			cfg.Warnings = append(cfg.Warnings, warnings...)
			for _, e := range entries {
				if _, seen := entryOrigin[e]; !seen {
					entryOrigin[e] = layer.Origin
					continue
				}
				// An entry of a table with Whole replaces the one below.
				if table, _, _ := strings.Cut(e, "."); reg.rule(table) != nil && reg.rule(table).Whole {
					for key := range fields {
						if strings.HasPrefix(key, e+".") {
							delete(fields, key)
						}
					}
					entryOrigin[e] = layer.Origin
				}
			}
			layer.Values = flat
		}
		names := make([]string, 0, len(layer.Values))
		for name := range layer.Values {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			origin := layer.Origin
			if layer.Source == SourceEnv {
				origin = EnvVar(name)
			}
			if table, _, field, ok := reg.SplitField(name); ok && layer.Source != SourceEnv {
				k, ok := reg.Field(table, field)
				if !ok {
					cfg.Warnings = append(cfg.Warnings, fmt.Sprintf("unknown key %q in %s", name, origin))
					continue
				}
				v, err := k.Validate(layer.Values[name])
				if err != nil {
					return nil, invalidValue(name, origin, err)
				}
				if k.Unknown != nil {
					for _, u := range k.Unknown(layer.Values[name]) {
						cfg.Warnings = append(cfg.Warnings, fmt.Sprintf("unknown key %q in %s", name+"."+u, origin))
					}
				}
				fields[name] = Value{Key: name, Value: v, Source: layer.Source, Origin: origin}
				continue
			}
			k, ok := reg.Lookup(name)
			if !ok {
				w := fmt.Sprintf("unknown key %q in %s", name, origin)
				if slices.Contains(RootOnlyInProfile, name) {
					w += fmt.Sprintf("; %s belongs in a profile: [profiles.<name>]", name)
				}
				cfg.Warnings = append(cfg.Warnings, w)
				continue
			}
			if layer.Source == SourceRepo && k.RepoApart {
				v, err := k.Validate(layer.Values[name])
				if err != nil {
					return nil, invalidValue(name, origin, err)
				}
				if cfg.RepoHooks == nil {
					cfg.RepoHooks = map[string][]string{}
				}
				cfg.RepoHooks[name], cfg.RepoFile = v.([]string), origin
				continue
			}
			if layer.Source == SourceRepo && !k.InRepo {
				cfg.Warnings = append(cfg.Warnings, fmt.Sprintf("ignoring %q in %s: repository configuration may not set it", name, origin))
				continue
			}
			raw := layer.Values[name]
			var err error
			if s, ok := raw.(string); ok && layer.Source == SourceEnv && k.FromEnv != nil {
				raw, err = k.FromEnv(s)
			}
			v := raw
			if err == nil {
				v, err = k.Validate(raw)
			}
			if err != nil {
				return nil, fmt.Errorf("invalid value for %q in %s: %v", name, origin, err)
			}
			i := slices.IndexFunc(cfg.Values, func(v Value) bool { return v.Key == name })
			cfg.Values[i] = Value{Key: name, Value: v, Source: layer.Source, Origin: origin}
		}
	}
	if err := cfg.completeEntries(reg, fields, entryOrigin); err != nil {
		return nil, err
	}
	if err := cfg.checkEntries(reg, entryOrigin); err != nil {
		return nil, err
	}
	for _, k := range reg {
		if k.Check == nil || k.Table != "" {
			continue
		}
		v, _ := cfg.Get(k.Name)
		if err := k.Check(v.Value, cfg); err != nil {
			origin := v.Origin
			if origin == "" {
				origin = "the defaults"
			}
			return nil, fmt.Errorf("invalid value for %q in %s: %v", k.Name, origin, err)
		}
	}
	return cfg, nil
}

// invalidValue is the error of an invalid value of key, set in origin: a
// SubKeyError names the key of the table value.
func invalidValue(key, origin string, err error) error {
	var sub *SubKeyError
	if errors.As(err, &sub) {
		key += "." + sub.Key
	}
	return fmt.Errorf("invalid value for %q in %s: %v", key, origin, err)
}

// applyProfile applies the layer of a profile: its values for keys of the
// registry, and its hooks, kept apart in ProfileHooks.
func (c *Config) applyProfile(reg Registry, layer Layer) error {
	c.Profile = layer.Profile
	for _, name := range slices.Sorted(maps.Keys(layer.Values)) {
		k, ok := reg.Lookup(name)
		if !ok {
			return fmt.Errorf("profile layer sets %q, which is not a key", name)
		}
		v, err := k.Validate(layer.Values[name])
		if err != nil {
			return invalidValue(name, layer.Origin, err)
		}
		if k.RepoApart {
			if c.ProfileHooks == nil {
				c.ProfileHooks = map[string][]string{}
			}
			c.ProfileHooks[name] = v.([]string)
			continue
		}
		i := slices.IndexFunc(c.Values, func(v Value) bool { return v.Key == name })
		c.Values[i] = Value{Key: name, Value: v, Source: SourceProfile, Origin: layer.Origin}
	}
	return nil
}

// ProfileLayer is the layer of the profile name of c: its agent, when it
// declares one that c defines, and its hooks. An agent that c does not
// define is left out, so that it fails only where the profile's agent is
// used, not wherever the configuration is read. ok is false when c has no
// profile name.
func (c *Config) ProfileLayer(name string) (layer Layer, ok bool) {
	if !slices.Contains(c.Entries("profiles"), name) {
		return Layer{}, false
	}
	prefix := "profiles." + name + "."
	values := map[string]any{}
	origin := ""
	if v, _ := c.Get(prefix + "agent"); v.Value != "" {
		origin = v.Origin
		if a := v.Value.(string); slices.Contains(c.Entries("agents"), a) {
			values["agent"] = a
		}
	}
	if v, _ := c.Get(prefix + "hooks"); len(v.Value.(HookTable)) > 0 {
		origin = v.Origin
		for e, commands := range v.Value.(HookTable) {
			values["hooks."+e] = commands
		}
	}
	if origin == "" {
		origin = "the profile"
	}
	return Layer{Source: SourceProfile, Origin: fmt.Sprintf("%s [profiles.%s]", origin, name), Values: values, Profile: name}, true
}

// WithProfile resolves again the layers of c with the layer of the profile
// name. Its warnings are those of c, which were already reported. ok is
// false when c defines no profile name; c is then returned as is.
func (c *Config) WithProfile(name string) (*Config, bool, error) {
	layer, ok := c.ProfileLayer(name)
	if !ok {
		return c, false, nil
	}
	layers := make([]Layer, 0, len(c.layers)+1)
	for _, l := range c.layers {
		if l.Source != SourceProfile {
			layers = append(layers, l)
		}
	}
	out, err := Resolve(c.reg, append(layers, layer)...)
	if err != nil {
		return nil, false, err
	}
	out.Warnings = nil
	return out, true, nil
}

// completeEntries appends to c.Values every field of every entry of every
// named table, by table, then entry name, then field order: the value a
// layer set, or the field's default. An entry that misses a required field
// is an error.
func (c *Config) completeEntries(reg Registry, fields map[string]Value, entryOrigin map[string]string) error {
	for _, table := range reg.NamedTables() {
		var names []string
		for key := range entryOrigin {
			if t, entry, ok := strings.Cut(key, "."); ok && t == table {
				names = append(names, entry)
			}
		}
		sort.Strings(names)
		c.entries[table] = names
		for _, entry := range names {
			for _, k := range reg.fields(table) {
				key := table + "." + entry + "." + k.Name
				v, ok := fields[key]
				if !ok {
					if k.Required {
						return fmt.Errorf("missing %q in %s: every entry of [%s] needs it", key, entryOrigin[table+"."+entry], table)
					}
					v = Value{Key: key, Value: k.Default, Source: SourceDefault}
				}
				c.Values = append(c.Values, v)
			}
		}
	}
	return nil
}

// checkEntries runs the Check of each named table's rule on each of its
// entries, in table and entry order.
func (c *Config) checkEntries(reg Registry, entryOrigin map[string]string) error {
	for _, table := range reg.NamedTables() {
		rule := reg.rule(table)
		if rule == nil || rule.Check == nil {
			continue
		}
		for _, entry := range c.entries[table] {
			fields := map[string]any{}
			for _, k := range reg.fields(table) {
				v, _ := c.Get(table + "." + entry + "." + k.Name)
				fields[k.Name] = v.Value
			}
			if err := rule.Check(fields); err != nil {
				origin := entryOrigin[table+"."+entry]
				if origin == "" {
					origin = "the defaults"
				}
				return fmt.Errorf("invalid entry %q in %s: %v", table+"."+entry, origin, err)
			}
		}
	}
	return nil
}

// flattenTables replaces each table of a file layer whose name the registry
// uses as a prefix, such as [hooks], by its keys: post-create in [hooks]
// becomes hooks.post-create. Any other value under that name is an error.
//
// A named table, such as [agents], becomes the fields of its entries:
// command in [agents.claude] becomes agents.claude.command. Its value must
// be a table of tables, and each entry's name must be valid. In the
// repository file a named table is not read at all: it is dropped with a
// warning. entries are the <table>.<entry> the layer defines, sorted, even
// those with no field, so that a missing required field is reported. The
// layer's own map is not changed.
func flattenTables(reg Registry, layer Layer) (values map[string]any, entries, warnings []string, err error) {
	values = maps.Clone(layer.Values)
	for _, table := range tables(reg) {
		v, ok := values[table]
		if !ok {
			continue
		}
		t, ok := v.(map[string]any)
		if !ok {
			example, _ := strings.CutPrefix(reg.firstIn(table), table+".")
			return nil, nil, nil, fmt.Errorf("invalid value for %q in %s: expected a table, got %s; write it as [%s] with keys such as %s",
				table, layer.Origin, describe(v), table, example)
		}
		delete(values, table)
		for k, kv := range t {
			values[table+"."+k] = kv
		}
	}
	for _, table := range reg.NamedTables() {
		v, ok := values[table]
		if !ok {
			continue
		}
		delete(values, table)
		t, ok := v.(map[string]any)
		if !ok {
			return nil, nil, nil, fmt.Errorf("invalid value for %q in %s: expected a table of tables, got %s; write each entry as [%s.<name>]",
				table, layer.Origin, describe(v), table)
		}
		if layer.Source == SourceRepo {
			warnings = append(warnings, fmt.Sprintf("ignoring %q in %s: repository configuration may not set it", table, layer.Origin))
			continue
		}
		for entry, ev := range t {
			name := table + "." + entry
			if err := ValidEntryName(entry); err != nil {
				return nil, nil, nil, fmt.Errorf("invalid name %q in %s: %v", name, layer.Origin, err)
			}
			fieldsOf, ok := ev.(map[string]any)
			if !ok {
				return nil, nil, nil, fmt.Errorf("invalid value for %q in %s: expected a table, got %s; write it as [%s]",
					name, layer.Origin, describe(ev), name)
			}
			entries = append(entries, name)
			for f, fv := range fieldsOf {
				values[name+"."+f] = fv
			}
		}
	}
	sort.Strings(entries)
	return values, entries, warnings, nil
}

// tables are the names before the . of the registry's keys, in order.
func tables(reg Registry) []string {
	var names []string
	for _, k := range reg {
		if table, _, ok := strings.Cut(k.Name, "."); ok && !slices.Contains(names, table) {
			names = append(names, table)
		}
	}
	return names
}

// firstIn is the first key of the table, as hooks.pre-create.
func (r Registry) firstIn(table string) string {
	for _, k := range r {
		if strings.HasPrefix(k.Name, table+".") {
			return k.Name
		}
	}
	return ""
}
