package config

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/jMautone/worktree-manager/internal/hook"
	"github.com/jMautone/worktree-manager/internal/session"
	"github.com/jMautone/worktree-manager/internal/template"
)

// Key declares one configuration key. Every key states its type, its default
// and whether a repository's .wt.toml may set it.
type Key struct {
	Name    string
	Type    string // for messages and docs, e.g. "string"
	Default any
	// InRepo allows the key in .wt.toml. The repository file comes from a
	// possibly untrusted clone, so this is an allowlist.
	InRepo bool
	// Validate checks a raw value (as decoded from TOML, or what FromEnv
	// returned) and returns the value to use.
	Validate func(any) (any, error)
	// FromEnv converts the text of WT_<KEY> before Validate; nil passes the
	// text as is. Files are not converted: in TOML a value has the key's type.
	FromEnv func(string) (any, error)
	// NoEnv means no environment variable sets the key. WT_HOOKS.POST-CREATE
	// is not a variable name sh accepts, and the keys of a table are written
	// in a file.
	NoEnv bool
	// RepoApart keeps a value of the repository file out of the layers: it
	// is validated and kept in Config.RepoHooks, and the effective value
	// stays the user's. A repository's hooks are added to the user's, and
	// run only once approved, rather than replacing them.
	RepoApart bool
	// Table makes the key a field of a named table: Name is the field, and
	// the key is <Table>.<entry>.<Name> for every entry of the table, such
	// as agents.claude.command. A field is never set by the environment nor
	// by the repository file.
	Table string
	// Required fails an entry of the table that does not set the field.
	Required bool
	// Check validates the effective value against the rest of the resolved
	// configuration, once every layer is applied; nil checks nothing. Its
	// error names neither the key nor the origin: Resolve adds them.
	Check func(v any, cfg *Config) error
	// Rule, on a field of a named table, applies to the whole table: the
	// first field that has one gives it.
	Rule *TableRule
	// Unknown, on a key whose value is a table, returns the keys of the
	// value that the key does not know, sorted: Validate leaves them out,
	// and Resolve warns about each as <key>.<name>. nil knows every key.
	Unknown func(v any) []string
}

// SubKeyError is an invalid value of one key of a table value, such as the
// event post-create of a profile's hooks: Resolve names the key as
// <key>.<Key>.
type SubKeyError struct {
	Key string
	Err error
}

func (e *SubKeyError) Error() string { return e.Err.Error() }

// TableRule is what a named table asks of its entries beyond the rules of
// each field.
type TableRule struct {
	// Whole makes an entry that a file layer defines replace the entry of
	// the same name of the layers below, rather than set its fields one by
	// one: the user's [launchers.warp] with plugin = "x" is not also the
	// preset's preset = "warp".
	Whole bool
	// Check validates an entry once every layer is applied, given its
	// fields by name, each set or at its default. Its error names neither
	// the entry nor the origin: Resolve adds them.
	Check func(fields map[string]any) error
}

// rule returns the rule of the named table, nil when it has none.
func (r Registry) rule(table string) *TableRule {
	for _, k := range r {
		if k.Table == table && k.Rule != nil {
			return k.Rule
		}
	}
	return nil
}

// Registry is the ordered set of known keys. It is passed to Resolve rather
// than read from a global, so tests can declare keys the product does not
// have yet.
type Registry []Key

// Lookup returns the key with the given name, among the keys that are not
// fields of a named table.
func (r Registry) Lookup(name string) (Key, bool) {
	for _, k := range r {
		if k.Table == "" && k.Name == name {
			return k, true
		}
	}
	return Key{}, false
}

// Field returns the field of the named table.
func (r Registry) Field(table, field string) (Key, bool) {
	for _, k := range r {
		if k.Table != "" && k.Table == table && k.Name == field {
			return k, true
		}
	}
	return Key{}, false
}

// Names returns the names of the keys that are not fields of a named
// table, in registry order.
func (r Registry) Names() []string {
	var names []string
	for _, k := range r {
		if k.Table == "" {
			names = append(names, k.Name)
		}
	}
	return names
}

// NamedTables are the named tables the registry declares fields of, in
// order.
func (r Registry) NamedTables() []string {
	var names []string
	for _, k := range r {
		if k.Table != "" && !slices.Contains(names, k.Table) {
			names = append(names, k.Table)
		}
	}
	return names
}

// fields are the fields of the named table, in registry order.
func (r Registry) fields(table string) []Key {
	var keys []Key
	for _, k := range r {
		if k.Table == table {
			keys = append(keys, k)
		}
	}
	return keys
}

// SplitField splits <table>.<entry>.<field> when table is a named table of
// the registry. The entry and the field may be anything: whether they exist
// is for the caller to say.
func (r Registry) SplitField(name string) (table, entry, field string, ok bool) {
	table, rest, found := strings.Cut(name, ".")
	if !found || !slices.Contains(r.NamedTables(), table) {
		return "", "", "", false
	}
	i := strings.LastIndex(rest, ".")
	if i <= 0 || i == len(rest)-1 {
		return "", "", "", false
	}
	return table, rest[:i], rest[i+1:], true
}

// ValidEntryName checks the name of an entry of a named table: a lowercase
// letter, then lowercase letters, digits and -. The rule keeps a name typable
// in a flag and a bare key in TOML.
func ValidEntryName(name string) error {
	if name == "" {
		return errors.New("empty name")
	}
	for i, c := range name {
		switch {
		case c >= 'a' && c <= 'z':
		case i > 0 && (c >= '0' && c <= '9' || c == '-'):
		default:
			return fmt.Errorf("%q must start with a lowercase letter and have only lowercase letters, digits and -", name)
		}
	}
	return nil
}

// Keys returns the registry of every key wt knows. goos decides what an
// absolute path is and how a list is split in the environment, so the rules
// of every OS are testable from any OS.
func Keys(goos string) Registry {
	reg := Registry{
		{
			Name: "default_base",
			Type: "string",
			// Empty means the repository's default branch, resolved by the
			// command that consumes the key.
			Default:  "",
			InRepo:   true,
			Validate: validateString,
		},
		{
			Name: "worktree_path",
			Type: "template",
			// {name}, not {branch}: wt cd <name> finds what wt create made,
			// whatever -b or branch_prefix chose for the branch.
			Default:  "{repo_parent}/{repo}.worktrees/{name|sanitize}",
			InRepo:   true,
			Validate: validateTemplate,
		},
		{
			Name:     "branch_prefix",
			Type:     "string",
			Default:  "",
			InRepo:   true,
			Validate: validateString,
		},
		{
			Name:     "fetch_before_create",
			Type:     "boolean",
			Default:  true,
			InRepo:   true,
			Validate: validateBool,
			FromEnv:  parseBoolEnv,
		},
		{
			Name: "create_cd",
			Type: "boolean",
			// Whether wt create moves the shell is a preference of whoever
			// uses the terminal, not of the repository.
			Default:  true,
			InRepo:   false,
			Validate: validateBool,
			FromEnv:  parseBoolEnv,
		},
		{
			Name: "repos_root",
			Type: "path list",
			// No roots, no workspace: wt behaves as it did before it had one.
			Default: []string{},
			// Where wt searches is the user's machine, not the repository's.
			InRepo:   false,
			Validate: validatePathList(goos),
			FromEnv:  splitPathList(goos),
		},
		{
			Name:     "repos_depth",
			Type:     "integer",
			Default:  1,
			InRepo:   false,
			Validate: validateIntRange(1, 3),
			FromEnv:  parseIntEnv,
		},
		{
			Name: "agent",
			Type: "string",
			// No default agent: wt knows no tool until the user names one.
			Default:  "",
			InRepo:   false,
			Validate: validateString,
			Check:    checkEntry("agents", "agent"),
		},
		{
			Name: "default_profile",
			Type: "string",
			// No default profile: without one, wt opens nothing and runs
			// no agent of its own accord.
			Default:  "",
			InRepo:   false,
			Validate: validateString,
			Check:    checkEntry("profiles", "profile"),
		},
	}
	for _, e := range hook.Events {
		reg = append(reg, Key{
			Name:    e.Key(),
			Type:    "command list",
			Default: []string{},
			// A repository's hooks run code from a clone: they are kept
			// apart, and run only once approved.
			InRepo:    false,
			RepoApart: true,
			Validate:  validateCommands(e),
			NoEnv:     true,
		})
	}
	reg = append(reg,
		Key{
			Name: "session.archive",
			Type: "boolean",
			// Whether a removed worktree's session is kept is the user's
			// choice: a repository must not delete what the user wrote.
			Default:  true,
			InRepo:   false,
			Validate: validateBool,
			FromEnv:  parseBoolEnv,
		},
		Key{
			// Which tools the MCP server exposes is the user's choice: a
			// repository must not open a tool an agent could misuse.
			Name:     "mcp.tools",
			Type:     "group list",
			Default:  []string{"read", "sessions"},
			InRepo:   false,
			Validate: validateGroups,
			FromEnv:  splitCommaList,
		},
		Key{
			// Each alias names a command line of the user's (the
			// aliases-plugins capability). A repository may not declare
			// one: it would be code that runs without approval.
			Name:     "aliases",
			Type:     "string table",
			Default:  map[string]string{},
			InRepo:   false,
			Validate: validateAliases,
			NoEnv:    true,
		},
		Key{
			Table:    "agents",
			Name:     "command",
			Type:     "argument list",
			Required: true,
			Validate: validateArgv(false),
			NoEnv:    true,
		},
		Key{
			Table:    "agents",
			Name:     "resume",
			Type:     "argument list",
			Default:  []string{},
			Validate: validateArgv(true, session.ResumeRefVar),
			NoEnv:    true,
		},
		Key{
			Table:    "agents",
			Name:     "env",
			Type:     "string table",
			Default:  map[string]string{},
			Validate: validateStringTable,
			NoEnv:    true,
		},
		// context is added after command or resume when the session has a
		// context.md (the session-context capability).
		Key{
			Table:    "agents",
			Name:     "context",
			Type:     "argument list",
			Default:  []string{},
			Validate: validateArgv(true),
			NoEnv:    true,
		},
		// prompt is added after command and context when the agent starts
		// with a task; {prompt} is the task, and is valid only here.
		Key{
			Table:    "agents",
			Name:     "prompt",
			Type:     "argument list",
			Default:  []string{},
			Validate: validateArgv(true, session.PromptVar),
			NoEnv:    true,
		},
		// detect is what wt doctor runs to tell whether the agent works on
		// this machine. It runs outside any worktree, so it is not a
		// template: its elements are used as written.
		Key{
			Table:    "agents",
			Name:     "detect",
			Type:     "argument list",
			Default:  []string{},
			Validate: validatePlainArgv,
			NoEnv:    true,
		},
		Key{
			Table:    "launchers",
			Name:     "preset",
			Type:     "string",
			Default:  "",
			Validate: validatePreset,
			NoEnv:    true,
			// A launcher is one of three forms: the user's entry is the
			// form it chose, never a mix with a preset's.
			Rule: &TableRule{Whole: true, Check: checkLauncher},
		},
		Key{
			Table:    "launchers",
			Name:     "command",
			Type:     "argument list",
			Default:  []string{},
			Validate: validateLauncherArgv,
			NoEnv:    true,
		},
		Key{
			Table:    "launchers",
			Name:     "plugin",
			Type:     "string",
			Default:  "",
			Validate: validatePluginName,
			NoEnv:    true,
		},
		// A profile names agents and launchers; whether they exist is
		// checked when the profile is used, since a configuration shared
		// between machines names launchers of another OS.
		Key{
			Table:    "profiles",
			Name:     "agent",
			Type:     "string",
			Default:  "",
			Validate: validateOptionalName,
			NoEnv:    true,
		},
		Key{
			Table:    "profiles",
			Name:     "terminal",
			Type:     "string",
			Default:  "",
			Validate: validateOptionalName,
			NoEnv:    true,
		},
		Key{
			Table:    "profiles",
			Name:     "editor",
			Type:     "string",
			Default:  "",
			Validate: validateOptionalName,
			NoEnv:    true,
		},
		Key{
			Table:    "profiles",
			Name:     "hooks",
			Type:     "hook table",
			Default:  HookTable{},
			Validate: validateHookTable,
			Unknown:  unknownEvents,
			NoEnv:    true,
		},
	)
	return reg
}

// RootOnlyInProfile are the keys that exist only in a profile: at the root
// of a file, their warning says where they belong.
var RootOnlyInProfile = []string{"terminal", "editor"}

// HookTable is the hooks of a profile: commands by event name, such as
// post-create.
type HookTable map[string][]string

// Events are the events of t, in the order of hook.Events.
func (t HookTable) Events() []hook.Event {
	var events []hook.Event
	for _, e := range hook.Events {
		if _, ok := t[string(e)]; ok {
			events = append(events, e)
		}
	}
	return events
}

// validateOptionalName accepts "" or the name of an entry of a named table.
func validateOptionalName(v any) (any, error) {
	s, err := validateString(v)
	if err != nil {
		return nil, err
	}
	if n := s.(string); n != "" {
		if err := ValidEntryName(n); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// validateHookTable accepts a table of command lists by event, each
// validated as the key hooks.<event>. Keys that are not events are left
// out: unknownEvents names them. The value is a HookTable, never nil;
// an event with an empty list is left out too.
func validateHookTable(v any) (any, error) {
	var raw map[string]any
	switch v := v.(type) {
	case HookTable:
		raw = map[string]any{}
		for k, c := range v {
			raw[k] = c
		}
	case map[string]any:
		raw = v
	default:
		return nil, fmt.Errorf("expected a table of command lists by event, got %s", describe(v))
	}
	out := HookTable{}
	for _, e := range hook.Events {
		c, ok := raw[string(e)]
		if !ok {
			continue
		}
		commands, err := validateCommands(e)(c)
		if err != nil {
			return nil, &SubKeyError{Key: string(e), Err: err}
		}
		if list := commands.([]string); len(list) > 0 {
			out[string(e)] = list
		}
	}
	return out, nil
}

// unknownEvents are the keys of a hook table that are not events, sorted.
func unknownEvents(v any) []string {
	t, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	var names []string
	for k := range t {
		if !slices.Contains(hook.Events, hook.Event(k)) {
			names = append(names, k)
		}
	}
	sort.Strings(names)
	return names
}

// LauncherPresets are the presets of launchers, on every OS: a configuration
// shared between machines names them all, and a preset of another OS fails
// only when it is used.
var LauncherPresets = []string{"pwsh", "terminal", "warp"}

// LauncherVars are the variables of a launcher's command: those of the
// hooks of cd, the session's title, and argv, the argv of the session.
func LauncherVars() template.Vars {
	v := hook.TemplateVars(hook.PreCD)
	v.Names = append(slices.Clone(v.Names), "title", "argv")
	return v
}

// ArgsVar is the variable of an alias that holds its arguments.
const ArgsVar = "args"

// AliasVars are the variables of an alias's command line: those of the
// hooks of every event, the worktree's state, and args.
func AliasVars() template.Vars {
	v := hook.TemplateVars(hook.PreCD)
	v.Names = append(slices.Clone(v.Names), ArgsVar)
	return v
}

// validateAliases accepts the table of aliases: a valid name and a
// non-blank command line template with AliasVars for each. An error names
// the alias as a SubKeyError, so that it reads aliases.<name>.
func validateAliases(v any) (any, error) {
	t, err := validateStringTable(v)
	if err != nil {
		return nil, err
	}
	aliases := t.(map[string]string)
	vars := AliasVars()
	for _, name := range slices.Sorted(maps.Keys(aliases)) {
		if err := ValidEntryName(name); err != nil {
			return nil, &SubKeyError{Key: name, Err: fmt.Errorf("invalid alias name: %v", err)}
		}
		line := aliases[name]
		if strings.TrimSpace(line) == "" {
			return nil, &SubKeyError{Key: name, Err: errors.New("empty command line")}
		}
		if _, err := template.ParseVars(line, vars); err != nil {
			return nil, &SubKeyError{Key: name, Err: err}
		}
	}
	return aliases, nil
}

// argvElement matches an element that is only the expression {argv}.
var argvElement = regexp.MustCompile(`^\{\s*argv\s*\}$`)

// validateLauncherArgv accepts a launcher's command: a program and its
// arguments, each a template with LauncherVars, where {argv}, when used,
// is a whole element, which the launch replaces with the argv's elements.
func validateLauncherArgv(v any) (any, error) {
	elems, err := stringElems(v)
	if err != nil {
		return nil, err
	}
	if len(elems) == 0 {
		return nil, errors.New("must have at least the program")
	}
	vars := LauncherVars()
	for i, s := range elems {
		if strings.TrimSpace(s) == "" {
			return nil, fmt.Errorf("element %d is empty", i+1)
		}
		t, err := template.ParseVars(s, vars)
		if err != nil {
			return nil, fmt.Errorf("element %d: %w", i+1, err)
		}
		if usesArgv(t) && !argvElement.MatchString(s) {
			return nil, fmt.Errorf("element %d: {argv} must be a whole element, as \"{argv}\"", i+1)
		}
	}
	return slices.Clone(elems), nil
}

// usesArgv reports whether the template uses {argv}: rendering it with two
// values of argv gives two texts.
func usesArgv(t *template.Template) bool {
	return t.Render(map[string]string{"argv": "\x01"}) != t.Render(map[string]string{"argv": "\x02"})
}

func validatePreset(v any) (any, error) {
	s, err := validateString(v)
	if err != nil {
		return nil, err
	}
	if p := s.(string); p != "" && !slices.Contains(LauncherPresets, p) {
		return nil, fmt.Errorf("no preset named %q; presets: %s", p, strings.Join(LauncherPresets, ", "))
	}
	return s, nil
}

// pluginName is the <x> of a program wt-launch-<x>.
var pluginName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func validatePluginName(v any) (any, error) {
	s, err := validateString(v)
	if err != nil {
		return nil, err
	}
	if p := s.(string); p != "" && !pluginName.MatchString(p) {
		return nil, fmt.Errorf("%q must have only letters, digits, - and _", p)
	}
	return s, nil
}

// checkLauncher checks that an entry of [launchers] sets exactly one of
// preset, command and plugin.
func checkLauncher(fields map[string]any) error {
	n := 0
	if s, _ := fields["preset"].(string); s != "" {
		n++
	}
	if c, _ := fields["command"].([]string); len(c) > 0 {
		n++
	}
	if s, _ := fields["plugin"].(string); s != "" {
		n++
	}
	if n != 1 {
		return errors.New("set exactly one of preset, command and plugin")
	}
	return nil
}

// checkEntry checks that a non-empty value names an entry of table; what
// names the entry in the message.
func checkEntry(table, what string) func(any, *Config) error {
	return func(v any, cfg *Config) error {
		name, _ := v.(string)
		if name == "" || slices.Contains(cfg.Entries(table), name) {
			return nil
		}
		if len(cfg.Entries(table)) == 0 {
			return fmt.Errorf("no %s named %q; none is defined: write one as [%s.<name>]", what, name, table)
		}
		return fmt.Errorf("no %s named %q; defined: %s", what, name, strings.Join(cfg.Entries(table), ", "))
	}
}

// validateArgv accepts the arguments of a program: an array of strings,
// none of them blank, each a template with the variables of the hooks of
// create. Elements are kept as written: the command that runs them renders
// them. The value is a []string, never nil.
func validateArgv(allowEmpty bool, extra ...string) func(any) (any, error) {
	vars := hook.TemplateVars(hook.PostCreate)
	vars.Names = append(slices.Clone(vars.Names), extra...)
	return func(v any) (any, error) {
		elems, err := stringElems(v)
		if err != nil {
			return nil, err
		}
		if len(elems) == 0 && !allowEmpty {
			return nil, errors.New("must have at least the program")
		}
		args := make([]string, 0, len(elems))
		for i, s := range elems {
			if strings.TrimSpace(s) == "" {
				return nil, fmt.Errorf("element %d is empty", i+1)
			}
			if _, err := template.ParseVars(s, vars); err != nil {
				return nil, fmt.Errorf("element %d: %w", i+1, err)
			}
			args = append(args, s)
		}
		return args, nil
	}
}

// validatePlainArgv accepts an array of strings, possibly empty, none of
// them empty or only whitespace, kept as written.
func validatePlainArgv(v any) (any, error) {
	elems, err := stringElems(v)
	if err != nil {
		return nil, err
	}
	for i, s := range elems {
		if strings.TrimSpace(s) == "" {
			return nil, fmt.Errorf("element %d is empty", i+1)
		}
	}
	return slices.Clone(elems), nil
}

// stringElems reads an array of strings, as decoded from TOML or as
// Validate returned it.
func stringElems(v any) ([]string, error) {
	switch v := v.(type) {
	case []string:
		return v, nil
	case []any:
		elems := make([]string, len(v))
		for i, e := range v {
			s, ok := e.(string)
			if !ok {
				return nil, fmt.Errorf("expected an array of strings, element %d is %s", i+1, describe(e))
			}
			elems[i] = s
		}
		return elems, nil
	case string:
		return nil, fmt.Errorf("expected an array of strings, got a string; write it as [%q]", v)
	default:
		return nil, fmt.Errorf("expected an array of strings, got %s", describe(v))
	}
}

// validateStringTable accepts a table whose values are strings, with keys
// that are not empty and have no =, as environment variable names must. The
// value is a map[string]string, never nil.
func validateStringTable(v any) (any, error) {
	out := map[string]string{}
	switch v := v.(type) {
	case map[string]string:
		for k, s := range v {
			out[k] = s
		}
	case map[string]any:
		for k, e := range v {
			s, ok := e.(string)
			if !ok {
				return nil, fmt.Errorf("expected a table of strings, %s is %s", k, describe(e))
			}
			out[k] = s
		}
	default:
		return nil, fmt.Errorf("expected a table of strings, got %s", describe(v))
	}
	keys := make([]string, 0, len(out))
	for k := range out {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if k == "" || strings.Contains(k, "=") {
			return nil, fmt.Errorf("%q is not a variable name: it is empty or has =", k)
		}
	}
	return out, nil
}

func validateString(v any) (any, error) {
	s, ok := v.(string)
	if !ok {
		return nil, fmt.Errorf("expected a string, got %s", describe(v))
	}
	return s, nil
}

func validateNonEmptyString(v any) (any, error) {
	s, err := validateString(v)
	if err != nil {
		return nil, err
	}
	if s == "" {
		return nil, errors.New("must not be empty")
	}
	return s, nil
}

// validateTemplate accepts a worktree_path template. It returns the text,
// not the parsed template: wt config get prints the template as written, and
// the command that renders it parses it again.
func validateTemplate(v any) (any, error) {
	s, err := validateNonEmptyString(v)
	if err != nil {
		return nil, err
	}
	if _, err := template.Parse(s.(string), template.WorktreePathVars); err != nil {
		return nil, err
	}
	return s, nil
}

func validateBool(v any) (any, error) {
	b, ok := v.(bool)
	if !ok {
		return nil, fmt.Errorf("expected a boolean, got %s", describe(v))
	}
	return b, nil
}

// parseBoolEnv reads a boolean from the environment: true and false,
// ignoring case, or 1 and 0.
func parseBoolEnv(s string) (any, error) {
	switch {
	case s == "1" || strings.EqualFold(s, "true"):
		return true, nil
	case s == "0" || strings.EqualFold(s, "false"):
		return false, nil
	}
	return nil, fmt.Errorf("expected true, false, 1 or 0, got %q", s)
}

// validatePathList accepts an array of paths, each absolute for goos or
// starting with ~. Elements are kept as written: the command that uses the
// key expands ~. The value is a []string, never nil, so an empty list is []
// in JSON.
func validatePathList(goos string) func(any) (any, error) {
	return func(v any) (any, error) {
		var elems []any
		switch v := v.(type) {
		case []any:
			elems = v
		case []string:
			// What Validate returned, as in a key's default.
			for _, s := range v {
				elems = append(elems, s)
			}
		case string:
			return nil, fmt.Errorf("expected an array of strings, got a string; write it as [%q]", v)
		default:
			return nil, fmt.Errorf("expected an array of strings, got %s", describe(v))
		}
		paths := make([]string, 0, len(elems))
		for i, e := range elems {
			s, ok := e.(string)
			if !ok {
				return nil, fmt.Errorf("expected an array of strings, element %d is %s", i+1, describe(e))
			}
			if !isAbs(goos, s) && !hasTilde(goos, s) {
				return nil, fmt.Errorf("%q is not an absolute path and does not start with %s", s, tildePrefixes(goos))
			}
			paths = append(paths, s)
		}
		return paths, nil
	}
}

// validateCommands accepts the commands of event e: an array of strings,
// none of them blank, each a template with the variables of e. Elements are
// kept as written: the command that runs them renders them. The value is a
// []string, never nil, so an empty list is [] in JSON.
func validateCommands(e hook.Event) func(any) (any, error) {
	return func(v any) (any, error) {
		var elems []any
		switch v := v.(type) {
		case []any:
			elems = v
		case []string:
			// What Validate returned, as in a key's default.
			for _, s := range v {
				elems = append(elems, s)
			}
		case string:
			return nil, fmt.Errorf("expected an array of strings, got a string; write it as [%q]", v)
		default:
			return nil, fmt.Errorf("expected an array of strings, got %s", describe(v))
		}
		commands := make([]string, 0, len(elems))
		for i, el := range elems {
			s, ok := el.(string)
			if !ok {
				return nil, fmt.Errorf("expected an array of strings, element %d is %s", i+1, describe(el))
			}
			if strings.TrimSpace(s) == "" {
				return nil, fmt.Errorf("element %d is empty", i+1)
			}
			if _, err := template.ParseVars(s, hook.TemplateVars(e)); err != nil {
				return nil, fmt.Errorf("element %d: %w", i+1, err)
			}
			commands = append(commands, s)
		}
		return commands, nil
	}
}

// MCPGroups are the groups of tools of the MCP server, the values of
// mcp.tools. internal/mcp keeps the same list; a test compares them.
var MCPGroups = []string{"read", "sessions", "orchestration"}

// validateGroups accepts an array of names of groups of tools of the MCP
// server. The value is a []string, never nil, so an empty list is [] in
// JSON.
func validateGroups(v any) (any, error) {
	var elems []any
	switch v := v.(type) {
	case []any:
		elems = v
	case []string:
		for _, s := range v {
			elems = append(elems, s)
		}
	case string:
		return nil, fmt.Errorf("expected an array of strings, got a string; write it as [%q]", v)
	default:
		return nil, fmt.Errorf("expected an array of strings, got %s", describe(v))
	}
	groups := make([]string, 0, len(elems))
	for i, e := range elems {
		s, ok := e.(string)
		if !ok {
			return nil, fmt.Errorf("expected an array of strings, element %d is %s", i+1, describe(e))
		}
		if !slices.Contains(MCPGroups, s) {
			return nil, fmt.Errorf("%q is not a group of tools; the groups are %s", s, strings.Join(MCPGroups, ", "))
		}
		groups = append(groups, s)
	}
	return groups, nil
}

// splitCommaList reads a list of names from the environment, split at ,
// with the spaces around each element removed. Empty elements are
// dropped.
func splitCommaList(s string) (any, error) {
	elems := []any{}
	for _, e := range strings.Split(s, ",") {
		if e = strings.TrimSpace(e); e != "" {
			elems = append(elems, e)
		}
	}
	return elems, nil
}

// hasTilde reports whether s is ~ or starts with ~/ (or ~\ on windows).
func hasTilde(goos, s string) bool {
	return s == "~" || strings.HasPrefix(s, "~/") || goos == "windows" && strings.HasPrefix(s, `~\`)
}

// tildePrefixes names, for messages, the forms hasTilde accepts.
func tildePrefixes(goos string) string {
	if goos == "windows" {
		return `~/ or ~\`
	}
	return "~/"
}

// splitPathList reads a list of paths from the environment, split where
// PATH is: at : on macOS and Linux, and at ; on windows, where C:\x has a
// colon. Empty elements are dropped. The result goes through Validate like
// an array from a file.
func splitPathList(goos string) func(string) (any, error) {
	sep := ":"
	if goos == "windows" {
		sep = ";"
	}
	return func(s string) (any, error) {
		elems := []any{}
		for _, e := range strings.Split(s, sep) {
			if e != "" {
				elems = append(elems, e)
			}
		}
		return elems, nil
	}
}

// validateIntRange accepts an integer from lo to hi. TOML decodes integers
// as int64; the value kept is an int.
func validateIntRange(lo, hi int) func(any) (any, error) {
	return func(v any) (any, error) {
		var n int64
		switch v := v.(type) {
		case int64:
			n = v
		case int:
			// What Validate returned, as in a key's default.
			n = int64(v)
		default:
			return nil, fmt.Errorf("expected an integer, got %s", describe(v))
		}
		if n < int64(lo) || n > int64(hi) {
			return nil, fmt.Errorf("must be from %d to %d, got %d", lo, hi, n)
		}
		return int(n), nil
	}
}

// parseIntEnv reads an integer written in decimal digits from the
// environment.
func parseIntEnv(s string) (any, error) {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("expected an integer, got %q", s)
	}
	return n, nil
}

// describe names the TOML type of a decoded value.
func describe(v any) string {
	switch v.(type) {
	case string:
		return "a string"
	case int64:
		return "an integer"
	case float64:
		return "a float"
	case bool:
		return "a boolean"
	case []any:
		return "an array"
	case map[string]any:
		return "a table"
	default:
		return fmt.Sprintf("%T", v)
	}
}
