// Package doctor decides what "wt doctor" reports: one check per thing the
// configuration names, with a status, a message and the hints that fix it.
//
// Decision/effect boundary: every function here is pure. The command reads
// git, files, the PATH and the session records, runs the detect probes,
// and passes what it found as facts; this package only judges them and
// writes the report. Nothing here touches the filesystem or runs a
// program, so each check is tested with a table, on any OS.
package doctor

import (
	"fmt"
	"strings"
)

// Status is the result of one check.
type Status string

const (
	OK      Status = "ok"      // it works
	Warning Status = "warning" // it works, or it is the user's choice, but it needs attention
	Error   Status = "error"   // a command will fail because of it
	Skipped Status = "skipped" // it cannot be checked; the message says why
)

// The sections of the report, in order.
const (
	SectionGit          = "git"
	SectionShell        = "shell"
	SectionConfig       = "config"
	SectionRoots        = "repos_root"
	SectionAgents       = "agents"
	SectionIntegrations = "integrations"
	SectionLaunchers    = "launchers"
	SectionProfiles     = "profiles"
	SectionAliases      = "aliases"
	SectionExternal     = "external"
	SectionRepository   = "repository"
)

// Sections is the order of the report.
var Sections = []string{SectionGit, SectionShell, SectionConfig, SectionRoots, SectionAgents, SectionIntegrations, SectionLaunchers, SectionProfiles, SectionAliases, SectionExternal, SectionRepository}

// Check is one line of the report.
type Check struct {
	Section string
	Subject string
	Status  Status
	Message string
	Hints   []string
}

// Report is a whole diagnosis.
type Report struct {
	// Repo is the path of the main worktree of the repository checked, the
	// title of the section repository; "" outside a repository.
	Repo   string
	Checks []Check
}

// Add appends checks, which keep their order.
func (r *Report) Add(checks ...Check) { r.Checks = append(r.Checks, checks...) }

// Counts returns how many checks are errors and how many are warnings.
func (r Report) Counts() (errors, warnings int) {
	for _, c := range r.Checks {
		switch c.Status {
		case Error:
			errors++
		case Warning:
			warnings++
		}
	}
	return errors, warnings
}

// Summary is the last line of the report: "no problems found", or the
// errors and warnings, leaving out a zero.
func (r Report) Summary() string {
	e, w := r.Counts()
	var parts []string
	if e > 0 {
		parts = append(parts, plural(e, "error", "errors"))
	}
	if w > 0 {
		parts = append(parts, plural(w, "warning", "warnings"))
	}
	if len(parts) == 0 {
		return "no problems found"
	}
	return strings.Join(parts, ", ")
}

// plural writes n with the singular or the plural noun.
func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

// osName is the name of an operating system in a message.
func osName(goos string) string {
	switch goos {
	case "darwin":
		return "macOS"
	case "windows":
		return "Windows"
	case "linux":
		return "Linux"
	}
	return goos
}

// IsTemplate reports whether an element of an argument list has a template
// expression, which cannot be rendered without a worktree: a { that is not
// part of the escape {{.
func IsTemplate(elem string) bool {
	return strings.Contains(strings.NewReplacer("{{", "", "}}", "").Replace(elem), "{")
}

// firstLine is the first line of s that is not empty, without leading and
// trailing whitespace, cut to max characters.
func firstLine(s string, max int) string {
	for _, line := range strings.Split(s, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			if r := []rune(line); len(r) > max {
				return string(r[:max])
			}
			return line
		}
	}
	return ""
}
