package doctor

import (
	"fmt"
	"path"
	"strings"

	"github.com/jMautone/worktree-manager/internal/shell"
)

// GitFact is what the command found about git.
type GitFact struct {
	Found bool
	// Text is the output of git version, trimmed.
	Text string
	// Parsed is set when Text gave Major and Minor.
	Parsed       bool
	Major, Minor int
}

// Git checks git: found, and recent enough. wt lists worktrees with
// git worktree list --porcelain -z (2.36), and tells integrated branches
// with merge-tree --write-tree (2.38).
func Git(g GitFact) []Check {
	c := Check{Section: SectionGit, Subject: "git", Status: OK, Message: g.Text}
	switch {
	case !g.Found:
		c.Status, c.Message = Error, "git not found"
		c.Hints = []string{"install git and make sure it is on the PATH"}
	case !g.Parsed:
		c.Status = Warning
		c.Hints = []string{"cannot read the version of git from its output"}
	case !atLeast(g, 2, 36):
		c.Status = Error
		c.Hints = []string{"wt needs git 2.36 or later to list worktrees"}
	case !atLeast(g, 2, 38):
		c.Status = Warning
		c.Hints = []string{"with git older than 2.38, no branch counts as integrated (squash-merged)"}
	}
	return []Check{c}
}

func atLeast(g GitFact, major, minor int) bool {
	return g.Major > major || g.Major == major && g.Minor >= minor
}

// Shell checks that this run went through the wt function. shellVar is the
// SHELL environment variable, which names the shell whose line the hint
// shows on macOS and Linux.
func Shell(active bool, goos, shellVar string) []Check {
	c := Check{Section: SectionShell, Subject: "function", Status: OK, Message: "active"}
	if active {
		return []Check{c}
	}
	c.Status, c.Message = Warning, "this run did not go through the wt function"
	var names []string
	switch name := path.Base(strings.ReplaceAll(shellVar, `\`, "/")); {
	case goos == "windows":
		names = []string{"pwsh"}
	case name == "zsh", name == "bash", name == "fish":
		names = []string{name}
	default:
		names = []string{"zsh", "bash", "fish"}
	}
	for _, n := range names {
		if i, ok := shell.InstallLine(n); ok {
			c.Hints = append(c.Hints, fmt.Sprintf("add %s to %s", i.Line, i.File))
		}
	}
	return []Check{c}
}

// ConfigFact is what reading the configuration gave.
type ConfigFact struct {
	UserFile   string
	UserExists bool
	// RepoFile is the .wt.toml read, "" when there is none.
	RepoFile string
	// Err is the failure that any command reading the configuration would
	// report; nil when it is valid.
	Err      error
	Warnings []string
}

// Config checks the configuration files. When Err is set, it is the only
// thing checked: the sections that depend on the configuration are left
// out by the caller.
func Config(f ConfigFact) []Check {
	user := Check{Section: SectionConfig, Subject: "user file", Status: OK, Message: f.UserFile}
	if !f.UserExists {
		user.Message += " (not found, using the defaults)"
	}
	checks := []Check{user}
	if f.RepoFile != "" {
		checks = append(checks, Check{Section: SectionConfig, Subject: "repository file", Status: OK, Message: f.RepoFile})
	}
	if f.Err != nil {
		return append(checks, Check{
			Section: SectionConfig, Subject: "config", Status: Error, Message: f.Err.Error(),
			Hints: []string{"nothing the configuration names was checked: fix it and run wt doctor again"},
		})
	}
	for _, w := range f.Warnings {
		checks = append(checks, Check{Section: SectionConfig, Subject: "config", Status: Warning, Message: w})
	}
	return checks
}

// RootFact is one root of repos_root.
type RootFact struct {
	Written  string // as in the configuration
	Expanded string // "" when it could not be expanded
	// Problem is why the root is skipped, as wt repos warns; "" for a root
	// that is a directory.
	Problem string
}

// Roots checks the roots of repos_root, in order.
func Roots(roots []RootFact) []Check {
	var checks []Check
	for _, r := range roots {
		c := Check{Section: SectionRoots, Subject: r.Written, Status: OK, Message: r.Expanded}
		if r.Problem != "" {
			c.Status, c.Message = Warning, r.Problem
		}
		checks = append(checks, c)
	}
	return checks
}
