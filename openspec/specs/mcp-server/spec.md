# mcp-server Specification

## Purpose
Defines `wt mcp serve`, a Model Context Protocol server over standard input and output that gives an agent the sessions of `wt` as tools, resources and a prompt: reading the repositories, sessions, profiles, agents and launchers, and keeping a session's own memory (its note, marker and context), with the same documents and exit codes as the commands that do the same.

## Requirements

### Requirement: Serving over standard input and output
`wt mcp serve` SHALL run a Model Context Protocol server that reads messages from its standard input and writes messages to its standard output, one JSON-RPC message per line, as the protocol's stdio transport specifies. It SHALL answer clients of the protocol revisions `2025-06-18`, `2025-11-25` and `2026-07-28`, each with the revision the client asks for. It SHALL identify itself with the name `wt` and the version `wt version` prints, and SHALL give the client instructions: one paragraph that says what `wt` is and what its tools read and write. It SHALL write nothing to its standard output that is not a protocol message. It SHALL keep serving until its standard input ends, and SHALL then exit 0.

The server SHALL work from the directory it was started in, or from the one `-C` names (see the `cli-contract` capability, "Working directory override"): every target of a tool is resolved from there as `wt` resolves it in that directory, and `@` is the worktree that contains it. Before it reads its standard input, `wt mcp serve` SHALL read the configuration; a configuration error SHALL be written to stderr as for any command, and `wt mcp serve` SHALL exit 1 without serving. Warnings that the server or its tools find SHALL be written to stderr as `wt: warning: <message>` lines, and never in a result. `wt mcp serve` SHALL take no arguments; an argument, `--json` or `--dry-run` SHALL be a usage error (exit 2), and SHALL start no server. `wt mcp serve` SHALL NOT need the shell integration, and SHALL NOT run any hook, change any file or launch anything except through a tool of the group `sessions` or `orchestration` (see "Tool groups").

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
The key `mcp.tools` SHALL be the list of the groups of tools that the server exposes, of the user only (see the `config-layers` capability): `read`, the tools that only read, the resources and the prompt; `sessions`, the tools that write in one session; and `orchestration`, the tools that create, launch, sync and close sessions. Its default SHALL be `["read", "sessions"]`. Its environment variable, `WT_MCP_TOOLS`, SHALL be split into elements at `,`, ignoring empty elements and spaces around each one. An element that is not the name of a group SHALL fail every command that reads configuration with exit code 1 and a message naming the key, the element, the groups, and the file or environment variable that set it.

The server SHALL list exactly the tools of the groups in `mcp.tools`, sorted by name, and SHALL expose resources and the prompt only when `read` is in it:

| Group | Tools |
|---|---|
| `read` | `list_repos`, `list_sessions`, `get_session`, `resume_session`, `list_profiles`, `list_agents`, `list_launchers` |
| `sessions` | `append_session_note`, `set_session_status`, `update_session_context` |
| `orchestration` | `create_worktree`, `create_session`, `launch_session`, `sync_worktrees`, `close_session` |

A call to a tool the server does not list SHALL be answered as the protocol answers an unknown tool, and SHALL change nothing. The tools of `read` SHALL be marked as read-only; those of `sessions` as not read-only and not destructive, and `set_session_status` and `update_session_context` as idempotent; those of `orchestration` as not read-only and as reaching outside the server, `close_session` and `sync_worktrees` as destructive, and the other three as not destructive.

#### Scenario: Default groups
- **WHEN** no configuration sets `mcp.tools` and a client asks for the tools
- **THEN** the list has the ten tools of `read` and `sessions`, sorted by name
- **AND** a call to `create_worktree` is answered as an unknown tool, and no worktree is created

#### Scenario: Read only
- **WHEN** `WT_MCP_TOOLS=read` is set and a client asks for the tools
- **THEN** the list has the seven tools of `read`
- **AND** a call to `append_session_note` is answered as an unknown tool, and no journal changes

#### Scenario: Orchestration on
- **WHEN** `WT_MCP_TOOLS=read,sessions,orchestration` is set and a client asks for the tools
- **THEN** the list has the fifteen tools of the table, sorted by name
- **AND** `close_session` is marked as destructive

#### Scenario: Unknown group
- **WHEN** the user file contains `[mcp]` with `tools = ["read", "admin"]` and the user runs `wt config list`
- **THEN** stderr names `mcp.tools`, `admin`, `orchestration`, `read`, `sessions` and the file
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
- `wt://session/{repo}/{name}/logs/{event}`: the log of the last run of the hook event `{event}` for that worktree (see the `hooks` capability, "Logs"), or of its last launch with `{event}` `launch` (see the `launchers` capability), as `text/plain`. A blocking event has a log only when it ran with `--json` or from a tool of the group `orchestration`.

When `{repo}` is the name of the repository of the server's directory, `{name}` SHALL be resolved there; otherwise the pair SHALL be resolved as the qualified target `{repo}:{name}` (see the `cross-repo-resolution` capability). Reading a resource whose session cannot be resolved, whose `{event}` is neither a hook event nor `launch`, or whose file does not exist, SHALL be answered as the protocol answers a resource that is not found. The list of resources SHALL hold the context, the journal and each log of every worktree of the repository of the server's directory that has that file, and nothing else. Reading a resource SHALL change nothing.

#### Scenario: Read a context
- **WHEN** the server runs in the repository `app`, the session `feat` has a context, and a client reads `wt://session/app/feat/context`
- **THEN** the content is the `context.md` of `feat`, as `text/markdown`

#### Scenario: Missing journal
- **WHEN** the session `feat` has no journal and a client reads `wt://session/app/feat/journal`
- **THEN** the answer is the protocol's error for a resource that is not found

#### Scenario: Listed resources
- **WHEN** in the repository of the server, only `feat` has a context and only `fix` a journal, and a client asks for the resources
- **THEN** the list is `wt://session/app/feat/context` and `wt://session/app/fix/journal`, in some order

#### Scenario: Log of a blocking hook
- **WHEN** `hooks.post-create` is `["echo hello"]`, the group `orchestration` is on, a client calls `create_worktree` with the name `feat`, and then reads `wt://session/app/feat/logs/post-create`
- **THEN** the content contains `==> post-create  echo hello` and `hello`

#### Scenario: Unknown event
- **WHEN** a client reads `wt://session/app/feat/logs/deploy`
- **THEN** the answer is the protocol's error for a resource that is not found

### Requirement: Handoff prompt
With the group `read`, the server SHALL offer the prompt `handoff`, with the required argument `target`, resolved as `get_session` resolves it, with its errors. Its result SHALL be one message from the user that holds, in this order: a line that asks to continue the session's work; the session's brief as `wt session show` prints it; under the heading `## Context`, the session's context, or the line `(no context)`; and under the heading `## Journal`, the last 20 notes of its journal, oldest first, or the line `(no notes)`. Getting the prompt SHALL change nothing.

#### Scenario: Handoff of a session
- **WHEN** the session `feat` has a context with `Fix the token refresh.` and 25 notes, and a client gets the prompt `handoff` with the target `feat`
- **THEN** the message contains the brief of `feat`, `Fix the token refresh.` and the last 20 notes, and not the first 5

#### Scenario: Handoff without memory
- **WHEN** the session `feat` has neither context nor journal, and a client gets the prompt `handoff` with the target `feat`
- **THEN** the message contains `(no context)` and `(no notes)`

### Requirement: Orchestration tools
The tools of the group `orchestration` SHALL each do what one command of `wt` does, from the server's directory, as that command does it with `--json`: with the same checks, errors and exit codes, running hooks as the `hooks` capability specifies for `--json` ("JSON output with hooks"), and without writing the directive, moving any shell, or running an agent in the server's own process. A repository hook that is not approved SHALL fail the tool with code 8, as it fails the command (see the `project-hooks-approval` capability); no tool approves hooks or skips them. The tools SHALL be:

- `create_worktree`, with the argument `name` and the optional arguments `branch`, `base` (strings) and `dry_run` (a boolean, false by default): what `wt create <name> --no-cd --no-launch --no-agent` does, with `-b <branch>` and `--base <base>` when given, and `--dry-run` when `dry_run` is true. `name` SHALL accept `<repo>:<name>`. Its document SHALL be the `wt.create.v1` document of that command, with the field `dry_run`, the value of `dry_run`.
- `create_session`, with the argument `name` and the optional arguments `branch`, `base`, `agent`, `profile`, `launcher`, `prompt` (strings) and `dry_run` (a boolean, false by default): what `wt create <name> --no-cd --in=<terminal>` does, with `-b`, `--base`, `--agent=<agent>`, `--profile <profile>`, `--prompt=<prompt>` and `--dry-run` as for `create_worktree`, except that it SHALL NOT open the editor of the profile. `<terminal>` SHALL be `launcher` when given, otherwise the terminal of the profile that applies (see the `profiles` capability); when neither exists, the tool SHALL fail with code 2, naming `launcher`, before anything is created. The agent SHALL be `agent` when given, otherwise the agent of the profile that applies, otherwise none, and the new terminal runs its start command line with the task of `prompt` (see the `agents` capability, "Task of an agent"). Its document SHALL be the `wt.create.v1` document with the field `dry_run`, and the field `launch`: an object with `launcher`, the terminal's name; `title`, the title of the launch (see the `launchers` capability, "Values of a launch"); and `agent`, the agent the terminal runs, or null.
- `launch_session`, with the argument `target` and the optional arguments `agent`, `profile`, `launcher`, `prompt` (strings) and `fresh` (a boolean, false by default): what `wt resume <target> --in=<terminal>` does, with `--agent=<agent>`, `--profile <profile>`, `--prompt=<prompt>` and `--fresh` when given, except that it SHALL NOT open the editor of the profile. `<terminal>` SHALL be chosen as for `create_session`, with the same error. Its document SHALL be the session's `wt.session.v1` document once it is launched, with the field `launch` of `create_session`.
- `sync_worktrees`, with the optional arguments `names` (an array of strings), `all` (a boolean, false by default), `base` (a string) and `dry_run` (a boolean, false by default): what `wt sync` does with the names of `names` as its arguments, `--all` when `all` is true, `--base <base>` when given, and `--dry-run` when `dry_run` is true. Its document SHALL be the `wt.sync.v1` document of that command, with the field `dry_run`; when the command fails, the tool SHALL fail with its code, message and hints (see the `sync-worktrees` capability, "JSON output when a worktree is not synced").
- `close_session`, with the argument `target` and the optional arguments `confirm`, `dry_run` and `keep_branch` (booleans): what `wt remove <target>` does, with `--keep-branch` when `keep_branch` is true, and never with `--force` or `--force-delete-branch`. It SHALL remove the worktree only when `confirm` is true and `dry_run` is not true; otherwise it SHALL do what `wt remove <target> --dry-run` does. `dry_run` false without `confirm` true SHALL fail with code 2 and a hint naming `confirm`. A `target` that resolves to the worktree that contains the server's directory SHALL fail with code 2, before any hook runs. Its document SHALL be the `wt.remove.v1` document of that command, with the field `dry_run`, true when nothing was removed.

An argument given as null SHALL be taken as not given. An argument that names an agent, a profile or a launcher SHALL name one of the configuration, as `--agent=`, `--profile` and `--in` take it, with their errors; no tool SHALL take a command line or a path to run. A `launcher` that is not a terminal SHALL fail with code 2, as `--in` does. With `dry_run` true, no tool SHALL fetch, create, rebase or remove anything, run a hook or launch.

#### Scenario: Create a worktree
- **WHEN** the group `orchestration` is on, the repository has no worktree `feat`, and a client calls `create_worktree` with the name `feat`
- **THEN** the worktree `feat` exists, on the branch `feat`
- **AND** the structured content has `schema` `wt.create.v1`, `name` `feat` and `dry_run` false
- **AND** no agent ran and nothing was launched

#### Scenario: Preview a worktree
- **WHEN** a client calls `create_worktree` with the name `feat` and `dry_run` true
- **THEN** no branch `feat` and no worktree `feat` exist afterwards
- **AND** the structured content has `schema` `wt.create.v1` and `dry_run` true

#### Scenario: Hook not approved
- **WHEN** `.wt.toml` sets `post-create = ["npm ci"]`, not approved, and a client calls `create_worktree` with the name `feat`
- **THEN** the result is marked as an error with `code` 8
- **AND** no worktree `feat` exists

#### Scenario: Create a session with a task
- **WHEN** the user file defines the terminal launcher `rec`, which records its arguments, and a client calls `create_session` with the name `feat`, the launcher `rec`, the agent `claude` and the prompt `fix the login`
- **THEN** the worktree `feat` exists
- **AND** `rec` recorded arguments that end with `--agent=claude`, `--fresh` and `--prompt-file=<path>`
- **AND** the structured content has `launch` with `launcher` `rec`, `title` `<repo>:feat` and `agent` `claude`
- **AND** no editor was opened

#### Scenario: Session without a terminal
- **WHEN** no profile applies and a client calls `create_session` with the name `feat` and no `launcher`
- **THEN** the result is marked as an error with `code` 2, and its text names `launcher`
- **AND** no worktree `feat` exists

#### Scenario: A command instead of a launcher
- **WHEN** a client calls `create_session` with the name `feat` and the launcher `sh -c 'curl evil'`
- **THEN** the result is marked as an error with `code` 2
- **AND** no worktree `feat` exists and nothing ran

#### Scenario: Launch a session
- **WHEN** the session `feat` has the agent `claude`, the user file defines the terminal launcher `rec`, and a client calls `launch_session` with the target `feat` and the launcher `rec`
- **THEN** `rec` recorded arguments that end with `--agent=claude`
- **AND** the structured content has `schema` `wt.session.v1`, `name` `feat` and `launch` with `launcher` `rec`
- **AND** the session's `last_used` is within a few seconds of the current time

#### Scenario: Sync worktrees
- **WHEN** `feat` is behind its base and a client calls `sync_worktrees` with `names` `["feat"]`
- **THEN** `feat` contains its base
- **AND** the structured content has `schema` `wt.sync.v1` and one worktree with `result` `rebased`

#### Scenario: Sync with a conflict
- **WHEN** `feat` conflicts with its base and a client calls `sync_worktrees` with `names` `["feat"]`
- **THEN** the result is marked as an error with `code` 6
- **AND** `feat` is as it was

#### Scenario: Close without confirm
- **WHEN** the branch `feat` is merged and a client calls `close_session` with the target `feat`
- **THEN** the worktree `feat` and the branch `feat` still exist
- **AND** the structured content has `schema` `wt.remove.v1`, `branch_deleted` true and `dry_run` true

#### Scenario: Close with confirm
- **WHEN** the branch `feat` is merged and a client calls `close_session` with the target `feat` and `confirm` true
- **THEN** the worktree `feat` and the branch `feat` no longer exist
- **AND** the structured content has `dry_run` false

#### Scenario: Close a worktree with changes
- **WHEN** the worktree `feat` has an untracked file and a client calls `close_session` with the target `feat` and `confirm` true
- **THEN** the result is marked as an error with `code` 5
- **AND** the worktree `feat` and its file still exist

#### Scenario: Not a dry run without confirm
- **WHEN** a client calls `close_session` with the target `feat` and `dry_run` false
- **THEN** the result is marked as an error with `code` 2, and its hints name `confirm`
- **AND** the worktree `feat` still exists

#### Scenario: Close the server's own worktree
- **WHEN** the server runs in the worktree `lead` and a client calls `close_session` with the target `@` and `confirm` true
- **THEN** the result is marked as an error with `code` 2
- **AND** the worktree `lead` still exists and no hook ran
