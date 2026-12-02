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
| `session.archive` | boolean: whether a session's record is archived, rather than deleted, when its worktree stops existing (see the `branch-state` capability, "Archiving a record") | `true` | no |

Keys added by later changes SHALL declare the same four properties. The keys `agents.<name>.<field>` exist for each agent `<name>` that a preset or the user file defines, and the keys `launchers.<name>.<field>` for each launcher `<name>` that a default entry of the operating system or the user file defines (see "Named tables"). A key whose name contains a `.` SHALL be written in a configuration file as a key of the TOML table named by the part before the `.`: `hooks.post-create` is the key `post-create` of the table `[hooks]`. In a configuration file, a value SHALL have the TOML type of its key: a boolean key takes `true` or `false`, not a string; a list key takes an array of strings, not a single string; an integer key takes an integer, not a string or a float.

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

### Requirement: Named tables
A named table SHALL be a TOML table whose keys are names chosen by the user, each holding a table of fields: `[agents.<name>]` (see the `agents` capability) and `[launchers.<name>]` (see the `launchers` capability) are the two. In a configuration file, the value of `agents` or `launchers` SHALL be a table of tables; any other value, such as an array, a string, or a table with a key that is not itself a table, SHALL fail every command that reads configuration with exit code 1 and a message naming the key and the file. Each field of an entry SHALL be the key `<table>.<name>.<field>` (for example `agents.claude.command`), with the type and the constraints of its field.

The entries of a named table SHALL be the presets `wt` defines for it on the operating system it runs on, plus the entries of the user file; how a user entry combines with a preset of the same name is up to its capability. The repository's `.wt.toml` SHALL NOT add, change or remove entries: a named table there SHALL be ignored with a warning naming the table and the file. No environment variable SHALL set a key of a named table.

`wt config list` SHALL show, after the other keys, every field of every entry, table by table (`agents`, then `launchers`), ordered by entry name and then in the order of the fields' definition. `wt config get <table>.<name>.<field>` SHALL print the field's value; a name that is not an entry, or a field that does not exist, SHALL be an unknown key (exit 2), whose hint lists the entries of the table.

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
