package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/spf13/cobra"

	"github.com/jMautone/worktree-manager/internal/config"
	"github.com/jMautone/worktree-manager/internal/git"
	"github.com/jMautone/worktree-manager/internal/hook"
	"github.com/jMautone/worktree-manager/internal/mcp"
	"github.com/jMautone/worktree-manager/internal/process"
	"github.com/jMautone/worktree-manager/internal/session"
	"github.com/jMautone/worktree-manager/internal/worktree"
)

const mcpLong = `Serve the sessions of wt to an agent over MCP, the Model Context Protocol.

"wt mcp serve" is an MCP server over stdin and stdout: the agent's client
starts it and it ends with the client. It works from the directory it starts
in, or from the one -C names: every target is resolved there as wt resolves
it, and @ is the worktree of that directory. Register it once in each agent:

  claude    claude mcp add --scope user wt -- git-wt mcp serve
  codex     codex mcp add wt -- git-wt mcp serve
  copilot   copilot mcp add wt -- git-wt mcp serve
  gemini    gemini mcp add --scope user wt git-wt mcp serve
  opencode  opencode mcp add wt --global -- git-wt mcp serve

wt never writes the configuration of an agent to register it, "wt agent
install" included.

Its tools return the same JSON documents as the commands with --json, and a
tool that fails returns the wt.error.v1 document, whose code is the exit
code of the command. They come in three groups, which the key mcp.tools of
the user configuration (or WT_MCP_TOOLS, separated by commas) selects; read
and sessions by default:

  read      list_repos       wt repos
            list_sessions    wt list, with repo, all_repos and full
            get_session      wt session show <target>
            resume_session   the session, its brief and how to resume it,
                             without opening or moving anything
            list_profiles    wt config list, the profiles only
            list_agents      wt config list, the agents only
            list_launchers   wt config list, the launchers only
  sessions  append_session_note     wt session note <target> <text>
            set_session_status      wt mark, with the source mcp
            update_session_context  replace one section of context.md:
                                    goal, decisions, next_step or links
  orchestration
            create_worktree  wt create <name> --no-cd --no-launch --no-agent
            create_session   wt create <name> --no-cd --in=<launcher>, with
                             agent, profile and prompt, the task the agent
                             starts with
            launch_session   wt resume <target> --in=<launcher>, with agent,
                             profile, prompt and fresh
            sync_worktrees   wt sync, with names, all and base
            close_session    wt remove <target>, never forced: it removes
                             only with confirm: true, and otherwise tells
                             what it would remove

The orchestration tools run hooks as the commands do with --json, with the
output of each blocking hook in its log, and fail with code 8 on a hook of
the repository not approved. create_session and launch_session open only a
terminal, never an editor: the launcher argument's, else the profile's, and
without either they fail with code 2. They take names from the
configuration, never a command line. close_session never closes the
worktree the server runs in. Turn the group on with care: it lets an agent
open terminals and remove worktrees.

With read, the server also offers the context, the journal and the hook
logs of each session as the resources wt://session/{repo}/{name}/context,
.../journal and .../logs/{event}, and the prompt handoff, which hands a
session over to an agent: its brief, its context and its last 20 notes.

The server writes warnings to stderr, its log, and nothing to stdout that
is not a protocol message. It needs no shell integration, and only the
orchestration tools run hooks.`

func (a *app) mcpCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "Serve the sessions to an agent over MCP",
		Long:  mcpLong,
		Args:  unknownSubcommand,
		RunE: action(func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		}),
	}
	cmd.SuggestionsMinimumDistance = 2
	cmd.AddCommand(a.mcpServeCommand())
	return cmd
}

func (a *app) mcpServeCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "serve",
		Short: "Run the MCP server over stdin and stdout",
		Long:  mcpLong,
		Args:  noArgs,
		RunE: action(func(cmd *cobra.Command, args []string) error {
			switch {
			case a.json:
				return usageError(cmd, "wt mcp serve does not take --json: its tools return JSON")
			case a.dryRun:
				return usageError(cmd, "wt mcp serve does not take --dry-run")
			}
			return a.mcpServe(cmd.Context())
		}),
	}
}

// mcpServe runs the MCP server from the working directory until stdin
// ends. The configuration is read first, so that an error stops it before
// it serves.
func (a *app) mcpServe(ctx context.Context) error {
	dir, err := a.workdir()
	if err != nil {
		return err
	}
	repo, _ := a.loadRepository(ctx, dir)
	cfg, err := a.loadConfig(repo.root())
	if err != nil {
		return err
	}
	groups, _ := configValue(cfg, "mcp.tools").([]string)
	// Calls run at once: their warnings must not interleave.
	stderr := &lockedWriter{w: a.env.Stderr}
	b := &mcpBackend{env: a.env, git: a.git, dir: dir}
	b.env.Stderr = stderr
	b.env.Stdout = refusingWriter{}
	// Calls run at once, from dir: none may move the process.
	b.env.Chdir = nil
	srv, err := mcp.New(b, mcp.Options{Version: a.env.Version, Groups: groups, Documents: mcpDocuments})
	if err != nil {
		return err
	}
	if err := mcp.Run(ctx, srv, a.env.Stdin, a.env.Stdout); err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, context.Canceled) {
		return err
	}
	return nil
}

// configValue is the effective value of key in cfg, nil when unknown.
func configValue(cfg *config.Config, key string) any {
	v, _ := cfg.Get(key)
	return v.Value
}

// mcpDocuments are the types of the documents of the tools, from which
// their output schemas are derived.
var mcpDocuments = map[string]any{
	"list_repos":             reposJSON{},
	"list_sessions":          listSessionsJSON{},
	"get_session":            sessionJSON{},
	"resume_session":         resumeSessionJSON{},
	"list_profiles":          configListJSON{},
	"list_agents":            configListJSON{},
	"list_launchers":         configListJSON{},
	"append_session_note":    sessionJSON{},
	"set_session_status":     markJSON{},
	"update_session_context": sessionJSON{},
	"create_worktree":        createToolJSON{},
	"create_session":         createSessionJSON{},
	"launch_session":         launchSessionJSON{},
	"sync_worktrees":         syncToolJSON{},
	"close_session":          removeToolJSON{},
}

// listSessionsJSON is the schema of list_sessions: wt.list.v1 with or
// without --all-repos, whose fields of the repository are optional.
type listSessionsJSON struct {
	Schema     string            `json:"schema"`
	Worktrees  []listSessionJSON `json:"worktrees"`
	Unreadable []unreadableJSON  `json:"unreadable,omitempty"`
}

type listSessionJSON struct {
	worktreeJSON
	Repo     string `json:"repo,omitempty"`
	RepoPath string `json:"repo_path,omitempty"`
}

// resumeSessionJSON is the document of resume_session: wt.session.v1, its
// brief and how to resume it.
type resumeSessionJSON struct {
	sessionJSON
	Brief  string     `json:"brief"`
	Resume resumeJSON `json:"resume"`
}

type resumeJSON struct {
	Command      string  `json:"command"`
	Agent        *string `json:"agent"`
	AgentCommand *string `json:"agent_command"`
}

// refusingWriter is the stdout of the operations the server runs: stdout
// is the protocol's, and an operation never writes to it.
type refusingWriter struct{}

func (refusingWriter) Write([]byte) (int, error) {
	return 0, errors.New("the MCP server's stdout is the protocol's")
}

// lockedWriter writes to w one call at a time.
type lockedWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

// mcpBackend does what the tools, resources and prompt of the MCP server
// do, with the operations of the commands, from dir.
type mcpBackend struct {
	env Env
	git git.Runner
	dir string
}

// app is a run of its own for one call: calls run at once, and an app
// keeps state per run. Warnings go to stderr; stdout refuses writes.
func (b *mcpBackend) app() *app {
	return &app{env: b.env, git: b.git}
}

// toolError is err as the MCP server returns it.
func toolError(err error) error {
	var e *Error
	if errors.As(err, &e) {
		return &mcp.ToolError{Code: e.Code, Message: oneLine(e.Msg), Hints: e.Hints}
	}
	return err
}

func (b *mcpBackend) ListRepos(ctx context.Context) (any, error) {
	res, err := b.app().reposOp(ctx, b.dir)
	if err != nil {
		return nil, toolError(err)
	}
	return res.document(), nil
}

func (b *mcpBackend) ListSessions(ctx context.Context, args mcp.ListArgs) (any, error) {
	a := b.app()
	dir := b.dir
	if args.Repo != "" {
		res, _, err := a.resolve(ctx, dir, args.Repo+":", modeNavigate)
		if err != nil {
			return nil, toolError(err)
		}
		dir = res.Path
	}
	res, err := a.listOp(ctx, dir, args.AllRepos, args.Full)
	if err != nil {
		return nil, toolError(err)
	}
	return res.document(), nil
}

func (b *mcpBackend) GetSession(ctx context.Context, target string) (any, error) {
	v, err := b.app().sessionShowOp(ctx, b.dir, target)
	if err != nil {
		return nil, toolError(err)
	}
	return sessionDocument(v), nil
}

func (b *mcpBackend) ResumeSession(ctx context.Context, args mcp.ResumeArgs) (any, error) {
	a := b.app()
	r, err := a.resumeOp(ctx, b.dir, args.Target, resumeFlags{agent: args.Agent, fresh: args.Fresh})
	if err != nil {
		return nil, toolError(err)
	}
	doc := resumeSessionJSON{
		sessionJSON: sessionDocument(r.v),
		Brief:       briefOf(r.v, a.now(), true).render(),
		Resume:      resumeJSON{Command: process.ArgvLine(a.env.GOOS, []string{"wt", "resume", r.v.title})},
	}
	if r.plan.Agent != nil {
		doc.Resume.Agent = nullable(r.plan.Agent.Name)
		doc.Resume.AgentCommand = nullable(r.line)
	}
	return doc, nil
}

func (b *mcpBackend) ConfigTable(ctx context.Context, table string) (any, error) {
	doc, err := b.app().configTableOp(ctx, b.dir, table)
	if err != nil {
		return nil, toolError(err)
	}
	return doc, nil
}

func (b *mcpBackend) AppendNote(ctx context.Context, args mcp.NoteArgs) (any, error) {
	a := b.app()
	t, err := a.noteOp(ctx, b.dir, args.Target, args.Text, false)
	if err != nil {
		return nil, toolError(err)
	}
	return b.memoryDocument(ctx, a, t)
}

func (b *mcpBackend) SetStatus(ctx context.Context, args mcp.StatusArgs) (any, error) {
	op := session.MarkOp{Clear: args.Clear}
	if args.Text != nil {
		parsed, err := session.ParseMark(args.Target, *args.Text, true, false)
		if err != nil {
			return nil, toolError(stateError(err))
		}
		op = parsed
	}
	op.Source = session.SourceMCP
	res, err := b.app().markOp(ctx, b.dir, args.Target, op, false)
	if err != nil {
		return nil, toolError(err)
	}
	return res.document(), nil
}

func (b *mcpBackend) UpdateContext(ctx context.Context, args mcp.ContextArgs) (any, error) {
	a := b.app()
	t, err := a.contextOp(ctx, b.dir, args.Target, args.Section, args.Text)
	if err != nil {
		return nil, toolError(err)
	}
	return b.memoryDocument(ctx, a, t)
}

// memoryDocument is the wt.session.v1 document of t after a change to its
// memory.
func (b *mcpBackend) memoryDocument(ctx context.Context, a *app, t memoryTarget) (any, error) {
	v, err := a.memorySession(ctx, t)
	if err != nil {
		return nil, toolError(err)
	}
	return sessionDocument(v), nil
}

// logEvents are the events whose log a resource reads: every hook event,
// whose blocking ones have a log when they ran with --json or from a tool,
// and the launch of a launcher.
func logEvents() []string {
	events := make([]string, 0, len(hook.Events)+1)
	for _, e := range hook.Events {
		events = append(events, string(e))
	}
	return append(events, "launch")
}

func (b *mcpBackend) Resources(ctx context.Context) ([]mcp.Resource, error) {
	a := b.app()
	repo, err := a.loadRepository(ctx, b.dir)
	if err != nil || repo.main() == nil {
		// Outside a repository there is no session to list.
		return nil, nil
	}
	st, err := a.stateStore(ctx, b.dir)
	if err != nil {
		return nil, nil
	}
	ws := slices.Clone(repo.worktrees)
	if a.assignIDs(st, ws) != nil {
		return nil, nil
	}
	name := filepath.Base(repo.main().Path)
	var out []mcp.Resource
	for _, w := range ws {
		if w.ID == "" || w.Bare {
			continue
		}
		if exists(st.ContextPath(w.ID)) {
			out = append(out, mcp.Resource{Repo: name, Name: w.Name, Kind: mcp.KindContext})
		}
		if exists(st.JournalPath(w.ID)) {
			out = append(out, mcp.Resource{Repo: name, Name: w.Name, Kind: mcp.KindJournal})
		}
		for _, e := range logEvents() {
			if exists(logPath(st.Common, w.Name, e, a.env.GOOS)) {
				out = append(out, mcp.Resource{Repo: name, Name: w.Name, Kind: mcp.KindLogs, Event: e})
			}
		}
	}
	return out, nil
}

// logPath is the log of the event e (a hook's, or launch) of the worktree
// named name, in the repository whose common git directory is common.
func logPath(common, name, e, goos string) string {
	return hook.LogPath(common, name, hook.Event(e), goos)
}

func exists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// resourceTarget is the target of the session of r: its name in the
// repository of the server's directory when r names that repository,
// else <repo>:<name>.
func (b *mcpBackend) resourceTarget(ctx context.Context, a *app, r mcp.Resource) string {
	if repo, err := a.loadRepository(ctx, b.dir); err == nil && repo.main() != nil && filepath.Base(repo.main().Path) == r.Repo {
		return r.Name
	}
	return r.Repo + ":" + r.Name
}

func (b *mcpBackend) ReadResource(ctx context.Context, r mcp.Resource) (string, bool, error) {
	if r.Kind == mcp.KindLogs && !slices.Contains(logEvents(), r.Event) {
		return "", false, nil
	}
	a := b.app()
	res, _, err := a.resolve(ctx, b.dir, b.resourceTarget(ctx, a, r), modeWorktree)
	if err != nil || res.Worktree.Name != r.Name {
		return "", false, nil
	}
	st, err := a.stateStore(ctx, res.GitDir)
	if err != nil {
		return "", false, nil
	}
	ws := []worktree.Worktree{*res.Worktree}
	if a.assignIDs(st, ws) != nil || ws[0].ID == "" {
		return "", false, nil
	}
	var path string
	switch r.Kind {
	case mcp.KindContext:
		path = st.ContextPath(ws[0].ID)
	case mcp.KindJournal:
		path = st.JournalPath(ws[0].ID)
	default:
		path = logPath(st.Common, ws[0].Name, r.Event, a.env.GOOS)
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return string(data), true, nil
}

func (b *mcpBackend) Handoff(ctx context.Context, target string) (mcp.Handoff, error) {
	a := b.app()
	v, err := a.sessionShowOp(ctx, b.dir, target)
	if err != nil {
		var e *Error
		if errors.As(err, &e) {
			return mcp.Handoff{}, errors.New(oneLine(e.Msg))
		}
		return mcp.Handoff{}, err
	}
	h := mcp.Handoff{Title: v.title, Brief: briefOf(v, a.now(), true).render()}
	if v.w.ID != "" {
		if c, ok, err := v.store.ReadContext(v.w.ID); err == nil {
			h.Context, h.HasContext = c, ok
		}
		if data, err := os.ReadFile(v.store.JournalPath(v.w.ID)); err == nil {
			h.Journal = string(data)
		}
	}
	return h, nil
}
