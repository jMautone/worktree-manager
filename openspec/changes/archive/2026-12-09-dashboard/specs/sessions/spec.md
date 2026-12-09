## ADDED Requirements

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

## MODIFIED Requirements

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
