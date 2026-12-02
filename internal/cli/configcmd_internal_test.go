package cli

import "testing"

func TestDisplayValue(t *testing.T) {
	for _, tc := range []struct {
		value any
		want  string
	}{
		{"", `""`},
		{"x", "x"},
		{true, "true"},
		{[]string{}, "[]"},
		{[]string{"a", "b c"}, `["a", "b c"]`},
		{map[string]string{}, "{}"},
		{map[string]string{"B": "2", "A": "1"}, `{ A = "1", B = "2" }`},
		{map[string]string{"MY VAR": "x y"}, `{ "MY VAR" = "x y" }`},
	} {
		if got := displayValue(tc.value); got != tc.want {
			t.Errorf("displayValue(%#v) = %s, want %s", tc.value, got, tc.want)
		}
	}
}
