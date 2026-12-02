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

In the form `<repo>:<name>`, the text before the first `:` is the repository and the rest is the name, and the rules below for `<name>` apply to that name. These SHALL be usage errors, with exit code 2, detected before anything is fetched, created or run: a missing `<name>` or an extra argument; an empty `<name>`, including the empty name of `<repo>:`; an empty repository, as in `:feat`; a `<name>` with a component, separated by `/` or `\`, equal to `.` or `..`; `--cd` together with `--no-cd`; `-x` with an empty command; `-x` together with `--json`; `--agent` together with `-x` or with `--json`; and the agent errors of the `agents` capability, "Selecting an agent". Because `<agent>` is optional, it SHALL be written attached to the flag (`--agent=codex`, `-acodex`): in `wt create feat --agent codex`, `codex` is an extra argument, and the usage error SHALL carry a hint showing `--agent=codex`.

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

### Requirement: Dry run
`wt create --dry-run` SHALL perform every check of `wt create`, with the same errors and exit codes, and SHALL NOT fetch, create any branch, directory or worktree, write the directive, run a hook, run the `-x` command, or run an agent. Because nothing is fetched, the base and the remote-tracking branches SHALL be checked against the references already present. Without `--json`, on success it SHALL print to stdout, one per line and in this order: `would fetch <remote>` when it would fetch; the lines of the `pre-create` hook; `would create worktree <path> on new branch <branch> from <base>`; the lines of the `post-create` hook; `would change directory to <path>` when it would move the shell and the shell integration is active; and `would run <cmd>` when `-x` is given, or `would run <line>` when `--agent` is given, where `<line>` is the command line the agent would run with (see the `agents` capability, "Running an agent"). The lines of a hook SHALL be those the `hooks` capability specifies for a dry run, and there SHALL be none with `--no-hooks`. With `--json` it SHALL print the same `wt.create.v1` document as without `--dry-run`.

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

### Requirement: Completions
Completions for `wt create` SHALL offer, for `<name>`, the display name of every repository found under the roots (see the `cross-repo-resolution` capability) that starts with the word being completed, ignoring letter case, followed by `:`, without the shell adding a space after it; and nothing when the word already contains `:`, or when no root is configured. For the value of `--base`, they SHALL offer the local branches and the remote-tracking branches, written `<remote>/<branch>`, except `<remote>/HEAD`, of the repository that `<name>` designates when it is written `<repo>:<name>`, and otherwise of the repository associated with the shell's working directory. For the value of `--agent`, they SHALL offer the name of every defined agent (see the `agents` capability). They SHALL offer nothing for the value of `-b`, and never file names. Requesting a completion SHALL never write to the terminal: when that repository cannot be determined, or when git or the configuration cannot be read, nothing is offered for the value concerned.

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

## ADDED Requirements

### Requirement: Running an agent
With `--agent`, once the worktree is created, the `post-create` hook has succeeded, and the directive is written (when the shell moves), `wt create` SHALL run the selected agent's `command` in the new worktree, as the `agents` capability specifies in "Running an agent", with the values of the new worktree, and SHALL exit as it does for a `-x` command (see "Running a command"). When the worktree is not created, or a hook fails or is interrupted, the agent SHALL NOT run. An agent error that "Selecting an agent" specifies SHALL be detected before anything is fetched, created or run.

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
