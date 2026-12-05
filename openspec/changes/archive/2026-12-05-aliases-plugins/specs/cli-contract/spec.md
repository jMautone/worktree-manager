## MODIFIED Requirements

### Requirement: Help
Running `wt` with no arguments, `wt help`, `wt -h` or `wt --help` SHALL print the list of commands to stdout and exit 0. `wt <command> -h`, `wt <command> --help` and `wt help <command>` SHALL print that command's usage to stdout and exit 0. `wt help <name>` for an alias or an external command SHALL print what the name runs (see the `aliases-plugins` capability, "Help of an alias or an external command"); the list of commands SHALL NOT include aliases or external commands.

#### Scenario: No arguments
- **WHEN** the user runs `wt` with no arguments
- **THEN** stdout lists the available commands, including `list`, `config` and `version`
- **AND** the exit code is 0

#### Scenario: Command help
- **WHEN** the user runs `wt list --help`
- **THEN** stdout describes the usage of `wt list`
- **AND** the exit code is 0

#### Scenario: Unknown help topic
- **WHEN** the user file defines no alias `nope`, no `wt-nope` is on the `PATH`, and the user runs `wt help nope`
- **THEN** stderr contains `unknown help topic "nope"`
- **AND** the exit code is 2

### Requirement: Strict validation of commands, flags and arguments
An unknown command, an unknown flag, a flag missing its value, or a wrong number of positional arguments SHALL be a usage error: nothing is executed, nothing is written to stdout, a diagnostic naming the offending token is written to stderr, and the exit code is 2. A command name SHALL be unknown when it is neither a command of `wt`, nor an alias, nor an external command (see the `aliases-plugins` capability, "Resolving a command name"). When an unknown command is close to a known one or to an alias, the diagnostic SHALL suggest it.

#### Scenario: Unknown command
- **WHEN** the user runs `wt lsit`
- **THEN** stderr contains `unknown command "lsit"` and suggests `list`
- **AND** stdout is empty
- **AND** the exit code is 2

#### Scenario: Unknown command close to an alias
- **WHEN** the user file contains `[aliases]` with `deploy = "echo deploy"` and the user runs `wt deplyo`
- **THEN** stderr contains `unknown command "deplyo"` and suggests `deploy`
- **AND** the exit code is 2

#### Scenario: Unknown flag
- **WHEN** the user runs `wt list --bogus`
- **THEN** stderr names `--bogus` as an unknown flag
- **AND** the exit code is 2

#### Scenario: Unexpected positional argument
- **WHEN** the user runs `wt list extra`
- **THEN** stderr reports the unexpected argument
- **AND** the exit code is 2

### Requirement: Global flags
Every command SHALL accept the global flags `--json`, `--dry-run`, `-C <dir>`, `--no-color` and `-h/--help`, placed either before or after the command name. A command that takes the words of another command, `wt each`, SHALL recognize them only before the first of those words: from it on, every argument belongs to that other command, even when it looks like a global flag (see the `batch-execution` capability). An alias and an external command SHALL recognize them only before their name: every argument after it belongs to them (see the `aliases-plugins` capability, "Global flags before an alias or an external command").

#### Scenario: Global flag before the command
- **WHEN** the user runs `wt --json list` inside a repository
- **THEN** the output is identical to `wt list --json`

#### Scenario: Global flag after the words of another command
- **WHEN** the user runs `wt each git log --no-color -1` inside a repository
- **THEN** `--no-color` reaches `git`
- **AND** the exit code is 0

#### Scenario: Global flag after an alias
- **WHEN** the user file contains `[aliases]` with `say = "echo {args}"` and the user runs `wt say --dry-run`
- **THEN** stdout is `--dry-run`
- **AND** the exit code is 0

### Requirement: Exit codes
Exit codes SHALL be part of the public contract and SHALL mean:

| Code | Meaning |
|---|---|
| 0 | Success |
| 1 | Execution error (including invalid configuration and git failures) |
| 2 | Usage error (unknown command or flag, bad argument, invalid flag value) |
| 3 | Not found (repository, worktree, branch) |
| 4 | Ambiguous name |
| 5 | Blocked by state (dirty worktree, lock) |
| 6 | Git conflict |
| 7 | Hook failed |
| 8 | Repository hook not approved |
| 130 | Interrupted from the terminal (Ctrl-C) before finishing |

Code 130 SHALL mean the same on every operating system. A command that runs commands the user gave it in several worktrees (`wt each`) SHALL exit with 1 when one of them failed and with 130 when it was interrupted (see the `batch-execution` capability).

A command SHALL NOT use a code for a meaning other than the one listed, with one exception: a command that runs a command the user gave it with `-x`, an alias or an external command (see the `aliases-plugins` capability) SHALL, once that command has started, exit with that command's exit code, unchanged, whatever its value. Until the command starts, the codes above apply.

#### Scenario: Not found
- **WHEN** the user runs `wt list` in a directory that is not inside a git repository
- **THEN** the exit code is 3

#### Scenario: Usage error
- **WHEN** the user runs `wt -C` without a directory
- **THEN** the exit code is 2

#### Scenario: Exit code of a user command
- **WHEN** the user runs `wt create feat -x <a command that exits with 4>` and the worktree is created
- **THEN** the exit code is 4, although `wt` found no ambiguous name

#### Scenario: Failed command in a batch
- **WHEN** the user runs `wt each <a command that exits with 4>` inside a repository
- **THEN** the exit code is 1

#### Scenario: Interrupted batch (macOS, Linux)
- **WHEN** on macOS or Linux `wt each` receives SIGINT while one of its commands runs
- **THEN** the exit code is 130


#### Scenario: Exit code of an alias
- **WHEN** the user file contains `[aliases]` with an alias `fail` whose command exits with 4, and the user runs `wt fail`
- **THEN** the exit code is 4, although `wt` found no ambiguous name
