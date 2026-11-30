# picker Specification

## Purpose
Defines the picker: the interactive list that `wt cd` opens without a target, which shows the rows of `wt list`, narrows them as the user types, and moves the shell to the worktree the user chooses, or leaves it where it is when the user cancels.

## Requirements

### Requirement: Opening the picker
`wt cd` without `<target>` SHALL open the picker when stdin and stdout are both terminals and `--json` is not given. Otherwise it SHALL fail as the `navigate` capability specifies for a missing `<target>` (exit 2), and no picker SHALL open. When the picker would open but the shell integration is not active, `wt cd` SHALL fail as "Shell integration required" of the `navigate` capability specifies (exit 1), before reading any repository and without opening the picker. The picker SHALL be drawn on the terminal and SHALL read its keys from it.

#### Scenario: Picker in a terminal
- **WHEN** the user runs `wt cd` through the function in a terminal, inside a repository with the linked worktree `feat`
- **THEN** the picker opens and lists the main worktree and `feat`

#### Scenario: Not a terminal
- **WHEN** the user runs `wt cd < /dev/null` inside a repository
- **THEN** no picker opens
- **AND** stderr reports the missing `<target>` argument
- **AND** the exit code is 2

#### Scenario: Output to a pipe
- **WHEN** the user runs `wt cd | cat` in a terminal, inside a repository
- **THEN** no picker opens
- **AND** the exit code is 2

#### Scenario: JSON without a target
- **WHEN** the user runs `wt cd --json` in a terminal, inside a repository
- **THEN** no picker opens
- **AND** stderr parses as a JSON object with `schema` `wt.error.v1` and `code` 2
- **AND** the exit code is 2

#### Scenario: Without the function
- **WHEN** the user runs `git-wt cd` in a terminal whose shell did not load the script
- **THEN** no picker opens
- **AND** stderr's first line is `wt: shell integration is not active`
- **AND** the exit code is 1

### Requirement: Rows
The picker SHALL list the worktrees that `wt list` lists, in the same order, when the working directory is inside a repository and `--all-repos` is not given. It SHALL list those that `wt list --all-repos` lists, in the same order, when `--all-repos` is given, or when the working directory is inside no repository and `repos_root` names at least one root. `-C <dir>` SHALL change the working directory these rules use, as for `wt list`.

Before opening, the picker SHALL fail without opening in these cases:

| Case | Exit | Message | Hints |
|---|---|---|---|
| inside no repository, no root in `repos_root`, no `--all-repos` | 3 | `not a git repository: <dir>` | set `repos_root` to jump to repositories from anywhere |
| `--all-repos`, no root in `repos_root` | 1 | `no repository roots configured` | as `wt repos` |
| no repository found under the roots | 3 | `no repositories found under the roots` | run `wt repos` |

A repository that git cannot read SHALL be left out with a warning, as `wt list --all-repos` does.

#### Scenario: Current repository
- **WHEN** a repository has the linked worktrees `zeta` and `alpha`, `repos_root` names a root with other repositories, and the user opens the picker inside the repository
- **THEN** the rows are the main worktree, `alpha` and `zeta`, in that order
- **AND** no row belongs to another repository

#### Scenario: Every repository from outside
- **WHEN** `repos_root` is `["<root>"]`, `<root>/api` has the linked worktree `feat`, `<root>/web` has none, and the user opens the picker outside any repository
- **THEN** the rows are the main worktree of `api`, `feat`, and the main worktree of `web`, in that order

#### Scenario: Every repository from inside
- **WHEN** `repos_root` is `["<root>"]`, `<root>/api` and `<root>/web` are repositories, and the user runs `wt cd --all-repos` in a terminal inside `<root>/api`
- **THEN** the rows include the main worktrees of `api` and `web`

#### Scenario: Outside a repository without roots
- **WHEN** no configuration sets `repos_root` and the user runs `wt cd` in a terminal outside any repository
- **THEN** no picker opens
- **AND** stderr's first line is `wt: not a git repository: <dir>`
- **AND** a `hint:` line names `repos_root`
- **AND** the exit code is 3

#### Scenario: Every repository without roots
- **WHEN** no configuration sets `repos_root` and the user runs `wt cd --all-repos` in a terminal
- **THEN** no picker opens
- **AND** stderr's first line is `wt: no repository roots configured`
- **AND** the exit code is 1

#### Scenario: No repository under the roots
- **WHEN** `repos_root` names an existing empty directory and the user runs `wt cd` in a terminal outside any repository
- **THEN** no picker opens
- **AND** stderr's first line is `wt: no repositories found under the roots`
- **AND** the exit code is 3

### Requirement: Layout
The picker SHALL show, from top to bottom: a prompt line with the filter as typed and the count of rows shown over the count of rows, as in `3/12`; a header line; the rows; and a status line. Each row SHALL have these columns, in this order, with the content that the `list-worktrees` capability specifies for the column of the same name:

| Column | Shown |
|---|---|
| (cursor) | `>` on the highlighted row, blank on the others |
| (markers) | always |
| `REPO` | only when the rows are those of `wt list --all-repos` |
| `NAME`, `BRANCH`, `MARK`, `CHANGES`, `BASE`, `UPSTREAM`, `AGE`, `STATE` | always |

The status line SHALL show the native absolute path of the highlighted row's worktree followed by the subject of its HEAD commit, or only the path while that subject has not been read. Columns SHALL be aligned by their visible width, counting an emoji as two columns, as in `wt list`. A line wider than the terminal SHALL be cut at the terminal's width. When the rows do not fit in the terminal's height, the picker SHALL show the ones that fit, and SHALL scroll to keep the highlighted row visible.

#### Scenario: Header
- **WHEN** the user opens the picker inside a repository
- **THEN** the header line has `NAME`, `BRANCH`, `MARK`, `CHANGES`, `BASE`, `UPSTREAM`, `AGE` and `STATE`, in that order
- **AND** it has no `REPO`, `HEAD` or `PATH`

#### Scenario: Header of every repository
- **WHEN** the user opens the picker with `--all-repos`
- **THEN** the header line has `REPO` before `NAME`

#### Scenario: Marked worktree
- **WHEN** the linked worktree `auth` has the marker `🤖 refactor` and the user opens the picker
- **THEN** the row of `auth` shows `🤖 refactor` in the `MARK` column
- **AND** the columns after it start at the same offset as in the other rows

#### Scenario: Path of the highlighted row
- **WHEN** the cursor is on the row of `feat`, which lives at `/src/repo.worktrees/feat` and whose HEAD commit has the subject `add login`
- **THEN** the status line shows `/src/repo.worktrees/feat` and `add login`

#### Scenario: Narrow terminal
- **WHEN** the terminal is 40 columns wide and the user opens the picker
- **THEN** no line drawn by the picker is wider than 40 columns

#### Scenario: More rows than fit
- **WHEN** the repository has 50 worktrees, the terminal is 20 lines high, and the user presses `↓` until the cursor is on the 30th row
- **THEN** the 30th row is visible

### Requirement: Reading the state
The picker SHALL show every row, with its markers, `REPO`, `NAME`, `BRANCH` and `MARK`, without waiting for the state of any worktree, and SHALL accept keys from then on. It SHALL fill the state columns of each row (`CHANGES`, `BASE`, `UPSTREAM`, `AGE`, `STATE`) as the state of that worktree is read, as the `list-worktrees` capability specifies under "Reading the state". The user SHALL be able to filter and choose a row whose state has not been read yet. Warnings that `wt list` would write while reading the state SHALL be written to stderr after the picker closes, not while it is open.

#### Scenario: Choosing before the state is read
- **WHEN** reading the state of the worktrees takes several seconds, and the user opens the picker, types `feat` and presses `Enter` before it ends
- **THEN** the shell's working directory is the path of `feat`
- **AND** the exit code is 0

#### Scenario: State filled in
- **WHEN** the linked worktree `feat` has two modified files and the user opens the picker and waits
- **THEN** the row of `feat` shows `~2` in the `CHANGES` column

#### Scenario: Warning after closing
- **WHEN** the record of the linked worktree `feat` is unreadable and the user opens the picker and presses `Enter` on the main worktree
- **THEN** stderr has a warning naming `feat`, written after the picker closed

### Requirement: Filter
The characters the user types SHALL form the filter. The picker SHALL show only the rows that match it, in the same order as before. The filter SHALL be split into words at spaces; a row SHALL match when every word appears, ignoring letter case, in at least one of its `REPO`, `NAME`, `BRANCH` or `MARK` texts. An empty filter SHALL match every row. `Backspace` SHALL delete the last character of the filter and `Ctrl-U` SHALL clear it. Every change to the filter SHALL move the cursor to the first row shown. When no row matches, the picker SHALL show no row and stay open.

#### Scenario: By name
- **WHEN** the repository has the linked worktrees `auth`, `billing` and `docs`, and the user types `bil`
- **THEN** the only row shown is `billing`

#### Scenario: By branch
- **WHEN** the linked worktree `w1` has the branch `feature/login` and the user types `LOGIN`
- **THEN** the row of `w1` is shown

#### Scenario: By marker
- **WHEN** the linked worktree `auth` has the marker `review PR 12` and the user types `review`
- **THEN** the row of `auth` is shown

#### Scenario: Two words
- **WHEN** `repos_root` is `["<root>"]`, `<root>/api` and `<root>/web` both have the linked worktree `login`, the user opens the picker with `--all-repos` and types `web log`
- **THEN** the only row shown is `login` of `web`

#### Scenario: Nothing matches
- **WHEN** the user types `zzz` and no row matches, and then presses `Enter`
- **THEN** the picker shows no row and stays open

#### Scenario: Clear the filter
- **WHEN** the user types `bil` and then presses `Ctrl-U`
- **THEN** every row is shown

### Requirement: Moving the cursor
The cursor SHALL start on the first row shown. `↓` and `Ctrl-N` SHALL move it to the next row and `↑` and `Ctrl-P` to the previous one, stopping at the last and the first row. `PgDn` and `PgUp` SHALL move it by the number of rows that fit on the screen, stopping at the last and the first row. A key the picker does not use SHALL be ignored.

#### Scenario: Down and up
- **WHEN** the picker shows the main worktree, `alpha` and `beta`, and the user presses `↓`, `↓`, `↓` and `↑`
- **THEN** the cursor is on `alpha`

#### Scenario: Emacs keys
- **WHEN** the picker shows the main worktree and `alpha`, and the user presses `Ctrl-N`
- **THEN** the cursor is on `alpha`

### Requirement: Choosing a row
`Enter` SHALL close the picker and `wt cd` SHALL then go to the highlighted row's worktree exactly as `wt cd` does for a target that resolves to that worktree (see the `navigate` capability): it SHALL run the `pre-cd` and `post-cd` hooks unless `--no-hooks` is given, with `--dry-run` it SHALL print the preview of "Dry run" instead of moving, and it SHALL fail as "Destination must exist" specifies when the worktree's directory does not exist. The row SHALL be the destination itself: choosing it SHALL never fail because its name or branch is ambiguous.

#### Scenario: Choose a worktree
- **WHEN** the user opens the picker inside the main worktree, types `feat` and presses `Enter`
- **THEN** the shell's working directory is the path of `feat`
- **AND** stdout is empty
- **AND** the exit code is 0

#### Scenario: Hooks around the jump
- **WHEN** `hooks.pre-cd` is `["echo {name}> {repo_path}/pre.txt"]` and the user chooses the row of `feat` in the picker
- **THEN** the main worktree has the file `pre.txt`, which contains `feat`
- **AND** the shell's working directory is the path of `feat`

#### Scenario: Dry run
- **WHEN** no hooks are configured and the user runs `wt cd --dry-run` in a terminal and chooses the row of `feat`
- **THEN** after the picker closes, stdout is `would change directory to <path of feat>`
- **AND** the shell's working directory does not change
- **AND** the exit code is 0

#### Scenario: Directory gone
- **WHEN** the directory of the linked worktree `feat` was deleted without `git worktree remove`, and the user chooses its row
- **THEN** stderr names the path of `feat`
- **AND** the shell's working directory does not change
- **AND** the exit code is 3

#### Scenario: Same name in two places
- **WHEN** two worktrees of the repository live at `/a/x` and `/b/x`, and the user moves the cursor to the row of `/b/x` and presses `Enter`
- **THEN** the shell's working directory is `/b/x`
- **AND** the exit code is 0

### Requirement: Cancelling
`Esc` and `Ctrl-C` SHALL close the picker without choosing. `wt cd` SHALL then write no directive, run no hook, write nothing to stdout, and exit with code 130.

#### Scenario: Escape
- **WHEN** the user opens the picker from `<dir>` and presses `Esc`
- **THEN** the shell's working directory is still `<dir>`
- **AND** stdout is empty
- **AND** the exit code is 130

#### Scenario: Ctrl-C
- **WHEN** `hooks.pre-cd` is set, and the user opens the picker and presses `Ctrl-C`
- **THEN** no hook runs
- **AND** the exit code is 130

### Requirement: Terminal after closing
When the picker closes, by choosing or by cancelling, it SHALL erase what it drew and SHALL leave the terminal as it found it: the cursor where it was and the terminal's input mode restored. Nothing the picker drew SHALL remain in the terminal or reach stdout once it is closed; what `wt cd` prints after it, such as the lines of `--dry-run` or a hook's output, SHALL appear as it would for `wt cd <target>`.

#### Scenario: Nothing left behind
- **WHEN** the user opens the picker and presses `Esc`
- **THEN** the terminal shows no line of the picker
- **AND** the next prompt of the shell appears where the picker was opened

### Requirement: Color in the picker
The picker SHALL use the color rule of the `cli-contract` capability: with color, the cells SHALL have the styles they have in `wt list`, and the highlighted row SHALL be shown in reverse video; with `NO_COLOR` set or `--no-color`, the picker SHALL draw no color or reverse video, and the cursor column SHALL be the only mark of the highlighted row.

#### Scenario: Picker without color
- **WHEN** `NO_COLOR=1` is set and the user opens the picker
- **THEN** no line the picker draws has a color or reverse video sequence
- **AND** the highlighted row starts with `>`
