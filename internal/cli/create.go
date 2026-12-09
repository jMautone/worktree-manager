package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/jMautone/worktree-manager/internal/agent"
	"github.com/jMautone/worktree-manager/internal/config"
	"github.com/jMautone/worktree-manager/internal/git"
	"github.com/jMautone/worktree-manager/internal/hook"
	"github.com/jMautone/worktree-manager/internal/launch"
	"github.com/jMautone/worktree-manager/internal/process"
	"github.com/jMautone/worktree-manager/internal/profile"
	"github.com/jMautone/worktree-manager/internal/session"
	"github.com/jMautone/worktree-manager/internal/shell"
	"github.com/jMautone/worktree-manager/internal/template"
	"github.com/jMautone/worktree-manager/internal/workspace"
	"github.com/jMautone/worktree-manager/internal/worktree"
)

const createLong = `Create a worktree of the current repository on a new branch, and move the
shell into it.

<repo>:<name> creates it in the repository <repo> under the roots in
repos_root instead, from anywhere, as if wt create <name> had started in
its main worktree: its branches, its remotes, its default branch and its
.wt.toml. <repo> is matched as in "wt cd <repo>:".

The branch is <name> after branch_prefix, or the value of -b as given. It
starts at --base, else at default_base, else at the repository's default
branch (what origin/HEAD points to, else the branch of the main worktree),
and has no upstream. wt create only creates new branches: if the branch
exists, locally or on a remote, nothing is created. When the base is
<remote>/<branch> and fetch_before_create is true, the remote is fetched
first.

The worktree goes where worktree_path says, by default
{repo_parent}/{repo}.worktrees/{name|sanitize}. sanitize turns any name
into a directory name that is valid on every OS: feature/x becomes
feature-x.

The shell moves into the new worktree when create_cd is true, the default,
through the wt shell function (see "wt shell init --help"). --cd and
--no-cd override create_cd for one run.

-x runs <cmd> in the new worktree, in this terminal, and wt exits with its
exit code. <cmd> runs with sh -c on macOS and Linux and with cmd.exe on
Windows, so their quoting and operators apply: && in sh, & in cmd. In
PowerShell the line goes through pwsh first and then through cmd.exe:
write it in single quotes, as in -x 'claude "fix it"'.

--agent=<name> (-a<name>) runs the agent <name> instead: the command of
[agents.<name>] in the configuration, or of the preset of that name (see
"wt config --help"). It runs as a -x command does: in the new worktree,
in this terminal, and wt exits with its exit code. --agent alone, or -a, runs the
default agent, the one the key agent names. The name goes attached to the
flag: in "wt create feat --agent codex", codex is a second argument.

--in <launcher> opens the new worktree in another terminal instead, which
runs its session there: "wt session run", with the agent of --agent, if
any, and then your shell. Your shell stays where it is, and wt exits once
the terminal is launched. --editor=<launcher> also opens the worktree's
folder in an editor, before --in or before -x and the agent. wt defines the
terminals terminal (macOS), warp (macOS, Windows) and pwsh (Windows); an
editor is yours to define, as in

  [launchers.code]
  command = ["code", "{path}"]

and is named attached to the flag: --editor=code. See "wt config --help"
for [launchers.<name>].

--profile <name> uses the profile [profiles.<name>] of the configuration;
without it, wt create uses the one default_profile names, if any. A
profile's agent runs as --agent=<name> would, unless --agent, -x or
--no-agent is given; its terminal opens as --in would and its editor as
--editor would, unless --in or --editor replaces them, and with -x or --cd
only its editor opens; its hooks run after the repository's. --no-launch
opens neither its terminal nor its editor. See "wt config --help" for
[profiles.<name>].

The new worktree is a session: wt create writes its record, under the
repository's .git/wt/sessions, with when it was created, with --agent the
agent that "wt resume" resumes, and with --profile the profile (see
"wt resume --help"). A session without a recorded profile follows
default_profile.

Hooks: wt create runs the commands of pre-create in the main worktree
before it creates anything, and those of post-create in the new worktree
once it exists, before the shell moves and before -x. It waits for both,
and their output goes to stderr. When a pre-create command fails, nothing
is created; when a post-create one fails, the worktree stays and the shell
moves into it, but -x does not run. Either way wt exits with 7.
--no-hooks runs neither; see "wt config --help" for how to set them.`

// createFlags are the flags of wt create.
type createFlags struct {
	branch  string
	base    string
	exec    string
	agent   string // agentDefault for --agent without a name
	cd      bool
	noCD    bool
	noHooks bool
	noAgent bool
	prompt  string // the task of --prompt
	launchFlags

	// What cobra knows and an operation is told: whether -x, -b and
	// --prompt were given, whatever their value.
	execGiven, branchGiven, promptGiven bool
	// agentsJSON is what the profile's agent is decided with: --json of
	// the command, under which no agent runs in this terminal.
	agentsJSON bool
}

// agentDefault is the value of --agent given without a name: it cannot be
// an agent's name, so --agent and --agent=<name> are told apart. The help
// shows it, as --agent agent[="(default)"].
const agentDefault = "(default)"

// agentGiven reports whether --agent was given, with or without a name.
func (f createFlags) agentGiven() bool { return f.agent != "" }

// exitStatus ends the command with code and prints nothing: the exit code
// of the -x command, which replaces wt's own codes.
type exitStatus struct{ code int }

func (e *exitStatus) Error() string { return fmt.Sprintf("exit status %d", e.code) }

// runCommand runs the -x command; tests replace it to make it fail to start.
var runCommand = process.RunStarted

func (a *app) createCommand() *cobra.Command {
	var f createFlags
	cmd := &cobra.Command{
		Use:   "create <name>",
		Short: "Create a worktree on a new branch and move the shell into it",
		Long:  createLong,
		Args:  createArgs(&f),
		// A name is new: only the repositories of <repo>:<name> are offered.
		ValidArgsFunction: a.completeCreateName,
		RunE: action(func(cmd *cobra.Command, args []string) error {
			if err := f.validate(cmd, args[0], a.json); err != nil {
				return err
			}
			plan, dir, err := a.planCreate(cmd, args[0], f)
			if err != nil {
				return err
			}
			if a.dryRun {
				return a.previewCreate(plan)
			}
			return a.create(cmd.Context(), plan, dir)
		}),
	}
	fs := cmd.Flags()
	fs.StringVarP(&f.branch, "branch", "b", "", "create `branch`, as given, instead of branch_prefix and <name>")
	fs.StringVar(&f.base, "base", "", "start the branch at `ref` instead of the default base")
	// -x has no long form. Its internal name starts with -, which pflag
	// never parses as a long flag (---x is a syntax error), so that it
	// does not collide with -C, which has the empty name.
	fs.StringVarP(&f.exec, "-x", "x", "", "run `cmd` in the new worktree and exit with its exit code")
	fs.StringVarP(&f.agent, "agent", "a", "", "run `agent` in the new worktree, or the default agent without a name; write --agent=<name>")
	fs.Lookup("agent").NoOptDefVal = agentDefault
	fs.BoolVar(&f.cd, "cd", false, "move the shell into the new worktree, whatever create_cd says")
	fs.BoolVar(&f.noCD, "no-cd", false, "do not move the shell")
	fs.BoolVar(&f.noHooks, "no-hooks", false, "run no hook")
	fs.BoolVar(&f.noAgent, "no-agent", false, "run no agent, not even the profile's")
	fs.StringVar(&f.prompt, "prompt", "", "start the agent with `task`, in a new conversation; write --prompt=<task>")
	_ = cmd.RegisterFlagCompletionFunc("base", a.completeBases)
	_ = cmd.RegisterFlagCompletionFunc("branch", cobra.NoFileCompletions)
	_ = cmd.RegisterFlagCompletionFunc("-x", cobra.NoFileCompletions)
	_ = cmd.RegisterFlagCompletionFunc("prompt", cobra.NoFileCompletions)
	f.launchFlags.register(cmd, a)
	_ = cmd.RegisterFlagCompletionFunc("agent", a.completeAgents)
	return cmd
}

// createArgs is exactArgs("name"), with a hint for the name of an agent
// written apart from --agent: in wt create feat --agent codex, codex is an
// argument, because the flag's value is optional.
func createArgs(f *createFlags) cobra.PositionalArgs {
	exact := exactArgs("name")
	return func(cmd *cobra.Command, args []string) error {
		err := exact(cmd, args)
		if err == nil || len(args) != 2 || f.agent != agentDefault || agent.ValidName(args[1]) != nil {
			return err
		}
		e := err.(*Error)
		e.Hints = append([]string{fmt.Sprintf("to name the agent, attach it to the flag: --agent=%s", args[1])}, e.Hints...)
		return e
	}
}

// completeAgents offers the names of the defined agents for --agent.
func (a *app) completeAgents(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	root := ""
	if dir, err := a.workdir(); err == nil {
		if repo, err := a.optionalRepository(cmd.Context(), dir); err == nil {
			root = repo.root()
		}
	}
	cfg, err := a.loadConfigQuiet(root)
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var names []string
	for _, n := range cfg.Entries(agent.Table) {
		if strings.HasPrefix(n, toComplete) {
			names = append(names, n)
		}
	}
	return names, cobra.ShellCompDirectiveNoFileComp
}

// validate rejects the usage errors that need neither the repository nor
// the configuration.
func (f createFlags) validate(cmd *cobra.Command, name string, asJSON bool) error {
	if err := validCreateName(name); err != nil {
		return err
	}
	switch {
	case f.cd && f.noCD:
		return usageError(cmd, "--cd and --no-cd cannot be used together")
	case cmd.Flags().Changed("-x") && strings.TrimSpace(f.exec) == "":
		return usageError(cmd, "-x needs a command")
	case f.exec != "" && asJSON:
		return usageError(cmd, "-x cannot be used with --json")
	case cmd.Flags().Changed("agent") && !f.agentGiven():
		return usageError(cmd, "--agent= needs the name of an agent")
	case f.agentGiven() && cmd.Flags().Changed("-x"):
		return usageError(cmd, "--agent and -x cannot be used together")
	case f.agentGiven() && asJSON:
		return usageError(cmd, "--agent cannot be used with --json")
	case f.noAgent && f.agentGiven():
		return usageError(cmd, "--no-agent cannot be used with --agent")
	case f.noAgent && cmd.Flags().Changed("-x"):
		return usageError(cmd, "--no-agent cannot be used with -x")
	case f.in != "" && f.cd:
		return usageError(cmd, "--in cannot be used with --cd: the shell stays where it is, and the new terminal opens in the worktree")
	case f.in != "" && cmd.Flags().Changed("-x"):
		return usageError(cmd, "--in cannot be used with -x: another terminal runs an agent, never a command")
	case cmd.Flags().Changed("prompt") && cmd.Flags().Changed("-x"):
		return usageError(cmd, "--prompt cannot be used with -x: a task is for an agent")
	case cmd.Flags().Changed("prompt") && f.noAgent:
		return usageError(cmd, "--prompt cannot be used with --no-agent: a task is for an agent")
	}
	return f.launchFlags.validate(cmd)
}

// validCreateName rejects a <name> of wt create that is not a name, or
// <repo>:<name> with no <repo>.
func validCreateName(name string) error {
	if repo, rest, qualified := workspace.SplitQualified(name); qualified {
		if repo == "" {
			return qualifiedUsage(name, repo, rest)
		}
		name = rest
	}
	if err := worktree.ValidateName(name); err != nil {
		return &Error{Code: ExitUsage, Msg: err.Error()}
	}
	return nil
}

// planCreate reads everything wt create needs and decides what it would
// do. It only reads, except for the fetch (not under --dry-run); every
// check that can fail happens here, before anything is created. It also
// returns the directory git runs in for the target repository.
//
// <repo>:<name> creates the worktree in the repository <repo> names, as if
// wt create <name> had started there: from here on, dir and repo are that
// repository's, and its main worktree's .wt.toml is the repository layer.
// createPlan is what wt create does: the worktree's plan, and the
// launches of --editor and --in with the configuration they read.
type createPlan struct {
	worktree.CreatePlan
	launches []launchStep
	cfg      *config.Config
	// What the new record keeps: the agent of --agent and the profile of
	// --profile, never those that came from a profile.
	recordAgent   string
	recordProfile string
	// What renders the post-create hooks and the agent again once git has
	// named the new worktree's record: {context_file} was planned with the
	// id git gives when nothing is in the way, the last component of the
	// path.
	hooks     *hookPlanner
	values    map[string]string
	agent     *agent.Agent
	elsewhere bool
	plannedID string
	repoName  string
	// The task of --prompt, "" for none, and the file that carries it to
	// the terminal of --in.
	task, taskFile string
}

func (a *app) planCreate(cmd *cobra.Command, name string, f createFlags) (createPlan, string, error) {
	dir, err := a.workdir()
	if err != nil {
		return createPlan{}, "", err
	}
	fs := cmd.Flags()
	f.execGiven, f.branchGiven, f.promptGiven = fs.Changed("-x"), fs.Changed("branch"), fs.Changed("prompt")
	f.agentsJSON = a.json
	return a.planCreateOf(cmd.Context(), dir, name, f)
}

// planCreateOf is planCreate from dir, with f as an operation receives it:
// what cobra knows is in its fields.
func (a *app) planCreateOf(ctx context.Context, dir, name string, f createFlags) (createPlan, string, error) {
	goos := a.env.GOOS
	repoSide, nameSide, qualified := workspace.SplitQualified(name)
	repo, err := a.loadRepository(ctx, dir)
	var notRepo *git.NotRepoError
	switch {
	case err != nil && !errors.As(err, &notRepo):
		return createPlan{}, "", gitError(err)
	case notRepo != nil && !qualified:
		e := gitError(notRepo).(*Error)
		if base, err := a.loadConfigQuiet(""); err == nil && len(reposRoot(base)) > 0 {
			e.Hints = append(e.Hints, fmt.Sprintf("run 'wt create <repo>:%s' to create it in a repository under repos_root", name))
		}
		return createPlan{}, "", e
	}
	root := repo.root()
	if qualified {
		name = nameSide
		base, err := a.loadConfigQuiet("")
		if err != nil {
			return createPlan{}, "", err
		}
		r, names, err := a.matchRepo(base, repoSide)
		if err != nil {
			return createPlan{}, "", err
		}
		target, gitDir, other, err := a.readRepo(ctx, dir, repo, names.repos, r)
		if err != nil {
			return createPlan{}, "", err
		}
		if other {
			root = otherRoot(target)
		}
		repo, dir = target, gitDir
	}
	cfg, err := a.loadConfig(root)
	if err != nil {
		return createPlan{}, "", err
	}
	// The profile: --profile's, or default_profile's, with its layer.
	var prof *profile.Profile
	if f.profile != "" {
		if prof, err = a.selectProfile(cfg, f.profile); err != nil {
			return createPlan{}, "", err
		}
	} else if def := configString(cfg, "default_profile"); def != "" {
		p := profile.FromConfig(cfg)[def]
		prof = &p
	}
	if cfg, err = withProfile(cfg, prof); err != nil {
		return createPlan{}, "", err
	}
	// The agent, before anything is fetched: --agent's, or the profile's.
	var ag *agent.Agent
	exec := f.execGiven
	if f.agentGiven() {
		sel, err := agent.Select(agent.FromConfig(cfg), f.agent, f.agent == agentDefault, configString(cfg, "agent"))
		var uerr *agent.UsageError
		if errors.As(err, &uerr) {
			return createPlan{}, "", &Error{Code: ExitUsage, Msg: uerr.Msg, Hints: []string{uerr.Hint}}
		}
		ag = &sel
	} else if profile.StartsAgent(prof, profile.AgentFlags{Exec: exec, NoAgent: f.noAgent, JSON: f.agentsJSON}) {
		name, err := a.profileAgent(cfg, prof)
		if err != nil {
			return createPlan{}, "", err
		}
		if name != "" {
			sel := agent.FromConfig(cfg)[name]
			ag = &sel
		}
	}
	// The task, before anything is fetched too.
	task := ""
	if f.promptGiven {
		if err := checkTask(f.prompt, ag); err != nil {
			return createPlan{}, "", err
		}
		task = f.prompt
	}
	// The launchers, before anything is fetched too.
	launches, err := selectLaunches(cfg, prof, f.launchFlags, f.cd || exec)
	if err != nil {
		return createPlan{}, "", err
	}
	elsewhere := terminal(launches) // the session runs in another terminal
	// A hook of the repository not approved fails before anything, the
	// fetch included.
	hooks := &hookPlanner{a: a, ctx: ctx, cfg: cfg, noHooks: f.noHooks, gitDir: dir}
	if err := hooks.check(hook.PreCreate, hook.PostCreate); err != nil {
		return createPlan{}, "", err
	}
	var main worktree.Worktree
	for _, w := range repo.worktrees {
		if w.Main {
			main = w
		}
	}

	// The branch.
	prefix := configString(cfg, "branch_prefix")
	branch := worktree.BranchFor(name, f.branch, prefix)
	explicit := f.branchGiven
	if explicit {
		branch = f.branch
	}
	if err := git.CheckBranchName(ctx, a.git, dir, branch); err != nil {
		var ibe *git.InvalidBranchError
		if !errors.As(err, &ibe) {
			return createPlan{}, "", gitError(err)
		}
		e := &Error{Code: ExitUsage, Msg: ibe.Error()}
		if prefix != "" && !explicit {
			e.Hints = []string{fmt.Sprintf("it is branch_prefix (%q) followed by <name>", prefix)}
		}
		return createPlan{}, "", e
	}

	// The path.
	tmpl, err := template.Parse(configString(cfg, "worktree_path"), template.WorktreePathVars)
	if err != nil {
		return createPlan{}, "", err
	}
	rendered := tmpl.Render(worktree.PathVars(main, name, branch, goos))
	path, err := worktree.ResolvePath(rendered, main.Path, a.home(), goos)
	if err != nil {
		return createPlan{}, "", &Error{Code: ExitUsage, Msg: err.Error()}
	}
	if err := worktree.CheckWindowsPath(path, goos); err != nil {
		return createPlan{}, "", &Error{
			Code:  ExitUsage,
			Msg:   err.Error(),
			Hints: []string{"apply the sanitize filter in worktree_path, as in {name|sanitize}"},
		}
	}
	if _, err := os.Lstat(path); err == nil {
		return createPlan{}, "", &Error{Code: ExitBlocked, Msg: "path already exists: " + path}
	}
	// What --editor and --in launch, checked before anything is fetched.
	ag2 := launch.Agent{}
	taskFile := ""
	if ag != nil {
		ag2 = launch.Agent{Name: ag.Name, Fresh: true}
		if task != "" && elsewhere {
			if taskFile, err = a.taskFile(ctx, dir); err != nil {
				return createPlan{}, "", err
			}
			ag2.PromptFile = taskFile
		}
	}
	launchValues := worktree.HookVars(main, worktree.Worktree{Path: path, Branch: branch}, "", goos)
	if err := a.planLaunches(ctx, launches, launchValues, path, dir, ag2); err != nil {
		return createPlan{}, "", err
	}
	if _, ok := worktree.RegisteredAt(repo.worktrees, path, goos); ok {
		return createPlan{}, "", &Error{
			Code:  ExitBlocked,
			Msg:   fmt.Sprintf("a worktree is registered at %s, but its directory is missing", path),
			Hints: []string{"run 'git worktree prune' to forget it"},
		}
	}

	// A local branch is checked before touching the network.
	refs, err := git.Refs(ctx, a.git, dir, "refs/heads/"+branch)
	if err != nil {
		return createPlan{}, "", gitError(err)
	}
	if err := worktree.BranchTaken(branch, refs, nil, repo.worktrees); err != nil {
		return createPlan{}, "", branchExistsError(err)
	}

	// The base, fetched first when it is on a remote.
	base := f.base
	if base == "" {
		base = configString(cfg, "default_base")
	}
	if base == "" {
		if base, err = a.defaultBranch(ctx, dir, main); err != nil {
			return createPlan{}, "", err
		}
	}
	remotes, err := git.Remotes(ctx, a.git, dir)
	if err != nil {
		return createPlan{}, "", gitError(err)
	}
	var fetch string
	if configBool(cfg, "fetch_before_create") {
		fetch, _ = worktree.FetchRemote(base, remotes)
	}
	if fetch != "" && !a.dryRun {
		if err := git.Fetch(ctx, a.git, dir, fetch); err != nil {
			a.warn(fmt.Sprintf("cannot fetch %s (%s); using the references already here", fetch, firstGitLine(err)))
		}
	}
	head, err := git.ResolveCommit(ctx, a.git, dir, base)
	if errors.Is(err, git.ErrNoRevision) {
		return createPlan{}, "", &Error{Code: ExitNotFound, Msg: "base not found: " + base}
	}
	if err != nil {
		return createPlan{}, "", gitError(err)
	}

	// Remote-tracking branches, after the fetch, to see what was just pushed.
	if len(remotes) > 0 {
		patterns := make([]string, len(remotes))
		for i, r := range remotes {
			patterns[i] = "refs/remotes/" + r + "/" + branch
		}
		if refs, err = git.Refs(ctx, a.git, dir, patterns...); err != nil {
			return createPlan{}, "", gitError(err)
		}
		if err := worktree.BranchTaken(branch, refs, remotes, repo.worktrees); err != nil {
			return createPlan{}, "", branchExistsError(err)
		}
	}

	plan := worktree.CreatePlan{
		Name:   name,
		Path:   path,
		Branch: branch,
		Base:   base,
		Head:   head,
		Fetch:  fetch,
		CD:     f.cd || configBool(cfg, "create_cd") && !f.noCD && !elsewhere,

		DiscardRecord: !configBool(cfg, "session.archive"),
		Exec:          f.exec,
	}

	// The hooks, with the new worktree's values: its NAME is the last
	// component of its path, as wt list will show it.
	values := worktree.HookVars(main, worktree.Worktree{Path: path, Branch: branch}, base, goos)
	if plan.PreHook, err = hooks.plan(hook.PreCreate, values, main.Path); err != nil {
		return createPlan{}, "", err
	}
	st, err := a.stateStore(ctx, dir)
	if err != nil {
		return createPlan{}, "", err
	}
	cp := createPlan{
		CreatePlan: plan, launches: launches, cfg: cfg, recordProfile: f.profile,
		hooks: hooks, values: values, agent: ag, elsewhere: elsewhere,
		plannedID: filepath.Base(path), repoName: filepath.Base(main.Path),
		task: task, taskFile: taskFile,
	}
	if err := cp.render(st, cp.plannedID, goos); err != nil {
		return createPlan{}, "", err
	}
	if ag != nil && f.agentGiven() {
		cp.recordAgent = ag.Name
	}
	return cp, dir, nil
}

// render plans the post-create hooks and the agent's command line of cp
// with {context_file} for the record id in st. A new worktree has no
// context, so the agent never gets its context arguments here.
func (cp *createPlan) render(st session.Store, id, goos string) error {
	addContextFile(cp.values, st, id)
	var err error
	if cp.PostHook, err = cp.hooks.plan(hook.PostCreate, cp.values, cp.Path); err != nil {
		return err
	}
	if cp.agent != nil {
		argv, err := taskArgv(cp.agent.Command, *cp.agent, false, cp.task, cp.values, goos)
		if err != nil {
			return fmt.Errorf("agents.%s: %w", cp.agent.Name, err)
		}
		cp.Exec = process.ArgvLine(goos, argv)
		cp.Agent, cp.AgentEnv = cp.agent.Name, cp.agent.Env
		if cp.elsewhere {
			cp.Exec = "" // the new terminal runs it
		}
	}
	return nil
}

// readDefaultBranch reads what DefaultBranch decides with: origin/HEAD and,
// for a bare repository, which git does not report the branch of, its HEAD.
func (a *app) readDefaultBranch(ctx context.Context, dir string, main worktree.Worktree) (string, bool, error) {
	originHEAD, err := git.OriginHEAD(ctx, a.git, dir)
	if err != nil {
		return "", false, gitError(err)
	}
	var bareHEAD string
	if originHEAD == "" && main.Bare {
		if bareHEAD, err = git.SymbolicHEAD(ctx, a.git, main.Path); err != nil {
			return "", false, gitError(err)
		}
	}
	branch, ok := worktree.DefaultBranch(originHEAD, main, bareHEAD)
	return branch, ok, nil
}

// defaultBranch is the repository's default branch, which wt create needs.
func (a *app) defaultBranch(ctx context.Context, dir string, main worktree.Worktree) (string, error) {
	branch, ok, err := a.readDefaultBranch(ctx, dir, main)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", &Error{
			Code:  ExitNotFound,
			Msg:   "the repository has no default branch",
			Hints: []string{"pass --base <ref>", "or set default_base in the configuration"},
		}
	}
	return branch, nil
}

func branchExistsError(err error) error {
	var be *worktree.BranchExistsError
	if !errors.As(err, &be) {
		return err
	}
	e := &Error{Code: ExitBlocked, Msg: be.Error()}
	switch {
	case be.Remote != "":
		e.Hints = []string{"choose another branch with -b"}
	case be.Worktree != nil:
		e.Hints = []string{fmt.Sprintf("it is checked out in worktree %s: run 'wt cd %s'", be.Worktree.Name, be.Worktree.Name)}
	}
	return e
}

// firstGitLine is the first line of git's message in err.
func firstGitLine(err error) string {
	msg := err.Error()
	var ce *git.CommandError
	if errors.As(err, &ce) && ce.Stderr != "" {
		msg = ce.Stderr
	}
	line, _, _ := strings.Cut(msg, "\n")
	return strings.TrimSpace(line)
}

// previewCreate prints what wt create would do, from the same plan.
func (a *app) previewCreate(plan createPlan) error {
	if plan.CD && !shell.Active(a.env.Getenv) {
		a.warnShellStays()
	}
	if a.json {
		return a.writeJSON(createDocument(plan.CreatePlan))
	}
	var b strings.Builder
	if plan.Fetch != "" {
		fmt.Fprintf(&b, "would fetch %s\n", plan.Fetch)
	}
	previewHook(&b, plan.PreHook)
	fmt.Fprintf(&b, "would create worktree %s on new branch %s from %s\n", plan.Path, plan.Branch, plan.Base)
	previewHook(&b, plan.PostHook)
	if plan.CD && shell.Active(a.env.Getenv) {
		fmt.Fprintf(&b, "would change directory to %s\n", plan.Path)
	}
	previewLaunches(&b, plan.launches)
	if plan.Exec != "" {
		fmt.Fprintf(&b, "would run %s\n", plan.Exec)
	}
	_, err := a.env.Stdout.Write([]byte(b.String()))
	return err
}

// create carries out the plan, with git running in dir: the operation,
// which reports the new worktree once it is ready, and then -x or the
// agent.
func (a *app) create(ctx context.Context, plan createPlan, dir string) error {
	launched := a.env.Stdout
	if a.json {
		launched = nil
	}
	report := func() error {
		if a.json {
			return a.writeJSON(createDocument(plan.CreatePlan))
		}
		_, err := fmt.Fprintf(a.env.Stdout, "created worktree %s on new branch %s from %s\n", plan.Path, plan.Branch, plan.Base)
		return err
	}
	sess, err := a.createOp(ctx, plan, dir, report, launched)
	if err != nil {
		return err
	}
	if plan.Exec == "" {
		return nil
	}
	return a.runExec(plan.Path, plan.Exec, sess, plan.AgentEnv, plan.Agent)
}

// createOp carries out the plan, with git running in dir: pre-create, the
// branch, the worktree, post-create, the shell, then report, so that
// nothing is reported when a hook fails, and the launches, which write
// their lines to launched, nil for none. It returns the session
// variables of the new worktree, for -x or the agent.
func (a *app) createOp(ctx context.Context, plan createPlan, dir string, report func() error, launched io.Writer) (map[string]string, error) {
	if err := a.runBlocking(plan.PreHook); err != nil {
		return nil, err
	}

	// Two steps, not worktree add -b: git branch fails when the branch
	// exists, so a branch it created is wt's to delete if the worktree
	// cannot be added. The branch starts at the resolved commit, which is
	// what --dry-run and --json report.
	if err := git.CreateBranch(ctx, a.git, dir, plan.Branch, plan.Head); err != nil {
		return nil, gitError(err)
	}
	if err := git.AddWorktree(ctx, a.git, dir, plan.Path, plan.Branch); err != nil {
		if derr := git.DeleteBranch(ctx, a.git, dir, plan.Branch); derr != nil {
			a.warn(fmt.Sprintf("cannot delete the branch %s: %s", plan.Branch, firstGitLine(derr)))
		}
		return nil, gitError(err)
	}
	born := a.archiveLeftover(ctx, dir, plan.Path, plan.DiscardRecord)
	a.writeBorn(born, plan.Name, plan.recordAgent, plan.recordProfile)
	if born.w.ID != "" && born.w.ID != plan.plannedID {
		if err := plan.render(born.store, born.w.ID, a.env.GOOS); err != nil {
			return nil, err
		}
	}
	sess := sessionEnv(plan.repoName, filepath.Base(plan.Path), born.store, born.w.ID)

	if err := a.runBlocking(plan.PostHook); err != nil {
		// The worktree is there, ready or not: the shell moves into it as
		// it would have, so the user can finish what the hook did not.
		if derr := a.moveIntoCreated(plan.CreatePlan); derr != nil {
			a.warn(derr.Error())
		}
		return nil, err
	}
	if err := a.moveIntoCreated(plan.CreatePlan); err != nil {
		return nil, err
	}
	if report != nil {
		if err := report(); err != nil {
			return nil, err
		}
	}
	session := func() (json.RawMessage, error) { return a.sessionJSON(ctx, plan.cfg, plan.Path) }
	if err := a.launchWithTask(plan.launches, plan.Path, session, launched, plan.task, plan.taskFile); err != nil {
		return nil, err
	}
	return sess, nil
}

// runExec runs line, the -x command or an agent's command line, in dir, in
// the foreground, with wt's standard streams, and ends wt with its exit
// code. sess are the session's variables, env the agent's env, which
// replaces them; agentName is "" for a -x command.
func (a *app) runExec(dir, line string, sess, env map[string]string, agentName string) error {
	environ := agent.Environ(shell.ChildEnviron(a.env.Environ, a.env.GOOS), sess, a.env.GOOS)
	environ = agent.Environ(environ, env, a.env.GOOS)
	var started func(pid int)
	if runDir := sess[envSessionDir]; agentName != "" && runDir != "" {
		// The run file, a hint that the agent runs: written once the
		// interpreter starts, deleted once it exits. Failures are silent.
		pid := 0
		started = func(p int) {
			pid = p
			session.WriteRunIn(runDir, session.Run{Agent: agentName, PID: p, Started: a.now()})
		}
		defer func() {
			if pid != 0 {
				session.ClearRunIn(runDir, pid)
			}
		}()
	}
	code, err := runCommand(dir, line, environ, a.env.Stdin, a.env.Stdout, a.env.Stderr, started)
	if err != nil {
		if agentName != "" {
			return &Error{Code: ExitError, Msg: fmt.Sprintf("cannot run agent %s: %v", agentName, err)}
		}
		return &Error{Code: ExitError, Msg: fmt.Sprintf("cannot run %s: %v", line, err)}
	}
	if code != 0 {
		return &exitStatus{code: code}
	}
	return nil
}

// moveIntoCreated writes the new worktree as the directive, when the plan
// moves the shell and the shell integration is active.
func (a *app) moveIntoCreated(plan worktree.CreatePlan) error {
	if !plan.CD {
		return nil
	}
	if !shell.Active(a.env.Getenv) {
		a.warnShellStays()
		return nil
	}
	if err := shell.WriteDirective(a.env.Getenv(shell.DirectiveVar), plan.Path); err != nil {
		return &Error{Code: ExitError, Msg: fmt.Sprintf("cannot write the directive file: %v", err)}
	}
	return nil
}

func (a *app) warnShellStays() {
	a.warn("shell integration is not active, so the shell stays where it is; see 'wt shell init --help'")
}

// createJSON is the wt.create.v1 document.
type createJSON struct {
	Schema string `json:"schema"`
	Name   string `json:"name"`
	Path   string `json:"path"`
	Branch string `json:"branch"`
	Base   string `json:"base"`
	Head   string `json:"head"`
}

func createDocument(plan worktree.CreatePlan) createJSON {
	return createJSON{"wt.create.v1", plan.Name, plan.Path, plan.Branch, plan.Base, plan.Head}
}

// completeCreateName offers, for <name>, "<display name>:" for every
// repository under the roots whose display name starts with the word,
// ignoring case, with no space after it: the rest is a new name, which
// nothing can complete. A word with ":" is past the repository.
func (a *app) completeCreateName(cmd *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
	if len(args) > 0 || strings.Contains(toComplete, ":") {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	base, err := a.loadConfigQuiet("")
	if err != nil || len(reposRoot(base)) == 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	repos := a.discoverRepos(base, func(string) {})
	var offered []cobra.Completion
	for _, name := range workspace.DisplayNames(repos, a.env.GOOS) {
		if workspace.HasPrefixFold(name, toComplete) {
			offered = append(offered, name+":")
		}
	}
	return offered, cobra.ShellCompDirectiveNoSpace | cobra.ShellCompDirectiveNoFileComp
}

// completeBases offers the local and remote-tracking branches for --base,
// without <remote>/HEAD, of the repository <name> designates when it is
// <repo>:<name>, and otherwise of the working directory's. Any error
// offers nothing.
func (a *app) completeBases(cmd *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
	dir, err := a.workdir()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	if len(args) > 0 {
		if side, _, qualified := workspace.SplitQualified(args[0]); qualified {
			base, err := a.loadConfigQuiet("")
			if err != nil {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}
			repos := a.discoverRepos(base, func(string) {})
			r, err := workspace.MatchSide(repos, side, a.env.GOOS)
			if err != nil {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}
			dir = r.Path
		}
	}
	// Full names, shortened here: git's refname:short writes origin/HEAD
	// as origin, and a branch that is also a tag as heads/<branch>.
	refs, err := git.Refs(cmd.Context(), a.git, dir, "refs/heads", "refs/remotes")
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var names []string
	for _, ref := range refs {
		name, ok := strings.CutPrefix(ref, "refs/heads/")
		if !ok {
			name = strings.TrimPrefix(ref, "refs/remotes/")
			if strings.HasSuffix(name, "/HEAD") {
				continue
			}
		}
		names = append(names, name)
	}
	return withPrefix(names, toComplete), cobra.ShellCompDirectiveNoFileComp
}

func configString(cfg *config.Config, key string) string {
	v, _ := cfg.Get(key)
	s, _ := v.Value.(string)
	return s
}

func configBool(cfg *config.Config, key string) bool {
	v, _ := cfg.Get(key)
	b, _ := v.Value.(bool)
	return b
}
