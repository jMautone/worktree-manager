# sessions Specification

## Purpose
Defines sessions: a worktree together with its record, which keeps what `wt` needs to resume the worktree with its agent (which agent, when it was created, when it was last used); `wt resume`, which moves the shell to a session, prints its brief and resumes its agent in the foreground; and `wt session show`, which shows a session in full or as the `wt.session.v1` document.

## Requirements

### Requirement: Sessions
Every worktree, the main one included, SHALL be a session, named and resolved as the worktree is. A worktree without a record (see the `branch-state` capability, "Worktree record") SHALL be a session without a recorded agent or profile, without a creation time and without a last use, and nothing SHALL be migrated for it. A session's record SHALL hold, besides the marker and the variables of `branch-state`:

| Key | Meaning |
|---|---|
| `agent` | the name of the session's agent (see the `agents` capability), when it was named with `--agent` |
| `profile` | the name of the session's profile (see the `profiles` capability), when it was named with `--profile` |
| `created` | when `wt create` created the worktree |
| `last_used` | the last time a command of "Last use" left the shell in the worktree |

#### Scenario: Worktree created before sessions
- **WHEN** the linked worktree `old` was created with `git worktree add` and has no record, and the user runs `wt session show old --json`
- **THEN** stdout parses as a JSON object with `"agent": null`, `"profile": null`, `"created": null` and `"last_used": null`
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

### Requirement: Resume target
`wt resume <target>` SHALL resolve `<target>` as `wt cd` does (see the `navigate` capability, "Targets" and "Resolving a name"), with the same errors and exit codes, ambiguity (exit 4) included, except that `-` SHALL be a usage error (exit 2). A target that resolves to a repository SHALL designate its main worktree. A target that designates no worktree, such as a bare repository, SHALL fail with exit code 3. A worktree whose directory no longer exists SHALL fail as `wt cd` does for a missing destination. `wt resume` SHALL require the shell integration, and fail without it, as the `navigate` capability specifies for `wt cd` ("Shell integration required"), except when the session opens in another terminal: with `--in`, or with the `terminal` of the session's profile and without `--no-launch` (see the `profiles` capability, "Opening a session from a profile"). When only the profile tells, the check SHALL happen once the session's record is read, and before any hook runs.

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

### Requirement: Brief
The brief of a session SHALL be one line naming the session, `<NAME>` or, for a worktree of another repository than the current one, `<repo>:<NAME>`, followed by one line per field, in this order, each with its label left-aligned in a column of 10 characters and then its value: `path`, the worktree's absolute path in the operating system's native form; `branch`, the branch, or `(detached)`; `changes`, `base`, `upstream`, `commit` and `state`, with the values of the `CHANGES`, `BASE`, `UPSTREAM`, `AGE` and `STATE` columns of `wt list` (see the `list-worktrees` capability), where `base` and `upstream` are preceded by the reference's name and `commit` is followed by the commit's subject; `marker`, the marker's text, followed, when the session's loose end is shown and has a text (see the `agent-integrations` capability, "Loose ends"), by a space and that text between double quotes; `next`, the first line of the session's next step (see the `session-context` capability, "Next step of a context"); `profile`, the session's profile (see the `profiles` capability, "Profile of a session"); and `agent`, the session's agent, the recorded one or its profile's (see "Agent of a resume"), or `none`. A line whose value is blank SHALL be left out, except `agent`; `changes` SHALL read `clean` for a worktree without changes. The brief SHALL be computed as `wt list` computes its state, without contacting any remote, and a part that cannot be read SHALL be left out with the warning that `wt list` writes. A `context.md` that cannot be read SHALL leave out `next` with a warning naming the file. It SHALL contain no color or terminal control sequence.

#### Scenario: Brief of a session
- **WHEN** the worktree `feat` of the current repository, on the branch `feat`, has two modified files, three commits that `origin/main` does not contain, no upstream, a HEAD commit with the subject `fix the token test` committed 3 hours ago, the marker `review`, and the agent `claude`, and the user runs `wt resume feat --no-agent`
- **THEN** stdout is, line by line, `feat`, `path      <path of feat>`, `branch    feat`, `changes   ~2`, `base      origin/main ↑3`, `commit    3h fix the token test`, `marker    review` and `agent     claude`

#### Scenario: Clean worktree without agent
- **WHEN** the worktree `feat` is clean, at the base's commit, without marker or agent, and the user runs `wt resume feat`
- **THEN** stdout contains the line `changes   clean`
- **AND** the line `agent     none`
- **AND** no line starts with `marker`

#### Scenario: Brief of a session with a profile
- **WHEN** the user file contains `[profiles.p]` with `agent = "claude"`, the session `feat` records the profile `p` and no agent, and the user runs `wt resume feat --no-agent`
- **THEN** stdout has the lines `profile   p` and `agent     claude`, in that order

#### Scenario: Brief with a next step
- **WHEN** the session `feat` has the marker `review`, the agent `claude`, and a `context.md` whose `## Next step` section holds `- Write the expiry test`, and the user runs `wt resume feat --no-agent`
- **THEN** stdout has the lines `marker    review`, `next      Write the expiry test` and `agent     claude`, in that order

#### Scenario: Brief without context
- **WHEN** the session `feat` has no context and the user runs `wt resume feat --no-agent`
- **THEN** no line of stdout starts with `next`

#### Scenario: Brief with a loose end
- **WHEN** the hooks of `claude` closed the session of `feat` after the last message `Queda pendiente el test de expiración del token.`, and the user runs `wt resume feat --no-agent`
- **THEN** stdout has the line `marker    ⏸️ "Queda pendiente el test de expiración del token."`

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

### Requirement: Showing a session
`wt session show <target>` SHALL take exactly one `<target>`, resolved as for `wt mark` (see the `branch-state` capability, "Target of mark and var"), with the same errors and exit codes. It SHALL print the brief of the session to stdout, with, after `agent`, the lines `vars` (one `<key>=<value>` per variable, ordered by key, joined by a space; left out when there are none), `created` and `last used` (RFC 3339 in UTC; each left out when not set), `record`, the path of the record file, and `context` and `journal`, the paths of the session's `context.md` and `journal.md` (see the `session-context` capability), each whether it exists or not; and SHALL exit 0. It SHALL NOT change any file, run any hook or need the shell integration. An unreadable record SHALL fail with exit code 1, as `wt mark` does. `wt session` without a subcommand SHALL print its help and exit 0; an unknown subcommand SHALL be a usage error (exit 2).

#### Scenario: Show a session
- **WHEN** the session `feat` has the variable `ticket=ABC-123` and the user runs `wt session show feat`
- **THEN** stdout's first line is `feat`
- **AND** stdout has the line `vars      ticket=ABC-123`
- **AND** a line `record    <git-common-dir>/wt/sessions/feat/session.toml`
- **AND** a line `context   <git-common-dir>/wt/sessions/feat/context.md`
- **AND** a line `journal   <git-common-dir>/wt/sessions/feat/journal.md`
- **AND** the exit code is 0

#### Scenario: Missing target
- **WHEN** the user runs `wt session show`
- **THEN** the exit code is 2

### Requirement: Session document
`wt session show <target> --json`, and `wt resume <target> --no-agent --json` in place of its brief, SHALL print the `wt.session.v1` document: a JSON object with `schema` `wt.session.v1`; `repo` and `repo_path`, the repository's name and path as `wt repos` shows them; `name`; `path`; `branch` (null when detached); `main`; `record`, the record file's path; `profile`, the session's profile (null when none); `agent`, the session's agent as the brief shows it (null when none); `created` and `last_used` (RFC 3339 in UTC, null when not set); `marker` and `vars`, as in `wt.list.v1`; `context_file` and `journal_file`, the paths of the session's `context.md` and `journal.md`, whether they exist or not; `next_step`, the session's next step as a string, its lines joined by line breaks, or null when it has none (see the `session-context` capability, "Next step of a context"); `agent_state` and `run`, as in `wt.list.v1`; and the state fields of `wt.list.v1` (`changes`, `base`, `upstream`, `last_commit`, `operation`, `integration`), with the same values and nulls. Paths SHALL be absolute, in the operating system's native form. With `wt resume`, the shell SHALL move as without `--json`.

#### Scenario: Session as JSON
- **WHEN** the user ran `wt create feat --agent=claude --no-cd` and runs `wt session show feat --json`
- **THEN** stdout parses as a JSON object with `schema` `wt.session.v1`, `name` `feat`, `branch` `feat`, `main` false and `agent` `claude`
- **AND** `created` and `last_used` are RFC 3339 times in UTC

#### Scenario: Resume as JSON
- **WHEN** the user runs `wt resume feat --no-agent --json` through the function
- **THEN** stdout parses as a JSON object with `schema` `wt.session.v1` and `name` `feat`
- **AND** the shell's working directory is the path of `feat`

#### Scenario: Next step as JSON
- **WHEN** the `context.md` of `feat` has a `## Next step` section that holds `- Write the expiry test` and `- Ask about the clock skew`, and the user runs `wt session show feat --json`
- **THEN** `next_step` is `- Write the expiry test`, a line break and `- Ask about the clock skew`
- **AND** `context_file` ends with `context.md`

#### Scenario: Agent state as JSON
- **WHEN** the hooks of `claude` left the session `feat` waiting, with the conversation `abc`, and the user runs `wt session show feat --json`
- **THEN** `agent_state` is an object with `agent` `claude`, `state` `waiting` and `resume_ref` `abc`
- **AND** `marker` has `text` `💬` and `source` `claude`

#### Scenario: Session without agent state
- **WHEN** no agent's hooks ran in `feat` and the user runs `wt session show feat --json`
- **THEN** `agent_state` is null

#### Scenario: Running agent as JSON
- **WHEN** the user ran `wt resume feat --agent=claude` in another terminal, the agent is still running, and the user runs `wt session show feat --json`
- **THEN** `run` is an object with `agent` `claude`, `alive` true, a `pid` and a `started` time

### Requirement: Completions of resume and session
Completions SHALL offer, for the `<target>` of `wt resume`, what they offer for the `<target>` of `wt cd`, without `-`; for the value of `--agent` of `wt resume` and of `wt session run`, the defined agents, as for `wt create`; for the value of `--profile` of `wt resume`, the defined profiles; for the value of `--in` of `wt resume`, the defined launchers that are terminals, and for the value of `--editor`, those that are command or plugin entries (see the `launchers` capability, "Terminals and editors"); for `wt session`, its subcommands `edit`, `note`, `run` and `show`; and for the `<target>` of `wt session edit`, `wt session note`, `wt session show` and `wt session run`, what they offer for `wt mark`. They SHALL never offer file names, and requesting a completion SHALL never write to the terminal or change a record.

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

#### Scenario: Subcommands of session
- **WHEN** the user requests completions for `wt session `
- **THEN** `edit`, `note`, `run` and `show` are offered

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

### Requirement: Run file
While `wt` runs an agent in the foreground in a worktree (see the `agents` capability, "Running an agent"), from `wt create`, `wt resume` or `wt session run`, it SHALL keep the session's run file, `<git-common-dir>/wt/sessions/<id>/run.toml`, in the directory of the worktree's record (see the `branch-state` capability, "Worktree record"): a TOML document, encoded in UTF-8, with `schema` `wt.run.v1`; `agent`, the agent's name; `pid`, the process id of the program `wt` started to run the agent's command line (the interpreter, `sh` or `cmd.exe`); and `started`, when it started, in UTC, truncated to the second. `wt` SHALL write it once that program has started, replacing any run file of the worktree, and SHALL delete it once the program has exited, only when its `pid` is still the one `wt` wrote. A run file SHALL be a hint: a failure to write or delete it SHALL NOT be reported and SHALL NOT change the output or the exit code of the command, and with `--dry-run` no run file SHALL be written. A `-x` command SHALL NOT write a run file. The run file SHALL NOT keep a record that is otherwise empty (see the `branch-state` capability, "Record format"), and it SHALL be moved or deleted with its record (see the `branch-state` capability, "Archiving a record").

A run file is *alive* when a process with its `pid` exists: on macOS and Linux, when the process can be signalled or exists without permission to signal it; on Windows, when the process can be opened and has not exited. Whether it is alive SHALL be decided when the run file is read, without comparing the start time of that process. A run file that cannot be parsed SHALL be treated as absent.

#### Scenario: Run file while the agent runs
- **WHEN** the user file contains `[agents.wait]` with `command = [<a program that waits until a file exists>]`, and the user runs `wt create feat --agent=wait` and, before that file exists, reads `<git-common-dir>/wt/sessions/feat/run.toml`
- **THEN** it parses as TOML with `schema` `wt.run.v1`, `agent` `wait`, a `pid` and a `started` date-time in UTC

#### Scenario: Run file removed at the end
- **WHEN** the agent `wait` of the previous scenario ends with the exit code 3
- **THEN** `<git-common-dir>/wt/sessions/feat/run.toml` no longer exists
- **AND** the exit code of `wt create` is 3

#### Scenario: Another run took over
- **WHEN** an agent runs in `feat` from `wt resume feat`, and a second `wt resume feat` in another terminal starts an agent there, and then the first agent exits
- **THEN** the run file of `feat` still exists, with the `pid` of the second agent's program

#### Scenario: Command without a run file
- **WHEN** the user runs `wt create feat -x "sleep 1"`
- **THEN** no run file of `feat` exists while the command runs

#### Scenario: Process gone (macOS, Linux)
- **WHEN** on macOS or Linux the run file of `feat` names a `pid` that no process has, and the user runs `wt session show feat --json`
- **THEN** `run` has `alive` false

#### Scenario: Process gone (Windows)
- **WHEN** on Windows the run file of `feat` names a `pid` that no process has, and the user runs `wt session show feat --json`
- **THEN** `run` has `alive` false

#### Scenario: Run file that cannot be written
- **WHEN** `<git-common-dir>/wt/sessions/feat/run.toml` is a directory, the user file contains `[agents.echo]` with `command = ["echo", "hi"]`, and the user runs `wt session run feat --agent=echo < /dev/null`
- **THEN** stdout ends with `hi`
- **AND** stderr is empty
- **AND** the exit code is 0
