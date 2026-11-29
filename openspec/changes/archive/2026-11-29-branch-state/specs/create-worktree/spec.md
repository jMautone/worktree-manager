## ADDED Requirements

### Requirement: State of a new worktree
A worktree that `wt create` creates SHALL start without a marker and without variables. When a record already exists for the administrative id git gives the new worktree, left by an earlier worktree with the same id that was removed without `wt`, `wt create` SHALL archive it, as the `branch-state` capability specifies, once the worktree is created and before it runs the `post-create` hook. The lines it prints and its JSON document SHALL NOT change. With `--dry-run`, nothing SHALL be archived.

#### Scenario: Record left by git
- **WHEN** the worktree `feat` has the marker `review`, the user runs `git worktree remove <path of feat>` and then `wt create feat -b feat-2`, which git gives the administrative id `feat`
- **THEN** `wt mark feat` prints nothing
- **AND** `<git-common-dir>/wt/archive/` has a directory whose name starts with `feat-`
