package cli

import (
	"context"
	"sync"
	"testing"

	"github.com/jMautone/worktree-manager/internal/worktree"
)

// TestReadStatesEach: one call per job, with its index, whatever order
// the reads end in. Bare worktrees need no git.
func TestReadStatesEach(t *testing.T) {
	var jobs []stateJob
	for range 20 {
		jobs = append(jobs, stateJob{w: worktree.Worktree{Bare: true}})
	}
	var mu sync.Mutex
	seen := map[int]int{}
	(&app{}).readStatesEach(context.Background(), jobs, false, false, func(i int, s worktree.State, warning string) {
		mu.Lock()
		defer mu.Unlock()
		seen[i]++
		if warning != "" || s.Session != nil {
			t.Errorf("job %d: warning %q, session %v", i, warning, s.Session)
		}
	})
	if len(seen) != len(jobs) {
		t.Fatalf("%d jobs called back, want %d", len(seen), len(jobs))
	}
	for i, n := range seen {
		if n != 1 {
			t.Errorf("job %d called back %d times", i, n)
		}
	}
}
