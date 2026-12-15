package cli

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/jMautone/worktree-manager/internal/agent"
	"github.com/jMautone/worktree-manager/internal/launch"
	"github.com/jMautone/worktree-manager/internal/mcp"
)

// The tools of the group orchestration: each runs one operation of a
// command, as that command does with --json, from the server's directory.

// createToolJSON is the document of create_worktree: wt.create.v1 and
// whether it was a dry run.
type createToolJSON struct {
	createJSON
	DryRun bool `json:"dry_run"`
}

// createSessionJSON is the document of create_session: wt.create.v1, the
// dry run, and the launch.
type createSessionJSON struct {
	createJSON
	DryRun bool       `json:"dry_run"`
	Launch launchJSON `json:"launch"`
}

// launchSessionJSON is the document of launch_session: wt.session.v1 once
// it is launched, and the launch.
type launchSessionJSON struct {
	sessionJSON
	Launch launchJSON `json:"launch"`
}

// launchJSON is the terminal a tool opened, or would open: its launcher,
// the launch's title and the agent it runs, null for none.
type launchJSON struct {
	Launcher string  `json:"launcher"`
	Title    string  `json:"title"`
	Agent    *string `json:"agent"`
}

// syncToolJSON is the document of sync_worktrees: wt.sync.v1 and whether
// it was a dry run.
type syncToolJSON struct {
	syncJSON
	DryRun bool `json:"dry_run"`
}

// removeToolJSON is the document of close_session: wt.remove.v1 and
// whether nothing was removed.
type removeToolJSON struct {
	removeJSON
	DryRun bool `json:"dry_run"`
}

// opApp is an app for one call of a tool of orchestration: JSON, so that
// the blocking hooks write to their logs, and dryRun as the tool asks.
func (b *mcpBackend) opApp(dryRun *bool) *app {
	a := b.app()
	a.json = true
	a.dryRun = mcp.Is(dryRun)
	return a
}

// value is an optional argument's string, "" when it is not given. Given
// empty, it is a usage error naming it: an empty name names nothing.
func value(field string, s *string) (string, error) {
	switch {
	case s == nil:
		return "", nil
	case *s == "":
		return "", &mcp.ToolError{Code: ExitUsage, Message: fmt.Sprintf("argument %q is empty", field)}
	case field == "agent" && agent.ValidName(*s) != nil:
		// Not a name, as --agent= would take it: (default) included.
		return "", &mcp.ToolError{Code: ExitUsage, Message: fmt.Sprintf("argument \"agent\": %v", agent.ValidName(*s))}
	}
	return *s, nil
}

// launchOf is the launch of the terminal of steps, with the agent it runs.
func launchOf(steps []launchStep, agentName string) launchJSON {
	var l launchJSON
	for _, s := range steps {
		if s.mode == launch.ModeTerminal {
			l = launchJSON{Launcher: s.launcher.Name, Title: s.action.Title}
		}
	}
	if agentName != "" {
		l.Agent = &agentName
	}
	return l
}

func (b *mcpBackend) CreateWorktree(ctx context.Context, args mcp.CreateArgs) (any, error) {
	f := createFlags{noAgent: true, noCD: true, launchFlags: launchFlags{noLaunch: true}, agentsJSON: true}
	var err error
	if f.branch, err = value("branch", args.Branch); err != nil {
		return nil, err
	}
	f.branchGiven = args.Branch != nil
	if f.base, err = value("base", args.Base); err != nil {
		return nil, err
	}
	a := b.opApp(args.DryRun)
	plan, err := b.create(ctx, a, args.Name, f)
	if err != nil {
		return nil, toolError(err)
	}
	return createToolJSON{createDocument(plan.CreatePlan), a.dryRun}, nil
}

func (b *mcpBackend) CreateSession(ctx context.Context, args mcp.SessionArgs) (any, error) {
	f := createFlags{noCD: true, launchFlags: launchFlags{noEditor: true, terminalFor: "create_session"}}
	var err error
	for _, v := range []struct {
		field string
		arg   *string
		to    *string
	}{
		{"branch", args.Branch, &f.branch},
		{"base", args.Base, &f.base},
		{"agent", args.Agent, &f.agent},
		{"profile", args.Profile, &f.profile},
		{"launcher", args.Launcher, &f.in},
	} {
		if *v.to, err = value(v.field, v.arg); err != nil {
			return nil, err
		}
	}
	f.branchGiven = args.Branch != nil
	if args.Prompt != nil {
		f.prompt, f.promptGiven = *args.Prompt, true
	}
	a := b.opApp(args.DryRun)
	plan, err := b.create(ctx, a, args.Name, f)
	if err != nil {
		return nil, toolError(err)
	}
	return createSessionJSON{createDocument(plan.CreatePlan), a.dryRun, launchOf(plan.launches, plan.Agent)}, nil
}

// create plans the worktree name of f and, unless a runs dry, creates it
// and launches what f launches, without -x, an agent in this process or
// the directive.
func (b *mcpBackend) create(ctx context.Context, a *app, name string, f createFlags) (createPlan, error) {
	if err := validCreateName(name); err != nil {
		return createPlan{}, err
	}
	plan, dir, err := a.planCreateOf(ctx, b.dir, name, f)
	if err != nil || a.dryRun {
		return plan, err
	}
	_, err = a.createOp(ctx, plan, dir, nil, nil)
	return plan, err
}

func (b *mcpBackend) LaunchSession(ctx context.Context, args mcp.LaunchArgs) (any, error) {
	f := resumeFlags{fresh: mcp.Is(args.Fresh), launchFlags: launchFlags{noEditor: true, terminalFor: "launch_session"}}
	var err error
	for _, v := range []struct {
		field string
		arg   *string
		to    *string
	}{
		{"agent", args.Agent, &f.agent},
		{"profile", args.Profile, &f.profile},
		{"launcher", args.Launcher, &f.in},
	} {
		if *v.to, err = value(v.field, v.arg); err != nil {
			return nil, err
		}
	}
	if args.Prompt != nil {
		f.prompt, f.promptGiven = *args.Prompt, true
	}
	a := b.opApp(nil)
	if args.Target == "-" {
		return nil, toolError(&Error{Code: ExitUsage, Msg: "- is not a session: launch_session takes a worktree"})
	}
	t, err := a.cdDestination(ctx, b.dir, args.Target)
	if err != nil {
		return nil, toolError(err)
	}
	run, err := a.planResumeRun(ctx, t, f)
	if err != nil {
		return nil, toolError(err)
	}
	v, err := a.resumeRun(ctx, run, f, nil, nil)
	if err != nil {
		return nil, toolError(err)
	}
	name := ""
	if run.plan.Agent != nil {
		name = run.plan.Agent.Name
	}
	return launchSessionJSON{sessionDocument(v), launchOf(run.launches, name)}, nil
}

func (b *mcpBackend) SyncWorktrees(ctx context.Context, args mcp.SyncArgs) (any, error) {
	var f syncFlags
	var err error
	if f.base, err = value("base", args.Base); err != nil {
		return nil, err
	}
	f.all = mcp.Is(args.All)
	a := b.opApp(args.DryRun)
	results, err := a.syncOp(ctx, b.dir, args.Names, f, nil, nil, nil)
	if err != nil {
		return nil, toolError(err)
	}
	return syncToolJSON{syncDocument(results, a.dryRun), a.dryRun}, nil
}

func (b *mcpBackend) CloseSession(ctx context.Context, args mcp.CloseArgs, remove bool) (any, error) {
	a := b.opApp(nil)
	a.dryRun = !remove
	// The server's own worktree, before any hook: removing it would leave
	// the server in a directory that no longer exists.
	res, _, err := a.resolve(ctx, b.dir, args.Target, modeWorktree)
	if err != nil {
		return nil, toolError(err)
	}
	if own := b.ownWorktree(ctx, a); own != "" && samePath(own, res.Worktree.Path) {
		return nil, &mcp.ToolError{
			Code:    ExitUsage,
			Message: "close_session cannot close the worktree the MCP server runs in: " + res.Worktree.Path,
			Hints:   []string{"close it from another worktree, or with wt remove"},
		}
	}
	plan, err := a.removeOp(ctx, b.dir, args.Target, removeFlags{keepBranch: mcp.Is(args.KeepBranch), stay: true})
	if err != nil {
		return nil, toolError(err)
	}
	return removeToolJSON{removeDocument(plan), a.dryRun}, nil
}

// ownWorktree is the path of the worktree that contains the server's
// directory, "" outside one.
func (b *mcpBackend) ownWorktree(ctx context.Context, a *app) string {
	repo, err := a.loadRepository(ctx, b.dir)
	if err != nil || repo.current == nil {
		return ""
	}
	return repo.current.Path
}

// samePath reports whether x and y are one directory, through symlinks.
func samePath(x, y string) bool {
	clean := func(p string) string {
		p = filepath.Clean(p)
		if real, err := filepath.EvalSymlinks(p); err == nil {
			return real
		}
		return p
	}
	return clean(x) == clean(y)
}
