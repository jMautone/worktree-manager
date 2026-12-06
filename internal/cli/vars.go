package cli

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/jMautone/worktree-manager/internal/session"
)

const varLong = `List, print, set or unset the variables of a worktree: key=value pairs
for scripts and hooks, such as ticket=ABC-123.

Without arguments, list them, one key=value per line, ordered by key. With
a single <key>, print its value; it is an error (exit 3) when it is not
set. With <key>=<value>, set it, splitting at the first =; --unset <key>
removes it. Several of each may be given, and are applied together.

A key starts with a lowercase letter and holds lowercase letters, digits,
_ and -, at most 64. A value is any text on one line, the empty text
included.

<target> is resolved as in "wt mark". The variables are kept in the
worktree's record, under the repository's .git/wt/sessions, and hooks can
use them as {var.<key>}. "wt list --json" shows them.`

func (a *app) varCommand() *cobra.Command {
	var unset []string
	cmd := &cobra.Command{
		Use:   "var <target> [<key>[=<value>]...]",
		Short: "List, print, set or unset the variables of a worktree",
		Long:  varLong,
		Args: func(cmd *cobra.Command, args []string) error {
			return exactArgs("target")(cmd, args[:min(len(args), 1)])
		},
		ValidArgsFunction: a.completeVar(),
		RunE: action(func(cmd *cobra.Command, args []string) error {
			op, err := session.ParseVar(args[1:], unset)
			if err != nil {
				return stateError(err)
			}
			return a.vars(cmd.Context(), args[0], op)
		}),
	}
	cmd.Flags().StringArrayVar(&unset, "unset", nil, "remove the variable `key` (repeatable)")
	cmd.RegisterFlagCompletionFunc("unset", a.completeVarKeys)
	return cmd
}

func (a *app) vars(ctx context.Context, target string, op session.VarOp) error {
	dir, err := a.workdir()
	if err != nil {
		return err
	}
	t, err := a.resolveState(ctx, dir, target)
	if err != nil {
		return err
	}
	var s session.State
	if op.Changes() {
		s, err = t.change(a.dryRun, op.Apply)
	} else {
		s, err = loadState(t.store, t.w)
	}
	if err != nil {
		return stateError(err)
	}
	value, isSet := s.Vars[op.Get]
	if op.Get != "" && !isSet {
		return &Error{Code: ExitNotFound, Msg: fmt.Sprintf("variable %s is not set on worktree %s", op.Get, t.w.Name)}
	}

	if a.json {
		return a.writeJSON(struct {
			Schema string            `json:"schema"`
			Name   string            `json:"name"`
			Path   string            `json:"path"`
			Vars   map[string]string `json:"vars"`
		}{"wt.var.v1", t.w.Name, t.w.Path, s.Vars})
	}
	var lines []string
	switch {
	case op.Get != "":
		lines = []string{value}
	case op.List():
		for _, k := range slices.Sorted(maps.Keys(s.Vars)) {
			lines = append(lines, k+"="+s.Vars[k])
		}
	default:
		lines = op.Lines(t.w.Path, a.dryRun)
	}
	for _, l := range lines {
		if _, err := fmt.Fprintln(a.env.Stdout, l); err != nil {
			return err
		}
	}
	return nil
}

// completeVar offers the targets for the first argument, and the keys of
// the target's variables after it.
func (a *app) completeVar() cobra.CompletionFunc {
	targets := a.completeTargets(modeWorktree, anyWorktree)
	return func(cmd *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
		if len(args) == 0 {
			return targets(cmd, args, toComplete)
		}
		keys, _ := a.completeVarKeys(cmd, args, toComplete)
		return keys, cobra.ShellCompDirectiveNoFileComp | cobra.ShellCompDirectiveNoSpace
	}
}

// completeVarKeys offers the keys of the variables of the target, the
// first argument. Any failure offers nothing, and writes nothing.
func (a *app) completeVarKeys(cmd *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
	if len(args) == 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var keys []cobra.Completion
	dir, err := a.workdir()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	if t, err := a.resolveState(cmd.Context(), dir, args[0]); err == nil {
		if s, err := loadState(t.store, t.w); err == nil {
			for _, k := range slices.Sorted(maps.Keys(s.Vars)) {
				if strings.HasPrefix(k, toComplete) {
					keys = append(keys, k)
				}
			}
		}
	}
	return keys, cobra.ShellCompDirectiveNoFileComp
}
