## MODIFIED Requirements

### Requirement: Resume command line
`wt resume` SHALL take at most one argument, `<target>`, and these flags: `--agent` (short form `-a`), which takes an optional value written `--agent=<name>` or `-a<name>`; `--fresh`; `--no-agent`; `--no-hooks`; `--all-repos`; `--in <launcher>`; and `--editor`, which takes a value written `--editor=<launcher>` (see the `launchers` capability). These SHALL be usage errors (exit 2), detected before anything is read or changed: `--no-agent` with `--agent` or with `--fresh`; `--json` without `--no-agent`, with a hint naming `--no-agent` and `wt session show`; `--all-repos` with a `<target>`; a second argument; when `--agent` is given without a value and the second argument follows the rule of agent names (see the `agents` capability), that second argument, with a hint naming `--agent=<that argument>`; and the launcher errors of the `launchers` capability, "Terminals and editors".

#### Scenario: Agent and no agent
- **WHEN** the user runs `wt resume feat --agent --no-agent`
- **THEN** the exit code is 2
- **AND** the shell's working directory does not change

#### Scenario: JSON with an agent
- **WHEN** the user runs `wt resume feat --json`
- **THEN** stderr parses as a JSON object with `schema` `wt.error.v1` and `code` 2
- **AND** its hints name `--no-agent` and `wt session show`
- **AND** the exit code is 2

#### Scenario: Agent name as a second argument
- **WHEN** the user runs `wt resume feat --agent codex`
- **THEN** stderr has a `hint:` line naming `--agent=codex`
- **AND** the exit code is 2

#### Scenario: Unknown launcher for resume
- **WHEN** the user runs `wt resume feat --in nope` through the function
- **THEN** stderr names `nope` as an unknown launcher
- **AND** no hook runs
- **AND** the exit code is 2

### Requirement: Resume target
`wt resume <target>` SHALL resolve `<target>` as `wt cd` does (see the `navigate` capability, "Targets" and "Resolving a name"), with the same errors and exit codes, ambiguity (exit 4) included, except that `-` SHALL be a usage error (exit 2). A target that resolves to a repository SHALL designate its main worktree. A target that designates no worktree, such as a bare repository, SHALL fail with exit code 3. A worktree whose directory no longer exists SHALL fail as `wt cd` does for a missing destination. Without `--in`, `wt resume` SHALL require the shell integration, and fail without it, as the `navigate` capability specifies for `wt cd` ("Shell integration required"); with `--in`, it SHALL NOT require it.

#### Scenario: Worktree of another repository
- **WHEN** `repos_root` is `["<root>"]`, `<root>/api` has the linked worktree `feat`, and from inside `<root>/web` the user runs `wt resume api:feat --no-agent` through the function
- **THEN** the shell's working directory is the path of `api:feat`
- **AND** the exit code is 0

#### Scenario: Previous directory
- **WHEN** the user runs `wt resume -`
- **THEN** the exit code is 2

#### Scenario: Unknown target
- **WHEN** no worktree or repository matches `nope` and the user runs `wt resume nope` through the function
- **THEN** the exit code is 3

#### Scenario: Without the function
- **WHEN** the user runs `git-wt resume feat` in a shell that did not load the script
- **THEN** stderr's first line is `wt: shell integration is not active`
- **AND** the exit code is 1

#### Scenario: Another terminal without the function
- **WHEN** the user file defines a terminal launcher `rec` that records its arguments, and the user runs `git-wt resume feat --in rec` in a shell that did not load the script
- **THEN** `rec` recorded the argv of the session `feat`
- **AND** the exit code is 0

### Requirement: Resuming a session
`wt resume` SHALL, in this order: resolve the target; choose the agent to run (see "Agent of a resume") and the launchers of `--in` and `--editor`, with their checks (see the `launchers` capability), failing before anything else is done; run the `pre-cd` hook in the worktree; write the worktree's root as the directive (see the `shell-integration` capability), except with `--in`; set `last_used`, and `agent` when `--agent` is given, in the worktree's record; print the brief (see "Brief") to stdout, except with `--in`; launch the editor of `--editor`, if any; with `--in`, launch the terminal, with the argv of the session and the chosen agent (see the `launchers` capability, "Session argv"); print, without `--json`, the line `launched <title> in <launcher>` after each launch, where `<title>` is the launch's title (see the `launchers` capability, "Values of a launch"); start the `post-cd` hook; and, without `--in`, run the agent, if any. Hooks SHALL run as for `wt cd`, with the same values, and `--no-hooks` SHALL run neither. When the `pre-cd` hook fails or is interrupted, `wt resume` SHALL fail as `wt cd` does, without writing the directive, changing the record, printing the brief, launching or running the agent. When the record cannot be read, `wt resume` SHALL fail with exit code 1 before running any hook, with a message naming the record and the reason, as `wt mark` does (see the `branch-state` capability, "Reading a record"). When the record cannot be written, `wt resume` SHALL write a warning naming the worktree and the record and SHALL go on. When a launch fails (see the `launchers` capability, "Launch failures"), `wt resume` SHALL exit 1 without starting the `post-cd` hook or running the agent. With `--in`, or without an agent to run, `wt resume` SHALL exit 0.

#### Scenario: Resume without an agent
- **WHEN** the worktree `feat` has no agent in its record and the user runs `wt resume feat` through the function
- **THEN** the shell's working directory is the path of `feat`
- **AND** stdout is the brief of `feat`
- **AND** no agent runs
- **AND** the exit code is 0

#### Scenario: Hooks around the resume
- **WHEN** `hooks.pre-cd` is `["echo {name}> {repo_path}/pre.txt"]` and the user runs `wt resume feat --no-agent` through the function
- **THEN** the main worktree has the file `pre.txt`, which contains `feat`

#### Scenario: Pre-cd hook fails
- **WHEN** `hooks.pre-cd` is `["exit 1"]`, the session `feat` has the agent `claude`, and the user runs `wt resume feat` through the function
- **THEN** the shell's working directory does not change
- **AND** no agent runs
- **AND** the exit code is 7

#### Scenario: Unreadable record
- **WHEN** the record of `feat` contains `not = [toml` and the user runs `wt resume feat` through the function
- **THEN** stderr's first line names `<git-common-dir>/wt/sessions/feat/session.toml`
- **AND** the shell's working directory does not change
- **AND** the exit code is 1

#### Scenario: Resume in another terminal
- **WHEN** the repository `api` has the linked worktree `feat` with the agent `claude`, the user file defines a terminal launcher `rec` that records its arguments, and the user runs `wt resume feat --in rec` through the function
- **THEN** stdout is `launched api:feat in rec`
- **AND** the shell's working directory does not change
- **AND** no agent runs in the user's terminal
- **AND** `rec` recorded arguments that end with `--agent=claude`
- **AND** `wt session show feat --json` has a `last_used` within a few seconds of the current time
- **AND** the exit code is 0

#### Scenario: Resume with an editor
- **WHEN** the user file contains `[launchers.ed]` with `command = [<a program that writes its arguments to a file>, "{path}"]` and the user runs `wt resume feat --editor=ed --no-agent` through the function
- **THEN** the shell's working directory is the path of `feat`
- **AND** stdout is the brief of `feat` followed by the line `launched <repo>:feat in ed`
- **AND** the file contains the path of `feat`

#### Scenario: Launch fails during a resume
- **WHEN** the session `feat` has the agent `claude`, the launcher `b` is a plugin that exits with 3, and the user runs `wt resume feat --editor=b` through the function
- **THEN** the shell's working directory is the path of `feat`
- **AND** no agent runs
- **AND** the exit code is 1

### Requirement: Dry run of resume
With `--dry-run`, `wt resume` SHALL resolve the target, choose the agent and the launchers and perform every check, with the same errors and exit codes, SHALL read the worktree's state, and SHALL NOT run a hook, write the directive, change a record, write a file for a launcher, launch, or run an agent. On success it SHALL print to stdout, in this order: the lines of the `pre-cd` hook; without `--in`, `would change directory to <path>` and the brief; `would launch <title> in <launcher>` for the launcher of `--editor`, if any, and then for that of `--in`, if any; the lines of the `post-cd` hook; and, without `--in`, `would run <command line>` with the agent's command line as the interpreter would receive it, when there is an agent to run; and exit 0. The lines of a hook SHALL be those the `hooks` capability specifies for a dry run. With `--json` (and `--no-agent`), it SHALL print only the `wt.session.v1` document that it would print without `--dry-run`.

#### Scenario: Preview a resume
- **WHEN** no hooks are configured, the session `feat` has the agent `claude` with its preset `resume`, and the user runs `wt resume feat --dry-run` through the function
- **THEN** stdout's first line is `would change directory to <path of feat>`
- **AND** stdout's last line is `would run claude --continue`
- **AND** the shell's working directory does not change
- **AND** `wt session show feat --json` has the same `last_used` as before

#### Scenario: Preview a resume in another terminal
- **WHEN** no hooks are configured, the repository `api` has the linked worktree `feat`, the user file defines the terminal launcher `rec`, and the user runs `wt resume feat --in rec --dry-run` through the function
- **THEN** stdout is `would launch api:feat in rec`
- **AND** `rec` did not run

### Requirement: Completions of resume and session
Completions SHALL offer, for the `<target>` of `wt resume`, what they offer for the `<target>` of `wt cd`, without `-`; for the value of `--agent` of `wt resume` and of `wt session run`, the defined agents, as for `wt create`; for the value of `--in` of `wt resume`, the defined launchers that are terminals, and for the value of `--editor`, those that are command or plugin entries (see the `launchers` capability, "Terminals and editors"); for `wt session`, its subcommands `run` and `show`; and for the `<target>` of `wt session show` and of `wt session run`, what they offer for `wt mark`. They SHALL never offer file names, and requesting a completion SHALL never write to the terminal or change a record.

#### Scenario: Agents for resume
- **WHEN** no agent is defined in the user file and the user requests completions for `wt resume feat --agent=`
- **THEN** `claude`, `codex`, `copilot`, `gemini` and `opencode` are offered

#### Scenario: Launchers for resume (macOS)
- **WHEN** on macOS the user file contains `[launchers.code]` with `command = ["code", "{path}"]`, and the user requests completions for `wt resume feat --in `
- **THEN** `terminal` and `warp` are offered
- **AND** `code` is not offered

#### Scenario: Editors for resume (macOS)
- **WHEN** on macOS the user file contains `[launchers.code]` with `command = ["code", "{path}"]`, and the user requests completions for `wt resume feat --editor=`
- **THEN** `code` is offered
- **AND** `warp` is not offered

## ADDED Requirements

### Requirement: Session run command line
`wt session run <target>` SHALL take exactly one `<target>` and these flags: `--agent` (short form `-a`), which takes an optional value written `--agent=<name>` or `-a<name>`; `--fresh`; and `--no-agent`. These SHALL be usage errors (exit 2): a missing `<target>` or an extra argument; `--no-agent` with `--agent` or with `--fresh`; `--json`; and the agent errors of the `agents` capability, "Selecting an agent". `wt session run` is the command a launcher runs in a new terminal (see the `launchers` capability, "Session argv"), and the user can run it too.

#### Scenario: Run without a target
- **WHEN** the user runs `wt session run < /dev/null`
- **THEN** stderr reports the missing `<target>` argument
- **AND** the exit code is 2

#### Scenario: Run as JSON
- **WHEN** the user runs `wt session run feat --json < /dev/null`
- **THEN** the exit code is 2

### Requirement: Running a session
`wt session run <target>` SHALL resolve `<target>` as for `wt mark` (see the `branch-state` capability, "Target of mark and var"), with the same errors and exit codes; a worktree whose directory no longer exists SHALL fail with exit code 3. It SHALL print the session's brief (see "Brief") to stdout, and SHALL then run the agent that "Agent of a resume" chooses, with the same precedence, errors and command line, in the worktree's root, in the foreground, as the `agents` capability specifies ("Running an agent"). It SHALL NOT run a hook, write the directive, change the record or need the shell integration. When it starts no shell (see "Shell after a session"), it SHALL exit with the agent's exit code, with 0 when there is no agent to run, and with the exit code of the failure otherwise.

#### Scenario: Run the session's agent
- **WHEN** the user file contains `[agents.echo]` with `command = ["echo", "new"]` and `resume = ["echo", "again", "{name}"]`, the session `feat` has the agent `echo`, and the user runs `git-wt -C <path of feat> session run @ < /dev/null`
- **THEN** stdout starts with the brief of `feat`
- **AND** stdout ends with `again feat`
- **AND** the exit code is 0

#### Scenario: Run a new conversation
- **WHEN** the agent `echo` of the previous scenario is defined and the user runs `wt session run feat --agent=echo --fresh < /dev/null`
- **THEN** stdout ends with `new`
- **AND** `wt session show feat --json` has the same `agent` and `last_used` as before

#### Scenario: Run without an agent
- **WHEN** the user runs `wt session run feat --no-agent < /dev/null`
- **THEN** stdout is the brief of `feat`
- **AND** the exit code is 0

#### Scenario: Run in a missing worktree
- **WHEN** the directory of the worktree `feat` was deleted and the user runs `wt session run feat < /dev/null`
- **THEN** the exit code is 3

### Requirement: Shell after a session
When the standard input and the standard output of `wt session run` are both terminals, once the agent exits, or once the brief is printed when there is no agent to run, or once a failure after the flags were parsed is written to stderr, `wt session run` SHALL start the user's shell in the foreground, with the worktree's root as its working directory, or with its own working directory when the session could not be resolved: on macOS and Linux, the program named by `SHELL`, with the single argument `-l`, or `/bin/sh` when `SHELL` is unset or empty; on Windows, `pwsh` with the single argument `-NoLogo`. The shell SHALL receive `wt`'s environment without `WT_DIRECTIVE_CD_FILE` and `WT_PREVIOUS_DIR`, and `wt` SHALL exit with the shell's exit code. When the shell cannot be started, `wt` SHALL write a message naming it and exit 1. When the standard input or the standard output is not a terminal, no shell SHALL start.

#### Scenario: Shell after the agent (macOS, Linux)
- **WHEN** on macOS or Linux `SHELL` names a program that records its arguments and its working directory and exits 0, the session `feat` has an agent whose `resume` exits with 4, and the user runs `wt session run feat` with stdin and stdout in a terminal
- **THEN** the program recorded the argument `-l` and the path of `feat`
- **AND** it ran after the agent
- **AND** the exit code is 0

#### Scenario: Shell after a failure (macOS, Linux)
- **WHEN** on macOS or Linux `SHELL` names the recording program of the previous scenario, the record of `feat` names the agent `aider`, which is not defined, and the user runs `wt session run feat` with stdin and stdout in a terminal
- **THEN** stderr names `aider` and `feat`
- **AND** the program recorded the path of `feat`

#### Scenario: No terminal, no shell
- **WHEN** `SHELL` names the recording program and the user runs `wt session run feat --no-agent < /dev/null`
- **THEN** the program did not run
