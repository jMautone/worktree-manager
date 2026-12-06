## ADDED Requirements

### Requirement: Loose-end sources
The integrations with loose ends, and where the hook reads them, SHALL be these, with the fields of each integration's own hook input:

| Integration | Last message of `stop` | `failure` is a cut when | Text of `failure` | Reasons of `end` that are a cut |
|---|---|---|---|---|
| `claude` | `last_assistant_message`, a string | always | `last_assistant_message`, a string; when it is empty, `error`, a string | none |
| `copilot` | none | `errorContext` (or `error_context`) is `model_call` or `system`, and `recoverable` is the boolean `false` | `error.message`, a string; when it is empty, `error.name`, a string | `reason`, a string, is `error`, `abort` or `timeout` |

An integration that is not in this table SHALL have no loose ends. The table SHALL NOT be configurable. For an integration whose `stop` carries no message, no loose end of kind `pending` or `question` SHALL be recorded.

#### Scenario: Copilot leaves no promise
- **WHEN** the hook runs `git-wt agent hook copilot stop` inside `feat` with `last_assistant_message` `Queda pendiente el test de expiración del token.`, and then `git-wt agent hook copilot end` with `reason` `complete`
- **THEN** `wt mark feat` prints nothing
- **AND** the record of `feat` has no `agent_state.loose_end`

#### Scenario: Codex has no loose ends
- **WHEN** the hook runs `git-wt agent hook codex prompt` and then `git-wt agent hook codex end` inside `feat`
- **THEN** `wt mark feat` prints nothing

## MODIFIED Requirements

### Requirement: Hook entries
The command line of every hook that `wt` installs SHALL be `git-wt agent hook <integration> <event>`, naming `git-wt` without a path, where `<event>` is one of `start`, `prompt`, `stop`, `failure` and `end`. Each integration SHALL install one hook per event of its agent, as follows:

| Integration | `start` | `prompt` | `stop` | `failure` | `end` |
|---|---|---|---|---|---|
| `claude` | `SessionStart` | `UserPromptSubmit` | `Stop` | `StopFailure` | `SessionEnd` |
| `codex` | `SessionStart` | `UserPromptSubmit` | `Stop` | (none) | `SessionEnd` |
| `copilot` | `sessionStart` | `userPromptSubmitted` | `agentStop` | `errorOccurred` | `sessionEnd` |
| `gemini` | `SessionStart` | `BeforeAgent` | `AfterAgent` | (none) | `SessionEnd` |
| `opencode` | `session.created` | `chat.message` | `session.idle` | (none) | (none) |

In a shared file, each hook SHALL be one matcher group of the event, without matcher, holding one handler of type `command` with that command line and a timeout of 5 seconds in the unit the agent uses, or the agent's maximum for that event when it is lower; for `codex`, the handler SHALL also set `commandWindows` to the same line. The `copilot` file SHALL be `{"version": 1, "hooks": {...}}` with one entry per event whose `bash` and `powershell` are the command line and whose `timeoutSec` is 5. The `opencode` file SHALL be a plugin that, on each of its events, runs `git-wt agent hook opencode <event>` with a JSON object on its standard input whose `session_id` is the event's session id and whose `cwd` is the plugin's directory, and that ignores any failure of that command.

#### Scenario: Claude entries
- **WHEN** `<home>/.claude/settings.json` does not exist and the user runs `wt agent install claude`
- **THEN** the file parses as JSON whose `hooks` has the keys `SessionStart`, `UserPromptSubmit`, `Stop`, `StopFailure` and `SessionEnd`
- **AND** the handler of `Stop` has `type` `command` and `command` `git-wt agent hook claude stop`
- **AND** the handler of `StopFailure` has `type` `command` and `command` `git-wt agent hook claude failure`

#### Scenario: Integration of an earlier version
- **WHEN** `<home>/.claude/settings.json` holds the entries of `wt` for `SessionStart`, `UserPromptSubmit`, `Stop` and `SessionEnd`, without `StopFailure`, and the user runs `wt agent install claude`
- **THEN** the result for `claude` is `updated`
- **AND** the file has the handler of `StopFailure`

#### Scenario: Copilot file
- **WHEN** the user runs `wt agent install copilot`
- **THEN** `<home>/.copilot/hooks/wt.json` parses as JSON with `version` 1
- **AND** its `agentStop` entry has `bash` and `powershell` `git-wt agent hook copilot stop`

#### Scenario: OpenCode plugin
- **WHEN** the user runs `wt agent install opencode`
- **THEN** `<home>/.config/opencode/plugins/wt.js` exists and contains `git-wt agent hook opencode`

#### Scenario: Copilot error entry
- **WHEN** the user runs `wt agent install copilot`
- **THEN** the `errorOccurred` entry of `<home>/.copilot/hooks/wt.json` has `bash` and `powershell` `git-wt agent hook copilot failure`

#### Scenario: Copilot integration of an earlier version
- **WHEN** `<home>/.copilot/hooks/wt.json` is the file of `wt` without `errorOccurred` and the user runs `wt agent install copilot`
- **THEN** the result for `copilot` is `updated`

### Requirement: Hook command
`git-wt agent hook <integration> <event>` SHALL NOT be listed in the help of `wt` or of `wt agent`, nor offered by completions. It SHALL read one JSON object from its standard input and SHALL take the conversation's id from its field `session_id`, or `sessionId` when there is no `session_id`, and the directory from its field `cwd`. For the events `stop`, `failure` and `end` it SHALL also read the fields that "Loose-end sources" names for its integration; a field that is missing, or whose value is not of the type that table gives, SHALL count as empty, and a boolean as unknown. It SHALL find the session as follows: when the environment has a non-empty `WT_SESSION_DIR` (see the `session-context` capability, "Session environment") that names a directory under `<git-common-dir>/wt/sessions/`, the record in that directory; otherwise, the worktree that contains `cwd`, resolved as `git` resolves it, and its record (see the `branch-state` capability, "Worktree record"). It SHALL then apply the event as "Agent events" specifies.

It SHALL always exit with code 0 and SHALL write nothing to stdout or stderr, also when: the arguments are not two, or name an integration or an event it does not know, or an event that the integration does not install; the standard input is empty or not a JSON object; `cwd` is missing and there is no `WT_SESSION_DIR`; `cwd` is not inside a worktree; the record cannot be read; or the record's lock is not acquired within 250 milliseconds. In all those cases it SHALL change no file. It SHALL NOT contact any remote, run any hook of `wt` or read the configuration of `wt`.

#### Scenario: Prompt in a worktree
- **WHEN** the standard input is `{"session_id": "abc", "cwd": "<path of feat>"}` and the hook runs `git-wt agent hook claude prompt` without `WT_SESSION_DIR`
- **THEN** `wt mark feat` prints `🤖`
- **AND** stdout and stderr are empty
- **AND** the exit code is 0

#### Scenario: Session from the environment
- **WHEN** `WT_SESSION_DIR` is the record directory of `feat`, the standard input is `{"session_id": "abc", "cwd": "<path of fix>"}`, and the hook runs `git-wt agent hook codex stop`
- **THEN** `wt mark feat` prints `💬`
- **AND** `fix` has no marker

#### Scenario: Corrupt input
- **WHEN** the standard input is `{"session_` and the hook runs `git-wt agent hook claude prompt` inside `feat`
- **THEN** stdout and stderr are empty
- **AND** the record of `feat` is unchanged
- **AND** the exit code is 0

#### Scenario: Outside a repository
- **WHEN** the standard input is `{"session_id": "abc", "cwd": "<a directory outside any repository>"}` and the hook runs `git-wt agent hook gemini stop`
- **THEN** stdout and stderr are empty and the exit code is 0

#### Scenario: Unknown event
- **WHEN** the hook runs `git-wt agent hook claude later` with a valid input inside `feat`
- **THEN** the record of `feat` is unchanged and the exit code is 0

#### Scenario: Record locked
- **WHEN** the lock file of the record of `feat` exists and the hook runs `git-wt agent hook claude prompt` with a valid input inside `feat`
- **THEN** the exit code is 0 within one second
- **AND** the record of `feat` is unchanged

### Requirement: Agent events
The hook SHALL change the session's record as "Writing a record" of the `branch-state` capability specifies, creating it when the worktree has none, and SHALL apply the event of `<integration>`, `<agent>` below:

- `start`: when `agent_state.agent` is not `<agent>`, replace the table `agent_state` with one whose `agent` is `<agent>`; then set `agent_state.resume_ref` to the conversation's id when it is not empty. The marker and `agent_state.state` SHALL NOT change.
- `prompt`: set `agent_state` to `<agent>`, `state` `working` and `time` now, keeping `resume_ref` when `agent_state.agent` was `<agent>` and setting it to the conversation's id when it is not empty, and without `loose_end`; set the marker to `🤖` with `source` `<agent>`.
- `stop`: as `prompt`, with `state` `waiting` and the marker `💬`. For an integration whose `stop` carries the last message (see "Loose-end sources"), `agent_state.loose_end` SHALL then be the loose end that "Loose ends" finds in it, with `time` now, or SHALL be absent when it finds none. For an integration with loose ends whose `stop` carries no message, an `agent_state.loose_end` of kind `interrupted` that `agent_state` had before the event SHALL be kept, and the marker SHALL be `✂️` instead of `💬`.
- `failure`: when the failure is a cut, as "Loose-end sources" specifies for the integration, as `prompt`, with `state` `waiting`, the marker `✂️` and `agent_state.loose_end` with `kind` `interrupted`, `time` now and, as `text`, the text of the failure that the table gives, normalized as "Loose ends" specifies for a phrase and left out when it is empty. When it is not a cut, the event SHALL change nothing.
- `end`: when `agent_state.agent` is `<agent>`, remove `agent_state.state` and set `time` to now; for an integration with loose ends, when `agent_state.state` was `working` or the reason of the end is a cut for the integration (see "Loose-end sources"), also set `agent_state.loose_end` to `kind` `interrupted`, without `text`, with `time` now. Then, when the marker's `source` is `<agent>`: for an integration with loose ends, when `agent_state.agent` is `<agent>` and `agent_state.loose_end` is set, set the marker to the glyph of its kind (`⏸️` for `pending`, `💬` for `question`, `✂️` for `interrupted`), with `source` `<agent>` and `time` now; otherwise, remove the marker.

An *integration with loose ends* is one that has a row in "Loose-end sources"; only those install `failure` (see "Hook entries"), and only for those do `stop` and `end` read or write `agent_state.loose_end`: for the other integrations they behave as without it, and a `stop` or `end` of another integration leaves a `loose_end` in place only when `agent_state.agent` is still the agent that wrote it. The glyphs SHALL be U+1F916 (`🤖`) and U+1F4AC (`💬`), and U+23F8 U+FE0F (`⏸️`) and U+2702 U+FE0F (`✂️`), each followed by the emoji presentation selector so that a terminal shows it two columns wide, as it shows the other two.

A marker whose `source` is not `<agent>`, `user` included, SHALL NOT be set, replaced or removed by any event; `agent_state` SHALL still change. Times SHALL be in UTC.

#### Scenario: Working, then waiting
- **WHEN** the hook runs `git-wt agent hook claude prompt` and then `git-wt agent hook claude stop` inside `feat`, both with `session_id` `abc`
- **THEN** `wt mark feat` prints `💬`
- **AND** the record of `feat` has `marker.source` `claude`, `agent_state.agent` `claude`, `agent_state.state` `waiting` and `agent_state.resume_ref` `abc`

#### Scenario: Marker of the user kept
- **WHEN** the user ran `wt mark feat review` and the hook runs `git-wt agent hook claude prompt` inside `feat`
- **THEN** `wt mark feat` prints `review`
- **AND** the record of `feat` has `agent_state.state` `working`

#### Scenario: Session closed
- **WHEN** the agent of `feat` left the marker `💬` with `source` `codex` and the hook runs `git-wt agent hook codex end` inside `feat`
- **THEN** `wt mark feat` prints nothing
- **AND** the record of `feat` has `agent_state.agent` `codex`, keeps `agent_state.resume_ref`, and has no `agent_state.state`

#### Scenario: Marker of another agent
- **WHEN** the marker of `feat` is `🤖` with `source` `claude` and the hook runs `git-wt agent hook gemini end` inside `feat`
- **THEN** `wt mark feat` prints `🤖`

#### Scenario: Start keeps the marker
- **WHEN** the marker of `feat` is `💬` with `source` `claude` and the hook runs `git-wt agent hook claude start` with `session_id` `def`
- **THEN** `wt mark feat` prints `💬`
- **AND** `agent_state.resume_ref` is `def`

#### Scenario: Worktree without a record
- **WHEN** the worktree `old` was created with `git worktree add` and the hook runs `git-wt agent hook copilot prompt` inside it
- **THEN** the record of `old` exists, with the marker `🤖` and `agent_state.agent` `copilot`

#### Scenario: Promise when the session closes
- **WHEN** the hook runs `git-wt agent hook claude stop` inside `feat` with `last_assistant_message` `Listo el login. Queda pendiente el test de expiración del token.`, and then `git-wt agent hook claude end`
- **THEN** `wt mark feat` prints `⏸️`
- **AND** the record of `feat` has `agent_state.loose_end.kind` `pending` and `agent_state.loose_end.text` `Queda pendiente el test de expiración del token.`

#### Scenario: Promise while the session is open
- **WHEN** the hook runs `git-wt agent hook claude stop` inside `feat` with `last_assistant_message` `Listo el login. Queda pendiente el test de expiración del token.`
- **THEN** `wt mark feat` prints `💬`
- **AND** the record of `feat` has `agent_state.loose_end.kind` `pending`

#### Scenario: Unanswered question
- **WHEN** the hook runs `git-wt agent hook claude stop` inside `feat` with `last_assistant_message` `Encontré 40 notas de 2023. ¿Borro las notas viejas o las archivo?`, and then `git-wt agent hook claude end`
- **THEN** `wt mark feat` prints `💬`
- **AND** the record of `feat` has `agent_state.loose_end.kind` `question` and `agent_state.loose_end.text` `¿Borro las notas viejas o las archivo?`

#### Scenario: Turn cut by a usage limit
- **WHEN** the hook runs `git-wt agent hook claude failure` inside `feat` with `error` `rate_limit` and `last_assistant_message` `API Error: Rate limit reached`
- **THEN** `wt mark feat` prints `✂️`
- **AND** the record of `feat` has `agent_state.state` `waiting`, `agent_state.loose_end.kind` `interrupted` and `agent_state.loose_end.text` `API Error: Rate limit reached`

#### Scenario: Clean close
- **WHEN** the hook runs `git-wt agent hook claude stop` inside `feat` with `last_assistant_message` `Listo: el login usa el token nuevo y los tests pasan.`, and then `git-wt agent hook claude end`
- **THEN** `wt mark feat` prints nothing
- **AND** the record of `feat` has no `agent_state.loose_end`

#### Scenario: Closed in the middle of a turn
- **WHEN** the hook runs `git-wt agent hook claude prompt` and then `git-wt agent hook claude end` inside `feat`
- **THEN** `wt mark feat` prints `✂️`
- **AND** the record of `feat` has `agent_state.loose_end.kind` `interrupted` and no `agent_state.loose_end.text`

#### Scenario: The agent works again
- **WHEN** the marker of `feat` is `⏸️` with `source` `claude` and a `loose_end` of kind `pending`, and the hook runs `git-wt agent hook claude prompt` inside `feat`
- **THEN** `wt mark feat` prints `🤖`
- **AND** the record of `feat` has no `agent_state.loose_end`

#### Scenario: Marker of the user at the close
- **WHEN** the user ran `wt mark feat review`, and the hook runs `git-wt agent hook claude stop` inside `feat` with `last_assistant_message` `Queda pendiente el test de expiración del token.`, and then `git-wt agent hook claude end`
- **THEN** `wt mark feat` prints `review`
- **AND** the record of `feat` has `agent_state.loose_end.kind` `pending`

#### Scenario: Another agent
- **WHEN** the hook runs `git-wt agent hook codex stop` inside `feat` with `last_assistant_message` `Queda pendiente el test de expiración del token.`, and then `git-wt agent hook codex end`
- **THEN** `wt mark feat` prints nothing
- **AND** the record of `feat` has no `agent_state.loose_end`

#### Scenario: Copilot model error
- **WHEN** the hook runs `git-wt agent hook copilot failure` inside `feat` with `error` `{"message": "Model request failed: 503", "name": "APIError"}`, `errorContext` `model_call` and `recoverable` `false`
- **THEN** `wt mark feat` prints `✂️`
- **AND** the record of `feat` has `agent_state.loose_end.kind` `interrupted` and `agent_state.loose_end.text` `Model request failed: 503`

#### Scenario: Copilot tool error
- **WHEN** the hook runs `git-wt agent hook copilot prompt` inside `feat`, and then `git-wt agent hook copilot failure` with `errorContext` `tool_execution` and `recoverable` `false`
- **THEN** `wt mark feat` prints `🤖`
- **AND** the record of `feat` has no `agent_state.loose_end`

#### Scenario: Copilot recoverable error
- **WHEN** the hook runs `git-wt agent hook copilot failure` inside `feat` with `errorContext` `model_call` and `recoverable` `true`
- **THEN** the record of `feat` is unchanged

#### Scenario: Copilot stop after an error
- **WHEN** the hook runs, inside `feat`, `git-wt agent hook copilot prompt`, then `git-wt agent hook copilot failure` with a cut, and then `git-wt agent hook copilot stop`
- **THEN** `wt mark feat` prints `✂️`
- **AND** the record of `feat` has `agent_state.state` `waiting` and `agent_state.loose_end.kind` `interrupted`

#### Scenario: Copilot timeout
- **WHEN** the hook runs `git-wt agent hook copilot stop` inside `feat`, and then `git-wt agent hook copilot end` with `reason` `timeout`
- **THEN** `wt mark feat` prints `✂️`
- **AND** the record of `feat` has `agent_state.loose_end.kind` `interrupted` and no `agent_state.loose_end.text`

#### Scenario: Copilot clean close
- **WHEN** the hook runs `git-wt agent hook copilot stop` inside `feat`, and then `git-wt agent hook copilot end` with `reason` `user_exit`
- **THEN** `wt mark feat` prints nothing
- **AND** the record of `feat` has no `agent_state.loose_end`

#### Scenario: Copilot closed in the middle of a turn
- **WHEN** the hook runs `git-wt agent hook copilot prompt` and then `git-wt agent hook copilot end` with `reason` `user_exit` inside `feat`
- **THEN** `wt mark feat` prints `✂️`

### Requirement: Loose ends
The loose end of a last message of an integration whose `stop` carries it (see "Loose-end sources") SHALL be found as follows:

1. The text between a line that starts with three backticks and the next line that starts with three backticks, or the end of the message, SHALL be left out with both lines, and so SHALL the text between two backticks on the same line, with the backticks.
2. Of what is left, without the whitespace at its end, only the last 500 characters (Unicode code points) SHALL be read: the *tail*.
3. A *sentence* of the tail is a run of its text that contains no line break and ends at a `.`, `!` or `?` followed by whitespace or by the end of the tail, or at the end of the tail; it SHALL be taken without the whitespace around it.
4. When the tail, ignoring at its end whitespace and the characters `*`, `_`, `)`, `"`, `'`, `”` and `»`, ends with `?`, or when it contains a `¿` followed, later in the tail, by a `?`, the loose end SHALL be of kind `question`, and its text the last sentence of the tail that ends with `?`, ignoring those same characters at its end, or, when none does, the last sentence that contains a `?`.
5. Otherwise, when a sentence of the tail contains one of the pending phrases below and none of the negations below, the loose end SHALL be of kind `pending`, and its text the last such sentence.
6. Otherwise, there SHALL be no loose end.

The pending phrases SHALL be, in Spanish, `queda pendiente`, `quedan pendientes`, `queda para después`, `lo dejo para después`, `dejo pendiente`, `en un próximo paso`, `en el próximo paso`, `todavía falta`, `falta hacer` and `no llegué a`; in English, `left for later`, `leave it for later`, `i'll leave`, `still to do`, `still need to`, `next step would be`, `the next step is`, `follow-up`, `follow up`, `remaining work` and `not done yet`; and `TODO`, `FIXME` and `TBD`. The negations SHALL be `nada pendiente`, `no queda nada`, `no hay pendientes`, `sin pendientes`, `nothing left`, `nothing pending`, `no follow-up` and `no remaining`. A phrase or negation SHALL match only as whole words, not preceded or followed by a letter or a digit, and SHALL be compared ignoring case and the accents of `á`, `é`, `í`, `ó`, `ú` and `ü`, and treating `’` as `'`; `TODO`, `FIXME` and `TBD` SHALL match only in capital letters.

The text of a loose end SHALL be its sentence with every run of whitespace replaced by one space and, when it is longer than 200 characters, cut to 199 characters followed by `…`.

A loose end is *shown* when the worktree's marker has the `source` that `agent_state.agent` names and its text is the glyph of the loose end's kind (see "Agent events"); `wt list --full`, the brief and `{loose_end}` show only a shown loose end. Finding a loose end SHALL NOT read any file nor contact any network.

#### Scenario: Promise in Spanish
- **WHEN** the last message is `Ya migré la tabla de clientes. Queda pendiente el test de expiración del token.`
- **THEN** the loose end is of kind `pending` with the text `Queda pendiente el test de expiración del token.`

#### Scenario: Promise in English
- **WHEN** the last message is `The cart now keeps the yerba order. Next step would be wiring the cache.`
- **THEN** the loose end is of kind `pending` with the text `Next step would be wiring the cache.`

#### Scenario: TODO in capitals only
- **WHEN** the last message is `Dejé un TODO en auth.go para el refresh.`
- **THEN** the loose end is of kind `pending`
- **AND** for the last message `Ya está todo listo para el deploy.` there is no loose end

#### Scenario: Negation
- **WHEN** the last message is `Terminé la migración. No queda nada pendiente.`
- **THEN** there is no loose end

#### Scenario: Question and promise
- **WHEN** the last message is `Queda pendiente el test de expiración. ¿Lo hago ahora?`
- **THEN** the loose end is of kind `question` with the text `¿Lo hago ahora?`

#### Scenario: Question in English
- **WHEN** the last message is `I found two price lists for Mate & Co. Should I keep the newer one?`
- **THEN** the loose end is of kind `question` with the text `Should I keep the newer one?`

#### Scenario: Code left out
- **WHEN** the last message is `Listo, quedó así:`, a line with three backticks, the line `// TODO: borrar`, and a line with three backticks
- **THEN** there is no loose end

#### Scenario: Phrase out of the tail
- **WHEN** the last message is `Queda pendiente el test.` followed by 600 characters without any pending phrase, negation or `?`
- **THEN** there is no loose end
