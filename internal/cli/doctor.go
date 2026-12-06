package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"github.com/jMautone/worktree-manager/internal/agent"
	"github.com/jMautone/worktree-manager/internal/config"
	"github.com/jMautone/worktree-manager/internal/doctor"
	"github.com/jMautone/worktree-manager/internal/extend"
	"github.com/jMautone/worktree-manager/internal/git"
	"github.com/jMautone/worktree-manager/internal/hook"
	"github.com/jMautone/worktree-manager/internal/integration"
	"github.com/jMautone/worktree-manager/internal/launch"
	"github.com/jMautone/worktree-manager/internal/process"
	"github.com/jMautone/worktree-manager/internal/profile"
	"github.com/jMautone/worktree-manager/internal/session"
	"github.com/jMautone/worktree-manager/internal/shell"
	"github.com/jMautone/worktree-manager/internal/workspace"
	"github.com/jMautone/worktree-manager/internal/worktree"
)

// detectTimeout is how long an agent's detect may run; tests shorten it.
var detectTimeout = 10 * time.Second

// appDirExists tells whether the directory of an application (Warp.app)
// exists; tests replace it, so that what is installed on the machine that
// runs them does not count.
var appDirExists = dirExists

const doctorLong = `Check that wt is ready to work here: git, the shell integration, the
configuration, and everything the configuration names. Nothing is
written; run it after changing the configuration, or on a new machine.

The report has these sections, in order, and leaves out one with nothing
to check:

  git         git is on the PATH and recent enough (2.36, and 2.38 to
              tell squash-merged branches)
  shell       this run went through the wt function ("wt shell init")
  config      the user file, the repository's .wt.toml, and their warnings
  repos_root  each root exists
  agents      each agent in use: its programs, and its detect
  launchers   each launcher in use: its terminal, program or plugin
  profiles    what each profile names exists and is of the right kind
  aliases     each alias of [aliases], and whether a command of wt hides it
  external    each wt-<x> on the PATH, and whether a command or an alias
              hides it (never run)
  repository  the current repository: hooks not approved, worktrees whose
              directory is gone, and session records left over

Only what is in use is checked, never a preset nobody uses, besides the
external commands installed on the PATH. Agents in use
are the default agent ("agent"), those of the profiles, those the user
file defines or changes, and those recorded in the sessions of the current
repository. Launchers in use are those the user file defines and those
the profiles name.

An agent's detect, [agents.<name>] detect = ["<program>", "<arg>", ...],
is run as written (not a template), with the agent's env, and must exit 0
within 10 seconds; the first line it prints is shown. The presets use
"<agent> --version". Without detect, only the program is looked for.

Each check is ok, warning, error or skipped (it cannot be checked, and
says why), with hints that fix it. The exit code is 1 when a check is an
error, and 0 otherwise. With --json, the wt.doctor.v1 document is printed
whatever the result.`

func (a *app) doctorCommand() *cobra.Command {
	return &cobra.Command{
		Use:               "doctor",
		Short:             "Check git, the shell integration and what the configuration names",
		Long:              doctorLong,
		Args:              noArgs,
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: action(func(cmd *cobra.Command, args []string) error {
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt)
			defer stop()
			r, err := a.diagnose(ctx, cmd.Root())
			if err != nil {
				return err
			}
			if ctx.Err() != nil {
				return &Error{Code: ExitInterrupted, Msg: "interrupted: the diagnosis did not finish"}
			}
			if a.json {
				err = a.writeJSON(r.Doc())
			} else {
				err = doctor.Render(a.env.Stdout, r, a.color())
			}
			if err != nil {
				return err
			}
			if n, _ := r.Counts(); n > 0 {
				msg := "1 error found"
				if n > 1 {
					msg = fmt.Sprintf("%d errors found", n)
				}
				return &Error{Code: ExitError, Msg: msg, Reported: true}
			}
			return nil
		}),
	}
}

// diagnose reads everything the checks need, in the order of the report,
// and returns the report. Only a failure that is not a check, such as a
// working directory that cannot be read, is an error.
func (a *app) diagnose(ctx context.Context, root *cobra.Command) (doctor.Report, error) {
	var r doctor.Report
	dir, err := a.workdir()
	if err != nil {
		return r, err
	}

	// git, and the repository when there is one.
	g := doctor.GitFact{}
	out, gitErr := a.git.Run(ctx, dir, "version")
	if !errors.Is(gitErr, git.ErrNotInstalled) {
		g.Found = true
		g.Text = firstOutputLine(string(out))
		if gitErr == nil {
			if v, err := git.ParseVersion(string(out)); err == nil {
				g.Parsed, g.Major, g.Minor = true, v.Major, v.Minor
			}
		}
	}
	r.Add(doctor.Git(g)...)
	var repo *repository
	if g.Found {
		repo, _ = a.loadRepository(ctx, dir)
	}

	r.Add(doctor.Shell(shell.Active(a.env.Getenv), a.env.GOOS, a.env.Getenv("SHELL"))...)

	// config: its error is a check, and nothing it names is checked then.
	cf := doctor.ConfigFact{}
	cf.UserFile, err = a.userFile()
	if err == nil {
		cf.UserExists = fileExists(cf.UserFile)
	}
	if root := repo.root(); root != "" && fileExists(filepath.Join(root, config.RepoFileName)) {
		cf.RepoFile = filepath.Join(root, config.RepoFileName)
	}
	var cfg *config.Config
	if err != nil {
		cf.Err = err
	} else if cfg, err = a.loadConfigQuiet(repo.root()); err != nil {
		cf.Err = err
	} else {
		cf.Warnings = cfg.Warnings
	}
	r.Add(doctor.Config(cf)...)
	if cfg == nil {
		// The external commands do not need the configuration: only
		// whether an alias hides one is left out.
		r.Add(doctor.External(extend.Externals(a.pathListings(), a.env.GOOS, a.pathExt()), builtin(root), nil)...)
		return r, nil
	}

	r.Add(doctor.Roots(a.rootFacts(cfg))...)

	// The repository's records first: the agents they name are in use.
	var rf *doctor.RepoFact
	var recorded []string
	ps := profile.FromConfig(cfg)
	agents := agent.FromConfig(cfg)
	ls := launch.FromConfig(cfg)
	if repo != nil {
		if main := repo.main(); main != nil {
			r.Repo = main.Path
		}
		f, names := a.repoFacts(ctx, dir, repo, cfg, ps, agents)
		rf, recorded = &f, names
	}

	var facts []doctor.AgentFact
	for _, name := range doctor.AgentsInUse(cfg, ps, recorded) {
		facts = append(facts, a.agentFact(agents[name]))
	}
	a.runDetects(ctx, dir, agents, facts)
	r.Add(doctor.Agents(facts)...)
	r.Add(doctor.Integrations(a.integrationFacts(doctor.AgentsInUse(cfg, ps, recorded)), a.gitWtProgram())...)

	var lfacts []doctor.LauncherFact
	for _, name := range doctor.LaunchersInUse(cfg, ps) {
		lfacts = append(lfacts, a.launcherFact(ls[name]))
	}
	r.Add(doctor.Launchers(lfacts, a.env.GOOS)...)

	def, _ := cfg.Get("default_profile")
	defName, _ := def.Value.(string)
	r.Add(doctor.Profiles(ps, defName, agents, ls, a.env.GOOS)...)

	aliases := aliasesOf(cfg)
	r.Add(doctor.Aliases(aliases, builtin(root))...)
	r.Add(doctor.External(extend.Externals(a.pathListings(), a.env.GOOS, a.pathExt()), builtin(root), aliases)...)

	if rf != nil {
		r.Add(doctor.Repository(*rf)...)
	}
	return r, nil
}

// firstOutputLine is the first line of a program's output, trimmed.
func firstOutputLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return ""
}

func dirExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

// rootFacts expands the roots of repos_root and looks at each.
func (a *app) rootFacts(cfg *config.Config) []doctor.RootFact {
	raw := configList(cfg, "repos_root")
	var facts []doctor.RootFact
	for _, written := range raw {
		roots, warnings := workspace.Roots([]string{written}, a.env.GOOS, a.home())
		f := doctor.RootFact{Written: written}
		switch {
		case len(roots) == 0:
			if len(warnings) > 0 {
				f.Problem = warnings[0]
			}
		case !dirExists(roots[0].Path):
			f.Expanded = roots[0].Path
			f.Problem = fmt.Sprintf("%s does not exist or is not a directory", roots[0].Path)
		default:
			f.Expanded = roots[0].Path
		}
		facts = append(facts, f)
	}
	return facts
}

// program looks for the program of an argument list's first element.
func (a *app) program(elem string) doctor.Program {
	p := doctor.Program{Elem: elem}
	if doctor.IsTemplate(elem) {
		p.Template = true
		return p
	}
	if path, err := a.lookPath(elem); err == nil {
		p.Path = path
	}
	return p
}

// agentFact looks for the programs of an agent in use.
func (a *app) agentFact(ag agent.Agent) doctor.AgentFact {
	f := doctor.AgentFact{Name: ag.Name}
	if len(ag.Command) > 0 {
		f.Command = a.program(ag.Command[0])
	}
	if len(ag.Resume) > 0 && (len(ag.Command) == 0 || ag.Resume[0] != ag.Command[0]) {
		p := a.program(ag.Resume[0])
		f.Resume = &p
	}
	return f
}

// runDetects runs the detect of every agent whose programs were found, a
// few at a time, and fills its result.
func (a *app) runDetects(ctx context.Context, dir string, agents map[string]agent.Agent, facts []doctor.AgentFact) {
	var wg sync.WaitGroup
	sem := make(chan struct{}, stateReads())
	for i := range facts {
		f := &facts[i]
		ag := agents[f.Name]
		if len(ag.Detect) == 0 || f.Command.Template || !f.Command.Found() || (f.Resume != nil && (f.Resume.Template || !f.Resume.Found())) {
			continue
		}
		f.Detect = &doctor.DetectResult{Program: ag.Detect[0]}
		path, err := a.lookPath(ag.Detect[0])
		if err != nil {
			f.Detect.NotFound = true
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			env := agent.Environ(a.env.Environ, ag.Env, a.env.GOOS)
			res, err := process.Probe(ctx, path, ag.Detect, dir, env, detectTimeout)
			switch {
			case err != nil && ctx.Err() == nil:
				f.Detect.NotFound = true
			case err == nil:
				f.Detect.TimedOut, f.Detect.Code = res.TimedOut, res.Code
				f.Detect.Stdout, f.Detect.Stderr = string(res.Stdout), string(res.Stderr)
			}
		}()
	}
	wg.Wait()
}

// launcherFact looks for what a launcher in use needs.
func (a *app) launcherFact(l launch.Launcher) doctor.LauncherFact {
	f := doctor.LauncherFact{Launcher: l}
	switch {
	case l.Preset != "":
		f.Where, f.Installed = launch.Installed(l.Preset, launch.InstallEnv{
			GOOS:      a.env.GOOS,
			Home:      a.home(),
			Exists:    appDirExists,
			LookPath:  a.lookPath,
			URIScheme: launch.URISchemeRegistered,
		})
	case l.Plugin != "":
		f.Program = a.program("wt-launch-" + l.Plugin)
	case len(l.Command) > 0:
		f.Program = a.program(l.Command[0])
	}
	return f
}

// repoFacts reads the repository of the working directory: its hooks and
// their approvals, its worktrees, and its session records. It also returns
// the agents the records name, which are in use.
func (a *app) repoFacts(ctx context.Context, dir string, repo *repository, cfg *config.Config, ps map[string]profile.Profile, agents map[string]agent.Agent) (doctor.RepoFact, []string) {
	var f doctor.RepoFact
	if len(cfg.RepoHooks) > 0 {
		approvals, err := a.loadApprovals()
		repoPath := ""
		if main := repo.main(); main != nil {
			repoPath = main.Path
		}
		for _, e := range hook.Events {
			for _, c := range cfg.RepoHooks[e.Key()] {
				f.Hooks++
				if err != nil || !approvals.Approved(repoPath, e, c) {
					f.NotApproved = append(f.NotApproved, doctor.HookCommand{Event: string(e), Command: c})
				}
			}
		}
	}
	f.Worktrees = len(repo.worktrees)
	for _, w := range worktree.Prunable(repo.worktrees) {
		f.Prunable = append(f.Prunable, w.Name)
	}

	st, err := a.stateStore(ctx, dir)
	if err != nil {
		return f, nil
	}
	ids, _ := st.IDs()
	f.Records = len(ids)
	if live, err := git.AdminIDs(st.Common); err == nil {
		known := map[string]bool{worktree.MainID: true}
		for _, id := range live {
			known[id] = true
		}
		for _, id := range ids {
			if !known[id] {
				f.Orphans = append(f.Orphans, id)
			}
		}
	}
	ws := slices.Clone(repo.worktrees)
	if a.assignIDs(st, ws) != nil {
		return f, nil
	}
	var recorded []string
	for _, w := range ws {
		if w.ID == "" || !slices.Contains(ids, w.ID) {
			continue
		}
		s, err := st.Load(w.ID)
		var ue *session.UnreadableError
		switch {
		case errors.As(err, &ue):
			f.Unreadable = append(f.Unreadable, doctor.Unreadable{Worktree: w.Name, File: ue.Path, Reason: ue.Reason})
			continue
		case err != nil:
			continue
		}
		if s.Profile != "" {
			if _, ok := ps[s.Profile]; !ok {
				f.MissingProfile = append(f.MissingProfile, doctor.Named{Worktree: w.Name, Name: s.Profile})
			}
		}
		if s.Agent != "" {
			if _, ok := agents[s.Agent]; ok {
				recorded = append(recorded, s.Agent)
			} else {
				f.MissingAgent = append(f.MissingAgent, doctor.Named{Worktree: w.Name, Name: s.Agent})
			}
		}
	}
	return f, recorded
}

// integrationFacts reads the integration file of each agent in names that
// has an integration.
func (a *app) integrationFacts(names []string) []doctor.IntegrationFact {
	var facts []doctor.IntegrationFact
	home := a.home()
	for _, name := range names {
		in, ok := integration.Lookup(name)
		if !ok || home == "" {
			continue
		}
		f := doctor.IntegrationFact{Name: name, File: in.File(home, a.env.Getenv)}
		cur, err := os.ReadFile(f.File)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			f.Err = pathless(err)
		default:
			f.State, f.Err = integration.Status(in, cur)
		}
		facts = append(facts, f)
	}
	return facts
}

// gitWtProgram is git-wt as the hooks of the agents find it: on the PATH.
func (a *app) gitWtProgram() doctor.Program {
	p := doctor.Program{Elem: "git-wt"}
	p.Path, _ = a.lookPath("git-wt")
	return p
}
