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
- `agent_state`: an object with `agent`, `state` (`working`, `waiting`, or null when the agent's session is closed), `time` (RFC 3339 in UTC) and `resume_ref` (null when not set), from the record's table `agent_state` (see the `agent-integrations` capability), null when the record has none or is unreadable.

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
