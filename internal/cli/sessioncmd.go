package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

const sessionLong = `Show the sessions of wt.

A session is a worktree together with its record, under the repository's
.git/wt/sessions: its marker and variables ("wt mark", "wt var"), the
agent that resumes it, when "wt create" created it, and its last use, the
last time "wt create", "wt cd" or "wt resume" left the shell in it. Every
worktree is a session, also one without a record: it has no agent yet.

"wt resume" moves the shell to a session and resumes its agent; "wt
session show" prints it.`

const sessionShowLong = `Print a session: its brief, as "wt resume" prints it, and its variables,
when it was created and last used, and the path of its record.

<target> is resolved as in "wt mark": a worktree of the current repository
or, if none matches, of another repository under the roots in repos_root;
<repo>:<name> names one of a given repository, @ the current worktree and ^
the main one.

The brief has a line per field, each with the notation of "wt list":

  path       the worktree's path
  branch     its branch, or (detached)
  changes    the CHANGES column, or clean
  base       the base and the BASE column
  upstream   the upstream and the UPSTREAM column
  commit     the AGE of the last commit and its subject
  state      the STATE column
  marker     the marker of "wt mark"
  agent      the session's agent, or none

A field without a value is left out, except agent. With --json, print the
wt.session.v1 document instead: repo, repo_path, name, path, branch, main,
record, agent, created, last_used, marker, vars, and the state fields of
"wt list --json".`

func (a *app) sessionCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "session",
		Short: "Show the sessions of wt",
		Long:  sessionLong,
		Args:  unknownSubcommand,
		RunE: action(func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		}),
	}
	cmd.SuggestionsMinimumDistance = 2
	cmd.AddCommand(a.sessionShowCommand())
	return cmd
}

func (a *app) sessionShowCommand() *cobra.Command {
	return &cobra.Command{
		Use:               "show <target>",
		Short:             "Print a session",
		Long:              sessionShowLong,
		Args:              exactArgs("target"),
		ValidArgsFunction: a.completeTargets(modeWorktree, anyWorktree),
		RunE: action(func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			dir, err := a.workdir()
			if err != nil {
				return err
			}
			res, cfg, err := a.resolve(ctx, dir, args[0], modeWorktree)
			if err != nil {
				return err
			}
			v, err := a.readSession(ctx, cfg, res.Repo, res.GitDir, *res.Worktree, res.Other)
			if err != nil {
				return err
			}
			if a.json {
				return a.writeJSON(sessionDocument(v))
			}
			_, err = fmt.Fprint(a.env.Stdout, briefOf(v, a.now(), true).render())
			return err
		}),
	}
}
