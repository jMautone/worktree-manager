package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/jMautone/worktree-manager/internal/config"
	"github.com/jMautone/worktree-manager/internal/git"
	"github.com/jMautone/worktree-manager/internal/hook"
	"github.com/jMautone/worktree-manager/internal/shell"
	"github.com/jMautone/worktree-manager/internal/worktree"
)

const cdLong = `Move the shell to a worktree or a repository, from anywhere.

<target> is one of:

  <name>          the worktree of the current repository with that NAME
                  (as in "wt list") or, if none has it, with that branch
                  checked out; if neither exists, or outside a repository,
                  the repository with that name under the roots in
                  repos_root (as in "wt repos"); if none, the linked
                  worktree of another repository with that NAME or branch
                  (as in "wt list --all-repos")
  <repo>:<name>   the worktree <name> of the repository <repo>, searched
                  nowhere else: api:feat, api:^ for its main worktree, and
                  api: for the repository itself
  ^               the main worktree
  @               the root of the current worktree
  -               the directory the shell was in before the last jump of wt

Worktree names and branches match exactly. A repository name is matched
in three steps, each only if the previous one found nothing: the exact
name; the name ignoring letter case; the names that start with <name>,
ignoring letter case. A step that finds more than one is an error that
lists them (exit 4), each in the qualified form that names it. Scripts
should use full names: a prefix that is unique today may not be after the
next clone.

When two repositories have the same name, write <repo> as the end of its
path, as in GIT/api:feat; the hints of the error name each one this way.

Without <target>, in a terminal, wt cd opens a picker with the rows of
"wt list": those of the current repository, or with --all-repos (and
outside any repository when repos_root is set) those of every repository
under the roots. Type to filter: each word must appear, ignoring case, in
the REPO, NAME, BRANCH or MARK of a row. Up and Down (or Ctrl-P and
Ctrl-N), PgUp and PgDn move; Backspace and Ctrl-U edit the filter; Enter
goes to the highlighted worktree as "wt cd <target>" would, hooks
included; Esc or Ctrl-C closes the picker without moving, with exit code
130. The state columns fill in as they are read, and need not be waited
for. Without a terminal, or with --json, <target> is required.

wt cd records the jump as the last use of the destination's worktree, which
orders the picker of "wt resume"; a record it cannot write is a warning.

A binary cannot change the working directory of its shell, so wt cd only
works through the wt shell function; see "wt shell init --help". "wt path"
prints the destination instead.

In zsh with the EXTENDED_GLOB option set, ^ is a glob operator: quote it,
as in wt cd '^' and wt cd 'api:^'. In PowerShell, @ is an operator: quote
it, as in wt cd '@'.

Hooks: wt cd runs the commands of pre-cd at the root of the destination's
worktree, and waits for them, before the shell moves; when one fails, the
shell stays and wt exits with 7. Once the shell moves, it starts those of
post-cd in the background and does not wait for them: their output goes to
a log under the repository's .git/wt/logs, whose path wt prints. A
destination inside no worktree runs neither, and --no-hooks runs neither;
see "wt config --help" for how to set them.`

func (a *app) cdCommand() *cobra.Command {
	var noHooks, allRepos bool
	cmd := &cobra.Command{
		Use:               "cd [<target>]",
		Short:             "Move the shell to a worktree or a repository",
		Long:              cdLong,
		Args:              optionalArg("target"),
		ValidArgsFunction: a.completeTargets(modeNavigate, canEnter),
		RunE: action(func(cmd *cobra.Command, args []string) error {
			if allRepos && len(args) > 0 {
				return usageError(cmd, "--all-repos cannot be used with a <target>")
			}
			if len(args) == 0 && (!a.env.StdinTTY || !a.env.IsTTY || a.json) {
				// The picker needs a terminal to draw on and read keys
				// from, and --json is for scripts, which name the target.
				return missingArg(cmd, "target")
			}
			dir, err := a.workdir()
			if err != nil {
				return err
			}
			if !shell.Active(a.env.Getenv) {
				return &Error{
					Code:  ExitError,
					Msg:   "shell integration is not active",
					Hints: []string{"load it with the line for your shell from 'wt shell init --help'"},
				}
			}
			var t cdTarget
			if len(args) == 0 {
				set, err := a.pickSet(cmd.Context(), dir, allRepos)
				if err != nil {
					return err
				}
				e, ok, err := a.pick(cmd.Context(), set)
				if err != nil {
					return err
				}
				if !ok {
					return &exitStatus{code: ExitInterrupted}
				}
				for _, w := range e.cfg.Warnings {
					a.warn(w)
				}
				t = cdTarget{dest: e.w.Path, cfg: e.cfg, w: &e.w, repo: e.repo}
			} else if t, err = a.cdDestination(cmd.Context(), dir, args[0]); err != nil {
				return err
			}
			return a.cdTo(cmd.Context(), t, noHooks)
		}),
	}
	cmd.Flags().BoolVar(&noHooks, "no-hooks", false, "run no hook")
	cmd.Flags().BoolVar(&allRepos, "all-repos", false, "without <target>, pick among the worktrees of every repository under the roots")
	return cmd
}

// cdTo moves the shell to t, as wt cd does once it knows where to go: it
// checks that the directory exists, runs pre-cd, writes the directive,
// records the worktree's use and starts post-cd, or with --dry-run prints
// what it would do.
func (a *app) cdTo(ctx context.Context, t cdTarget, noHooks bool) error {
	t, pre, post, err := a.prepareCD(ctx, t, noHooks)
	if err != nil {
		return err
	}
	switch {
	case a.dryRun && !a.json:
		var b strings.Builder
		previewHook(&b, pre)
		fmt.Fprintf(&b, "would change directory to %s\n", t.dest)
		previewHook(&b, post)
		_, err := a.env.Stdout.Write([]byte(b.String()))
		return err
	case !a.dryRun:
		if err := a.enterCD(pre, t.dest); err != nil {
			return err
		}
		a.touchCD(ctx, t, recordChange{})
	}
	if a.json {
		if err := a.writeJSON(struct {
			Schema string `json:"schema"`
			Path   string `json:"path"`
		}{"wt.cd.v1", t.dest}); err != nil {
			return err
		}
	}
	if !a.dryRun {
		a.finishCD(post)
	}
	return nil
}

// prepareCD is what wt cd and wt resume decide before any effect: that the
// destination exists, the worktree it is in (filled into t when resolving
// did not find it), and the cd hooks.
func (a *app) prepareCD(ctx context.Context, t cdTarget, noHooks bool) (cdTarget, hook.Run, hook.Run, error) {
	if err := mustExist(t.dest); err != nil {
		return t, hook.Run{}, hook.Run{}, err
	}
	if t.w == nil {
		// A failure to read it is planCD's to report, when a hook would
		// run; recording the use is best effort.
		if w, repo, err := a.containingWorktree(ctx, t.dest); err == nil && w != nil {
			t.w, t.repo = w, repo
		}
	}
	// The profile of the session moved to: its hooks run with the jump's.
	if t.w != nil && t.cfg != nil && !t.profiled {
		cfg, _, err := a.sessionProfile(ctx, t.cfg, *t.w, t.w.Path)
		if err != nil {
			return t, hook.Run{}, hook.Run{}, err
		}
		t.cfg = cfg
	}
	pre, post, err := a.planCD(&hookPlanner{a: a, ctx: ctx, cfg: t.cfg, noHooks: noHooks}, t)
	return t, pre, post, err
}

// enterCD runs pre-cd and writes dest as the directive.
func (a *app) enterCD(pre hook.Run, dest string) error {
	if err := a.runBlocking(pre); err != nil {
		return err
	}
	if err := shell.WriteDirective(a.env.Getenv(shell.DirectiveVar), dest); err != nil {
		return &Error{Code: ExitError, Msg: fmt.Sprintf("cannot write the directive file: %v", err)}
	}
	return nil
}

// finishCD starts post-cd, once the shell is about to move.
func (a *app) finishCD(post hook.Run) {
	a.background(post)
}

// cdLockWait is how long wt cd waits for another wt to finish writing the
// record whose use it records: a jump must not stall, and a lost use is
// harmless.
const cdLockWait = 250 * time.Millisecond

// touchCD records the use of the worktree t is in, and what change names:
// none when t is inside no worktree. A failure warns.
func (a *app) touchCD(ctx context.Context, t cdTarget, change recordChange) {
	if t.w == nil || t.w.Bare {
		return
	}
	st, err := a.stateStore(ctx, t.w.Path)
	if err != nil {
		a.warn(fmt.Sprintf("cannot record the use of worktree %s: %s", t.w.Name, err))
		return
	}
	if change == (recordChange{}) {
		st.LockWait = cdLockWait
	}
	ws := []worktree.Worktree{*t.w}
	if err := a.assignIDs(st, ws); err != nil {
		a.warn(fmt.Sprintf("cannot record the use of worktree %s: %s", t.w.Name, err))
		return
	}
	a.touch(st, ws[0], change)
}

// containingWorktree is the worktree whose root is dir or that contains
// it, and its repository; nil when dir is inside no worktree.
func (a *app) containingWorktree(ctx context.Context, dir string) (*worktree.Worktree, *repository, error) {
	r, err := a.loadRepository(ctx, dir)
	var notRepo *git.NotRepoError
	switch {
	case errors.As(err, &notRepo):
		return nil, nil, nil
	case err != nil:
		return nil, nil, err
	}
	return r.current, r, nil
}

// cdTarget is where wt cd goes: the directory, the configuration, and,
// when resolving the target already read them, the worktree it is and its
// repository.
type cdTarget struct {
	dest string
	cfg  *config.Config
	w    *worktree.Worktree // nil when the target is a repository or -
	repo *repository        // w's repository
	// other says that repo is not the working directory's: a session of
	// another repository is named repo:NAME.
	other bool
	// profiled says that cfg already has the layer of the session's
	// profile, or that it has none.
	profiled bool
}

// cdDestination resolves target to a directory. `-` is the shell session's
// previous directory and needs no repository, so -C does not change it.
// Anything else is resolved as resolve does in modeNavigate.
func (a *app) cdDestination(ctx context.Context, dir, target string) (cdTarget, error) {
	if target == "-" {
		cfg, err := a.loadConfig("")
		if err != nil {
			return cdTarget{}, err
		}
		prev := a.env.Getenv(shell.PreviousVar)
		if prev == "" {
			return cdTarget{}, &Error{Code: ExitNotFound, Msg: "no previous directory"}
		}
		return cdTarget{dest: prev, cfg: cfg}, nil
	}
	res, cfg, err := a.resolve(ctx, dir, target, modeNavigate)
	return cdTarget{dest: res.Path, cfg: cfg, w: res.Worktree, repo: res.Repo, other: res.Other}, err
}

// planCD decides the events of wt cd, which run at the root of the
// worktree that contains the destination: none when no cd hook would run,
// or when the destination is inside no worktree, as the previous directory
// of wt cd - can be. Only when a cd hook would run does it read the
// repository of a destination that resolving did not read.
func (a *app) planCD(hooks *hookPlanner, t cdTarget) (pre, post hook.Run, err error) {
	pre, post = hook.Run{Event: hook.PreCD}, hook.Run{Event: hook.PostCD}
	if !hooks.configured(hook.PreCD, hook.PostCD) {
		return pre, post, nil
	}
	w, repo := t.w, t.repo
	if w == nil {
		r, err := a.loadRepository(hooks.ctx, t.dest)
		var notRepo *git.NotRepoError
		switch {
		case errors.As(err, &notRepo):
			return pre, post, nil
		case err != nil:
			return pre, post, gitError(err)
		case r.current == nil:
			return pre, post, nil
		}
		w, repo = r.current, r
	}
	main := repo.main()
	hooks.gitDir = main.Path
	values := hooks.withState(*w, worktree.HookVars(*main, *w, "", a.env.GOOS), hook.PreCD, hook.PostCD)
	if pre, err = hooks.plan(hook.PreCD, values, w.Path); err != nil {
		return pre, post, err
	}
	if post, err = hooks.plan(hook.PostCD, values, w.Path); err != nil {
		return pre, post, err
	}
	return pre, post, nil
}

// mustExist fails with exit 3 when dest is not a directory: a worktree
// whose directory was deleted is still listed by git.
func mustExist(dest string) error {
	if info, err := os.Stat(dest); err != nil || !info.IsDir() {
		return &Error{Code: ExitNotFound, Msg: "directory does not exist: " + dest}
	}
	return nil
}
