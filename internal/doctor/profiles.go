package doctor

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/jMautone/worktree-manager/internal/agent"
	"github.com/jMautone/worktree-manager/internal/launch"
	"github.com/jMautone/worktree-manager/internal/profile"
)

// Profiles checks each profile, in alphabetical order: that what it names
// exists and is of the right kind. def is default_profile. A launcher of
// another operating system is a warning, but an error for the default
// profile, whose sessions would all fail to open.
func Profiles(ps map[string]profile.Profile, def string, agents map[string]agent.Agent, ls map[string]launch.Launcher, goos string) []Check {
	var checks []Check
	for _, name := range slices.Sorted(maps.Keys(ps)) {
		p := ps[name]
		isDefault := name == def
		c := Check{Section: SectionProfiles, Subject: name, Status: OK}
		var errs, warns []string
		if p.Agent != "" {
			if _, ok := agents[p.Agent]; !ok {
				errs = append(errs, fmt.Sprintf("%s: no agent named %s", p.Field("agent"), p.Agent))
			}
		}
		if p.Terminal != "" {
			l, ok := ls[p.Terminal]
			switch {
			case !ok:
				errs = append(errs, fmt.Sprintf("%s: no launcher named %s", p.Field("terminal"), p.Terminal))
			case !l.Terminal():
				errs = append(errs, fmt.Sprintf("%s: %s is an editor, not a terminal", p.Field("terminal"), p.Terminal))
				c.Hints = append(c.Hints, fmt.Sprintf("set editor = %q in [profiles.%s] to open it as the editor", p.Terminal, name))
			case l.Preset != "" && !launch.Available(l.Preset, goos):
				msg := fmt.Sprintf("%s: the preset %s of %s is not available on %s", p.Field("terminal"), l.Preset, p.Terminal, osName(goos))
				if isDefault {
					errs = append(errs, msg)
				} else {
					warns = append(warns, msg)
				}
			}
		}
		if p.Editor != "" {
			l, ok := ls[p.Editor]
			switch {
			case !ok:
				errs = append(errs, fmt.Sprintf("%s: no launcher named %s", p.Field("editor"), p.Editor))
			case !l.Editor():
				errs = append(errs, fmt.Sprintf("%s: %s is a preset terminal, not an editor", p.Field("editor"), p.Editor))
			}
		}
		switch {
		case len(errs) > 0:
			c.Status, c.Message = Error, strings.Join(append(errs, warns...), "; ")
		case len(warns) > 0:
			c.Status, c.Message = Warning, strings.Join(warns, "; ")
			c.Hints = append(c.Hints, "it opens nothing on this machine; use --no-launch, or another profile")
		default:
			c.Message = declared(p)
		}
		if isDefault {
			c.Message = "default profile; " + c.Message
		}
		checks = append(checks, c)
	}
	return checks
}

// declared lists what a profile declares, or says that it is empty.
func declared(p profile.Profile) string {
	var parts []string
	for _, f := range []struct{ name, value string }{{"agent", p.Agent}, {"terminal", p.Terminal}, {"editor", p.Editor}} {
		if f.value != "" {
			parts = append(parts, f.name+" "+f.value)
		}
	}
	if events := p.Hooks.Events(); len(events) > 0 {
		names := make([]string, len(events))
		for i, e := range events {
			names[i] = string(e)
		}
		parts = append(parts, "hooks "+strings.Join(names, " "))
	}
	if len(parts) == 0 {
		return "empty"
	}
	return strings.Join(parts, ", ")
}

// HookCommand is a command of the repository file's hooks.
type HookCommand struct {
	Event, Command string
}

// Named is a name a record gives, with the worktree whose record it is.
type Named struct {
	Worktree, Name string
}

// Unreadable is a record that cannot be read.
type Unreadable struct {
	Worktree, File, Reason string
}

// RepoFact is what the command found in the repository of the working
// directory.
type RepoFact struct {
	// Hooks is the number of commands the repository file's hooks declare;
	// NotApproved those not approved yet.
	Hooks       int
	NotApproved []HookCommand
	Worktrees   int
	Prunable    []string // names of the worktrees whose directory is gone
	Records     int
	// Orphans are the records whose worktree git no longer knows, by their
	// directory in the store.
	Orphans        []string
	Unreadable     []Unreadable
	MissingProfile []Named
	MissingAgent   []Named
}

// Repository checks the repository of the working directory.
func Repository(r RepoFact) []Check {
	var checks []Check
	check := func(subject string, s Status, msg string, hints ...string) {
		checks = append(checks, Check{Section: SectionRepository, Subject: subject, Status: s, Message: msg, Hints: hints})
	}
	if r.Hooks > 0 {
		if len(r.NotApproved) == 0 {
			check("hooks", OK, plural(r.Hooks, "repository hook command approved", "repository hook commands approved"))
		} else {
			cmds := make([]string, len(r.NotApproved))
			for i, h := range r.NotApproved {
				cmds[i] = h.Event + " " + h.Command
			}
			check("hooks", Warning,
				fmt.Sprintf("%d of %s not approved: %s", len(r.NotApproved), plural(r.Hooks, "repository hook command", "repository hook commands"), strings.Join(cmds, ", ")),
				"see them with wt hook list", "approve them with wt hook approve")
		}
	}
	if len(r.Prunable) > 0 {
		check("worktrees", Warning,
			fmt.Sprintf("%s: %s", plural(len(r.Prunable), "worktree whose directory is gone", "worktrees whose directory is gone"), strings.Join(r.Prunable, ", ")),
			"forget them with wt prune")
	} else {
		check("worktrees", OK, plural(r.Worktrees, "worktree", "worktrees"))
	}
	n := len(checks)
	if len(r.Orphans) > 0 {
		check("sessions", Warning,
			fmt.Sprintf("%s: %s", plural(len(r.Orphans), "record of a worktree git no longer knows", "records of worktrees git no longer knows"), strings.Join(r.Orphans, ", ")),
			"wt prune archives them")
	}
	if len(r.Unreadable) > 0 {
		parts := make([]string, len(r.Unreadable))
		for i, u := range r.Unreadable {
			parts[i] = fmt.Sprintf("%s (%s): %s", u.Worktree, u.File, u.Reason)
		}
		check("sessions", Warning, "cannot read the record of "+strings.Join(parts, "; "))
	}
	for _, m := range []struct {
		list []Named
		what string
		hint string
	}{
		{r.MissingProfile, "profile", "give it another one with wt resume <name> --profile <profile>"},
		{r.MissingAgent, "agent", "give it another one with wt resume <name> --agent=<agent>"},
	} {
		if len(m.list) == 0 {
			continue
		}
		parts := make([]string, len(m.list))
		for i, x := range m.list {
			parts[i] = fmt.Sprintf("%s records the %s %s, which is not defined", x.Worktree, m.what, x.Name)
		}
		check("sessions", Warning, strings.Join(parts, "; "), m.hint)
	}
	if len(checks) == n {
		check("sessions", OK, plural(r.Records, "session record", "session records"))
	}
	return checks
}
