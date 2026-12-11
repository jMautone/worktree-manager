package cli

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/jMautone/worktree-manager/internal/git"
	"github.com/jMautone/worktree-manager/internal/hook"
)

// FailToStart makes the -x command fail to start until restore is called:
// with /bin/sh, a real one cannot be made to.
func FailToStart(err error) (restore func()) {
	saved := runCommand
	runCommand = func(string, string, []string, io.Reader, io.Writer, io.Writer, func(int)) (int, error) {
		return 0, err
	}
	return func() { runCommand = saved }
}

// RecordRuns records the directory of every command -x or wt each runs,
// and still runs it, until restore is called.
func RecordRuns() (dirs *[]string, restore func()) {
	saved := runCommand
	dirs = new([]string)
	runCommand = func(dir, cmdline string, env []string, stdin io.Reader, stdout, stderr io.Writer, started func(int)) (int, error) {
		*dirs = append(*dirs, dir)
		return saved(dir, cmdline, env, stdin, stdout, stderr, started)
	}
	return dirs, func() { runCommand = saved }
}

// recorder is a git.Runner that records the arguments of every command.
type recorder struct {
	git.Runner
	calls *[][]string
}

func (r recorder) Run(ctx context.Context, dir string, args ...string) ([]byte, error) {
	*r.calls = append(*r.calls, args)
	return r.Runner.Run(ctx, dir, args...)
}

// RecordGit records the arguments of every git command wt runs, until
// restore is called.
func RecordGit() (calls *[][]string, restore func()) {
	saved := gitRunner
	calls = new([][]string)
	gitRunner = func(environ []string) git.Runner { return recorder{saved(environ), calls} }
	return calls, func() { gitRunner = saved }
}

// In a test, os.Executable is the test binary: a background hook started
// for real would run the package's tests again, detached. A test that
// starts one without RunBackgroundInProcess gets this warning instead.
func init() {
	startBackground = func(hook.Run, []string) error {
		return errors.New("a background hook in process needs cli.RunBackgroundInProcess")
	}
}

// RunBackgroundInProcess makes the background hooks run in process, with
// the loop of __run-hooks and to the end, before wt goes on, until restore
// is called: the tests of order and log contents do not wait for another
// process. The detached process itself is tested end to end.
func RunBackgroundInProcess() (restore func()) {
	saved := startBackground
	startBackground = func(r hook.Run, env []string) error {
		log, err := openLog(r.Log)
		if err != nil {
			return err
		}
		defer log.Close()
		runLogged(r, env, log)
		return nil
	}
	return func() { startBackground = saved }
}

// oldGit is a git.Runner that answers `git version` with version and runs
// everything else.
type oldGit struct {
	git.Runner
	version string
}

func (r oldGit) Run(ctx context.Context, dir string, args ...string) ([]byte, error) {
	if len(args) == 1 && args[0] == "version" {
		return []byte("git version " + r.version + "\n"), nil
	}
	return r.Runner.Run(ctx, dir, args...)
}

// FakeGitVersion makes `git version` report version until restore is
// called, as an older git would.
func FakeGitVersion(version string) (restore func()) {
	saved := gitRunner
	gitRunner = func(environ []string) git.Runner { return oldGit{saved(environ), version} }
	return func() { gitRunner = saved }
}

// blocker is a git.Runner that holds every command with the argument arg
// until release is closed or the command's context ends.
type blocker struct {
	git.Runner
	arg     string
	release <-chan struct{}
}

func (b blocker) Run(ctx context.Context, dir string, args ...string) ([]byte, error) {
	for _, a := range args {
		if a == b.arg {
			select {
			case <-b.release:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			break
		}
	}
	return b.Runner.Run(ctx, dir, args...)
}

// BlockGit holds every git command with the argument arg, such as
// "status", until release is called, and does so until restore is called.
func BlockGit(arg string) (release, restore func()) {
	saved := gitRunner
	ch := make(chan struct{})
	var once sync.Once
	gitRunner = func(environ []string) git.Runner { return blocker{saved(environ), arg, ch} }
	return func() { once.Do(func() { close(ch) }) }, func() { gitRunner = saved }
}

// SetDetectTimeout changes how long wt doctor lets a detect run, until
// restore is called.
func SetDetectTimeout(d time.Duration) (restore func()) {
	saved := detectTimeout
	detectTimeout = d
	return func() { detectTimeout = saved }
}

// HideApplications makes wt doctor see only the application directories
// under root, until restore is called: /Applications of the machine that
// runs the tests does not count.
func HideApplications(root string) (restore func()) {
	saved := appDirExists
	appDirExists = func(p string) bool {
		return strings.HasPrefix(p, root) && dirExists(p)
	}
	return func() { appDirExists = saved }
}

// SetDashIntervals makes wt dash read again every light and heavy, until
// restore is called.
func SetDashIntervals(light, heavy time.Duration) (restore func()) {
	l, h := dashLight, dashHeavy
	dashLight, dashHeavy = light, heavy
	return func() { dashLight, dashHeavy = l, h }
}

// WatchDash gives every frame wt dash draws to frame, until restore is
// called.
func WatchDash(frame func(string)) (restore func()) {
	saved, w, h := dashFrame, dashWidth, dashHeight
	dashFrame, dashWidth, dashHeight = frame, 200, 30
	return func() { dashFrame, dashWidth, dashHeight = saved, w, h }
}
