package dash

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/jMautone/worktree-manager/internal/picker"
	"github.com/jMautone/worktree-manager/internal/textwidth"
)

// row is a session with NAME, AGENT and MARK, searched by all three.
func row(name, agent, mark string) Row {
	return Row{
		Key:    "/src/" + name,
		Cells:  []picker.Cell{{}, {Text: name, Style: "1"}, {Text: agent, Style: "33"}, {Text: mark}},
		Search: []string{name, agent, mark},
		Status: "/src/" + name,
	}
}

var header = []picker.Cell{{}, {Text: "NAME"}, {Text: "AGENT"}, {Text: "MARK"}}

// fake records the actions it ran and answers as told.
type fake struct {
	calls     []string
	resumeOK  bool
	terminals []string
	preferred int
	closeOK   bool
	refreshed int
}

func (f *fake) CanResume(key string) (string, bool) {
	f.calls = append(f.calls, "can-resume "+key)
	return "shell integration is not active", f.resumeOK
}
func (f *fake) Terminals(key string) ([]string, int, string) {
	return f.terminals, f.preferred, "no terminal launcher is defined"
}
func (f *fake) Launch(key, l string) string {
	f.calls = append(f.calls, "launch "+key+" "+l)
	return "launched " + key + " in " + l
}
func (f *fake) Note(key, text string) string {
	f.calls = append(f.calls, "note "+key+" "+text)
	return "noted " + key
}
func (f *fake) PlanClose(key string) (string, bool) {
	if !f.closeOK {
		return "cannot remove the main worktree", false
	}
	return "remove " + key + "? [y/N]", true
}
func (f *fake) Close(key string) string {
	f.calls = append(f.calls, "close "+key)
	return "removed " + key
}

func names(m Model) []string {
	var out []string
	for _, k := range m.Visible() {
		out = append(out, strings.TrimPrefix(k, "/src/"))
	}
	return out
}

// press applies keys, running at once the action a key starts.
func press(m Model, keys ...tea.KeyPressMsg) Model {
	for _, k := range keys {
		next, cmd := m.Update(k)
		m = next.(Model)
		if cmd != nil {
			if msg := cmd(); msg != nil {
				if _, ok := msg.(doneMsg); ok {
					next, _ := m.Update(msg)
					m = next.(Model)
				}
			}
		}
	}
	return m
}

func text(s string) []tea.KeyPressMsg {
	var out []tea.KeyPressMsg
	for _, r := range s {
		out = append(out, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	return out
}

var (
	down  = tea.KeyPressMsg{Code: tea.KeyDown}
	up    = tea.KeyPressMsg{Code: tea.KeyUp}
	home  = tea.KeyPressMsg{Code: tea.KeyHome}
	end   = tea.KeyPressMsg{Code: tea.KeyEnd}
	ctrlN = tea.KeyPressMsg{Code: 'n', Mod: tea.ModCtrl}
	ctrlU = tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}
	ctrlC = tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	enter = tea.KeyPressMsg{Code: tea.KeyEnter}
	esc   = tea.KeyPressMsg{Code: tea.KeyEscape}
	bs    = tea.KeyPressMsg{Code: tea.KeyBackspace}
)

func key(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Text: string(r)} }

func sample() []Row {
	return []Row{row("alpha", "codex working", ""), row("beta", "", "review"), row("main", "claude", "")}
}

func newModel(f *fake) Model { return New(header, sample(), false, f, func() { f.refreshed++ }) }

// Scenario "Down and up", with j and k, and the other moves.
func TestMoving(t *testing.T) {
	m := newModel(&fake{})
	if m.Current() != "/src/alpha" {
		t.Fatalf("cursor starts on %q", m.Current())
	}
	if m = press(m, key('j'), key('j'), key('j'), key('k')); m.Current() != "/src/beta" {
		t.Errorf("after j j j k: %q", m.Current())
	}
	if m = press(m, home); m.Current() != "/src/alpha" {
		t.Errorf("home: %q", m.Current())
	}
	if m = press(m, end); m.Current() != "/src/main" {
		t.Errorf("end: %q", m.Current())
	}
	if m = press(m, up, ctrlN); m.Current() != "/src/main" {
		t.Errorf("up, ctrl+n: %q", m.Current())
	}
	if m = press(m, key('?'), down); m.Current() != "/src/main" {
		t.Errorf("unused key moved the cursor: %q", m.Current())
	}
}

// Scenarios "Filter by agent", "Letters in the filter" and "Escape
// clears".
func TestFilter(t *testing.T) {
	f := &fake{closeOK: true, terminals: []string{"rec"}}
	m := newModel(f)
	m = press(m, append(append([]tea.KeyPressMsg{key('/')}, text("codex")...), enter)...)
	if got := names(m); !slices.Equal(got, []string{"alpha"}) {
		t.Errorf("filter codex: %v", got)
	}
	if m.Filter() != "codex" || m.mode != normal {
		t.Errorf("filter %q, mode %v", m.Filter(), m.mode)
	}
	m = press(m, esc)
	if got := names(m); len(got) != 3 || m.Filter() != "" {
		t.Errorf("esc did not clear: %v %q", got, m.Filter())
	}
	if m.Result().Outcome != Quit {
		t.Error("result changed")
	}

	m = press(m, append([]tea.KeyPressMsg{key('/')}, text("xl")...)...)
	if m.Filter() != "xl" || len(f.calls) != 0 {
		t.Errorf("filter %q, calls %v", m.Filter(), f.calls)
	}
	m = press(m, bs)
	if m.Filter() != "x" {
		t.Errorf("backspace: %q", m.Filter())
	}
	m = press(m, ctrlU, esc)
	if m.Filter() != "" || m.mode != normal {
		t.Errorf("ctrl+u, esc: %q %v", m.Filter(), m.mode)
	}
	// Esc in the filter closes it, clearing it, without leaving.
	m = press(m, key('/'), key('b'), esc)
	if m.Filter() != "" || len(names(m)) != 3 {
		t.Errorf("esc in the filter: %q", m.Filter())
	}
}

func TestResume(t *testing.T) {
	f := &fake{}
	m := press(newModel(f), down, enter)
	if m.Result().Outcome == Resume || m.Message() != "shell integration is not active" {
		t.Errorf("resume refused: %+v, %q", m.Result(), m.Message())
	}
	f.resumeOK = true
	next, cmd := m.Update(enter)
	m = next.(Model)
	if m.Result() != (Result{Outcome: Resume, Key: "/src/beta"}) || cmd == nil {
		t.Errorf("resume: %+v", m.Result())
	}
}

func TestLaunch(t *testing.T) {
	f := &fake{}
	m := press(newModel(f), key('l'))
	if m.mode != normal || m.Message() != "no terminal launcher is defined" {
		t.Errorf("no terminals: %v %q", m.mode, m.Message())
	}
	f.terminals, f.preferred = []string{"a", "rec", "warp"}, 1
	m = press(m, key('l'))
	if m.mode != choose || m.choices[m.choice] != "rec" {
		t.Fatalf("profile's terminal first: %v %v", m.mode, m.choice)
	}
	if line := m.statusLine(); !strings.Contains(line, "[rec]") {
		t.Errorf("status %q", line)
	}
	m = press(m, key('j'), key('k'), key('k'), esc)
	if m.mode != normal || len(f.calls) != 0 {
		t.Errorf("esc launched: %v", f.calls)
	}
	m = press(m, key('l'), key('j'), enter)
	if !slices.Equal(f.calls, []string{"launch /src/alpha warp"}) || m.Message() != "launched /src/alpha in warp" {
		t.Errorf("calls %v, message %q", f.calls, m.Message())
	}
	// The message stays until the next key.
	if m = press(m, down); m.Message() != "" {
		t.Errorf("message after a key: %q", m.Message())
	}
}

func TestNote(t *testing.T) {
	f := &fake{}
	m := press(newModel(f), key('n'))
	m = press(m, text("wait for review")...)
	if !strings.HasPrefix(m.statusLine(), "note> wait for review") {
		t.Errorf("status %q", m.statusLine())
	}
	m = press(m, esc)
	if len(f.calls) != 0 || m.mode != normal {
		t.Errorf("esc noted: %v", f.calls)
	}
	m = press(m, key('n'), tea.KeyPressMsg{Code: 0x1b, Text: "\x1b"}, enter)
	if len(f.calls) != 0 {
		t.Errorf("an empty note was written: %v", f.calls)
	}
	m = press(m, key('n'))
	m = press(m, text("a\tb")...)
	m = press(m, bs, key('c'), enter)
	if !slices.Equal(f.calls, []string{"note /src/alpha ac"}) || m.Message() != "noted /src/alpha" {
		t.Errorf("calls %v, message %q", f.calls, m.Message())
	}
}

func TestClose(t *testing.T) {
	f := &fake{}
	m := press(newModel(f), key('x'))
	if m.mode != normal || m.Message() != "cannot remove the main worktree" {
		t.Errorf("refused close: %v %q", m.mode, m.Message())
	}
	f.closeOK = true
	m = press(m, key('x'))
	if m.mode != confirm || m.statusLine() != "remove /src/alpha? [y/N]" {
		t.Errorf("question %q", m.statusLine())
	}
	m = press(m, key('n'))
	if len(f.calls) != 0 || m.mode != normal {
		t.Errorf("n closed: %v", f.calls)
	}
	m = press(m, key('x'), key('y'))
	if !slices.Equal(f.calls, []string{"close /src/alpha"}) || m.Message() != "removed /src/alpha" {
		t.Errorf("calls %v, message %q", f.calls, m.Message())
	}
}

// While an action runs, keys do nothing, and Ctrl-C waits for its end.
func TestBusy(t *testing.T) {
	f := &fake{closeOK: true}
	m := newModel(f)
	m = press(m, key('x'))
	next, cmd := m.Update(key('y'))
	m = next.(Model)
	if m.mode != busy || cmd == nil {
		t.Fatalf("mode %v", m.mode)
	}
	if !strings.Contains(m.Render(), "working…") {
		t.Error("busy keys line")
	}
	m = press(m, key('q'), key('x'), key('n'))
	if m.mode != busy {
		t.Errorf("a key left busy: %v", m.mode)
	}
	next, quit := m.Update(ctrlC)
	m = next.(Model)
	if quit != nil {
		t.Error("ctrl+c quit before the action ended")
	}
	next, quit = m.Update(cmd())
	m = next.(Model)
	if quit == nil || m.Result().Outcome != Interrupted {
		t.Errorf("after the action: %+v", m.Result())
	}
}

func TestLeaving(t *testing.T) {
	for _, tc := range []struct {
		keys []tea.KeyPressMsg
		want Outcome
	}{
		{[]tea.KeyPressMsg{key('q')}, Quit},
		{[]tea.KeyPressMsg{esc}, Quit},
		{[]tea.KeyPressMsg{ctrlC}, Interrupted},
		{[]tea.KeyPressMsg{key('n'), ctrlC}, Interrupted},
	} {
		m := newModel(&fake{})
		var cmd tea.Cmd
		for _, k := range tc.keys {
			var next tea.Model
			next, cmd = m.Update(k)
			m = next.(Model)
		}
		if cmd == nil || m.Result().Outcome != tc.want {
			t.Errorf("%v: %+v", tc.keys, m.Result())
		}
	}
	f := &fake{}
	press(newModel(f), key('r'))
	if f.refreshed != 1 {
		t.Errorf("r refreshed %d times", f.refreshed)
	}
}

// Scenario "Cursor follows its session", and a row that goes away.
func TestSnapshotKeepsCursor(t *testing.T) {
	m := press(newModel(&fake{}), down)
	next, _ := m.Update(Snapshot{Rows: []Row{row("beta", "", ""), row("alpha", "", ""), row("main", "", "")}})
	m = next.(Model)
	if m.Current() != "/src/beta" {
		t.Errorf("cursor on %q", m.Current())
	}
	m = press(m, down)
	next, _ = m.Update(Snapshot{Rows: []Row{row("beta", "", ""), row("main", "", "")}})
	m = next.(Model)
	if m.Current() != "/src/main" {
		t.Errorf("after alpha left: %q", m.Current())
	}
	next, _ = m.Update(Snapshot{Rows: []Row{row("beta", "", "")}})
	m = next.(Model)
	if m.Current() != "/src/beta" {
		t.Errorf("on the last row: %q", m.Current())
	}
	next, _ = m.Update(RowUpdate{Row: row("beta", "codex running", "")})
	m = next.(Model)
	if !strings.Contains(m.Render(), "codex running") {
		t.Error("row update not drawn")
	}
	next, _ = m.Update(Snapshot{})
	m = next.(Model)
	if m.Current() != "" {
		t.Errorf("no rows: %q", m.Current())
	}
	m = press(m, enter, key('l'), key('n'), key('x'), down)
	if m.Result().Outcome != Quit {
		t.Errorf("keys without rows: %+v", m.Result())
	}
}

var sgr = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func TestLayout(t *testing.T) {
	m := newModel(&fake{})
	lines := strings.Split(m.Render(), "\n")
	if len(lines) != defaultHeight {
		t.Errorf("%d lines", len(lines))
	}
	if !strings.HasPrefix(lines[0], "wt dash") || !strings.HasSuffix(lines[0], "3/3") {
		t.Errorf("title %q", lines[0])
	}
	if !strings.Contains(lines[1], "NAME") || !strings.HasPrefix(lines[2], "> ") || !strings.HasPrefix(lines[3], "  ") {
		t.Errorf("lines %q", lines[:4])
	}
	if lines[len(lines)-1] != Keys || lines[len(lines)-2] != "/src/alpha" {
		t.Errorf("status and keys %q", lines[len(lines)-2:])
	}
	// Scenario "Dashboard without color".
	if sgr.MatchString(m.Render()) {
		t.Error("color without color")
	}
	c := New(header, sample(), true, &fake{}, nil)
	if !strings.Contains(c.Render(), "\x1b[7") {
		t.Error("no reverse video with color")
	}

	// Scenario "Narrow terminal".
	next, _ := m.Update(tea.WindowSizeMsg{Width: 40, Height: 24})
	m = next.(Model)
	for _, l := range strings.Split(m.Render(), "\n") {
		if w := textwidth.Width(sgr.ReplaceAllString(l, "")); w > 40 {
			t.Errorf("line of %d columns: %q", w, l)
		}
	}

	// Scenario "More rows than fit".
	var rows []Row
	for i := range 50 {
		rows = append(rows, row(fmt.Sprintf("w%02d", i), "", ""))
	}
	m = New(header, rows, false, &fake{}, nil)
	next, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	m = next.(Model)
	for range 29 {
		m = press(m, down)
	}
	if !regexp.MustCompile(`(?m)^>\s+w29`).MatchString(m.Render()) {
		t.Error("the 30th row is not visible")
	}

	// Under 6 lines: the highlighted row and the status line.
	next, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 4})
	m = next.(Model)
	if lines := strings.Split(m.Render(), "\n"); len(lines) != 2 || !regexp.MustCompile(`^>\s+w29`).MatchString(lines[0]) {
		t.Errorf("small terminal: %q", lines)
	}
}
