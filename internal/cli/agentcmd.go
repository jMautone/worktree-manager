package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/jMautone/worktree-manager/internal/integration"
	"github.com/jMautone/worktree-manager/internal/session"
)

const agentLong = `Install the integration of an agent: hooks in the agent's own user
configuration that tell wt when the agent works and when it waits for you.

While the agent works, the marker of its session is 🤖; once it finishes
its turn and waits, it is 💬; when its session closes, the marker is
cleared. "wt list", "wt statusline" and the brief of "wt resume" show it,
and "--json" adds agent_state, with words. A marker set with "wt mark" is
never changed: the agent's state is still recorded.

When a session of claude closes with something left open, its marker
stays: ⏸️ when its last message promised more ("queda pendiente", "next
step would be", TODO...), 💬 when it ended with a question, and ✂️ when
the turn was cut, by an API error (StopFailure, at once) or by closing in
the middle of it. "wt list --full" and the brief show the phrase, and
{loose_end} holds it. The marker goes when the agent works again in the
worktree, or with "wt mark". Only the end of the last message is read,
code left out, and nothing leaves the machine. An integration of claude
installed by an earlier wt lacks StopFailure: "wt doctor" shows it
outdated until "wt agent install claude" runs again.

  claude    ~/.claude/settings.json            SessionStart, UserPromptSubmit,
                                               Stop, StopFailure, SessionEnd
  codex     $CODEX_HOME/hooks.json             SessionStart, UserPromptSubmit,
            (~/.codex/hooks.json)              Stop, SessionEnd
  copilot   $COPILOT_HOME/hooks/wt.json        sessionStart, userPromptSubmitted,
            (~/.copilot/hooks/wt.json)         agentStop, sessionEnd
  gemini    ~/.gemini/settings.json            SessionStart, BeforeAgent,
                                               AfterAgent, SessionEnd
  opencode  ~/.config/opencode/plugins/wt.js   session.created, chat.message,
                                               session.idle

Each hook runs "git-wt agent hook <agent> <event>", by name: git-wt must be
on the PATH the agent sees, as the shell integration already needs ("wt
doctor" checks it). Codex runs new hooks only after you approve them with
/hooks. OpenCode tells no end of its session, so its 💬 stays until the
next prompt or "wt mark <target> --clear".

wt writes only the user's files, never a project's, and only its own
entries: everything else in them is kept, in its order. An agent wt did
not start finds its session by the directory it works in.`

const agentInstallLong = `Install the integration of each agent named: claude, codex, copilot,
gemini or opencode. See "wt agent --help" for the file each one uses.

Installing again replaces the entries of wt and prints "unchanged" when
they were the same. --dry-run prints what would change and writes
nothing; --json prints a wt.integration.v1 document.`

const agentUninstallLong = `Remove the integration of each agent named: the entries of wt from its
file, keeping the rest, or wt's own file for copilot and opencode.`

func (a *app) agentCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "agent",
		Short: "Show in wt list whether each agent works or waits",
		Long:  agentLong,
		Args:  unknownSubcommand,
		RunE: action(func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		}),
	}
	cmd.SuggestionsMinimumDistance = 2
	cmd.AddCommand(a.agentInstallCommand(true), a.agentInstallCommand(false), a.agentHookCommand())
	return cmd
}

func (a *app) agentInstallCommand(install bool) *cobra.Command {
	use, short, long := "install <agent>...", "Install the integration of agents", agentInstallLong
	if !install {
		use, short, long = "uninstall <agent>...", "Remove the integration of agents", agentUninstallLong
	}
	return &cobra.Command{
		Use:   use,
		Short: short,
		Long:  long,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return missingArg(cmd, "agent")
			}
			for _, name := range args {
				if _, ok := integration.Lookup(name); !ok {
					e := usageError(cmd, fmt.Sprintf("no integration for agent %q", name))
					e.Hints = append([]string{"agents with an integration: " + strings.Join(integration.Names(), ", ")}, e.Hints...)
					return e
				}
			}
			return nil
		},
		ValidArgsFunction: func(cmd *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
			var out []string
			for _, n := range integration.Names() {
				if !slices.Contains(args, n) {
					out = append(out, n)
				}
			}
			return out, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: action(func(cmd *cobra.Command, args []string) error {
			return a.agentInstall(install, args)
		}),
	}
}

// integrationResult is one element of wt.integration.v1.
type integrationResult struct {
	Agent  string             `json:"agent"`
	File   *string            `json:"file"`
	Result integration.Result `json:"result"`
}

func (a *app) agentInstall(install bool, names []string) error {
	home := a.home()
	if home == "" {
		return &Error{Code: ExitError, Msg: "cannot find the home directory: HOME is not set"}
	}
	var done []integrationResult
	var hints []string
	var failure error
	seen := map[string]bool{}
	for _, name := range names {
		if seen[name] {
			continue
		}
		seen[name] = true
		in, _ := integration.Lookup(name)
		r, err := a.applyIntegration(in, install, home)
		if err != nil {
			failure = err
			break
		}
		done = append(done, r)
		if install && name == "codex" && r.Result != integration.Unchanged {
			hints = append(hints, "Codex runs new hooks only after you approve them: run /hooks in codex")
		}
	}
	if a.json {
		if failure != nil {
			return failure
		}
		return a.writeJSON(struct {
			Schema       string              `json:"schema"`
			Integrations []integrationResult `json:"integrations"`
		}{"wt.integration.v1", done})
	}
	for _, r := range done {
		fmt.Fprintln(a.env.Stdout, a.integrationLine(r))
	}
	for _, h := range hints {
		fmt.Fprintf(a.env.Stderr, "hint: %s\n", h)
	}
	return failure
}

// integrationLine is the line of one result: "installed claude <file>",
// or with --dry-run "would install claude <file>".
func (a *app) integrationLine(r integrationResult) string {
	if r.Result == integration.NotInstalled {
		return "not installed " + r.Agent
	}
	words := map[integration.Result][2]string{
		integration.Installed: {"installed", "would install"},
		integration.Updated:   {"updated", "would update"},
		integration.Removed:   {"removed", "would remove"},
		integration.Unchanged: {"unchanged", "unchanged"},
	}[r.Result]
	verb := words[0]
	if a.dryRun {
		verb = words[1]
	}
	return fmt.Sprintf("%s %s %s", verb, r.Agent, *r.File)
}

// applyIntegration installs or uninstalls in, unless --dry-run.
func (a *app) applyIntegration(in integration.Integration, install bool, home string) (integrationResult, error) {
	path := in.File(home, a.env.Getenv)
	cur, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		cur, err = nil, nil
	}
	if err != nil {
		return integrationResult{}, &Error{Code: ExitError, Msg: fmt.Sprintf("reading %s: %s", path, pathless(err))}
	}
	var next []byte
	var res integration.Result
	if install {
		next, res, err = integration.Install(in, cur)
	} else {
		next, res, err = integration.Uninstall(in, cur)
	}
	var fe *integration.FileError
	if errors.As(err, &fe) {
		return integrationResult{}, &Error{Code: ExitError, Msg: fmt.Sprintf("cannot edit %s: %s", path, fe.Reason)}
	}
	if err != nil {
		return integrationResult{}, err
	}
	r := integrationResult{Agent: in.Name, File: &path, Result: res}
	if res == integration.NotInstalled {
		r.File = nil
	}
	if a.dryRun || res == integration.Unchanged || res == integration.NotInstalled {
		return r, nil
	}
	if next == nil {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return integrationResult{}, &Error{Code: ExitError, Msg: fmt.Sprintf("deleting %s: %s", path, pathless(err))}
		}
		return r, nil
	}
	if err := writeFileAtomic(path, next); err != nil {
		return integrationResult{}, &Error{Code: ExitError, Msg: fmt.Sprintf("writing %s: %s", path, pathless(err))}
	}
	return r, nil
}

// writeFileAtomic replaces path with data through a temporary file in the
// same directory, creating the directories it needs, so that a reader sees
// the old content or the new one. It keeps the mode of an existing file.
func writeFileAtomic(path string, data []byte) (err error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	mode := fs.FileMode(0o644)
	if fi, err := os.Stat(path); err == nil {
		mode = fi.Mode().Perm()
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".wt-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			os.Remove(tmp.Name())
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), mode); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// agentHookLockWait is how long the hook waits for the record's lock: it
// runs on every turn of the agent and inside the agent's time budget, and a
// lost update is harmless.
const agentHookLockWait = 250 * time.Millisecond

// agentHookTimeout bounds the git calls of the hook.
const agentHookTimeout = 800 * time.Millisecond

// agentHookInput is the part of the JSON of an agent's hook that wt reads.
type agentHookInput struct {
	SessionID  string `json:"session_id"`
	SessionID2 string `json:"sessionId"`
	Cwd        string `json:"cwd"`
	// Message and Error are raw so that a value of another type than
	// string counts as empty instead of failing the whole input.
	Message json.RawMessage `json:"last_assistant_message"`
	Error   json.RawMessage `json:"error"`
}

// stringOf is raw as a JSON string, "" when it is missing, null or of
// another type.
func stringOf(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return ""
	}
	return s
}

func (a *app) agentHookCommand() *cobra.Command {
	return &cobra.Command{
		Use:                "hook <agent> <event>",
		Hidden:             true,
		DisableFlagParsing: true,
		Args:               cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			a.agentHook(cmd.Context(), args)
			return nil
		},
	}
}

// agentHook applies an event of an agent to its session's record. It never
// fails and never writes to stdout or stderr: whatever goes wrong, the
// agent's session goes on and the record is not changed.
func (a *app) agentHook(ctx context.Context, args []string) {
	defer func() { _ = recover() }()
	if len(args) != 2 {
		return
	}
	agent, event := args[0], args[1]
	in, ok := integration.Lookup(agent)
	if !ok {
		return
	}
	if _, ok := in.Events[event]; !ok {
		return
	}
	data, err := io.ReadAll(io.LimitReader(a.env.Stdin, 1<<20))
	if err != nil {
		return
	}
	var input agentHookInput
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&input); err != nil {
		return
	}
	id := input.SessionID
	if id == "" {
		id = input.SessionID2
	}
	st, rid, ok := a.hookSession(ctx, input.Cwd)
	if !ok {
		return
	}
	st.LockWait = agentHookLockWait
	cur, err := st.Load(rid)
	if err != nil {
		return
	}
	now := a.now()
	e := session.Event{Agent: agent, Name: event, ID: id, Message: stringOf(input.Message), Error: stringOf(input.Error)}
	if _, changed := session.AgentEvent(cur, e, now); !changed {
		return
	}
	_, _ = st.Update(rid, func(s session.State) (session.State, error) {
		next, _ := session.AgentEvent(s, e, now)
		return next, nil
	})
}

// hookSession is the store and the record id of the session of a hook: the
// directory WT_SESSION_DIR names, when it is a record directory that
// exists, else the worktree that contains cwd.
func (a *app) hookSession(ctx context.Context, cwd string) (session.Store, string, bool) {
	if dir := a.env.Getenv("WT_SESSION_DIR"); dir != "" && filepath.IsAbs(dir) {
		dir = filepath.Clean(dir)
		sessions := filepath.Dir(dir)
		if filepath.Base(sessions) == "sessions" && filepath.Base(filepath.Dir(sessions)) == "wt" {
			if fi, err := os.Stat(dir); err == nil && fi.IsDir() {
				return session.Store{Common: filepath.Dir(filepath.Dir(sessions)), Now: a.now}, filepath.Base(dir), true
			}
		}
	}
	if cwd == "" || !filepath.IsAbs(cwd) {
		return session.Store{}, "", false
	}
	ctx, cancel := context.WithTimeout(ctx, agentHookTimeout)
	defer cancel()
	out, err := a.git.Run(ctx, cwd, "rev-parse", "--is-inside-work-tree", "--git-dir", "--git-common-dir")
	if err != nil {
		return session.Store{}, "", false
	}
	lines := strings.Split(strings.TrimRight(string(out), "\r\n"), "\n")
	if len(lines) != 3 || strings.TrimSpace(lines[0]) != "true" {
		return session.Store{}, "", false
	}
	abs := func(p string) string {
		p = filepath.FromSlash(strings.TrimSpace(p))
		if !filepath.IsAbs(p) {
			p = filepath.Join(cwd, p)
		}
		p = filepath.Clean(p)
		if real, err := filepath.EvalSymlinks(p); err == nil {
			p = real
		}
		return p
	}
	gitDir, common := abs(lines[1]), abs(lines[2])
	switch {
	case gitDir == common:
		return session.Store{Common: common, Now: a.now}, "main", true
	case filepath.Dir(gitDir) == filepath.Join(common, "worktrees"):
		return session.Store{Common: common, Now: a.now}, filepath.Base(gitDir), true
	}
	return session.Store{}, "", false
}
