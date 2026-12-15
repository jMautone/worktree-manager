## MODIFIED Requirements

### Requirement: Brief
The brief of a session SHALL be one line naming the session, `<NAME>` or, for a worktree of another repository than the current one, `<repo>:<NAME>`, followed by one line per field, in this order, each with its label left-aligned in a column of 10 characters and then its value: `path`, the worktree's absolute path in the operating system's native form; `branch`, the branch, or `(detached)`; `changes`, `base`, `upstream`, `commit` and `state`, with the values of the `CHANGES`, `BASE`, `UPSTREAM`, `AGE` and `STATE` columns of `wt list` (see the `list-worktrees` capability), where `base` and `upstream` are preceded by the reference's name and `commit` is followed by the commit's subject; `marker`, the marker's text; `next`, the first line of the session's next step (see the `session-context` capability, "Next step of a context"); `profile`, the session's profile (see the `profiles` capability, "Profile of a session"); and `agent`, the session's agent, the recorded one or its profile's (see "Agent of a resume"), or `none`. A line whose value is blank SHALL be left out, except `agent`; `changes` SHALL read `clean` for a worktree without changes. The brief SHALL be computed as `wt list` computes its state, without contacting any remote, and a part that cannot be read SHALL be left out with the warning that `wt list` writes. A `context.md` that cannot be read SHALL leave out `next` with a warning naming the file. It SHALL contain no color or terminal control sequence.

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
`wt session show <target> --json`, and `wt resume <target> --no-agent --json` in place of its brief, SHALL print the `wt.session.v1` document: a JSON object with `schema` `wt.session.v1`; `repo` and `repo_path`, the repository's name and path as `wt repos` shows them; `name`; `path`; `branch` (null when detached); `main`; `record`, the record file's path; `profile`, the session's profile (null when none); `agent`, the session's agent as the brief shows it (null when none); `created` and `last_used` (RFC 3339 in UTC, null when not set); `marker` and `vars`, as in `wt.list.v1`; `context_file` and `journal_file`, the paths of the session's `context.md` and `journal.md`, whether they exist or not; `next_step`, the session's next step as a string, its lines joined by line breaks, or null when it has none (see the `session-context` capability, "Next step of a context"); and the state fields of `wt.list.v1` (`changes`, `base`, `upstream`, `last_commit`, `operation`, `integration`), with the same values and nulls. Paths SHALL be absolute, in the operating system's native form. With `wt resume`, the shell SHALL move as without `--json`.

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
