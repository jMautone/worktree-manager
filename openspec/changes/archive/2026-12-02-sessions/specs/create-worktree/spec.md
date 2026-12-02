## MODIFIED Requirements

### Requirement: State of a new worktree
A worktree that `wt create` creates SHALL start without a marker and without variables, and with a record (see the `sessions` capability) whose `created` and `last_used` are the current time in UTC, truncated to the second, and whose `agent` is the agent of `--agent` when it is given; with `-x`, or without `--agent`, the record SHALL have no `agent`. When a record already exists for the administrative id git gives the new worktree, left by an earlier worktree with the same id that was removed without `wt`, `wt create` SHALL archive it, as the `branch-state` capability specifies, once the worktree is created and before it runs the `post-create` hook. `wt create` SHALL write the new record after that, also before the `post-create` hook, so that the hook sees it. A record that cannot be written SHALL write a warning to stderr naming the worktree and the record, and SHALL NOT change the exit code. The lines it prints and its JSON document SHALL NOT change. With `--dry-run`, nothing SHALL be archived or written.

#### Scenario: Record left by git
- **WHEN** the worktree `feat` has the marker `review`, the user runs `git worktree remove <path of feat>` and then `wt create feat -b feat-2`, which git gives the administrative id `feat`
- **THEN** `wt mark feat` prints nothing
- **AND** `<git-common-dir>/wt/archive/` has a directory whose name starts with `feat-`

#### Scenario: Record of a new worktree
- **WHEN** the user runs `wt create feat --agent=claude`
- **THEN** `wt session show feat --json` has `"agent": "claude"`, and `created` and `last_used` are the same time

#### Scenario: Raw command records no agent
- **WHEN** the user runs `wt create feat -x "echo hi"`
- **THEN** `wt session show feat --json` has `"agent": null` and a `created` time

#### Scenario: Preview writes no record
- **WHEN** the user runs `wt create feat --agent=claude --dry-run`
- **THEN** no file exists under `<git-common-dir>/wt/sessions/`
