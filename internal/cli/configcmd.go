package cli

import (
	"bytes"
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/jMautone/worktree-manager/internal/config"
)

func (a *app) configCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Inspect the configuration",
		Long: `Inspect the configuration.

Values come from, lowest to highest precedence: defaults, the user file,
the repository's .wt.toml (allowlisted keys only), the session's profile
and WT_<KEY> environment variables. Edit the files by hand; "wt config path" shows where they are.

Hooks are commands wt runs around "wt create", "wt cd", "wt remove",
"wt merge" and "wt step".
The user file sets them, with no environment variable, in the table
[hooks], with a list of commands per event:

  [hooks]
  post-create = ['cp "{repo_path}/.env" .env', "npm ci"]
  post-remove = ["docker rm -f {repo}-{name|sanitize}-db"]

The events are pre-create, post-create, pre-cd, post-cd, pre-remove,
post-remove, pre-merge, post-merge, pre-commit and post-commit. The
commands of an event run in order, with sh -c on macOS and Linux and with
cmd.exe on Windows, and the first that fails stops the rest. wt waits for
pre-create, post-create, pre-cd, pre-remove, pre-merge and pre-commit,
which run in the terminal; post-cd, post-remove, post-merge and
post-commit run in the background, with their output in a log.

A command is a template, like worktree_path, with {repo}, {repo_parent},
{repo_path}, {name} (the worktree's NAME, as in "wt list"), {branch},
{path}, {base} in the events of create, {target} in those of merge, and
{context_file} (the path of the session's context.md, which may not exist
yet) in every event but pre-create, and the worktree's state: {marker},
{loose_end} (the phrase of what an agent's session left open, see "wt
agent --help") and {var.<key>}. Values are inserted as they are: write the quotes a path with spaces needs. {{ and }} write a literal
{ and }, as in awk '{{print $1}}'.

Every template takes the filters sanitize (a valid directory name),
lower, hash_port (a port from 10000 to 19999, the same for the same text
on every OS) and codename(n) (n words, 2 by default, from 1 to 8, as
pink-gorilla), applied left to right: {branch|sanitize|lower}.

A repository's .wt.toml may have a [hooks] table too. Its commands run
after the user's of the same event, and only once approved with
"wt hook approve"; "wt config get" and "wt config list" show only the
user's, and "wt hook list" shows both.

Agents are what "wt create --agent" runs. Each is a table [agents.<name>]
of the user file, with no environment variable:

  agent = "claude"          # the default agent, for --agent without a name

  [agents.claude]
  command = ["claude"]                # the program and its arguments
  resume  = ["claude", "--continue"]  # how it resumes its last conversation
  env     = { EDITOR = "code --wait" }  # variables added to its environment
  detect  = ["claude", "--version"]   # what "wt doctor" runs to check it
  context = ["--append-system-prompt-file", "{context_file}"]
                                      # added when the session has a context
  prompt  = ["{prompt}"]              # added to start it with a task

command is required; resume, env, detect, context and prompt are optional.
Each element of command, resume, context and prompt is one argument, and a
template with the variables of the hooks of create; detect is run as
written, with no template. context is appended to command or resume only
when the session has a context.md ("wt session edit"); only the claude
preset sets it. prompt is appended, after context, only to command, when
"wt create --prompt" or "wt resume --prompt" gives a task, which is
{prompt}, a variable of prompt only; every preset sets it. An agent also gets WT_SESSION, WT_SESSION_DIR and WT_CONTEXT_FILE in
its environment. resume may also use {agent_state.resume_ref}, the id of
the agent's conversation that its hooks recorded ("wt agent install"), as
in resume = ["claude", "--resume", "{agent_state.resume_ref}"]; a session
without one starts a new conversation with command. A <name> is lowercase
letters, digits and -, starting with a letter. wt defines claude, codex, copilot, gemini and opencode as presets:
a table [agents.claude] replaces only the fields it sets. A repository's
.wt.toml may set neither agent nor agents.

Launchers are where "--in" and "--editor" open a worktree. Each is a
table [launchers.<name>] of the user file, with exactly one of:

  [launchers.code]
  command = ["code", "{path}"]       # a program, started and not waited for

  [launchers.kitty]
  command = ["kitty", "--directory", "{path}", "--title", "{title}", "{argv}"]

  [launchers.tmux]
  plugin = "tmux"                     # runs wt-launch-tmux from PATH

  [launchers.mine]
  preset = "warp"                     # a preset of wt

Each element of command is one argument, and a template with the variables
of the hooks of cd and {title}, <repo>:<name>. An element that is only
{argv} becomes the session's argv, one argument per word: a launcher whose
command has it is a terminal, for --in, and one without it an editor, for
--editor. A command's output goes to the repository's
.git/wt/logs/<name>/launch.log. A plugin is a terminal and an editor: it
gets a wt.launch.v1 JSON document on its standard input, and wt waits for
it. wt defines the presets terminal (macOS), warp (macOS, Windows) and
pwsh (Windows), which are terminals; a table of the same name replaces a
preset whole. A repository's .wt.toml may not define launchers.

Profiles name an agent, a terminal and an editor for a kind of work. Each
is a table [profiles.<name>] of the user file, with no environment
variable, and every field is optional:

  default_profile = "work"  # the profile of a session that records none

  [profiles.bugfix]
  agent    = "claude"       # an agent of [agents.<name>]
  terminal = "warp"         # a terminal of [launchers.<name>], as --in
  editor   = "code"         # an editor of [launchers.<name>], as --editor

  [profiles.bugfix.hooks]
  post-create = ["npm ci"]  # runs after the user's and the repository's

"wt create --profile" and "wt resume --profile" pick one and record it in
the session; a session without one follows default_profile (or
WT_DEFAULT_PROFILE). The commands that act on a session (create, resume,
cd, remove, merge, step and session) apply its profile as a layer: its
agent beats the user file and the repository's, and loses to WT_AGENT.
--no-launch opens neither its terminal nor its editor. terminal and editor
belong in a profile, not at the root. "wt config list --profile <name>"
and "wt config get <key> --profile <name>" show the values with that
profile. A repository's .wt.toml may set neither profiles nor
default_profile.

Aliases are commands of your own: "wt dev" runs the alias dev. They are
the table [aliases] of the user file, with no environment variable:

  [aliases]
  dev = "npm run dev -- --port {branch|hash_port}"
  up  = "docker compose -p {repo}-{name|sanitize} up {args}"

An alias is a command line, run like -x by sh -c on macOS and Linux and
by cmd.exe on Windows, in the current directory, and wt exits with its
exit code. It is a template with the variables of the hooks of every
event ({repo}, {name}, {branch}, {path}, {marker}, {loose_end},
{var.<key>}, ...) of
the worktree you are in, and {args}: the arguments after its name, each
quoted as one argument. Without {args}, they are appended. A name is
lowercase letters, digits and -; one that is a command of wt never runs.
A repository's .wt.toml may not set aliases.

When "wt remove", "wt merge" or "wt prune" end a worktree, its session
record ("wt mark", "wt var", its agent and times) moves to the repository's
.git/wt/archive. To delete it instead, set in the user file:

  [session]
  archive = false           # or WT_SESSION_ARCHIVE=false

"wt mcp serve" exposes the groups of tools in mcp.tools, both by default
(see "wt mcp --help"). Only the user file sets it, or WT_MCP_TOOLS,
separated by commas:

  [mcp]
  tools = ["read"]          # or WT_MCP_TOOLS=read: no tool that writes`,
		Args: unknownSubcommand,
		RunE: action(func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		}),
	}
	cmd.SuggestionsMinimumDistance = 2
	cmd.AddCommand(a.configPathCommand(), a.configListCommand(), a.configGetCommand())
	return cmd
}

// repoRootForConfig is the root whose .wt.toml applies, or "" outside any
// worktree.
func (a *app) repoRootForConfig(ctx context.Context) (string, error) {
	dir, err := a.workdir()
	if err != nil {
		return "", err
	}
	return a.configRoot(ctx, dir)
}

// configRoot is repoRootForConfig for the directory dir.
func (a *app) configRoot(ctx context.Context, dir string) (string, error) {
	repo, err := a.optionalRepository(ctx, dir)
	if err != nil {
		return "", err
	}
	return repo.root(), nil
}

type configFileJSON struct {
	Path   string `json:"path"`
	Exists bool   `json:"exists"`
}

func (a *app) configPathCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "path",
		Short: "Show where the configuration files are",
		Args:  noArgs,
		// Does not parse the files: it must work when they are broken.
		RunE: action(func(cmd *cobra.Command, args []string) error {
			root, err := a.repoRootForConfig(cmd.Context())
			if err != nil {
				return err
			}
			userPath, err := a.userFile()
			if err != nil {
				return err
			}
			user := configFileJSON{Path: userPath, Exists: fileExists(userPath)}
			approvalsPath, err := a.approvalsFile()
			if err != nil {
				return err
			}
			approvals := configFileJSON{Path: approvalsPath, Exists: fileExists(approvalsPath)}
			var repo *configFileJSON
			if root != "" {
				p := filepath.Join(root, config.RepoFileName)
				repo = &configFileJSON{Path: p, Exists: fileExists(p)}
			}
			if a.json {
				return a.writeJSON(struct {
					Schema    string          `json:"schema"`
					User      configFileJSON  `json:"user"`
					Repo      *configFileJSON `json:"repo"`
					Approvals configFileJSON  `json:"approvals"`
				}{"wt.config.path.v1", user, repo, approvals})
			}
			var buf bytes.Buffer
			fmt.Fprintf(&buf, "user: %s (%s)\n", user.Path, existence(user.Exists))
			if repo != nil {
				fmt.Fprintf(&buf, "repo: %s (%s)\n", repo.Path, existence(repo.Exists))
			} else {
				fmt.Fprintln(&buf, "repo: none (not inside a worktree)")
			}
			fmt.Fprintf(&buf, "approvals: %s (%s)\n", approvals.Path, existence(approvals.Exists))
			_, err = a.env.Stdout.Write(buf.Bytes())
			return err
		}),
	}
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func existence(exists bool) string {
	if exists {
		return "exists"
	}
	return "not found"
}

// configValueJSON is one key in wt.config.list.v1 and wt.config.get.v1.
// configListJSON is the wt.config.list.v1 document.
type configListJSON struct {
	Schema string            `json:"schema"`
	Keys   []configValueJSON `json:"keys"`
}

func configListDocument(values []config.Value) configListJSON {
	keys := make([]configValueJSON, 0, len(values))
	for _, v := range values {
		keys = append(keys, configValueJSON{v.Key, v.Value, string(v.Source)})
	}
	return configListJSON{"wt.config.list.v1", keys}
}

// tableDefaults are the keys that name the entry of a named table used by
// default, which configTableOp puts before the table's keys.
var tableDefaults = map[string]string{"agents": "agent", "profiles": "default_profile"}

// configTableValues are the values of the named table table, in their
// order, after the key of its default entry, if it has one.
func configTableValues(values []config.Value, table string) []config.Value {
	var out []config.Value
	if def, ok := tableDefaults[table]; ok {
		for _, v := range values {
			if v.Key == def {
				out = append(out, v)
			}
		}
	}
	for _, v := range values {
		if strings.HasPrefix(v.Key, table+".") {
			out = append(out, v)
		}
	}
	return out
}

// configTableOp is wt config list in dir with only the keys of the named
// table table (agents, launchers or profiles), as list_agents,
// list_launchers and list_profiles return it.
func (a *app) configTableOp(ctx context.Context, dir, table string) (configListJSON, error) {
	root, err := a.configRoot(ctx, dir)
	if err != nil {
		return configListJSON{}, err
	}
	cfg, err := a.loadConfig(root)
	if err != nil {
		return configListJSON{}, err
	}
	return configListDocument(configTableValues(cfg.Values, table)), nil
}

type configValueJSON struct {
	Key    string `json:"key"`
	Value  any    `json:"value"`
	Source string `json:"source"`
}

// configWithProfile is the configuration of wt config list and get: with
// the layer of the profile name, when given.
func (a *app) configWithProfile(root, name string) (*config.Config, error) {
	cfg, err := a.loadConfig(root)
	if err != nil || name == "" {
		return cfg, err
	}
	p, err := a.selectProfile(cfg, name)
	if err != nil {
		return nil, err
	}
	return withProfile(cfg, p)
}

// profileFlag adds --profile to a command of wt config.
func (a *app) profileFlag(cmd *cobra.Command, name *string) {
	cmd.Flags().StringVar(name, "profile", "", "resolve as a session of the profile `profile` would")
	_ = cmd.RegisterFlagCompletionFunc("profile", a.completeProfiles)
}

func (a *app) configListCommand() *cobra.Command {
	var prof string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List every key with its effective value and where it comes from",
		Args:  noArgs,
		RunE: action(func(cmd *cobra.Command, args []string) error {
			root, err := a.repoRootForConfig(cmd.Context())
			if err != nil {
				return err
			}
			cfg, err := a.configWithProfile(root, prof)
			if err != nil {
				return err
			}
			if a.json {
				return a.writeJSON(configListDocument(cfg.Values))
			}
			rows := [][]cell{{
				{text: "KEY", style: styleBold},
				{text: "VALUE", style: styleBold},
				{text: "SOURCE", style: styleBold},
			}}
			for _, v := range cfg.Values {
				rows = append(rows, []cell{{text: v.Key}, {text: displayValue(v.Value)}, {text: string(v.Source), style: styleDim}})
			}
			var buf bytes.Buffer
			if err := renderTable(&buf, rows, a.color()); err != nil {
				return err
			}
			_, err = a.env.Stdout.Write(buf.Bytes())
			return err
		}),
	}
	a.profileFlag(cmd, &prof)
	return cmd
}

// displayValue shows a value in the `config list` table, where an empty
// string would otherwise be an invisible blank. A list is shown as a TOML
// array and a table of strings as a TOML inline table with its keys sorted,
// as they are written in the file.
func displayValue(v any) string {
	if hooks, ok := v.(config.HookTable); ok {
		if len(hooks) == 0 {
			return "{}"
		}
		entries := make([]string, 0, len(hooks))
		for _, e := range hooks.Events() {
			entries = append(entries, tomlKey(string(e))+" = "+displayValue(hooks[string(e)]))
		}
		return "{ " + strings.Join(entries, ", ") + " }"
	}
	if table, ok := v.(map[string]string); ok {
		if len(table) == 0 {
			return "{}"
		}
		entries := make([]string, 0, len(table))
		for _, k := range slices.Sorted(maps.Keys(table)) {
			entries = append(entries, tomlKey(k)+" = "+strconv.Quote(table[k]))
		}
		return "{ " + strings.Join(entries, ", ") + " }"
	}
	if list, ok := v.([]string); ok {
		quoted := make([]string, len(list))
		for i, e := range list {
			quoted[i] = strconv.Quote(e)
		}
		return "[" + strings.Join(quoted, ", ") + "]"
	}
	s := fmt.Sprint(v)
	if s == "" {
		return `""`
	}
	return s
}

// tomlKey writes k as a TOML key: bare when it can be, quoted otherwise.
func tomlKey(k string) string {
	if k != "" && strings.Trim(k, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_-") == "" {
		return k
	}
	return strconv.Quote(k)
}

func (a *app) configGetCommand() *cobra.Command {
	var prof string
	cmd := &cobra.Command{
		Use:   "get <key>",
		Short: "Print the effective value of a key",
		Args:  exactArgs("key"),
		RunE: action(func(cmd *cobra.Command, args []string) error {
			reg := config.Keys(a.env.GOOS)
			table, _, field, isField := reg.SplitField(args[0])
			if isField {
				_, isField = reg.Field(table, field)
			}
			if _, ok := reg.Lookup(args[0]); !ok && !isField {
				return &Error{
					Code:  ExitUsage,
					Msg:   fmt.Sprintf("unknown configuration key %q", args[0]),
					Hints: []string{"known keys: " + strings.Join(reg.Names(), ", ")},
				}
			}
			root, err := a.repoRootForConfig(cmd.Context())
			if err != nil {
				return err
			}
			cfg, err := a.configWithProfile(root, prof)
			if err != nil {
				return err
			}
			if _, ok := cfg.Get(args[0]); !ok {
				// A field of an entry that no preset and no file defines.
				return &Error{
					Code:  ExitUsage,
					Msg:   fmt.Sprintf("unknown configuration key %q", args[0]),
					Hints: []string{fmt.Sprintf("entries of [%s]: %s", table, strings.Join(cfg.Entries(table), ", "))},
				}
			}
			v, _ := cfg.Get(args[0])
			if a.json {
				return a.writeJSON(struct {
					Schema string `json:"schema"`
					configValueJSON
				}{"wt.config.get.v1", configValueJSON{v.Key, v.Value, string(v.Source)}})
			}
			// A list prints one element per line, and a table one
			// <key>=<value> per line by key, and nothing when empty, so that
			// a script can read it line by line.
			if hooks, ok := v.Value.(config.HookTable); ok {
				var buf bytes.Buffer
				for _, e := range hooks.Events() {
					for _, c := range hooks[string(e)] {
						fmt.Fprintf(&buf, "%s=%s\n", e, c)
					}
				}
				_, err = a.env.Stdout.Write(buf.Bytes())
				return err
			}
			if table, ok := v.Value.(map[string]string); ok {
				var buf bytes.Buffer
				for _, k := range slices.Sorted(maps.Keys(table)) {
					fmt.Fprintf(&buf, "%s=%s\n", k, table[k])
				}
				_, err = a.env.Stdout.Write(buf.Bytes())
				return err
			}
			if list, ok := v.Value.([]string); ok {
				var buf bytes.Buffer
				for _, e := range list {
					fmt.Fprintln(&buf, e)
				}
				_, err = a.env.Stdout.Write(buf.Bytes())
				return err
			}
			_, err = fmt.Fprintln(a.env.Stdout, v.Value)
			return err
		}),
	}
	a.profileFlag(cmd, &prof)
	return cmd
}
