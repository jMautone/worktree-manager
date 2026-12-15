package session_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jMautone/worktree-manager/internal/session"
)

func usage(t *testing.T, err error, want string) *session.UsageError {
	t.Helper()
	var ue *session.UsageError
	if !errors.As(err, &ue) {
		t.Fatalf("err = %v, want a UsageError", err)
	}
	if !strings.Contains(ue.Msg, want) {
		t.Errorf("msg = %q, want it to contain %q", ue.Msg, want)
	}
	return ue
}

func TestParseMark(t *testing.T) {
	op, err := session.ParseMark("feat", "🤖 refactor", true, false)
	if err != nil || op.Text != "🤖 refactor" || op.Read || op.Clear {
		t.Errorf("set: %+v, %v", op, err)
	}
	if op, err := session.ParseMark("feat", "", false, false); err != nil || !op.Read {
		t.Errorf("read: %+v, %v", op, err)
	}
	if op, err := session.ParseMark("feat", "", false, true); err != nil || !op.Clear {
		t.Errorf("clear: %+v, %v", op, err)
	}
	_, err = session.ParseMark("feat", "review", true, true)
	usage(t, err, "--clear")
	_, err = session.ParseMark("feat", "", true, false)
	if ue := usage(t, err, "empty"); !strings.Contains(ue.Hint, "wt mark feat --clear") {
		t.Errorf("hint = %q", ue.Hint)
	}
	_, err = session.ParseMark("feat", "a\nb", true, false)
	usage(t, err, "control character")
}

func TestMarkApplyAndLines(t *testing.T) {
	now := time.Date(2026, 11, 29, 22, 30, 15, 999, time.UTC)
	s := session.State{Vars: map[string]string{"a": "1"}}
	got := session.MarkOp{Text: "x"}.Apply(s, now)
	if got.Marker.Text != "x" || got.Marker.Source != "user" || !got.Marker.Time.Equal(now.Truncate(time.Second)) || got.Vars["a"] != "1" {
		t.Errorf("apply: %+v", got)
	}
	if s.Marker != nil {
		t.Error("apply changed its input")
	}
	if got := (session.MarkOp{Clear: true}).Apply(got, now); got.Marker != nil || got.Vars["a"] != "1" {
		t.Errorf("clear: %+v", got)
	}
	for _, tc := range []struct {
		op   session.MarkOp
		dry  bool
		want []string
	}{
		{session.MarkOp{Text: "x"}, false, []string{"marked worktree /p"}},
		{session.MarkOp{Text: "x"}, true, []string{"would mark worktree /p"}},
		{session.MarkOp{Clear: true}, false, []string{"unmarked worktree /p"}},
		{session.MarkOp{Clear: true}, true, []string{"would unmark worktree /p"}},
		{session.MarkOp{Read: true}, true, nil},
	} {
		if got := tc.op.Lines("/p", tc.dry); !slices.Equal(got, tc.want) {
			t.Errorf("%+v dry=%v: %q, want %q", tc.op, tc.dry, got, tc.want)
		}
	}
}

func TestParseVar(t *testing.T) {
	op, err := session.ParseVar(nil, nil)
	if err != nil || !op.List() {
		t.Errorf("list: %+v, %v", op, err)
	}
	op, err = session.ParseVar([]string{"ticket"}, nil)
	if err != nil || op.Get != "ticket" || op.List() || op.Changes() {
		t.Errorf("get: %+v, %v", op, err)
	}
	op, err = session.ParseVar([]string{"ticket=ABC-123", "query=a=b", "note="}, []string{"old"})
	want := []session.KV{{"ticket", "ABC-123"}, {"query", "a=b"}, {"note", ""}}
	if err != nil || !slices.Equal(op.Set, want) || !slices.Equal(op.Unset, []string{"old"}) {
		t.Errorf("set: %+v, %v", op, err)
	}

	for _, tc := range []struct {
		name        string
		args, unset []string
		want        string
	}{
		{"get and set", []string{"ticket", "owner=nacho"}, nil, "read alone"},
		{"two gets", []string{"a", "b"}, nil, "read alone"},
		{"get and unset", []string{"a"}, []string{"b"}, "read alone"},
		{"uppercase key", []string{"Ticket=ABC"}, nil, `"Ticket"`},
		{"invalid get", []string{"Ticket"}, nil, `"Ticket"`},
		{"invalid unset", nil, []string{"A"}, `"A"`},
		{"empty key", []string{"=x"}, nil, `""`},
		{"set twice", []string{"a=1", "a=2"}, nil, "more than once"},
		{"set and unset", []string{"a=1"}, []string{"a"}, "more than once"},
		{"unset twice", nil, []string{"a", "a"}, "more than once"},
		{"control character", []string{"a=x\ty"}, nil, "control character"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := session.ParseVar(tc.args, tc.unset)
			usage(t, err, tc.want)
		})
	}
}

func TestVarApplyAndLines(t *testing.T) {
	op := session.VarOp{Set: []session.KV{{"new", "2"}, {"b", "x"}}, Unset: []string{"old", "none"}}
	s := session.State{Marker: &session.Marker{Text: "review"}, Vars: map[string]string{"old": "1", "keep": "k"}}
	got := op.Apply(s)
	if len(got.Vars) != 3 || got.Vars["new"] != "2" || got.Vars["keep"] != "k" || got.Marker.Text != "review" {
		t.Errorf("apply: %+v", got)
	}
	if s.Vars["old"] != "1" {
		t.Error("apply changed its input")
	}
	wantLines := []string{"set new on worktree /p", "set b on worktree /p", "unset old on worktree /p", "unset none on worktree /p"}
	if got := op.Lines("/p", false); !slices.Equal(got, wantLines) {
		t.Errorf("lines: %q", got)
	}
	if got := op.Lines("/p", true); got[0] != "would set new on worktree /p" || got[3] != "would unset none on worktree /p" {
		t.Errorf("dry lines: %q", got)
	}
}

func TestMarkApplyWithASource(t *testing.T) {
	now := time.Date(2026, 12, 6, 20, 0, 0, 0, time.UTC)
	got := session.MarkOp{Text: "review", Source: session.SourceMCP}.Apply(session.State{}, now)
	if got.Marker == nil || got.Marker.Text != "review" || got.Marker.Source != "mcp" {
		t.Errorf("apply: %+v", got.Marker)
	}
	if op, _ := session.ParseMark("feat", "review", true, false); op.Apply(session.State{}, now).Marker.Source != session.SourceUser {
		t.Error("wt mark does not set the user's source")
	}
	// A marker of the MCP server is not an agent's: clearing it keeps the
	// loose end of the agent of agent_state.
	s := session.State{
		Marker:     &session.Marker{Text: "review", Source: session.SourceMCP, Time: now},
		AgentState: &session.AgentState{Agent: "claude", LooseEnd: &session.LooseEnd{Kind: session.LoosePending, Text: "x"}},
	}
	if got := (session.MarkOp{Clear: true, Source: session.SourceMCP}).Apply(s, now); got.Marker != nil || got.AgentState.LooseEnd == nil {
		t.Errorf("clear: %+v %+v", got.Marker, got.AgentState)
	}
}
