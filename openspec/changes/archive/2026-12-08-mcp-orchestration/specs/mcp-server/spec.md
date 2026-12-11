## MODIFIED Requirements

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

## ADDED Requirements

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
