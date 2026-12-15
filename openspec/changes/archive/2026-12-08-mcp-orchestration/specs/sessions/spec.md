## MODIFIED Requirements

### Requirement: Resume command line
`wt resume` SHALL take at most one argument, `<target>`, and these flags: `--agent` (short form `-a`), which takes an optional value written `--agent=<name>` or `-a<name>`; `--fresh`; `--prompt`, which takes a value written `--prompt=<task>` (see the `agents` capability, "Task of an agent"); `--no-agent`; `--no-hooks`; `--all-repos`; `--in <launcher>`; `--editor`, which takes a value written `--editor=<launcher>` (see the `launchers` capability); `--profile <profile>` (see the `profiles` capability, "Selecting a profile"); and `--no-launch` (see the `profiles` capability, "Opening nothing"). These SHALL be usage errors (exit 2), detected before anything is read or changed: `--no-agent` with `--agent`, with `--fresh` or with `--prompt`; the task errors of the `agents` capability, "Task of an agent"; `--json` without `--no-agent`, with a hint naming `--no-agent` and `wt session show`; `--all-repos` with a `<target>`; `--no-launch` with `--in` or with `--editor`; an unknown `--profile`; a second argument; when `--agent` is given without a value and the second argument follows the rule of agent names (see the `agents` capability), that second argument, with a hint naming `--agent=<that argument>`; and the launcher errors of the `launchers` capability, "Terminals and editors".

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

#### Scenario: Task without an agent
- **WHEN** the user runs `wt resume feat --no-agent --prompt=go`
- **THEN** the exit code is 2
- **AND** the shell's working directory does not change

### Requirement: Agent of a resume
The agent that `wt resume` runs SHALL be, in this order of precedence: none with `--no-agent`; the agent `--agent` selects, chosen as the `agents` capability specifies ("Selecting an agent"), with its usage errors (exit 2); the agent named by the record's `agent`; the agent of the session's profile, when the record names no agent and the profile declares `agent` (see the `profiles` capability, "Agent of a profile"), with the error that capability specifies when it is not defined; and none otherwise. An agent named by the record that is not a defined agent SHALL fail with exit code 1, before any hook runs, with a message naming the agent and the worktree, and hints naming `--agent=<name>` and `--no-agent` and listing the defined agents in alphabetical order. The command line SHALL be the agent's `resume`; its `command` when `--fresh` or `--prompt` is given or its `resume` is empty; and, with `--prompt`, its `command` with the task (see the `agents` capability, "Task of an agent"). With `--in`, the task SHALL reach the new terminal in a file, as the `create-worktree` capability specifies for `wt create --in` ("Launching the worktree"). `--fresh` without an agent to run SHALL do nothing more. The agent SHALL run as the `agents` capability specifies ("Running an agent"), in the worktree's root, with the variables of the hooks of `cd` and the values of that worktree, and `wt resume` SHALL exit with the agent's exit code.

#### Scenario: Resume the session's agent
- **WHEN** the user file contains `[agents.echo]` with `command = ["echo", "new"]` and `resume = ["echo", "again", "{name}"]`, the user ran `wt create feat --agent=echo`, and the user runs `wt resume feat` through the function
- **THEN** stdout ends with `again feat`
- **AND** the exit code is 0

#### Scenario: Fresh start
- **WHEN** the session `feat` has the agent `echo` of the previous scenario and the user runs `wt resume feat --fresh`
- **THEN** stdout ends with `new`

#### Scenario: Agent without resume
- **WHEN** the user file contains `[agents.once]` with `command = ["echo", "started"]`, the session `feat` has the agent `once`, and the user runs `wt resume feat`
- **THEN** stdout ends with `started`

#### Scenario: Give an agent to an existing worktree
- **WHEN** the worktree `old` has no record, `agent` is `claude`, and the user runs `wt resume old --agent` through the function
- **THEN** the `claude` agent's `resume` runs in `old`
- **AND** `wt session show old --json` has `"agent": "claude"`

#### Scenario: Agent removed from the configuration
- **WHEN** the record of `feat` has `agent = "aider"`, no agent `aider` is defined, and the user runs `wt resume feat` through the function
- **THEN** stderr names `aider` and `feat`
- **AND** stderr has `hint:` lines naming `--agent=<name>` and `--no-agent`
- **AND** the shell's working directory does not change
- **AND** the exit code is 1

#### Scenario: Exit code of the agent
- **WHEN** the session `feat` has an agent whose `resume` exits with 4 and the user runs `wt resume feat` through the function
- **THEN** the shell's working directory is the path of `feat`
- **AND** the exit code is 4

#### Scenario: Agent of the session's profile
- **WHEN** the user file contains `[agents.echo]` with `command = ["echo", "new"]` and `resume = ["echo", "again"]` and `[profiles.p]` with `agent = "echo"`, the user ran `wt create feat --profile p --no-agent`, and runs `wt resume feat` through the function
- **THEN** stdout ends with `again`

#### Scenario: Resume in another terminal with a task
- **WHEN** the session `feat` has the agent `claude`, the user file defines a terminal launcher `rec` that records its arguments, and the user runs `wt resume feat --in rec --prompt="add the test"` through the function
- **THEN** `rec` recorded arguments that end with `--agent=claude`, `--fresh` and `--prompt-file=<path>`
- **AND** the file at `<path>` contains `add the test`

### Requirement: Session run command line
`wt session run <target>` SHALL take exactly one `<target>` and these flags: `--agent` (short form `-a`), which takes an optional value written `--agent=<name>` or `-a<name>`; `--fresh`; `--prompt-file`, which takes a value written `--prompt-file=<path>`; and `--no-agent`. These SHALL be usage errors (exit 2): a missing `<target>` or an extra argument; `--no-agent` with `--agent`, with `--fresh` or with `--prompt-file`; an empty `--prompt-file`; `--json`; and the agent errors of the `agents` capability, "Selecting an agent". `wt session run` is the command a launcher runs in a new terminal (see the `launchers` capability, "Session argv"), and the user can run it too.

#### Scenario: Run without a target
- **WHEN** the user runs `wt session run < /dev/null`
- **THEN** stderr reports the missing `<target>` argument
- **AND** the exit code is 2

#### Scenario: Run as JSON
- **WHEN** the user runs `wt session run feat --json < /dev/null`
- **THEN** the exit code is 2

#### Scenario: Run a task without an agent
- **WHEN** the user runs `wt session run feat --no-agent --prompt-file=task.txt < /dev/null`
- **THEN** the exit code is 2
- **AND** `task.txt` still exists

### Requirement: Running a session
`wt session run <target>` SHALL resolve `<target>` as for `wt mark` (see the `branch-state` capability, "Target of mark and var"), with the same errors and exit codes; a worktree whose directory no longer exists SHALL fail with exit code 3. It SHALL print the session's brief (see "Brief") to stdout, and SHALL then run the agent that "Agent of a resume" chooses, with the same precedence, errors and command line, in the worktree's root, in the foreground, as the `agents` capability specifies ("Running an agent"). With `--prompt-file`, before it prints the brief, it SHALL read the file as the agent's task, as UTF-8 text without its trailing line breaks, and SHALL delete it, so that the task runs once; the agent SHALL then start with that task (see the `agents` capability, "Task of an agent"), as with `--fresh`. A file that cannot be read SHALL fail with exit code 1 and a message naming it; a task the `agents` capability does not accept SHALL fail as a usage error (exit 2), with the file deleted. It SHALL NOT run a hook, write the directive, change the record or need the shell integration. When it starts no shell (see "Shell after a session"), it SHALL exit with the agent's exit code, with 0 when there is no agent to run, and with the exit code of the failure otherwise.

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

#### Scenario: Run with a task
- **WHEN** the user file contains `[agents.echo]` with `command = ["echo", "new"]`, `resume = ["echo", "again"]` and `prompt = ["{prompt}"]`, the file `task.txt` contains `fix it` and a line break, and the user runs `wt session run feat --agent=echo --prompt-file=task.txt < /dev/null`
- **THEN** stdout ends with `new fix it`
- **AND** `task.txt` no longer exists

#### Scenario: Missing task file
- **WHEN** the user runs `wt session run feat --agent=claude --prompt-file=nope.txt < /dev/null`
- **THEN** stderr names `nope.txt`
- **AND** no agent runs
- **AND** the exit code is 1
