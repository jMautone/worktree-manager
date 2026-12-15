package cli

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/jMautone/worktree-manager/internal/session"
	"github.com/jMautone/worktree-manager/internal/worktree"
)

const markLong = `Set, print or clear the marker of a worktree: a line of free text that
"wt list" shows in its MARK column, such as "🤖 refactor" or "review".

With <text>, set the marker. Without it, print the marker, or nothing when
the worktree has none. With --clear, remove it.

<target> is resolved as in "wt lock": a worktree of the current repository
or, if none matches, of another repository under the roots in repos_root;
<repo>:<name> names one of a given repository, @ the current worktree and ^
the main one. The marker is kept in the worktree's record, under the
repository's .git/wt/sessions, never in the worktree itself, and hooks
can use it as {marker}. "wt remove" archives it with the worktree.`

func (a *app) markCommand() *cobra.Command {
	var clear bool
	cmd := &cobra.Command{
		Use:   "mark <target> [<text>]",
		Short: "Set, print or clear the marker of a worktree",
		Long:  markLong,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 2 {
				return usageError(cmd, fmt.Sprintf("unexpected argument %q for %q", args[2], cmd.CommandPath()))
			}
			return exactArgs("target")(cmd, args[:min(len(args), 1)])
		},
		// The second argument, the text, is free: nothing is offered.
		ValidArgsFunction: a.completeTargets(modeWorktree, anyWorktree),
		RunE: action(func(cmd *cobra.Command, args []string) error {
			var text string
			if len(args) > 1 {
				text = args[1]
			}
			op, err := session.ParseMark(args[0], text, len(args) > 1, clear)
			if err != nil {
				return stateError(err)
			}
			return a.mark(cmd.Context(), args[0], op)
		}),
	}
	cmd.Flags().BoolVar(&clear, "clear", false, "remove the marker")
	return cmd
}

// stateTarget is the worktree a wt mark or wt var acts on, with its id,
// and the store of its repository.
type stateTarget struct {
	w     worktree.Worktree
	store session.Store
}

// resolveState resolves target from dir as wt lock does, without its
// checks: any worktree has state.
func (a *app) resolveState(ctx context.Context, dir, target string) (stateTarget, error) {
	res, _, err := a.resolve(ctx, dir, target, modeWorktree)
	if err != nil {
		return stateTarget{}, err
	}
	st, err := a.stateStore(ctx, res.GitDir)
	if err != nil {
		return stateTarget{}, err
	}
	ws := []worktree.Worktree{*res.Worktree}
	if err := a.assignIDs(st, ws); err != nil {
		return stateTarget{}, err
	}
	return stateTarget{w: ws[0], store: st}, nil
}

// change reads the target's state and, unless dryRun, writes change of it.
// It returns the state after the change (the one it would have, in a dry
// run). A worktree without an id cannot have state.
func (t stateTarget) change(dryRun bool, change func(session.State) session.State) (session.State, error) {
	if t.w.ID == "" {
		return session.State{}, fmt.Errorf("git has no record of the worktree %s in %s", t.w.Path, t.store.Common)
	}
	if dryRun {
		s, err := t.store.Load(t.w.ID)
		if err != nil {
			return session.State{}, err
		}
		return change(s), nil
	}
	return t.store.Update(t.w.ID, func(s session.State) (session.State, error) {
		return change(s), nil
	})
}

func (a *app) mark(ctx context.Context, target string, op session.MarkOp) error {
	dir, err := a.workdir()
	if err != nil {
		return err
	}
	res, err := a.markOp(ctx, dir, target, op, a.dryRun)
	if err != nil {
		return err
	}
	if a.json {
		return a.writeJSON(res.document())
	}
	lines := op.Lines(res.w.Path, a.dryRun)
	if op.Read && res.state.Marker != nil {
		lines = []string{res.state.Marker.Text}
	}
	for _, l := range lines {
		if _, err := fmt.Fprintln(a.env.Stdout, l); err != nil {
			return err
		}
	}
	return nil
}

// markResult is the worktree wt mark acted on and its state after the
// change: the one it would have, in a dry run.
type markResult struct {
	w     worktree.Worktree
	state session.State
}

// markJSON is the wt.mark.v1 document.
type markJSON struct {
	Schema string      `json:"schema"`
	Name   string      `json:"name"`
	Path   string      `json:"path"`
	Marker *markerJSON `json:"marker"`
}

func (r markResult) document() markJSON {
	return markJSON{"wt.mark.v1", r.w.Name, r.w.Path, toMarkerJSON(r.state.Marker)}
}

// markOp applies op to the marker of the worktree target names, resolved
// from dir, or only reads it when op changes nothing. dryRun writes
// nothing.
func (a *app) markOp(ctx context.Context, dir, target string, op session.MarkOp, dryRun bool) (markResult, error) {
	t, err := a.resolveState(ctx, dir, target)
	if err != nil {
		return markResult{}, err
	}
	var s session.State
	if op.Changes() {
		s, err = t.change(dryRun, func(s session.State) session.State { return op.Apply(s, a.now()) })
	} else {
		s, err = loadState(t.store, t.w)
	}
	if err != nil {
		return markResult{}, stateError(err)
	}
	return markResult{w: t.w, state: s}, nil
}
