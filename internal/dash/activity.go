package dash

import (
	"github.com/jMautone/worktree-manager/internal/picker"
	"github.com/jMautone/worktree-manager/internal/session"
)

// The words of the AGENT column: what the session's agent does.
const (
	Working = "working"
	Waiting = "waiting"
	Running = "running"
	Stopped = "stopped"
)

// Activity is the agent the AGENT column names and the word for what it
// does, "" for none, from the record's agent_state, the session's run file
// and the session's agent (the recorded one or its profile's):
//
//   - a run file whose process is gone: its agent, stopped, whatever
//     agent_state says, since the terminal closed without the agent's end;
//   - otherwise agent_state's state, working or waiting, with its agent;
//   - otherwise a run file whose process is alive: its agent, running;
//   - otherwise the session's agent and no word.
func Activity(state *session.AgentState, run *session.RunState, agent string) (name, word string) {
	switch {
	case run != nil && !run.Alive:
		return run.Agent, Stopped
	case state != nil && (state.State == session.AgentWorking || state.State == session.AgentWaiting):
		return state.Agent, state.State
	case run != nil:
		return run.Agent, Running
	}
	return agent, ""
}

// wordStyles are the SGR styles of the words.
var wordStyles = map[string]string{
	Working: "32",
	Waiting: "33",
	Running: "36",
	Stopped: "31",
}

// AgentCell is the cell of the AGENT column: the agent's name and its
// word, in the word's color.
func AgentCell(name, word string) picker.Cell {
	switch {
	case name == "" && word == "":
		return picker.Cell{}
	case word == "":
		return picker.Cell{Text: name}
	case name == "":
		return picker.Cell{Text: word, Style: wordStyles[word]}
	}
	return picker.Cell{Text: name + " " + word, Style: wordStyles[word]}
}
