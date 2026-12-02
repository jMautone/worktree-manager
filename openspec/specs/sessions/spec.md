# sessions Specification

## Purpose
Defines sessions: a worktree together with its record, which keeps what `wt` needs to resume the worktree with its agent (which agent, when it was created, when it was last used); `wt resume`, which moves the shell to a session, prints its brief and resumes its agent in the foreground; and `wt session show`, which shows a session in full or as the `wt.session.v1` document.

## Requirements

### Requirement: Sessions
Every worktree, the main one included, SHALL be a session, named and resolved as the worktree is. A worktree without a record (see the `branch-state` capability, "Worktree record") SHALL be a session without an agent, without a creation time and without a last use, and nothing SHALL be migrated for it. A session's record SHALL hold, besides the marker and the variables of `branch-state`:

| Key | Meaning |
|---|---|
| `agent` | the name of the session's agent (see the `agents` capability) |
| `created` | when `wt create` created the worktree |
| `last_used` | the last time a command of "Last use" left the shell in the worktree |

#### Scenario: Worktree created before sessions
- **WHEN** the linked worktree `old` was created with `git worktree add` and has no record, and the user runs `wt session show old --json`
- **THEN** stdout parses as a JSON object with `"agent": null`, `"created": null` and `"last_used": null`
- **AND** the exit code is 0
- **AND** the worktree `old` still has no record

### Requirement: Last use
`wt create` (see the `create-worktree` capability), `wt cd` and `wt resume` SHALL set `last_used` in the record of the worktree they leave the shell in to the current time in UTC, truncated to the second, keeping every other key of the record. `wt create` SHALL set it also with `--no-cd` or when `create_cd` is false. `wt cd` SHALL set it, once the directive is written, for the worktree whose root is the destination or that contains it, the picker's choice and `wt cd -` included, and SHALL set nothing when the destination is inside no worktree; with `--no-hooks` it SHALL set it as well. When `wt cd` cannot write the record, because it is unreadable or another `wt` holds its lock, it SHALL write a warning to stderr naming the worktree and the record, SHALL leave the record unchanged, and its stdout and exit code SHALL NOT change. With `--dry-run`, no command SHALL change a record.

#### Scenario: Jump records the use
- **WHEN** the worktree `feat` has no record and the user runs `wt cd feat` through the function
- **THEN** `wt session show feat --json` has a `last_used` within a few seconds of the current time
- **AND** stdout of `wt cd` was empty

#### Scenario: Jump with an unreadable record
- **WHEN** the record of `feat` contains `not = [toml` and the user runs `wt cd feat` through the function
- **THEN** the shell's working directory is the path of `feat`
- **AND** stderr has a warning naming `feat` and its record
- **AND** the record still contains `not = [toml`
- **AND** the exit code is 0

#### Scenario: Jump outside any worktree
- **WHEN** `repos_root` names `<root>` and the user runs `wt cd -` to return to `<root>`, which is inside no worktree
- **THEN** no record is created

#### Scenario: Preview a jump
- **WHEN** the worktree `feat` has no record and the user runs `wt cd --dry-run feat` through the function
- **THEN** the worktree `feat` still has no record

### Requirement: Resume command line
`wt resume` SHALL take at most one argument, `<target>`, and these flags: `--agent` (short form `-a`), which takes an optional value written `--agent=<name>` or `-a<name>`; `--fresh`; `--no-agent`; `--no-hooks`; and `--all-repos`. These SHALL be usage errors (exit 2), detected before anything is read or changed: `--no-agent` with `--agent` or with `--fresh`; `--json` without `--no-agent`, with a hint naming `--no-agent` and `wt session show`; `--all-repos` with a `<target>`; a second argument; and, when `--agent` is given without a value and the second argument follows the rule of agent names (see the `agents` capability), that second argument, with a hint naming `--agent=<that argument>`.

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

### Requirement: Resume target
`wt resume <target>` SHALL resolve `<target>` as `wt cd` does (see the `navigate` capability, "Targets" and "Resolving a name"), with the same errors and exit codes, ambiguity (exit 4) included, except that `-` SHALL be a usage error (exit 2). A target that resolves to a repository SHALL designate its main worktree. A target that designates no worktree, such as a bare repository, SHALL fail with exit code 3. A worktree whose directory no longer exists SHALL fail as `wt cd` does for a missing destination. `wt resume` SHALL require the shell integration, and fail without it, as the `navigate` capability specifies for `wt cd` ("Shell integration required").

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

### Requirement: Resume picker
`wt resume` without `<target>` SHALL open the picker of `wt cd` (see the `picker` capability) under the same conditions, over the same worktrees, with `--all-repos` meaning the same, and with the same failures before it opens, except for the order of its rows: rows SHALL be ordered by `last_used`, most recent first; rows without `last_used`, or whose record is unreadable, SHALL follow, in the order of `wt list` (or `wt list --all-repos`). Choosing a row SHALL resume that worktree as `wt resume <target>` would, with the flags given. Cancelling SHALL exit with 130 without moving the shell, running a hook, changing a record or running an agent. Without a terminal, or with `--json`, a missing `<target>` SHALL be a usage error (exit 2).

#### Scenario: Most recent first
- **WHEN** a repository has the linked worktrees `alpha` and `zeta`, the user ran `wt cd zeta` and then `wt cd alpha`, and the main worktree has no `last_used`, and the user runs `wt resume` in a terminal inside the repository
- **THEN** the rows are `alpha`, `zeta` and the main worktree, in that order

#### Scenario: Cancel
- **WHEN** the user opens the picker with `wt resume` and presses Esc
- **THEN** the shell's working directory does not change
- **AND** no agent runs
- **AND** the exit code is 130

#### Scenario: No terminal
- **WHEN** the user runs `wt resume < /dev/null`
- **THEN** stderr reports the missing `<target>` argument
- **AND** the exit code is 2

### Requirement: Resuming a session
`wt resume` SHALL, in this order: resolve the target; choose the agent to run (see "Agent of a resume"), failing before anything else is done; run the `pre-cd` hook in the worktree; write the worktree's root as the directive (see the `shell-integration` capability); set `last_used`, and `agent` when `--agent` is given, in the worktree's record; print the brief (see "Brief") to stdout; start the `post-cd` hook; and run the agent, if any. Hooks SHALL run as for `wt cd`, with the same values, and `--no-hooks` SHALL run neither. When the `pre-cd` hook fails or is interrupted, `wt resume` SHALL fail as `wt cd` does, without writing the directive, changing the record, printing the brief or running the agent. When the record cannot be read, `wt resume` SHALL fail with exit code 1 before running any hook, with a message naming the record and the reason, as `wt mark` does (see the `branch-state` capability, "Reading a record"). When the record cannot be written, `wt resume` SHALL write a warning naming the worktree and the record and SHALL go on. Without an agent to run, `wt resume` SHALL exit 0.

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

### Requirement: Agent of a resume
The agent that `wt resume` runs SHALL be, in this order of precedence: none with `--no-agent`; the agent `--agent` selects, chosen as the `agents` capability specifies ("Selecting an agent"), with its usage errors (exit 2); the agent named by the record's `agent`; and none when the record names no agent. An agent named by the record that is not a defined agent SHALL fail with exit code 1, before any hook runs, with a message naming the agent and the worktree, and hints naming `--agent=<name>` and `--no-agent` and listing the defined agents in alphabetical order. The command line SHALL be the agent's `resume`; its `command` when `--fresh` is given or its `resume` is empty. `--fresh` without an agent to run SHALL do nothing more. The agent SHALL run as the `agents` capability specifies ("Running an agent"), in the worktree's root, with the variables of the hooks of `cd` and the values of that worktree, and `wt resume` SHALL exit with the agent's exit code.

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

### Requirement: Brief
The brief of a session SHALL be one line naming the session, `<NAME>` or, for a worktree of another repository than the current one, `<repo>:<NAME>`, followed by one line per field, in this order, each with its label left-aligned in a column of 10 characters and then its value: `path`, the worktree's absolute path in the operating system's native form; `branch`, the branch, or `(detached)`; `changes`, `base`, `upstream`, `commit` and `state`, with the values of the `CHANGES`, `BASE`, `UPSTREAM`, `AGE` and `STATE` columns of `wt list` (see the `list-worktrees` capability), where `base` and `upstream` are preceded by the reference's name and `commit` is followed by the commit's subject; `marker`, the marker's text; and `agent`, the session's agent, or `none`. A line whose value is blank SHALL be left out, except `agent`; `changes` SHALL read `clean` for a worktree without changes. The brief SHALL be computed as `wt list` computes its state, without contacting any remote, and a part that cannot be read SHALL be left out with the warning that `wt list` writes. It SHALL contain no color or terminal control sequence.

#### Scenario: Brief of a session
- **WHEN** the worktree `feat` of the current repository, on the branch `feat`, has two modified files, three commits that `origin/main` does not contain, no upstream, a HEAD commit with the subject `fix the token test` committed 3 hours ago, the marker `review`, and the agent `claude`, and the user runs `wt resume feat --no-agent`
- **THEN** stdout is, line by line, `feat`, `path      <path of feat>`, `branch    feat`, `changes   ~2`, `base      origin/main ↑3`, `commit    3h fix the token test`, `marker    review` and `agent     claude`

#### Scenario: Clean worktree without agent
- **WHEN** the worktree `feat` is clean, at the base's commit, without marker or agent, and the user runs `wt resume feat`
- **THEN** stdout contains the line `changes   clean`
- **AND** the line `agent     none`
- **AND** no line starts with `marker`

### Requirement: Dry run of resume
With `--dry-run`, `wt resume` SHALL resolve the target, choose the agent and perform every check, with the same errors and exit codes, SHALL read the worktree's state, and SHALL NOT run a hook, write the directive, change a record or run an agent. On success it SHALL print to stdout, in this order: the lines of the `pre-cd` hook, `would change directory to <path>`, the brief, the lines of the `post-cd` hook, and `would run <command line>` with the agent's command line as the interpreter would receive it, when there is an agent to run; and exit 0. The lines of a hook SHALL be those the `hooks` capability specifies for a dry run. With `--json` (and `--no-agent`), it SHALL print only the `wt.session.v1` document that it would print without `--dry-run`.

#### Scenario: Preview a resume
- **WHEN** no hooks are configured, the session `feat` has the agent `claude` with its preset `resume`, and the user runs `wt resume feat --dry-run` through the function
- **THEN** stdout's first line is `would change directory to <path of feat>`
- **AND** stdout's last line is `would run claude --continue`
- **AND** the shell's working directory does not change
- **AND** `wt session show feat --json` has the same `last_used` as before

### Requirement: Showing a session
`wt session show <target>` SHALL take exactly one `<target>`, resolved as for `wt mark` (see the `branch-state` capability, "Target of mark and var"), with the same errors and exit codes. It SHALL print the brief of the session to stdout, with, after `agent`, the lines `vars` (one `<key>=<value>` per variable, ordered by key, joined by a space; left out when there are none), `created` and `last used` (RFC 3339 in UTC; each left out when not set), and `record`, the path of the record file, whether it exists or not; and SHALL exit 0. It SHALL NOT change any file, run any hook or need the shell integration. An unreadable record SHALL fail with exit code 1, as `wt mark` does. `wt session` without a subcommand SHALL print its help and exit 0; an unknown subcommand SHALL be a usage error (exit 2).

#### Scenario: Show a session
- **WHEN** the session `feat` has the variable `ticket=ABC-123` and the user runs `wt session show feat`
- **THEN** stdout's first line is `feat`
- **AND** stdout has the line `vars      ticket=ABC-123`
- **AND** a line `record    <git-common-dir>/wt/sessions/feat/session.toml`
- **AND** the exit code is 0

#### Scenario: Missing target
- **WHEN** the user runs `wt session show`
- **THEN** the exit code is 2

### Requirement: Session document
`wt session show <target> --json`, and `wt resume <target> --no-agent --json` in place of its brief, SHALL print the `wt.session.v1` document: a JSON object with `schema` `wt.session.v1`; `repo` and `repo_path`, the repository's name and path as `wt repos` shows them; `name`; `path`; `branch` (null when detached); `main`; `record`, the record file's path; `agent` (null when none); `created` and `last_used` (RFC 3339 in UTC, null when not set); `marker` and `vars`, as in `wt.list.v1`; and the state fields of `wt.list.v1` (`changes`, `base`, `upstream`, `last_commit`, `operation`, `integration`), with the same values and nulls. Paths SHALL be absolute, in the operating system's native form. With `wt resume`, the shell SHALL move as without `--json`.

#### Scenario: Session as JSON
- **WHEN** the user ran `wt create feat --agent=claude --no-cd` and runs `wt session show feat --json`
- **THEN** stdout parses as a JSON object with `schema` `wt.session.v1`, `name` `feat`, `branch` `feat`, `main` false and `agent` `claude`
- **AND** `created` and `last_used` are RFC 3339 times in UTC

#### Scenario: Resume as JSON
- **WHEN** the user runs `wt resume feat --no-agent --json` through the function
- **THEN** stdout parses as a JSON object with `schema` `wt.session.v1` and `name` `feat`
- **AND** the shell's working directory is the path of `feat`

### Requirement: Completions of resume and session
Completions SHALL offer, for the `<target>` of `wt resume`, what they offer for the `<target>` of `wt cd`, without `-`; for the value of `--agent` of `wt resume`, the defined agents, as for `wt create`; for `wt session`, its subcommand `show`; and for the `<target>` of `wt session show`, what they offer for `wt mark`. They SHALL never offer file names, and requesting a completion SHALL never write to the terminal or change a record.

#### Scenario: Agents for resume
- **WHEN** no agent is defined in the user file and the user requests completions for `wt resume feat --agent=`
- **THEN** `claude`, `codex`, `copilot`, `gemini` and `opencode` are offered
