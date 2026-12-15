package integration

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// The events of wt that a hook reports (see the session package).
const (
	Start   = "start"
	Prompt  = "prompt"
	Stop    = "stop"
	Failure = "failure"
	End     = "end"
)

// events is the order in which wt's events are installed.
var events = []string{Start, Prompt, Stop, Failure, End}

// Prefix starts the command line of every hook wt installs; it is how wt
// tells its entries from the user's.
const Prefix = "git-wt agent hook "

// Line is the command line of the hook of agent for the event e.
func Line(agent, e string) string { return Prefix + agent + " " + e }

// Integration is what wt installs for one agent.
type Integration struct {
	Name string
	// Owned: the whole file is wt's. Otherwise wt owns only its entries
	// under the key hooks of a JSON object.
	Owned bool
	// Events maps wt's events to the agent's; an event the agent lacks is
	// not in it.
	Events map[string]string
	// file is the path of the file, from the home directory and the
	// environment.
	file func(home string, getenv func(string) string) string
	// handler is the entry of the hook for wt's event e, in a shared file.
	handler func(e string) object
	// content is the whole file, for an owned one.
	content func() []byte
}

// File is the path of the integration's file for the user whose home is
// home, with the environment getenv.
func (in Integration) File(home string, getenv func(string) string) string {
	return in.file(home, getenv)
}

// Names are the agents that have an integration, in alphabetical order.
func Names() []string {
	names := make([]string, len(all))
	for i, in := range all {
		names[i] = in.Name
	}
	return names
}

// Lookup is the integration of agent.
func Lookup(agent string) (Integration, bool) {
	for _, in := range all {
		if in.Name == agent {
			return in, true
		}
	}
	return Integration{}, false
}

//go:embed wt.js
var opencodePlugin []byte

func homeOr(getenv func(string) string, key, home string, rest ...string) string {
	if v := getenv(key); v != "" {
		return filepath.Join(append([]string{v}, rest...)...)
	}
	return filepath.Join(append([]string{home}, rest...)...)
}

// command is a handler of type command whose timeout is in the agent's unit.
func command(line string, extra ...member) object {
	return append(object{{"type", "command"}, {"command", line}}, extra...)
}

var all = []Integration{
	{
		Name:   "claude",
		Events: map[string]string{Start: "SessionStart", Prompt: "UserPromptSubmit", Stop: "Stop", Failure: "StopFailure", End: "SessionEnd"},
		file: func(home string, _ func(string) string) string {
			return filepath.Join(home, ".claude", "settings.json")
		},
		handler: func(e string) object {
			return command(Line("claude", e), member{"timeout", json.Number("5")})
		},
	},
	{
		Name:   "codex",
		Events: map[string]string{Start: "SessionStart", Prompt: "UserPromptSubmit", Stop: "Stop", End: "SessionEnd"},
		file: func(home string, getenv func(string) string) string {
			return homeOr(getenv, "CODEX_HOME", filepath.Join(home, ".codex"), "hooks.json")
		},
		handler: func(e string) object {
			// SessionEnd allows at most 3 seconds.
			timeout := "5"
			if e == End {
				timeout = "3"
			}
			return command(Line("codex", e),
				member{"commandWindows", Line("codex", e)},
				member{"timeout", json.Number(timeout)})
		},
	},
	{
		Name:   "copilot",
		Owned:  true,
		Events: map[string]string{Start: "sessionStart", Prompt: "userPromptSubmitted", Stop: "agentStop", End: "sessionEnd"},
		file: func(home string, getenv func(string) string) string {
			return homeOr(getenv, "COPILOT_HOME", filepath.Join(home, ".copilot"), "hooks", "wt.json")
		},
	},
	{
		Name:   "gemini",
		Events: map[string]string{Start: "SessionStart", Prompt: "BeforeAgent", Stop: "AfterAgent", End: "SessionEnd"},
		file: func(home string, _ func(string) string) string {
			return filepath.Join(home, ".gemini", "settings.json")
		},
		handler: func(e string) object {
			// Gemini counts timeouts in milliseconds.
			return append(object{{"name", "wt"}}, command(Line("gemini", e), member{"timeout", json.Number("5000")})...)
		},
	},
	{
		Name:    "opencode",
		Owned:   true,
		Events:  map[string]string{Start: "session.created", Prompt: "chat.message", Stop: "session.idle"},
		content: func() []byte { return slices.Clone(opencodePlugin) },
		file: func(home string, _ func(string) string) string {
			return filepath.Join(home, ".config", "opencode", "plugins", "wt.js")
		},
	},
}

func init() {
	copilot := &all[2]
	copilot.content = func() []byte {
		hooks := object{}
		for _, e := range events {
			name, ok := copilot.Events[e]
			if !ok {
				continue
			}
			line := Line("copilot", e)
			hooks = append(hooks, member{name, []any{object{
				{"type", "command"}, {"bash", line}, {"powershell", line}, {"timeoutSec", json.Number("5")},
			}}})
		}
		return format(object{{"version", json.Number("1")}, {"hooks", hooks}})
	}
}

// Result is what installing or uninstalling did, or would do, to a file.
type Result string

const (
	Installed    Result = "installed"
	Updated      Result = "updated"
	Unchanged    Result = "unchanged"
	Removed      Result = "removed"
	NotInstalled Result = "not_installed"
)

// FileError is a shared file that wt cannot edit.
type FileError struct{ Reason string }

func (e *FileError) Error() string { return e.Reason }

// Install is the file after installing in, from cur, its current bytes
// (nil when it does not exist), and the result. When the result is
// Unchanged, the file must not be written.
func Install(in Integration, cur []byte) ([]byte, Result, error) {
	if in.Owned {
		want := in.content()
		switch {
		case cur == nil:
			return want, Installed, nil
		case string(cur) == string(want):
			return cur, Unchanged, nil
		}
		return want, Updated, nil
	}
	o, hooks, err := sharedHooks(cur)
	if err != nil {
		return nil, "", err
	}
	had := wtEntries(hooks)
	if slices.Equal(had, wtEntries(in.desired())) {
		return cur, Unchanged, nil
	}
	hooks = strip(hooks)
	for _, e := range events {
		name, ok := in.Events[e]
		if !ok {
			continue
		}
		v, _ := hooks.get(name)
		groups, _ := v.([]any)
		groups = append(groups, object{{"hooks", []any{in.handler(e)}}})
		hooks = hooks.set(name, groups)
	}
	o = o.set("hooks", hooks)
	if len(had) == 0 {
		return format(o), Installed, nil
	}
	return format(o), Updated, nil
}

// Uninstall is the file after uninstalling in from cur: nil when the file
// must be deleted, and the result. When the result is NotInstalled, the
// file must not be touched.
func Uninstall(in Integration, cur []byte) ([]byte, Result, error) {
	if in.Owned {
		if cur == nil {
			return nil, NotInstalled, nil
		}
		return nil, Removed, nil
	}
	if cur == nil {
		return nil, NotInstalled, nil
	}
	o, hooks, err := sharedHooks(cur)
	if err != nil {
		return nil, "", err
	}
	if len(wtEntries(hooks)) == 0 {
		return cur, NotInstalled, nil
	}
	hooks = strip(hooks)
	if len(hooks) == 0 {
		o = o.without("hooks")
	} else {
		o = o.set("hooks", hooks)
	}
	return format(o), Removed, nil
}

// State is what a file says of an integration.
type State int

const (
	// Absent: the file does not exist or has no entry of wt.
	Absent State = iota
	// Current: its entries are those Install writes.
	Current
	// Outdated: it has entries of wt, but other ones.
	Outdated
)

// Status is the state of in in cur, its file's bytes (nil when it does not
// exist). A shared file wt cannot read is an error.
func Status(in Integration, cur []byte) (State, error) {
	if in.Owned {
		switch {
		case cur == nil:
			return Absent, nil
		case string(cur) == string(in.content()):
			return Current, nil
		}
		return Outdated, nil
	}
	if cur == nil {
		return Absent, nil
	}
	_, hooks, err := sharedHooks(cur)
	if err != nil {
		return Absent, err
	}
	had := wtEntries(hooks)
	switch {
	case len(had) == 0:
		return Absent, nil
	case slices.Equal(had, wtEntries(in.desired())):
		return Current, nil
	}
	return Outdated, nil
}

// desired is the object hooks that Install adds, alone.
func (in Integration) desired() object {
	hooks := object{}
	for _, e := range events {
		if name, ok := in.Events[e]; ok {
			hooks = append(hooks, member{name, []any{object{{"hooks", []any{in.handler(e)}}}}})
		}
	}
	return hooks
}

// sharedHooks parses a shared file: the object, and its hooks, empty when
// it has none. A missing file is an empty object.
func sharedHooks(cur []byte) (object, object, error) {
	if cur == nil {
		return object{}, object{}, nil
	}
	o, err := parseObject(cur)
	if err != nil {
		return nil, nil, &FileError{Reason: "not a JSON object: " + err.Error()}
	}
	v, ok := o.get("hooks")
	if !ok {
		return o, object{}, nil
	}
	hooks, ok := v.(object)
	if !ok {
		return nil, nil, &FileError{Reason: `its "hooks" is not a JSON object`}
	}
	return o, hooks, nil
}

// isWt reports whether a handler is one wt installed.
func isWt(v any) bool {
	h, ok := v.(object)
	if !ok {
		return false
	}
	for _, key := range []string{"command", "bash"} {
		if s, ok := h.get(key); ok {
			if str, ok := s.(string); ok && strings.HasPrefix(str, Prefix) {
				return true
			}
		}
	}
	return false
}

// wtEntries are the handlers of wt in hooks, each as its event and its
// JSON, sorted: what tells two installs apart.
func wtEntries(hooks object) []string {
	var out []string
	for _, ev := range hooks {
		groups, _ := ev.value.([]any)
		for _, g := range groups {
			group, ok := g.(object)
			if !ok {
				continue
			}
			v, _ := group.get("hooks")
			handlers, _ := v.([]any)
			for _, h := range handlers {
				if isWt(h) {
					out = append(out, fmt.Sprintf("%s\x00%s\x00%s", ev.key, format(group.without("hooks")), format(h)))
				}
			}
		}
	}
	slices.Sort(out)
	return out
}

// strip is hooks without the handlers of wt, and without the groups and
// events that removing them leaves empty.
func strip(hooks object) object {
	out := object{}
	for _, ev := range hooks {
		groups, ok := ev.value.([]any)
		if !ok {
			out = append(out, ev)
			continue
		}
		kept := []any{}
		removed := false
		for _, g := range groups {
			group, ok := g.(object)
			if !ok {
				kept = append(kept, g)
				continue
			}
			v, _ := group.get("hooks")
			handlers, ok := v.([]any)
			if !ok {
				kept = append(kept, g)
				continue
			}
			left := []any{}
			for _, h := range handlers {
				if isWt(h) {
					removed = true
				} else {
					left = append(left, h)
				}
			}
			switch {
			case len(left) == len(handlers):
				kept = append(kept, g)
			case len(left) > 0:
				kept = append(kept, group.set("hooks", left))
			}
		}
		if len(kept) == 0 && removed {
			continue
		}
		out = append(out, member{ev.key, kept})
	}
	return out
}
