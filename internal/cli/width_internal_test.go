package cli

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/jMautone/worktree-manager/internal/textwidth"
)

// TestRenderTableEmoji: "Alignment with an emoji". Every column starts at
// the same display offset, counting an emoji as two columns.
func TestRenderTableEmoji(t *testing.T) {
	marks := []string{"MARK", "🤖 refactor", "review", "👩‍💻 pair", "⏸️ pending", "✂️ \"rate limit…\"", ""}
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
			off := textwidth.Width(l[:idx])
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
