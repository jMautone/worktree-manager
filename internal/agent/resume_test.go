package agent_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jMautone/worktree-manager/internal/agent"
)

func TestPlanResume(t *testing.T) {
	agents := map[string]agent.Agent{
		"claude": {Name: "claude", Command: []string{"claude"}, Resume: []string{"claude", "--continue"}},
		"once":   {Name: "once", Command: []string{"once"}},
	}
	for _, tc := range []struct {
		name     string
		f        agent.ResumeFlags
		recorded string
		def      string
		agent    string // "" for none
		argv     []string
		record   bool
	}{
		{name: "no agent", f: agent.ResumeFlags{NoAgent: true}, recorded: "claude"},
		{name: "nothing recorded", recorded: ""},
		{name: "recorded", recorded: "claude", agent: "claude", argv: []string{"claude", "--continue"}},
		{name: "recorded, fresh", f: agent.ResumeFlags{Fresh: true}, recorded: "claude", agent: "claude", argv: []string{"claude"}},
		{name: "no resume", recorded: "once", agent: "once", argv: []string{"once"}},
		{name: "fresh without agent", f: agent.ResumeFlags{Fresh: true}},
		{name: "named", f: agent.ResumeFlags{Agent: true, Name: "once"}, recorded: "claude", agent: "once", argv: []string{"once"}, record: true},
		{name: "default", f: agent.ResumeFlags{Agent: true, Bare: true}, def: "claude", agent: "claude", argv: []string{"claude", "--continue"}, record: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan, err := agent.PlanResume(tc.f, tc.recorded, "", agents, tc.def)
			if err != nil {
				t.Fatal(err)
			}
			switch {
			case tc.agent == "" && plan.Agent != nil:
				t.Errorf("agent %s, want none", plan.Agent.Name)
			case tc.agent != "" && (plan.Agent == nil || plan.Agent.Name != tc.agent):
				t.Errorf("agent %v, want %s", plan.Agent, tc.agent)
			}
			if !slices.Equal(plan.Argv, tc.argv) || plan.Record != tc.record {
				t.Errorf("argv %q record %v", plan.Argv, plan.Record)
			}
		})
	}

	var ue *agent.UsageError
	if _, err := agent.PlanResume(agent.ResumeFlags{Agent: true, Bare: true}, "", "", agents, ""); !errors.As(err, &ue) {
		t.Errorf("--agent without agent: %v", err)
	}
	if _, err := agent.PlanResume(agent.ResumeFlags{Agent: true, Name: "cluade"}, "", "", agents, ""); !errors.As(err, &ue) {
		t.Errorf("unknown --agent: %v", err)
	}
	var undef *agent.UndefinedError
	_, err := agent.PlanResume(agent.ResumeFlags{}, "aider", "", agents, "")
	if !errors.As(err, &undef) || undef.Name != "aider" || !slices.Equal(undef.Defined, []string{"claude", "once"}) {
		t.Fatalf("undefined: %v", err)
	}
	hints := strings.Join(undef.Hints("feat"), "\n")
	for _, w := range []string{"wt resume feat --agent=<name>", "wt resume feat --no-agent", "claude, once"} {
		if !strings.Contains(hints, w) {
			t.Errorf("hints %q lack %q", hints, w)
		}
	}
}

func TestPlanResumeProfile(t *testing.T) {
	agents := map[string]agent.Agent{
		"claude": {Name: "claude", Command: []string{"claude"}, Resume: []string{"claude", "--continue"}},
		"codex":  {Name: "codex", Command: []string{"codex"}},
	}
	plan, err := agent.PlanResume(agent.ResumeFlags{}, "", "codex", agents, "")
	if err != nil || plan.Agent == nil || plan.Agent.Name != "codex" || plan.Record {
		t.Errorf("profile's agent: %+v, %v", plan, err)
	}
	plan, _ = agent.PlanResume(agent.ResumeFlags{}, "claude", "codex", agents, "")
	if plan.Agent == nil || plan.Agent.Name != "claude" {
		t.Errorf("recorded agent loses to the profile's: %+v", plan)
	}
	plan, _ = agent.PlanResume(agent.ResumeFlags{NoAgent: true}, "", "codex", agents, "")
	if plan.Agent != nil {
		t.Errorf("--no-agent ran %+v", plan.Agent)
	}
}
