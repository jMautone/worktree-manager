# config-layers Specification

## Purpose

Defines where `wt` reads its configuration from on each operating system, how values from defaults, the user file, the repository file and the environment combine, which keys a repository is allowed to set, and how the effective configuration can be inspected.

## Requirements

### Requirement: Configuration keys
`wt` SHALL recognise exactly the following keys, each with a type and a default:

| Key | Type | Default | Allowed in repository file |
|---|---|---|---|
| `default_base` | string | `""` (empty: the repository's default branch, see the `git-worktrees` capability) | yes |
| `worktree_path` | path template (see the `path-templates` capability) | `{repo_parent}/{repo}.worktrees/{name\|sanitize}` | yes |
| `branch_prefix` | string | `""` | yes |
| `fetch_before_create` | boolean | `true` | yes |
| `create_cd` | boolean | `true` | no |
| `repos_root` | list of paths (see "List values") | `[]` (empty: no roots, see the `workspace-discovery` capability) | no |
| `repos_depth` | integer from 1 to 3 (see "Integer values") | `1` | no |
| `agent` | string: the name of an agent (see the `agents` capability, "Default agent") | `""` (empty: no default agent) | no |
| `default_profile` | string: the name of a profile (see the `profiles` capability, "Default profile") | `""` (empty: no default profile) | no |
| `hooks.pre-create` | list of commands (see "Hook commands") | `[]` | no |
| `hooks.post-create` | list of commands | `[]` | no |
| `hooks.pre-cd` | list of commands | `[]` | no |
| `hooks.post-cd` | list of commands | `[]` | no |
| `hooks.pre-remove` | list of commands | `[]` | no |
| `hooks.post-remove` | list of commands | `[]` | no |
| `hooks.pre-merge` | list of commands | `[]` | no |
| `hooks.post-merge` | list of commands | `[]` | no |
| `hooks.pre-commit` | list of commands | `[]` | no |
| `hooks.post-commit` | list of commands | `[]` | no |
| `agents.<name>.command` | list of arguments (see the `agents` capability) | the preset's, for a preset (see "Named tables") | no |
| `agents.<name>.resume` | list of arguments | the preset's, for a preset; otherwise `[]` | no |
| `agents.<name>.env` | table of strings (see "Table values") | `{}` | no |
| `agents.<name>.context` | list of arguments (see the `agents` capability, "Agent definitions") | the preset's, for a preset; otherwise `[]` | no |
| `agents.<name>.detect` | list of arguments (see the `agents` capability, "Agent definitions") | the preset's, for a preset; otherwise `[]` | no |
| `launchers.<name>.preset` | string: the name of a preset (see the `launchers` capability) | the preset's name, for a default entry; otherwise `""` | no |
| `launchers.<name>.command` | list of arguments (see the `launchers` capability) | `[]` | no |
| `launchers.<name>.plugin` | string: the `<x>` of a program `wt-launch-<x>` | `""` | no |
| `profiles.<name>.agent` | string: the name of an agent (see the `profiles` capability) | `""` (empty: not declared) | no |
| `profiles.<name>.terminal` | string: the name of a launcher | `""` | no |
| `profiles.<name>.editor` | string: the name of a launcher | `""` | no |
| `profiles.<name>.hooks` | table of command lists, by hook event (see "Table values") | `{}` | no |
| `session.archive` | boolean: whether a session's record is archived, rather than deleted, when its worktree stops existing (see the `branch-state` capability, "Archiving a record") | `true` | no |
| `aliases` | table of strings (see "Table values"): the name and command line of each alias (see the `aliases-plugins` capability, "Alias definitions") | `{}` | no |
| `mcp.tools` | list of the groups of tools of the MCP server (see the `mcp-server` capability, "Tool groups") | `["read", "sessions"]` | no |

Keys added by later changes SHALL declare the same four properties. The keys `agents.<name>.<field>` exist for each agent `<name>` that a preset or the user file defines, the keys `launchers.<name>.<field>` for each launcher `<name>` that a default entry of the operating system or the user file defines, and the keys `profiles.<name>.<field>` for each profile `<name>` that the user file defines (see "Named tables"). A key whose name contains a `.` SHALL be written in a configuration file as a key of the TOML table named by the part before the `.`: `hooks.post-create` is the key `post-create` of the table `[hooks]`. In a configuration file, a value SHALL have the TOML type of its key: a boolean key takes `true` or `false`, not a string; a list key takes an array of strings, not a single string; an integer key takes an integer, not a string or a float.

#### Scenario: Groups of the MCP server
- **WHEN** no configuration sets `mcp.tools` and the user runs `wt config get mcp.tools`
- **THEN** stdout is `read` and `sessions`, each on its own line

#### Scenario: Defaults with no configuration files
- **WHEN** no user or repository configuration file exists and no `WT_*` variable is set
- **THEN** `wt config get worktree_path` prints `{repo_parent}/{repo}.worktrees/{name|sanitize}`
- **AND** `wt config get create_cd` prints `true`
- **AND** `wt config get repos_depth` prints `1`
- **AND** `wt config get repos_root` prints nothing
- **AND** `wt config get hooks.post-create` prints nothing
- **AND** `wt config get agent` prints an empty line

#### Scenario: String for a boolean key
- **WHEN** the user file contains `create_cd = "false"`
- **THEN** `wt config list` fails with exit code 1
- **AND** stderr names `create_cd` and the file

#### Scenario: Repository sets create_cd
- **WHEN** `.wt.toml` at the worktree root contains `create_cd = false`
- **THEN** stderr contains a warning naming `create_cd` and `.wt.toml`
- **AND** `wt config get create_cd` prints `true`

#### Scenario: String for a list key
- **WHEN** the user file contains `repos_root = "~/GIT"`
- **THEN** `wt config list` fails with exit code 1
- **AND** stderr names `repos_root` and the file
- **AND** stderr shows the value written as an array, `["~/GIT"]`

#### Scenario: Repository sets repos_root
- **WHEN** the user file contains `repos_root = ["~/GIT"]` and `.wt.toml` at the worktree root contains `repos_root = ["/tmp"]`
- **THEN** stderr contains a warning naming `repos_root` and `.wt.toml`
- **AND** `wt config get repos_root` prints `~/GIT`

#### Scenario: Key of a table
- **WHEN** the user file contains the table `[hooks]` with `post-create = ["npm ci"]`
- **THEN** `wt config get hooks.post-create` prints `npm ci`
- **AND** `wt config list` shows `hooks.post-create` with source `user`

#### Scenario: Session archive
- **WHEN** the user file contains the table `[session]` with `archive = false`
- **THEN** `wt config get session.archive` prints `false`
- **AND** `wt config list` shows `session.archive` with source `user`

#### Scenario: Repository sets session.archive
- **WHEN** `.wt.toml` at the worktree root contains the table `[session]` with `archive = false`
- **THEN** stderr contains a warning naming `session.archive` and `.wt.toml`
- **AND** `wt config get session.archive` prints `true`

#### Scenario: Key of a launcher
- **WHEN** the user file contains `[launchers.code]` with `command = ["code", "{path}"]`
- **THEN** `wt config get launchers.code.command` prints `code` and `{path}`, each on its own line
- **AND** `wt config list` shows `launchers.code.command` with source `user`

#### Scenario: Key of a profile
- **WHEN** the user file contains `[profiles.bugfix]` with `terminal = "warp"`
- **THEN** `wt config get profiles.bugfix.terminal` prints `warp`
- **AND** `wt config list` shows `profiles.bugfix.terminal` with source `user` and `default_profile` with source `default`

#### Scenario: Detect of a preset
- **WHEN** no configuration file exists
- **THEN** `wt config get agents.claude.detect` prints `claude` and `--version`, each on its own line
- **AND** `wt config list` shows `agents.claude.detect` with source `default`

#### Scenario: Aliases
- **WHEN** the user file contains the table `[aliases]` with `up = "docker compose up"` and `dev = "npm run dev"`
- **THEN** `wt config get aliases` prints `dev=npm run dev` and `up=docker compose up`, each on its own line, in that order
- **AND** `wt config list` shows `aliases` with value `{ dev = "npm run dev", up = "docker compose up" }` and source `user`

#### Scenario: Repository sets aliases
- **WHEN** `.wt.toml` at the worktree root contains the table `[aliases]` with `x = "echo x"`
- **THEN** stderr contains a warning naming `aliases` and `.wt.toml`
- **AND** `wt config get aliases` prints nothing

### Requirement: User configuration file location
The user configuration file SHALL be:
- on macOS and Linux: `$XDG_CONFIG_HOME/wt/config.toml` when `XDG_CONFIG_HOME` is set to an absolute path, otherwise `~/.config/wt/config.toml`;
- on Windows: `%APPDATA%\wt\config.toml`.

When the `WT_CONFIG` environment variable is set to a non-empty value, it SHALL replace that path on every OS. A missing user file SHALL NOT be an error.

#### Scenario: Default location on macOS
- **WHEN** `XDG_CONFIG_HOME` and `WT_CONFIG` are unset on macOS
- **THEN** `wt config path` reports the user file as `~/.config/wt/config.toml` expanded to the home directory

#### Scenario: XDG override on macOS or Linux
- **WHEN** `XDG_CONFIG_HOME=/tmp/cfg` on macOS or Linux
- **THEN** the user file is `/tmp/cfg/wt/config.toml`

#### Scenario: Default location on Windows
- **WHEN** `WT_CONFIG` is unset on Windows and `APPDATA` is `C:\Users\me\AppData\Roaming`
- **THEN** the user file is `C:\Users\me\AppData\Roaming\wt\config.toml`

#### Scenario: Explicit override
- **WHEN** `WT_CONFIG=/some/where/wt.toml`
- **THEN** that file is read as the user file on every OS

### Requirement: Repository configuration file
When the working directory is inside a worktree, the file `.wt.toml` at the root of that worktree SHALL be read as the repository layer. Outside any worktree there SHALL be no repository layer. A command that operates on a repository other than the one associated with the working directory, because its target is a qualified target or a worktree of another repository (see the `cross-repo-resolution` capability), SHALL instead read as the repository layer the `.wt.toml` at the root of that repository's main worktree, and none when that repository is bare. The `wt config` commands SHALL always use the repository layer of the working directory. Keys not allowed in the repository file SHALL be ignored with a warning naming the key and the file, because the repository file comes from a possibly untrusted clone; since `repos_root` is one of them, the roots are always those of the user file and the environment.

#### Scenario: Repository sets an allowed key
- **WHEN** `.wt.toml` at the worktree root contains `default_base = "origin/develop"`
- **THEN** `wt config get default_base` prints `origin/develop`

#### Scenario: Repository sets a key it may not set
- **WHEN** `.wt.toml` sets a known key that is not allowed in repository files
- **THEN** the key is ignored
- **AND** stderr contains a warning naming the key and `.wt.toml`
- **AND** the exit code is unaffected

#### Scenario: File of the other repository
- **WHEN** the shell is inside `<root>/web`, whose `.wt.toml` contains `default_base = "trunk"`, the main worktree of `<root>/api` has a `.wt.toml` containing `default_base = "develop"`, `api` has the branch `develop`, and the user runs `wt create api:feat --dry-run`
- **THEN** stdout contains `on new branch feat from develop`

#### Scenario: Other repository without a file
- **WHEN** the shell is inside `<root>/web`, whose `.wt.toml` contains `branch_prefix = "web/"`, the main worktree of `<root>/api` has no `.wt.toml`, and the user runs `wt create api:feat --dry-run`
- **THEN** stdout contains `on new branch feat`

#### Scenario: Merged into the other repository's base
- **WHEN** the main worktree of `<root>/api` has a `.wt.toml` containing `default_base = "develop"`, the tip of the branch `feat` of `api` is an ancestor of `develop` but not of its `origin/main`, and from inside `<root>/web` the user runs `wt remove api:feat`
- **THEN** the branch `feat` of `api` no longer exists

#### Scenario: Inspecting from another repository
- **WHEN** the shell is inside `<root>/web`, whose `.wt.toml` contains `default_base = "trunk"`, and the user runs `wt config get default_base`
- **THEN** stdout is `trunk`

### Requirement: Layer precedence
The effective value of each key SHALL come from the highest-precedence layer that sets it, in this order from lowest to highest: default, user file, repository file, profile, environment. The profile layer SHALL exist only for a command that acts on a session with a profile, or for `wt config list` and `wt config get` with `--profile`, and SHALL set only the keys the `profiles` capability names ("Profile layer"); otherwise there is no profile layer and the order is the other four. The environment variable for a key SHALL be `WT_` followed by the key in upper case, with each `.` replaced by `_` (for example `WT_DEFAULT_BASE`, and `WT_SESSION_ARCHIVE` for `session.archive`), except for the keys `hooks.<event>`, the key `aliases` and the keys of a named table (see "Named tables"), which SHALL have no environment variable. An environment variable set to the empty string SHALL be treated as unset. `WT_*` variables that do not correspond to a key SHALL be ignored.

#### Scenario: Environment beats files
- **WHEN** the user file sets `default_base = "origin/main"`, `.wt.toml` sets `default_base = "origin/develop"`, and `WT_DEFAULT_BASE=origin/release`
- **THEN** `wt config get default_base` prints `origin/release`

#### Scenario: Repository beats user
- **WHEN** the user file sets `default_base = "origin/main"` and `.wt.toml` sets `default_base = "origin/develop"`
- **THEN** `wt config get default_base` prints `origin/develop`

#### Scenario: Empty environment variable
- **WHEN** the user file sets `default_base = "origin/main"` and `WT_DEFAULT_BASE` is set to the empty string
- **THEN** `wt config get default_base` prints `origin/main`

#### Scenario: No environment variable for hooks
- **WHEN** no configuration file sets hooks and `WT_HOOKS_POST_CREATE` is set to `npm ci`
- **THEN** `wt config get hooks.post-create` prints nothing
- **AND** `wt config list` shows `hooks.post-create` with source `default`

#### Scenario: No environment variable for an agent
- **WHEN** no configuration file defines agents and `WT_AGENTS_CLAUDE_COMMAND` is set to `x`
- **THEN** `wt config get agents.claude.command` prints `claude`

#### Scenario: Key of a table from the environment
- **WHEN** the user file contains `[session]` with `archive = false` and `WT_SESSION_ARCHIVE=true` is set
- **THEN** `wt config get session.archive` prints `true`
- **AND** `wt config list` shows `session.archive` with source `env`

#### Scenario: Profile beats the user file
- **WHEN** the user file sets `agent = "claude"` and `[profiles.p]` with `agent = "codex"`, and the user runs `wt config get agent --profile p`
- **THEN** stdout is `codex`

#### Scenario: No environment variable for aliases
- **WHEN** `WT_ALIASES` is set to `x` and the user runs `wt config get aliases`
- **THEN** nothing is printed
- **AND** the exit code is 0

### Requirement: Invalid configuration
A configuration file that is not valid TOML SHALL fail every command that reads configuration with exit code 1 and a message naming the file and the line of the error. A known key whose value has the wrong type or violates its constraint SHALL fail with exit code 1 and a message naming the key and the file (or the environment variable) that set it. An unknown key in the user file SHALL produce a warning naming the key and SHALL NOT fail the command.

#### Scenario: Malformed TOML
- **WHEN** the user file contains `default_base = ` with no value on line 3
- **THEN** `wt list` fails with exit code 1
- **AND** stderr names the file and line 3

#### Scenario: Wrong type
- **WHEN** the user file contains `default_base = 42`
- **THEN** `wt config list` fails with exit code 1
- **AND** stderr names `default_base` and the file

#### Scenario: Unknown key
- **WHEN** the user file contains `colour = "blue"`
- **THEN** `wt config list` succeeds
- **AND** stderr contains a warning naming `colour`

### Requirement: Inspecting configuration
`wt config path` SHALL print the user file path, the repository file path (or state that there is none), and the path of the approvals file (see the `project-hooks-approval` capability), and whether each exists. `wt config list` SHALL print every key with its effective value and the layer it came from (`default`, `user`, `repo`, `profile` or `env`). `wt config list` and `wt config get` SHALL accept `--profile <name>`, which adds the layer of that profile (see the `profiles` capability, "Inspecting a profile"); without it, they SHALL apply no profile. `wt config get <key>` SHALL print only the effective value followed by a newline; for a list key, it SHALL print each element followed by a newline instead (see "List values"). An unknown key given to `wt config get` SHALL be a usage error (exit 2). With `--json`, these commands SHALL use the schemas `wt.config.path.v1`, `wt.config.list.v1` and `wt.config.get.v1` respectively, each entry carrying `key`, `value` and `source`; `wt.config.path.v1` SHALL also carry `approvals`, an object with `path` and `exists`.

#### Scenario: Listing sources
- **WHEN** the user file sets `default_base = "origin/main"` and nothing else is configured
- **THEN** `wt config list` shows `default_base` with value `origin/main` and source `user`
- **AND** shows `worktree_path` with source `default`

#### Scenario: Unknown key requested
- **WHEN** the user runs `wt config get nope`
- **THEN** stderr names `nope` as an unknown key
- **AND** the exit code is 2

#### Scenario: Paths outside a repository
- **WHEN** the user runs `wt config path` outside any git repository
- **THEN** the user file path is printed
- **AND** the repository file is reported as none
- **AND** the exit code is 0

#### Scenario: Path of the approvals file
- **WHEN** `WT_CONFIG` is `/tmp/x/wt.toml`, no approval was ever made, and the user runs `wt config path`
- **THEN** stdout contains `/tmp/x/approvals.toml` and states that it does not exist

### Requirement: Boolean values in the environment
The environment variable of a boolean key SHALL accept `true` and `false`, compared ignoring case, and `1` and `0`. Any other non-empty value SHALL fail every command that reads configuration with exit code 1 and a message naming the variable. `wt config get` SHALL print a boolean as `true` or `false`, and with `--json` its `value` SHALL be a JSON boolean.

#### Scenario: Zero turns a key off
- **WHEN** `WT_CREATE_CD=0` is set
- **THEN** `wt config get create_cd` prints `false`
- **AND** `wt config list` shows `create_cd` with source `env`

#### Scenario: Upper case
- **WHEN** `WT_FETCH_BEFORE_CREATE=FALSE` is set
- **THEN** `wt config get fetch_before_create` prints `false`

#### Scenario: Not a boolean
- **WHEN** `WT_CREATE_CD=yes` is set and the user runs `wt list`
- **THEN** stderr names `WT_CREATE_CD`
- **AND** the exit code is 1

#### Scenario: Boolean as JSON
- **WHEN** no configuration sets `create_cd` and the user runs `wt config get create_cd --json`
- **THEN** stdout parses as a JSON object whose `value` is the boolean `true`

### Requirement: List values
Every element of a list of paths SHALL be an absolute path or SHALL be `~` or start with `~/`; on Windows, an element starting with `~\` SHALL be accepted too. An absolute path SHALL be one that starts with `/` on macOS and Linux, and one that starts with a drive letter followed by `:\` or `:/`, or with `\\` (a UNC path), on Windows. Any other element, including an empty string, SHALL fail every command that reads configuration with exit code 1 and a message naming the key, the element, and the file or environment variable that set it. Elements SHALL be kept as written: `~` is expanded by the command that uses the key, not by the configuration.

The environment variable of a list key SHALL be split into elements at `:` on macOS and Linux and at `;` on Windows, the separator `PATH` uses on each; empty elements SHALL be ignored.

`wt config get` SHALL print each element of a list on its own line, as written, and nothing for an empty list. `wt config list` SHALL show a list as a TOML array (`["~/GIT", "/Volumes/x"]`), and an empty one as `[]`. With `--json`, the `value` of a list SHALL be a JSON array of strings.

#### Scenario: Two roots
- **WHEN** the user file contains `repos_root = ["~/GIT", "/Volumes/x"]`
- **THEN** `wt config get repos_root` prints `~/GIT` and `/Volumes/x`, each on its own line
- **AND** `wt config list` shows `repos_root` with value `["~/GIT", "/Volumes/x"]` and source `user`

#### Scenario: Relative path
- **WHEN** the user file contains `repos_root = ["GIT"]`
- **THEN** `wt config list` fails with exit code 1
- **AND** stderr names `repos_root`, `GIT` and the file

#### Scenario: List in the environment (macOS, Linux)
- **WHEN** on macOS or Linux `WT_REPOS_ROOT=~/GIT:/Volumes/x` is set
- **THEN** `wt config get repos_root` prints `~/GIT` and `/Volumes/x`, each on its own line
- **AND** `wt config list` shows `repos_root` with source `env`

#### Scenario: List in the environment (Windows)
- **WHEN** on Windows `WT_REPOS_ROOT=C:\Repos;D:\Work` is set
- **THEN** `wt config get repos_root` prints `C:\Repos` and `D:\Work`, each on its own line

#### Scenario: Path without a drive (Windows)
- **WHEN** on Windows the user file contains `repos_root = ["\\Repos"]`
- **THEN** `wt config list` fails with exit code 1
- **AND** stderr names `repos_root` and `\Repos`

#### Scenario: List as JSON
- **WHEN** no configuration sets `repos_root` and the user runs `wt config get repos_root --json`
- **THEN** stdout parses as a JSON object whose `value` is an empty JSON array

### Requirement: Integer values
In a configuration file, an integer key SHALL take a TOML integer. Its environment variable SHALL take the integer written in decimal digits. A value outside the key's range, or an environment value that is not an integer, SHALL fail every command that reads configuration with exit code 1 and a message naming the key and the file, or naming the environment variable. `wt config get` SHALL print an integer in decimal, and with `--json` its `value` SHALL be a JSON number.

#### Scenario: Depth from the file
- **WHEN** the user file contains `repos_depth = 2`
- **THEN** `wt config get repos_depth` prints `2`

#### Scenario: Out of range
- **WHEN** the user file contains `repos_depth = 4`
- **THEN** `wt config list` fails with exit code 1
- **AND** stderr names `repos_depth` and the file

#### Scenario: Integer in the environment
- **WHEN** `WT_REPOS_DEPTH=3` is set
- **THEN** `wt config get repos_depth` prints `3`
- **AND** `wt config list` shows `repos_depth` with source `env`

#### Scenario: Not an integer in the environment
- **WHEN** `WT_REPOS_DEPTH=two` is set and the user runs `wt repos`
- **THEN** stderr names `WT_REPOS_DEPTH`
- **AND** the exit code is 1

#### Scenario: Integer as JSON
- **WHEN** no configuration sets `repos_depth` and the user runs `wt config get repos_depth --json`
- **THEN** stdout parses as a JSON object whose `value` is the number `1`

### Requirement: Hook commands
In a configuration file, `hooks` SHALL be a TOML table, and each of its keys SHALL be the name of a hook event (see the `hooks` capability). Any other value for `hooks`, such as an array or a string, SHALL fail every command that reads configuration with exit code 1 and a message naming `hooks` and the file. A key of the table that is not an event SHALL be an unknown key, named `hooks.<key>` in its warning (see "Invalid configuration").

The value of a key `hooks.<event>` SHALL be an array of strings, each one a command. A single string SHALL fail as "Configuration keys" specifies for list keys, showing the value written as an array. An element that is empty or contains only whitespace SHALL fail every command that reads configuration with exit code 1 and a message naming the key and the file. Each element SHALL be a template with the variables of its event (see the `hooks` capability, "Variables of hook commands"); an invalid one is an invalid value, as the `path-templates` capability specifies.

A repository's `.wt.toml` MAY have a `[hooks]` table, read and validated by these same rules, with no warning. Its commands SHALL NOT take part in layer precedence: they are added to the user's when the event runs (see the `hooks` and `project-hooks-approval` capabilities), and `wt config get` and `wt config list` SHALL show for `hooks.<event>` only the value of the user file or the default.

`wt config get` SHALL print each command on its own line, as written, and nothing for an empty list. `wt config list` SHALL show the list as a TOML array, and an empty one as `[]`. With `--json`, the `value` SHALL be a JSON array of strings.

#### Scenario: Two commands
- **WHEN** the user file contains `[hooks]` with `post-create = ["npm ci", "npm run build"]`
- **THEN** `wt config get hooks.post-create` prints `npm ci` and `npm run build`, each on its own line
- **AND** `wt config list` shows `hooks.post-create` with value `["npm ci", "npm run build"]` and source `user`

#### Scenario: String for a command list
- **WHEN** the user file contains `[hooks]` with `post-create = "npm ci"`
- **THEN** `wt config list` fails with exit code 1
- **AND** stderr names `hooks.post-create` and the file
- **AND** stderr shows the value written as an array, `["npm ci"]`

#### Scenario: hooks that is not a table
- **WHEN** the user file contains `hooks = ["npm ci"]`
- **THEN** `wt config list` fails with exit code 1
- **AND** stderr names `hooks` and the file

#### Scenario: Event that does not exist
- **WHEN** the user file contains `[hooks]` with `post-push = ["npm test"]`
- **THEN** `wt config list` succeeds
- **AND** stderr contains a warning naming `hooks.post-push`

#### Scenario: Empty command
- **WHEN** the user file contains `[hooks]` with `pre-remove = ["  "]`
- **THEN** `wt config list` fails with exit code 1
- **AND** stderr names `hooks.pre-remove` and the file

#### Scenario: Unknown variable in a command
- **WHEN** the user file contains `[hooks]` with `post-create = ["echo {nope}"]` and the user runs `wt list`
- **THEN** stderr names `hooks.post-create`, the user file and `nope`
- **AND** the exit code is 1

#### Scenario: Repository sets hooks
- **WHEN** the user file sets no hooks and `.wt.toml` at the worktree root contains `[hooks]` with `post-create = ["npm ci"]`
- **THEN** `wt config get hooks.post-create` prints nothing
- **AND** `wt config list` shows `hooks.post-create` with source `default`
- **AND** stderr contains no warning naming `hooks.post-create`

#### Scenario: Invalid repository hook
- **WHEN** `.wt.toml` at the worktree root contains `[hooks]` with `post-create = "npm ci"`
- **THEN** `wt config list` fails with exit code 1
- **AND** stderr names `hooks.post-create` and `.wt.toml`

#### Scenario: Command list as JSON
- **WHEN** no configuration sets hooks and the user runs `wt config get hooks.pre-cd --json`
- **THEN** stdout parses as a JSON object whose `value` is an empty JSON array

### Requirement: Named tables
A named table SHALL be a TOML table whose keys are names chosen by the user, each holding a table of fields: `[agents.<name>]` (see the `agents` capability), `[launchers.<name>]` (see the `launchers` capability) and `[profiles.<name>]` (see the `profiles` capability) are the three. In a configuration file, the value of `agents`, `launchers` or `profiles` SHALL be a table of tables; any other value, such as an array, a string, or a table with a key that is not itself a table, SHALL fail every command that reads configuration with exit code 1 and a message naming the key and the file. Each field of an entry SHALL be the key `<table>.<name>.<field>` (for example `agents.claude.command`), with the type and the constraints of its field.

The entries of a named table SHALL be the presets `wt` defines for it on the operating system it runs on, plus the entries of the user file; how a user entry combines with a preset of the same name is up to its capability. `profiles` has no presets: its entries are those of the user file. The repository's `.wt.toml` SHALL NOT add, change or remove entries: a named table there SHALL be ignored with a warning naming the table and the file. No environment variable SHALL set a key of a named table.

`wt config list` SHALL show, after the other keys, every field of every entry, table by table (`agents`, then `launchers`, then `profiles`), ordered by entry name and then in the order of the fields' definition. `wt config get <table>.<name>.<field>` SHALL print the field's value; a name that is not an entry, or a field that does not exist, SHALL be an unknown key (exit 2), whose hint lists the entries of the table.

#### Scenario: Fields of every entry
- **WHEN** the user file contains `[agents.aider]` with `command = ["aider"]`
- **THEN** `wt config list` shows `agents.aider.command`, `agents.aider.resume` and `agents.aider.env`, in that order, after `hooks.post-commit` and before `agents.claude.command`
- **AND** shows `agents.aider.command` with source `user`

#### Scenario: Table that is not a table of tables
- **WHEN** the user file contains `agents = ["claude"]`
- **THEN** `wt config list` fails with exit code 1
- **AND** stderr names `agents` and the file

#### Scenario: Entry that does not exist
- **WHEN** no configuration file defines agents and the user runs `wt config get agents.aider.command`
- **THEN** stderr names `agents.aider.command` as an unknown key
- **AND** the exit code is 2

#### Scenario: Launchers after agents
- **WHEN** on macOS no configuration file exists
- **THEN** `wt config list` shows `launchers.terminal.preset`, `launchers.terminal.command`, `launchers.terminal.plugin`, `launchers.warp.preset`, `launchers.warp.command` and `launchers.warp.plugin`, in that order, after `agents.opencode.env`

#### Scenario: Profiles after launchers
- **WHEN** on Linux the user file contains `[profiles.p]` with `agent = "claude"`
- **THEN** `wt config list` shows `profiles.p.agent`, `profiles.p.terminal`, `profiles.p.editor` and `profiles.p.hooks`, in that order, after `agents.opencode.env`

### Requirement: Table values
A table of strings SHALL be a TOML table whose values are strings: `env = { EDITOR = "code --wait" }`, or the same keys under a `[<table>.<name>.env]` header. A value that is not a table, or a table with a value that is not a string, SHALL fail every command that reads configuration with exit code 1 and a message naming the key and the file. Values SHALL be kept as written.

A table of command lists, the `hooks` of a profile, SHALL be a TOML table whose keys are hook events and whose values are command lists, validated as the `profiles` capability specifies ("Profile definitions"). `wt config get` SHALL print each command as `<event>=<command>` on its own line, events in the order of the `hooks` capability ("Events") and commands as written, and nothing for an empty table; `wt config list` SHALL show it as a TOML inline table with its events in that order (`{ post-create = ["npm ci"] }`), and an empty one as `{}`; with `--json`, its `value` SHALL be a JSON object whose values are arrays of strings.

`wt config get` SHALL print each entry of a table as `<key>=<value>` on its own line, ordered by key, and nothing for an empty table. `wt config list` SHALL show a table as a TOML inline table with its keys ordered (`{ A = "1", B = "2" }`), and an empty one as `{}`. With `--json`, the `value` of a table SHALL be a JSON object of strings.

#### Scenario: Environment of an agent
- **WHEN** the user file contains `[agents.claude]` with `env = { B = "2", A = "1" }`
- **THEN** `wt config get agents.claude.env` prints `A=1` and `B=2`, each on its own line
- **AND** `wt config list` shows `agents.claude.env` with value `{ A = "1", B = "2" }` and source `user`

#### Scenario: Value that is not a string
- **WHEN** the user file contains `[agents.claude]` with `env = { DEBUG = 1 }`
- **THEN** `wt config list` fails with exit code 1
- **AND** stderr names `agents.claude.env` and the file

#### Scenario: Table as JSON
- **WHEN** no configuration sets the environment of `claude` and the user runs `wt config get agents.claude.env --json`
- **THEN** stdout parses as a JSON object whose `value` is an empty JSON object

#### Scenario: Hooks of a profile
- **WHEN** the user file contains `[profiles.web.hooks]` with `pre-cd = ["echo in"]` and `post-create = ["npm ci", "npm run build"]`
- **THEN** `wt config get profiles.web.hooks` prints `post-create=npm ci`, `post-create=npm run build` and `pre-cd=echo in`, each on its own line, in that order
- **AND** `wt config list` shows `profiles.web.hooks` with value `{ post-create = ["npm ci", "npm run build"], pre-cd = ["echo in"] }`
