package textwidth

import "testing"

func TestWidth(t *testing.T) {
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
		{"é", 1},
	} {
		if got := Width(tc.s); got != tc.want {
			t.Errorf("Width(%q) = %d, want %d", tc.s, got, tc.want)
		}
	}
}

// TestWidthIgnoresLocale: in an East Asian locale the arrows of BASE and
// UPSTREAM are still one column, as wt measures them with a fixed
// condition.
func TestWidthIgnoresLocale(t *testing.T) {
	t.Setenv("LANG", "ja_JP.UTF-8")
	t.Setenv("LC_ALL", "ja_JP.UTF-8")
	if got := Width("↑3 ↓1 ⇡1"); got != 8 {
		t.Errorf("width = %d, want 8", got)
	}
	if got := Width("✂️"); got != 2 {
		t.Errorf("width of ✂️ = %d, want 2", got)
	}
}

func TestTruncate(t *testing.T) {
	for _, tc := range []struct {
		s    string
		w    int
		want string
	}{
		{"feature", 10, "feature"},
		{"feature", 7, "feature"},
		{"feature", 6, "featu…"},
		{"feature", 1, "…"},
		{"feature", 0, ""},
		{"feature", -3, ""},
		{"🤖 refactor", 4, "🤖 …"},
		{"🤖 refactor", 2, "…"},   // the emoji does not fit in one column
		{"👩‍💻 pair", 3, "👩‍💻…"},  // the ZWJ sequence is never split
		{"⏸️ pending", 3, "⏸️…"}, // nor the emoji with its selector
		{"⏸️ pending", 2, "…"},
		{"é1234", 3, "é1…"},
		{"", 5, ""},
	} {
		got := Truncate(tc.s, tc.w)
		if got != tc.want {
			t.Errorf("Truncate(%q, %d) = %q, want %q", tc.s, tc.w, got, tc.want)
		}
		if tc.w > 0 && Width(got) > tc.w {
			t.Errorf("Truncate(%q, %d) = %q is %d wide", tc.s, tc.w, got, Width(got))
		}
	}
}
