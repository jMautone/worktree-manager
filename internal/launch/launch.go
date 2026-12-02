// Package launch owns launchers as data: the entries of [launchers.<name>]
// in the user's configuration, the presets wt ships for each OS, how --in
// and --editor select one, the argv a terminal runs for a session, and what
// launching each form does (docs/decisions/0003-orquestacion-de-sesiones.md,
// point 4).
//
// Decision/effect boundary: Select, SessionArgv, Plan and Preflight are
// pure, with the OS, its directories and the PATH lookup given, so that the
// presets of every OS are testable from any OS. Run is the only effect.
package launch

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/jMautone/worktree-manager/internal/config"
)

// Table is the named table of the configuration that defines launchers.
const Table = "launchers"

// Launcher is one launcher, as the configuration defines it: exactly one of
// Preset, Command and Plugin is set.
type Launcher struct {
	Name    string
	Preset  string   // a name of config.LauncherPresets
	Command []string // templates, as written
	Plugin  string   // the <x> of wt-launch-<x>
}

// Terminal reports whether the launcher runs an argv: a preset, a plugin,
// or a command with an element {argv}.
func (l Launcher) Terminal() bool {
	switch {
	case l.Preset != "", l.Plugin != "":
		return true
	}
	return slices.ContainsFunc(l.Command, isArgv)
}

// Editor reports whether --editor takes the launcher: a command or a plugin.
func (l Launcher) Editor() bool {
	return len(l.Command) > 0 || l.Plugin != ""
}

// FromConfig returns the launchers of a resolved configuration, by name.
func FromConfig(cfg *config.Config) map[string]Launcher {
	ls := map[string]Launcher{}
	for _, name := range cfg.Entries(Table) {
		l := Launcher{Name: name}
		if v, ok := cfg.Get(Table + "." + name + ".preset"); ok {
			l.Preset, _ = v.Value.(string)
		}
		if v, ok := cfg.Get(Table + "." + name + ".command"); ok {
			l.Command, _ = v.Value.([]string)
		}
		if v, ok := cfg.Get(Table + "." + name + ".plugin"); ok {
			l.Plugin, _ = v.Value.(string)
		}
		ls[name] = l
	}
	return ls
}

// Mode is what a launch opens.
type Mode int

const (
	// ModeTerminal is --in: a terminal that runs the session's argv.
	ModeTerminal Mode = iota
	// ModeEditor is --editor: the worktree's folder, with no argv.
	ModeEditor
)

// Flag is the flag that selects a launcher in mode m.
func (m Mode) Flag() string {
	if m == ModeEditor {
		return "--editor"
	}
	return "--in"
}

// UsageError is a launcher that a flag cannot select: exit code 2.
type UsageError struct {
	Msg  string
	Hint string
}

func (e *UsageError) Error() string { return e.Msg }

// Select returns the launcher that --in (ModeTerminal) or --editor
// (ModeEditor) names.
func Select(ls map[string]Launcher, name string, mode Mode) (Launcher, error) {
	l, ok := ls[name]
	if !ok {
		hint := "no launcher is defined; see 'wt config --help' for [launchers.<name>]"
		if len(ls) > 0 {
			hint = "defined launchers: " + strings.Join(slices.Sorted(maps.Keys(ls)), ", ")
		}
		return Launcher{}, &UsageError{Msg: fmt.Sprintf("unknown launcher %q", name), Hint: hint}
	}
	switch {
	case mode == ModeTerminal && !l.Terminal():
		return Launcher{}, &UsageError{
			Msg:  fmt.Sprintf("launcher %s opens a folder and runs no command: its command has no {argv}", name),
			Hint: "to open the folder in it, use --editor=" + name,
		}
	case mode == ModeEditor && !l.Editor():
		return Launcher{}, &UsageError{
			Msg:  fmt.Sprintf("launcher %s is the preset %s, a terminal, not an editor", name, l.Preset),
			Hint: "to open the session in it, use --in " + name,
		}
	}
	return l, nil
}

// presetOS are the operating systems each preset is available on.
var presetOS = map[string][]string{
	"terminal": {"darwin"},
	"warp":     {"darwin", "windows"},
	"pwsh":     {"windows"},
}

// Available reports whether preset is available on goos.
func Available(preset, goos string) bool {
	return slices.Contains(presetOS[preset], goos)
}

// Presets is the default configuration layer's values that define the
// entries of the presets available on goos, each with its own name:
// {"launchers": {"warp": {"preset": "warp"}, …}}. A user entry of the same
// name replaces it whole.
func Presets(goos string) map[string]any {
	entries := map[string]any{}
	for _, p := range config.LauncherPresets {
		if Available(p, goos) {
			entries[p] = map[string]any{"preset": p}
		}
	}
	return map[string]any{Table: entries}
}
