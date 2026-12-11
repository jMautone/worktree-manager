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
		{Agent: "claude", Time: when, LooseEnd: &session.LooseEnd{Kind: session.LoosePending, Text: "Queda pendiente el test.", Time: when}},
		{Agent: "claude", LooseEnd: &session.LooseEnd{Kind: session.LooseInterrupted, Time: when}},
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
		if !sameAgentState(back.AgentState, a) {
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
		"[agent_state]\nloose_end = \"x\"",
		"[agent_state.loose_end]\nkind = 1",
		"[agent_state.loose_end]\ntext = false",
		"[agent_state.loose_end]\ntime = \"now\"",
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
			got, changed := session.AgentEvent(tt.in, session.Event{Agent: tt.agent, Name: tt.e, ID: tt.id}, now.Add(300*time.Millisecond))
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
	x, y := *a, *b
	if (x.LooseEnd == nil) != (y.LooseEnd == nil) || (x.LooseEnd != nil && *x.LooseEnd != *y.LooseEnd) {
		return false
	}
	x.LooseEnd, y.LooseEnd = nil, nil
	return x == y
}

func containsAll(s string, subs ...string) bool {
	for _, sub := range subs {
		if !strings.Contains(s, sub) {
			return false
		}
	}
	return true
}

func TestLooseEndUnknownKeysKept(t *testing.T) {
	r, s, err := session.Decode([]byte("schema = \"wt.session.v1\"\n[agent_state]\nagent = \"claude\"\n[agent_state.loose_end]\nkind = \"pending\"\nnote = \"x\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if s.AgentState.LooseEnd == nil || s.AgentState.LooseEnd.Kind != session.LoosePending {
		t.Fatalf("loose end = %+v", s.AgentState.LooseEnd)
	}
	s.AgentState.LooseEnd.Text = "Queda pendiente el test."
	r, _ = r.With(s)
	out, _ := r.Encode()
	_, back, err := session.Decode(out)
	if err != nil {
		t.Fatal(err)
	}
	if back.AgentState.LooseEnd.Text != "Queda pendiente el test." || !strings.Contains(string(out), "note") {
		t.Errorf("record =\n%s", out)
	}
	s.AgentState.LooseEnd = nil
	r, _ = r.With(s)
	out, _ = r.Encode()
	if strings.Contains(string(out), "loose_end") {
		t.Errorf("loose_end kept in\n%s", out)
	}
}

func TestLooseEndEvents(t *testing.T) {
	now := time.Date(2026, 12, 6, 4, 0, 0, 0, time.UTC)
	before := now.Add(-time.Hour)
	const promise = "Listo el login. Queda pendiente el test de expiración del token."
	const question = "Encontré 40 notas de 2023. ¿Borro las notas viejas o las archivo?"
	pending := &session.LooseEnd{Kind: session.LoosePending, Text: "Queda pendiente el test de expiración del token.", Time: now}
	mk := func(text, source string) *session.Marker {
		return &session.Marker{Text: text, Source: source, Time: now}
	}
	claudeWaiting := session.State{Marker: &session.Marker{Text: session.MarkerWaiting, Source: "claude", Time: before},
		AgentState: &session.AgentState{Agent: "claude", State: session.AgentWaiting, Time: before, ResumeRef: "abc",
			LooseEnd: &session.LooseEnd{Kind: session.LoosePending, Text: "Queda pendiente el test de expiración del token.", Time: before}}}
	claudeWorking := session.State{Marker: &session.Marker{Text: session.MarkerWorking, Source: "claude", Time: before},
		AgentState: &session.AgentState{Agent: "claude", State: session.AgentWorking, Time: before, ResumeRef: "abc"}}
	paused := session.State{Marker: &session.Marker{Text: session.MarkerPending, Source: "claude", Time: before},
		AgentState: &session.AgentState{Agent: "claude", Time: before, ResumeRef: "abc",
			LooseEnd: &session.LooseEnd{Kind: session.LoosePending, Text: "x", Time: before}}}
	user := &session.Marker{Text: "review", Source: session.SourceUser, Time: before}
	tests := []struct {
		name       string
		in         session.State
		e          session.Event
		wantMarker *session.Marker
		wantState  *session.AgentState
		changed    bool
	}{
		{"promise while open", session.State{}, session.Event{Agent: "claude", Name: "stop", ID: "abc", Message: promise},
			mk(session.MarkerWaiting, "claude"),
			&session.AgentState{Agent: "claude", State: session.AgentWaiting, Time: now, ResumeRef: "abc", LooseEnd: pending}, true},
		{"promise at the close", claudeWaiting, session.Event{Agent: "claude", Name: "end"},
			mk(session.MarkerPending, "claude"),
			&session.AgentState{Agent: "claude", Time: now, ResumeRef: "abc", LooseEnd: claudeWaiting.AgentState.LooseEnd}, true},
		{"question", session.State{}, session.Event{Agent: "claude", Name: "stop", Message: question},
			mk(session.MarkerWaiting, "claude"),
			&session.AgentState{Agent: "claude", State: session.AgentWaiting, Time: now,
				LooseEnd: &session.LooseEnd{Kind: session.LooseQuestion, Text: "¿Borro las notas viejas o las archivo?", Time: now}}, true},
		{"rate limit", claudeWorking, session.Event{Agent: "claude", Name: "failure", Error: "rate_limit", Message: "API Error: Rate limit reached"},
			mk(session.MarkerInterrupted, "claude"),
			&session.AgentState{Agent: "claude", State: session.AgentWaiting, Time: now, ResumeRef: "abc",
				LooseEnd: &session.LooseEnd{Kind: session.LooseInterrupted, Text: "API Error: Rate limit reached", Time: now}}, true},
		{"failure without message", session.State{}, session.Event{Agent: "claude", Name: "failure", Error: "server_error"},
			mk(session.MarkerInterrupted, "claude"),
			&session.AgentState{Agent: "claude", State: session.AgentWaiting, Time: now,
				LooseEnd: &session.LooseEnd{Kind: session.LooseInterrupted, Text: "server_error", Time: now}}, true},
		{"failure without anything", session.State{}, session.Event{Agent: "claude", Name: "failure"},
			mk(session.MarkerInterrupted, "claude"),
			&session.AgentState{Agent: "claude", State: session.AgentWaiting, Time: now,
				LooseEnd: &session.LooseEnd{Kind: session.LooseInterrupted, Time: now}}, true},
		{"failure of another agent", session.State{}, session.Event{Agent: "codex", Name: "failure", Error: "x"},
			nil, nil, false},
		{"clean stop drops the loose end", claudeWaiting, session.Event{Agent: "claude", Name: "stop", Message: "Listo: los tests pasan."},
			mk(session.MarkerWaiting, "claude"),
			&session.AgentState{Agent: "claude", State: session.AgentWaiting, Time: now, ResumeRef: "abc"}, true},
		{"clean close", session.State{Marker: claudeWorking.Marker, AgentState: &session.AgentState{Agent: "claude", State: session.AgentWaiting, Time: before}},
			session.Event{Agent: "claude", Name: "end"},
			nil, &session.AgentState{Agent: "claude", Time: now}, true},
		{"closed mid-turn", claudeWorking, session.Event{Agent: "claude", Name: "end"},
			mk(session.MarkerInterrupted, "claude"),
			&session.AgentState{Agent: "claude", Time: now, ResumeRef: "abc", LooseEnd: &session.LooseEnd{Kind: session.LooseInterrupted, Time: now}}, true},
		{"works again", paused, session.Event{Agent: "claude", Name: "prompt"},
			mk(session.MarkerWorking, "claude"),
			&session.AgentState{Agent: "claude", State: session.AgentWorking, Time: now, ResumeRef: "abc"}, true},
		{"start keeps the loose end", paused, session.Event{Agent: "claude", Name: "start"},
			paused.Marker, paused.AgentState, false},
		{"user marker at the close", session.State{Marker: user, AgentState: claudeWaiting.AgentState},
			session.Event{Agent: "claude", Name: "end"},
			user, &session.AgentState{Agent: "claude", Time: now, ResumeRef: "abc", LooseEnd: claudeWaiting.AgentState.LooseEnd}, true},
		{"another agent ignores the message", session.State{}, session.Event{Agent: "codex", Name: "stop", Message: promise},
			mk(session.MarkerWaiting, "codex"),
			&session.AgentState{Agent: "codex", State: session.AgentWaiting, Time: now}, true},
		{"stop of codex over claude", paused, session.Event{Agent: "codex", Name: "stop", Message: promise},
			paused.Marker, &session.AgentState{Agent: "codex", State: session.AgentWaiting, Time: now}, true},
		{"end of codex keeps claude", paused, session.Event{Agent: "codex", Name: "end"},
			paused.Marker, paused.AgentState, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, changed := session.AgentEvent(tt.in, tt.e, now)
			if changed != tt.changed {
				t.Errorf("changed = %v, want %v", changed, tt.changed)
			}
			if !sameMarker(got.Marker, tt.wantMarker) {
				t.Errorf("marker = %+v, want %+v", got.Marker, tt.wantMarker)
			}
			if !sameAgentState(got.AgentState, tt.wantState) {
				t.Errorf("agent state = %+v (%+v), want %+v", got.AgentState, looseOf(got.AgentState), tt.wantState)
			}
		})
	}
}

func looseOf(a *session.AgentState) any {
	if a == nil || a.LooseEnd == nil {
		return nil
	}
	return *a.LooseEnd
}

func TestShownLooseEnd(t *testing.T) {
	loose := &session.LooseEnd{Kind: session.LoosePending, Text: "Queda pendiente el test."}
	state := func(text, source string, l *session.LooseEnd) session.State {
		return session.State{Marker: &session.Marker{Text: text, Source: source},
			AgentState: &session.AgentState{Agent: "claude", LooseEnd: l}}
	}
	tests := []struct {
		name string
		in   session.State
		want bool
	}{
		{"shown", state(session.MarkerPending, "claude", loose), true},
		{"marker of the user", state(session.MarkerPending, session.SourceUser, loose), false},
		{"glyph of another kind", state(session.MarkerWaiting, "claude", loose), false},
		{"without text", state(session.MarkerInterrupted, "claude", &session.LooseEnd{Kind: session.LooseInterrupted}), false},
		{"question while open", state(session.MarkerWaiting, "claude", &session.LooseEnd{Kind: session.LooseQuestion, Text: "¿Sigo?"}), true},
		{"no loose end", state(session.MarkerPending, "claude", nil), false},
		{"no marker", session.State{AgentState: &session.AgentState{Agent: "claude", LooseEnd: loose}}, false},
	}
	for _, tt := range tests {
		if _, ok := tt.in.ShownLooseEnd(); ok != tt.want {
			t.Errorf("%s: shown = %v, want %v", tt.name, ok, tt.want)
		}
	}
}

func TestDropLooseEnd(t *testing.T) {
	loose := &session.LooseEnd{Kind: session.LoosePending, Text: "x"}
	tests := []struct {
		name    string
		source  string
		agent   string
		dropped bool
	}{
		{"marker of the agent", "claude", "claude", true},
		{"marker of the user", session.SourceUser, "claude", false},
		{"marker of another agent", "codex", "claude", false},
	}
	for _, tt := range tests {
		in := session.State{Marker: &session.Marker{Text: session.MarkerPending, Source: tt.source},
			AgentState: &session.AgentState{Agent: tt.agent, ResumeRef: "abc", LooseEnd: loose}}
		got := session.DropLooseEnd(in)
		if (got.AgentState.LooseEnd == nil) != tt.dropped {
			t.Errorf("%s: loose end = %+v", tt.name, got.AgentState.LooseEnd)
		}
		if got.AgentState.ResumeRef != "abc" || in.AgentState.LooseEnd == nil {
			t.Errorf("%s: changed the rest or its argument", tt.name)
		}
	}
}
