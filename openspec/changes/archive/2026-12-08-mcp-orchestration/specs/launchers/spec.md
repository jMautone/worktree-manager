## MODIFIED Requirements

### Requirement: Session argv
When `wt` launches a terminal for a session, the argv it gives the launcher SHALL be: the absolute path of the `git-wt` executable that is running; `-C` and the worktree's root, as an absolute path in the operating system's native form; `session`, `run` and `@`; and then, to run an agent with its resume command line, `--agent=<name>`; to run an agent with its start command line, `--agent=<name>` and `--fresh`; to run it with a task (see the `agents` capability, "Task of an agent"), `--agent=<name>`, `--fresh` and `--prompt-file=<path>`, where `<path>` is the absolute path of the file of the task; or, to run no agent, `--no-agent`. The argv SHALL NOT contain the agent's command line or the text of a task. When `wt` launches an editor, the argv SHALL be empty.

#### Scenario: Argv of a resume (macOS, Linux)
- **WHEN** on macOS or Linux the user file contains `[launchers.rec]` with `command = [<a program that records its arguments>, "{argv}"]`, the session `feat` has the agent `claude`, and the user runs `wt resume feat --in rec`
- **THEN** the recorded arguments are the path of `git-wt`, `-C`, the path of `feat`, `session`, `run`, `@` and `--agent=claude`

#### Scenario: Argv of a create without an agent
- **WHEN** the launcher `rec` of the previous scenario is defined and the user runs `wt create feat --in rec`
- **THEN** the recorded arguments end with `session`, `run`, `@` and `--no-agent`

### Requirement: Command launchers
To launch a command entry, `wt` SHALL render each element of `command` with the values of the launch, replacing an element `{argv}` with the elements of the argv, in order, or with nothing for an editor. Before anything is fetched, created, moved or run, `wt` SHALL check that the first rendered element is a program it can find: a path to an existing file, or a name found in the directories of `PATH` (with the extensions of `PATHEXT` on Windows); otherwise it SHALL fail with exit code 1 and a message naming the launcher and the program. To launch, `wt` SHALL run the rendered elements as an agent's command line runs (see the `agents` capability, "Running an agent"), with the worktree's root as the working directory, but detached from `wt`'s terminal as a background hook runs (see the `hooks` capability, "Background hooks"): `wt` SHALL NOT wait for it, its standard input SHALL be empty, and its output and errors SHALL go to `<git-common-dir>/wt/logs/<name|sanitize>/launch.log`, which each launch for that worktree overwrites. The launch SHALL succeed when the process starts. The program SHALL receive the environment of "Environment of a launch".

#### Scenario: Editor opens the folder
- **WHEN** the user file contains `[launchers.ed]` with `command = [<a program that writes its arguments to a file>, "{path}"]` and the user runs `wt create feat --editor=ed`
- **THEN** the file contains the path of `feat`, as the only argument
- **AND** the exit code is 0

#### Scenario: wt does not wait for the launcher (macOS, Linux)
- **WHEN** on macOS or Linux the user file contains `[launchers.slow]` with `command = ["sleep", "30", "{argv}"]` and the user runs `wt create feat --in slow`
- **THEN** `wt` exits with exit code 0 before `sleep` does

#### Scenario: Program that does not exist
- **WHEN** the user file contains `[launchers.x]` with `command = ["wt-no-such-terminal", "{argv}"]` and the user runs `wt create feat --in x`
- **THEN** stderr names `x` and `wt-no-such-terminal`
- **AND** no worktree `feat` exists afterwards
- **AND** the exit code is 1

#### Scenario: Output of the launcher
- **WHEN** the user file contains `[launchers.loud]` with `command = [<a program that prints hello>, "{argv}"]`, and the user runs `wt create feat --in loud`
- **THEN** stdout and stderr of `wt` do not contain `hello`
- **AND** `<git-common-dir>/wt/logs/feat/launch.log` contains `hello` once the program exits

## ADDED Requirements

### Requirement: Environment of a launch
Every launch, of a preset, a command entry or a plugin, SHALL give the process it starts `wt`'s environment without `WT_DIRECTIVE_CD_FILE`, `WT_PREVIOUS_DIR`, `WT_SESSION`, `WT_SESSION_DIR` and `WT_CONTEXT_FILE`; on Windows, names SHALL be compared ignoring letter case. A terminal opened from inside a session, by the user or by an agent through the MCP server, is the launched session's own, and SHALL NOT carry the variables of the session it was opened from (see the `session-context` capability, "Session environment").

#### Scenario: Launch from inside a session
- **WHEN** the user file contains `[launchers.rec]` with `command = [<a program that records its environment>, "{argv}"]`, and with `WT_SESSION=repo:lead` and `WT_CONTEXT_FILE=/x/context.md` in its environment the user runs `wt resume feat --in rec`
- **THEN** the recorded environment contains neither `WT_SESSION` nor `WT_CONTEXT_FILE`

#### Scenario: Agent of the launched session (macOS, Linux)
- **WHEN** on macOS or Linux the user file contains `[agents.envtest]` with `command = [<a command that records its environment>]` and a launcher `rec` that runs its argv, and with `WT_SESSION=repo:lead` in its environment the user runs `wt create feat --in rec --agent=envtest`
- **THEN** the environment that `envtest` recorded has `WT_SESSION=repo:feat`
