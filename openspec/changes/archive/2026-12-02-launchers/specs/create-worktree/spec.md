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

In the form `<repo>:<name>`, the text before the first `:` is the repository and the rest is the name, and the rules below for `<name>` apply to that name. These SHALL be usage errors, with exit code 2, detected before anything is fetched, created or run: a missing `<name>` or an extra argument; an empty `<name>`, including the empty name of `<repo>:`; an empty repository, as in `:feat`; a `<name>` with a component, separated by `/` or `\`, equal to `.` or `..`; `--cd` together with `--no-cd`; `-x` with an empty command; `-x` together with `--json`; `--agent` together with `-x` or with `--json`; `--in` together with `--cd` or with `-x`; the agent errors of the `agents` capability, "Selecting an agent"; and the launcher errors of the `launchers` capability, "Terminals and editors". Because `<agent>` is optional, it SHALL be written attached to the flag (`--agent=codex`, `-acodex`): in `wt create feat --agent codex`, `codex` is an extra argument, and the usage error SHALL carry a hint showing `--agent=codex`.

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

### Requirement: Moving the shell
`wt create` SHALL move the shell into the new worktree when `--cd` is given, or when `create_cd` is true and neither `--no-cd` nor `--in` is given. When it moves the shell and the shell integration is active (see the `shell-integration` capability), it SHALL write the new worktree's path as the directive, so that the shell ends in the worktree's root. When it moves the shell and the shell integration is not active, it SHALL still create the worktree, SHALL write a warning stating that the shell integration is not active, and SHALL exit as it would otherwise. When it does not move the shell, it SHALL write no directive and no such warning. When the directive cannot be written, the command SHALL fail with exit code 1, and the worktree SHALL remain created.

#### Scenario: Through the function
- **WHEN** the shell is in a subdirectory of the main worktree and the user runs `wt create feat` through the function
- **THEN** the shell's working directory is the path of the new worktree
- **AND** the exit code is 0

#### Scenario: Staying put
- **WHEN** the user runs `wt create feat --no-cd` through the function
- **THEN** the worktree is created
- **AND** the shell's working directory does not change

#### Scenario: create_cd off
- **WHEN** the user file sets `create_cd = false` and the user runs `wt create feat` through the function
- **THEN** the shell's working directory does not change
- **AND** running `wt create fix --cd` moves the shell into the worktree `fix`

#### Scenario: Without the function
- **WHEN** the user runs `git-wt create feat` in a shell that did not load the script
- **THEN** the worktree is created
- **AND** stderr contains a warning stating that the shell integration is not active
- **AND** the exit code is 0

#### Scenario: Another terminal leaves the shell where it was
- **WHEN** `create_cd` is true, the user file defines the terminal launcher `rec`, and the user runs `wt create feat --in rec` through the function
- **THEN** the worktree is created
- **AND** the shell's working directory does not change

### Requirement: Dry run
`wt create --dry-run` SHALL perform every check of `wt create`, with the same errors and exit codes, and SHALL NOT fetch, create any branch, directory or worktree, write the directive, run a hook, run the `-x` command, run an agent, write a file for a launcher, or launch. Because nothing is fetched, the base and the remote-tracking branches SHALL be checked against the references already present. Without `--json`, on success it SHALL print to stdout, one per line and in this order: `would fetch <remote>` when it would fetch; the lines of the `pre-create` hook; `would create worktree <path> on new branch <branch> from <base>`; the lines of the `post-create` hook; `would change directory to <path>` when it would move the shell and the shell integration is active; `would launch <title> in <launcher>` for the launcher of `--editor`, if any, and then for that of `--in`, if any, where `<title>` is the launch's title (see the `launchers` capability, "Values of a launch"); and `would run <cmd>` when `-x` is given, or `would run <line>` when `--agent` is given without `--in`, where `<line>` is the command line the agent would run with (see the `agents` capability, "Running an agent"). The lines of a hook SHALL be those the `hooks` capability specifies for a dry run, and there SHALL be none with `--no-hooks`. With `--json` it SHALL print the same `wt.create.v1` document as without `--dry-run`.

#### Scenario: Preview
- **WHEN** with `fetch_before_create` true and no hooks configured, through the function, the user runs `wt create feat --dry-run -x claude` in a repository whose default branch is `origin/main`
- **THEN** stdout is `would fetch origin`, `would create worktree <path> on new branch feat from origin/main`, `would change directory to <path>` and `would run claude`, in that order
- **AND** no branch `feat`, no directory at `<path>` and no worktree exist afterwards
- **AND** the shell's working directory does not change
- **AND** the exit code is 0

#### Scenario: Preview with hooks
- **WHEN** with `fetch_before_create` false, `hooks.pre-create` is `["echo check {name}"]` and `hooks.post-create` is `["npm ci"]`, through the function, the user runs `wt create feat --dry-run -x claude`
- **THEN** stdout is `would run pre-create hook: echo check feat`, `would create worktree <path> on new branch feat from <base>`, `would run post-create hook: npm ci`, `would change directory to <path>` and `would run claude`, in that order

#### Scenario: Errors under dry run
- **WHEN** the local branch `feat` exists and the user runs `wt create feat --dry-run`
- **THEN** the exit code is 5

#### Scenario: Nothing fetched under dry run
- **WHEN** `main` on `origin` has a commit that `origin/main` does not have, and the user runs `wt create feat --dry-run`
- **THEN** `origin/main` still does not have that commit afterwards

#### Scenario: Preview with an agent (macOS, Linux)
- **WHEN** on macOS or Linux, with `fetch_before_create` false and no hooks configured, the user file contains `agent = "claude"` and the user runs `wt create feat --dry-run --no-cd --agent`
- **THEN** the last line of stdout is `would run claude`
- **AND** the exit code is 0

#### Scenario: Preview in another terminal
- **WHEN** with `fetch_before_create` false and no hooks configured, in the repository `api`, the user file defines the terminal launcher `rec` and the editor launcher `ed`, and the user runs `wt create feat --dry-run --in rec --editor=ed --agent=claude` through the function
- **THEN** stdout is `would create worktree <path> on new branch feat from <base>`, `would launch api:feat in ed` and `would launch api:feat in rec`, in that order
- **AND** neither `rec` nor `ed` ran

### Requirement: Completions
Completions for `wt create` SHALL offer, for `<name>`, the display name of every repository found under the roots (see the `cross-repo-resolution` capability) that starts with the word being completed, ignoring letter case, followed by `:`, without the shell adding a space after it; and nothing when the word already contains `:`, or when no root is configured. For the value of `--base`, they SHALL offer the local branches and the remote-tracking branches, written `<remote>/<branch>`, except `<remote>/HEAD`, of the repository that `<name>` designates when it is written `<repo>:<name>`, and otherwise of the repository associated with the shell's working directory. For the value of `--agent`, they SHALL offer the name of every defined agent (see the `agents` capability). For the value of `--in`, they SHALL offer the defined launchers that are terminals, and for the value of `--editor`, those that are command or plugin entries (see the `launchers` capability, "Terminals and editors"). They SHALL offer nothing for the value of `-b`, and never file names. Requesting a completion SHALL never write to the terminal: when that repository cannot be determined, or when git or the configuration cannot be read, nothing is offered for the value concerned.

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

## ADDED Requirements

### Requirement: Launching the worktree
With `--editor` or `--in`, once the worktree is created, the `post-create` hook has succeeded, the record is written, and the directive is written (when the shell moves), `wt create` SHALL print, without `--json`, the `created worktree` line, then launch the editor of `--editor`, if any, and then the terminal of `--in`, if any, as the `launchers` capability specifies, printing `launched <title> in <launcher>` to stdout after each launch, without `--json`. The terminal SHALL receive the argv of the new session (see the `launchers` capability, "Session argv"): with `--agent`, the selected agent with its start command line; without it, no agent. With `--in`, `wt create` SHALL run no agent itself and SHALL exit 0 once the terminal is launched. With `--editor` and without `--in`, the `-x` command or the agent SHALL run after the editor is launched, as without `--editor`. When the worktree is not created, or a hook fails or is interrupted, nothing SHALL be launched. When a launch fails (see the `launchers` capability, "Launch failures"), the worktree SHALL remain created, the `-x` command, the agent and the later launch SHALL NOT run, and the exit code SHALL be 1. With `--json`, `wt create` SHALL print the `wt.create.v1` document and no `launched` line.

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
