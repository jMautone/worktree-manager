package doctor

import (
	"fmt"
	"maps"
	"slices"

	"github.com/jMautone/worktree-manager/internal/extend"
)

// Aliases checks each alias of the user file, in alphabetical order: ok
// with its command line, or a warning when a command of wt has its name,
// because it never runs then. The programs a command line runs are not
// looked for: it is a line of the shell.
func Aliases(aliases map[string]string, builtin func(string) bool) []Check {
	var checks []Check
	for _, name := range slices.Sorted(maps.Keys(aliases)) {
		c := Check{Section: SectionAliases, Subject: name, Status: OK, Message: aliases[name]}
		if builtin(name) {
			c.Status = Warning
			c.Message = fmt.Sprintf("never runs: wt %s is a command of wt", name)
			c.Hints = []string{fmt.Sprintf("rename %s in [aliases]", name)}
		}
		checks = append(checks, c)
	}
	return checks
}

// External checks each external command found on the PATH, as
// extend.Externals lists them: ok with the program's path, or a warning
// when a command of wt or an alias has its name.
func External(found []extend.ExternalCommand, builtin func(string) bool, aliases map[string]string) []Check {
	var checks []Check
	for _, e := range found {
		c := Check{Section: SectionExternal, Subject: e.Name, Status: OK, Message: e.Path}
		switch _, alias := aliases[e.Name]; {
		case builtin(e.Name):
			c.Status = Warning
			c.Message = fmt.Sprintf("never runs: wt %s is a command of wt (%s)", e.Name, e.Path)
			c.Hints = []string{fmt.Sprintf("rename %s", e.Path)}
		case alias:
			c.Status = Warning
			c.Message = fmt.Sprintf("never runs: the alias %s hides it (%s)", e.Name, e.Path)
			c.Hints = []string{fmt.Sprintf("rename the alias %s in [aliases] to run it", e.Name)}
		}
		checks = append(checks, c)
	}
	return checks
}
