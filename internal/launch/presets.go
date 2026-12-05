package launch

import (
	"fmt"
	"strings"

	"github.com/jMautone/worktree-manager/internal/process"
	"github.com/jMautone/worktree-manager/internal/template"
)

// planPreset decides how the preset of a opens its terminal in path,
// running argv: the files it writes and the command line that asks the
// terminal to open. The exact commands were checked by hand on each OS
// (tasks 6.2 and 6.3 of the launchers change).
func planPreset(a *Action, path string, argv []string, r Request) error {
	e := r.Env
	switch {
	case a.Preset == "terminal" && e.GOOS == "darwin":
		planTerminal(a, path, argv, e)
	case a.Preset == "warp" && (e.GOOS == "darwin" || e.GOOS == "windows"):
		planWarp(a, path, argv, r)
	case a.Preset == "pwsh" && e.GOOS == "windows":
		planPwsh(a, path, argv)
	default:
		return fmt.Errorf("launcher %s: no plan for the preset %s on %s", a.Launcher, a.Preset, e.GOOS)
	}
	return nil
}

// planTerminal opens Terminal.app with a .command script, which Terminal
// runs in a new window: no AppleScript, so no Automation permission. The
// script removes itself, sets the title, and replaces its shell with the
// session's argv.
func planTerminal(a *Action, path string, argv []string, e Env) {
	script := join(e.GOOS, e.TempDir, "wt-launch-"+e.Suffix+".command")
	var b strings.Builder
	b.WriteString("#!/bin/sh\n")
	b.WriteString("rm -f -- \"$0\"\n")
	fmt.Fprintf(&b, "printf '\\033]0;%%s\\007' %s\n", quoteWord("darwin", a.Title))
	fmt.Fprintf(&b, "cd -- %s || exit\n", quoteWord("darwin", path))
	if len(argv) > 0 {
		fmt.Fprintf(&b, "exec %s\n", process.ArgvLine("darwin", argv))
	} else {
		b.WriteString("exec \"${SHELL:-/bin/sh}\" -l\n")
	}
	a.Files = []File{{Path: script, Content: b.String(), Mode: 0o700}}
	a.Line = process.ArgvLine("darwin", []string{"open", "-a", "Terminal", script})
}

// planWarp writes a launch configuration of Warp for the session, one per
// worktree, and opens it by its URI. Warp types the command into the tab's
// shell: POSIX on macOS, where exec replaces that shell, and PowerShell on
// Windows.
func planWarp(a *Action, path string, argv []string, r Request) {
	e := r.Env
	var dir, command string
	if e.GOOS == "windows" {
		dir = join(e.GOOS, e.AppData, "warp", "Warp", "data", "launch_configurations")
		if len(argv) > 0 {
			words := make([]string, len(argv))
			for i, w := range argv {
				words[i] = pwshQuote(w)
			}
			command = "& " + strings.Join(words, " ")
		}
	} else {
		dir = join(e.GOOS, e.Home, ".warp", "launch_configurations")
		if len(argv) > 0 {
			command = "exec " + process.ArgvLine("darwin", argv)
		}
	}
	name := "wt-" + template.Sanitize(r.Values["repo"]) + "-" + template.Sanitize(r.Values["name"]) + ".yaml"
	var b strings.Builder
	b.WriteString("---\n")
	fmt.Fprintf(&b, "name: %s\n", yamlString("wt "+a.Title))
	b.WriteString("windows:\n")
	b.WriteString("  - tabs:\n")
	fmt.Fprintf(&b, "      - title: %s\n", yamlString(a.Title))
	b.WriteString("        layout:\n")
	fmt.Fprintf(&b, "          cwd: %s\n", yamlString(path))
	if command != "" {
		b.WriteString("          commands:\n")
		fmt.Fprintf(&b, "            - exec: %s\n", yamlString(command))
	}
	a.Files = []File{{Path: join(e.GOOS, dir, name), Content: b.String(), Mode: 0o600}}
	uri := "warp://launch/" + name
	if e.GOOS == "windows" {
		// Not cmd.exe's start, which reads & and ^ in a URI.
		a.Line = process.ArgvLine("windows", []string{"rundll32", "url.dll,FileProtocolHandler", uri})
	} else {
		a.Line = process.ArgvLine("darwin", []string{"open", uri})
	}
}

// planPwsh opens a new console window with cmd.exe's start, which sets its
// title and directory and runs the argv in it directly, with no shell in
// between: wt session run opens pwsh when the agent ends.
func planPwsh(a *Action, path string, argv []string) {
	title := strings.NewReplacer(`"`, "", "%", "").Replace(a.Title)
	run := argv
	if len(run) == 0 {
		run = []string{"pwsh", "-NoLogo"}
	}
	a.Line = `start "` + title + `" /D ` + process.ArgvLine("windows", []string{path}) + " " + process.ArgvLine("windows", run)
}

// join joins parts with goos's separator, trimming the separators at the
// end of each part.
func join(goos string, parts ...string) string {
	sep := "/"
	if goos == "windows" {
		sep = `\`
	}
	out := make([]string, 0, len(parts))
	for i, p := range parts {
		if i > 0 {
			p = strings.TrimLeft(p, sep)
		}
		if i < len(parts)-1 {
			p = strings.TrimRight(p, sep)
		}
		out = append(out, p)
	}
	return strings.Join(out, sep)
}
