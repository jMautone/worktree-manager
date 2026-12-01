//go:build !windows

package git_test

import (
	"context"
	"testing"
	"time"

	"github.com/jMautone/worktree-manager/internal/git"
	"github.com/jMautone/worktree-manager/internal/testutil"
)

// A process that git started and that keeps git's stdout open does not keep
// Run waiting once its context ends: the alias runs sleep through sh, which
// outlives the git that is killed.
func TestRunReturnsWhenContextEndsWithAChildHoldingStdout(t *testing.T) {
	sb := testutil.New(t)
	repo := sb.Path("repo")
	sb.InitRepo(repo)

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := git.Exec{Env: sb.Environ()}.Run(ctx, repo, "-c", "alias.slow=!sleep 5", "slow")
	if err == nil {
		t.Fatal("Run succeeded, want an error from the killed git")
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("Run returned after %v, want under 1s", d)
	}
}
