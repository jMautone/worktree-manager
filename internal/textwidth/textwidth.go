// Package textwidth measures text as a terminal shows it, and cuts it to a
// width. The table of wt list and the picker share it, so a column is as
// wide in one as in the other.
package textwidth

import (
	"strings"

	"github.com/clipperhouse/uax29/v2/graphemes"
	"github.com/mattn/go-runewidth"
)

// cond counts an emoji as two columns, a combining mark or a zero-width
// joiner as none. The condition is fixed, not runewidth's default, which
// reads LANG and in an East Asian locale would count the ambiguous-width
// arrows of BASE and UPSTREAM as two.
var cond = &runewidth.Condition{EastAsianWidth: false}

// Ellipsis marks where Truncate cut a text.
const Ellipsis = "…"

// Width is the width of s. A character of text presentation followed by the
// emoji presentation selector U+FE0F, as in ⏸️ or ✂️, is shown as an emoji,
// two columns, which runewidth counts as one.
func Width(s string) int {
	n := cond.StringWidth(s)
	prev := rune(-1)
	for _, r := range s {
		if r == '️' && prev >= 0 && cond.RuneWidth(prev) == 1 {
			n++
		}
		prev = r
	}
	return n
}

// Truncate returns s when it fits in w columns. Otherwise it returns the
// longest prefix of s that fits in w-1 columns (see Cut), followed by
// Ellipsis. A w of zero or less gives "".
func Truncate(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if Width(s) <= w {
		return s
	}
	return Cut(s, w-1) + Ellipsis
}

// Cut returns the longest prefix of s, in whole characters (grapheme
// clusters, so an emoji with its modifiers is never split), that fits in w
// columns.
func Cut(s string, w int) string {
	var b strings.Builder
	used := 0
	g := graphemes.FromString(s)
	for g.Next() {
		cw := Width(g.Value())
		if used+cw > w {
			break
		}
		b.WriteString(g.Value())
		used += cw
	}
	return b.String()
}
