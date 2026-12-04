## MODIFIED Requirements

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
| `launchers.<name>.preset` | string: the name of a preset (see the `launchers` capability) | the preset's name, for a default entry; otherwise `""` | no |
| `launchers.<name>.command` | list of arguments (see the `launchers` capability) | `[]` | no |
| `launchers.<name>.plugin` | string: the `<x>` of a program `wt-launch-<x>` | `""` | no |
| `profiles.<name>.agent` | string: the name of an agent (see the `profiles` capability) | `""` (empty: not declared) | no |
| `profiles.<name>.terminal` | string: the name of a launcher | `""` | no |
| `profiles.<name>.editor` | string: the name of a launcher | `""` | no |
| `profiles.<name>.hooks` | table of command lists, by hook event (see "Table values") | `{}` | no |
| `session.archive` | boolean: whether a session's record is archived, rather than deleted, when its worktree stops existing (see the `branch-state` capability, "Archiving a record") | `true` | no |

Keys added by later changes SHALL declare the same four properties. The keys `agents.<name>.<field>` exist for each agent `<name>` that a preset or the user file defines, the keys `launchers.<name>.<field>` for each launcher `<name>` that a default entry of the operating system or the user file defines, and the keys `profiles.<name>.<field>` for each profile `<name>` that the user file defines (see "Named tables"). A key whose name contains a `.` SHALL be written in a configuration file as a key of the TOML table named by the part before the `.`: `hooks.post-create` is the key `post-create` of the table `[hooks]`. In a configuration file, a value SHALL have the TOML type of its key: a boolean key takes `true` or `false`, not a string; a list key takes an array of strings, not a single string; an integer key takes an integer, not a string or a float.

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

### Requirement: Layer precedence
The effective value of each key SHALL come from the highest-precedence layer that sets it, in this order from lowest to highest: default, user file, repository file, profile, environment. The profile layer SHALL exist only for a command that acts on a session with a profile, or for `wt config list` and `wt config get` with `--profile`, and SHALL set only the keys the `profiles` capability names ("Profile layer"); otherwise there is no profile layer and the order is the other four. The environment variable for a key SHALL be `WT_` followed by the key in upper case, with each `.` replaced by `_` (for example `WT_DEFAULT_BASE`, and `WT_SESSION_ARCHIVE` for `session.archive`), except for the keys `hooks.<event>` and the keys of a named table (see "Named tables"), which SHALL have no environment variable. An environment variable set to the empty string SHALL be treated as unset. `WT_*` variables that do not correspond to a key SHALL be ignored.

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
