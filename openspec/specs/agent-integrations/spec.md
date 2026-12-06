# agent-integrations Specification

## Purpose
Defines how `wt` learns, without the user doing anything, whether the agent of a session is working or waiting: `wt agent install` and `wt agent uninstall`, which add and remove hooks in the user configuration of `claude`, `codex`, `copilot`, `gemini` and `opencode`, and the hidden command those hooks run, which writes the agent's marker and its state in the session's record.

## Requirements

### Requirement: Agent command line
`wt agent install <agent>...` and `wt agent uninstall <agent>...` SHALL take one or more agent names and only the global flags. The integrations SHALL be `claude`, `codex`, `copilot`, `gemini` and `opencode`, whatever the user file defines in `[agents.<name>]`. A name that is not one of them, or no name, SHALL be a usage error (exit 2) whose message names the integrations; nothing SHALL be written. A name given twice SHALL count once. The agents SHALL be processed in the order given, and when one fails the ones before it SHALL keep their result, the ones after it SHALL NOT be processed, and the exit code SHALL be 1. `wt agent` without a subcommand SHALL print its help and exit 0; an unknown subcommand SHALL be a usage error. Neither command SHALL need a repository, the shell integration or a configuration file, or run any hook of `wt`.

#### Scenario: Install one agent
- **WHEN** the user runs `wt agent install claude` outside any repository
- **THEN** the exit code is 0

#### Scenario: Agent without integration
- **WHEN** the user file contains `[agents.aider]` with `command = ["aider"]` and the user runs `wt agent install aider`
- **THEN** stderr names `aider` and `claude`, `codex`, `copilot`, `gemini` and `opencode`
- **AND** no file is written
- **AND** the exit code is 2

#### Scenario: No agent named
- **WHEN** the user runs `wt agent install`
- **THEN** the exit code is 2

### Requirement: Integration files
Each integration SHALL be written to one file of the agent's user configuration, never to the configuration of a project:

| Integration | File | Kind |
|---|---|---|
| `claude` | `<home>/.claude/settings.json` | shared: `wt` owns entries under its key `hooks` |
| `codex` | `$CODEX_HOME/hooks.json`, or `<home>/.codex/hooks.json` when `CODEX_HOME` is unset or empty | shared: `wt` owns entries under its key `hooks` |
| `copilot` | `$COPILOT_HOME/hooks/wt.json`, or `<home>/.copilot/hooks/wt.json` when `COPILOT_HOME` is unset or empty | owned: the whole file is `wt`'s |
| `gemini` | `<home>/.gemini/settings.json` | shared: `wt` owns entries under its key `hooks` |
| `opencode` | `<home>/.config/opencode/plugins/wt.js` | owned: the whole file is `wt`'s |

`<home>` SHALL be the user's home directory on every operating system (`%USERPROFILE%` on Windows). Paths in messages SHALL be absolute, in the operating system's native form.

#### Scenario: Codex home
- **WHEN** `CODEX_HOME` is `<dir>` and the user runs `wt agent install codex`
- **THEN** `<dir>/hooks.json` exists
- **AND** `<home>/.codex/hooks.json` does not exist

#### Scenario: Files of the user, not of the project
- **WHEN** the user runs `wt agent install claude` inside a worktree whose root holds `.claude/settings.json`
- **THEN** that file is unchanged
- **AND** `<home>/.claude/settings.json` exists

### Requirement: Hook entries
The command line of every hook that `wt` installs SHALL be `git-wt agent hook <integration> <event>`, naming `git-wt` without a path, where `<event>` is one of `start`, `prompt`, `stop` and `end`. Each integration SHALL install one hook per event of its agent, as follows:

| Integration | `start` | `prompt` | `stop` | `end` |
|---|---|---|---|---|
| `claude` | `SessionStart` | `UserPromptSubmit` | `Stop` | `SessionEnd` |
| `codex` | `SessionStart` | `UserPromptSubmit` | `Stop` | `SessionEnd` |
| `copilot` | `sessionStart` | `userPromptSubmitted` | `agentStop` | `sessionEnd` |
| `gemini` | `SessionStart` | `BeforeAgent` | `AfterAgent` | `SessionEnd` |
| `opencode` | `session.created` | `chat.message` | `session.idle` | (none) |

In a shared file, each hook SHALL be one matcher group of the event, without matcher, holding one handler of type `command` with that command line and a timeout of 5 seconds in the unit the agent uses, or the agent's maximum for that event when it is lower; for `codex`, the handler SHALL also set `commandWindows` to the same line. The `copilot` file SHALL be `{"version": 1, "hooks": {...}}` with one entry per event whose `bash` and `powershell` are the command line and whose `timeoutSec` is 5. The `opencode` file SHALL be a plugin that, on each of its events, runs `git-wt agent hook opencode <event>` with a JSON object on its standard input whose `session_id` is the event's session id and whose `cwd` is the plugin's directory, and that ignores any failure of that command.

#### Scenario: Claude entries
- **WHEN** `<home>/.claude/settings.json` does not exist and the user runs `wt agent install claude`
- **THEN** the file parses as JSON whose `hooks` has the keys `SessionStart`, `UserPromptSubmit`, `Stop` and `SessionEnd`
- **AND** the handler of `Stop` has `type` `command` and `command` `git-wt agent hook claude stop`

#### Scenario: Copilot file
- **WHEN** the user runs `wt agent install copilot`
- **THEN** `<home>/.copilot/hooks/wt.json` parses as JSON with `version` 1
- **AND** its `agentStop` entry has `bash` and `powershell` `git-wt agent hook copilot stop`

#### Scenario: OpenCode plugin
- **WHEN** the user runs `wt agent install opencode`
- **THEN** `<home>/.config/opencode/plugins/wt.js` exists and contains `git-wt agent hook opencode`

### Requirement: Installing an integration
`wt agent install` SHALL, for each integration: create the file, and the directories it needs, when it does not exist; in a shared file, remove every handler whose command line starts with `git-wt agent hook ` and every matcher group and event left empty by that, then add the entries of "Hook entries"; in an owned file, write its whole content. Every other key, matcher group and handler of a shared file SHALL be kept, with its value and in its order. The file SHALL be written with two-space indentation and replaced as a whole, so that a reader sees either the old content or the new one. When the result is identical to the file, the file SHALL NOT be written.

For each integration, stdout SHALL have one line: `installed <integration> <file>` when the file had no entry of `wt`, `updated <integration> <file>` when it had different ones, and `unchanged <integration> <file>` when nothing changed. For `codex`, stderr SHALL have a `hint:` line saying that Codex runs new hooks only after they are approved with `/hooks`. A shared file that exists and is not a JSON object, or whose `hooks` is not an object, SHALL fail with exit code 1 and a message naming the file, without changing it. A file that cannot be written SHALL fail with exit code 1 and a message naming it.

#### Scenario: Other settings kept
- **WHEN** `<home>/.claude/settings.json` holds `{"model": "opus", "hooks": {"Stop": [{"hooks": [{"type": "command", "command": "say done"}]}]}}` and the user runs `wt agent install claude`
- **THEN** the file's first key is still `model`, with `opus`
- **AND** the `Stop` hooks are `say done` and `git-wt agent hook claude stop`, in that order
- **AND** stdout is `installed claude <home>/.claude/settings.json`

#### Scenario: Install twice
- **WHEN** the user runs `wt agent install gemini` twice
- **THEN** the second time stdout is `unchanged gemini <home>/.gemini/settings.json`
- **AND** each event of the file has exactly one handler whose command starts with `git-wt agent hook`

#### Scenario: Entries of an older version
- **WHEN** `<home>/.gemini/settings.json` has under `AfterAgent` a handler with the command `git-wt agent hook gemini old-event`, and the user runs `wt agent install gemini`
- **THEN** no handler of the file has `old-event`
- **AND** stdout starts with `updated gemini`

#### Scenario: Settings that are not JSON
- **WHEN** `<home>/.claude/settings.json` holds `{ "model": ` and the user runs `wt agent install claude`
- **THEN** stderr names `settings.json`
- **AND** the file is unchanged
- **AND** the exit code is 1

#### Scenario: Codex asks for approval
- **WHEN** the user runs `wt agent install codex`
- **THEN** stderr has a `hint:` line naming `/hooks`
- **AND** the exit code is 0

### Requirement: Uninstalling an integration
`wt agent uninstall` SHALL, for each integration: in a shared file, remove every handler whose command line starts with `git-wt agent hook `, and every matcher group and event left empty by that, and the key `hooks` when it is left empty, keeping everything else as "Installing an integration" does; delete an owned file. It SHALL NOT delete a shared file, even when it is left as an empty object. stdout SHALL have one line per integration: `removed <integration> <file>`, or `not installed <integration>` when the file does not exist or has no entry of `wt`. Errors SHALL be those of "Installing an integration".

#### Scenario: Uninstall keeps the rest
- **WHEN** the user installed `claude` in a `settings.json` that held `{"model": "opus"}`, and runs `wt agent uninstall claude`
- **THEN** the file parses as `{"model": "opus"}`
- **AND** stdout is `removed claude <home>/.claude/settings.json`

#### Scenario: Owned file deleted
- **WHEN** the user installed `opencode` and runs `wt agent uninstall opencode`
- **THEN** `<home>/.config/opencode/plugins/wt.js` does not exist

#### Scenario: Nothing to uninstall
- **WHEN** `<home>/.copilot/hooks/wt.json` does not exist and the user runs `wt agent uninstall copilot`
- **THEN** stdout is `not installed copilot`
- **AND** the exit code is 0

### Requirement: Dry run and JSON of install and uninstall
With `--dry-run`, `wt agent install` and `wt agent uninstall` SHALL perform every check, with the same errors and exit codes, and print the lines they would print with `would ` before them (`would install`, `would update`, `would remove`, and `unchanged` and `not installed` as they are), without writing or deleting any file. With `--json`, they SHALL print instead `{"schema":"wt.integration.v1","integrations":[...]}`, one object per integration in the order processed, with `agent`, `file` (null for `not installed`) and `result`, one of `installed`, `updated`, `unchanged`, `removed` and `not_installed`, and with `--dry-run` the result it would have.

#### Scenario: Preview an install
- **WHEN** `<home>/.claude/settings.json` does not exist and the user runs `wt agent install claude --dry-run`
- **THEN** stdout is `would install claude <home>/.claude/settings.json`
- **AND** the file does not exist

#### Scenario: Install as JSON
- **WHEN** the user runs `wt agent install claude copilot --json`
- **THEN** stdout parses as a JSON object with `schema` `wt.integration.v1`
- **AND** `integrations` has two objects, with `agent` `claude` and `copilot`, each with `result` `installed`

### Requirement: Hook command
`git-wt agent hook <integration> <event>` SHALL NOT be listed in the help of `wt` or of `wt agent`, nor offered by completions. It SHALL read one JSON object from its standard input and SHALL take the conversation's id from its field `session_id`, or `sessionId` when there is no `session_id`, and the directory from its field `cwd`. It SHALL find the session as follows: when the environment has a non-empty `WT_SESSION_DIR` (see the `session-context` capability, "Session environment") that names a directory under `<git-common-dir>/wt/sessions/`, the record in that directory; otherwise, the worktree that contains `cwd`, resolved as `git` resolves it, and its record (see the `branch-state` capability, "Worktree record"). It SHALL then apply the event as "Agent events" specifies.

It SHALL always exit with code 0 and SHALL write nothing to stdout or stderr, also when: the arguments are not two, or name an integration or an event it does not know; the standard input is empty or not a JSON object; `cwd` is missing and there is no `WT_SESSION_DIR`; `cwd` is not inside a worktree; the record cannot be read; or the record's lock is not acquired within 250 milliseconds. In all those cases it SHALL change no file. It SHALL NOT contact any remote, run any hook of `wt` or read the configuration of `wt`.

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
- `prompt`: set `agent_state` to `<agent>`, `state` `working` and `time` now, keeping `resume_ref` when `agent_state.agent` was `<agent>` and setting it to the conversation's id when it is not empty; set the marker to `🤖` with `source` `<agent>`.
- `stop`: as `prompt`, with `state` `waiting` and the marker `💬`.
- `end`: when `agent_state.agent` is `<agent>`, remove `agent_state.state` and set `time` to now; remove the marker when its `source` is `<agent>`.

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
