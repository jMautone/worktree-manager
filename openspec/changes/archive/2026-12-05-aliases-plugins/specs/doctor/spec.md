## MODIFIED Requirements

### Requirement: Checks and report
A diagnosis SHALL be a list of checks. Each check SHALL have a section, a subject, a status, a message and zero or more hints. The status SHALL be one of `ok` (it works), `warning` (it works, or it is the user's choice, but it needs attention), `error` (a command will fail because of it) and `skipped` (it cannot be checked, and the message says why).

The sections SHALL come in this order: `git`, `shell`, `config`, `repos_root`, `agents`, `launchers`, `profiles`, `aliases`, `external` and `repository`. A section with no check SHALL be left out: `wt doctor` SHALL NOT check anything the configuration does not name, other than the external commands installed on the `PATH`, so with no configuration file, outside a repository and with no external command on the `PATH`, the report SHALL have only `git`, `shell` and `config`.

Without `--json`, the report SHALL be written to stdout as one block per section: a line with the section's name (for `repository`, followed by a space and the path of the repository's main worktree), then one line per check, indented, with its status, its subject and its message in aligned columns, and after each check its hints, one per line, indented under the subject and starting with `hint: `. After the last section, the report SHALL end with an empty line and a summary line: `no problems found` when no check is an error or a warning, and otherwise the number of errors and of warnings, leaving out a zero, as in `1 error, 2 warnings` or `3 warnings`. The status SHALL be colored as the `cli-contract` capability specifies in "Color". The warnings that reading the configuration produces SHALL be checks of the report (see "Configuration check") and SHALL NOT be written to stderr.

#### Scenario: Report of a clean machine
- **WHEN** no configuration file exists, `git` is version 2.47.1, and the user runs `wt doctor` through the function outside any repository
- **THEN** stdout's first line is `git`, and the next line has `ok`, `git` and `git version 2.47.1`
- **AND** the last line of stdout is `no problems found`
- **AND** stderr is empty
- **AND** the exit code is 0

#### Scenario: Summary with warnings
- **WHEN** `repos_root` is `["/does/not/exist"]` and the user runs `wt doctor` through the function outside any repository
- **THEN** the last line of stdout is `1 warning`
- **AND** the exit code is 0

## ADDED Requirements

### Requirement: Aliases check
The section `aliases` SHALL have one check per alias that the user file defines (see the `aliases-plugins` capability, "Alias definitions"), in alphabetical order, with the alias's name as its subject. The check SHALL be a `warning` when the name is a command of `wt`, with a message saying that the command hides the alias and a hint to rename it in `[aliases]`; otherwise it SHALL be `ok`, with the alias's command line, as written, as its message. `wt doctor` SHALL NOT look for the programs that a command line runs. An alias that hides an external command SHALL be reported by "External commands check".

#### Scenario: Alias that works
- **WHEN** the user file contains `[aliases]` with `dev = "npm run dev"` and the user runs `wt doctor`
- **THEN** the section `aliases` has a line with `ok`, `dev` and `npm run dev`
- **AND** the exit code is 0

#### Scenario: Alias hidden by a command
- **WHEN** the user file contains `[aliases]` with `list = "ls"` and the user runs `wt doctor`
- **THEN** the section `aliases` has a line with `warning` and `list`
- **AND** a `hint:` line names `[aliases]`
- **AND** the exit code is 0

#### Scenario: No aliases
- **WHEN** the user file defines no alias, no directory in `PATH` holds a program whose name starts with `wt-`, and the user runs `wt doctor`
- **THEN** stdout has no section `aliases` and no section `external`

### Requirement: External commands check
The section `external` SHALL have one check per external command found on the `PATH`: each program whose name is `wt-<x>`, on Windows followed by one of the extensions of `PATHEXT`, where `<x>` follows the rule of alias names and does not start with `launch-`, found as the `aliases-plugins` capability specifies in "External commands", in alphabetical order of `<x>`, with `<x>` as its subject. Only the first program of each name in the order of `PATH` SHALL be checked. The check SHALL be a `warning` when `<x>` is a command of `wt` or an alias, with a message naming what hides it; otherwise it SHALL be `ok`, with the program's path as its message. `wt doctor` SHALL NOT run the programs.

#### Scenario: External command found
- **WHEN** a directory `<bin>` in `PATH` holds `wt-pr` and the user runs `wt doctor`
- **THEN** the section `external` has a line with `ok`, `pr` and `<bin>/wt-pr`, in native form
- **AND** `wt-pr` does not run

#### Scenario: External command hidden by an alias
- **WHEN** a directory in `PATH` holds `wt-pr`, the user file contains `[aliases]` with `pr = "gh pr view"`, and the user runs `wt doctor`
- **THEN** the section `external` has a line with `warning`, `pr` and `alias`
- **AND** the exit code is 0

#### Scenario: Launcher plugins are not listed
- **WHEN** a directory in `PATH` holds `wt-launch-rec` and nothing else whose name starts with `wt-`, and the user runs `wt doctor`
- **THEN** stdout has no section `external`
