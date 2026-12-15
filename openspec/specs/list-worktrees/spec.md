# list-worktrees Specification

## Purpose

Defines `wt list`, the command that shows every worktree of the current repository, or with `--all-repos` of every repository under the configured roots, in one table for people and as a versioned JSON document for scripts and agents.

## Requirements

### Requirement: Listing the current repository
`wt list` SHALL list every worktree of the repository associated with the working directory (see the `git-worktrees` capability), including the main worktree, and SHALL exit 0. It SHALL accept no positional arguments. Outside a repository it SHALL fail as that capability specifies (exit 3) and, when `repos_root` names at least one root, with a hint naming `wt list --all-repos`.

#### Scenario: Repository with linked worktrees
- **WHEN** a repository has its main worktree and two linked worktrees and the user runs `wt list` inside any of them
- **THEN** all three worktrees are listed
- **AND** the exit code is 0

#### Scenario: Outside a repository with roots configured
- **WHEN** `repos_root` names at least one root and the user runs `wt list` outside any repository
- **THEN** stderr's first line is `wt: not a git repository: <dir>`
- **AND** a `hint:` line names `wt list --all-repos`
- **AND** the exit code is 3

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

### Requirement: Order
The main worktree SHALL be listed first. The remaining worktrees SHALL be ordered by `NAME`, case-insensitively, with ties broken by path.

#### Scenario: Alphabetical after main
- **WHEN** the repository has linked worktrees named `zeta`, `Alpha` and `beta`
- **THEN** the rows after the main worktree are `Alpha`, `beta`, `zeta`

### Requirement: JSON output
`wt list --json` SHALL print a document with `schema` `wt.list.v1` and a `worktrees` array in the same order as the table. Each element SHALL have the fields `name`, `path`, `branch` (string or null), `head` (string or null), `detached`, `bare`, `main`, `current`, `locked`, `prunable` (booleans), and `locked_reason` and `prunable_reason` (string or null), plus the fields of "JSON state". `head` SHALL be the full commit id.

#### Scenario: Detached worktree in JSON
- **WHEN** a linked worktree has a detached HEAD
- **THEN** its element has `"branch": null`, `"detached": true`, and `head` set to the full commit id

#### Scenario: Lock reason in JSON
- **WHEN** a worktree was locked with reason `on usb drive`
- **THEN** its element has `"locked": true` and `"locked_reason": "on usb drive"`

### Requirement: Listing every repository
`wt list --all-repos` SHALL list, in a single table, every worktree of every repository found under the roots (see the `workspace-discovery` capability), including each main worktree, from any working directory, and SHALL exit 0. The repositories SHALL be the ones `wt repos` lists: a repository outside the roots SHALL NOT be listed, even when the working directory is inside it. The table SHALL have the columns of `wt list`, with `--full` those of "Full view", and a `REPO` column after the markers:

| Column | Content |
|---|---|
| (markers) | `@` if the worktree is current, `^` if it is the main one of its repository; both when both apply; blank otherwise |
| `REPO` | the display name of the worktree's repository (see the `cross-repo-resolution` capability) |
| the rest | as in `wt list`, each worktree compared with the base and configuration of its own repository |

Columns SHALL be aligned by their visible width, whether or not color is enabled. The repositories SHALL be in the order of `wt repos`, and the worktrees of each repository in the order of `wt list`. A repository that git cannot read SHALL be skipped as the `cross-repo-resolution` capability specifies. When `repos_root` names no root, the command SHALL fail as `wt repos` does (exit 1, `no repository roots configured`). When no repository is found, stdout SHALL be empty and the exit code SHALL be 0.

#### Scenario: Two repositories
- **WHEN** `repos_root` is `["<root>"]`, `<root>/api` has the linked worktree `feat`, `<root>/web` has no linked worktree, and the user runs `wt list --all-repos` outside any repository
- **THEN** the rows are the main worktree of `api`, `feat`, and the main worktree of `web`, in that order
- **AND** their `REPO` column reads `api`, `api` and `web`
- **AND** the rows of both main worktrees carry `^`
- **AND** no row carries `@`
- **AND** the exit code is 0

#### Scenario: Current worktree
- **WHEN** the user runs `wt list --all-repos` from inside the linked worktree `feat` of `<root>/api`
- **THEN** the row of `feat` starts with `@`

#### Scenario: Repositories with the same name
- **WHEN** `repos_depth` is `2` and `<root>/work/api` and `<root>/oss/api` are repositories
- **THEN** the `REPO` column of `wt list --all-repos` reads `oss/api` for the first and `work/api` for the second

#### Scenario: Repository outside the roots
- **WHEN** the working directory is inside a repository that is not under any root and the user runs `wt list --all-repos`
- **THEN** none of its worktrees is listed

#### Scenario: Repository that git cannot read
- **WHEN** git cannot read the worktrees of `<root>/broken`, `<root>/api` is a repository, and the user runs `wt list --all-repos`
- **THEN** the main worktree of `api` is listed
- **AND** no row has `broken` in its `REPO` column
- **AND** stderr contains a warning naming `broken`
- **AND** the exit code is 0

#### Scenario: No roots configured
- **WHEN** no configuration sets `repos_root` and the user runs `wt list --all-repos`
- **THEN** stderr's first line is `wt: no repository roots configured`
- **AND** the exit code is 1

#### Scenario: No repositories found
- **WHEN** `repos_root` names an existing empty directory and the user runs `wt list --all-repos`
- **THEN** stdout is empty
- **AND** the exit code is 0

#### Scenario: Base of each repository
- **WHEN** `<root>/api` has `default_base` `develop` in its `.wt.toml`, `<root>/web` has none and its default branch is `origin/main`, and the user runs `wt list --all-repos`
- **THEN** the `BASE` column of the worktrees of `api` compares with `develop`
- **AND** that of the worktrees of `web` compares with `origin/main`

### Requirement: JSON output of every repository
`wt list --all-repos --json` SHALL print a `wt.list.v1` document whose `worktrees` array is in the order of the table. Each element SHALL have the fields that "JSON output" specifies plus `repo`, the repository's name as `wt repos` lists it, and `repo_path`, the repository's path as `wt repos` lists it. The document SHALL also have an `unreadable` array with one element per repository that git could not read, each with `repo` and `path` (as above) and `message` (git's error message), empty when every repository was read. Without `--all-repos`, `wt list --json` SHALL NOT include `repo`, `repo_path` or `unreadable`.

#### Scenario: Every repository as JSON
- **WHEN** `<root>/api` has the linked worktree `feat` and the user runs `wt list --all-repos --json`
- **THEN** stdout is a JSON object with `schema` `wt.list.v1`
- **AND** the element of `feat` has `repo` `api` and `repo_path` `<root>/api`
- **AND** `unreadable` is an empty array

#### Scenario: Repository that git cannot read, as JSON
- **WHEN** git cannot read the worktrees of `<root>/broken` and the user runs `wt list --all-repos --json`
- **THEN** stderr is empty
- **AND** `unreadable` has one element with `repo` `broken`, `path` `<root>/broken`, and git's message in `message`
- **AND** the exit code is 0

#### Scenario: Current repository as JSON
- **WHEN** the user runs `wt list --json` inside a repository
- **THEN** no element has a `repo` field
- **AND** the document has no `unreadable` field

### Requirement: Reading the state
The state columns SHALL describe the worktree as git sees it when the command runs, judged against the references already present in the repository: `wt list` SHALL NOT fetch or contact any remote, with or without `--all-repos`, and SHALL NOT change any branch, any index or any file in a worktree.

#### Scenario: Stale remote-tracking branch
- **WHEN** `origin` got a commit on `main` after the last fetch and the user runs `wt list`
- **THEN** the `BASE` column does not count that commit
- **AND** no remote was contacted

### Requirement: Changes column
`CHANGES` SHALL count the uncommitted changes of the worktree, as `git status` lists them: `+N` files with staged changes, `~N` files with unstaged changes to tracked files, `?N` untracked files, and `!N` files with conflicts, in that order, separated by a space, leaving out the counts that are zero. A file with staged and unstaged changes SHALL count in both. Ignored files SHALL NOT count. A clean worktree SHALL have it blank.

#### Scenario: Mixed changes
- **WHEN** a worktree has one staged file, two modified unstaged files and three untracked files
- **THEN** its `CHANGES` column reads `+1 ~2 ?3`

#### Scenario: Clean worktree
- **WHEN** a worktree has no changes and only ignored files
- **THEN** its `CHANGES` column is blank

#### Scenario: Conflict
- **WHEN** a rebase stopped in a worktree with a conflict in one file
- **THEN** its `CHANGES` column contains `!1`

### Requirement: Base column
`BASE` SHALL compare the worktree's HEAD with the base (see the `git-worktrees` capability, "Merged branch"): `↑N` the commits of HEAD that the base does not contain and `↓N` the commits of the base that HEAD does not contain, separated by a space, leaving out the ones that are zero, or `=` when both are zero. It SHALL be blank for a bare repository, and blank for every worktree when there is no base to use, with the warning that "Merged branch" specifies written once per repository.

#### Scenario: Ahead and behind
- **WHEN** the base is `origin/main`, `feat` has three commits that `origin/main` does not contain, and `origin/main` has one that `feat` does not
- **THEN** the `BASE` column of `feat` reads `↑3 ↓1`

#### Scenario: Same commit
- **WHEN** a worktree's HEAD is the commit of the base
- **THEN** its `BASE` column reads `=`

#### Scenario: Base not found
- **WHEN** `default_base` is `nope`, which does not resolve to a commit, and the user runs `wt list`
- **THEN** every `BASE` column is blank
- **AND** stderr contains one warning naming `nope`
- **AND** the exit code is 0

### Requirement: Upstream column
`UPSTREAM` SHALL compare the branch with its upstream, as "Base column" compares HEAD with the base, with `⇡N` and `⇣N` in place of `↑N` and `↓N`, and `=` when both are zero. It SHALL read `gone` when the branch has an upstream configured whose reference no longer exists, and SHALL be blank when the branch has no upstream, HEAD is detached, or the repository is bare.

#### Scenario: Ahead of the upstream
- **WHEN** `feat` tracks `origin/feat` and has one commit that `origin/feat` does not contain
- **THEN** its `UPSTREAM` column reads `⇡1`

#### Scenario: Upstream deleted
- **WHEN** `feat` tracks `origin/feat`, which a fetch with prune removed
- **THEN** its `UPSTREAM` column reads `gone`

#### Scenario: No upstream
- **WHEN** `feat` has no upstream
- **THEN** its `UPSTREAM` column is blank

### Requirement: Age column
`AGE` SHALL be how long before now the HEAD commit was committed, rounded down: `now` under a minute or when the date is in the future; `Nm` under an hour; `Nh` under a day; `Nd` under 14 days; `Nw` under 60 days; `Nmo` under 365 days, counting 30 days to a month; `Ny` otherwise. It SHALL be blank for a bare repository.

#### Scenario: Hours
- **WHEN** a worktree's HEAD commit was committed 3 hours and 50 minutes ago
- **THEN** its `AGE` column reads `3h`

#### Scenario: Weeks
- **WHEN** a worktree's HEAD commit was committed 20 days ago
- **THEN** its `AGE` column reads `2w`

### Requirement: State column
`STATE` SHALL list, in this order, the words that apply: `locked`; `prunable`; `rebasing`, `merging`, `cherry-picking` or `reverting`, for an operation stopped in the worktree; and `merged` when its branch's tip is an ancestor of the base other than the base's own commit, or else `integrated` when its branch is integrated into the base (see the `git-worktrees` capability). Neither SHALL be shown for a branch at the base's own commit, the main worktree, or a detached HEAD.

#### Scenario: Merged branch
- **WHEN** the tip of `feat` is an ancestor of the base and the base has commits that `feat` does not
- **THEN** its `STATE` column contains `merged`

#### Scenario: Branch just created
- **WHEN** `feat` points to the base's own commit
- **THEN** its `STATE` column is blank
- **AND** its `BASE` column reads `=`

#### Scenario: Squash-merged branch
- **WHEN** the changes of `feat` reached the base through a squash commit
- **THEN** its `STATE` column contains `integrated`
- **AND** does not contain `merged`

#### Scenario: Rebase stopped
- **WHEN** a rebase stopped with a conflict in a locked worktree
- **THEN** its `STATE` column reads `locked,rebasing`

### Requirement: State that cannot be read
When the state of one worktree cannot be read, its state columns SHALL be blank, the other rows SHALL be listed as usual, and the exit code SHALL be 0. A prunable worktree, whose directory is gone, SHALL have `CHANGES` blank without a warning. Any other failure SHALL write a warning to stderr naming the worktree and git's message.

#### Scenario: Directory gone
- **WHEN** the directory of the linked worktree `old` was deleted without `wt remove`
- **THEN** its `STATE` column contains `prunable`
- **AND** its `CHANGES` column is blank
- **AND** stderr has no warning naming `old`
- **AND** the exit code is 0

### Requirement: Full view
`wt list --full` SHALL add two columns to the table: `DIFF` after `UPSTREAM`, with `+A -D`, the lines added and deleted by the commits of HEAD that the base does not contain, compared with their merge base, or blank when there are none or there is no base; and `SUBJECT` after `PATH`, with the first line of the HEAD commit's message. `--full` SHALL be accepted with `--all-repos` and with `--json`.

#### Scenario: Full table
- **WHEN** `feat` has one commit, `add login`, that adds 12 lines and deletes 3 compared with the base, and the user runs `wt list --full`
- **THEN** the `DIFF` column of `feat` reads `+12 -3`
- **AND** its `SUBJECT` column reads `add login`

#### Scenario: Without full
- **WHEN** the user runs `wt list`
- **THEN** the header has neither `DIFF` nor `SUBJECT`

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
- `agent_state`: an object with `agent`, `state` (`working`, `waiting`, or null when the agent's session is closed), `time` (RFC 3339 in UTC), `resume_ref` (null when not set) and `loose_end`, an object with `kind` (`pending`, `question` or `interrupted`), `text` (null when not set) and `time` (RFC 3339 in UTC), or null when the record has none, from the record's table `agent_state` (see the `agent-integrations` capability), null when the record has none or is unreadable;
- `run`: an object with `agent`, `pid`, `started` (RFC 3339 in UTC) and `alive` (boolean), from the session's run file (see the `sessions` capability, "Run file"), null when the session has none or it cannot be parsed.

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

#### Scenario: Running agent in the list
- **WHEN** an agent that `wt resume feat --agent=codex` started in another terminal is running, no agent runs in `fix`, and the user runs `wt list --json`
- **THEN** the element of `feat` has a `run` with `agent` `codex` and `alive` true
- **AND** the element of `fix` has `"run": null`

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
