## MODIFIED Requirements

### Requirement: Alias definitions
An alias SHALL be defined by a key of the TOML table `[aliases]` in the user configuration file: the key is the alias's name and its value, a string, is the alias's command line. The value of `aliases` SHALL be a table of strings (see the `config-layers` capability, "Table values"). A name SHALL follow the rule of agent names (see the `agents` capability, "Agent definitions"). A name that does not follow it, or a value that is empty, contains only whitespace or is an invalid template, SHALL fail every command that reads configuration with exit code 1 and a message naming `aliases.<name>` and the file.

The value SHALL be a template with the syntax and filters of the `path-templates` capability, and SHALL be able to use these variables:

| Variable | Value |
|---|---|
| `{args}` | the arguments given after the alias's name (see "Arguments of an alias") |
| `{repo}`, `{repo_parent}`, `{repo_path}`, `{name}`, `{branch}`, `{path}` | as in the hooks (see the `hooks` capability, "Variables of hook commands"), for the worktree that contains the working directory |
| `{marker}`, `{loose_end}`, `{var.<key>}` | as in the hooks (see the `hooks` capability, "Variables of the worktree's state"), for the same worktree |

The variables other than `{args}` SHALL be the worktree variables. A `{var.<key>}` whose `<key>` breaks the rules of variable names of the `branch-state` capability SHALL be an invalid template.

The repository's `.wt.toml` SHALL NOT define aliases: an `[aliases]` table there SHALL be ignored with a warning naming `aliases` and the file, like any key the repository may not set (see the `config-layers` capability). No environment variable SHALL define an alias.

#### Scenario: Alias of the user file
- **WHEN** the user file contains `[aliases]` with `dev = "npm run dev -- --port {branch|hash_port}"`
- **THEN** `wt config get aliases` prints `dev=npm run dev -- --port {branch|hash_port}`

#### Scenario: Invalid name
- **WHEN** the user file contains `[aliases]` with `Dev = "echo hi"`
- **THEN** `wt list` fails with exit code 1
- **AND** stderr names `aliases.Dev` and the file

#### Scenario: Unknown variable
- **WHEN** the user file contains `[aliases]` with `t = "echo {target}"`
- **THEN** `wt list` fails with exit code 1
- **AND** stderr names `aliases.t`, the file and `target`

#### Scenario: Aliases of a repository are ignored
- **WHEN** `.wt.toml` contains `[aliases]` with `pwn = "touch pwned"`, the user file defines no alias, and the user runs `wt pwn`
- **THEN** stderr contains a warning naming `aliases` and `.wt.toml`
- **AND** stderr contains `unknown command "pwn"`
- **AND** no file `pwned` exists
- **AND** the exit code is 2
