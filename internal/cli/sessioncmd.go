package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/jMautone/worktree-manager/internal/agent"
	"github.com/jMautone/worktree-manager/internal/process"
	"github.com/jMautone/worktree-manager/internal/shell"
)

const sessionLong = `Show the sessions of wt.

A session is a worktree together with its record, under the repository's
.git/wt/sessions: its marker and variables ("wt mark", "wt var"), the
agent that resumes it, when "wt create" created it, and its last use, the
last time "wt create", "wt cd" or "wt resume" left the shell in it. Every
worktree is a session, also one without a record: it has no agent yet.

Next to the record, a session may keep two files of its own: context.md,
its goal, decisions and next step, which "wt session edit" writes; and
journal.md, its notes, which "wt session note" adds to. An agent that wt
starts finds them in WT_CONTEXT_FILE and WT_SESSION_DIR, and the claude
preset adds the context to Claude Code's system prompt.

"wt resume" moves the shell to a session and resumes its agent; "wt
session show" prints it; "wt session edit" and "wt session note" keep its
context and journal; "wt session run" is what a terminal that "--in"
opens runs.`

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
  next       the first line under "## Next step" in the session's context
  profile    the session's profile: recorded, else default_profile
  agent      the session's agent: recorded, else its profile's, or none

A field without a value is left out, except agent. "wt session show" adds
the paths of the session's context and journal, when it has them. With
--json, print the wt.session.v1 document instead: repo, repo_path, name,
path, branch, main, record, agent, profile, created, last_used, marker,
vars, context_file, journal_file, next_step, run, and the state fields
of "wt list --json". run is the agent that wt started in the session,
with its pid, when it started and whether that process is still alive;
it is null when wt runs no agent there.`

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
	cmd.AddCommand(a.sessionEditCommand(), a.sessionNoteCommand(), a.sessionShowCommand(), a.sessionRunCommand())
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
			v, err := a.sessionShowOp(ctx, dir, args[0])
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

// sessionShowOp reads the session target names, resolved from dir as wt
// mark resolves it. The adapter shows it as the brief or the wt.session.v1
// document (sessionDocument).
func (a *app) sessionShowOp(ctx context.Context, dir, target string) (sessionView, error) {
	res, cfg, err := a.resolve(ctx, dir, target, modeWorktree)
	if err != nil {
		return sessionView{}, err
	}
	return a.readSession(ctx, cfg, res.Repo, res.GitDir, *res.Worktree, res.Other)
}

const sessionRunLong = `Run a session in this terminal: print its brief, run its agent in the
foreground and then open your shell in the worktree.

This is what a terminal that "wt create --in" or "wt resume --in" opens
runs, as

  <path of git-wt> -C <worktree> session run @ --agent=<name> [--fresh]
      [--prompt-file=<path>]

and you can run it too. <target> is resolved as in "wt mark": @ is the
current worktree.

The agent is chosen as "wt resume" chooses it: none with --no-agent; the
one --agent names, or the default agent with --agent alone; else the
session's agent; else none. It runs its resume command, or its command
with --fresh or when it has no resume. Nothing is recorded, no hook runs
and the shell integration is not needed.

--prompt-file=<path> starts the agent with the task in that file, in a new
conversation, as "wt create --prompt" does; wt reads the file and deletes
it, so that the task runs once. It is how --prompt reaches the terminal of
--in.

When stdin and stdout are a terminal, once the agent exits, or right after
the brief without an agent, wt session run opens your shell in the
worktree, so that the window stays open: $SHELL -l on macOS and Linux
(/bin/sh without SHELL), pwsh -NoLogo on Windows. It does so after an
error too, once the error is written, and exits with the shell's exit
code. Without a terminal it opens no shell, and exits with the agent's
exit code.`

type sessionRunFlags struct {
	agent      string // agentDefault for --agent without a name
	fresh      bool
	noAgent    bool
	promptFile string

	promptFileGiven bool // --prompt-file was given, whatever its value
}

// runShell runs the user's shell; tests replace it.
var runShell = process.RunArgv

func (a *app) sessionRunCommand() *cobra.Command {
	var f sessionRunFlags
	cmd := &cobra.Command{
		Use:   "run <target>",
		Short: "Run a session's agent, then a shell: what a launcher runs",
		Long:  sessionRunLong,
		// The arguments are checked in RunE, so that their error leaves a
		// shell open like any other.
		Args:              cobra.ArbitraryArgs,
		ValidArgsFunction: a.completeTargets(modeWorktree, anyWorktree),
		RunE: action(func(cmd *cobra.Command, args []string) error {
			dir, err := a.sessionRun(cmd, f, args)
			if !a.env.StdinTTY || !a.env.IsTTY {
				return err
			}
			var status *exitStatus
			if err != nil && !errors.As(err, &status) {
				var e *Error
				if !errors.As(err, &e) {
					e = &Error{Code: ExitError, Msg: err.Error()}
				}
				a.printError(e, false)
			}
			return a.openShell(dir)
		}),
	}
	fs := cmd.Flags()
	fs.StringVarP(&f.agent, "agent", "a", "", "run `agent`, or the default agent without a name; write --agent=<name>")
	fs.Lookup("agent").NoOptDefVal = agentDefault
	fs.BoolVar(&f.fresh, "fresh", false, "start the agent's command instead of its resume")
	fs.BoolVar(&f.noAgent, "no-agent", false, "run no agent")
	fs.StringVar(&f.promptFile, "prompt-file", "", "start the agent with the task in `path`, in a new conversation, and delete the file; write --prompt-file=<path>")
	_ = cmd.RegisterFlagCompletionFunc("agent", a.completeAgents)
	return cmd
}

// sessionRun prints the brief of the session and runs its agent. dir is
// where the shell opens: the worktree's root, or wt's working directory
// when the session is not resolved.
func (a *app) sessionRun(cmd *cobra.Command, f sessionRunFlags, args []string) (dir string, err error) {
	ctx := cmd.Context()
	dir, err = a.workdir()
	if err != nil {
		return "", err
	}
	if err := exactArgs("target")(cmd, args); err != nil {
		return dir, err
	}
	f.promptFileGiven = cmd.Flags().Changed("prompt-file")
	switch {
	case f.noAgent && f.promptFileGiven:
		return dir, usageError(cmd, "--no-agent cannot be used with --prompt-file: a task is for an agent")
	case f.promptFileGiven && f.promptFile == "":
		return dir, usageError(cmd, "--prompt-file needs the path of a file")
	case f.noAgent && f.agent != "":
		return dir, usageError(cmd, "--no-agent cannot be used with --agent")
	case f.noAgent && f.fresh:
		return dir, usageError(cmd, "--no-agent cannot be used with --fresh")
	case a.json:
		return dir, usageError(cmd, "--json cannot be used with wt session run")
	}
	return a.runSession(ctx, dir, args[0], f)
}

func (a *app) runSession(ctx context.Context, dir, target string, f sessionRunFlags) (string, error) {
	res, cfg, err := a.resolve(ctx, dir, target, modeWorktree)
	if err != nil {
		return dir, err
	}
	if err := mustExist(res.Worktree.Path); err != nil {
		return dir, err
	}
	dir = res.Worktree.Path
	task := ""
	if f.promptFileGiven {
		// Read and deleted first: a task that fails runs never, not later.
		if task, err = readTask(f.promptFile); err != nil {
			return dir, err
		}
	}
	v, err := a.readSession(ctx, cfg, res.Repo, res.GitDir, *res.Worktree, res.Other)
	if err != nil {
		return dir, err
	}
	cfg, prof, err := a.applySessionProfile(cfg, v.profiles, v.record.Profile, v.w.Name)
	if err != nil {
		return dir, err
	}
	profAgent := ""
	if !f.noAgent && f.agent == "" && v.record.Agent == "" {
		if profAgent, err = a.profileAgent(cfg, prof); err != nil {
			return dir, err
		}
	}
	plan, err := agent.PlanResume(agent.ResumeFlags{
		Name:    strings.TrimPrefix(f.agent, agentDefault),
		Agent:   f.agent != "",
		Bare:    f.agent == agentDefault,
		Fresh:   f.fresh || f.promptFileGiven,
		NoAgent: f.noAgent,
	}, v.record.Agent, profAgent, agent.FromConfig(cfg), configString(cfg, "agent"))
	if err != nil {
		return dir, resumeAgentError(err, v)
	}
	if f.promptFileGiven {
		if err := checkTask(task, plan.Agent); err != nil {
			return dir, err
		}
	}
	if _, err := fmt.Fprint(a.env.Stdout, briefOf(v, a.now(), false).render()); err != nil {
		return dir, err
	}
	if plan.Agent == nil {
		return dir, nil
	}
	argv, err := a.resumeArgv(plan, v, task)
	if err != nil {
		return dir, err
	}
	return dir, a.runExec(dir, process.ArgvLine(a.env.GOOS, argv), sessionEnv(v.repoName, v.w.Name, v.store, v.w.ID), plan.Agent.Env, plan.Agent.Name)
}

// openShell runs the user's shell in dir, in the foreground, and ends wt
// with its exit code: $SHELL -l, or /bin/sh, on macOS and Linux, and pwsh
// -NoLogo on Windows.
func (a *app) openShell(dir string) error {
	argv := []string{"pwsh", "-NoLogo"}
	if a.env.GOOS != "windows" {
		sh := a.env.Getenv("SHELL")
		if sh == "" {
			sh = "/bin/sh"
		}
		argv = []string{sh, "-l"}
	}
	code, err := runShell(dir, argv, shell.ChildEnviron(a.env.Environ, a.env.GOOS), a.env.Stdin, a.env.Stdout, a.env.Stderr)
	if err != nil {
		return &Error{Code: ExitError, Msg: fmt.Sprintf("cannot open the shell %s: %v", argv[0], err)}
	}
	if code != 0 {
		return &exitStatus{code: code}
	}
	return nil
}
