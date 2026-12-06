package agent

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// ResumeFlags are the agent flags of wt resume.
type ResumeFlags struct {
	Name    string // --agent=<name>; "" with --agent alone or without it
	Agent   bool   // --agent was given
	Bare    bool   // --agent was given without a name
	Fresh   bool   // --fresh
	NoAgent bool   // --no-agent
}

// ResumePlan is the agent wt resume runs: none when Agent is nil.
type ResumePlan struct {
	Agent *Agent
	// Argv is the agent's resume, or its command with --fresh or when it
	// has no resume: templates, not rendered.
	Argv []string
	// Record writes the agent into the session's record: --agent.
	Record bool
}

// UndefinedError is a session whose record names an agent that the
// configuration does not define.
type UndefinedError struct {
	Name    string
	Defined []string // in alphabetical order
}

func (e *UndefinedError) Error() string {
	return fmt.Sprintf("agent %s is not defined", e.Name)
}

// Hints are what to do about it, for the worktree target names.
func (e *UndefinedError) Hints(target string) []string {
	return []string{
		"to resume it with another agent, run: wt resume " + target + " --agent=<name>",
		"to resume it without an agent, run: wt resume " + target + " --no-agent",
		"defined agents: " + strings.Join(e.Defined, ", "),
	}
}

// PlanResume decides the agent wt resume runs: none with --no-agent; the
// one --agent selects, as Select does, which is then recorded; the one the
// record names (recorded); the one of the session's profile (profile),
// which the caller checked is defined; or none. def is the configuration's
// agent.
func PlanResume(f ResumeFlags, recorded, profile string, agents map[string]Agent, def string) (ResumePlan, error) {
	var a Agent
	var plan ResumePlan
	switch {
	case f.NoAgent:
		return ResumePlan{}, nil
	case f.Agent:
		var err error
		if a, err = Select(agents, f.Name, f.Bare, def); err != nil {
			return ResumePlan{}, err
		}
		plan.Record = true
	case recorded != "":
		var ok bool
		if a, ok = agents[recorded]; !ok {
			return ResumePlan{}, &UndefinedError{Name: recorded, Defined: slices.Sorted(maps.Keys(agents))}
		}
	case profile != "":
		var ok bool
		if a, ok = agents[profile]; !ok {
			return ResumePlan{}, &UndefinedError{Name: profile, Defined: slices.Sorted(maps.Keys(agents))}
		}
	default:
		return ResumePlan{}, nil
	}
	plan.Agent = &a
	plan.Argv = a.Resume
	if f.Fresh || len(a.Resume) == 0 {
		plan.Argv = a.Command
	}
	return plan, nil
}

// WithResumeRef is p for a session whose recorded id of the agent's
// conversation is ref ("" for none): when p runs the agent's resume and
// resume uses that id without one, p runs the agent's command instead, as
// --fresh does, and the second result is true.
func (p ResumePlan) WithResumeRef(ref string) (ResumePlan, bool) {
	if p.Agent == nil || ref != "" || len(p.Agent.Resume) == 0 || !slices.Equal(p.Argv, p.Agent.Resume) || !UsesResumeRef(p.Argv) {
		return p, false
	}
	p.Argv = p.Agent.Command
	return p, true
}
