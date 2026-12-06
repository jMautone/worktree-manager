package session_test

import (
	"strings"
	"testing"
	"time"

	"github.com/jMautone/worktree-manager/internal/session"
)

func TestAgentStateRecord(t *testing.T) {
	when := time.Date(2026, 12, 6, 4, 0, 0, 0, time.UTC)
	for _, a := range []*session.AgentState{
		{Agent: "claude", State: session.AgentWaiting, Time: when, ResumeRef: "abc"},
		{Agent: "codex", Time: when},
		{Agent: "gemini"},
	} {
		r, s, err := session.Decode([]byte("schema = \"wt.session.v1\"\n[extra]\nnote = \"x\"\n"))
		if err != nil {
			t.Fatal(err)
		}
		s.AgentState = a
		r, empty := r.With(s)
		if empty {
			t.Fatal("a record with agent_state is empty")
		}
		out, err := r.Encode()
		if err != nil {
			t.Fatal(err)
		}
		_, back, err := session.Decode(out)
		if err != nil {
			t.Fatalf("%v in\n%s", err, out)
		}
		if back.AgentState == nil || *back.AgentState != *a {
			t.Errorf("round trip of %+v = %+v in\n%s", a, back.AgentState, out)
		}
		if !containsAll(string(out), "[extra]", "note = 'x'") && !containsAll(string(out), "[extra]", `note = "x"`) {
			t.Errorf("unknown table lost in\n%s", out)
		}
	}

	// Removing the agent state removes the table.
	r, s, _ := session.Decode([]byte("schema = \"wt.session.v1\"\nagent = \"claude\"\n[agent_state]\nagent = \"claude\"\n"))
	s.AgentState = nil
	r, _ = r.With(s)
	out, _ := r.Encode()
	if containsAll(string(out), "agent_state") {
		t.Errorf("agent_state kept in\n%s", out)
	}
}

func TestAgentStateTypes(t *testing.T) {
	for _, data := range []string{
		"agent_state = \"x\"",
		"[agent_state]\nagent = 1",
		"[agent_state]\nstate = true",
		"[agent_state]\nresume_ref = 2",
		"[agent_state]\ntime = \"now\"",
	} {
		if _, _, err := session.Decode([]byte("schema = \"wt.session.v1\"\n" + data + "\n")); err == nil {
			t.Errorf("%q: no error", data)
		}
	}
}

func TestAgentEvent(t *testing.T) {
	now := time.Date(2026, 12, 6, 4, 0, 0, 0, time.UTC)
	before := now.Add(-time.Hour)
	user := &session.Marker{Text: "review", Source: session.SourceUser, Time: before}
	claudeWaiting := &session.Marker{Text: session.MarkerWaiting, Source: "claude", Time: before}
	claudeWorking := &session.Marker{Text: session.MarkerWorking, Source: "claude", Time: before}
	claudeState := &session.AgentState{Agent: "claude", State: session.AgentWaiting, Time: before, ResumeRef: "abc"}
	codexState := &session.AgentState{Agent: "codex", State: session.AgentWorking, Time: before, ResumeRef: "xyz"}
	tests := []struct {
		name       string
		in         session.State
		agent, e   string
		id         string
		wantMarker *session.Marker
		wantState  *session.AgentState
		changed    bool
	}{
		{"start of a new agent", session.State{AgentState: codexState}, "claude", "start", "def",
			nil, &session.AgentState{Agent: "claude", ResumeRef: "def"}, true},
		{"start keeps the marker and state", session.State{Marker: claudeWaiting, AgentState: claudeState}, "claude", "start", "def",
			claudeWaiting, &session.AgentState{Agent: "claude", State: session.AgentWaiting, Time: before, ResumeRef: "def"}, true},
		{"start without id", session.State{AgentState: claudeState}, "claude", "start", "",
			nil, claudeState, false},
		{"prompt on an empty record", session.State{}, "copilot", "prompt", "s1",
			&session.Marker{Text: session.MarkerWorking, Source: "copilot", Time: now},
			&session.AgentState{Agent: "copilot", State: session.AgentWorking, Time: now, ResumeRef: "s1"}, true},
		{"prompt keeps the id", session.State{Marker: claudeWaiting, AgentState: claudeState}, "claude", "prompt", "",
			&session.Marker{Text: session.MarkerWorking, Source: "claude", Time: now},
			&session.AgentState{Agent: "claude", State: session.AgentWorking, Time: now, ResumeRef: "abc"}, true},
		{"prompt of another agent drops its id", session.State{AgentState: codexState}, "claude", "prompt", "",
			&session.Marker{Text: session.MarkerWorking, Source: "claude", Time: now},
			&session.AgentState{Agent: "claude", State: session.AgentWorking, Time: now}, true},
		{"stop", session.State{Marker: claudeWorking, AgentState: claudeState}, "claude", "stop", "abc",
			&session.Marker{Text: session.MarkerWaiting, Source: "claude", Time: now},
			&session.AgentState{Agent: "claude", State: session.AgentWaiting, Time: now, ResumeRef: "abc"}, true},
		{"user marker kept", session.State{Marker: user}, "claude", "prompt", "abc",
			user, &session.AgentState{Agent: "claude", State: session.AgentWorking, Time: now, ResumeRef: "abc"}, true},
		{"marker of another agent kept", session.State{Marker: claudeWorking}, "gemini", "stop", "",
			claudeWorking, &session.AgentState{Agent: "gemini", State: session.AgentWaiting, Time: now}, true},
		{"end", session.State{Marker: claudeWaiting, AgentState: claudeState}, "claude", "end", "",
			nil, &session.AgentState{Agent: "claude", Time: now, ResumeRef: "abc"}, true},
		{"end keeps the user marker", session.State{Marker: user, AgentState: claudeState}, "claude", "end", "",
			user, &session.AgentState{Agent: "claude", Time: now, ResumeRef: "abc"}, true},
		{"end of another agent", session.State{Marker: claudeWorking, AgentState: claudeState}, "gemini", "end", "",
			claudeWorking, claudeState, false},
		{"unknown event", session.State{Marker: claudeWorking}, "claude", "later", "",
			claudeWorking, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := tt.in.Clone()
			got, changed := session.AgentEvent(tt.in, tt.agent, tt.e, tt.id, now.Add(300*time.Millisecond))
			if changed != tt.changed {
				t.Errorf("changed = %v, want %v", changed, tt.changed)
			}
			if !sameMarker(got.Marker, tt.wantMarker) {
				t.Errorf("marker = %+v, want %+v", got.Marker, tt.wantMarker)
			}
			if !sameAgentState(got.AgentState, tt.wantState) {
				t.Errorf("agent state = %+v, want %+v", got.AgentState, tt.wantState)
			}
			if !sameMarker(tt.in.Marker, in.Marker) || !sameAgentState(tt.in.AgentState, in.AgentState) {
				t.Error("AgentEvent changed its argument")
			}
		})
	}
}

func sameMarker(a, b *session.Marker) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func sameAgentState(a, b *session.AgentState) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func containsAll(s string, subs ...string) bool {
	for _, sub := range subs {
		if !strings.Contains(s, sub) {
			return false
		}
	}
	return true
}
