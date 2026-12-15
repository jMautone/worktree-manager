# create-worktree Specification

## Purpose

Defines `wt create`, the command that creates a worktree of the current repository, or of the repository named in `<repo>:<name>`, on a new branch, at the path the configuration dictates, leaves the shell inside it, and optionally runs a command there in the foreground.

## Requirements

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

### Requirement: Repository
`wt create <name>` SHALL create the worktree in the repository associated with the working directory (see the `git-worktrees` capability), whether that directory is in the main worktree, in a linked worktree, in a subdirectory of either, or in a bare repository. Outside a repository it SHALL fail as that capability specifies (exit 3) without creating anything and, when `repos_root` names at least one root, with a hint naming the form `<repo>:<name>`.

`wt create <repo>:<name>` SHALL create the worktree in the repository that `<repo>` designates, resolved as the repository side of a qualified target (see the `cross-repo-resolution` capability), with its errors and exit codes, from any working directory. Everything this capability specifies about the repository SHALL then refer to that repository, as if `wt create <name>` had been started in its main worktree: the default branch, the existing and remote-tracking branches, the remotes fetched, the base, the worktree path and its template variables, and the worktrees already registered. Its repository layer of configuration SHALL be as the `config-layers` capability specifies for a command that operates on another repository.

#### Scenario: Outside a repository
- **WHEN** no configuration sets `repos_root` and the user runs `wt create feat` outside any repository
- **THEN** stderr's first line is `wt: not a git repository: <dir>`
- **AND** the exit code is 3

#### Scenario: Outside a repository with roots configured
- **WHEN** `repos_root` names at least one root and the user runs `wt create feat` outside any repository
- **THEN** stderr's first line is `wt: not a git repository: <dir>`
- **AND** a `hint:` line contains `<repo>:feat`
- **AND** nothing is created
- **AND** the exit code is 3

#### Scenario: From a bare repository
- **WHEN** the working directory is a bare repository and the user runs `wt create feat`
- **THEN** a linked worktree of that repository is created with the branch `feat` checked out
- **AND** the exit code is 0

#### Scenario: In another repository from outside any repository
- **WHEN** `repos_root` is `["<root>"]`, `<root>/api` is a clone whose default branch is `origin/main`, and outside any repository the user runs `wt create api:feat` through the function with the default `worktree_path`
- **THEN** stdout contains `created worktree <root>/api.worktrees/feat on new branch feat from origin/main`
- **AND** the shell's working directory is `<root>/api.worktrees/feat`
- **AND** the exit code is 0

#### Scenario: In another repository from inside a repository
- **WHEN** the shell is inside `<root>/web` and the user runs `wt create api:feat`
- **THEN** the new worktree belongs to `<root>/api`
- **AND** `<root>/web` has no new worktree and no branch `feat`

#### Scenario: Command in another repository
- **WHEN** outside any repository the user runs `wt create api:feat -x "git branch --show-current"`
- **THEN** stdout contains `feat`
- **AND** the new worktree belongs to `<root>/api`

#### Scenario: Repository by prefix
- **WHEN** `<root>/TrendFisher` is the only repository whose name starts with `trend`, ignoring case, and the user runs `wt create trend:feat`
- **THEN** the new worktree belongs to `<root>/TrendFisher`

#### Scenario: No such repository
- **WHEN** no repository under the roots starts with `nope` and the user runs `wt create nope:feat`
- **THEN** stderr's first line is `wt: no repository named "nope"`
- **AND** nothing is created
- **AND** the exit code is 3

### Requirement: Branch name
The new branch SHALL be the value of `-b` when it is given, used as given; otherwise it SHALL be the value of `branch_prefix` followed by `<name>`. The branch SHALL be a name git accepts for a new branch, as written and without expanding it; otherwise the command SHALL fail with exit code 2 and a message naming the branch, and when `branch_prefix` is not empty and `-b` was not given, a hint naming `branch_prefix`.

#### Scenario: Branch from the name
- **WHEN** `branch_prefix` is empty and the user runs `wt create feature/abc1`
- **THEN** the new worktree has the branch `feature/abc1` checked out

#### Scenario: Branch prefix
- **WHEN** `branch_prefix` is `jm/` and the user runs `wt create auth` with the default `worktree_path`
- **THEN** the new worktree has the branch `jm/auth` checked out
- **AND** the last component of its path is `auth`

#### Scenario: Explicit branch ignores the prefix
- **WHEN** `branch_prefix` is `jm/` and the user runs `wt create api -b feature/api-v2`
- **THEN** the new worktree has the branch `feature/api-v2` checked out
- **AND** the last component of its path is `api`

#### Scenario: Invalid branch
- **WHEN** the user runs `wt create "a b"`
- **THEN** stderr names `a b` as an invalid branch name
- **AND** nothing is created
- **AND** the exit code is 2

#### Scenario: Name that is not a branch
- **WHEN** the user runs `wt create "my task" -b task`
- **THEN** the new worktree has the branch `task` checked out
- **AND** the last component of its path is `my task`

### Requirement: Only new branches
`wt create` SHALL only create new branches. When a local branch with the new branch's name exists, the command SHALL fail with exit code 5 and the message `branch "<branch>" already exists`; when that branch is checked out in a worktree, a hint SHALL name the command `wt cd <NAME>` for that worktree. When a remote-tracking branch `<remote>/<branch>` exists for any configured remote, the command SHALL fail with exit code 5 and a message naming the branch and the remote. In both cases nothing SHALL be created. Remote-tracking branches SHALL be checked after fetching, when `wt create` fetches (see "Fetching before creating").

#### Scenario: Local branch exists
- **WHEN** the local branch `feat` exists, is not checked out in any worktree, and the user runs `wt create feat`
- **THEN** stderr's first line is `wt: branch "feat" already exists`
- **AND** nothing is created
- **AND** the exit code is 5

#### Scenario: Branch checked out in a worktree
- **WHEN** the branch `feat` is checked out in the linked worktree named `feat` and the user runs `wt create feat`
- **THEN** stderr has a `hint:` line containing `wt cd feat`
- **AND** the exit code is 5

#### Scenario: Branch exists on a remote
- **WHEN** the remote-tracking branch `origin/feat` exists, the local branch `feat` does not, and the user runs `wt create feat`
- **THEN** stderr names `feat` and `origin`
- **AND** no local branch `feat` is created
- **AND** the exit code is 5

#### Scenario: Branch pushed after the last fetch
- **WHEN** `fetch_before_create` is true, someone pushed the branch `feat` to `origin` after the last fetch, and the user runs `wt create feat` with the base `origin/main`
- **THEN** the exit code is 5
- **AND** nothing is created

### Requirement: Base
The new branch SHALL start at the commit its base resolves to. The base SHALL be the value of `--base` when given; otherwise the value of `default_base` when it is not empty; otherwise the repository's default branch (see the `git-worktrees` capability). Any revision that resolves to a commit SHALL be accepted as a base: a local branch, a remote-tracking branch, a tag or a commit id. A base that does not resolve to a commit SHALL fail with exit code 3 and a message naming the base. When the base would be the default branch and the repository has none, the command SHALL fail with exit code 3, a message stating that there is no default branch, and hints naming `--base` and `default_base`. In both cases nothing SHALL be created.

The new branch SHALL have no upstream configured, whatever the base.

#### Scenario: Default branch of a clone
- **WHEN** the repository was cloned, `origin/HEAD` points to `origin/main`, `default_base` is empty, and the user runs `wt create feat`
- **THEN** the branch `feat` starts at the commit of `origin/main`

#### Scenario: Base from the repository configuration
- **WHEN** `.wt.toml` sets `default_base = "develop"` and the user runs `wt create feat`
- **THEN** the branch `feat` starts at the commit of `develop`

#### Scenario: Explicit base
- **WHEN** the tag `v1.0` exists and the user runs `wt create hotfix --base v1.0`
- **THEN** the branch `hotfix` starts at the commit of `v1.0`

#### Scenario: Base not found
- **WHEN** the user runs `wt create feat --base nope` and no revision `nope` exists
- **THEN** stderr names `nope`
- **AND** nothing is created
- **AND** the exit code is 3

#### Scenario: No default branch
- **WHEN** the repository has no `origin/HEAD`, its main worktree has a detached HEAD, `default_base` is empty, and the user runs `wt create feat`
- **THEN** stderr states that there is no default branch
- **AND** stderr has `hint:` lines naming `--base` and `default_base`
- **AND** the exit code is 3

#### Scenario: No upstream
- **WHEN** the user runs `wt create feat --base origin/main`
- **THEN** the branch `feat` has no upstream configured

### Requirement: Fetching before creating
When `fetch_before_create` is true and the base, as written, starts with the name of a configured remote followed by `/`, `wt create` SHALL fetch that remote before resolving the base and before checking remote-tracking branches. When more than one remote name matches, the longest SHALL win. When fetching fails, `wt create` SHALL write a warning naming the remote and SHALL continue with the references it already has. When the base starts with no remote name, or `fetch_before_create` is false, nothing SHALL be fetched.

#### Scenario: Remote advanced since the last fetch
- **WHEN** `main` on `origin` has a commit that `origin/main` does not have yet, `default_base` is empty, and the user runs `wt create feat`
- **THEN** the branch `feat` starts at that new commit

#### Scenario: Base that only exists on the remote
- **WHEN** someone pushed the branch `release` to `origin` after the last fetch and the user runs `wt create fix --base origin/release`
- **THEN** the branch `fix` starts at the commit of `release` on `origin`

#### Scenario: Unreachable remote
- **WHEN** `origin` cannot be reached, `origin/main` exists locally, and the user runs `wt create feat --base origin/main`
- **THEN** stderr contains a warning naming `origin`
- **AND** the branch `feat` starts at the local commit of `origin/main`
- **AND** the exit code is 0

#### Scenario: Local base
- **WHEN** the user runs `wt create feat --base main`
- **THEN** no remote is fetched

#### Scenario: Fetching disabled
- **WHEN** `WT_FETCH_BEFORE_CREATE` is `false` and the user runs `wt create feat --base origin/main`
- **THEN** no remote is fetched
- **AND** the branch `feat` starts at the local commit of `origin/main`

### Requirement: Worktree path
The new worktree's path SHALL be the value of `worktree_path` rendered as the `path-templates` capability specifies. When anything exists at that path (a file, a directory, even an empty one, or a symbolic link), the command SHALL fail with exit code 5 and the message `path already exists: <path>`. When git has a worktree registered at that path, even if its directory no longer exists, the command SHALL fail with exit code 5, a message naming the path, and a hint naming `git worktree prune`. In both cases nothing SHALL be created. Missing parent directories of the path SHALL be created.

#### Scenario: Directory already there
- **WHEN** the directory `/src/repo.worktrees/feat` exists and the user runs `wt create feat` with the default `worktree_path`
- **THEN** stderr's first line is `wt: path already exists: /src/repo.worktrees/feat`
- **AND** no branch `feat` is created
- **AND** the exit code is 5

#### Scenario: Letter case differs (macOS, Windows)
- **WHEN** on macOS or Windows the directory `<parent>/repo.worktrees/feat` exists and the user runs `wt create Feat`
- **THEN** the exit code is 5

#### Scenario: Letter case differs (Linux)
- **WHEN** on Linux the directory `<parent>/repo.worktrees/feat` exists and the user runs `wt create Feat`
- **THEN** a worktree is created at `<parent>/repo.worktrees/Feat`
- **AND** the exit code is 0

#### Scenario: Stale registration
- **WHEN** a worktree at `<parent>/repo.worktrees/feat` was deleted from disk without `git worktree remove`, and the user runs `wt create feat -b feat2`
- **THEN** stderr names the path and has a `hint:` line naming `git worktree prune`
- **AND** the exit code is 5

#### Scenario: Missing parent directories
- **WHEN** `worktree_path` is `{repo_parent}/wt/{repo}/{name|sanitize}` and `<parent>/wt` does not exist
- **THEN** `wt create feat` creates `<parent>/wt/repo/feat`
- **AND** the exit code is 0

### Requirement: Creating the worktree
After every check passes and the `pre-create` hook succeeds (see the `hooks` capability), `wt create` SHALL create the branch at its base and a worktree at the path with that branch checked out, registered with git so that `wt list` shows it, and SHALL then run the `post-create` hook. Once that hook succeeds, without `--json`, it SHALL print `created worktree <path> on new branch <branch> from <base>` to stdout and exit 0. When git fails while creating, the command SHALL fail with exit code 1, include git's error message, leave behind neither the new branch nor the worktree, and SHALL NOT run the `post-create` hook. When a hook fails or is interrupted, the command SHALL leave done what the `hooks` capability specifies.

#### Scenario: Create from the main worktree
- **WHEN** in a repository whose main worktree is `/src/repo` and whose default branch is `origin/main` the user runs `wt create feat`
- **THEN** stdout contains `created worktree /src/repo.worktrees/feat on new branch feat from origin/main`
- **AND** `wt list` shows a worktree named `feat` with the branch `feat`
- **AND** the exit code is 0

#### Scenario: Git fails while creating
- **WHEN** `<parent>/blocker` is a regular file, `worktree_path` is `{repo_parent}/blocker/{name|sanitize}`, and the user runs `wt create feat`
- **THEN** stderr contains git's error message
- **AND** no branch `feat` and no worktree exist afterwards
- **AND** the exit code is 1

#### Scenario: Line after the post-create hook
- **WHEN** `hooks.post-create` is `["echo installing"]` and the user runs `wt create feat` with stdout and stderr written to the same file
- **THEN** in that file, the line `installing` comes before the line `created worktree <path> on new branch feat from <base>`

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

### Requirement: Running a command
With `-x <cmd>`, once the worktree is created, the `post-create` hook has succeeded, and the directive is written (when the shell moves), `wt create` SHALL run `<cmd>` with the new worktree's root as its working directory: as `sh -c <cmd>` on macOS and Linux, and as a command line of `cmd.exe` on Windows. The command SHALL use `wt`'s own standard input, output and error, and `wt` SHALL wait for it to exit. Once the command has started, `wt` SHALL exit with the command's exit code, unchanged, whatever its value; on macOS and Linux, a command terminated by a signal SHALL make `wt` exit with 128 plus the signal number. An interrupt from the terminal (Ctrl-C) SHALL reach the command and SHALL NOT end `wt` before the command exits. The command SHALL NOT receive `WT_DIRECTIVE_CD_FILE` or `WT_PREVIOUS_DIR` (see the `shell-integration` capability). When the command cannot be started, `wt` SHALL fail with exit code 1. When the worktree is not created, or a hook fails or is interrupted, the command SHALL NOT run.

#### Scenario: Runs inside the worktree
- **WHEN** the user runs `wt create feat -x "git branch --show-current"`
- **THEN** stdout contains `feat`
- **AND** the exit code is 0

#### Scenario: Exit code (macOS, Linux)
- **WHEN** on macOS or Linux the user runs `wt create feat -x "exit 3"`
- **THEN** the worktree is created
- **AND** the exit code is 3

#### Scenario: Exit code (Windows)
- **WHEN** on Windows the user runs `wt create feat -x "exit /b 3"`
- **THEN** the worktree is created
- **AND** the exit code is 3

#### Scenario: Interpreter operators (macOS, Linux)
- **WHEN** on macOS or Linux the user runs `wt create feat -x "echo a && echo b"`
- **THEN** stdout contains `a` and `b`, each on its own line

#### Scenario: Interpreter operators (Windows)
- **WHEN** on Windows the user runs `wt create feat -x "echo a& echo b"`
- **THEN** stdout contains `a` and `b`, each on its own line

#### Scenario: Terminated by a signal (macOS, Linux)
- **WHEN** on macOS or Linux the user runs `wt create feat -x 'kill -INT $$'`
- **THEN** the exit code is 130

#### Scenario: Interrupt while the command runs (macOS, Linux)
- **WHEN** on macOS or Linux the user runs `wt create feat -x "sleep 1; exit 7"` and `wt` receives SIGINT while the command runs
- **THEN** `wt` exits only after the command does
- **AND** the exit code is 7

#### Scenario: The shell ends in the worktree
- **WHEN** the user runs `wt create feat -x "exit 1"` through the function
- **THEN** the function's result is 1
- **AND** the shell's working directory is the path of `feat`

#### Scenario: Protocol variables not passed
- **WHEN** the user runs `wt create feat -x <a command that records its environment>` through the function
- **THEN** the recorded environment contains neither `WT_DIRECTIVE_CD_FILE` nor `WT_PREVIOUS_DIR`

#### Scenario: Not run when creation fails
- **WHEN** the local branch `feat` exists and the user runs `wt create feat -x "touch ran"`
- **THEN** the exit code is 5
- **AND** the command did not run

#### Scenario: Not run when a hook fails
- **WHEN** `hooks.post-create` is `["exit 1"]` and the user runs `wt create feat -x "echo ran> ran.txt"`
- **THEN** the worktree `feat` exists
- **AND** the new worktree has no file `ran.txt`
- **AND** the exit code is 7

### Requirement: JSON output
`wt create <name> --json` SHALL create the worktree and move the shell like `wt create <name>`, and SHALL print `{"schema":"wt.create.v1","name":...,"path":...,"branch":...,"base":...,"head":...}` instead of the `created worktree` line, where `name` is `<name>` as given, without the repository and its `:` in the form `<repo>:<name>`, `path` the new worktree's absolute path in the operating system's native form, `branch` the new branch, `base` the base as written, and `head` the full commit id the branch starts at.

#### Scenario: Created worktree as JSON
- **WHEN** the user runs `wt create feat --json` in a repository whose default branch is `origin/main`
- **THEN** stdout parses as a JSON object with `schema` `wt.create.v1`, `name` `feat`, `branch` `feat` and `base` `origin/main`
- **AND** `head` is the full commit id of `origin/main`
- **AND** `path` is the path of the new worktree

#### Scenario: Created in another repository as JSON
- **WHEN** the user runs `wt create api:feat --json --no-cd`
- **THEN** stdout parses as a JSON object with `schema` `wt.create.v1` and `name` `feat`
- **AND** `path` is the path of the new worktree of `<root>/api`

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

### Requirement: Working directory override
With `-C <dir>`, `wt create` SHALL create the worktree in the repository associated with `<dir>`, SHALL read `.wt.toml` from the worktree that contains `<dir>`, and SHALL resolve relative paths of `worktree_path` against that repository's main worktree.

#### Scenario: Create in another repository
- **WHEN** the shell is in repository `a` and the user runs `wt -C <path of repository b> create feat` through the function
- **THEN** the new worktree belongs to repository `b`
- **AND** the shell's working directory is that worktree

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
