package cli

import (
	"slices"
	"testing"
	"time"
)

func TestOrderByUse(t *testing.T) {
	at := func(h int) time.Time { return time.Date(2026, 12, 2, h, 0, 0, 0, time.UTC) }
	for _, tc := range []struct {
		name  string
		times []time.Time
		want  []int
	}{
		{"most recent first", []time.Time{at(9), at(11), at(10)}, []int{1, 2, 0}},
		{"zeros last in list order", []time.Time{{}, at(9), {}, at(10)}, []int{3, 1, 0, 2}},
		{"ties keep their order", []time.Time{at(9), at(9), {}}, []int{0, 1, 2}},
		{"none used", []time.Time{{}, {}}, []int{0, 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := orderByUse(len(tc.times), func(i int) time.Time { return tc.times[i] })
			if !slices.Equal(got, tc.want) {
				t.Errorf("order %v, want %v", got, tc.want)
			}
		})
	}
}
