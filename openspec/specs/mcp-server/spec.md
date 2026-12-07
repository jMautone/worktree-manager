# mcp-server Specification

## Purpose
Defines `wt mcp serve`, a Model Context Protocol server over standard input and output that gives an agent the sessions of `wt` as tools, resources and a prompt: reading the repositories, sessions, profiles, agents and launchers, and keeping a session's own memory (its note, marker and context), with the same documents and exit codes as the commands that do the same.

## Requirements

### Requirement: Serving over standard input and output
`wt mcp serve` SHALL run a Model Context Protocol server that reads messages from its standard input and writes messages to its standard output, one JSON-RPC message per line, as the protocol's stdio transport specifies. It SHALL answer clients of the protocol revisions `2025-06-18`, `2025-11-25` and `2026-07-28`, each with the revision the client asks for. It SHALL identify itself with the name `wt` and the version `wt version` prints, and SHALL give the client instructions: one paragraph that says what `wt` is and what its tools read and write. It SHALL write nothing to its standard output that is not a protocol message. It SHALL keep serving until its standard input ends, and SHALL then exit 0.

The server SHALL work from the directory it was started in, or from the one `-C` names (see the `cli-contract` capability, "Working directory override"): every target of a tool is resolved from there as `wt` resolves it in that directory, and `@` is the worktree that contains it. Before it reads its standard input, `wt mcp serve` SHALL read the configuration; a configuration error SHALL be written to stderr as for any command, and `wt mcp serve` SHALL exit 1 without serving. Warnings that the server or its tools find SHALL be written to stderr as `wt: warning: <message>` lines, and never in a result. `wt mcp serve` SHALL take no arguments; an argument, `--json` or `--dry-run` SHALL be a usage error (exit 2), and SHALL start no server. `wt mcp serve` SHALL NOT need the shell integration, run any hook, or change any file except through a tool of the group `sessions` (see "Tool groups").

`wt mcp` without a subcommand SHALL print its help and exit 0, as `wt session` does.

#### Scenario: Serve and stop
- **WHEN** a client starts `wt mcp serve` inside a repository, asks for its tools, and closes the server's standard input
- **THEN** the server answers with its list of tools
- **AND** its standard output holds only protocol messages
- **AND** the exit code is 0

#### Scenario: Revision 2025-11-25
- **WHEN** a client of the revision `2025-11-25` sends `initialize` and then asks for the tools
- **THEN** the server answers `initialize` with the revision `2025-11-25`, the name `wt` and the version of `wt version`

#### Scenario: Revision 2026-07-28
- **WHEN** a client of the revision `2026-07-28` calls `server/discover`
- **THEN** the answer includes the revision `2026-07-28` and the name `wt`

#### Scenario: Working directory
- **WHEN** a client starts `wt mcp serve -C <path of feat>` and calls `get_session` with the target `@`
- **THEN** the result is the session `feat`

#### Scenario: Invalid configuration
- **WHEN** the user file contains `repos_depth = 9` and a client starts `wt mcp serve`
- **THEN** stderr names `repos_depth`
- **AND** stdout is empty
- **AND** the exit code is 1

#### Scenario: Serve with --dry-run
- **WHEN** the user runs `wt mcp serve --dry-run`
- **THEN** the exit code is 2

### Requirement: Registering the server
`wt mcp --help` SHALL list, for each agent that `wt agent install` knows, the command that registers `git-wt mcp serve` in that agent for every project of the user, exactly as follows:

| Agent | Command |
|---|---|
| `claude` | `claude mcp add --scope user wt -- git-wt mcp serve` |
| `codex` | `codex mcp add wt -- git-wt mcp serve` |
| `copilot` | `copilot mcp add wt -- git-wt mcp serve` |
| `gemini` | `gemini mcp add --scope user wt git-wt mcp serve` |
| `opencode` | `opencode mcp add wt --global -- git-wt mcp serve` |

`wt` SHALL NOT write the configuration of an agent to register the server: neither `wt mcp` nor `wt agent install` does.

#### Scenario: Help with the commands
- **WHEN** the user runs `wt mcp --help`
- **THEN** stdout contains `claude mcp add --scope user wt -- git-wt mcp serve` and `opencode mcp add wt --global -- git-wt mcp serve`
- **AND** the exit code is 0

#### Scenario: Install does not register
- **WHEN** the user runs `wt agent install claude`
- **THEN** the files it changes are the ones the `agent-integrations` capability names, and no other

### Requirement: Tool groups
The key `mcp.tools` SHALL be the list of the groups of tools that the server exposes, of the user only (see the `config-layers` capability): `read`, the tools that only read, the resources and the prompt; and `sessions`, the tools that write in one session. Its default SHALL be `["read", "sessions"]`. Its environment variable, `WT_MCP_TOOLS`, SHALL be split into elements at `,`, ignoring empty elements and spaces around each one. An element that is not the name of a group SHALL fail every command that reads configuration with exit code 1 and a message naming the key, the element, the groups, and the file or environment variable that set it.

The server SHALL list exactly the tools of the groups in `mcp.tools`, sorted by name, and SHALL expose resources and the prompt only when `read` is in it:

| Group | Tools |
|---|---|
| `read` | `list_repos`, `list_sessions`, `get_session`, `resume_session`, `list_profiles`, `list_agents`, `list_launchers` |
| `sessions` | `append_session_note`, `set_session_status`, `update_session_context` |

A call to a tool the server does not list SHALL be answered as the protocol answers an unknown tool, and SHALL change nothing. The tools of `read` SHALL be marked as read-only; those of `sessions` as not read-only and not destructive, and `set_session_status` and `update_session_context` as idempotent.

#### Scenario: Default groups
- **WHEN** no configuration sets `mcp.tools` and a client asks for the tools
- **THEN** the list has the ten tools of the table, sorted by name

#### Scenario: Read only
- **WHEN** `WT_MCP_TOOLS=read` is set and a client asks for the tools
- **THEN** the list has the seven tools of `read`
- **AND** a call to `append_session_note` is answered as an unknown tool, and no journal changes

#### Scenario: Unknown group
- **WHEN** the user file contains `[mcp]` with `tools = ["read", "admin"]` and the user runs `wt config list`
- **THEN** stderr names `mcp.tools`, `admin`, `read`, `sessions` and the file
- **AND** the exit code is 1

#### Scenario: No groups
- **WHEN** the user file contains `[mcp]` with `tools = []` and a client asks for the tools, the resources and the prompts
- **THEN** each list is empty

### Requirement: Tool results
A tool that succeeds SHALL return its document (see each tool) as the result's structured content, and the same document, serialized as JSON, as the result's only text content. The document SHALL be the one the command named by the tool prints with `--json` in the same state, with the same fields and values, unless the tool says otherwise. Each tool SHALL declare the JSON Schema of its arguments and of its document. A target argument SHALL accept what the command it names accepts: a worktree's name or branch, `<repo>:<name>`, `@` and `^`.

#### Scenario: Same document as the command
- **WHEN** a client calls `get_session` with the target `feat`
- **THEN** the structured content equals what `wt session show feat --json` prints in the same directory and state
- **AND** the text content parses as that same JSON object

### Requirement: Tool errors
A tool that fails as its command would fail SHALL return a result marked as an error, change nothing that its command would not have changed, and carry as structured content the `wt.error.v1` document of that failure: `schema` `wt.error.v1`, `code` the exit code the command would have exited with, `message`, and `hints` when there are any (see the `cli-contract` capability, "Machine-readable output"). Its text content SHALL be the lines the command writes to stderr without `--json`: `wt: <message>` and one `hint: <hint>` line per hint. An argument that is missing, unknown or of the wrong type SHALL be a result marked as an error, whose text names the argument, and SHALL change nothing. An error of one call SHALL NOT stop the server.

#### Scenario: Unknown worktree
- **WHEN** a client calls `get_session` with the target `nope` and no worktree is named `nope`
- **THEN** the result is marked as an error
- **AND** its structured content has `schema` `wt.error.v1` and `code` 3
- **AND** the server answers the next call

#### Scenario: Missing argument
- **WHEN** a client calls `get_session` without a target
- **THEN** the result is marked as an error, and its text names `target`

### Requirement: Reading tools
The tools of the group `read` SHALL be:

- `list_repos`, without arguments: the `wt.repos.v1` document of `wt repos --json`, with its errors.
- `list_sessions`, with the optional arguments `repo` (a string), `all_repos` and `full` (booleans, false by default): the `wt.list.v1` document of `wt list --json`, with `--full` when `full` is true and `--all-repos` when `all_repos` is true. With `repo`, the document SHALL be the one `wt list --json` prints in the repository that `repo` names as the repository side of a qualified target (see the `cross-repo-resolution` capability, "Repository side"), with its errors. `repo` together with `all_repos` SHALL be a usage error (code 2).
- `get_session`, with the argument `target`: the `wt.session.v1` document of `wt session show <target> --json`.
- `resume_session`, with the argument `target` and the optional arguments `agent` (a string) and `fresh` (a boolean): the `wt.session.v1` document of `get_session`, with two more fields: `brief`, the brief as `wt session show` prints it, and `resume`, an object with `command`, the command line that resumes the session from a shell (`wt resume <target>` with the target as `wt` names the session: its `NAME`, or `<repo>:<NAME>` for a worktree of another repository); `agent`, the agent that `wt resume` would run, as the `sessions` capability chooses it ("Agent of a resume"), with `agent` as `--agent=<agent>` and `fresh` as `--fresh`, or null; and `agent_command`, the agent's command line, rendered as `wt resume` would run it, or null without an agent. `resume_session` SHALL resolve its target as `wt resume <target>` does, with the same errors, and SHALL NOT run a hook, record the use of the session, open a launcher or run an agent.
- `list_profiles`, `list_agents` and `list_launchers`, without arguments: the `wt.config.list.v1` document of `wt config list --json`, with only the keys of the table `profiles`, `agents` or `launchers` respectively, in the same order, and, for `list_profiles`, the key `default_profile` and, for `list_agents`, the key `agent`, before them.

#### Scenario: Sessions of another repository
- **WHEN** `repos_root` names the parent of the repositories `api` and `web`, the server runs in `web`, and a client calls `list_sessions` with `repo` `api`
- **THEN** the structured content has `schema` `wt.list.v1` and the worktrees of `api`

#### Scenario: Resume a session without moving
- **WHEN** the session `feat` has the agent `claude` and the conversation `abc`, and a client calls `resume_session` with the target `feat`
- **THEN** the structured content has `schema` `wt.session.v1`, `name` `feat` and a `brief` that contains the path of `feat`
- **AND** `resume.command` is `wt resume feat`, `resume.agent` is `claude` and `resume.agent_command` contains `abc`
- **AND** the session's `last_used` did not change and no hook ran

#### Scenario: Agents
- **WHEN** the user file defines `[agents.aider]` with `command = ["aider"]` and `agent = "aider"`, and a client calls `list_agents`
- **THEN** the structured content has `schema` `wt.config.list.v1`, its first key is `agent` with value `aider`
- **AND** it has the key `agents.aider.command` and no key that starts with `launchers.` or `profiles.`

### Requirement: Session memory tools
The tools of the group `sessions` SHALL write only in the session that their `target` names, resolved as `wt session note` resolves it, with its errors:

- `append_session_note`, with the arguments `target` and `text`: what `wt session note <target> <text>` does (see the `session-context` capability, "Adding a note"), with its errors; its document SHALL be the session's `wt.session.v1` document once the note is added.
- `set_session_status`, with the argument `target` and either `text` (a string) or `clear` (a boolean): what `wt mark <target> <text>` or `wt mark <target> --clear` does (see the `branch-state` capability), with its errors, except that a marker it sets SHALL have `mcp` as its source. Both `text` and `clear` true, or neither, SHALL be a usage error (code 2). Its document SHALL be the `wt.mark.v1` document of the marker once it is set or removed.
- `update_session_context`, with the arguments `target`, `section` (one of `goal`, `decisions`, `next_step` and `links`) and `text`: it SHALL replace the body of the section of the session's context whose heading is `## Goal`, `## Decisions`, `## Next step` or `## Links` respectively, compared ignoring letter case and trailing spaces. The body is every line after the heading up to the next line that starts with `# ` or `## `, or the end of the file. The new body SHALL be `text`, preceded by an empty line and followed by an empty line, with its trailing line breaks removed; an empty `text` empties the section. Every other line SHALL be kept as it was. When the session has no context, the content SHALL start from the context template; when the context has no such heading, the heading and its body SHALL be added at the end. The result SHALL be written as the `session-context` capability writes a context ("Context file"): at once, under the record's lock, and deleted when it is left empty or equal to the template. A `section` that is not one of the four SHALL be a usage error (code 2); a `text` that contains a control character other than a line break or a tab SHALL be a usage error (code 2). Its document SHALL be the session's `wt.session.v1` document once the context is written.

#### Scenario: Note
- **WHEN** a client calls `append_session_note` with the target `feat` and the text `token test written`
- **THEN** the journal of `feat` ends with a note whose text is `token test written`
- **AND** the structured content has `schema` `wt.session.v1` and `name` `feat`

#### Scenario: Status from an agent
- **WHEN** a client calls `set_session_status` with the target `feat` and the text `review`
- **THEN** the marker of `feat` is `review` with source `mcp`
- **AND** the structured content has `schema` `wt.mark.v1` and a `marker` with `source` `mcp`

#### Scenario: Status kept by the agent's hooks
- **WHEN** a client set the marker of `feat` to `review` with `set_session_status`, and then the hooks of `claude` receive a prompt in `feat`
- **THEN** the marker of `feat` is still `review` with source `mcp`

#### Scenario: Next step of a new context
- **WHEN** the session `feat` has no context and a client calls `update_session_context` with the target `feat`, the section `next_step` and the text `Write the expiry test`
- **THEN** the `context.md` of `feat` has the four headings of the template, and `Write the expiry test` under `## Next step`
- **AND** the `next_step` of the structured content is `Write the expiry test`

#### Scenario: Other sections kept
- **WHEN** the `context.md` of `feat` has `Fix the token refresh.` under `## Goal` and `old step` under `## Next step`, and a client calls `update_session_context` with the section `next_step` and the text `new step`
- **THEN** `context.md` still has `Fix the token refresh.` under `## Goal`
- **AND** it has `new step`, and not `old step`, under `## Next step`

#### Scenario: Unknown section
- **WHEN** a client calls `update_session_context` with the section `notes`
- **THEN** the result is marked as an error with `code` 2
- **AND** no context changes

### Requirement: Session resources
With the group `read`, the server SHALL offer three resource templates, whose `{repo}` is the name of a repository as the `repo` of `wt.session.v1` gives it, and `{name}` the `NAME` of one of its worktrees:

- `wt://session/{repo}/{name}/context`: the session's `context.md`, as `text/markdown`.
- `wt://session/{repo}/{name}/journal`: the session's `journal.md`, as `text/markdown`.
- `wt://session/{repo}/{name}/logs/{event}`: the log of the last run of the background hook `{event}`, or of the last launch with `{event}` `launch`, for that worktree (see the `hooks` capability, "Background hooks", and the `launchers` capability), as `text/plain`.

When `{repo}` is the name of the repository of the server's directory, `{name}` SHALL be resolved there; otherwise the pair SHALL be resolved as the qualified target `{repo}:{name}` (see the `cross-repo-resolution` capability). Reading a resource whose session cannot be resolved, or whose file does not exist, SHALL be answered as the protocol answers a resource that is not found. The list of resources SHALL hold the context, the journal and each log of every worktree of the repository of the server's directory that has that file, and nothing else. Reading a resource SHALL change nothing.

#### Scenario: Read a context
- **WHEN** the server runs in the repository `app`, the session `feat` has a context, and a client reads `wt://session/app/feat/context`
- **THEN** the content is the `context.md` of `feat`, as `text/markdown`

#### Scenario: Missing journal
- **WHEN** the session `feat` has no journal and a client reads `wt://session/app/feat/journal`
- **THEN** the answer is the protocol's error for a resource that is not found

#### Scenario: Listed resources
- **WHEN** in the repository of the server, only `feat` has a context and only `fix` a journal, and a client asks for the resources
- **THEN** the list is `wt://session/app/feat/context` and `wt://session/app/fix/journal`, in some order

### Requirement: Handoff prompt
With the group `read`, the server SHALL offer the prompt `handoff`, with the required argument `target`, resolved as `get_session` resolves it, with its errors. Its result SHALL be one message from the user that holds, in this order: a line that asks to continue the session's work; the session's brief as `wt session show` prints it; under the heading `## Context`, the session's context, or the line `(no context)`; and under the heading `## Journal`, the last 20 notes of its journal, oldest first, or the line `(no notes)`. Getting the prompt SHALL change nothing.

#### Scenario: Handoff of a session
- **WHEN** the session `feat` has a context with `Fix the token refresh.` and 25 notes, and a client gets the prompt `handoff` with the target `feat`
- **THEN** the message contains the brief of `feat`, `Fix the token refresh.` and the last 20 notes, and not the first 5

#### Scenario: Handoff without memory
- **WHEN** the session `feat` has neither context nor journal, and a client gets the prompt `handoff` with the target `feat`
- **THEN** the message contains `(no context)` and `(no notes)`
