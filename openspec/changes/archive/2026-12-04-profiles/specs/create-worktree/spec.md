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

In the form `<repo>:<name>`, the text before the first `:` is the repository and the rest is the name, and the rules below for `<name>` apply to that name. These SHALL be usage errors, with exit code 2, detected before anything is fetched, created or run: a missing `<name>` or an extra argument; an empty `<name>`, including the empty name of `<repo>:`; an empty repository, as in `:feat`; a `<name>` with a component, separated by `/` or `\`, equal to `.` or `..`; `--cd` together with `--no-cd`; `-x` with an empty command; `-x` together with `--json`; `--agent` together with `-x` or with `--json`; `--in` together with `--cd` or with `-x`; `--no-agent` together with `--agent` or with `-x`; `--no-launch` together with `--in` or with `--editor`; an unknown `--profile` (see the `profiles` capability, "Selecting a profile"); the agent errors of the `agents` capability, "Selecting an agent"; and the launcher errors of the `launchers` capability, "Terminals and editors". Because `<agent>` is optional, it SHALL be written attached to the flag (`--agent=codex`, `-acodex`): in `wt create feat --agent codex`, `codex` is an extra argument, and the usage error SHALL carry a hint showing `--agent=codex`.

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

### Requirement: State of a new worktree
A worktree that `wt create` creates SHALL start without a marker and without variables, and with a record (see the `sessions` capability) whose `created` and `last_used` are the current time in UTC, truncated to the second, whose `agent` is the agent of `--agent` when it is given, and whose `profile` is the profile of `--profile` when it is given; with `-x`, or without `--agent`, the record SHALL have no `agent`, even when the profile's agent runs, and without `--profile` it SHALL have no `profile`, even when `default_profile` applies (see the `profiles` capability, "Profile of a session"). When a record already exists for the administrative id git gives the new worktree, left by an earlier worktree with the same id that was removed without `wt`, `wt create` SHALL archive it, as the `branch-state` capability specifies, once the worktree is created and before it runs the `post-create` hook. `wt create` SHALL write the new record after that, also before the `post-create` hook, so that the hook sees it. A record that cannot be written SHALL write a warning to stderr naming the worktree and the record, and SHALL NOT change the exit code. The lines it prints and its JSON document SHALL NOT change. With `--dry-run`, nothing SHALL be archived or written.

#### Scenario: Record left by git
- **WHEN** the worktree `feat` has the marker `review`, the user runs `git worktree remove <path of feat>` and then `wt create feat -b feat-2`, which git gives the administrative id `feat`
- **THEN** `wt mark feat` prints nothing
- **AND** `<git-common-dir>/wt/archive/` has a directory whose name starts with `feat-`

#### Scenario: Record of a new worktree
- **WHEN** the user runs `wt create feat --agent=claude`
- **THEN** `wt session show feat --json` has `"agent": "claude"`, and `created` and `last_used` are the same time

#### Scenario: Raw command records no agent
- **WHEN** the user runs `wt create feat -x "echo hi"`
- **THEN** `wt session show feat --json` has `"agent": null` and a `created` time

#### Scenario: Preview writes no record
- **WHEN** the user runs `wt create feat --agent=claude --dry-run`
- **THEN** no file exists under `<git-common-dir>/wt/sessions/`

#### Scenario: Record of a profile
- **WHEN** the user file defines `[profiles.p]` and the user runs `wt create feat --profile p --no-cd`
- **THEN** the record of `feat` has `profile = "p"`

### Requirement: Completions
Completions for `wt create` SHALL offer, for `<name>`, the display name of every repository found under the roots (see the `cross-repo-resolution` capability) that starts with the word being completed, ignoring letter case, followed by `:`, without the shell adding a space after it; and nothing when the word already contains `:`, or when no root is configured. For the value of `--base`, they SHALL offer the local branches and the remote-tracking branches, written `<remote>/<branch>`, except `<remote>/HEAD`, of the repository that `<name>` designates when it is written `<repo>:<name>`, and otherwise of the repository associated with the shell's working directory. For the value of `--agent`, they SHALL offer the name of every defined agent (see the `agents` capability). For the value of `--profile`, they SHALL offer the defined profiles (see the `profiles` capability, "Completions of profiles"). For the value of `--in`, they SHALL offer the defined launchers that are terminals, and for the value of `--editor`, those that are command or plugin entries (see the `launchers` capability, "Terminals and editors"). They SHALL offer nothing for the value of `-b`, and never file names. Requesting a completion SHALL never write to the terminal: when that repository cannot be determined, or when git or the configuration cannot be read, nothing is offered for the value concerned.

#### Scenario: Bases
- **WHEN** in a clone with the local branch `main` and the remote-tracking branch `origin/main`, the user requests completions for `wt create feat --base `
- **THEN** `main` and `origin/main` are offered
- **AND** `origin/HEAD` is not offered

#### Scenario: Bases outside a repository
- **WHEN** outside any repository the user requests completions for `wt create feat --base `
- **THEN** nothing is offered
- **AND** nothing is written to the terminal

#### Scenario: Bases of another repository
- **WHEN** `<root>/api` has the local branch `develop`, the shell is in a directory that is in no repository, and the user requests completions for `wt create api:feat --base `
- **THEN** `develop` is offered

#### Scenario: Repositories for the name
- **WHEN** `<root>/api` and `<root>/web` are repositories and the user requests completions for `wt create a`
- **THEN** `api:` is offered, and the shell adds no space after it
- **AND** `web:` is not offered

#### Scenario: Name after the repository
- **WHEN** the user requests completions for `wt create api:`
- **THEN** nothing is offered

#### Scenario: Agents
- **WHEN** the user file contains `[agents.aider]` with `command = ["aider"]` and the user requests completions for `wt create feat --agent=`
- **THEN** `aider`, `claude`, `codex`, `copilot`, `gemini` and `opencode` are offered

#### Scenario: Launchers (Windows)
- **WHEN** on Windows the user file contains `[launchers.code]` with `command = ["code", "{path}"]`, and the user requests completions for `wt create feat --in `
- **THEN** `pwsh` and `warp` are offered
- **AND** `code` is not offered

