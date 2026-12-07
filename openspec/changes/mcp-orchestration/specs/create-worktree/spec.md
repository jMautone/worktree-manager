## MODIFIED Requirements

### Requirement: Arguments and flags
`wt create` SHALL take exactly one argument, `<name>`, which may also be written `<repo>:<name>` (see "Repository"), and SHALL accept these flags besides the global ones:

| Flag | Meaning |
|---|---|
| `-b`, `--branch <branch>` | the branch to create, used as given |
| `--base <ref>` | the revision the new branch starts at |
| `-x <cmd>` | a command to run in the new worktree |
| `-a`, `--agent[=<agent>]` | an agent to run in the new worktree (see "Running an agent"); without `<agent>`, the default agent |
| `--cd` | move the shell into the new worktree |
| `--no-cd` | do not move the shell |
| `--no-hooks` | run no hook (see the `hooks` capability) |
| `--in <launcher>` | open the new worktree in another terminal, which runs its session (see "Launching the worktree") |
| `--editor=<launcher>` | open the new worktree's folder in an editor (see "Launching the worktree") |
| `--profile <profile>` | the profile of the new session (see the `profiles` capability) |
| `--no-agent` | run no agent, not even the profile's (see the `profiles` capability, "Agent of a profile") |
| `--no-launch` | open neither the terminal nor the editor of the profile (see the `profiles` capability, "Opening nothing") |
| `--prompt=<task>` | start the agent with a task (see the `agents` capability, "Task of an agent") |

In the form `<repo>:<name>`, the text before the first `:` is the repository and the rest is the name, and the rules below for `<name>` apply to that name. These SHALL be usage errors, with exit code 2, detected before anything is fetched, created or run: a missing `<name>` or an extra argument; an empty `<name>`, including the empty name of `<repo>:`; an empty repository, as in `:feat`; a `<name>` with a component, separated by `/` or `\`, equal to `.` or `..`; `--cd` together with `--no-cd`; `-x` with an empty command; `-x` together with `--json`; `--agent` together with `-x` or with `--json`; `--in` together with `--cd` or with `-x`; `--no-agent` together with `--agent` or with `-x`; `--no-launch` together with `--in` or with `--editor`; `--prompt` together with `-x` or with `--no-agent`; the task errors of the `agents` capability, "Task of an agent"; an unknown `--profile` (see the `profiles` capability, "Selecting a profile"); the agent errors of the `agents` capability, "Selecting an agent"; and the launcher errors of the `launchers` capability, "Terminals and editors". Because `<agent>` is optional, it SHALL be written attached to the flag (`--agent=codex`, `-acodex`): in `wt create feat --agent codex`, `codex` is an extra argument, and the usage error SHALL carry a hint showing `--agent=codex`.

#### Scenario: No name
- **WHEN** the user runs `wt create`
- **THEN** stderr reports the missing `<name>` argument
- **AND** the exit code is 2

#### Scenario: Name that escapes its directory
- **WHEN** the user runs `wt create ../x -b fix`
- **THEN** stderr names `../x`
- **AND** nothing is created
- **AND** the exit code is 2

#### Scenario: Contradictory flags
- **WHEN** the user runs `wt create feat --cd --no-cd`
- **THEN** the exit code is 2
- **AND** nothing is created

#### Scenario: Command with JSON
- **WHEN** the user runs `wt create feat -x claude --json`
- **THEN** stderr is a `wt.error.v1` document with `code` 2
- **AND** nothing is created

#### Scenario: Repository without a name
- **WHEN** the user runs `wt create api:`
- **THEN** stderr reports the empty name
- **AND** nothing is created
- **AND** the exit code is 2

#### Scenario: Name without a repository
- **WHEN** the user runs `wt create :feat`
- **THEN** stderr names `:feat`
- **AND** nothing is created
- **AND** the exit code is 2

#### Scenario: Agent with a command
- **WHEN** the user runs `wt create feat --agent=claude -x "echo hi"`
- **THEN** the exit code is 2
- **AND** nothing is created

#### Scenario: Agent with JSON
- **WHEN** the user runs `wt create feat --agent=claude --json`
- **THEN** stderr is a `wt.error.v1` document with `code` 2
- **AND** nothing is created

#### Scenario: Agent name as a separate word
- **WHEN** the user runs `wt create feat --agent codex`
- **THEN** stderr contains `--agent=codex`
- **AND** nothing is created
- **AND** the exit code is 2

#### Scenario: Another terminal with a command
- **WHEN** the user file defines the terminal launcher `rec` and the user runs `wt create feat --in rec -x "echo hi"`
- **THEN** the exit code is 2
- **AND** nothing is created

#### Scenario: Another terminal and moving the shell
- **WHEN** the user file defines the terminal launcher `rec` and the user runs `wt create feat --in rec --cd`
- **THEN** the exit code is 2
- **AND** nothing is created

#### Scenario: No agent and a command
- **WHEN** the user runs `wt create feat --no-agent -x "echo hi"`
- **THEN** the exit code is 2
- **AND** no worktree `feat` exists

#### Scenario: Task with a command
- **WHEN** the user runs `wt create feat --agent=claude --prompt=go -x "echo hi"`
- **THEN** the exit code is 2
- **AND** nothing is created

### Requirement: Running an agent
With `--agent`, once the worktree is created, the `post-create` hook has succeeded, and the directive is written (when the shell moves), `wt create` SHALL run the selected agent's `command` in the new worktree, with the task of `--prompt` when given (see the `agents` capability, "Task of an agent"), as the `agents` capability specifies in "Running an agent", with the values of the new worktree, and SHALL exit as it does for a `-x` command (see "Running a command"). When the worktree is not created, or a hook fails or is interrupted, the agent SHALL NOT run. An agent error that "Selecting an agent" specifies SHALL be detected before anything is fetched, created or run.

#### Scenario: Default agent runs in the worktree
- **WHEN** the user file contains `agent = "show"` and `[agents.show]` with `command = ["git", "branch", "--show-current"]`, and the user runs `wt create feat -a`
- **THEN** stdout contains `feat`
- **AND** the exit code is 0

#### Scenario: Agent not run when a hook fails
- **WHEN** `hooks.post-create` is `["exit 1"]`, the user file contains `[agents.touch]` with `command = [<a program that creates the file ran.txt>]`, and the user runs `wt create feat --agent=touch`
- **THEN** the worktree `feat` exists
- **AND** the new worktree has no file `ran.txt`
- **AND** the exit code is 7

#### Scenario: Unknown agent creates nothing
- **WHEN** the user runs `wt create feat --agent=nope`
- **THEN** no branch `feat` and no worktree exist afterwards
- **AND** the exit code is 2

#### Scenario: Agent with a task
- **WHEN** the user file contains `[agents.echo]` with `command = ["echo", "start"]` and `prompt = ["{prompt}"]`, and the user runs `wt create feat --agent=echo --prompt="fix it"`
- **THEN** stdout ends with `start fix it`

### Requirement: Launching the worktree
With `--editor` or `--in`, once the worktree is created, the `post-create` hook has succeeded, the record is written, and the directive is written (when the shell moves), `wt create` SHALL print, without `--json`, the `created worktree` line, then launch the editor of `--editor`, if any, and then the terminal of `--in`, if any, as the `launchers` capability specifies, printing `launched <title> in <launcher>` to stdout after each launch, without `--json`. The terminal SHALL receive the argv of the new session (see the `launchers` capability, "Session argv"): with `--agent`, or the agent of the profile, the selected agent with its start command line, and with `--prompt`, the file of its task; without an agent, no agent. The file of the task SHALL be written before the terminal is launched, under `<git-common-dir>/wt/prompts/`, readable only by the user where the operating system allows it, and SHALL be deleted when the launch fails. With `--in`, `wt create` SHALL run no agent itself and SHALL exit 0 once the terminal is launched. With `--editor` and without `--in`, the `-x` command or the agent SHALL run after the editor is launched, as without `--editor`. When the worktree is not created, or a hook fails or is interrupted, nothing SHALL be launched. When a launch fails (see the `launchers` capability, "Launch failures"), the worktree SHALL remain created, the `-x` command, the agent and the later launch SHALL NOT run, and the exit code SHALL be 1. With `--json`, `wt create` SHALL print the `wt.create.v1` document and no `launched` line.

#### Scenario: Create in another terminal with an agent
- **WHEN** the repository `api` has no worktree `feat`, the user file defines a terminal launcher `rec` that records its arguments, and the user runs `wt create feat --in rec --agent=claude` through the function
- **THEN** stdout's last line is `launched api:feat in rec`
- **AND** `rec` recorded arguments that end with `--agent=claude` and `--fresh`
- **AND** no agent runs in the user's terminal
- **AND** `wt session show feat --json` has `"agent": "claude"`
- **AND** the exit code is 0

#### Scenario: Editor and agent in this terminal
- **WHEN** the user file contains `[launchers.ed]` with `command = [<a program that writes its arguments to a file>, "{path}"]` and `[agents.show]` with `command = ["git", "branch", "--show-current"]`, and the user runs `wt create feat --editor=ed --agent=show` through the function
- **THEN** the file contains the path of `feat`
- **AND** stdout ends with `feat`
- **AND** the shell's working directory is the path of `feat`

#### Scenario: Nothing launched when a hook fails
- **WHEN** `hooks.post-create` is `["exit 1"]`, the user file defines a terminal launcher `rec` that records its arguments, and the user runs `wt create feat --in rec`
- **THEN** the worktree `feat` exists
- **AND** `rec` did not run
- **AND** the exit code is 7

#### Scenario: Create in another terminal with a task
- **WHEN** the user file defines a terminal launcher `rec` that records its arguments, and the user runs `wt create feat --in rec --agent=claude --prompt="fix it"`
- **THEN** `rec` recorded arguments that end with `--agent=claude`, `--fresh` and `--prompt-file=<path>`
- **AND** the file at `<path>` is under `<git-common-dir>/wt/prompts/` and contains `fix it`
