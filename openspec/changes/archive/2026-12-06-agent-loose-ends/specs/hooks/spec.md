## MODIFIED Requirements

### Requirement: Variables of the worktree's state
Besides the variables of "Variables of hook commands", every command of every event SHALL be able to use `{marker}`, the text of the marker of the worktree the event concerns, `{var.<key>}`, the value of its variable `<key>` (see the `branch-state` capability), and `{loose_end}`, the text of its loose end when it is shown (see the `agent-integrations` capability, "Loose ends"), with the syntax and filters of the `path-templates` capability. Each SHALL be empty when the worktree has no marker, no such variable or no shown loose end, and in `pre-create` and `post-create`, whose worktree is new. The values SHALL be those of the worktree's record when the command that fires the event starts, also for events that run after the record is archived, such as `post-remove`. A `{var.<key>}` whose `<key>` breaks the rules of variable names of the `branch-state` capability SHALL be an invalid template. An unreadable record SHALL leave them empty, with the warning the `branch-state` capability specifies, and the hook SHALL run.

#### Scenario: Marker and variable in a hook
- **WHEN** `hooks.pre-remove` is `["echo {marker} {var.ticket} > {repo_path}/vars.txt"]`, the clean worktree `feat` has the marker `review` and the variable `ticket=ABC-123`, and the user runs `wt remove feat`
- **THEN** `vars.txt` in the main worktree contains `review ABC-123`

#### Scenario: Variable not set
- **WHEN** `hooks.post-create` is `["echo [{var.ticket}] > t.txt"]` and the user runs `wt create feat`
- **THEN** `t.txt` in the new worktree contains `[]`

#### Scenario: Values after the archive
- **WHEN** `hooks.post-remove` is `["echo {marker} > gone.txt"]`, the clean worktree `feat` has the marker `review`, and the user runs `wt remove feat`
- **THEN** once the background command finishes, `gone.txt` in the main worktree contains `review`

#### Scenario: Invalid variable name
- **WHEN** the user file sets `hooks.pre-remove` to `["echo {var.Ticket}"]` and the user runs `wt list`
- **THEN** stderr names `hooks.pre-remove`, the user file and `var.Ticket`
- **AND** the exit code is 1

#### Scenario: Loose end in a hook
- **WHEN** `hooks.pre-remove` is `["echo {loose_end} > {repo_path}/end.txt"]`, the hooks of `claude` closed the session of the clean worktree `feat` after the last message `Queda pendiente el test de expiración del token.`, and the user runs `wt remove feat`
- **THEN** `end.txt` in the main worktree contains `Queda pendiente el test de expiración del token.`
