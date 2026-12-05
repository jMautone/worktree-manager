## MODIFIED Requirements

### Requirement: Record format
A record SHALL be a TOML document, encoded in UTF-8, with these keys:

| Key | Type | Content |
|---|---|---|
| `schema` | string | `wt.session.v1` |
| `marker.text` | string | the marker's text |
| `marker.source` | string | who set the marker: `user` when `wt mark` set it |
| `marker.time` | offset date-time | when the marker was set, in UTC |
| `vars.<key>` | string | the value of the variable `<key>` |
| `agent` | string | the name of the session's agent (see the `sessions` capability) |
| `created` | offset date-time | when `wt create` created the worktree, in UTC |
| `last_used` | offset date-time | the worktree's last use (see the `sessions` capability, "Last use"), in UTC |

The table `marker` SHALL be present only when the worktree has a marker, the table `vars` only when it has at least one variable, and `agent`, `created` and `last_used` only when they are set. When a command changes a record, every key and table of the record that this table does not name SHALL be kept with its value. When a change leaves the record without a marker and without variables, and the record has no other key than `schema`, the file SHALL be deleted, and its directory too when it is left empty; a record that keeps `agent`, `created` or `last_used` is not empty.

#### Scenario: Marker and a variable
- **WHEN** the user runs `wt mark feat "🤖 refactor"` and then `wt var feat ticket=ABC-123`
- **THEN** the record of `feat` parses as TOML with `schema` `wt.session.v1`
- **AND** `marker.text` is `🤖 refactor` and `marker.source` is `user`
- **AND** `marker.time` is a date-time in UTC
- **AND** `vars.ticket` is `ABC-123`

#### Scenario: Unknown keys kept
- **WHEN** the record of `feat` has `schema = "wt.session.v1"`, the key `profile = "work"` and the table `[agent_state]` with `resume_ref = "x"`, and the user runs `wt mark feat review`
- **THEN** the record still has `profile` `work` and `agent_state.resume_ref` `x`

#### Scenario: Empty record deleted
- **WHEN** the worktree `feat`, created with `git worktree add`, has the marker `review` and no variables, and the user runs `wt mark feat --clear`
- **THEN** the directory `<git-common-dir>/wt/sessions/feat` no longer exists

#### Scenario: Session keys keep the record
- **WHEN** the user ran `wt create feat --agent=claude`, then `wt mark feat review` and `wt mark feat --clear`
- **THEN** the record of `feat` still exists, with `agent` `claude` and without `marker`

#### Scenario: Session keys
- **WHEN** the user runs `wt create feat --agent=claude`
- **THEN** the record of `feat` has `agent` `claude`, and `created` and `last_used` are date-times in UTC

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
