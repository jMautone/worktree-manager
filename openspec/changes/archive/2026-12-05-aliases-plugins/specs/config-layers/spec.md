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
