package git

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Runner runs git. It is the only edge through which wt touches git, so the
// code that decides can be tested without a repository.
type Runner interface {
	// Run runs git with args in dir and returns its stdout.
	Run(ctx context.Context, dir string, args ...string) ([]byte, error)
}

// ErrNotInstalled means no git executable was found on the PATH.
var ErrNotInstalled = errors.New("git not found")

// NotRepoError means git associates no repository with Dir.
type NotRepoError struct {
	Dir string
}

func (e *NotRepoError) Error() string { return "not a git repository: " + e.Dir }

// CommandError is any other git failure. Stderr is git's own message.
type CommandError struct {
	Args   []string
	Stderr string
	Err    error
}

func (e *CommandError) Error() string {
	msg := e.Stderr
	if msg == "" {
		msg = e.Err.Error()
	}
	return "git " + strings.Join(e.Args, " ") + ": " + msg
}

func (e *CommandError) Unwrap() error { return e.Err }

// waitDelay is how long Run waits, after ctx ends and git is killed, for
// the processes git started to release its output.
const waitDelay = 100 * time.Millisecond

// Exec runs the git executable found on the PATH.
type Exec struct {
	// Env is the environment for git; nil means the current process's.
	Env []string
}

// Run implements Runner. Git runs with LC_ALL=C: wt tells "not a git
// repository" apart from other failures by git's message, which is
// translated in other locales.
func (x Exec) Run(ctx context.Context, dir string, args ...string) ([]byte, error) {
	env := x.Env
	if env == nil {
		env = os.Environ()
	}
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = append(env[:len(env):len(env)], "LC_ALL=C")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	// Once ctx ends and git is killed, a process git started that kept its
	// stdout or stderr (an alias, a helper) must not keep Run waiting:
	// after WaitDelay the pipes are closed and Run returns.
	cmd.WaitDelay = waitDelay
	err := cmd.Run()
	if err == nil {
		return stdout.Bytes(), nil
	}
	if errors.Is(err, exec.ErrNotFound) {
		return nil, ErrNotInstalled
	}
	msg := strings.TrimSpace(stderr.String())
	if strings.Contains(msg, "not a git repository") {
		return nil, &NotRepoError{Dir: dir}
	}
	return nil, &CommandError{Args: args, Stderr: msg, Err: err}
}

// ListWorktrees returns the worktrees of the repository associated with dir.
// Unlike `rev-parse --show-toplevel`, `worktree list` works from anywhere in
// the repository, including inside a bare repository.
func ListWorktrees(ctx context.Context, r Runner, dir string) ([]WorktreeEntry, error) {
	out, err := r.Run(ctx, dir, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	return ParseWorktreeList(out)
}

// CommonDir returns the repository's common git directory, the one all its
// worktrees share, as a clean native absolute path: the .git directory of
// the main worktree, or the bare repository itself. git reports it relative
// to dir in some cases (.git at the main worktree's root, . in a bare
// repository); it is resolved here rather than with --path-format=absolute,
// which needs git 2.31.
func CommonDir(ctx context.Context, r Runner, dir string) (string, error) {
	out, err := r.Run(ctx, dir, "rev-parse", "--git-common-dir")
	if err != nil {
		return "", err
	}
	p := filepath.FromSlash(strings.TrimRight(string(out), "\r\n"))
	if !filepath.IsAbs(p) {
		p = filepath.Join(dir, p)
	}
	return filepath.Clean(p), nil
}
