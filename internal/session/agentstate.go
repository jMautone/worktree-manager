package session

import "time"

// The events of an agent's session that its hooks report (see the
// agent-integrations capability, "Agent events").
const (
	EventStart  = "start"
	EventPrompt = "prompt"
	EventStop   = "stop"
	EventEnd    = "end"
)

// The markers of an agent: working and waiting.
const (
	MarkerWorking = "🤖"
	MarkerWaiting = "💬"
)

// AgentEvent is s after the event e of agent, with the conversation id ("" when
// the agent gave none) at now, and whether anything changed. A marker whose
// source is not agent, the user's included, is never set, replaced or
// removed. An unknown event changes nothing.
func AgentEvent(s State, agent, e, id string, now time.Time) (State, bool) {
	now = now.UTC().Truncate(time.Second)
	next := s.Clone()
	mine := next.AgentState != nil && next.AgentState.Agent == agent
	switch e {
	case EventStart:
		if !mine {
			next.AgentState = &AgentState{Agent: agent}
		}
		if id != "" {
			next.AgentState.ResumeRef = id
		}
	case EventPrompt, EventStop:
		a := &AgentState{Agent: agent, State: AgentWorking, Time: now}
		text := MarkerWorking
		if e == EventStop {
			a.State, text = AgentWaiting, MarkerWaiting
		}
		if mine {
			a.ResumeRef = next.AgentState.ResumeRef
		}
		if id != "" {
			a.ResumeRef = id
		}
		next.AgentState = a
		if next.Marker == nil || next.Marker.Source == agent {
			next.Marker = &Marker{Text: text, Source: agent, Time: now}
		}
	case EventEnd:
		if mine {
			next.AgentState.State = ""
			next.AgentState.Time = now
		}
		if next.Marker != nil && next.Marker.Source == agent {
			next.Marker = nil
		}
	default:
		return s, false
	}
	return next, !sameAgentView(s, next)
}

// sameAgentView reports whether a and b have the same marker and agent
// state.
func sameAgentView(a, b State) bool {
	switch {
	case (a.Marker == nil) != (b.Marker == nil), (a.AgentState == nil) != (b.AgentState == nil):
		return false
	case a.Marker != nil && *a.Marker != *b.Marker:
		return false
	case a.AgentState != nil && *a.AgentState != *b.AgentState:
		return false
	}
	return true
}

// ResumeRefVar is the template variable of an agent's resume that holds
// the agent's own id of its conversation.
const ResumeRefVar = "agent_state.resume_ref"

// ResumeRef is the id of the conversation of agent that the hooks
// recorded, "" when the record holds none of that agent.
func (s State) ResumeRef(agent string) string {
	if s.AgentState == nil || s.AgentState.Agent != agent {
		return ""
	}
	return s.AgentState.ResumeRef
}
