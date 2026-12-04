## MODIFIED Requirements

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

### Requirement: Resume command line
`wt resume` SHALL take at most one argument, `<target>`, and these flags: `--agent` (short form `-a`), which takes an optional value written `--agent=<name>` or `-a<name>`; `--fresh`; `--no-agent`; `--no-hooks`; `--all-repos`; `--in <launcher>`; `--editor`, which takes a value written `--editor=<launcher>` (see the `launchers` capability); `--profile <profile>` (see the `profiles` capability, "Selecting a profile"); and `--no-launch` (see the `profiles` capability, "Opening nothing"). These SHALL be usage errors (exit 2), detected before anything is read or changed: `--no-agent` with `--agent` or with `--fresh`; `--json` without `--no-agent`, with a hint naming `--no-agent` and `wt session show`; `--all-repos` with a `<target>`; `--no-launch` with `--in` or with `--editor`; an unknown `--profile`; a second argument; when `--agent` is given without a value and the second argument follows the rule of agent names (see the `agents` capability), that second argument, with a hint naming `--agent=<that argument>`; and the launcher errors of the `launchers` capability, "Terminals and editors".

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

### Requirement: Agent of a resume
The agent that `wt resume` runs SHALL be, in this order of precedence: none with `--no-agent`; the agent `--agent` selects, chosen as the `agents` capability specifies ("Selecting an agent"), with its usage errors (exit 2); the agent named by the record's `agent`; the agent of the session's profile, when the record names no agent and the profile declares `agent` (see the `profiles` capability, "Agent of a profile"), with the error that capability specifies when it is not defined; and none otherwise. An agent named by the record that is not a defined agent SHALL fail with exit code 1, before any hook runs, with a message naming the agent and the worktree, and hints naming `--agent=<name>` and `--no-agent` and listing the defined agents in alphabetical order. The command line SHALL be the agent's `resume`; its `command` when `--fresh` is given or its `resume` is empty. `--fresh` without an agent to run SHALL do nothing more. The agent SHALL run as the `agents` capability specifies ("Running an agent"), in the worktree's root, with the variables of the hooks of `cd` and the values of that worktree, and `wt resume` SHALL exit with the agent's exit code.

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

### Requirement: Brief
The brief of a session SHALL be one line naming the session, `<NAME>` or, for a worktree of another repository than the current one, `<repo>:<NAME>`, followed by one line per field, in this order, each with its label left-aligned in a column of 10 characters and then its value: `path`, the worktree's absolute path in the operating system's native form; `branch`, the branch, or `(detached)`; `changes`, `base`, `upstream`, `commit` and `state`, with the values of the `CHANGES`, `BASE`, `UPSTREAM`, `AGE` and `STATE` columns of `wt list` (see the `list-worktrees` capability), where `base` and `upstream` are preceded by the reference's name and `commit` is followed by the commit's subject; `marker`, the marker's text; `profile`, the session's profile (see the `profiles` capability, "Profile of a session"); and `agent`, the session's agent, the recorded one or its profile's (see "Agent of a resume"), or `none`. A line whose value is blank SHALL be left out, except `agent`; `changes` SHALL read `clean` for a worktree without changes. The brief SHALL be computed as `wt list` computes its state, without contacting any remote, and a part that cannot be read SHALL be left out with the warning that `wt list` writes. It SHALL contain no color or terminal control sequence.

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

### Requirement: Session document
`wt session show <target> --json`, and `wt resume <target> --no-agent --json` in place of its brief, SHALL print the `wt.session.v1` document: a JSON object with `schema` `wt.session.v1`; `repo` and `repo_path`, the repository's name and path as `wt repos` shows them; `name`; `path`; `branch` (null when detached); `main`; `record`, the record file's path; `profile`, the session's profile (null when none); `agent`, the session's agent as the brief shows it (null when none); `created` and `last_used` (RFC 3339 in UTC, null when not set); `marker` and `vars`, as in `wt.list.v1`; and the state fields of `wt.list.v1` (`changes`, `base`, `upstream`, `last_commit`, `operation`, `integration`), with the same values and nulls. Paths SHALL be absolute, in the operating system's native form. With `wt resume`, the shell SHALL move as without `--json`.

#### Scenario: Session as JSON
- **WHEN** the user ran `wt create feat --agent=claude --no-cd` and runs `wt session show feat --json`
- **THEN** stdout parses as a JSON object with `schema` `wt.session.v1`, `name` `feat`, `branch` `feat`, `main` false and `agent` `claude`
- **AND** `created` and `last_used` are RFC 3339 times in UTC

#### Scenario: Resume as JSON
- **WHEN** the user runs `wt resume feat --no-agent --json` through the function
- **THEN** stdout parses as a JSON object with `schema` `wt.session.v1` and `name` `feat`
- **AND** the shell's working directory is the path of `feat`

### Requirement: Completions of resume and session
Completions SHALL offer, for the `<target>` of `wt resume`, what they offer for the `<target>` of `wt cd`, without `-`; for the value of `--agent` of `wt resume` and of `wt session run`, the defined agents, as for `wt create`; for the value of `--profile` of `wt resume`, the defined profiles; for the value of `--in` of `wt resume`, the defined launchers that are terminals, and for the value of `--editor`, those that are command or plugin entries (see the `launchers` capability, "Terminals and editors"); for `wt session`, its subcommands `run` and `show`; and for the `<target>` of `wt session show` and of `wt session run`, what they offer for `wt mark`. They SHALL never offer file names, and requesting a completion SHALL never write to the terminal or change a record.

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

