## MODIFIED Requirements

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
