# doctor Specification

## Purpose
Defines `wt doctor`: a diagnosis of git, the shell integration, the configuration and everything the configuration uses on this machine (agents and their `detect`, launchers, profiles) and in the current repository, with a status and hints per check, an exit code that says whether something is broken, and the `wt.doctor.v1` document.

## Requirements

### Requirement: Doctor command line
`wt doctor` SHALL take no arguments and no flags besides the global ones. An argument SHALL be a usage error (exit 2), detected before anything is read. It SHALL work inside and outside a git repository, and with `-C <dir>` it SHALL diagnose as if it had been started in `<dir>`. It SHALL NOT create, modify or delete any file, git ref, worktree, record or configuration, so `--dry-run` SHALL NOT change what it does or prints.

#### Scenario: Outside a repository
- **WHEN** no configuration file exists, `git` is on the PATH, and the user runs `wt doctor` through the function in a directory that is in no repository
- **THEN** stdout has the sections `git`, `shell` and `config`, and no other
- **AND** the exit code is 0

#### Scenario: Extra argument
- **WHEN** the user runs `wt doctor agents`
- **THEN** stderr reports the unexpected argument `agents`
- **AND** stdout is empty
- **AND** the exit code is 2

#### Scenario: Nothing is written
- **WHEN** inside a repository with a session record of a worktree that no longer exists, the user runs `wt doctor`
- **THEN** the record is still in the repository's session store afterwards

### Requirement: Checks and report
A diagnosis SHALL be a list of checks. Each check SHALL have a section, a subject, a status, a message and zero or more hints. The status SHALL be one of `ok` (it works), `warning` (it works, or it is the user's choice, but it needs attention), `error` (a command will fail because of it) and `skipped` (it cannot be checked, and the message says why).

The sections SHALL come in this order: `git`, `shell`, `config`, `repos_root`, `agents`, `integrations`, `launchers`, `profiles`, `aliases`, `external` and `repository`. A section with no check SHALL be left out: `wt doctor` SHALL NOT check anything the configuration does not name, other than the external commands installed on the `PATH`, so with no configuration file, outside a repository and with no external command on the `PATH`, the report SHALL have only `git`, `shell` and `config`.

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

### Requirement: Exit code of a diagnosis
`wt doctor` SHALL exit with code 1 when at least one check is an `error`, and with code 0 otherwise, whatever the warnings and skipped checks. When it exits with 1 without `--json`, it SHALL still write the whole report to stdout, and then one line to stderr: `wt: 1 error found`, or `wt: <n> errors found` (see the `cli-contract` capability, "Human-readable error format"). Interrupted from the terminal, it SHALL exit with 130 as any command does.

#### Scenario: One error
- **WHEN** `agent` is `aider`, the user file contains `[agents.aider]` with `command = ["wt-no-such-agent"]`, and the user runs `wt doctor`
- **THEN** stdout contains the section `agents` with a line that has `error`, `aider` and `wt-no-such-agent`
- **AND** the last line of stdout is `1 error`
- **AND** stderr's last line is `wt: 1 error found`
- **AND** the exit code is 1

### Requirement: Diagnosis as JSON
With `--json`, `wt doctor` SHALL write one `wt.doctor.v1` document to stdout, whatever the result: an object with `schema` `wt.doctor.v1`; `errors` and `warnings`, the number of checks with each of those statuses; and `checks`, an array with one object per check, in the order of the report, with `section`, `subject`, `status` (`ok`, `warning`, `error` or `skipped`), `message` (strings) and `hints` (an array of strings, empty when there is none). The `section` of the repository's checks SHALL be `repository`. When a check is an error, the exit code SHALL be 1 and stderr SHALL be empty (see the `cli-contract` capability, "Machine-readable output"). Failures that are not checks, such as a usage error, SHALL be reported as any command reports them.

#### Scenario: Clean diagnosis as JSON
- **WHEN** no configuration file exists and the user runs `wt doctor --json` through the function outside any repository
- **THEN** stdout parses as a JSON object with `schema` `wt.doctor.v1`, `errors` 0 and `warnings` 0
- **AND** its first check has `section` `git`, `subject` `git` and `status` `ok`
- **AND** the exit code is 0

#### Scenario: Broken configuration as JSON
- **WHEN** the user file contains invalid TOML and the user runs `wt doctor --json`
- **THEN** stdout parses as a JSON object with `schema` `wt.doctor.v1` and `errors` 1
- **AND** it has a check with `section` `config` and `status` `error`
- **AND** stderr is empty
- **AND** the exit code is 1

### Requirement: Git check
The section `git` SHALL have one check, with subject `git`. When no `git` executable is found on the PATH, it SHALL be an error with the message `git not found` and a hint to install git and put it on the PATH, and the section `repository` SHALL be left out. Otherwise its message SHALL be the output of `git version`, and its status SHALL be: `error` when the version is older than 2.36, with a hint naming 2.36, because `wt` cannot list worktrees with it; `warning` when it is 2.36 or 2.37, with a hint naming 2.38, because no branch counts as integrated (see the `git-worktrees` capability, "Git too old to tell integration"); `warning` when the version cannot be read from that output; and `ok` otherwise.

#### Scenario: Git missing
- **WHEN** `git` is not on the PATH and the user runs `wt doctor`
- **THEN** the section `git` has a line with `error` and `git not found`
- **AND** stdout has no section `repository`
- **AND** the exit code is 1

#### Scenario: Git too old to tell integration
- **WHEN** the `git` on the PATH reports `git version 2.37.1` and the user runs `wt doctor` outside any repository
- **THEN** the section `git` has a line with `warning` and `git version 2.37.1`, and a `hint:` line naming 2.38
- **AND** the exit code is 0

#### Scenario: Git too old for wt
- **WHEN** the `git` on the PATH reports `git version 2.30.0` and the user runs `wt doctor`
- **THEN** the section `git` has a line with `error`, and a `hint:` line naming 2.36
- **AND** the exit code is 1

### Requirement: Shell integration check
The section `shell` SHALL have one check, with subject `function`. When the shell integration is active for this run (see the `shell-integration` capability, "Writing the directive"), it SHALL be `ok` with the message `active`. Otherwise it SHALL be a `warning` whose message says that this run did not go through the `wt` function, with a hint showing the installation line of a shell and the file it goes in (see the `shell-integration` capability, "Installation line"): on Windows, the line of `pwsh`; on macOS and Linux, the line of the shell named by the last component of the `SHELL` environment variable when it is `zsh`, `bash` or `fish`, and otherwise the lines of the three.

#### Scenario: Through the function
- **WHEN** the user runs `wt doctor` through the function
- **THEN** the section `shell` has a line with `ok`, `function` and `active`

#### Scenario: Without the function (macOS, Linux)
- **WHEN** on macOS or Linux `SHELL` is `/bin/zsh` and the user runs `git-wt doctor` directly
- **THEN** the section `shell` has a line with `warning` and `function`
- **AND** a `hint:` line contains `eval "$(git-wt shell init zsh)"` and `~/.zshrc`
- **AND** the exit code is 0

#### Scenario: Without the function (Windows)
- **WHEN** on Windows the user runs `git-wt doctor` directly
- **THEN** a `hint:` line of the section `shell` contains `Invoke-Expression (& git-wt shell init pwsh | Out-String)` and `$PROFILE`

### Requirement: Configuration check
The section `config` SHALL have a check with subject `user file` whose message is the path of the user configuration file (see the `config-layers` capability, "User configuration file location"), followed by `(not found, using the defaults)` when the file does not exist, which SHALL still be `ok`. Inside a repository whose current worktree has a `.wt.toml` at its root, it SHALL have a check with subject `repository file` whose message is that file's path.

When reading the configuration fails, as it would make any command that reads configuration fail with exit code 1 (see the `config-layers` capability, "Invalid configuration"), the section SHALL have one `error` check, with subject `config`, whose message is the message that failure would print, and a hint saying that nothing the configuration names was checked; the sections `repos_root`, `agents`, `launchers`, `profiles` and `repository` SHALL then be left out. When it succeeds, each warning that reading the configuration would write to stderr SHALL be one `warning` check of the section, with subject `config` and the warning's text as its message.

#### Scenario: No configuration file
- **WHEN** no user configuration file exists and the user runs `wt doctor`
- **THEN** the section `config` has a line with `ok`, `user file` and the path of the user configuration file followed by `(not found, using the defaults)`

#### Scenario: Invalid configuration
- **WHEN** the user file contains `create_cd = "false"`, `repos_root` is set, and the user runs `wt doctor`
- **THEN** the section `config` has a line with `error` naming `create_cd` and the file
- **AND** stdout has no section `repos_root`, `agents`, `launchers`, `profiles` or `repository`
- **AND** the exit code is 1

#### Scenario: Warning of the configuration
- **WHEN** the user file contains `terminal = "warp"` and the user runs `wt doctor`
- **THEN** the section `config` has a line with `warning` that names `terminal` and `[profiles.<name>]`
- **AND** stderr does not contain `wt: warning:`
- **AND** the exit code is 0

#### Scenario: Repository file
- **WHEN** `.wt.toml` exists at the root of the current worktree and the user runs `wt doctor`
- **THEN** the section `config` has a line with `ok`, `repository file` and the path of that `.wt.toml`

### Requirement: Repository roots check
When `repos_root` is not empty, the section `repos_root` SHALL have one check per root, in the order of `repos_root`, with the root as written as its subject. A root that exists and is a directory SHALL be `ok`, with the expanded path as its message. A root that does not exist or is not a directory, and a root that needs `~` expanded while the home directory is not set, SHALL be a `warning` whose message names the expanded path or the variable, as the `workspace-discovery` capability's warning does ("Repository roots").

#### Scenario: Missing root
- **WHEN** `repos_root` is `["~/GIT", "/Volumes/usb/repos"]`, `~/GIT` is a directory, `/Volumes/usb/repos` does not exist, and the user runs `wt doctor`
- **THEN** the section `repos_root` has a line with `ok` and `~/GIT`, and then a line with `warning` naming `/Volumes/usb/repos`
- **AND** the exit code is 0

### Requirement: Agents in use
The agents in use SHALL be: the agent named by `agent`; the agents named by the `agent` of a profile; every agent whose table `[agents.<name>]` appears in the user file, also to change a field of a preset; and, inside a repository, every agent recorded in the session record of one of its worktrees. The section `agents` SHALL have one check per agent in use that is defined, in alphabetical order, with the agent's name as its subject. A name that a profile or a record gives and that is not a defined agent SHALL NOT be a check of this section: it is reported by "Profiles check" or "Repository check". A preset that is not in use SHALL NOT be checked.

The check SHALL look for the program of the agent: the first element of `command`, and the first element of `resume` when `resume` is not empty and that element is different. A program SHALL be found as the `launchers` capability finds the program of a command entry ("Command launchers"). An element that contains a template expression (see the `path-templates` capability) cannot be found without a worktree: the check SHALL then be `skipped`, with a message naming the element. A program that is not found SHALL make the check an `error`, with a message naming the program and a hint naming the key `agents.<name>.command` or `agents.<name>.resume`. When the programs are found and the agent's `detect` is empty, the check SHALL be `ok`, with the path of the program of `command` as its message. When it is not empty, the check SHALL be the result of "Detecting an agent".

#### Scenario: Presets that are not used
- **WHEN** no configuration file exists, none of the preset agents' programs is on the PATH, and the user runs `wt doctor`
- **THEN** stdout has no section `agents`
- **AND** the exit code is 0

#### Scenario: Default agent not installed
- **WHEN** the user file contains `agent = "codex"`, no `codex` is on the PATH, and the user runs `wt doctor`
- **THEN** the section `agents` has a line with `error`, `codex` and a message naming `codex`
- **AND** a `hint:` line names `agents.codex.command`
- **AND** the exit code is 1

#### Scenario: Agent of a profile
- **WHEN** the user file contains `[profiles.spike]` with `agent = "aider"` and `[agents.aider]` with `command = [<a program that exists>]`, and the user runs `wt doctor`
- **THEN** the section `agents` has a line with `ok`, `aider` and the path of that program

#### Scenario: Agent recorded in a session
- **WHEN** inside a repository whose worktree `feat` records the agent `gemini`, no configuration file exists, no `gemini` is on the PATH, and the user runs `wt doctor`
- **THEN** the section `agents` has a line with `error` and `gemini`

#### Scenario: Program written as a template
- **WHEN** the user file contains `agent = "local"` and `[agents.local]` with `command = ["{repo_path}/bin/agent"]`, and the user runs `wt doctor`
- **THEN** the section `agents` has a line with `skipped`, `local` and `{repo_path}/bin/agent`
- **AND** the exit code is 0

### Requirement: Detecting an agent
To detect an agent whose programs were found, `wt doctor` SHALL run the elements of its `detect` as a command line, without a shell and without rendering them: the first element is the program, found as the program of `command` is, and the rest are its arguments. It SHALL run in the directory `wt doctor` runs in, with `wt`'s environment without `WT_DIRECTIVE_CD_FILE` and `WT_PREVIOUS_DIR`, with the agent's `env` added to it as when the agent runs (see the `agents` capability, "Running an agent"), with empty standard input, and with its standard output and standard error captured, not written to the terminal.

The check SHALL be: `ok` when it exits with code 0, with the first line of its standard output that is not empty, without leading and trailing whitespace and cut to 80 characters, as its message, or `detected` when there is none; `error` when it exits with any other code, with a message naming `detect`, the exit code and the first line of its standard error that is not empty, if any; `error` when its program is not found, with a message naming the program and `detect`; and `error` when it has not exited after 10 seconds, in which case `wt doctor` SHALL stop it, and the message SHALL say that `detect` did not finish in 10 seconds. The `detect` of different agents MAY run at the same time; the order of the report SHALL NOT depend on it.

#### Scenario: Version of an agent
- **WHEN** the user file contains `agent = "fake"` and `[agents.fake]` with `command = [<a program that exists>]` and `detect = [<a program that prints "fake 1.2.3" and exits 0>]`, and the user runs `wt doctor`
- **THEN** the section `agents` has a line with `ok`, `fake` and `fake 1.2.3`

#### Scenario: Agent that does not start
- **WHEN** the agent `fake` of the previous scenario has `detect = [<a program that writes "node 18 is too old" to stderr and exits 1>]` and the user runs `wt doctor`
- **THEN** the section `agents` has a line with `error`, `fake`, `detect`, the exit code 1 and `node 18 is too old`
- **AND** the exit code is 1

#### Scenario: Detect with the agent's environment
- **WHEN** the agent `fake` has `env = { FAKE_HOME = "/opt/fake" }` and `detect = [<a program that prints the value of FAKE_HOME>]`, and the user runs `wt doctor`
- **THEN** the line of `fake` has the message `/opt/fake`

#### Scenario: Detect that does not finish (macOS, Linux)
- **WHEN** on macOS or Linux the agent `fake` has `detect = ["sleep", "60"]` and the user runs `wt doctor`
- **THEN** `wt doctor` exits before `sleep` would have
- **AND** the section `agents` has a line with `error`, `fake` and a message saying that `detect` did not finish in 10 seconds
- **AND** the exit code is 1

### Requirement: Launchers in use
The launchers in use SHALL be: every launcher whose table `[launchers.<name>]` appears in the user file, and the launchers named by the `terminal` or the `editor` of a profile. The section `launchers` SHALL have one check per launcher in use that is defined, in alphabetical order, with the launcher's name as its subject. A name that a profile gives and that is not a defined launcher is reported by "Profiles check". A default entry that is not in use SHALL NOT be checked.

The check SHALL be:

- for a preset entry whose preset is not available on the operating system (see the `launchers` capability, "Presets"): a `warning` whose message names the preset and the operating system;
- for the preset `terminal` on macOS: `ok`, with the message `Terminal`;
- for the preset `warp`: `ok`, with the path of the application as its message, when Warp is installed, and otherwise an `error` whose message says that Warp is not installed. Warp SHALL count as installed on macOS when `/Applications/Warp.app` or `Applications/Warp.app` in the user's home directory exists, and on Windows when the URI scheme `warp` is registered for the user or for the machine;
- for the preset `pwsh` on Windows: as a program `pwsh` would be (below);
- for a command entry: the first element of `command`, found as the `launchers` capability specifies in "Command launchers": `ok` with its path, an `error` naming it and the key `launchers.<name>.command` when it is not found, or `skipped` when it contains a template expression;
- for a plugin entry: the program `wt-launch-<x>`, found as in "Plugin launchers": `ok` with its path, or an `error` naming it.

#### Scenario: Default entries that are not used (macOS)
- **WHEN** on macOS no configuration file exists, Warp is not installed, and the user runs `wt doctor`
- **THEN** stdout has no section `launchers`
- **AND** the exit code is 0

#### Scenario: Editor not installed
- **WHEN** the user file contains `[launchers.code]` with `command = ["wt-no-such-editor", "{path}"]` and the user runs `wt doctor`
- **THEN** the section `launchers` has a line with `error`, `code` and `wt-no-such-editor`
- **AND** a `hint:` line names `launchers.code.command`
- **AND** the exit code is 1

#### Scenario: Plugin not installed
- **WHEN** the user file contains `[launchers.n]` with `plugin = "none"`, no `wt-launch-none` is on the PATH, and the user runs `wt doctor`
- **THEN** the section `launchers` has a line with `error`, `n` and `wt-launch-none`

#### Scenario: Preset of another operating system (macOS)
- **WHEN** on macOS the user file contains `[launchers.win]` with `preset = "pwsh"` and the user runs `wt doctor`
- **THEN** the section `launchers` has a line with `warning`, `win`, `pwsh` and `macOS`
- **AND** the exit code is 0

#### Scenario: Warp of a profile not installed (macOS)
- **WHEN** on macOS the user file contains `[profiles.bugfix]` with `terminal = "warp"`, neither `/Applications/Warp.app` nor `~/Applications/Warp.app` exists, and the user runs `wt doctor`
- **THEN** the section `launchers` has a line with `error`, `warp` and a message saying that Warp is not installed
- **AND** the exit code is 1

### Requirement: Profiles check
The section `profiles` SHALL have one check per profile that the user file defines, in alphabetical order, with the profile's name as its subject. The message of the profile named by `default_profile` SHALL say that it is the default.

A profile's check SHALL be an `error`, with one problem per field named in the message, when its `agent` names no defined agent, its `terminal` names no defined launcher or a launcher that is not a terminal (see the `launchers` capability, "Terminals and editors"), or its `editor` names no defined launcher or a preset entry. When its `terminal` or `editor` names a preset entry whose preset is not available on the operating system, the check SHALL be an `error` for the profile named by `default_profile`, because every new session would fail to open, and a `warning` for any other profile. Otherwise it SHALL be `ok`, with a message that lists the fields the profile declares and their values, or says that the profile is empty. A launcher or an agent that a profile names and that cannot be found on this machine is reported by "Agents in use" and "Launchers in use", not here.

#### Scenario: Profile that names an agent that does not exist
- **WHEN** the user file contains `[profiles.spike]` with `agent = "aidr"` and no agent `aidr` is defined, and the user runs `wt doctor`
- **THEN** the section `profiles` has a line with `error`, `spike`, `profiles.spike.agent` and `aidr`
- **AND** the exit code is 1

#### Scenario: Editor as the terminal of a profile
- **WHEN** the user file contains `[launchers.code]` with `command = ["code", "{path}"]` and `[profiles.p]` with `terminal = "code"`, and the user runs `wt doctor`
- **THEN** the section `profiles` has a line with `error`, `p` and `profiles.p.terminal`

#### Scenario: Profile of another machine (macOS)
- **WHEN** on macOS the user file contains `[launchers.win]` with `preset = "pwsh"` and `[profiles.work]` with `terminal = "win"`, `default_profile` is empty, and the user runs `wt doctor`
- **THEN** the section `profiles` has a line with `warning`, `work` and `pwsh`
- **AND** the exit code is 0

#### Scenario: Default profile of another machine (macOS)
- **WHEN** on macOS the user file contains `[launchers.win]` with `preset = "pwsh"`, `[profiles.work]` with `terminal = "win"` and `default_profile = "work"`, and the user runs `wt doctor`
- **THEN** the section `profiles` has a line with `error` and `work`
- **AND** the exit code is 1

#### Scenario: Profile that works
- **WHEN** the user file contains `[profiles.bugfix]` with `agent = "claude"` and the user runs `wt doctor`
- **THEN** the section `profiles` has a line with `ok`, `bugfix`, `agent` and `claude`

### Requirement: Repository check
Inside a repository, when git was found, the section `repository` SHALL check the repository of the working directory, and only it:

- **`hooks`**: when the repository layer declares hook commands (see the `project-hooks-approval` capability), one check with subject `hooks`: `ok` when every command is approved, with the number of commands as its message, and otherwise a `warning` whose message gives the number of commands not approved and names each with its event, with hints naming `wt hook list` and `wt hook approve`.
- **`worktrees`**: one check with subject `worktrees`: `ok` with the number of worktrees as its message, or, when some worktree is prunable (its directory no longer exists, see the `remove-worktree` capability), a `warning` that names each prunable worktree, with a hint naming `wt prune`.
- **`sessions`**: one check with subject `sessions`: `ok` with the number of session records as its message when none of the following is found, and otherwise one `warning` per kind found, each with subject `sessions`: records whose worktree git no longer knows, named by their directory in the store, with a hint saying that `wt prune` archives them; records that cannot be read, each named by its worktree and its file, with the reason; and records that name a profile or an agent that is not defined, each named by its worktree and the name.

#### Scenario: Hook not approved
- **WHEN** `.wt.toml` sets `post-create = ["npm ci"]`, not approved, and the user runs `wt doctor`
- **THEN** the section `repository` has a line with `warning`, `hooks`, `post-create` and `npm ci`
- **AND** a `hint:` line names `wt hook approve`
- **AND** the exit code is 0

#### Scenario: Record of a worktree removed by hand
- **WHEN** the linked worktree `feat` has a session record, and `feat` was removed with `git worktree remove`, and the user runs `wt doctor` inside the repository
- **THEN** the section `repository` has a line with `warning` and `sessions` naming the record of `feat`
- **AND** a `hint:` line names `wt prune`

#### Scenario: Worktree whose directory is gone
- **WHEN** the directory of the linked worktree `feat` was deleted without git, and the user runs `wt doctor` inside the repository
- **THEN** the section `repository` has a line with `warning`, `worktrees` and `feat`
- **AND** a `hint:` line names `wt prune`

#### Scenario: Recorded profile that no longer exists
- **WHEN** the worktree `feat` records the profile `old`, no profile `old` is defined, and the user runs `wt doctor` inside the repository
- **THEN** the section `repository` has a line with `warning`, `sessions`, `feat` and `old`

#### Scenario: Nothing to report in a repository
- **WHEN** inside a repository with no `.wt.toml` and no prunable worktree or stale record, the user runs `wt doctor`
- **THEN** the section `repository` has a line with `ok` and `worktrees`, and a line with `ok` and `sessions`
- **AND** it has no line with `hooks`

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

### Requirement: Integrations check
The section `integrations` SHALL have one check per agent in use (see "Agents in use") whose name is an integration of the `agent-integrations` capability (`claude`, `codex`, `copilot`, `gemini` or `opencode`), in alphabetical order, with the agent's name as its subject, and SHALL then have, when at least one of those integrations is installed, one check with the subject `git-wt`. An agent in use that is not an integration SHALL NOT be a check of this section.

The check of an integration SHALL read its file (see the `agent-integrations` capability, "Integration files") and SHALL be: `skipped`, with the message `not installed` and a hint naming `wt agent install <name>`, when the file does not exist or has no entry of `wt`; `ok`, with the file's path as its message, when its entries of `wt` are those that `wt agent install` would write; a `warning` saying that the integration is out of date, with a hint naming `wt agent install <name>`, when they differ; and a `warning` naming the file when it cannot be read or is not valid JSON. The `ok` check of `codex` SHALL have a hint saying that Codex runs new hooks only after they are approved with `/hooks`.

The check `git-wt` SHALL be `ok`, with the path of the program as its message, when a program named `git-wt` is found on the `PATH` as `wt doctor` sees it; otherwise it SHALL be an `error` saying that the installed hooks cannot run `git-wt`, with a hint to put the directory of `git-wt` on the `PATH`. `wt doctor` SHALL NOT run the hooks or `git-wt`.

#### Scenario: Integration installed
- **WHEN** the user file contains `agent = "claude"`, the user ran `wt agent install claude`, `git-wt` is on the `PATH`, and the user runs `wt doctor`
- **THEN** the section `integrations` has a line with `ok`, `claude` and the path of `<home>/.claude/settings.json`
- **AND** a line with `ok` and `git-wt`

#### Scenario: Integration not installed
- **WHEN** the user file contains `agent = "gemini"`, `<home>/.gemini/settings.json` has no entry of `wt`, and the user runs `wt doctor`
- **THEN** the section `integrations` has a line with `skipped`, `gemini` and `not installed`
- **AND** a `hint:` line names `wt agent install gemini`
- **AND** the section has no line with `git-wt`
- **AND** the exit code is 0

#### Scenario: Integration out of date
- **WHEN** the user file contains `agent = "claude"`, `<home>/.claude/settings.json` has under `Stop` a handler with the command `git-wt agent hook claude old-event`, and the user runs `wt doctor`
- **THEN** the section `integrations` has a line with `warning` and `claude`
- **AND** a `hint:` line names `wt agent install claude`

#### Scenario: git-wt not on the PATH
- **WHEN** the user file contains `agent = "copilot"`, the user ran `wt agent install copilot`, no directory of `PATH` holds `git-wt`, and the user runs `wt doctor` with `wt` started by its path
- **THEN** the section `integrations` has a line with `error` and `git-wt`
- **AND** the exit code is 1

#### Scenario: Agent without integration
- **WHEN** the user file contains `agent = "aider"` and `[agents.aider]` with `command = [<a program that exists>]`, and the user runs `wt doctor`
- **THEN** stdout has no section `integrations`
