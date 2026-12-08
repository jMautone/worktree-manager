package session

import "time"

// The events of an agent's session that its hooks report (see the
// agent-integrations capability, "Agent events").
const (
	EventStart   = "start"
	EventPrompt  = "prompt"
	EventStop    = "stop"
	EventFailure = "failure"
	EventEnd     = "end"
)

// The markers of an agent: working, waiting (and a question left open),
// a promise left pending, and a turn cut. The last two carry the emoji
// presentation selector, so that a terminal shows them two columns wide,
// as it shows the first two.
const (
	MarkerWorking     = "🤖"
	MarkerWaiting     = "💬"
	MarkerPending     = "\u23f8\ufe0f"
	MarkerInterrupted = "\u2702\ufe0f"
)

// Event is an event of an agent's session: the agent, the event, the
// agent's id of its conversation ("" when it gave none), and, for stop and
// failure, its last message and, for failure, the error's type.
type Event struct {
	Agent, Name, ID string
	Message         string
	Error           string
}

// AgentEvent is s after the event e at now, and whether anything changed.
// A marker whose source is not e.Agent, the user's included, is never set,
// replaced or removed. An unknown event changes nothing. Only the events of
// LooseEndAgent read or write the loose end.
func AgentEvent(s State, e Event, now time.Time) (State, bool) {
	now = now.UTC().Truncate(time.Second)
	agent := e.Agent
	loose := agent == LooseEndAgent
	next := s.Clone()
	mine := next.AgentState != nil && next.AgentState.Agent == agent
	setMarker := func(text string) {
		if next.Marker == nil || next.Marker.Source == agent {
			next.Marker = &Marker{Text: text, Source: agent, Time: now}
		}
	}
	switch e.Name {
	case EventStart:
		if !mine {
			next.AgentState = &AgentState{Agent: agent}
		}
		if e.ID != "" {
			next.AgentState.ResumeRef = e.ID
		}
	case EventPrompt, EventStop, EventFailure:
		a := &AgentState{Agent: agent, State: AgentWorking, Time: now}
		text := MarkerWorking
		switch e.Name {
		case EventStop:
			a.State, text = AgentWaiting, MarkerWaiting
			if loose {
				if kind, phrase, ok := Classify(e.Message); ok {
					a.LooseEnd = &LooseEnd{Kind: kind, Text: phrase, Time: now}
				}
			}
		case EventFailure:
			if !loose {
				return s, false
			}
			a.State, text = AgentWaiting, MarkerInterrupted
			phrase := Phrase(e.Message)
			if phrase == "" {
				phrase = Phrase(e.Error)
			}
			a.LooseEnd = &LooseEnd{Kind: LooseInterrupted, Text: phrase, Time: now}
		}
		if mine {
			a.ResumeRef = next.AgentState.ResumeRef
		}
		if e.ID != "" {
			a.ResumeRef = e.ID
		}
		next.AgentState = a
		setMarker(text)
	case EventEnd:
		if mine {
			if loose && next.AgentState.State == AgentWorking {
				next.AgentState.LooseEnd = &LooseEnd{Kind: LooseInterrupted, Time: now}
			}
			next.AgentState.State = ""
			next.AgentState.Time = now
		}
		if next.Marker != nil && next.Marker.Source == agent {
			if loose && mine && next.AgentState.LooseEnd != nil {
				next.Marker = &Marker{Text: Glyph(next.AgentState.LooseEnd.Kind), Source: agent, Time: now}
			} else {
				next.Marker = nil
			}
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
	case a.AgentState != nil:
		x, y := *a.AgentState, *b.AgentState
		if (x.LooseEnd == nil) != (y.LooseEnd == nil) || (x.LooseEnd != nil && *x.LooseEnd != *y.LooseEnd) {
			return false
		}
		x.LooseEnd, y.LooseEnd = nil, nil
		return x == y
	}
	return true
}

// ShownLooseEnd is the loose end of s that the views show, ok false when
// none: the marker is the one the agent of AgentState set, its text is the
// glyph of the loose end's kind, and the loose end has a text.
func (s State) ShownLooseEnd() (LooseEnd, bool) {
	a := s.AgentState
	if a == nil || a.LooseEnd == nil || a.LooseEnd.Text == "" || s.Marker == nil {
		return LooseEnd{}, false
	}
	if s.Marker.Source != a.Agent || s.Marker.Text != Glyph(a.LooseEnd.Kind) {
		return LooseEnd{}, false
	}
	return *a.LooseEnd, true
}

// DropLooseEnd is s without the loose end of the agent whose marker s has,
// as wt mark leaves it before it sets or clears the marker: unchanged when
// the marker is the user's, or of another agent than AgentState's.
func DropLooseEnd(s State) State {
	if s.Marker == nil || s.Marker.Source == SourceUser || s.AgentState == nil ||
		s.AgentState.Agent != s.Marker.Source || s.AgentState.LooseEnd == nil {
		return s
	}
	s = s.Clone()
	s.AgentState.LooseEnd = nil
	return s
}

// ResumeRefVar is the template variable of an agent's resume that holds
// the agent's own id of its conversation.
const ResumeRefVar = "agent_state.resume_ref"

// PromptVar is the variable of an agent's prompt arguments: the task the
// agent starts with (the agents capability, "Task of an agent").
const PromptVar = "prompt"

// ResumeRef is the id of the conversation of agent that the hooks
// recorded, "" when the record holds none of that agent.
func (s State) ResumeRef(agent string) string {
	if s.AgentState == nil || s.AgentState.Agent != agent {
		return ""
	}
	return s.AgentState.ResumeRef
}
