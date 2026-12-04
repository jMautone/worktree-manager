package doctor

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jMautone/worktree-manager/internal/config"
	"github.com/jMautone/worktree-manager/internal/launch"
	"github.com/jMautone/worktree-manager/internal/profile"
)

// DetectTimeout is how long an agent's detect may run.
const DetectTimeout = "10 seconds"

// Program is a program looked for: the element of an argument list, and
// where it was found.
type Program struct {
	Elem string
	Path string // "" when not found
	// Template is set for an element that has a template expression: it
	// was not looked for.
	Template bool
}

// Found reports whether the program was found.
func (p Program) Found() bool { return p.Path != "" }

// DetectResult is what running an agent's detect gave.
type DetectResult struct {
	// NotFound is set when the program of detect was not found; then it
	// did not run.
	NotFound bool
	Program  string
	TimedOut bool
	Code     int
	Stdout   string
	Stderr   string
}

// AgentFact is one agent in use, with its programs looked for and, when it
// has a detect and its programs were found, the result of running it.
type AgentFact struct {
	Name    string
	Command Program
	Resume  *Program // nil when not looked for: empty, or the program of command
	Detect  *DetectResult
}

// Agents checks the agents in use, in the order given.
func Agents(in []AgentFact) []Check {
	var checks []Check
	for _, a := range in {
		checks = append(checks, agentCheck(a))
	}
	return checks
}

func agentCheck(a AgentFact) Check {
	c := Check{Section: SectionAgents, Subject: a.Name}
	key := func(field string) string { return "agents." + a.Name + "." + field }
	for _, p := range []struct {
		prog  *Program
		field string
	}{{&a.Command, "command"}, {a.Resume, "resume"}} {
		switch {
		case p.prog == nil:
		case p.prog.Template:
			c.Status = Skipped
			c.Message = fmt.Sprintf("the program %s is a template; it is checked when the agent runs", p.prog.Elem)
			return c
		case !p.prog.Found():
			c.Status = Error
			c.Message = "cannot find the program " + p.prog.Elem
			c.Hints = []string{fmt.Sprintf("install %s, or change %s", p.prog.Elem, key(p.field))}
			return c
		}
	}
	d := a.Detect
	switch {
	case d == nil:
		c.Status, c.Message = OK, a.Command.Path
	case d.NotFound:
		c.Status = Error
		c.Message = fmt.Sprintf("cannot find the program %s of detect", d.Program)
		c.Hints = []string{fmt.Sprintf("install %s, or change %s", d.Program, key("detect"))}
	case d.TimedOut:
		c.Status = Error
		c.Message = "detect did not finish in " + DetectTimeout
		c.Hints = []string{"check " + key("detect")}
	case d.Code != 0:
		c.Status = Error
		c.Message = fmt.Sprintf("detect exited with %d", d.Code)
		if line := firstLine(d.Stderr, 80); line != "" {
			c.Message += ": " + line
		}
		c.Hints = []string{"check " + key("detect")}
	default:
		c.Status, c.Message = OK, firstLine(d.Stdout, 80)
		if c.Message == "" {
			c.Message = "detected"
		}
	}
	return c
}

// LauncherFact is one launcher in use, with what was found for it.
type LauncherFact struct {
	Launcher launch.Launcher
	// For a preset available on the operating system: where its terminal
	// is (or what was looked for), and whether it was found.
	Where     string
	Installed bool
	// Program is the program of a command entry, or wt-launch-<x> of a
	// plugin entry.
	Program Program
}

// Launchers checks the launchers in use, in the order given.
func Launchers(in []LauncherFact, goos string) []Check {
	var checks []Check
	for _, f := range in {
		l := f.Launcher
		c := Check{Section: SectionLaunchers, Subject: l.Name, Status: OK}
		switch {
		case l.Preset != "" && !launch.Available(l.Preset, goos):
			c.Status = Warning
			c.Message = fmt.Sprintf("the preset %s is not available on %s", l.Preset, osName(goos))
		case l.Preset != "" && f.Installed:
			c.Message = f.Where
		case l.Preset == "pwsh":
			c.Status = Error
			c.Message = "cannot find the program pwsh"
			c.Hints = []string{"install PowerShell 7, or change launchers." + l.Name}
		case l.Preset != "":
			c.Status = Error
			c.Message = fmt.Sprintf("%s is not installed: looked for %s", presetApp(l.Preset), f.Where)
			c.Hints = []string{"install it, or change launchers." + l.Name}
		case f.Program.Template:
			c.Status = Skipped
			c.Message = fmt.Sprintf("the program %s is a template; it is checked when the launcher runs", f.Program.Elem)
		case f.Program.Found():
			c.Message = f.Program.Path
		case l.Plugin != "":
			c.Status = Error
			c.Message = fmt.Sprintf("cannot find %s in PATH", f.Program.Elem)
			c.Hints = []string{fmt.Sprintf("install %s in a directory of PATH, or change launchers.%s.plugin", f.Program.Elem, l.Name)}
		default:
			c.Status = Error
			c.Message = "cannot find the program " + f.Program.Elem
			c.Hints = []string{fmt.Sprintf("install %s, or change launchers.%s.command", f.Program.Elem, l.Name)}
		}
		checks = append(checks, c)
	}
	return checks
}

// presetApp is the name of the terminal a preset opens.
func presetApp(preset string) string {
	switch preset {
	case "warp":
		return "Warp"
	case "terminal":
		return "Terminal"
	case "pwsh":
		return "PowerShell 7"
	}
	return preset
}

// AgentsInUse are the agents wt doctor checks: the one of agent, those of
// the profiles, those whose table the user file sets, and those recorded
// in sessions; only those defined, sorted and once each.
func AgentsInUse(cfg *config.Config, ps map[string]profile.Profile, recorded []string) []string {
	names := []string{stringValue(cfg, "agent")}
	for _, p := range ps {
		names = append(names, p.Agent)
	}
	names = append(names, userEntries(cfg, "agents")...)
	names = append(names, recorded...)
	return defined(cfg, "agents", names)
}

// LaunchersInUse are the launchers wt doctor checks: those whose table the
// user file sets, and those a profile names as its terminal or editor;
// only those defined, sorted and once each.
func LaunchersInUse(cfg *config.Config, ps map[string]profile.Profile) []string {
	names := userEntries(cfg, launch.Table)
	for _, p := range ps {
		names = append(names, p.Terminal, p.Editor)
	}
	return defined(cfg, launch.Table, names)
}

// userEntries are the entries of a named table with a field the user file
// sets.
func userEntries(cfg *config.Config, table string) []string {
	var names []string
	prefix := table + "."
	for _, v := range cfg.Values {
		if v.Source != config.SourceUser || !strings.HasPrefix(v.Key, prefix) {
			continue
		}
		rest := strings.TrimPrefix(v.Key, prefix)
		if i := strings.Index(rest, "."); i > 0 {
			names = append(names, rest[:i])
		}
	}
	return names
}

// defined keeps the names that are entries of table, sorted, once each.
func defined(cfg *config.Config, table string, names []string) []string {
	entries := cfg.Entries(table)
	var out []string
	for _, n := range names {
		if n != "" && slices.Contains(entries, n) && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

func stringValue(cfg *config.Config, key string) string {
	v, _ := cfg.Get(key)
	s, _ := v.Value.(string)
	return s
}
