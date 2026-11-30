package picker

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/jMautone/worktree-manager/internal/textwidth"
)

// row is a row with a marker column, NAME, BRANCH and MARK, searched by the
// last three.
func row(name, branch, mark string) Row {
	return Row{
		Cells:  []Cell{{}, {Text: name, Style: "1"}, {Text: branch, Style: "36"}, {Text: mark}},
		Search: []string{name, branch, mark},
		Status: "/src/" + name,
	}
}

var header = []Cell{{}, {Text: "NAME"}, {Text: "BRANCH"}, {Text: "MARK"}}

func names(m Model) []string {
	var out []string
	for _, i := range m.Visible() {
		out = append(out, m.rows[i].Cells[1].Text)
	}
	return out
}

func press(m Model, keys ...tea.KeyPressMsg) Model {
	for _, k := range keys {
		next, _ := m.Update(k)
		m = next.(Model)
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
	down     = tea.KeyPressMsg{Code: tea.KeyDown}
	up       = tea.KeyPressMsg{Code: tea.KeyUp}
	pgDown   = tea.KeyPressMsg{Code: tea.KeyPgDown}
	pgUp     = tea.KeyPressMsg{Code: tea.KeyPgUp}
	ctrlN    = tea.KeyPressMsg{Code: 'n', Mod: tea.ModCtrl}
	ctrlP    = tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl}
	ctrlU    = tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}
	ctrlC    = tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	enter    = tea.KeyPressMsg{Code: tea.KeyEnter}
	esc      = tea.KeyPressMsg{Code: tea.KeyEscape}
	bksp     = tea.KeyPressMsg{Code: tea.KeyBackspace}
	f5       = tea.KeyPressMsg{Code: tea.KeyF5}
	altX     = tea.KeyPressMsg{Code: 'x', Mod: tea.ModAlt}
	sampleRs = []Row{
		row("main", "main", ""),
		row("auth", "fix/auth", "review PR 12"),
		row("billing", "feature/billing", ""),
		row("docs", "docs", ""),
		row("w1", "feature/login", ""),
	}
)

func TestFilter(t *testing.T) {
	for _, tc := range []struct {
		name  string
		keys  []tea.KeyPressMsg
		want  []string
		query string
	}{
		{"empty", nil, []string{"main", "auth", "billing", "docs", "w1"}, ""},
		{"by name", text("bil"), []string{"billing"}, "bil"},
		{"by branch, ignoring case", text("LOGIN"), []string{"w1"}, "LOGIN"},
		{"by marker", text("review"), []string{"auth"}, "review"},
		{"substring of several", text("feature"), []string{"billing", "w1"}, "feature"},
		{"two words", text("feat bil"), []string{"billing"}, "feat bil"},
		{"two words in different columns", text("fix 12"), []string{"auth"}, "fix 12"},
		{"nothing matches", text("zzz"), nil, "zzz"},
		{"backspace", append(text("bilx"), bksp), []string{"billing"}, "bil"},
		{"backspace on an empty filter", []tea.KeyPressMsg{bksp}, []string{"main", "auth", "billing", "docs", "w1"}, ""},
		{"ctrl-u clears", append(text("bil"), ctrlU), []string{"main", "auth", "billing", "docs", "w1"}, ""},
		{"ignored keys", []tea.KeyPressMsg{f5, altX}, []string{"main", "auth", "billing", "docs", "w1"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := press(New(header, sampleRs, false), tc.keys...)
			if got := names(m); !slices.Equal(got, tc.want) {
				t.Errorf("rows = %v, want %v", got, tc.want)
			}
			if m.Filter() != tc.query {
				t.Errorf("filter = %q, want %q", m.Filter(), tc.query)
			}
		})
	}
}

func TestFilterMultibyteBackspace(t *testing.T) {
	m := press(New(header, []Row{row("café", "c", "")}, false), append(text("café"), bksp)...)
	if m.Filter() != "caf" {
		t.Errorf("filter = %q, want caf", m.Filter())
	}
}

func TestFilterMovesCursorToFirst(t *testing.T) {
	m := press(New(header, sampleRs, false), down, down, down)
	m = press(m, text("e")...)
	if got, want := m.Current(), m.Visible()[0]; got != want {
		t.Errorf("cursor on %d, want the first row shown (%d)", got, want)
	}
	m = press(m, down)
	m = press(m, bksp)
	if got := m.Current(); got != 0 {
		t.Errorf("after backspace the cursor is on %d, want 0", got)
	}
}

func TestPaste(t *testing.T) {
	next, _ := New(header, sampleRs, false).Update(tea.PasteMsg{Content: "feat\nbil"})
	if got := next.(Model).Filter(); got != "feat bil" {
		t.Errorf("filter = %q", got)
	}
}

func TestMoveCursor(t *testing.T) {
	rows := []Row{row("main", "main", ""), row("alpha", "a", ""), row("beta", "b", "")}
	for _, tc := range []struct {
		name string
		keys []tea.KeyPressMsg
		want int
	}{
		{"starts on the first row", nil, 0},
		{"down and up", []tea.KeyPressMsg{down, down, down, up}, 1},
		{"stops at the last", []tea.KeyPressMsg{down, down, down, down}, 2},
		{"stops at the first", []tea.KeyPressMsg{up, up}, 0},
		{"emacs keys", []tea.KeyPressMsg{ctrlN, ctrlN, ctrlP}, 1},
		{"page down", []tea.KeyPressMsg{pgDown}, 2},
		{"page up", []tea.KeyPressMsg{pgDown, pgUp}, 0},
		{"ignored key", []tea.KeyPressMsg{down, f5}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := press(New(header, rows, false), tc.keys...).Current(); got != tc.want {
				t.Errorf("cursor on %d, want %d", got, tc.want)
			}
		})
	}
}

func many(n int) []Row {
	var rows []Row
	for i := range n {
		rows = append(rows, row(fmt.Sprintf("wt%02d", i+1), fmt.Sprintf("b%02d", i+1), ""))
	}
	return rows
}

func sized(m Model, w, h int) Model {
	next, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return next.(Model)
}

// TestScroll: "More rows than fit". With 50 rows in 20 lines, the 30th row
// is on the screen once the cursor is on it.
func TestScroll(t *testing.T) {
	m := sized(New(header, many(50), false), 80, 20)
	for range 29 {
		m = press(m, down)
	}
	if m.Current() != 29 {
		t.Fatalf("cursor on %d", m.Current())
	}
	lines := strings.Split(m.Render(), "\n")
	if len(lines) != 20 {
		t.Errorf("%d lines, want 20", len(lines))
	}
	if !strings.Contains(m.Render(), ">   wt30") {
		t.Errorf("the 30th row is not on the screen:\n%s", m.Render())
	}
	m = press(m, pgDown, pgDown, pgDown)
	if m.Current() != 49 || !strings.Contains(m.Render(), ">   wt50") {
		t.Errorf("after page down the cursor is on %d:\n%s", m.Current(), m.Render())
	}
	m = press(m, pgUp)
	if want := 49 - 17; m.Current() != want {
		t.Errorf("after page up the cursor is on %d, want %d", m.Current(), want)
	}
	if !strings.Contains(m.Render(), fmt.Sprintf(">   wt%02d", 49-17+1)) {
		t.Errorf("the cursor is not on the screen:\n%s", m.Render())
	}
}

// TestResizeKeepsCursor: shrinking the terminal keeps the cursor on the
// screen.
func TestResizeKeepsCursor(t *testing.T) {
	m := sized(New(header, many(50), false), 80, 40)
	for range 30 {
		m = press(m, down)
	}
	m = sized(m, 80, 10)
	if !strings.Contains(m.Render(), ">   wt31") {
		t.Errorf("the cursor left the screen:\n%s", m.Render())
	}
}

var sgr = regexp.MustCompile("\x1b\\[[0-9;]*m")

func TestRenderLayout(t *testing.T) {
	m := sized(New(header, sampleRs, false), 80, 10)
	m = press(m, down)
	lines := strings.Split(m.Render(), "\n")
	if len(lines) != 10 {
		t.Fatalf("%d lines, want 10:\n%s", len(lines), m.Render())
	}
	if !strings.HasPrefix(lines[0], Prompt) || !strings.HasSuffix(lines[0], "5/5") || textwidth.Width(lines[0]) != 80 {
		t.Errorf("prompt line %q", lines[0])
	}
	if lines[1] != "    NAME     BRANCH           MARK" {
		t.Errorf("header %q", lines[1])
	}
	if lines[2] != "    main     main" {
		t.Errorf("first row %q", lines[2])
	}
	if lines[3] != ">   auth     fix/auth         review PR 12" {
		t.Errorf("highlighted row %q", lines[3])
	}
	if lines[9] != "/src/auth" {
		t.Errorf("status line %q", lines[9])
	}
	m = press(m, text("bil")...)
	if lines := strings.Split(m.Render(), "\n"); !strings.HasSuffix(lines[0], "1/5") || !strings.HasPrefix(lines[0], "cd> bil ") {
		t.Errorf("prompt line with a filter %q", lines[0])
	}
}

// TestRenderEmoji: "Marked worktree". The columns after an emoji start at
// the same offset in every row.
func TestRenderEmoji(t *testing.T) {
	rows := []Row{
		{Cells: []Cell{{Text: "@"}, {Text: "🤖 refactor"}, {Text: "C1"}}},
		{Cells: []Cell{{}, {Text: "review"}, {Text: "C2"}}},
		{Cells: []Cell{{}, {Text: "👩‍💻 pair"}, {Text: "C3"}}},
		{Cells: []Cell{{}, {Text: "⏸️ pending"}, {Text: "C4"}}},
	}
	for _, color := range []bool{false, true} {
		m := sized(New([]Cell{{}, {Text: "MARK"}, {Text: "C"}}, rows, color), 80, 10)
		lines := strings.Split(sgr.ReplaceAllString(m.Render(), ""), "\n")
		want := -1
		for i := range rows {
			l := lines[2+i]
			off := textwidth.Width(l[:strings.Index(l, fmt.Sprintf("C%d", i+1))])
			if want < 0 {
				want = off
			}
			if off != want {
				t.Errorf("color %v: line %q: column at %d, want %d", color, l, off, want)
			}
		}
	}
}

// TestRenderNarrow: "Narrow terminal". No line is wider than the terminal.
func TestRenderNarrow(t *testing.T) {
	rows := append(many(3), row("a-very-long-worktree-name", "feature/a-very-long-branch-name", "🤖 refactoring the parser"))
	rows[3].Status = "/a/very/long/path/to/the/worktree/a-very-long-worktree-name  fix the parser"
	for _, color := range []bool{false, true} {
		for _, w := range []int{40, 12, 3, 1} {
			m := sized(New(header, rows, color), w, 10)
			m = press(m, down, down, down)
			for _, l := range strings.Split(m.Render(), "\n") {
				if got := textwidth.Width(sgr.ReplaceAllString(l, "")); got > w {
					t.Errorf("color %v, width %d: line %q is %d wide", color, w, l, got)
				}
			}
		}
	}
	m := sized(New(header, rows, false), 40, 10)
	m = press(m, down, down, down)
	if !strings.Contains(m.Render(), "…") {
		t.Errorf("no ellipsis where a line was cut:\n%s", m.Render())
	}
}

// TestRenderWithoutColor: "Picker without color". No escape sequence, and
// the cursor column marks the highlighted row.
func TestRenderWithoutColor(t *testing.T) {
	m := sized(New(header, sampleRs, false), 80, 10)
	if out := m.Render(); strings.Contains(out, "\x1b") {
		t.Errorf("escape sequence without color: %q", out)
	}
	if !strings.Contains(m.Render(), "\n> ") {
		t.Errorf("no > on the highlighted row:\n%s", m.Render())
	}
}

func TestRenderWithColor(t *testing.T) {
	m := sized(New(header, sampleRs, true), 80, 10)
	lines := strings.Split(m.Render(), "\n")
	if !strings.Contains(lines[2], "\x1b[7;1mmain\x1b[0m") {
		t.Errorf("highlighted row not in reverse video: %q", lines[2])
	}
	if !strings.Contains(lines[3], "\x1b[1mauth\x1b[0m") || strings.Contains(lines[3], "\x1b[7") {
		t.Errorf("other row: %q", lines[3])
	}
}

func TestEnterAndCancel(t *testing.T) {
	m := New(header, sampleRs, false)
	next, cmd := press(m, text("doc")...).Update(enter)
	if i, ok := next.(Model).Chosen(); !ok || i != 3 || cmd == nil {
		t.Errorf("enter chose %d, %v", i, ok)
	}
	next, cmd = press(m, text("zzz")...).Update(enter)
	if _, ok := next.(Model).Chosen(); ok || cmd != nil {
		t.Errorf("enter with no row closed the picker")
	}
	for _, k := range []tea.KeyPressMsg{esc, ctrlC} {
		next, cmd := m.Update(k)
		if _, ok := next.(Model).Chosen(); ok || cmd == nil {
			t.Errorf("%s did not cancel", k)
		}
	}
}

func TestRowUpdate(t *testing.T) {
	m := sized(New(header, sampleRs, false), 80, 10)
	m = press(m, down, down)
	r := row("billing", "feature/billing", "")
	r.Cells = append(r.Cells, Cell{Text: "~2"})
	next, _ := m.Update(RowUpdate{Index: 2, Row: r})
	m = next.(Model)
	if m.Current() != 2 {
		t.Errorf("the update moved the cursor to %d", m.Current())
	}
	if !strings.Contains(m.Render(), "~2") {
		t.Errorf("update not drawn:\n%s", m.Render())
	}
	next, _ = m.Update(RowUpdate{Index: 99, Row: r})
	if next.(Model).Current() != 2 {
		t.Errorf("an update out of range changed the picker")
	}
}
