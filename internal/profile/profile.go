package profile

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jMautone/worktree-manager/internal/config"
)

// Table is the named table of the configuration that defines profiles.
const Table = "profiles"

// Profile is one profile, as the configuration defines it. Empty fields
// are not declared.
type Profile struct {
	Name     string
	Agent    string
	Terminal string
	Editor   string
	Hooks    config.HookTable
	Origin   string // the file that defines it
}

// Field is the configuration key of the profile's field f, as
// profiles.<name>.terminal.
func (p Profile) Field(f string) string { return Table + "." + p.Name + "." + f }

// FromConfig returns the profiles of a resolved configuration, by name.
func FromConfig(cfg *config.Config) map[string]Profile {
	ps := map[string]Profile{}
	for _, name := range cfg.Entries(Table) {
		p := Profile{Name: name, Hooks: config.HookTable{}}
		get := func(f string) string {
			v, _ := cfg.Get(Table + "." + name + "." + f)
			if v.Origin != "" {
				p.Origin = v.Origin
			}
			s, _ := v.Value.(string)
			return s
		}
		p.Agent, p.Terminal, p.Editor = get("agent"), get("terminal"), get("editor")
		if v, ok := cfg.Get(Table + "." + name + ".hooks"); ok {
			if h, ok := v.Value.(config.HookTable); ok {
				p.Hooks = h
			}
			if v.Origin != "" {
				p.Origin = v.Origin
			}
		}
		ps[name] = p
	}
	return ps
}

// UsageError is a profile that --profile cannot select: exit code 2.
type UsageError struct {
	Msg  string
	Hint string
}

func (e *UsageError) Error() string { return e.Msg }

// Select returns the profile --profile names.
func Select(ps map[string]Profile, name string) (Profile, error) {
	if p, ok := ps[name]; ok {
		return p, nil
	}
	hint := "no profile is defined; see 'wt config --help' for [profiles.<name>]"
	if len(ps) > 0 {
		names := make([]string, 0, len(ps))
		for n := range ps {
			names = append(names, n)
		}
		slices.Sort(names)
		hint = "defined profiles: " + strings.Join(names, ", ")
	}
	return Profile{}, &UsageError{Msg: fmt.Sprintf("unknown profile %q", name), Hint: hint}
}

// OfSession is the profile of a session whose record names recorded ("" for
// none, or when the record cannot be read), with def the default_profile:
// the recorded profile when it is defined; none, with a warning naming it
// and the worktree, when it is not; otherwise def's, or none.
func OfSession(ps map[string]Profile, recorded, def, worktree string) (p *Profile, warning string) {
	if recorded != "" {
		if p, ok := ps[recorded]; ok {
			return &p, ""
		}
		return nil, fmt.Sprintf("profile %s of worktree %s is not defined; using no profile", recorded, worktree)
	}
	if def != "" {
		if p, ok := ps[def]; ok {
			return &p, ""
		}
	}
	return nil, ""
}

// Name is the name of p, "" for none.
func Name(p *Profile) string {
	if p == nil {
		return ""
	}
	return p.Name
}
