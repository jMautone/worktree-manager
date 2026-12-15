package doctor

import (
	"github.com/jMautone/worktree-manager/internal/integration"
)

// IntegrationFact is the integration of an agent in use: its file, and what
// the file says of it, or why it could not be read.
type IntegrationFact struct {
	Name  string
	File  string
	State integration.State
	Err   error // the file exists and cannot be read or edited
}

// Integrations checks the integrations of the agents in use, in the order
// given, and then, when one is installed, whether git-wt, which their hooks
// run, is on the PATH.
func Integrations(in []IntegrationFact, gitWt Program) []Check {
	var checks []Check
	installed := false
	for _, f := range in {
		c := Check{Section: SectionIntegrations, Subject: f.Name}
		install := "wt agent install " + f.Name
		switch {
		case f.Err != nil:
			c.Status = Warning
			c.Message = "cannot read " + f.File + ": " + f.Err.Error()
		case f.State == integration.Absent:
			c.Status = Skipped
			c.Message = "not installed"
			c.Hints = []string{"to show in wt list whether it works or waits, run: " + install}
		case f.State == integration.Outdated:
			installed = true
			c.Status = Warning
			c.Message = "the integration is out of date: " + f.File
			c.Hints = []string{"run: " + install}
		default:
			installed = true
			c.Status = OK
			c.Message = f.File
			if f.Name == "codex" {
				c.Hints = []string{"Codex runs new hooks only after you approve them: run /hooks in codex"}
			}
		}
		checks = append(checks, c)
	}
	if !installed {
		return checks
	}
	c := Check{Section: SectionIntegrations, Subject: "git-wt"}
	if gitWt.Found() {
		c.Status, c.Message = OK, gitWt.Path
	} else {
		c.Status = Error
		c.Message = "the hooks of the agents run git-wt, which is not on the PATH"
		c.Hints = []string{"put the directory of git-wt on the PATH"}
	}
	return append(checks, c)
}
