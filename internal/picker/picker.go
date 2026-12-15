// Package picker is the interactive list of wt cd without a target: rows
// that the user narrows by typing and chooses with Enter. It knows nothing
// about git, worktrees or hooks: the caller gives it rows of cells, sends
// new versions of a row as it learns more, and gets back the index of the
// row the user chose.
//
// The model is plain data. Filtering, moving the cursor, scrolling and
// drawing are functions of it, which the tests drive without a terminal;
// Run is the only part that needs one.
package picker

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/jMautone/worktree-manager/internal/textwidth"
)

// Cell is one cell of a row: its text and an optional SGR style, such as
// "1;32", drawn only with color.
type Cell struct {
	Text  string
	Style string
}

// Row is one row of the picker.
type Row struct {
	Cells []Cell
	// Search holds the texts the filter looks in.
	Search []string
	// Status is the status line while the row is highlighted.
	Status string
}

// RowUpdate replaces the row at Index, in the order given to New.
type RowUpdate struct {
	Index int
	Row   Row
}

// Prompt starts the first line, before the filter.
const Prompt = "cd> "

// Default size until the terminal reports its own.
const (
	defaultWidth  = 80
	defaultHeight = 24
)

// chrome is the lines that are not rows: prompt, header and status.
const chrome = 3

const (
	styleReverse = "7"
	styleDim     = "2"
)

// Model is the state of the picker.
type Model struct {
	header []Cell
	rows   []Row
	widths []int // of each column, over the header and every row
	color  bool

	filter  []rune
	visible []int // indexes of the rows that match the filter, in order
	cursor  int   // index into visible
	offset  int   // first index into visible on the screen

	width, height int

	chosen int
	ok     bool
}

// New is a picker over rows, with header as the header line, the cursor on
// the first row, and an empty filter. color draws the cells' styles and
// the highlighted row in reverse video.
func New(header []Cell, rows []Row, color bool) Model {
	m := Model{
		header: header,
		rows:   append([]Row(nil), rows...),
		color:  color,
		width:  defaultWidth,
		height: defaultHeight,
		chosen: -1,
	}
	m.measure()
	m.refilter()
	return m
}

// Chosen is the index, in the order given to New, of the row the user
// chose; ok is false when the user cancelled.
func (m Model) Chosen() (index int, ok bool) { return m.chosen, m.ok }

// Visible is the indexes of the rows that match the filter, in order.
func (m Model) Visible() []int { return append([]int(nil), m.visible...) }

// Current is the index of the highlighted row, or -1 when no row matches.
func (m Model) Current() int {
	if len(m.visible) == 0 {
		return -1
	}
	return m.visible[m.cursor]
}

// Filter is the filter as typed.
func (m Model) Filter() string { return string(m.filter) }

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
	case RowUpdate:
		m.update(msg)
	}
	return m, nil
}

// key applies one key press.
func (m Model) key(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch k.String() {
	case "enter":
		if len(m.visible) == 0 {
			return m, nil
		}
		m.chosen, m.ok = m.Current(), true
		return m, tea.Quit
	case "esc", "ctrl+c":
		m.chosen, m.ok = -1, false
		return m, tea.Quit
	case "down", "ctrl+n":
		m.move(1)
	case "up", "ctrl+p":
		m.move(-1)
	case "pgdown":
		m.move(m.page())
	case "pgup":
		m.move(-m.page())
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
	default:
		if k.Text != "" && k.Mod&^tea.ModShift == 0 {
			m.typeText(k.Text)
		}
	}
	return m, nil
}

// typeText adds printable text to the filter.
func (m *Model) typeText(s string) {
	added := false
	for _, r := range s {
		if r >= ' ' && r != 0x7f && !(r >= 0x80 && r < 0xa0) {
			m.filter = append(m.filter, r)
			added = true
		}
	}
	if added {
		m.refilter()
	}
}

// Matches reports whether a row with the texts search matches filter:
// every word of filter, split at spaces, appears, ignoring letter case, in
// at least one of them. An empty filter matches every row.
func Matches(search []string, filter string) bool {
	return match(Row{Search: search}, strings.Fields(strings.ToLower(filter)))
}

// match reports whether every word of the filter appears, ignoring letter
// case, in at least one of the row's search texts.
func match(r Row, words []string) bool {
	for _, w := range words {
		found := false
		for _, s := range r.Search {
			if strings.Contains(strings.ToLower(s), w) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// refilter recomputes the visible rows and puts the cursor on the first.
func (m *Model) refilter() {
	words := strings.Fields(strings.ToLower(string(m.filter)))
	m.visible = m.visible[:0]
	for i, r := range m.rows {
		if match(r, words) {
			m.visible = append(m.visible, i)
		}
	}
	m.cursor, m.offset = 0, 0
}

// update replaces a row and keeps the cursor on the row it was on when
// that row still matches.
func (m *Model) update(u RowUpdate) {
	if u.Index < 0 || u.Index >= len(m.rows) {
		return
	}
	cur, offset := m.Current(), m.offset
	m.rows[u.Index] = u.Row
	m.measure()
	m.refilter()
	for i, v := range m.visible {
		if v == cur {
			m.cursor, m.offset = i, offset
			m.scroll()
			return
		}
	}
}

// page is the number of rows that fit on the screen.
func (m Model) page() int { return max(1, m.height-chrome) }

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

// measure computes the width of each column over the header and every row,
// shown or not, so that filtering does not move the columns.
func (m *Model) measure() {
	rows := make([][]Cell, 0, len(m.rows)+1)
	rows = append(rows, m.header)
	for _, r := range m.rows {
		rows = append(rows, r.Cells)
	}
	m.widths = Widths(rows)
}

// Widths is the width of each column over rows, as a terminal shows it.
func Widths(rows [][]Cell) []int {
	var widths []int
	for _, cells := range rows {
		for i, c := range cells {
			if i >= len(widths) {
				widths = append(widths, 0)
			}
			widths[i] = max(widths[i], textwidth.Width(c.Text))
		}
	}
	return widths
}

// View implements tea.Model: the picker on the alternate screen.
func (m Model) View() tea.View {
	v := tea.NewView(m.Render())
	v.AltScreen = true
	return v
}

// Render draws the picker as lines separated by "\n": the prompt, the
// header, the rows that fit, and the status line. No line is wider than
// the terminal.
func (m Model) Render() string {
	lines := []string{m.promptLine(), m.line("  ", m.header, false)}
	end := min(m.offset+m.page(), len(m.visible))
	for i := m.offset; i < end; i++ {
		mark := "  "
		if i == m.cursor {
			mark = "> "
		}
		lines = append(lines, m.line(mark, m.rows[m.visible[i]].Cells, i == m.cursor))
	}
	for len(lines) < m.page()+2 {
		lines = append(lines, "")
	}
	status := ""
	if cur := m.Current(); cur >= 0 {
		status = textwidth.Truncate(m.rows[cur].Status, m.width)
	}
	lines = append(lines, m.styled(status, styleDim))
	return strings.Join(lines, "\n")
}

// promptLine is the prompt and the filter, with the count of rows shown
// over the count of rows at the right edge when it fits.
func (m Model) promptLine() string {
	left := Prompt + string(m.filter)
	count := strconv.Itoa(len(m.visible)) + "/" + strconv.Itoa(len(m.rows))
	gap := m.width - textwidth.Width(left) - textwidth.Width(count)
	if gap < 1 {
		return textwidth.Truncate(left, m.width)
	}
	return left + strings.Repeat(" ", gap) + m.styled(count, styleDim)
}

// part is a piece of a line: text and its style.
type part struct{ text, style string }

// line draws cells as aligned columns separated by two spaces, after mark,
// cut at the terminal's width. Trailing empty cells are not padded, so no
// line ends in spaces. A highlighted line is drawn in reverse video, with
// color.
func (m Model) line(mark string, cells []Cell, highlighted bool) string {
	return Line(mark, cells, m.widths, highlighted, m.color, m.width)
}

// Line draws cells as aligned columns of widths, separated by two spaces,
// after mark, cut at width with an ellipsis. Trailing empty cells are not
// padded, so no line ends in spaces. With color, cells have their style
// and a highlighted line is in reverse video.
func Line(mark string, cells []Cell, widths []int, highlighted, color bool, width int) string {
	last := len(cells) - 1
	for last >= 0 && cells[last].Text == "" {
		last--
	}
	parts := []part{{text: mark}}
	for i, c := range cells[:last+1] {
		if i > 0 {
			parts = append(parts, part{text: "  "})
		}
		parts = append(parts, part{c.Text, c.Style})
		if i < last && i < len(widths) {
			if pad := widths[i] - textwidth.Width(c.Text); pad > 0 {
				parts = append(parts, part{text: strings.Repeat(" ", pad)})
			}
		}
	}
	if highlighted {
		for i := range parts {
			parts[i].style = joinStyle(styleReverse, parts[i].style)
		}
	}
	return draw(parts, color, width)
}

// draw writes parts, cutting them at the terminal's width with an
// ellipsis at the end.
func draw(parts []part, color bool, width int) string {
	styled := func(s, style string) string { return Styled(s, style, color) }
	total := 0
	for _, p := range parts {
		total += textwidth.Width(p.text)
	}
	var b strings.Builder
	if total <= width {
		for _, p := range parts {
			b.WriteString(styled(p.text, p.style))
		}
		return b.String()
	}
	budget := width - 1
	for _, p := range parts {
		w := textwidth.Width(p.text)
		if w > budget {
			b.WriteString(styled(textwidth.Cut(p.text, budget), p.style))
			b.WriteString(styled(textwidth.Ellipsis, p.style))
			return b.String()
		}
		b.WriteString(styled(p.text, p.style))
		budget -= w
	}
	return b.String()
}

// styled wraps s in style, only with color.
func (m Model) styled(s, style string) string { return Styled(s, style, m.color) }

// Styled wraps s in the SGR style, only with color.
func Styled(s, style string, color bool) string {
	if !color || style == "" || s == "" {
		return s
	}
	return "\x1b[" + style + "m" + s + "\x1b[0m"
}

func joinStyle(a, b string) string {
	if b == "" {
		return a
	}
	return a + ";" + b
}
