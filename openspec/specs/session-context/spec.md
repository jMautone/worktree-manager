# session-context Specification

## Purpose
Defines the working memory of a session: `context.md`, a Markdown file with fixed sections (goal, decisions, next step, links), and `journal.md`, an append-only list of dated notes, both kept in the session's record; `wt session edit` and `wt session note`, which write them; and the environment variables that tell an agent where they are.

## Requirements

### Requirement: Context file
A session's context SHALL be the file `context.md` in the directory of its record, `<git-common-dir>/wt/sessions/<id>/context.md` (see the `branch-state` capability, "Worktree record"), encoded in UTF-8. A session without that file SHALL have no context; no command SHALL create it except `wt session edit` and the tool `update_session_context` of `wt mcp serve` (see the `mcp-server` capability, "Session memory tools"), and `wt create` SHALL NOT create it. The context template SHALL be exactly these lines, each followed by a line break:

```
## Goal

## Decisions

## Next step

## Links
```

When a command writes `context.md`, it SHALL write the whole content to a new file in the same directory and then replace `context.md` with it, so that a reader sees either the old content or the new one, never a part; on Windows, where a file that a reader holds open cannot be replaced at once, it SHALL try again for up to 2 seconds, the wait of the record's lock (see the `branch-state` capability, "Writing a record"). It SHALL hold the record's lock while it replaces the file. A content that, once trailing spaces and blank lines are ignored, is empty or equal to the template SHALL NOT be written: the file SHALL be deleted instead, and the directory of the record too when nothing else is left in it.

#### Scenario: New worktree without context
- **WHEN** the user runs `wt create feat --agent=claude --no-cd`
- **THEN** `<git-common-dir>/wt/sessions/feat/context.md` does not exist

#### Scenario: Context left as the template
- **WHEN** the session `feat` has no context, `GIT_EDITOR` names a program that exits 0 without changing the file, and the user runs `wt session edit feat` in a terminal
- **THEN** `<git-common-dir>/wt/sessions/feat/context.md` does not exist
- **AND** the exit code is 0

#### Scenario: Context written by an agent
- **WHEN** the session `feat` has no context and a client of `wt mcp serve` calls `update_session_context` with the target `feat`, the section `goal` and the text `Fix it.`
- **THEN** `<git-common-dir>/wt/sessions/feat/context.md` exists and holds `Fix it.` under `## Goal`

### Requirement: Next step of a context
The next step of a session SHALL be the lines of its `context.md` after the first line that, ignoring letter case and trailing spaces, is `## Next step`, up to the next line that starts with `# ` or `## `, or to the end of the file, without leading and trailing blank lines. A session without context, or whose context has no such line or only blank lines in it, SHALL have no next step. The first line of the next step SHALL be its first line without leading spaces and without one leading list marker: `- `, `* `, `+ `, or digits followed by `. ` or `) `.

#### Scenario: Next step with a list
- **WHEN** the `context.md` of `feat` holds `## Goal`, `Fix the token refresh.`, `## Next step`, a blank line, `- Write the expiry test`, `- Ask about the clock skew` and `## Links`
- **THEN** the next step of `feat` is the two list lines
- **AND** its first line is `Write the expiry test`

#### Scenario: Context without a next step
- **WHEN** the `context.md` of `feat` holds only `## Goal` and `Fix the token refresh.`
- **THEN** `wt session show feat --json` has `"next_step": null`

### Requirement: Editing the context
`wt session edit <target>` SHALL take exactly one `<target>`, resolved as for `wt mark` (see the `branch-state` capability, "Target of mark and var"), with the same errors and exit codes. It SHALL write the session's `context.md`, or the context template when the session has no context, to a new file named `context.md` in a temporary directory, and SHALL open it in git's editor: the command line that `git var GIT_EDITOR` prints in the worktree, followed by the file's path as one more argument, run by `sh -c` on macOS and Linux and by the interpreter of `-x` commands on Windows (see the `create-worktree` capability, "Running a command"), in the foreground, with `wt`'s standard input, output and error. When the editor exits with 0, `wt` SHALL write the edited content as the session's context (see "Context file") and print one line to stdout: `updated context <path>` when the content changed and was written, `deleted context <path>` when the edit left it empty or equal to the template and the session had a context, and `context unchanged <path>` otherwise, where `<path>` is the path of `context.md`, absolute and in the operating system's native form; and SHALL exit 0. When the editor exits with another code or cannot be started, `wt` SHALL leave `context.md` unchanged, write a message naming the editor, and exit 1. The temporary directory SHALL be deleted in every case.

When the standard input or the standard output is not a terminal, `wt session edit` SHALL be a usage error (exit 2), with a `hint:` naming `wt session note`, and SHALL open nothing. An unreadable record (see the `branch-state` capability, "Reading a record") SHALL NOT stop the edit: the context is a file of its own. `wt session edit` SHALL NOT run any hook, change `session.toml` or need the shell integration.

#### Scenario: Write a context
- **WHEN** the session `feat` has no context, `GIT_EDITOR` names a program that replaces the line `## Goal` of the file it receives with `## Goal` followed by `Fix the token refresh.`, and the user runs `wt session edit feat` in a terminal
- **THEN** stdout is `updated context <git-common-dir>/wt/sessions/feat/context.md`
- **AND** that file contains `Fix the token refresh.` and the four headings of the template
- **AND** the exit code is 0

#### Scenario: Editor that fails
- **WHEN** the `context.md` of `feat` holds `## Goal` and `Fix it.`, `GIT_EDITOR` names a program that empties the file it receives and exits with 1, and the user runs `wt session edit feat` in a terminal
- **THEN** the `context.md` of `feat` still holds `## Goal` and `Fix it.`
- **AND** the exit code is 1

#### Scenario: Edit without a terminal
- **WHEN** the user runs `wt session edit feat < /dev/null`
- **THEN** stderr has a `hint:` line naming `wt session note`
- **AND** the exit code is 2

#### Scenario: Editor from git's configuration
- **WHEN** `GIT_EDITOR`, `VISUAL` and `EDITOR` are unset, the repository's configuration sets `core.editor` to a program that records its arguments and exits 0, and the user runs `wt session edit feat` in a terminal
- **THEN** the program recorded one argument, the path of a file named `context.md` outside the worktree

### Requirement: Journal
A session's journal SHALL be the file `journal.md` in the directory of its record, encoded in UTF-8. Each note SHALL be one line, `- <time> <text>` followed by a line break, where `<time>` is the time the note was added, in the local time zone, written as an RFC 3339 date-time with its offset and to the second (for example `2026-12-06T00:10:42-03:00`). A note SHALL only be added at the end of the file, under the record's lock; no command SHALL change or delete a line of the journal.

#### Scenario: Two notes
- **WHEN** the user runs `wt session note feat "token test written"` and then `wt session note feat "waiting on review"`
- **THEN** `<git-common-dir>/wt/sessions/feat/journal.md` has two lines
- **AND** the first ends with ` token test written` and the second with ` waiting on review`
- **AND** each starts with `- ` followed by a date-time with an offset

### Requirement: Adding a note
`wt session note <target> <text>` SHALL resolve `<target>` as `wt session edit` does, add `<text>` to the session's journal as a note (see "Journal"), print `noted worktree <path>` to stdout, where `<path>` is the worktree's absolute path in the operating system's native form, and exit 0. `<text>` SHALL be kept as typed. An empty `<text>` SHALL be a usage error (exit 2); a `<text>` that contains a control character (a code point below U+0020, U+007F, or U+0080 to U+009F) SHALL be a usage error (exit 2), as in `wt mark`; a third argument SHALL be a usage error (exit 2). `wt session note <target>` without `<text>` SHALL print the journal as it is, or nothing when the session has none, and exit 0, changing nothing. `wt session note` SHALL NOT run any hook, change `session.toml` or need the shell integration.

#### Scenario: Add a note
- **WHEN** the user runs `wt session note feat "token test written"`
- **THEN** stdout is `noted worktree <path of feat>`
- **AND** `wt session note feat` prints one line that ends with ` token test written`
- **AND** the exit code is 0

#### Scenario: Note with a line break
- **WHEN** the user runs `wt session note feat` with the text `a` followed by a line break and `b`
- **THEN** the exit code is 2
- **AND** the session `feat` has no journal

#### Scenario: Note in a worktree of another repository
- **WHEN** `repos_root` names the parent of the repositories `api` and `web`, and from inside `web` the user runs `wt session note api:feat "ask about the API"`
- **THEN** the journal is written under the git directory of `api`

### Requirement: Dry run and JSON of edit and note
With `--dry-run`, `wt session edit` SHALL perform every check, with the same errors and exit codes, SHALL print `would edit context <path>` and SHALL open no editor and change no file; `wt session note <target> <text>` SHALL print `would note worktree <path>` and change no file; `wt session note <target>` SHALL print the journal, as without `--dry-run`. With `--json`, `wt session edit` and `wt session note` SHALL print, instead of their lines, the session's `wt.session.v1` document (see the `sessions` capability, "Session document") once the command is done, or, with `--dry-run`, as it is.

#### Scenario: Preview a note
- **WHEN** the session `feat` has no journal and the user runs `wt session note feat "later" --dry-run`
- **THEN** stdout is `would note worktree <path of feat>`
- **AND** the session `feat` has no journal

#### Scenario: Note as JSON
- **WHEN** the user runs `wt session note feat "later" --json`
- **THEN** stdout parses as a JSON object with `schema` `wt.session.v1` and `name` `feat`

### Requirement: Session environment
When `wt` runs an agent (see the `agents` capability, "Running an agent") or the command of `-x` (see the `create-worktree` capability, "Running a command") in a worktree, the program SHALL receive these environment variables, in addition to the environment that those capabilities specify, each replacing one of the same name:

| Variable | Value |
|---|---|
| `WT_SESSION` | the session's name, always qualified: `<repo>:<NAME>` |
| `WT_SESSION_DIR` | the directory of the session's record, whether it exists or not |
| `WT_CONTEXT_FILE` | the path of the session's `context.md`, whether it exists or not |

Paths SHALL be absolute and in the operating system's native form. A variable of the agent's `env` with one of these names SHALL replace it. Hooks and aliases SHALL NOT receive these variables from `wt`. These variables SHALL NOT correspond to any configuration key: a `wt` that the program runs SHALL ignore them when it reads configuration (see the `config-layers` capability, "Layer precedence").

#### Scenario: Environment of an agent
- **WHEN** the user file contains `[agents.envtest]` with `command = [<a command that records its environment>]`, and in the repository `repo` the user runs `wt create feat --agent=envtest` through the function
- **THEN** the recorded environment contains `WT_SESSION=repo:feat`
- **AND** `WT_SESSION_DIR=<git-common-dir>/wt/sessions/feat`
- **AND** `WT_CONTEXT_FILE=<git-common-dir>/wt/sessions/feat/context.md`

#### Scenario: Environment of a command
- **WHEN** in the repository `repo` the user runs `wt create feat -x <a command that records its environment>`
- **THEN** the recorded environment contains `WT_SESSION=repo:feat`

#### Scenario: No session variables in hooks
- **WHEN** `hooks.post-create` is `[<a command that records its environment>]` and the user runs `wt create feat`
- **THEN** the recorded environment contains no variable named `WT_SESSION`
