# branch-state Specification

## Purpose
Defines the state a person or a script attaches to a worktree, outside git: a free-text marker set with `wt mark` and `key=value` variables set with `wt var`, kept per worktree in a record under the repository's git directory, shown by `wt list` and offered to hook templates.

## Requirements

### Requirement: Worktree record
The state of a worktree SHALL be kept in its record, the file `<git-common-dir>/wt/sessions/<id>/session.toml`, where `<git-common-dir>` is the repository's common git directory (`<repo>/.git` for a repository that is not bare) and `<id>` is the worktree's administrative id: for a linked worktree, the name of its directory under `<git-common-dir>/worktrees/`, which git chooses when it creates the worktree and keeps when the worktree is moved; for the main worktree, `main`. Every worktree of a repository SHALL have its own record: two worktrees never share one, even when they have had the same branch checked out. A worktree without a record SHALL have no marker and no variables. Nothing inside a worktree's directory SHALL be written to keep its state.

#### Scenario: Record of a linked worktree
- **WHEN** the repository `/src/repo` has the linked worktree `feat`, whose administrative id is `feat`, and the user runs `wt mark feat review`
- **THEN** the file `/src/repo/.git/wt/sessions/feat/session.toml` exists
- **AND** `git -C <path of feat> status --porcelain` prints nothing

#### Scenario: Record of the main worktree
- **WHEN** the user runs `wt mark ^ release` in the repository `/src/repo`
- **THEN** the file `/src/repo/.git/wt/sessions/main/session.toml` exists

#### Scenario: Worktree moved
- **WHEN** the worktree `feat` has the marker `review` and the user runs `git worktree move <path of feat> <dir>/feat2`
- **THEN** `wt mark feat2` prints `review`

#### Scenario: Same branch, two worktrees
- **WHEN** the worktree `a`, on the branch `topic`, has the marker `one`, then `a` switches to the branch `other` and the worktree `b` switches to `topic`, and the user runs `wt mark b`
- **THEN** stdout is empty
- **AND** `wt mark a` prints `one`

### Requirement: Record format
A record SHALL be a TOML document, encoded in UTF-8, with these keys:

| Key | Type | Content |
|---|---|---|
| `schema` | string | `wt.session.v1` |
| `marker.text` | string | the marker's text |
| `marker.source` | string | who set the marker: `user` when `wt mark` set it, `mcp` when the MCP server did |
| `marker.time` | offset date-time | when the marker was set, in UTC |
| `vars.<key>` | string | the value of the variable `<key>` |
| `agent` | string | the name of the session's agent (see the `sessions` capability) |
| `created` | offset date-time | when `wt create` created the worktree, in UTC |
| `last_used` | offset date-time | the worktree's last use (see the `sessions` capability, "Last use"), in UTC |
| `agent_state.agent` | string | the agent whose hooks wrote the table (see the `agent-integrations` capability) |
| `agent_state.state` | string | `working` or `waiting`, while that agent's session is open |
| `agent_state.time` | offset date-time | when the table last changed, in UTC |
| `agent_state.resume_ref` | string | the agent's own id of its conversation |
| `agent_state.loose_end.kind` | string | `pending`, `question` or `interrupted`: what the agent's session left open (see the `agent-integrations` capability, "Loose ends") |
| `agent_state.loose_end.text` | string | the phrase of the loose end |
| `agent_state.loose_end.time` | offset date-time | when the loose end was found, in UTC |

The table `marker` SHALL be present only when the worktree has a marker, the table `vars` only when it has at least one variable, the table `agent_state` only when an agent's hooks wrote it, the table `agent_state.loose_end` only when its session left a loose end, and `agent`, `created`, `last_used` and each key of `agent_state` only when they are set. `marker.source` SHALL be `user` when `wt mark` set the marker, `mcp` when the tool `set_session_status` of `wt mcp serve` set it (see the `mcp-server` capability), and the agent's name when an agent's hooks set it. When a command changes a record, every key and table of the record that this table does not name SHALL be kept with its value. When a change leaves the record without a marker and without variables, and the record has no other key than `schema`, the file SHALL be deleted, and its directory too when it is left empty; a record that keeps `agent`, `created`, `last_used` or `agent_state` is not empty.

#### Scenario: Marker and a variable
- **WHEN** the user runs `wt mark feat "🤖 refactor"` and then `wt var feat ticket=ABC-123`
- **THEN** the record of `feat` parses as TOML with `schema` `wt.session.v1`
- **AND** `marker.text` is `🤖 refactor` and `marker.source` is `user`
- **AND** `marker.time` is a date-time in UTC
- **AND** `vars.ticket` is `ABC-123`

#### Scenario: Unknown keys kept
- **WHEN** the record of `feat` has `schema = "wt.session.v1"`, the key `profile = "work"` and the table `[extra]` with `note = "x"`, and the user runs `wt mark feat review`
- **THEN** the record still has `profile` `work` and `extra.note` `x`

#### Scenario: Empty record deleted
- **WHEN** the worktree `feat`, created with `git worktree add`, has the marker `review` and no variables, and the user runs `wt mark feat --clear`
- **THEN** the directory `<git-common-dir>/wt/sessions/feat` no longer exists

#### Scenario: Session keys keep the record
- **WHEN** the user ran `wt create feat --agent=claude`, then `wt mark feat review` and `wt mark feat --clear`
- **THEN** the record of `feat` still exists, with `agent` `claude` and without `marker`

#### Scenario: Session keys
- **WHEN** the user runs `wt create feat --agent=claude`
- **THEN** the record of `feat` has `agent` `claude`, and `created` and `last_used` are date-times in UTC

#### Scenario: State of an agent
- **WHEN** the hooks of `claude` wrote that its session in `feat` is waiting, with the conversation `abc`
- **THEN** the record of `feat` has `marker.source` `claude`, `agent_state.agent` `claude`, `agent_state.state` `waiting`, `agent_state.resume_ref` `abc` and `agent_state.time` a date-time in UTC

#### Scenario: Agent state keeps the record
- **WHEN** the worktree `old`, created with `git worktree add`, has only the table `agent_state` and a marker of `claude`, and the user runs `wt mark old --clear`
- **THEN** the record of `old` still exists, with `agent_state`

#### Scenario: Loose end of an agent
- **WHEN** the hooks of `claude` closed the session of `feat` after the last message `Queda pendiente el test de expiración del token.`
- **THEN** the record of `feat` has `marker.text` `⏸️`, `agent_state.loose_end.kind` `pending`, `agent_state.loose_end.text` `Queda pendiente el test de expiración del token.` and `agent_state.loose_end.time` a date-time in UTC

#### Scenario: Marker set by the MCP server
- **WHEN** a client of `wt mcp serve` calls `set_session_status` with the target `feat` and the text `review`
- **THEN** the record of `feat` has `marker.text` `review` and `marker.source` `mcp`

### Requirement: Reading a record
A record SHALL be unreadable when it is not valid TOML, when its `schema` is missing or is not `wt.session.v1`, or when a key of the format table has a value of another type. A command that reads the state of one worktree to show it or change it (`wt mark`, `wt var`) SHALL fail on an unreadable record with exit code 1 and a message naming the record's path and the reason, and SHALL NOT change the file. A command that reads the state of many worktrees (`wt list`) or uses it in hook templates SHALL treat an unreadable record as no marker and no variables, and SHALL write a warning to stderr naming the worktree and the record's path, without changing the exit code.

#### Scenario: Invalid TOML when marking
- **WHEN** the record of `feat` contains `not = [toml` and the user runs `wt mark feat review`
- **THEN** stderr's first line names `<git-common-dir>/wt/sessions/feat/session.toml`
- **AND** the record still contains `not = [toml`
- **AND** the exit code is 1

#### Scenario: Newer schema
- **WHEN** the record of `feat` has `schema = "wt.session.v2"` and the user runs `wt var feat`
- **THEN** stderr's first line names the record and `wt.session.v2`
- **AND** the exit code is 1

### Requirement: Writing a record
A command that changes a record SHALL replace the file as a whole, so that a reader at any moment sees either the old content or the new one, never part of it. Two commands that change the same record at the same time SHALL both have their change in the result: while one writes, the other SHALL wait. A command that waits more than 2 seconds SHALL fail with exit code 1, a message naming the lock file it waited on, and a hint to delete that file when no other `wt` is running; the record SHALL be left unchanged. Writing a record SHALL create the directories it needs.

#### Scenario: Concurrent writes
- **WHEN** two processes run, at the same time, `wt var feat a=1` and `wt var feat b=2`
- **THEN** both exit with 0
- **AND** `wt var feat` prints `a=1` and `b=2`

#### Scenario: Lock left behind
- **WHEN** the file `<git-common-dir>/wt/sessions/feat/session.toml.lock` exists and no other `wt` is running, and the user runs `wt mark feat review`
- **THEN** stderr's first line names `session.toml.lock`
- **AND** stderr has a `hint:` line
- **AND** the exit code is 1

### Requirement: Target of mark and var
`wt mark` and `wt var` SHALL take a `<target>` as their first argument, resolved as for `wt lock` (see the `remove-worktree` and `cross-repo-resolution` capabilities): a worktree of the current repository or, if none matches, of another repository under the roots; `<repo>:<name>` names one of a given repository; `@` the current worktree and `^` the main one. The target SHALL be any worktree, the main one, a locked one and one whose directory no longer exists included. A missing `<target>` SHALL be a usage error (exit 2); a target that designates no worktree SHALL fail with exit code 3, and an ambiguous one with exit code 4, as `wt lock` does. The state of a worktree of another repository SHALL be kept in that repository's git directory.

#### Scenario: Current worktree
- **WHEN** from inside the worktree `feat` the user runs `wt mark @ "🤖 working"`
- **THEN** `wt mark feat` prints `🤖 working`

#### Scenario: Worktree of another repository
- **WHEN** `<root>/api` has the linked worktree `feat` and from inside `<root>/web` the user runs `wt mark api:feat review`
- **THEN** the file `<root>/api/.git/wt/sessions/feat/session.toml` exists

#### Scenario: Directory gone
- **WHEN** the directory of the linked worktree `old` was deleted without `wt remove` and the user runs `wt mark old stale`
- **THEN** the exit code is 0
- **AND** `wt mark old` prints `stale`

#### Scenario: Unknown target
- **WHEN** no worktree matches `nope` and the user runs `wt mark nope review`
- **THEN** the exit code is 3

#### Scenario: Missing target
- **WHEN** the user runs `wt var`
- **THEN** the exit code is 2

### Requirement: Marking a worktree
`wt mark <target> <text>` SHALL set the worktree's marker to `<text>`, replacing the one it had, with `user` as its source and the current time as its time, SHALL print `marked worktree <path>` to stdout, where `<path>` is the worktree's absolute path in the operating system's native form, and SHALL exit 0. `<text>` SHALL be kept as typed. An empty `<text>` SHALL be a usage error (exit 2) with a hint naming `wt mark <NAME> --clear`. A `<text>` that contains a control character (a code point below U+0020, U+007F, or U+0080 to U+009F), such as a line break or a tab, SHALL be a usage error (exit 2). A third argument SHALL be a usage error (exit 2). When the marker it replaces has a `source` other than `user` and the record's `agent_state.agent` is that `source`, `wt mark` SHALL also remove `agent_state.loose_end`, keeping the rest of `agent_state`.

#### Scenario: Set a marker
- **WHEN** the user runs `wt mark feat "🤖 refactor"`
- **THEN** stdout is `marked worktree <path of feat>`
- **AND** `wt mark feat` prints `🤖 refactor`
- **AND** the exit code is 0

#### Scenario: Replace a marker
- **WHEN** the worktree `feat` has the marker `review` and the user runs `wt mark feat done`
- **THEN** `wt mark feat` prints `done`

#### Scenario: Empty text
- **WHEN** the user runs `wt mark feat ""`
- **THEN** stderr has a `hint:` line naming `wt mark feat --clear`
- **AND** the exit code is 2

#### Scenario: Line break in the text
- **WHEN** the user runs `wt mark feat` with the text `a` followed by a line break and `b`
- **THEN** the exit code is 2
- **AND** the worktree `feat` has no record

#### Scenario: Replace the marker of an agent
- **WHEN** the marker of `feat` is `⏸️` with `source` `claude` and the record has `agent_state.agent` `claude` and a `loose_end`, and the user runs `wt mark feat review`
- **THEN** `wt mark feat` prints `review`
- **AND** the record of `feat` has `agent_state.agent` `claude` and no `agent_state.loose_end`

### Requirement: Reading a marker
`wt mark <target>` without `<text>` and without `--clear` SHALL print the worktree's marker text followed by a line break to stdout, or nothing when it has none, and SHALL exit 0. It SHALL NOT change anything.

#### Scenario: No marker
- **WHEN** the worktree `feat` has no marker and the user runs `wt mark feat`
- **THEN** stdout is empty
- **AND** the exit code is 0

### Requirement: Clearing a marker
`wt mark <target> --clear` SHALL remove the worktree's marker, keeping its variables, SHALL print `unmarked worktree <path>` to stdout, and SHALL exit 0, also when the worktree had no marker. When the marker it removes has a `source` other than `user` and the record's `agent_state.agent` is that `source`, it SHALL also remove `agent_state.loose_end`, keeping the rest of `agent_state`. `--clear` together with `<text>` SHALL be a usage error (exit 2).

#### Scenario: Clear a marker
- **WHEN** the worktree `feat` has the marker `review` and the variable `ticket=ABC-123`, and the user runs `wt mark feat --clear`
- **THEN** stdout is `unmarked worktree <path of feat>`
- **AND** `wt mark feat` prints nothing
- **AND** `wt var feat` prints `ticket=ABC-123`

#### Scenario: Clear with a text
- **WHEN** the user runs `wt mark feat review --clear`
- **THEN** the exit code is 2

#### Scenario: Clear the loose end of an agent
- **WHEN** the marker of `feat` is `✂️` with `source` `claude` and the record has `agent_state.agent` `claude`, a `resume_ref` `abc` and a `loose_end`, and the user runs `wt mark feat --clear`
- **THEN** `wt mark feat` prints nothing
- **AND** the record of `feat` has `agent_state.resume_ref` `abc` and no `agent_state.loose_end`

#### Scenario: Marker of the user over an agent state
- **WHEN** the marker of `feat` is `review` with `source` `user`, the record has a `loose_end` of `claude`, and the user runs `wt mark feat --clear`
- **THEN** the record of `feat` still has `agent_state.loose_end`

### Requirement: Variable names and values
A variable's `<key>` SHALL start with a lowercase ASCII letter and contain only lowercase ASCII letters, ASCII digits, `_` and `-`, with at most 64 characters. A `<value>` SHALL be any text without control characters (as in "Marking a worktree"), the empty text included. A `<key>` that breaks these rules, or a `<value>` with a control character, SHALL be a usage error (exit 2) naming it, and the command SHALL change nothing.

#### Scenario: Uppercase key
- **WHEN** the user runs `wt var feat Ticket=ABC`
- **THEN** stderr's first line names `Ticket`
- **AND** the exit code is 2

#### Scenario: Empty value
- **WHEN** the user runs `wt var feat note=`
- **THEN** the exit code is 0
- **AND** `wt var feat` prints `note=`

### Requirement: Listing variables
`wt var <target>` without other arguments and without `--unset` SHALL print one line `<key>=<value>` per variable of the worktree, ordered by key, or nothing when it has none, and SHALL exit 0.

#### Scenario: Two variables
- **WHEN** the worktree `feat` has the variables `ticket=ABC-123` and `owner=nacho`, and the user runs `wt var feat`
- **THEN** stdout is `owner=nacho` and `ticket=ABC-123`, in that order, one per line

### Requirement: Reading a variable
`wt var <target> <key>`, with a single `<key>` without `=` and without `--unset`, SHALL print the variable's value followed by a line break to stdout and exit 0. When the worktree has no such variable, the command SHALL fail with exit code 3 and the message `variable <key> is not set on worktree <NAME>`. A `<key>` without `=` together with another argument or with `--unset` SHALL be a usage error (exit 2).

#### Scenario: Read a value
- **WHEN** the worktree `feat` has the variable `ticket=ABC-123` and the user runs `wt var feat ticket`
- **THEN** stdout is `ABC-123`
- **AND** the exit code is 0

#### Scenario: Variable not set
- **WHEN** the worktree `feat` has no variable `ticket` and the user runs `wt var feat ticket`
- **THEN** stderr's first line is `wt: variable ticket is not set on worktree feat`
- **AND** the exit code is 3

#### Scenario: Read and set together
- **WHEN** the user runs `wt var feat ticket owner=nacho`
- **THEN** the exit code is 2

### Requirement: Setting and unsetting variables
`wt var <target> <key>=<value>...` SHALL set each variable to its value, splitting each argument at its first `=`, and `--unset <key>`, which MAY be given more than once, SHALL remove each variable named, also when the worktree does not have it. Both MAY be given in the same command, and SHALL be applied together, in a single change of the record, keeping the worktree's marker and its other variables. The command SHALL print to stdout one line per argument, in this order: `set <key> on worktree <path>` for each `<key>=<value>`, in the order given, then `unset <key> on worktree <path>` for each `--unset`, in the order given; and SHALL exit 0. The same `<key>` given more than once, in either form, SHALL be a usage error (exit 2).

#### Scenario: Set two variables
- **WHEN** the user runs `wt var feat ticket=ABC-123 owner=nacho`
- **THEN** stdout is `set ticket on worktree <path of feat>` and `set owner on worktree <path of feat>`, in that order
- **AND** the exit code is 0

#### Scenario: Value with an equals sign
- **WHEN** the user runs `wt var feat query=a=b`
- **THEN** `wt var feat query` prints `a=b`

#### Scenario: Set and unset
- **WHEN** the worktree `feat` has the marker `review` and the variable `old=1`, and the user runs `wt var feat new=2 --unset old`
- **THEN** `wt var feat` prints only `new=2`
- **AND** `wt mark feat` prints `review`

#### Scenario: Same key twice
- **WHEN** the user runs `wt var feat a=1 --unset a`
- **THEN** the exit code is 2
- **AND** the worktree `feat` has no variable `a`

### Requirement: Archiving a record
When a worktree stops existing through `wt` (see the `remove-worktree` and `create-worktree` capabilities), its record SHALL be archived, unless `session.archive` is false (see the `config-layers` capability): the directory `<git-common-dir>/wt/sessions/<id>` SHALL be moved to `<git-common-dir>/wt/archive/<id>-<time>`, where `<time>` is the current time in UTC written `YYYYMMDDTHHMMSSZ`, followed by `-2`, `-3`, and so on, when that directory already exists. An archived record SHALL no longer be the state of any worktree. When `session.archive` is false, the directory `<git-common-dir>/wt/sessions/<id>` SHALL be deleted instead, with everything in it, and nothing SHALL be written under `<git-common-dir>/wt/archive/`. A worktree without a record SHALL have nothing to archive or delete. A failure to archive or to delete SHALL write a warning to stderr naming the record and SHALL NOT change the exit code of the command.

#### Scenario: Archive of a removed worktree
- **WHEN** the worktree `feat` has the marker `review` and the user runs `wt remove feat`
- **THEN** `<git-common-dir>/wt/sessions/feat` no longer exists
- **AND** `<git-common-dir>/wt/archive/` has one directory whose name starts with `feat-`, holding a `session.toml` with `marker.text` `review`

#### Scenario: Delete instead of archiving
- **WHEN** the user file contains `[session]` with `archive = false`, the worktree `feat` has the marker `review`, and the user runs `wt remove feat`
- **THEN** `<git-common-dir>/wt/sessions/feat` no longer exists
- **AND** `<git-common-dir>/wt/archive/` has no directory whose name starts with `feat-`

### Requirement: JSON output of mark and var
With `--json`, `wt mark` SHALL print, instead of its text, `{"schema":"wt.mark.v1","name":...,"path":...,"marker":...}`, where `name` is the worktree's `NAME`, `path` its absolute path in the operating system's native form, and `marker` the worktree's marker once the command is done: null when it has none, otherwise an object with `text`, `source` and `time` (RFC 3339, in UTC). `wt var` SHALL print `{"schema":"wt.var.v1","name":...,"path":...,"vars":{...}}`, where `vars` holds every variable of the worktree once the command is done, as strings, and is an empty object when it has none; reading a single variable that is not set SHALL fail as without `--json`, printing nothing to stdout.

#### Scenario: Mark as JSON
- **WHEN** the user runs `wt mark feat review --json`
- **THEN** stdout parses as a JSON object with `schema` `wt.mark.v1`, `name` `feat`, and a `marker` whose `text` is `review` and `source` is `user`

#### Scenario: Variables as JSON
- **WHEN** the worktree `feat` has no variables and the user runs `wt var feat --json`
- **THEN** stdout parses as a JSON object with `schema` `wt.var.v1` and `"vars": {}`

### Requirement: Dry run of mark and var
With `--dry-run`, `wt mark` and `wt var` SHALL perform every check, with the same errors and exit codes, read the record, and SHALL NOT create, change or delete any file. A command that would change the state SHALL print, instead of its lines, the same lines prefixed by `would ` and with the verb in its base form: `would mark worktree <path>`, `would unmark worktree <path>`, `would set <key> on worktree <path>`, `would unset <key> on worktree <path>`. A command that only reads SHALL print what it prints without `--dry-run`. With `--json` as well, they SHALL print the document the command would print without `--dry-run`.

#### Scenario: Preview a marker
- **WHEN** the worktree `feat` has no record and the user runs `wt mark feat review --dry-run`
- **THEN** stdout is `would mark worktree <path of feat>`
- **AND** the worktree `feat` has no record

### Requirement: No hooks for mark and var
`wt mark` and `wt var` SHALL NOT run any hook.

#### Scenario: Marking runs no hook
- **WHEN** every hook event has a command that creates a file in `/tmp/hook-ran` and the user runs `wt mark feat review`
- **THEN** no file exists in `/tmp/hook-ran`

### Requirement: Completions of mark and var
Completions SHALL offer, for the `<target>` of `wt mark` and of `wt var`, the `NAME` of every worktree, main and locked ones included, of the repository associated with the shell's working directory, and of every linked worktree of the other repositories found under the roots, with the descriptions and the rules for `<repo>:<name>` that `wt lock` uses (see the `remove-worktree` capability). For the other arguments of `wt var` and for `--unset`, they SHALL offer the keys of the target's variables; and nothing for the `<text>` of `wt mark`. They SHALL never offer file names, and requesting a completion SHALL never write to the terminal, also when a record is unreadable.

#### Scenario: Keys of a worktree
- **WHEN** the worktree `feat` has the variables `ticket` and `owner` and the user requests completions for `wt var feat --unset `
- **THEN** `owner` and `ticket` are offered

#### Scenario: Main worktree offered
- **WHEN** the user requests completions for `wt mark `
- **THEN** the `NAME` of the main worktree is offered
