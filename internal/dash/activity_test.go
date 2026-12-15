package dash

import (
	"testing"

	"github.com/jMautone/worktree-manager/internal/session"
)

func TestActivity(t *testing.T) {
	working := &session.AgentState{Agent: "claude", State: session.AgentWorking}
	waiting := &session.AgentState{Agent: "claude", State: session.AgentWaiting}
	closed := &session.AgentState{Agent: "claude"}
	alive := &session.RunState{Run: session.Run{Agent: "codex", PID: 1}, Alive: true}
	gone := &session.RunState{Run: session.Run{Agent: "codex", PID: 1}}
	for _, tc := range []struct {
		name       string
		state      *session.AgentState
		run        *session.RunState
		agent      string
		want, word string
	}{
		{"no agent", nil, nil, "", "", ""},
		{"agent at rest", nil, nil, "claude", "claude", ""},
		{"closed state at rest", closed, nil, "claude", "claude", ""},
		{"waiting", waiting, nil, "claude", "claude", Waiting},
		{"working, other agent recorded", working, nil, "codex", "claude", Working},
		{"running without hooks", nil, alive, "claude", "codex", Running},
		{"closed state, running", closed, alive, "", "codex", Running},
		{"waiting while running", waiting, alive, "claude", "claude", Waiting},
		{"terminal closed while working", working, gone, "claude", "codex", Stopped},
		{"terminal closed while waiting", waiting, gone, "claude", "codex", Stopped},
		{"run file left", nil, gone, "", "codex", Stopped},
	} {
		name, word := Activity(tc.state, tc.run, tc.agent)
		if name != tc.want || word != tc.word {
			t.Errorf("%s: %q %q, want %q %q", tc.name, name, word, tc.want, tc.word)
		}
	}
}

func TestAgentCell(t *testing.T) {
	for _, tc := range []struct {
		name, word, text, style string
	}{
		{"", "", "", ""},
		{"claude", "", "claude", ""},
		{"claude", Working, "claude working", "32"},
		{"claude", Waiting, "claude waiting", "33"},
		{"codex", Running, "codex running", "36"},
		{"codex", Stopped, "codex stopped", "31"},
	} {
		if c := AgentCell(tc.name, tc.word); c.Text != tc.text || c.Style != tc.style {
			t.Errorf("AgentCell(%q, %q) = %+v", tc.name, tc.word, c)
		}
	}
}
