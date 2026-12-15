## MODIFIED Requirements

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
