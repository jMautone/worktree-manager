package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/jMautone/worktree-manager/internal/agent"
	"github.com/jMautone/worktree-manager/internal/launch"
	"github.com/jMautone/worktree-manager/internal/process"
	"github.com/jMautone/worktree-manager/internal/profile"
	"github.com/jMautone/worktree-manager/internal/session"
	"github.com/jMautone/worktree-manager/internal/shell"
	"github.com/jMautone/worktree-manager/internal/worktree"
)

const resumeLong = `Resume a session: move the shell to a worktree, print its brief and
resume its agent, in this terminal.

wt resume does, in order:

  1. resolves <target> as "wt cd" does, except -; a repository is its main
     worktree
  2. runs the pre-cd hook and moves the shell there, as "wt cd" does
  3. records the use of the session, which orders the picker
  4. prints the brief: path, branch, changes, base, upstream, last commit,
     state, marker, profile and agent (see "wt session show --help")
  5. starts the post-cd hook, and runs the session's agent in the
     foreground: its resume command, or its command with --fresh or when
     it has no resume; wt exits with the agent's exit code

The session's agent is the one "wt create --agent" or "wt resume --agent"
recorded, else its profile's. A session without either runs none: --agent
gives it one, the default agent (the agent key) or --agent=<name>, and
records it. --no-agent runs none. The agent runs as with "wt create --agent": see "wt config
--help" for [agents.<name>].

--in <launcher> resumes the session in another terminal instead: wt runs
the pre-cd hook and records the use, and the new terminal runs
"wt session run" with the session's agent, then your shell. Your shell
stays where it is. --editor=<launcher> also opens the worktree's folder in
an editor, after the brief and before the agent. See "wt create --help"
and "wt config --help" for launchers.

The session's profile is the one "wt create --profile" or
"wt resume --profile" recorded, else the one default_profile names. Its
terminal and editor open as --in and --editor would, unless --in or
--editor replaces them: the session resumes in the profile's terminal and
your shell stays where it is. Its hooks run after the repository's.
--profile <name> uses another profile and records it; --no-launch opens
neither the terminal nor the editor. See "wt config --help" for
[profiles.<name>].

Without <target>, in a terminal, wt resume opens the picker of "wt cd",
with the sessions used most recently first; --all-repos lists those of
every repository under the roots. Esc leaves the shell where it is, with
exit code 130.

With --json, which needs --no-agent, wt resume prints the wt.session.v1
document of "wt session show --json" instead of the brief. A binary cannot
change the working directory of its shell, so wt resume, except with --in
or a profile's terminal, only works through the wt shell function; see
"wt shell init --help".`

type resumeFlags struct {
	agent    string // agentDefault for --agent without a name
	fresh    bool
	noAgent  bool
	noHooks  bool
	allRepos bool
	launchFlags
}

func (a *app) resumeCommand() *cobra.Command {
	var f resumeFlags
	cmd := &cobra.Command{
		Use:               "resume [<target>]",
		Short:             "Move the shell to a session and resume its agent",
		Long:              resumeLong,
		Args:              resumeArgs(&f),
		ValidArgsFunction: a.completeTargets(modeNavigate, canEnter),
		RunE: action(func(cmd *cobra.Command, args []string) error {
			if err := a.validateResume(cmd, f, args); err != nil {
				return err
			}
			return a.resume(cmd.Context(), f, args)
		}),
	}
	fs := cmd.Flags()
	fs.StringVarP(&f.agent, "agent", "a", "", "resume with `agent`, or the default agent without a name, and record it; write --agent=<name>")
	fs.Lookup("agent").NoOptDefVal = agentDefault
	fs.BoolVar(&f.fresh, "fresh", false, "start the agent's command instead of its resume")
	fs.BoolVar(&f.noAgent, "no-agent", false, "run no agent")
	fs.BoolVar(&f.noHooks, "no-hooks", false, "run no hook")
	fs.BoolVar(&f.allRepos, "all-repos", false, "without <target>, pick among the sessions of every repository under the roots")
	_ = cmd.RegisterFlagCompletionFunc("agent", a.completeAgents)
	f.launchFlags.register(cmd, a)
	return cmd
}

// resumeArgs is optionalArg("target"), with the hint of wt create for an
// agent's name written apart from --agent.
func resumeArgs(f *resumeFlags) cobra.PositionalArgs {
	optional := optionalArg("target")
	return func(cmd *cobra.Command, args []string) error {
		err := optional(cmd, args)
		if err == nil || len(args) != 2 || f.agent != agentDefault || agent.ValidName(args[1]) != nil {
			return err
		}
		e := err.(*Error)
		e.Hints = append([]string{fmt.Sprintf("to name the agent, attach it to the flag: --agent=%s", args[1])}, e.Hints...)
		return e
	}
}

// validateResume rejects, before anything is read, the command lines that
// cannot run.
func (a *app) validateResume(cmd *cobra.Command, f resumeFlags, args []string) error {
	switch {
	case f.noAgent && f.agent != "":
		return usageError(cmd, "--no-agent cannot be used with --agent")
	case f.noAgent && f.fresh:
		return usageError(cmd, "--no-agent cannot be used with --fresh")
	case a.json && !f.noAgent:
		e := usageError(cmd, "--json needs --no-agent: an agent and a JSON document cannot share stdout")
		e.Hints = []string{"to resume without an agent, add --no-agent", "to read a session as JSON, run: wt session show <target> --json"}
		return e
	case f.allRepos && len(args) > 0:
		return usageError(cmd, "--all-repos cannot be used with a <target>")
	case len(args) > 0 && args[0] == "-":
		return usageError(cmd, "- is not a session: wt resume takes a worktree")
	case len(args) == 0 && (!a.env.StdinTTY || !a.env.IsTTY || a.json):
		return missingArg(cmd, "target")
	}
	if err := f.launchFlags.validate(cmd); err != nil {
		return err
	}
	// Another terminal moves no shell: it needs no function. When only a
	// profile's terminal could open one, resume checks once it knows the
	// session's profile.
	if f.in == "" && !shell.Active(a.env.Getenv) && (f.noLaunch || !a.profileTerminals()) {
		return shellInactiveError()
	}
	return nil
}

func shellInactiveError() error {
	return &Error{
		Code:  ExitError,
		Msg:   "shell integration is not active",
		Hints: []string{"load it with the line for your shell from 'wt shell init --help'"},
	}
}

// profileTerminals reports whether a profile of the user's configuration
// declares a terminal. A configuration that cannot be read declares none:
// its error comes later.
func (a *app) profileTerminals() bool {
	cfg, err := a.loadConfigQuiet("")
	if err != nil {
		return false
	}
	for _, p := range profile.FromConfig(cfg) {
		if p.Terminal != "" {
			return true
		}
	}
	return false
}

func (a *app) resume(ctx context.Context, f resumeFlags, args []string) error {
	dir, err := a.workdir()
	if err != nil {
		return err
	}
	var t cdTarget
	if len(args) == 0 {
		set, err := a.pickSet(ctx, dir, f.allRepos)
		if err != nil {
			return err
		}
		set.orderByUse()
		e, ok, err := a.pick(ctx, set)
		if err != nil {
			return err
		}
		if !ok {
			return &exitStatus{code: ExitInterrupted}
		}
		for _, w := range e.cfg.Warnings {
			a.warn(w)
		}
		t = cdTarget{dest: e.w.Path, cfg: e.cfg, w: &e.w, repo: e.repo, other: set.allRepos && e.repo.current == nil}
	} else if t, err = a.cdDestination(ctx, dir, args[0]); err != nil {
		return err
	}

	r, err := a.resumePlan(ctx, t, f)
	if err != nil {
		return err
	}
	t, v, prof, plan, line := r.t, r.v, r.prof, r.plan, r.line

	// The launchers of --editor and --in, checked before any hook.
	launches, err := selectLaunches(t.cfg, prof, f.launchFlags, false)
	if err != nil {
		return err
	}
	elsewhere := terminal(launches) // the session runs in another terminal
	if !elsewhere && !shell.Active(a.env.Getenv) {
		return shellInactiveError()
	}
	ag := launch.Agent{}
	if plan.Agent != nil {
		ag = launch.Agent{Name: plan.Agent.Name, Fresh: f.fresh}
	}
	if err := a.planLaunches(ctx, launches, agentValues(v, a.env.GOOS), v.w.Path, v.w.Path, ag); err != nil {
		return err
	}

	t, pre, post, err := a.prepareCD(ctx, t, f.noHooks)
	if err != nil {
		return err
	}
	if a.dryRun {
		if a.json {
			return a.writeJSON(sessionDocument(v))
		}
		var b strings.Builder
		previewHook(&b, pre)
		if !elsewhere {
			fmt.Fprintf(&b, "would change directory to %s\n", t.dest)
			b.WriteString(briefOf(v, a.now(), false).render())
		}
		previewLaunches(&b, launches)
		previewHook(&b, post)
		if line != "" && !elsewhere {
			fmt.Fprintf(&b, "would run %s\n", line)
		}
		_, err := a.env.Stdout.Write([]byte(b.String()))
		return err
	}

	if elsewhere {
		err = a.runBlocking(pre)
	} else {
		err = a.enterCD(pre, t.dest)
	}
	if err != nil {
		return err
	}
	a.touch(v.store, v.w, recordChange{agent: recordedAgent(plan), profile: f.profile})
	v.record = session.Touch(v.record, a.now())
	if plan.Record {
		v.record.Agent = plan.Agent.Name
	}
	var launched io.Writer = a.env.Stdout
	switch {
	case a.json:
		launched = nil
		err = a.writeJSON(sessionDocument(v))
	case !elsewhere:
		_, err = fmt.Fprint(a.env.Stdout, briefOf(v, a.now(), false).render())
	}
	if err != nil {
		a.finishCD(post)
		return err
	}
	session := func() (json.RawMessage, error) { return json.Marshal(sessionDocument(v)) }
	if err := a.runLaunches(launches, v.w.Path, session, launched); err != nil {
		return err
	}
	a.finishCD(post)
	if plan.Agent == nil || elsewhere {
		return nil
	}
	return a.runExec(v.w.Path, line, sessionEnv(v.repoName, v.w.Name, v.store, v.w.ID), plan.Agent.Env, plan.Agent.Name)
}

// resumePlanned is what wt resume plans before it acts: the session's
// destination, with the configuration of its profile, the session, its
// profile, the agent it runs and that agent's command line, "" when it
// runs none.
type resumePlanned struct {
	t    cdTarget
	v    sessionView
	prof *profile.Profile
	plan agent.ResumePlan
	line string
}

// resumeOp plans the resumption of the session target names, resolved
// from dir as wt resume resolves it, without running a hook, moving a
// shell, recording the use or opening anything. Of f it reads the agent
// flags (--agent, --fresh, --no-agent) and --profile.
func (a *app) resumeOp(ctx context.Context, dir, target string, f resumeFlags) (resumePlanned, error) {
	if target == "-" {
		return resumePlanned{}, &Error{Code: ExitUsage, Msg: "- is not a session: wt resume takes a worktree"}
	}
	t, err := a.cdDestination(ctx, dir, target)
	if err != nil {
		return resumePlanned{}, err
	}
	return a.resumePlan(ctx, t, f)
}

// resumePlan is resumeOp once the destination is known: from a <target>
// or from the picker.
func (a *app) resumePlan(ctx context.Context, t cdTarget, f resumeFlags) (resumePlanned, error) {
	if err := mustExist(t.dest); err != nil {
		return resumePlanned{}, err
	}
	if t.w == nil {
		// A repository: its main worktree.
		w, repo, err := a.containingWorktree(ctx, t.dest)
		if err != nil {
			return resumePlanned{}, gitError(err)
		}
		if w != nil {
			t.w, t.repo = w, repo
		}
	}
	if t.w == nil || t.w.Bare {
		return resumePlanned{}, &Error{Code: ExitNotFound, Msg: fmt.Sprintf("%s is not a worktree", t.dest)}
	}
	var err error
	if t.repo == nil {
		if t.repo, err = a.loadRepository(ctx, t.w.Path); err != nil {
			return resumePlanned{}, gitError(err)
		}
	}

	v, err := a.readSession(ctx, t.cfg, t.repo, t.w.Path, *t.w, t.other)
	if err != nil {
		return resumePlanned{}, err
	}
	// The session's profile: --profile's, which is recorded, or its own.
	var prof *profile.Profile
	if f.profile != "" {
		if prof, err = a.selectProfile(t.cfg, f.profile); err != nil {
			return resumePlanned{}, err
		}
		if t.cfg, err = withProfile(t.cfg, prof); err != nil {
			return resumePlanned{}, err
		}
		v.record.Profile = f.profile
	} else if t.cfg, prof, err = a.applySessionProfile(t.cfg, v.profiles, v.record.Profile, v.w.Name); err != nil {
		return resumePlanned{}, err
	}
	t.profiled = true
	profAgent := ""
	if !f.noAgent && f.agent == "" && v.record.Agent == "" {
		if profAgent, err = a.profileAgent(t.cfg, prof); err != nil {
			return resumePlanned{}, err
		}
	}
	plan, err := agent.PlanResume(agent.ResumeFlags{
		Name:    strings.TrimPrefix(f.agent, agentDefault),
		Agent:   f.agent != "",
		Bare:    f.agent == agentDefault,
		Fresh:   f.fresh,
		NoAgent: f.noAgent,
	}, v.record.Agent, profAgent, agent.FromConfig(t.cfg), configString(t.cfg, "agent"))
	if err != nil {
		return resumePlanned{}, resumeAgentError(err, v)
	}
	line := ""
	if plan.Agent != nil {
		argv, err := a.resumeArgv(plan, v)
		if err != nil {
			return resumePlanned{}, err
		}
		line = process.ArgvLine(a.env.GOOS, argv)
	}
	return resumePlanned{t: t, v: v, prof: prof, plan: plan, line: line}, nil
}

// recordedAgent is the name plan records, "" when it records none.
func recordedAgent(plan agent.ResumePlan) string {
	if !plan.Record {
		return ""
	}
	return plan.Agent.Name
}

// agentValues are the values of an agent's templates for the session v:
// those of the cd hooks, with its marker and variables.
func agentValues(v sessionView, goos string) map[string]string {
	main := worktree.Worktree{Path: v.repoPath}
	values := worktree.HookVars(main, v.w, v.state.Base, goos)
	addContextFile(values, v.store, v.w.ID)
	addStateValues(values, v.record)
	return values
}

// resumeArgv is the argv of the agent plan runs in the session v, rendered:
// its resume with the id of its conversation, or its command when resume
// needs an id the session lacks, with a warning; and its context
// arguments when the session has a context.
func (a *app) resumeArgv(plan agent.ResumePlan, v sessionView) ([]string, error) {
	ref := v.record.ResumeRef(plan.Agent.Name)
	plan, fell := plan.WithResumeRef(ref)
	if fell {
		a.warn(fmt.Sprintf("session %s has no conversation of agent %s to resume: starting a new one", v.title, plan.Agent.Name))
	}
	values := agentValues(v, a.env.GOOS)
	if ref != "" {
		values[session.ResumeRefVar] = ref
	}
	argv, err := agent.Argv(agent.WithContext(plan.Argv, *plan.Agent, v.context != ""), values)
	if err != nil {
		return nil, fmt.Errorf("agents.%s: %w", plan.Agent.Name, err)
	}
	return argv, nil
}

// resumeAgentError maps the errors of agent.PlanResume to the exit-code
// contract: a flag that selects no agent is a usage error, a recorded
// agent that no longer exists an error that names the session.
func resumeAgentError(err error, v sessionView) error {
	var ue *agent.UsageError
	var undef *agent.UndefinedError
	switch {
	case errors.As(err, &ue):
		return &Error{Code: ExitUsage, Msg: ue.Msg, Hints: []string{ue.Hint}}
	case errors.As(err, &undef):
		return &Error{
			Code:  ExitError,
			Msg:   fmt.Sprintf("agent %s of worktree %s is not defined", undef.Name, v.title),
			Hints: undef.Hints(v.title),
		}
	}
	return err
}

// orderByUse puts the sessions used most recently first: the rows without
// a last use, or whose record is unreadable, follow in their order.
func (set *pickSet) orderByUse() {
	perm := orderByUse(len(set.entries), func(i int) time.Time {
		if set.records[i] == nil {
			return time.Time{}
		}
		return set.records[i].LastUsed
	})
	set.entries = permute(set.entries, perm)
	set.jobs = permute(set.jobs, perm)
	set.records = permute(set.records, perm)
	set.recWarns = permute(set.recWarns, perm)
}

// orderByUse is the order of n rows by lastUsed, most recent first, the
// zeros last; rows with the same time keep their order.
func orderByUse(n int, lastUsed func(i int) time.Time) []int {
	perm := make([]int, n)
	for i := range perm {
		perm[i] = i
	}
	slices.SortStableFunc(perm, func(x, y int) int {
		tx, ty := lastUsed(x), lastUsed(y)
		switch {
		case tx.Equal(ty):
			return 0
		case tx.IsZero():
			return 1
		case ty.IsZero():
			return -1
		}
		return ty.Compare(tx)
	})
	return perm
}

// permute is s in the order perm gives.
func permute[T any](s []T, perm []int) []T {
	out := make([]T, len(perm))
	for i, p := range perm {
		out[i] = s[p]
	}
	return out
}
