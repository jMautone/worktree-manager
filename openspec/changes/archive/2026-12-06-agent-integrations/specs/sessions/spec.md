## MODIFIED Requirements

### Requirement: Session document
`wt session show <target> --json`, and `wt resume <target> --no-agent --json` in place of its brief, SHALL print the `wt.session.v1` document: a JSON object with `schema` `wt.session.v1`; `repo` and `repo_path`, the repository's name and path as `wt repos` shows them; `name`; `path`; `branch` (null when detached); `main`; `record`, the record file's path; `profile`, the session's profile (null when none); `agent`, the session's agent as the brief shows it (null when none); `created` and `last_used` (RFC 3339 in UTC, null when not set); `marker` and `vars`, as in `wt.list.v1`; `context_file` and `journal_file`, the paths of the session's `context.md` and `journal.md`, whether they exist or not; `next_step`, the session's next step as a string, its lines joined by line breaks, or null when it has none (see the `session-context` capability, "Next step of a context"); `agent_state`, as in `wt.list.v1`; and the state fields of `wt.list.v1` (`changes`, `base`, `upstream`, `last_commit`, `operation`, `integration`), with the same values and nulls. Paths SHALL be absolute, in the operating system's native form. With `wt resume`, the shell SHALL move as without `--json`.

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
