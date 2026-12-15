# aliases-plugins Specification

## Purpose
Defines how `wt` is extended without changing its code: aliases, which name a command line of the user's configuration, and external commands, which are programs named `wt-<x>` on the `PATH`. It covers how a word that is not a command of `wt` is resolved, how each one runs, its exit code, and how `--dry-run`, `--json` and `wt help` treat them.

## Requirements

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

### Requirement: Resolving a command name
The first word of the command line that is not a global flag, nor the value of `-C` (see the `cli-contract` capability, "Global flags"), SHALL be the command name. `wt` SHALL resolve it in this order:

1. a command of `wt`, including `help` and any command that `wt -h` does not list: it SHALL run as that command, without reading the aliases or searching the `PATH`;
2. an alias of that name (see "Alias definitions");
3. an external command: a program `wt-<name>` (see "External commands"), when `<name>` follows the rule of alias names and does not start with `launch-`;
4. otherwise, an unknown command, a usage error (see the `cli-contract` capability, "Strict validation of commands, flags and arguments").

An alias or an external command whose name is a command of `wt` SHALL never run, and SHALL NOT be an error: `wt doctor` reports it (see the `doctor` capability). An alias SHALL hide an external command of the same name. Programs named `wt-launch-<x>` are launcher plugins (see the `launchers` capability, "Plugin launchers") and SHALL NOT run as external commands.

To resolve a name that is not a command of `wt`, `wt` SHALL read the configuration; an invalid configuration SHALL fail with exit code 1, as any command that reads it.

#### Scenario: Alias with the name of a command
- **WHEN** the user file contains `[aliases]` with `list = "echo mine"` and the user runs `wt list` inside a repository
- **THEN** stdout is the list of worktrees and does not contain `mine`
- **AND** the exit code is 0

#### Scenario: Alias before an external command
- **WHEN** a directory in `PATH` holds `wt-hi`, which prints `external`, the user file contains `[aliases]` with `hi = "echo alias"`, and the user runs `wt hi`
- **THEN** stdout is `alias`

#### Scenario: Launcher plugin is not a command
- **WHEN** a directory in `PATH` holds `wt-launch-rec`, and the user runs `wt launch-rec`
- **THEN** stderr contains `unknown command "launch-rec"`
- **AND** `wt-launch-rec` does not run
- **AND** the exit code is 2

#### Scenario: Name with upper case
- **WHEN** a directory in `PATH` holds `wt-hi` and the user runs `wt Hi`
- **THEN** stderr contains `unknown command "Hi"`
- **AND** the exit code is 2

#### Scenario: Unknown name with an invalid configuration
- **WHEN** the user file is not valid TOML and the user runs `wt nope`
- **THEN** stderr names the user file
- **AND** the exit code is 1

#### Scenario: Command with an invalid configuration
- **WHEN** the user file is not valid TOML and the user runs `wt version`
- **THEN** the version is printed
- **AND** the exit code is 0

### Requirement: Arguments of an alias
The arguments after an alias's name SHALL all belong to the alias, even when they look like global flags or flags of `wt`. `{args}` SHALL be replaced by the arguments, joined with single spaces, each written as `wt each` writes one of several words (see the `batch-execution` capability, "Command line") so that it reaches the program as one argument, unchanged; with no argument, `{args}` SHALL be empty. The filters of `{args}` SHALL apply to each argument before it is written. When the command line does not use `{args}`, the arguments, written the same way, SHALL be appended to the rendered command line after one space.

#### Scenario: Arguments kept whole (macOS, Linux)
- **WHEN** on macOS or Linux the user file contains `[aliases]` with `p = "<a program that prints each of its arguments on its own line> {args}"` and the user runs `wt p 'a b' '$HOME' "it's" --json`
- **THEN** the program prints the lines `a b`, `$HOME`, `it's` and `--json`, in that order
- **AND** the exit code is 0

#### Scenario: Arguments kept whole (Windows)
- **WHEN** on Windows the user file contains `[aliases]` with `p = "<a program that prints each of its arguments on its own line> {args}"` and the user runs `wt p 'a b' 'a&b' 'say "hi"'`
- **THEN** the program prints the lines `a b`, `a&b` and `say "hi"`, in that order

#### Scenario: Arguments appended
- **WHEN** the user file contains `[aliases]` with `say = "echo said"` and the user runs `wt say hi`
- **THEN** stdout is `said hi`

#### Scenario: Filter on the arguments
- **WHEN** the user file contains `[aliases]` with `low = "echo {args|lower}"` and the user runs `wt low A B`
- **THEN** stdout is `a b`

#### Scenario: No arguments
- **WHEN** the user file contains `[aliases]` with `e = "echo [{args}]"` and the user runs `wt e`
- **THEN** stdout is `[]`

### Requirement: Running an alias
`wt` SHALL render the alias's command line and SHALL run it as `-x` runs a command (see the `create-worktree` capability, "Running a command"): as `sh -c <line>` on macOS and Linux and as a command line of `cmd.exe` on Windows, with `wt`'s own standard input, output and error, waiting for it to exit, with the interrupt from the terminal reaching the command, and without `WT_DIRECTIVE_CD_FILE` or `WT_PREVIOUS_DIR` (see the `shell-integration` capability). Its working directory SHALL be the directory `wt` was started in, or the one given with `-C`. Once the command has started, `wt` SHALL exit with its exit code, unchanged, whatever its value; on macOS and Linux, a command terminated by a signal SHALL make `wt` exit with 128 plus the signal number. When the command cannot be started, `wt` SHALL fail with exit code 1. An alias SHALL never change the shell's working directory.

The worktree variables SHALL be those of the worktree that contains the working directory. When the alias's command line uses a worktree variable and the working directory is not inside a git repository, `wt` SHALL fail with exit code 3 and a message naming the alias, before anything runs. A command line that uses no worktree variable SHALL run inside or outside a repository.

#### Scenario: Variables of the worktree
- **WHEN** the user file contains `[aliases]` with `port = "echo {branch} {branch|hash_port}"` and inside the worktree of the branch `feat` the user runs `wt port`
- **THEN** stdout is `feat 15681`

#### Scenario: Working directory
- **WHEN** the user file contains `[aliases]` with `here = "pwd"`, and from the subdirectory `docs` of the main worktree `/src/repo` the user runs `wt here` on macOS or Linux
- **THEN** stdout is `/src/repo/docs`

#### Scenario: Working directory of -C
- **WHEN** the user file contains `[aliases]` with `here = "pwd"` and on macOS or Linux the user runs `wt -C /src/repo here`
- **THEN** stdout is `/src/repo`

#### Scenario: Exit code (macOS, Linux)
- **WHEN** on macOS or Linux the user file contains `[aliases]` with `fail = "exit 4"` and the user runs `wt fail`
- **THEN** the exit code is 4

#### Scenario: Exit code (Windows)
- **WHEN** on Windows the user file contains `[aliases]` with `fail = "exit /b 4"` and the user runs `wt fail`
- **THEN** the exit code is 4

#### Scenario: Outside a repository without worktree variables
- **WHEN** the user file contains `[aliases]` with `hi = "echo hi"` and outside any repository the user runs `wt hi`
- **THEN** stdout is `hi`
- **AND** the exit code is 0

#### Scenario: Outside a repository with worktree variables
- **WHEN** the user file contains `[aliases]` with `b = "echo {branch}"` and outside any repository the user runs `wt b`
- **THEN** stderr names the alias `b`
- **AND** nothing runs
- **AND** the exit code is 3

#### Scenario: Shell stays where it is
- **WHEN** the user file contains `[aliases]` with `go = "cd .."` and through the function, from inside the worktree `feat`, the user runs `wt go`
- **THEN** the shell's working directory is still `feat` afterwards

#### Scenario: Protocol variables not passed
- **WHEN** the user file contains an alias whose command records its environment and the user runs it through the function
- **THEN** the recorded environment contains neither `WT_DIRECTIVE_CD_FILE` nor `WT_PREVIOUS_DIR`

### Requirement: External commands
An external command `<x>` SHALL be the program `wt-<x>`, found in the directories of `PATH` in order, with the extensions of `PATHEXT` on Windows, as the program of a launcher's `command` is found (see the `launchers` capability, "Command launchers"). On macOS and Linux it SHALL be a file the user may execute.

`wt` SHALL run it with the arguments after the name, unchanged and each as one argument, even when they look like global flags or flags of `wt`; with `wt`'s own standard input, output and error; waiting for it to exit; with the interrupt from the terminal reaching it; and without `WT_DIRECTIVE_CD_FILE` or `WT_PREVIOUS_DIR`. On Windows it SHALL run as an agent's command line runs (see the `agents` capability, "Running an agent"), so that a program installed as a `.cmd` or `.bat` file starts; on macOS and Linux, directly, without an interpreter. Its working directory SHALL be the directory `wt` was started in, or the one given with `-C`. Its exit code SHALL be `wt`'s, as for an alias (see "Running an alias"). An external command SHALL never change the shell's working directory.

#### Scenario: Arguments of an external command
- **WHEN** a directory in `PATH` holds `wt-args`, which prints each of its arguments on its own line, and the user runs `wt args 'a b' --dry-run -C x`
- **THEN** stdout is the lines `a b`, `--dry-run`, `-C` and `x`
- **AND** the exit code is 0

#### Scenario: Exit code of an external command
- **WHEN** a directory in `PATH` holds `wt-fail`, which exits with 5, and the user runs `wt fail`
- **THEN** the exit code is 5

#### Scenario: Batch file (Windows)
- **WHEN** on Windows a directory in `PATH` holds `wt-hi.cmd`, which prints `hi`, and the user runs `wt hi`
- **THEN** stdout is `hi`

#### Scenario: Not found
- **WHEN** no directory in `PATH` holds `wt-nope`, the user file defines no alias `nope`, and the user runs `wt nope`
- **THEN** stderr contains `unknown command "nope"`
- **AND** the exit code is 2

### Requirement: Global flags before an alias or an external command
The global flags written before the name of an alias or of an external command SHALL apply as follows:

- `-C <dir>` SHALL set the working directory of the command (see "Running an alias" and "External commands");
- `--dry-run` SHALL write one line `would run <line> in <dir>` to stdout and run nothing, where `<line>` is the rendered command line of an alias, or the path of the external program followed by its arguments written as `wt each` writes several words, and `<dir>` is the working directory; the exit code SHALL be 0;
- `--json` SHALL be a usage error (exit 2), reported before anything runs as the `cli-contract` capability specifies for failures with `--json`;
- `--no-color` SHALL add `NO_COLOR=1` to the environment of the command.

#### Scenario: Dry run of an alias (macOS, Linux)
- **WHEN** on macOS or Linux the user file contains `[aliases]` with `say = "echo {args}"` and from `/src/repo` the user runs `wt --dry-run say 'a b'`
- **THEN** stdout is `would run echo 'a b' in /src/repo`
- **AND** nothing runs
- **AND** the exit code is 0

#### Scenario: Dry run of an external command
- **WHEN** a directory `<bin>` in `PATH` holds `wt-hi` and from `/src/repo` the user runs `wt --dry-run hi x` on macOS or Linux
- **THEN** stdout is `would run <bin>/wt-hi x in /src/repo`
- **AND** `wt-hi` does not run

#### Scenario: JSON requested
- **WHEN** the user file contains `[aliases]` with `hi = "echo hi"` and the user runs `wt --json hi`
- **THEN** stdout is empty
- **AND** stderr is a `wt.error.v1` document with `code` 2
- **AND** the exit code is 2

#### Scenario: No color
- **WHEN** `NO_COLOR` is not set, the user file contains an alias whose command records its environment, and the user runs it with `--no-color` before its name
- **THEN** the recorded environment has `NO_COLOR` set to `1`

### Requirement: Help of an alias or an external command
`wt help <name>`, when `<name>` is not a command of `wt`, SHALL resolve `<name>` as "Resolving a command name" does and SHALL print one line to stdout and exit 0: `<name> is an alias for: <command line>`, with the command line as written in the configuration, for an alias; and `<name> is the external command <path>`, with the path of the program, for an external command. Otherwise it SHALL fail as an unknown help topic. `-h` and `--help` after the name of an alias or of an external command SHALL be arguments of the command (see "Arguments of an alias" and "External commands").

#### Scenario: Help of an alias
- **WHEN** the user file contains `[aliases]` with `dev = "npm run dev"` and the user runs `wt help dev`
- **THEN** stdout is `dev is an alias for: npm run dev`
- **AND** the exit code is 0

#### Scenario: Help of an external command
- **WHEN** a directory `<bin>` in `PATH` holds `wt-hi` and the user runs `wt help hi`
- **THEN** stdout is `hi is the external command <bin>/wt-hi`, with the path in native form
- **AND** `wt-hi` does not run
- **AND** the exit code is 0

#### Scenario: Help flag of an external command
- **WHEN** a directory in `PATH` holds `wt-args`, which prints each of its arguments on its own line, and the user runs `wt args -h`
- **THEN** stdout is `-h`
