## MODIFIED Requirements

### Requirement: JSON state
Each element of `wt.list.v1` SHALL have these fields, null when the table leaves the column blank because the state does not apply or cannot be read:

- `changes`: an object with the counts `staged`, `modified`, `untracked` and `conflicted`, all 0 for a clean worktree;
- `base`: an object with `name` (the base), `ahead` and `behind`;
- `upstream`: an object with `name`, `gone` (boolean), and `ahead` and `behind`, which are null when `gone` is true;
- `last_commit`: an object with `time`, the commit time in RFC 3339 in UTC, and `subject`;
- `operation`: `rebase`, `merge`, `cherry-pick` or `revert`;
- `integration`: `merged` or `integrated`, as in "State column";
- `diff`: with `--full`, an object with `added` and `deleted`; without it, null;
- `marker`: the worktree's marker (see the `branch-state` capability), an object with `text`, `source` and `time` (RFC 3339, in UTC), null when it has none or its record is unreadable;
- `vars`: an object with the worktree's variables, as strings, empty when it has none, and null when its record is unreadable;
- `agent`: the name of the session's agent, the recorded one or its profile's (see the `sessions` capability, "Agent of a resume"), null when it has none or its record is unreadable;
- `profile`: the name of the session's profile (see the `profiles` capability, "Profile of a session"), null when it has none;
- `created` and `last_used`: the times of the record, in RFC 3339 in UTC, each null when it is not set or the record is unreadable.
- `agent_state`: an object with `agent`, `state` (`working`, `waiting`, or null when the agent's session is closed), `time` (RFC 3339 in UTC), `resume_ref` (null when not set) and `loose_end`, an object with `kind` (`pending`, `question` or `interrupted`), `text` (null when not set) and `time` (RFC 3339 in UTC), or null when the record has none, from the record's table `agent_state` (see the `agent-integrations` capability), null when the record has none or is unreadable.

These fields are part of `wt.list.v1`, with and without `--all-repos`, and adding them SHALL NOT change its version.

#### Scenario: State as JSON
- **WHEN** `feat` has one untracked file, is three commits ahead of `origin/main`, and has no upstream, and the user runs `wt list --json`
- **THEN** its element has `"changes": {"staged": 0, "modified": 0, "untracked": 1, "conflicted": 0}`
- **AND** `"base": {"name": "origin/main", "ahead": 3, "behind": 0}`
- **AND** `"upstream": null` and `"diff": null`

#### Scenario: Gone upstream as JSON
- **WHEN** the upstream `origin/feat` of `feat` no longer exists and the user runs `wt list --json`
- **THEN** its element has `"upstream": {"name": "origin/feat", "gone": true, "ahead": null, "behind": null}`

#### Scenario: Branch state as JSON
- **WHEN** `feat` has the marker `review` and the variable `ticket=ABC-123`, `fix` has neither, and the user runs `wt list --json`
- **THEN** the element of `feat` has a `marker` whose `text` is `review` and `source` is `user`, and `"vars": {"ticket": "ABC-123"}`
- **AND** the element of `fix` has `"marker": null` and `"vars": {}`

#### Scenario: Session fields as JSON
- **WHEN** the user ran `wt create feat --agent=claude --no-cd`, the worktree `old` was created with `git worktree add`, and the user runs `wt list --json`
- **THEN** the element of `feat` has `"agent": "claude"` and a `last_used` time
- **AND** the element of `old` has `"agent": null`, `"created": null` and `"last_used": null`

#### Scenario: Profile as JSON
- **WHEN** the user file contains `default_profile = "work"` and `[profiles.work]` with `agent = "codex"`, the worktree `old` was created with `git worktree add`, and the user runs `wt list --json`
- **THEN** the element of `old` has `"profile": "work"` and `"agent": "codex"`

#### Scenario: Agent state in the list
- **WHEN** the hooks of `codex` left the session `feat` working and no agent's hooks ran in `fix`, and the user runs `wt list --json`
- **THEN** the element of `feat` has an `agent_state` with `agent` `codex` and `state` `working`
- **AND** the element of `fix` has `"agent_state": null`

#### Scenario: Loose end in the list
- **WHEN** the hooks of `claude` closed the session of `feat` after the last message `Queda pendiente el test de expiración del token.`, and the user runs `wt list --json`
- **THEN** the `agent_state` of the element of `feat` has a `loose_end` with `kind` `pending` and `text` `Queda pendiente el test de expiración del token.`
- **AND** its `marker` has `text` `⏸️`

### Requirement: Mark column
`MARK` SHALL show the text of the worktree's marker as `wt mark` set it (see the `branch-state` capability), or be blank when the worktree has none. With `--full`, when the worktree's loose end is shown and has a text (see the `agent-integrations` capability, "Loose ends"), `MARK` SHALL be the marker's text, a space, and the loose end's text between double quotes, the text cut to 40 columns as a terminal shows it, with its last column replaced by `…` when it is longer. The table SHALL measure its width as a terminal shows it, counting an emoji as two columns. `wt list` SHALL NOT show the worktree's variables in the table, with or without `--full`. When a worktree's record is unreadable, its `MARK` SHALL be blank, the other columns and rows SHALL be listed as usual, stderr SHALL have a warning naming the worktree and the record's path, and the exit code SHALL be 0. Reading the records SHALL NOT change them.

#### Scenario: Marked worktree
- **WHEN** the user runs `wt mark feat "🤖 refactor"` and then `wt list`
- **THEN** the `MARK` column of `feat` reads `🤖 refactor`
- **AND** the `MARK` column of the other worktrees is blank

#### Scenario: Alignment with an emoji
- **WHEN** `feat` has the marker `🤖 refactor`, `fix` has the marker `review`, and the user runs `wt list`
- **THEN** counting an emoji as two columns, the `CHANGES` column starts at the same offset in every row

#### Scenario: Marker in every repository
- **WHEN** `<root>/api` has the linked worktree `feat` with the marker `review` and the user runs `wt list --all-repos`
- **THEN** the `MARK` column of `feat` reads `review`

#### Scenario: Unreadable record in the table
- **WHEN** the record of `feat` is not valid TOML and the user runs `wt list`
- **THEN** the `MARK` column of `feat` is blank
- **AND** stderr has a warning naming `feat` and its record
- **AND** the exit code is 0

#### Scenario: Loose end in the full table
- **WHEN** the hooks of `claude` closed the session of `feat` after the last message `Queda pendiente el test de expiración del token.`, and the user runs `wt list --full`
- **THEN** the `MARK` column of `feat` reads `⏸️ "Queda pendiente el test de expiración d…"`
- **AND** with `wt list`, it reads `⏸️`

#### Scenario: Loose end not shown
- **WHEN** the hooks of `claude` ran `stop` in `feat` after the last message `Queda pendiente el test de expiración del token.`, the session is still open, and the user runs `wt list --full`
- **THEN** the `MARK` column of `feat` reads `💬`
