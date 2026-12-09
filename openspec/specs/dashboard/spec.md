# dashboard Specification

## Purpose
Defines `wt dash`, the session dashboard: a full-screen view, drawn on the terminal, of the sessions of the current repository or of every repository, refreshed by reading their records and git again while it is open, from which the user resumes, launches, notes or closes the highlighted session with one key.

## Requirements

### Requirement: Dashboard command line
`wt dash` SHALL take no argument and these flags: `--all-repos` and `--no-hooks`, besides the global flags. These SHALL be usage errors (exit 2), detected before any repository is read: an argument; `--json`, with a hint naming `wt list --json`; and a standard input or a standard output that is not a terminal. `wt dash` SHALL NOT require the shell integration to open (see "Resuming from the dashboard").

#### Scenario: Not a terminal
- **WHEN** the user runs `wt dash < /dev/null` inside a repository
- **THEN** no dashboard opens
- **AND** stderr says that `wt dash` needs a terminal
- **AND** the exit code is 2

#### Scenario: Output to a pipe
- **WHEN** the user runs `wt dash | cat` in a terminal, inside a repository
- **THEN** no dashboard opens
- **AND** the exit code is 2

#### Scenario: JSON
- **WHEN** the user runs `wt dash --json` in a terminal, inside a repository
- **THEN** no dashboard opens
- **AND** stderr parses as a JSON object with `schema` `wt.error.v1` and `code` 2
- **AND** its hints name `wt list --json`
- **AND** the exit code is 2

#### Scenario: An argument
- **WHEN** the user runs `wt dash feat` in a terminal
- **THEN** the exit code is 2

#### Scenario: Without the function
- **WHEN** the user runs `git-wt dash` in a terminal whose shell did not load the script, inside a repository
- **THEN** the dashboard opens

### Requirement: Sessions of the dashboard
The dashboard SHALL have one row per session (see the `sessions` capability), over the worktrees that the picker of `wt cd` lists with the same working directory and `--all-repos` (see the `picker` capability, "Rows"), with the same failures before it opens, exit codes included. The rows SHALL be ordered as the picker of `wt resume` orders them (see the `sessions` capability, "Resume picker"): by `last_used`, most recent first, and then the rows without `last_used` or with an unreadable record, in the order of `wt list` (or `wt list --all-repos`). When a refresh changes the order, or adds or removes rows, the highlighted row SHALL stay on the same worktree while it is shown; when that worktree is no longer shown, the cursor SHALL move to the row now in its position, or to the last row.

#### Scenario: Most recent first
- **WHEN** a repository has the linked worktrees `alpha` and `zeta`, the user ran `wt cd zeta` and then `wt cd alpha`, the main worktree has no `last_used`, and the user opens the dashboard inside the repository
- **THEN** the rows are `alpha`, `zeta` and the main worktree, in that order

#### Scenario: Every repository from outside
- **WHEN** `repos_root` is `["<root>"]`, `<root>/api` has the linked worktree `feat`, `<root>/web` has none, and the user opens the dashboard outside any repository
- **THEN** the dashboard has rows for the main worktree of `api`, `feat`, and the main worktree of `web`

#### Scenario: Outside a repository without roots
- **WHEN** no configuration sets `repos_root` and the user runs `wt dash` in a terminal outside any repository
- **THEN** no dashboard opens
- **AND** stderr's first line is `wt: not a git repository: <dir>`
- **AND** the exit code is 3

#### Scenario: Cursor follows its session
- **WHEN** the dashboard shows `alpha` and then `zeta`, the cursor is on `zeta`, and another terminal runs `wt cd zeta`, so that `zeta` moves to the first row at the next refresh
- **THEN** the cursor is on `zeta`

### Requirement: Dashboard layout
The dashboard SHALL fill the terminal and show, from top to bottom: a title line with `wt dash`, the filter when there is one, and the count of rows shown over the count of rows, as in `3/12`; a header line; the rows; a status line; and a line of keys, `enter resume  l launch  n note  x close  / filter  r refresh  q quit`. Each row SHALL have these columns, in this order:

| Column | Content |
|---|---|
| (cursor) | `>` on the highlighted row, blank on the others |
| (markers) | as in `wt list` |
| `REPO` | as in `wt list --all-repos`; only when the rows are those of `wt list --all-repos` |
| `NAME` | as in `wt list` |
| `AGENT` | see "Agent column" |
| `MARK` | as in `wt list --full`, with the text of a shown loose end (see the `list-worktrees` capability, "Mark column") |
| `NEXT` | the first line of the session's next step (see the `session-context` capability, "Next step of a context"), cut to 40 columns as a terminal shows it, with its last column replaced by `…` when it is longer; blank when it has none |
| `USED` | how long before now the session's `last_used` was, written as the `AGE` column of `wt list` writes a time; blank when it has none |
| `CHANGES`, `BASE`, `STATE` | as in `wt list` |

Columns SHALL be aligned by their visible width, counting an emoji as two columns. A line wider than the terminal SHALL be cut at the terminal's width. When the rows do not fit, the dashboard SHALL show the ones that fit and SHALL scroll to keep the highlighted row visible. The status line SHALL show the native absolute path of the highlighted row's worktree followed by the subject of its HEAD commit, or only the path while that subject has not been read, unless it shows the message of an action (see the action requirements), which SHALL stay until the next key.

#### Scenario: Header
- **WHEN** the user opens the dashboard inside a repository
- **THEN** the header line has `NAME`, `AGENT`, `MARK`, `NEXT`, `USED`, `CHANGES`, `BASE` and `STATE`, in that order
- **AND** it has no `REPO`

#### Scenario: Header of every repository
- **WHEN** the user opens the dashboard with `--all-repos`
- **THEN** the header line has `REPO` before `NAME`

#### Scenario: Next step and last use
- **WHEN** the `context.md` of `feat` has a `## Next step` section that holds `- Write the expiry test`, the user ran `wt cd feat` 3 hours ago, and opens the dashboard
- **THEN** the row of `feat` shows `Write the expiry test` in `NEXT` and `3h` in `USED`

#### Scenario: Loose end in the row
- **WHEN** the hooks of `claude` closed the session of `feat` after the last message `Queda pendiente el test de expiración del token.`, and the user opens the dashboard
- **THEN** the `MARK` column of `feat` starts with `⏸️ "Queda pendiente`

#### Scenario: Narrow terminal
- **WHEN** the terminal is 40 columns wide and the user opens the dashboard
- **THEN** no line drawn by the dashboard is wider than 40 columns

#### Scenario: More rows than fit
- **WHEN** the repository has 50 worktrees, the terminal is 20 lines high, and the user presses `↓` until the cursor is on the 30th row
- **THEN** the 30th row is visible

### Requirement: Agent column
`AGENT` SHALL be the name of an agent, followed by a space and a word saying what it does, or by nothing when no word applies, or be blank when the session has no agent:

| Word | When |
|---|---|
| `stopped` | the session has a run file whose process is not alive (see the `sessions` capability, "Run file") |
| `working`, `waiting` | otherwise, the session's `agent_state.state` (see the `agent-integrations` capability, "Agent events") |
| `running` | otherwise, the session has a run file whose process is alive |

The name SHALL be that of the run file's agent when the word is `stopped` or `running`, that of `agent_state.agent` when the word is `working` or `waiting`, and otherwise the session's agent as `wt list --json` gives it in `agent`. With color, `working` SHALL be green, `waiting` yellow, `running` cyan and `stopped` red; without color, the words SHALL be the only mark.

#### Scenario: Agent waiting
- **WHEN** the hooks of `claude` left the session `feat` waiting, and the user opens the dashboard
- **THEN** the `AGENT` column of `feat` reads `claude waiting`

#### Scenario: Agent running without hooks
- **WHEN** no integration is installed, the user ran `wt resume feat --agent=codex` in another terminal, the agent is still running, and the user opens the dashboard
- **THEN** the `AGENT` column of `feat` reads `codex running`

#### Scenario: Terminal closed while working
- **WHEN** the hooks of `claude` left the session `feat` working, the terminal where `wt resume feat` ran `claude` was closed and its processes ended without the hooks of the session's end, and the user opens the dashboard
- **THEN** the `AGENT` column of `feat` reads `claude stopped`

#### Scenario: Agent at rest
- **WHEN** the session `feat` has the agent `claude` in its record, no `agent_state` and no run file, and the user opens the dashboard
- **THEN** the `AGENT` column of `feat` reads `claude`

### Requirement: Reading and refreshing
The dashboard SHALL show every row, with its markers, `REPO`, `NAME`, `AGENT`, `MARK`, `NEXT` and `USED`, without waiting for the state of any worktree, and SHALL accept keys from then on; it SHALL fill `CHANGES`, `BASE` and `STATE` of each row as the state of that worktree is read, as the picker does (see the `picker` capability, "Reading the state"). While it is open, the dashboard SHALL read again, without contacting any remote: every 2 seconds, the records, run files and next steps of the rows; and every 10 seconds, the worktrees of each repository, adding and removing rows, and the state of every row. `r` SHALL read all of it again at once. After an action changes a session, the dashboard SHALL read that row again at once. Reading SHALL NOT change any file. Warnings that `wt list` would write while reading SHALL be written to stderr after the dashboard closes, each once, not while it is open.

#### Scenario: Marker appears
- **WHEN** the dashboard is open and another terminal runs `wt mark feat review`
- **THEN** within 3 seconds the `MARK` column of `feat` reads `review`

#### Scenario: New worktree
- **WHEN** the dashboard is open inside a repository and another terminal runs `wt create extra --no-cd`
- **THEN** within 11 seconds the dashboard has a row for `extra`

#### Scenario: Refresh at once
- **WHEN** the dashboard is open, another terminal runs `wt create extra --no-cd`, and the user presses `r`
- **THEN** the dashboard has a row for `extra` without waiting for the 10 seconds

#### Scenario: Warning after closing
- **WHEN** the record of `feat` is unreadable and the user opens the dashboard and presses `q`
- **THEN** stderr has one warning naming `feat`, written after the dashboard closed

### Requirement: Dashboard filter
`/` SHALL open the filter, shown on the title line. While it is open, the characters the user types SHALL form the filter, which SHALL match rows as the filter of the picker does (see the `picker` capability, "Filter"), over `REPO`, `NAME`, `AGENT` and `MARK`; `Backspace` and `Ctrl-U` SHALL edit it as in the picker; `Enter` SHALL close it keeping the filter; and `Esc` SHALL close it clearing the filter. With the filter closed, `Esc` on a filtered dashboard SHALL clear the filter instead of leaving. Every change to the filter SHALL move the cursor to the first row shown. A key that is an action SHALL NOT act while the filter is open.

#### Scenario: Filter by agent
- **WHEN** the hooks of `codex` left `feat` working, `fix` has no agent, and the user presses `/`, types `codex` and presses `Enter`
- **THEN** the only row shown is `feat`

#### Scenario: Letters in the filter
- **WHEN** the user presses `/` and types `xl`
- **THEN** the filter is `xl`
- **AND** no session is closed or launched

#### Scenario: Escape clears
- **WHEN** the user filtered by `codex`, closed the filter with `Enter`, and presses `Esc`
- **THEN** every row is shown
- **AND** the dashboard is still open

### Requirement: Moving in the dashboard
The cursor SHALL start on the first row shown. `↓`, `j` and `Ctrl-N` SHALL move it to the next row, and `↑`, `k` and `Ctrl-P` to the previous one, stopping at the last and the first row. `PgDn` and `PgUp` SHALL move it by the number of rows that fit, stopping at the last and the first row; `Home` and `End` SHALL move it to the first and the last row. A key the dashboard does not use SHALL be ignored.

#### Scenario: Down and up
- **WHEN** the dashboard shows `alpha`, `beta` and the main worktree, and the user presses `j`, `j`, `j` and `k`
- **THEN** the cursor is on `beta`

### Requirement: Resuming from the dashboard
`Enter`, with the filter closed and a row highlighted, SHALL resume the highlighted session: the dashboard SHALL close, erasing what it drew, and `wt dash` SHALL then do what `wt resume <target>` does for a target that resolves to that worktree (see the `sessions` capability), with `--no-hooks` when `wt dash` was given it, and with no other flag: move the shell, print the brief, open what the session's profile opens and run the session's agent, with the same output, errors and exit code. When resuming would need the shell integration (see the `sessions` capability, "Resume target") and it is not active, the dashboard SHALL NOT close, and the status line SHALL say that the shell integration is not active.

#### Scenario: Resume a session
- **WHEN** the session `feat` has no agent, and the user runs `wt dash` through the function, moves the cursor to `feat` and presses `Enter`
- **THEN** the dashboard closes
- **AND** the shell's working directory is the path of `feat`
- **AND** stdout is the brief of `feat`
- **AND** the exit code is 0

#### Scenario: Exit code of the agent
- **WHEN** the session `feat` has an agent whose `resume` exits with 4, and the user resumes `feat` from the dashboard through the function
- **THEN** the shell's working directory is the path of `feat`
- **AND** the exit code is 4

#### Scenario: Resume without the function
- **WHEN** the user runs `git-wt dash` in a shell that did not load the script, and presses `Enter` on `feat`, whose profile has no terminal
- **THEN** the dashboard is still open
- **AND** the status line says that the shell integration is not active

### Requirement: Launching from the dashboard
`l`, with the filter closed and a row highlighted, SHALL show the list of the defined launchers that are terminals (see the `launchers` capability, "Terminals and editors"), in alphabetical order, with its own cursor on the `terminal` of the session's profile (see the `profiles` capability) when it is in the list, and on the first otherwise; `↑`, `↓`, `k` and `j` SHALL move that cursor, `Enter` SHALL launch with the highlighted launcher, and `Esc` SHALL close the list without launching. Launching SHALL do what `wt resume <target> --in <launcher>` does for that worktree, with `--no-hooks` when `wt dash` was given it, with its hooks run as "Hooks of the dashboard" specifies, and without opening the editor of the session's profile: run the `pre-cd` and `post-cd` hooks, set `last_used`, and open the terminal with the argv of the session and the agent `wt resume` chooses (see the `sessions` capability, "Agent of a resume"). The dashboard SHALL stay open, and its status line SHALL say `launched <title> in <launcher>` on success, or the message of the error, with its exit code, on failure. With no terminal defined, `l` SHALL show in the status line that there is no terminal launcher, with a hint naming `[launchers]`.

#### Scenario: Launch a session
- **WHEN** the repository `api` has the linked worktree `feat` with the agent `claude`, the user file defines a terminal launcher `rec` that records its arguments and no other terminal is defined but the presets, and the user opens the dashboard, highlights `feat`, presses `l`, moves to `rec` and presses `Enter`
- **THEN** `rec` recorded arguments that end with `--agent=claude`
- **AND** the status line says `launched api:feat in rec`
- **AND** the dashboard is still open

#### Scenario: Terminal of the profile first
- **WHEN** the user file defines the terminal launchers `a` and `rec`, the session `feat` has the profile `p`, whose `terminal` is `rec`, and the user highlights `feat` and presses `l`
- **THEN** the list's cursor is on `rec`

#### Scenario: No editor from the dashboard
- **WHEN** the session `feat` has the profile `p`, whose `terminal` is `rec` and whose `editor` is a command launcher `ed` that records its arguments, and the user launches `feat` with `rec` from the dashboard
- **THEN** `rec` ran
- **AND** `ed` did not run

#### Scenario: Launch fails
- **WHEN** the launcher `b` is a plugin that exits with 3, and the user launches `feat` with `b` from the dashboard
- **THEN** the status line names `b`
- **AND** the dashboard is still open

### Requirement: Noting from the dashboard
`n`, with the filter closed and a row highlighted, SHALL open the line `note> ` in place of the status line. The characters the user types SHALL form the note, except control characters, which SHALL be ignored; `Backspace` and `Ctrl-U` SHALL edit it; `Esc`, or `Enter` with an empty note, SHALL close the line without writing; and `Enter` SHALL add the note to the session's journal as `wt session note <target> <text>` does (see the `session-context` capability, "Adding a note") and show `noted <name>` in the status line, or the message of the error.

#### Scenario: Note a session
- **WHEN** the user highlights `feat`, presses `n`, types `waiting for review` and presses `Enter`
- **THEN** `wt session note feat` prints a line that ends with `waiting for review`
- **AND** the status line says `noted feat`

#### Scenario: Cancel a note
- **WHEN** the user highlights `feat`, presses `n`, types `draft` and presses `Esc`
- **THEN** the session `feat` has no journal

### Requirement: Closing from the dashboard
`x`, with the filter closed and a row highlighted, SHALL show in the status line what `wt remove <target>` would do for that worktree, as its dry run plans it (see the `remove-worktree` capability), followed by `[y/N]`: `remove <name>?`, `remove <name> and delete its merged branch <branch>?`, or `remove <name> and keep its branch <branch>?`; and, when the session has a run file whose process is alive, the words `an agent is running there` before `[y/N]`. `y` SHALL then remove it as `wt remove <target>` does, without moving any shell, with its hooks run as "Hooks of the dashboard" specifies, with `--no-hooks` when `wt dash` was given it, and never with `--force` or `--force-delete-branch`; any other key SHALL cancel. On success, the row SHALL leave the dashboard and the status line SHALL say `removed <name>`; on failure, the status line SHALL show the message of the error, and the row SHALL stay. When the dry run fails, as `wt remove` fails for the main worktree (exit 2) or for a worktree with modified or untracked files (exit 5), `x` SHALL show its message instead, without asking. So SHALL the worktree that contains the directory `wt dash` was started in, with a message saying that the dashboard runs inside it and a hint naming `wt remove @`.

#### Scenario: Close a merged session
- **WHEN** the worktree `feat` is clean and its branch `feat` is merged into the base, and the user highlights `feat`, presses `x` and then `y`
- **THEN** the worktree `feat` no longer exists
- **AND** the branch `feat` no longer exists
- **AND** the dashboard has no row for `feat`

#### Scenario: Cancel the close
- **WHEN** the user highlights `feat`, presses `x` and then `n`
- **THEN** the worktree `feat` still exists

#### Scenario: Close with changes
- **WHEN** the worktree `feat` has a modified file, and the user highlights `feat`, presses `x` and then `y`
- **THEN** the worktree `feat` still exists
- **AND** the status line says that the worktree has modified or untracked files
- **AND** the dashboard is still open

#### Scenario: Agent running
- **WHEN** an agent that `wt resume feat` started in another terminal is running, and the user highlights `feat` and presses `x`
- **THEN** the status line says `an agent is running there`

#### Scenario: Own worktree
- **WHEN** the user runs `wt dash` from inside the worktree `feat`, highlights `feat` and presses `x`
- **THEN** the status line names `wt remove @`
- **AND** pressing `y` removes nothing

### Requirement: Hooks of the dashboard
The hooks of an action that keeps the dashboard open, launching and closing, SHALL run as they run with `--json` (see the `hooks` capability): the output of each blocking hook SHALL go to its log instead of the terminal, and a hook that fails SHALL show in the status line the message and the path of its log, with nothing else of the action done after it. A hook of the repository that is not approved SHALL show the message of exit code 8 in the status line, with its hint naming `wt hook approve`. Resuming SHALL run its hooks as `wt resume` does, once the dashboard is closed.

#### Scenario: Hook output in its log
- **WHEN** `hooks.pre-cd` is `["echo hello"]` and the user launches `feat` with `rec` from the dashboard
- **THEN** the dashboard shows no line `hello`
- **AND** the log of `pre-cd` of `feat` contains `hello`

#### Scenario: Hook fails during a close
- **WHEN** `hooks.pre-remove` is `["exit 1"]` and the user closes `feat` from the dashboard
- **THEN** the worktree `feat` still exists
- **AND** the status line names the log of `pre-remove`

### Requirement: Dry run of the dashboard
With `--dry-run`, the dashboard SHALL open and read as without it, and its actions SHALL perform every check, with the same messages, and SHALL NOT run a hook, change a record, write a journal, launch or remove: launching SHALL show `would launch <title> in <launcher>`, noting `would note <name>`, and closing, after `y`, `would remove <name>`, in the status line. Resuming SHALL close the dashboard and do what `wt resume <target> --dry-run` does.

#### Scenario: Preview a close
- **WHEN** the user runs `wt dash --dry-run`, highlights the clean worktree `feat`, presses `x` and then `y`
- **THEN** the status line says `would remove feat`
- **AND** the worktree `feat` still exists

### Requirement: Leaving the dashboard
`q`, and `Esc` with the filter closed and empty, SHALL close the dashboard and exit 0. `Ctrl-C`, in any mode, SHALL close it and exit 130. Leaving SHALL write no directive, run no hook and write nothing to stdout. When the dashboard closes, by leaving or to resume, it SHALL erase what it drew and leave the terminal as it found it, as the picker does (see the `picker` capability, "Terminal after closing"). An action that is still running when the user leaves SHALL be finished before `wt dash` exits.

#### Scenario: Quit
- **WHEN** the user opens the dashboard from `<dir>` and presses `q`
- **THEN** the shell's working directory is still `<dir>`
- **AND** stdout is empty
- **AND** the exit code is 0

#### Scenario: Ctrl-C
- **WHEN** the user opens the dashboard and presses `Ctrl-C`
- **THEN** the exit code is 130

### Requirement: Color in the dashboard
The dashboard SHALL use the color rule of the `cli-contract` capability: with color, the cells SHALL have the styles they have in `wt list` and those of "Agent column", and the highlighted row SHALL be shown in reverse video; with `NO_COLOR` set or `--no-color`, it SHALL draw no color or reverse video, and the cursor column SHALL be the only mark of the highlighted row.

#### Scenario: Dashboard without color
- **WHEN** `NO_COLOR=1` is set and the user opens the dashboard
- **THEN** no line the dashboard draws has a color or reverse video sequence
- **AND** the highlighted row starts with `>`
