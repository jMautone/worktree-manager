// Package dash is the session dashboard of wt dash: rows of sessions,
// refreshed while it is open, and actions on the highlighted one. It knows
// nothing about git, worktrees or hooks: the caller gives it rows of cells
// keyed by worktree, sends new versions of them as it reads them again,
// and runs the actions through Actions.
//
// The model is plain data. Its modes, keys, filtering, cursor and drawing
// are functions of it, which the tests drive without a terminal; Run is
// the only part that needs one.
package dash

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/jMautone/worktree-manager/internal/picker"
	"github.com/jMautone/worktree-manager/internal/textwidth"
)

// Row is one session of the dashboard.
type Row struct {
	// Key names the session across refreshes: its worktree's path.
	Key   string
	Cells []picker.Cell
	// Search holds the texts the filter looks in.
	Search []string
	// Status is the status line while the row is highlighted.
	Status string
}

// Snapshot replaces every row, in order.
type Snapshot struct{ Rows []Row }

// RowUpdate replaces the row with the same Key, if it is shown.
type RowUpdate struct{ Row Row }

// Actions runs what the keys ask, on the session with key. Each returns
// the message of the status line; the ones that may refuse say whether
// they go on.
type Actions interface {
	// CanResume says whether Enter may close the dashboard to resume, and
	// the message when it may not.
	CanResume(key string) (msg string, ok bool)
	// Terminals are the launchers l offers, with the index of the one to
	// highlight first, or the message when there is none.
	Terminals(key string) (names []string, preferred int, msg string)
	Launch(key, launcher string) string
	Note(key, text string) string
	// PlanClose is the question x asks, or, with ok false, the message
	// that replaces it.
	PlanClose(key string) (question string, ok bool)
	Close(key string) string
}

// Outcome is how the dashboard closed.
type Outcome int

const (
	Quit        Outcome = iota // q or Esc: exit 0
	Interrupted                // Ctrl-C: exit 130
	Resume                     // Enter: resume Result.Key
)

// Result is how the dashboard closed and, to resume, the session's key.
type Result struct {
	Outcome Outcome
	Key     string
}

// The modes of the dashboard: what keys do.
type mode int

const (
	normal  mode = iota
	filter       // typing the filter, after /
	choose       // choosing a terminal, after l
	note         // typing a note, after n
	confirm      // answering the question of x
	busy         // an action runs
)

// Keys is the line of keys in the normal mode.
const Keys = "enter resume  l launch  n note  x close  / filter  r refresh  q quit"

var modeKeys = map[mode]string{
	filter:  "enter keep  esc clear",
	choose:  "enter launch  esc back",
	note:    "enter save  esc cancel",
	confirm: "y yes  any other key no",
	busy:    "working…",
}

// Title starts the first line.
const Title = "wt dash"

// chrome is the lines that are not rows: title, header, status and keys.
const chrome = 4

// minHeight is the height under which only the highlighted row and the
// status line are drawn.
const minHeight = 6

const (
	styleReverse = "7"
	styleDim     = "2"
)

// Default size until the terminal reports its own.
const (
	defaultWidth  = 80
	defaultHeight = 24
)

// refreshMsg asks the caller to read everything again (r).
type refreshMsg struct{}

// doneMsg is the end of an action, with its message.
type doneMsg struct{ msg string }

// Model is the state of the dashboard.
type Model struct {
	header  []picker.Cell
	rows    []Row
	widths  []int
	color   bool
	actions Actions
	// refresh, when not nil, is called by r.
	refresh func()

	mode    mode
	filter  []rune
	visible []int // indexes of the rows that match the filter, in order
	cursor  int   // index into visible
	offset  int   // first index into visible on the screen

	input []rune // the note being typed

	choices []string // the terminals of l
	choice  int

	question string // the question of x
	target   string // the key the open action is about

	msg string // the message of the last action, until the next key

	quitAfter *Result // the way out asked while an action ran

	width, height int

	result Result

	frame func(string) // see Options.Frame
}

// New is a dashboard over rows, with header as the header line, the cursor
// on the first row, and no filter. color draws the cells' styles and the
// highlighted row in reverse video. refresh, when not nil, runs on r.
func New(header []picker.Cell, rows []Row, color bool, actions Actions, refresh func()) Model {
	m := Model{
		header:  header,
		color:   color,
		actions: actions,
		refresh: refresh,
		width:   defaultWidth,
		height:  defaultHeight,
		result:  Result{Outcome: Quit},
	}
	m.setRows(rows, "")
	m.cursor, m.offset = 0, 0
	return m
}

// Result is how the dashboard closed.
func (m Model) Result() Result { return m.result }

// Current is the key of the highlighted row, "" when no row is shown.
func (m Model) Current() string {
	if len(m.visible) == 0 {
		return ""
	}
	return m.rows[m.visible[m.cursor]].Key
}

// Visible is the keys of the rows shown, in order.
func (m Model) Visible() []string {
	keys := make([]string, len(m.visible))
	for i, v := range m.visible {
		keys[i] = m.rows[v].Key
	}
	return keys
}

// Filter is the filter as typed.
func (m Model) Filter() string { return string(m.filter) }

// Message is the message of the status line, "" for none.
func (m Model) Message() string { return m.msg }

// Init implements tea.Model.
func (m Model) Init() tea.Cmd { return nil }

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		return m.key(msg)
	case tea.PasteMsg:
		m.typeText(strings.Join(strings.Fields(msg.Content), " "))
	case tea.WindowSizeMsg:
		m.resize(msg.Width, msg.Height)
	case Snapshot:
		m.setRows(msg.Rows, m.Current())
	case RowUpdate:
		m.updateRow(msg.Row)
	case doneMsg:
		m.mode, m.msg = normal, msg.msg
		if m.quitAfter != nil {
			m.result = *m.quitAfter
			return m, tea.Quit
		}
	}
	return m, nil
}

// key applies one key press in the current mode.
func (m Model) key(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	s := k.String()
	if s == "ctrl+c" {
		r := Result{Outcome: Interrupted}
		if m.mode == busy {
			m.quitAfter = &r
			return m, nil
		}
		m.result = r
		return m, tea.Quit
	}
	if m.mode != busy {
		m.msg = ""
	}
	switch m.mode {
	case filter:
		return m.filterKey(k, s)
	case choose:
		return m.chooseKey(s)
	case note:
		return m.noteKey(k, s)
	case confirm:
		m.mode = normal
		if s == "y" {
			key := m.target
			return m.run(func(a Actions) string { return a.Close(key) })
		}
		return m, nil
	case busy:
		return m, nil
	}
	return m.normalKey(s)
}

func (m Model) normalKey(s string) (tea.Model, tea.Cmd) {
	switch s {
	case "q":
		m.result = Result{Outcome: Quit}
		return m, tea.Quit
	case "esc":
		if len(m.filter) > 0 {
			m.filter = nil
			m.refilter()
			return m, nil
		}
		m.result = Result{Outcome: Quit}
		return m, tea.Quit
	case "down", "j", "ctrl+n":
		m.move(1)
	case "up", "k", "ctrl+p":
		m.move(-1)
	case "pgdown":
		m.move(m.page())
	case "pgup":
		m.move(-m.page())
	case "home":
		m.move(-len(m.visible))
	case "end":
		m.move(len(m.visible))
	case "/":
		m.mode = filter
	case "r":
		if m.refresh != nil {
			m.refresh()
		}
	case "enter":
		key := m.Current()
		if key == "" {
			return m, nil
		}
		if msg, ok := m.actions.CanResume(key); !ok {
			m.msg = msg
			return m, nil
		}
		m.result = Result{Outcome: Resume, Key: key}
		return m, tea.Quit
	case "l":
		key := m.Current()
		if key == "" {
			return m, nil
		}
		names, preferred, msg := m.actions.Terminals(key)
		if len(names) == 0 {
			m.msg = msg
			return m, nil
		}
		m.mode, m.target, m.choices = choose, key, names
		m.choice = min(max(preferred, 0), len(names)-1)
	case "n":
		if key := m.Current(); key != "" {
			m.mode, m.target, m.input = note, key, nil
		}
	case "x":
		key := m.Current()
		if key == "" {
			return m, nil
		}
		q, ok := m.actions.PlanClose(key)
		if !ok {
			m.msg = q
			return m, nil
		}
		m.mode, m.target, m.question = confirm, key, q
	}
	return m, nil
}

func (m Model) filterKey(k tea.KeyPressMsg, s string) (tea.Model, tea.Cmd) {
	switch s {
	case "enter":
		m.mode = normal
	case "esc":
		m.mode = normal
		if len(m.filter) > 0 {
			m.filter = nil
			m.refilter()
		}
	case "backspace", "ctrl+h":
		if len(m.filter) > 0 {
			m.filter = m.filter[:len(m.filter)-1]
			m.refilter()
		}
	case "ctrl+u":
		if len(m.filter) > 0 {
			m.filter = nil
			m.refilter()
		}
	case "down", "ctrl+n":
		m.move(1)
	case "up", "ctrl+p":
		m.move(-1)
	default:
		if k.Text != "" && k.Mod&^tea.ModShift == 0 {
			m.typeText(k.Text)
		}
	}
	return m, nil
}

func (m Model) chooseKey(s string) (tea.Model, tea.Cmd) {
	switch s {
	case "esc":
		m.mode = normal
	case "down", "j", "right", "l", "ctrl+n":
		m.choice = min(m.choice+1, len(m.choices)-1)
	case "up", "k", "left", "h", "ctrl+p":
		m.choice = max(m.choice-1, 0)
	case "enter":
		m.mode = normal
		key, launcher := m.target, m.choices[m.choice]
		return m.run(func(a Actions) string { return a.Launch(key, launcher) })
	}
	return m, nil
}

func (m Model) noteKey(k tea.KeyPressMsg, s string) (tea.Model, tea.Cmd) {
	switch s {
	case "esc":
		m.mode, m.input = normal, nil
	case "enter":
		m.mode = normal
		text := string(m.input)
		m.input = nil
		if strings.TrimSpace(text) == "" {
			return m, nil
		}
		key := m.target
		return m.run(func(a Actions) string { return a.Note(key, text) })
	case "backspace", "ctrl+h":
		if len(m.input) > 0 {
			m.input = m.input[:len(m.input)-1]
		}
	case "ctrl+u":
		m.input = nil
	default:
		if k.Text != "" && k.Mod&^tea.ModShift == 0 {
			m.typeText(k.Text)
		}
	}
	return m, nil
}

// run starts an action in its own goroutine, in the busy mode until it
// ends.
func (m Model) run(action func(Actions) string) (tea.Model, tea.Cmd) {
	m.mode = busy
	a := m.actions
	return m, func() tea.Msg { return doneMsg{action(a)} }
}

// typeText adds printable text to the filter or the note, as the mode
// takes it: control characters are left out.
func (m *Model) typeText(s string) {
	var added []rune
	for _, r := range s {
		if r >= ' ' && r != 0x7f && !(r >= 0x80 && r < 0xa0) {
			added = append(added, r)
		}
	}
	if len(added) == 0 {
		return
	}
	switch m.mode {
	case note:
		m.input = append(m.input, added...)
	case filter:
		m.filter = append(m.filter, added...)
		m.refilter()
	}
}

// setRows replaces the rows, keeping the cursor on the row with key while
// it is shown, and otherwise at its position, or on the last row.
func (m *Model) setRows(rows []Row, key string) {
	pos, offset := m.cursor, m.offset
	m.rows = append([]Row(nil), rows...)
	m.measure()
	m.visible = m.matching()
	m.offset = offset
	m.cursor = min(pos, max(len(m.visible)-1, 0))
	for i, v := range m.visible {
		if m.rows[v].Key == key {
			m.cursor = i
			break
		}
	}
	m.scroll()
}

// updateRow replaces the row with the key of r.
func (m *Model) updateRow(r Row) {
	for i := range m.rows {
		if m.rows[i].Key == r.Key {
			rows := append([]Row(nil), m.rows...)
			rows[i] = r
			m.setRows(rows, m.Current())
			return
		}
	}
}

// matching is the indexes of the rows that match the filter.
func (m Model) matching() []int {
	var visible []int
	for i, r := range m.rows {
		if picker.Matches(r.Search, string(m.filter)) {
			visible = append(visible, i)
		}
	}
	return visible
}

// refilter recomputes the visible rows and puts the cursor on the first.
func (m *Model) refilter() {
	m.visible = m.matching()
	m.cursor, m.offset = 0, 0
}

// page is the number of rows that fit on the screen.
func (m Model) page() int {
	if m.height < minHeight {
		return 1
	}
	return m.height - chrome
}

// move moves the cursor by n rows, stopping at the first and the last.
func (m *Model) move(n int) {
	if len(m.visible) == 0 {
		return
	}
	m.cursor = min(max(m.cursor+n, 0), len(m.visible)-1)
	m.scroll()
}

// scroll keeps the cursor on the screen.
func (m *Model) scroll() {
	p := m.page()
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+p {
		m.offset = m.cursor - p + 1
	}
	m.offset = max(0, min(m.offset, len(m.visible)-p))
}

// resize sets the terminal's size; a size of zero keeps the current one.
func (m *Model) resize(w, h int) {
	if w > 0 {
		m.width = w
	}
	if h > 0 {
		m.height = h
	}
	m.scroll()
}

// measure computes the width of each column over the header and every
// row, shown or not, so that filtering does not move the columns.
func (m *Model) measure() {
	rows := make([][]picker.Cell, 0, len(m.rows)+1)
	rows = append(rows, m.header)
	for _, r := range m.rows {
		rows = append(rows, r.Cells)
	}
	m.widths = picker.Widths(rows)
}

// View implements tea.Model: the dashboard on the alternate screen.
func (m Model) View() tea.View {
	r := m.Render()
	if m.frame != nil {
		m.frame(r)
	}
	v := tea.NewView(r)
	v.AltScreen = true
	return v
}

// Render draws the dashboard as lines separated by "\n": the title, the
// header, the rows that fit, the status line and the line of keys; or,
// under minHeight lines, only the highlighted row and the status line. No
// line is wider than the terminal.
func (m Model) Render() string {
	if m.height < minHeight {
		lines := []string{""}
		if len(m.visible) > 0 {
			lines[0] = m.rowLine(m.cursor)
		}
		return strings.Join(append(lines, m.statusLine()), "\n")
	}
	lines := []string{m.titleLine(), picker.Line("  ", m.header, m.widths, false, m.color, m.width)}
	end := min(m.offset+m.page(), len(m.visible))
	for i := m.offset; i < end; i++ {
		lines = append(lines, m.rowLine(i))
	}
	for len(lines) < m.page()+2 {
		lines = append(lines, "")
	}
	keys := Keys
	if k, ok := modeKeys[m.mode]; ok {
		keys = k
	}
	lines = append(lines, m.statusLine(), picker.Styled(textwidth.Truncate(keys, m.width), styleDim, m.color))
	return strings.Join(lines, "\n")
}

// rowLine draws the visible row i.
func (m Model) rowLine(i int) string {
	mark := "  "
	if i == m.cursor {
		mark = "> "
	}
	return picker.Line(mark, m.rows[m.visible[i]].Cells, m.widths, i == m.cursor, m.color, m.width)
}

// titleLine is the title and the filter, with the count of rows shown
// over the count of rows at the right edge when it fits.
func (m Model) titleLine() string {
	left := Title
	if m.mode == filter || len(m.filter) > 0 {
		left += "  /" + string(m.filter)
	}
	count := strconv.Itoa(len(m.visible)) + "/" + strconv.Itoa(len(m.rows))
	gap := m.width - textwidth.Width(left) - textwidth.Width(count)
	if gap < 1 {
		return textwidth.Truncate(left, m.width)
	}
	return left + strings.Repeat(" ", gap) + picker.Styled(count, styleDim, m.color)
}

// statusLine is what the mode asks, the message of the last action, or
// the highlighted row's status.
func (m Model) statusLine() string {
	switch m.mode {
	case note:
		return textwidth.Truncate("note> "+string(m.input), m.width)
	case confirm:
		return textwidth.Truncate(m.question, m.width)
	case choose:
		return m.chooseLine()
	}
	if m.msg != "" {
		return textwidth.Truncate(m.msg, m.width)
	}
	status := ""
	if len(m.visible) > 0 {
		status = m.rows[m.visible[m.cursor]].Status
	}
	return picker.Styled(textwidth.Truncate(status, m.width), styleDim, m.color)
}

// chooseLine is the terminals of l, the highlighted one between brackets
// and, with color, in reverse video.
func (m Model) chooseLine() string {
	cells := []picker.Cell{{Text: "launch in:"}}
	for i, name := range m.choices {
		c := picker.Cell{Text: " " + name + " "}
		if i == m.choice {
			c = picker.Cell{Text: "[" + name + "]", Style: styleReverse}
		}
		cells = append(cells, c)
	}
	return picker.Line("", cells, nil, false, m.color, m.width)
}
