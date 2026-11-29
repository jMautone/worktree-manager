## ADDED Requirements

### Requirement: Mark column
`MARK` SHALL show the text of the worktree's marker as `wt mark` set it (see the `branch-state` capability), or be blank when the worktree has none. The table SHALL measure its width as a terminal shows it, counting an emoji as two columns. `wt list` SHALL NOT show the worktree's variables in the table, with or without `--full`. When a worktree's record is unreadable, its `MARK` SHALL be blank, the other columns and rows SHALL be listed as usual, stderr SHALL have a warning naming the worktree and the record's path, and the exit code SHALL be 0. Reading the records SHALL NOT change them.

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

## MODIFIED Requirements

### Requirement: Table layout
Without `--json`, `wt list` SHALL print a header row followed by one row per worktree, with these columns in this order:

| Column | Content |
|---|---|
| (markers) | `@` if the worktree is current, `^` if it is the main one; both when both apply; blank otherwise |
| `NAME` | the last component of the worktree's path |
| `BRANCH` | the short branch name, `(detached)`, or `(bare)` |
| `MARK` | the worktree's marker (see "Mark column") |
| `CHANGES` | the uncommitted changes (see "Changes column") |
| `BASE` | the commits ahead of and behind the base (see "Base column") |
| `UPSTREAM` | the commits ahead of and behind the upstream (see "Upstream column") |
| `HEAD` | the first 7 characters of the HEAD commit id, or `-` for a bare repository |
| `AGE` | how long ago the HEAD commit was made (see "Age column") |
| `STATE` | the words of "State column", separated by commas without spaces, or blank |
| `PATH` | the worktree's native absolute path |

Columns SHALL be aligned by their visible width, whether or not color is enabled.

#### Scenario: Current and main markers
- **WHEN** the user runs `wt list` from inside a linked worktree
- **THEN** that worktree's row starts with `@`
- **AND** the main worktree's row carries `^`

#### Scenario: Locked worktree
- **WHEN** a linked worktree is locked
- **THEN** its `STATE` column reads `locked`

#### Scenario: Header
- **WHEN** the user runs `wt list`
- **THEN** the first line has the headers `NAME`, `BRANCH`, `MARK`, `CHANGES`, `BASE`, `UPSTREAM`, `HEAD`, `AGE`, `STATE` and `PATH`, in that order

#### Scenario: Alignment with color
- **WHEN** color is enabled
- **THEN** after removing ANSI escape sequences, every column starts at the same character offset in every row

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
- `vars`: an object with the worktree's variables, as strings, empty when it has none, and null when its record is unreadable.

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
