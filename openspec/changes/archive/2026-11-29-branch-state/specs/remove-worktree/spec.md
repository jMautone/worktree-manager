## ADDED Requirements

### Requirement: State of a removed worktree
Once `wt remove` has removed the worktree, and before it starts the `post-remove` hook, it SHALL archive the worktree's record as the `branch-state` capability specifies, also when the worktree's directory was already gone, and also when `wt merge` removes it (see the `merge-worktree` capability). The lines it prints and its `wt.remove.v1` document SHALL NOT change. When git fails while removing the worktree, the record SHALL stay. With `--dry-run`, nothing SHALL be archived.

#### Scenario: Remove a marked worktree
- **WHEN** the clean worktree `feat` has the marker `review` and the user runs `wt remove feat`
- **THEN** stdout's first line is `removed worktree <path of feat>`
- **AND** `<git-common-dir>/wt/sessions/feat` no longer exists
- **AND** `<git-common-dir>/wt/archive/` has a directory whose name starts with `feat-`

#### Scenario: Same name again
- **WHEN** the clean worktree `feat`, whose branch `feat` is merged, has the marker `review`, and the user runs `wt remove feat` and then `wt create feat`
- **THEN** `wt mark feat` prints nothing

#### Scenario: Merge that removes
- **WHEN** the clean worktree `feat` has the variable `ticket=ABC-123` and from inside it the user runs `wt merge`
- **THEN** `<git-common-dir>/wt/sessions/feat` no longer exists

#### Scenario: Preview a removal
- **WHEN** the worktree `feat` has the marker `review` and the user runs `wt remove feat --dry-run`
- **THEN** `wt mark feat` prints `review`

### Requirement: State of pruned worktrees
`wt prune` SHALL archive, as the `branch-state` capability specifies, the record of every worktree it prunes, and every record of the repository whose `<id>` is neither `main` nor the administrative id of a worktree git still knows once the prune is done. Its lines and its `wt.prune.v1` document SHALL NOT change, and it SHALL print `nothing to prune` when it pruned no worktree, even if it archived a record. With `--dry-run`, nothing SHALL be archived.

#### Scenario: Prune a marked worktree
- **WHEN** the directory of the linked worktree `feat`, which has the marker `review`, was deleted without `git worktree remove`, and the user runs `wt prune`
- **THEN** stdout is `pruned worktree <path of feat>`
- **AND** `<git-common-dir>/wt/sessions/feat` no longer exists

#### Scenario: Record of a worktree removed by git
- **WHEN** the worktree `feat` has the marker `review`, the user runs `git worktree remove <path of feat>` and then `wt prune`
- **THEN** stdout is `nothing to prune`
- **AND** `<git-common-dir>/wt/sessions/feat` no longer exists
