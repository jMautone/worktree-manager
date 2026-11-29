package cli

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
	"testing"
)

func TestTextWidth(t *testing.T) {
	for _, tc := range []struct {
		s    string
		want int
	}{
		{"review", 6},
		{"🤖 refactor", 11},
		{"👩‍💻", 2},
		{"⏸️", 2},
		{"💬", 2},
		{"↑3 ↓1", 5},
		{"⇡1 ⇣2", 5},
		{"é", 1},
		{"é", 1},
	} {
		if got := textWidth(tc.s); got != tc.want {
			t.Errorf("textWidth(%q) = %d, want %d", tc.s, got, tc.want)
		}
	}
}

// TestTextWidthIgnoresLocale: in an East Asian locale the arrows of BASE
// and UPSTREAM are still one column, as wt measures them with a fixed
// condition.
func TestTextWidthIgnoresLocale(t *testing.T) {
	t.Setenv("LANG", "ja_JP.UTF-8")
	t.Setenv("LC_ALL", "ja_JP.UTF-8")
	if got := textWidth("↑3 ↓1 ⇡1"); got != 8 {
		t.Errorf("width = %d, want 8", got)
	}
	if got := textWidth("✂️"); got != 2 {
		t.Errorf("width of ✂️ = %d, want 2", got)
	}
}

// TestRenderTableEmoji: "Alignment with an emoji". Every column starts at
// the same display offset, counting an emoji as two columns.
func TestRenderTableEmoji(t *testing.T) {
	marks := []string{"MARK", "🤖 refactor", "review", "👩‍💻 pair", "⏸️ pending", ""}
	var rows [][]cell
	for i, m := range marks {
		rows = append(rows, []cell{{text: m, style: styleWarn}, {text: fmt.Sprintf("C%d", i), style: styleDim}, {text: "end"}})
	}
	for _, color := range []bool{false, true} {
		var buf bytes.Buffer
		if err := renderTable(&buf, rows, color); err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(strings.TrimSuffix(ansi.ReplaceAllString(buf.String(), ""), "\n"), "\n")
		want := -1
		for i, l := range lines {
			idx := strings.Index(l, fmt.Sprintf("C%d", i))
			if i == 0 {
				idx = strings.Index(l, "C0")
			}
			off := textWidth(l[:idx])
			if want < 0 {
				want = off
			}
			if off != want {
				t.Errorf("color %v: line %q: second column at %d, want %d", color, l, off, want)
			}
		}
	}
}

var ansi = regexp.MustCompile("\x1b\\[[0-9;]*m")
