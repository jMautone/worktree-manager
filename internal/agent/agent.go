package agent

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/jMautone/worktree-manager/internal/config"
	"github.com/jMautone/worktree-manager/internal/hook"
	"github.com/jMautone/worktree-manager/internal/session"
	"github.com/jMautone/worktree-manager/internal/template"
)

// Table is the named table of the configuration that defines agents.
const Table = "agents"

// Agent is one agent, as the configuration defines it.
type Agent struct {
	Name    string
	Command []string // templates, as written
	Resume  []string // templates; empty when the agent cannot resume
	Env     map[string]string
	Context []string // templates added after Command or Resume when the session has a context
	Prompt  []string // templates added after Command and Context when the agent starts with a task
	Detect  []string // as written; empty when wt doctor only looks for the program
}

// ValidName checks an agent's name: a lowercase letter, then lowercase
// letters, digits and -.
func ValidName(name string) error { return config.ValidEntryName(name) }

// FromConfig returns the agents of a resolved configuration, by name.
func FromConfig(cfg *config.Config) map[string]Agent {
	agents := map[string]Agent{}
	for _, name := range cfg.Entries(Table) {
		a := Agent{Name: name, Env: map[string]string{}}
		if v, ok := cfg.Get(Table + "." + name + ".command"); ok {
			a.Command, _ = v.Value.([]string)
		}
		if v, ok := cfg.Get(Table + "." + name + ".resume"); ok {
			a.Resume, _ = v.Value.([]string)
		}
		if v, ok := cfg.Get(Table + "." + name + ".context"); ok {
			a.Context, _ = v.Value.([]string)
		}
		if v, ok := cfg.Get(Table + "." + name + ".prompt"); ok {
			a.Prompt, _ = v.Value.([]string)
		}
		if v, ok := cfg.Get(Table + "." + name + ".detect"); ok {
			a.Detect, _ = v.Value.([]string)
		}
		if v, ok := cfg.Get(Table + "." + name + ".env"); ok {
			if env, ok := v.Value.(map[string]string); ok {
				a.Env = env
			}
		}
		agents[name] = a
	}
	return agents
}

// UsageError is an agent that a flag cannot select: exit code 2.
type UsageError struct {
	Msg  string
	Hint string
}

func (e *UsageError) Error() string { return e.Msg }

// Select returns the agent a flag selects: the one named, or, when the
// flag gives no name (bare), the default agent def.
func Select(agents map[string]Agent, name string, bare bool, def string) (Agent, error) {
	if bare {
		if def == "" {
			return Agent{}, &UsageError{
				Msg:  "no default agent",
				Hint: "set agent in the configuration (see 'wt config --help'), or name one: --agent=<name>",
			}
		}
		name = def
	}
	if a, ok := agents[name]; ok {
		return a, nil
	}
	names := slices.Sorted(maps.Keys(agents))
	return Agent{}, &UsageError{
		Msg:  fmt.Sprintf("unknown agent %q", name),
		Hint: "defined agents: " + strings.Join(names, ", "),
	}
}

// WithContext is argv, an agent's command or resume, followed by its
// context arguments when the session has a context (hasContext).
func WithContext(argv []string, a Agent, hasContext bool) []string {
	if !hasContext || len(a.Context) == 0 {
		return argv
	}
	return append(append([]string(nil), argv...), a.Context...)
}

// vars are the variables of an agent's arguments: those of the hooks of
// create, in resume also the id of the conversation, and in prompt the
// task. The configuration checks that each field uses only its own.
var vars = func() template.Vars {
	v := ResumeVars()
	v.Names = append(v.Names, session.PromptVar)
	return v
}()

// ResumeVars are the variables of the elements of an agent's resume: those
// of the hooks of create and session.ResumeRefVar.
func ResumeVars() template.Vars {
	v := hook.TemplateVars(hook.PostCreate)
	v.Names = append(slices.Clone(v.Names), session.ResumeRefVar)
	return v
}

// UsesResumeRef reports whether an element of argv uses the id of the
// conversation.
func UsesResumeRef(argv []string) bool {
	for _, src := range argv {
		if t, err := template.ParseVars(src, vars); err == nil && t.Uses(session.ResumeRefVar) {
			return true
		}
	}
	return false
}

// Argv renders each element of argv with values. The configuration already
// validated the templates; an error is returned rather than trusted away.
func Argv(argv []string, values map[string]string) ([]string, error) {
	out := make([]string, len(argv))
	for i, src := range argv {
		t, err := template.ParseVars(src, vars)
		if err != nil {
			return nil, err
		}
		out[i] = t.Render(values)
	}
	return out, nil
}

// Environ is base with env added, each variable replacing one of the same
// name; on windows, names are compared ignoring case, as Windows does. The
// variables of env are added in name order, after base.
func Environ(base []string, env map[string]string, goos string) []string {
	same := func(a, b string) bool { return a == b }
	if goos == "windows" {
		same = strings.EqualFold
	}
	out := make([]string, 0, len(base)+len(env))
	for _, kv := range base {
		name, _, _ := strings.Cut(kv, "=")
		if !slices.ContainsFunc(slices.Collect(maps.Keys(env)), func(k string) bool { return same(k, name) }) {
			out = append(out, kv)
		}
	}
	for _, k := range slices.Sorted(maps.Keys(env)) {
		out = append(out, k+"="+env[k])
	}
	return out
}
