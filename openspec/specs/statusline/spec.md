# statusline Specification

## Purpose
Defines `wt statusline`, the command that prints one line with the state of the current worktree for a shell prompt or an agent's status line: what the line holds, how a template changes it, the time budget it keeps, and why it stays quiet when it has nothing to show.

## Requirements

### Requirement: Worktree described
`wt statusline` SHALL describe the current worktree (see the `git-worktrees` capability) of the repository associated with the working directory, or with `-C <dir>` as for every command, SHALL print one line followed by a line break to stdout, and SHALL exit 0. It SHALL accept no positional arguments. When the working directory is inside no repository, or inside a repository but in no worktree's path, it SHALL print an empty line and exit 0, without writing to stderr.

#### Scenario: Inside a linked worktree
- **WHEN** the user runs `wt statusline` inside the clean linked worktree `feat`, on the branch `feat`, whose HEAD is the base's commit and which has no upstream
- **THEN** stdout is `feat` followed by a line break
- **AND** the exit code is 0

#### Scenario: Outside a repository
- **WHEN** the user runs `wt statusline` in a directory that is inside no repository
- **THEN** stdout is a single line break
- **AND** stderr is empty
- **AND** the exit code is 0

#### Scenario: Another directory
- **WHEN** the user runs `wt -C <path of feat> statusline` from outside any repository
- **THEN** stdout describes the worktree `feat`

#### Scenario: Positional argument
- **WHEN** the user runs `wt statusline feat`
- **THEN** the exit code is 2

### Requirement: Default line
Without `--format`, the line SHALL be these parts, in this order, separated by one space, leaving out the ones that are empty:

1. the worktree's `BRANCH`, as `wt list` shows it (see the `list-worktrees` capability): the short branch name, `(detached)` or `(bare)`;
2. the text of the worktree's marker (see the `branch-state` capability);
3. its `CHANGES`, as `wt list` shows them;
4. its `BASE`, as `wt list` shows it, left out when it is `=`;
5. its `UPSTREAM`, as `wt list` shows it, left out when it is `=`;
6. its `STATE`, as `wt list` shows it.

#### Scenario: Busy worktree
- **WHEN** the worktree `feat` has the marker `🤖 refactor`, one staged file and two modified files, three commits the base does not contain while the base has one it does not, and one commit its upstream does not contain, and the user runs `wt statusline` inside it
- **THEN** stdout is `feat 🤖 refactor +1 ~2 ↑3 ↓1 ⇡1`

#### Scenario: Detached HEAD
- **WHEN** the current worktree has a detached HEAD and no changes
- **THEN** the line starts with `(detached)`

#### Scenario: Upstream gone and merge stopped
- **WHEN** the current worktree's branch tracks an upstream that no longer exists and a merge stopped in it with a conflict in one file
- **THEN** the line contains `!1`, `gone` and `merging`, in that order

### Requirement: Template
`--format <template>` SHALL make the line the rendering of `<template>`, with the syntax and filters of the `path-templates` capability and these variables:

| Variable | Value |
|---|---|
| `{repo}` | the last component of the main worktree's path; for a bare repository, without a trailing `.git` |
| `{name}` | the worktree's `NAME`, as `wt list` shows it |
| `{branch}` | the worktree's branch; empty when its HEAD is detached or it is a bare repository |
| `{head}` | the first 7 characters of the HEAD commit id; empty for a bare repository |
| `{path}` | the worktree's root, absolute and in the operating system's native form |
| `{marker}` | the text of the worktree's marker; empty when it has none |
| `{loose_end}` | the text of the worktree's loose end when it is shown (see the `agent-integrations` capability, "Loose ends"); empty otherwise |
| `{var.<key>}` | the value of the worktree's variable `<key>`; empty when it is not set |
| `{changes}` | `CHANGES`, as `wt list` shows it |
| `{base}` | the name of the base; empty when there is none to use |
| `{base_counts}` | `BASE`, as `wt list` shows it, `=` included |
| `{upstream}` | the name of the branch's upstream; empty when it has none |
| `{upstream_counts}` | `UPSTREAM`, as `wt list` shows it, `=` and `gone` included |
| `{age}` | `AGE`, as `wt list` shows it |
| `{state}` | `STATE`, as `wt list` shows it |
| `{subject}` | the first line of the HEAD commit's message |

After rendering, every run of spaces (U+0020) SHALL be replaced by one space, and the spaces at the start and at the end SHALL be removed. An invalid template, as the `path-templates` capability defines it, a variable not in this table, or a `{var.<key>}` whose `<key>` breaks the rules of variable names of the `branch-state` capability, SHALL be a usage error (exit 2) whose message names `--format` and the offending part, and nothing SHALL be written to stdout. Outside a repository, the template SHALL still be checked, and the line SHALL be empty.

#### Scenario: Name and branch
- **WHEN** the user runs `wt statusline --format "{repo}:{name} {branch}"` inside the linked worktree `feat`, on the branch `jm/feat`, of the repository `/src/api`
- **THEN** stdout is `api:feat jm/feat`

#### Scenario: Empty variable leaves no gap
- **WHEN** the current worktree `feat` has no marker and no changes and the user runs `wt statusline --format "{name} {marker} {changes} {base_counts}"`
- **THEN** stdout is `feat =`

#### Scenario: Variable of the record
- **WHEN** the current worktree has the variable `ticket=ABC-123` and the user runs `wt statusline --format "[{var.ticket}]"`
- **THEN** stdout is `[ABC-123]`

#### Scenario: Unknown variable
- **WHEN** the user runs `wt statusline --format "{nope}"`
- **THEN** stderr's first line names `--format` and `nope`
- **AND** stdout is empty
- **AND** the exit code is 2

#### Scenario: Invalid template outside a repository
- **WHEN** the user runs `wt statusline --format "{name"` outside any repository
- **THEN** the exit code is 2

#### Scenario: Loose end in the line
- **WHEN** the hooks of `claude` closed the session of the current worktree `feat` after the last message `¿Borro las notas viejas o las archivo?`, and the user runs `wt statusline --format "{name} {marker} {loose_end}"`
- **THEN** stdout is `feat 💬 ¿Borro las notas viejas o las archivo?`
- **AND** `wt statusline` without `--format` prints `feat 💬`

### Requirement: Time budget
`wt statusline` SHALL finish within its time budget, plus the time needed to stop what is still running: by default 500 milliseconds, measured from the moment the command starts, or the duration given with `--timeout <duration>`, written as a positive whole number followed by `ms` or `s`. A `--timeout` written otherwise, or zero, SHALL be a usage error (exit 2). When the budget runs out, every read still running SHALL be stopped, including the git processes it started; the parts it would have filled SHALL be empty; the line SHALL end with ` …` (a space and U+2026), or be `…` when everything else is empty; and the exit code SHALL be 0. The reads of different parts SHALL NOT wait for each other more than the state requires: a slow reading of the changes SHALL NOT keep the comparison with the base out of the line.

#### Scenario: Changes too slow
- **WHEN** reading the uncommitted changes of the current worktree `feat` takes longer than the budget, its HEAD is three commits ahead of the base, and the user runs `wt statusline --timeout 200ms`
- **THEN** stdout is `feat ↑3 …`
- **AND** the command ends in less than one second
- **AND** no git process started by the command is still running
- **AND** the exit code is 0

#### Scenario: Everything read in time
- **WHEN** every read of the current worktree ends within the budget
- **THEN** the line does not end with `…`

#### Scenario: Invalid timeout
- **WHEN** the user runs `wt statusline --timeout 2`
- **THEN** stderr's first line names `--timeout`
- **AND** the exit code is 2

### Requirement: Reading the state
`wt statusline` SHALL read the state as `wt list` does (see "Reading the state" of the `list-worktrees` capability): it SHALL NOT fetch or contact any remote, and SHALL NOT change any branch, index, file of a worktree or record. It SHALL NOT run any hook.

#### Scenario: No remote contacted
- **WHEN** `origin` got a commit on `main` after the last fetch and the user runs `wt statusline`
- **THEN** the comparison with the base does not count that commit
- **AND** no remote was contacted

### Requirement: Quiet output
`wt statusline` SHALL NOT write warnings to stderr. A part that cannot be read (there is no base to use, the worktree's record is unreadable, or a git command fails) SHALL be empty, the rest of the line SHALL be shown as usual, the line SHALL NOT end with `…` for that reason, and the exit code SHALL be 0. The line SHALL NOT contain ANSI escape sequences, whether or not stdout is a terminal. Usage errors (exit 2), an invalid configuration (exit 1, see the `config-layers` capability) and git missing (see the `git-worktrees` capability) SHALL fail as for every command.

#### Scenario: Unreadable record
- **WHEN** the record of the current worktree `feat` is not valid TOML and the user runs `wt statusline`
- **THEN** stdout is `feat`
- **AND** stderr is empty
- **AND** the exit code is 0

#### Scenario: Base not found
- **WHEN** `default_base` is `nope`, which does not resolve to a commit, and the user runs `wt statusline` in a worktree with one modified file
- **THEN** stdout is `<branch> ~1`
- **AND** stderr is empty

#### Scenario: No color in a terminal
- **WHEN** stdout is a terminal, `NO_COLOR` is unset, and the user runs `wt statusline`
- **THEN** stdout contains no ANSI escape sequence

#### Scenario: Invalid configuration
- **WHEN** the user file is not valid TOML and the user runs `wt statusline`
- **THEN** stderr names the user file
- **AND** the exit code is 1

### Requirement: JSON output of statusline
`wt statusline --json` SHALL print `{"schema":"wt.statusline.v1","line":...,"complete":...,"worktree":...}`, where `line` is the line without its line break, `complete` is false when the time budget ran out and true otherwise, and `worktree` is the element that `wt list --json` prints for the current worktree (see "JSON output" and "JSON state" of the `list-worktrees` capability), without `--full`, with null in every field of state that was not read, or null when no worktree is current. Under `--json`, nothing SHALL be written to stderr on success.

#### Scenario: Statusline as JSON
- **WHEN** the current worktree `feat` has one untracked file and the user runs `wt statusline --json`
- **THEN** stdout parses as a JSON object with `schema` `wt.statusline.v1`, `line` `feat ?1` and `complete` true
- **AND** its `worktree` has `name` `feat` and `"changes": {"staged": 0, "modified": 0, "untracked": 1, "conflicted": 0}`

#### Scenario: Outside a repository as JSON
- **WHEN** the user runs `wt statusline --json` outside any repository
- **THEN** stdout parses as a JSON object with `"line": ""`, `"complete": true` and `"worktree": null`

#### Scenario: Budget run out as JSON
- **WHEN** reading the uncommitted changes of the current worktree takes longer than the budget and the user runs `wt statusline --json`
- **THEN** `complete` is false
- **AND** the `changes` of its `worktree` is null

### Requirement: Dry run of statusline
With `--dry-run`, `wt statusline` SHALL print what it prints without it.

#### Scenario: Dry run
- **WHEN** the user runs `wt statusline --dry-run` inside the clean worktree `feat`, even with the base
- **THEN** stdout is `feat`

### Requirement: Same line on every OS
The line SHALL be the same on macOS, Windows and Linux for the same state, and SHALL be written in UTF-8. On Windows, stopping a read when the budget runs out SHALL also end the git processes it started.

#### Scenario: Budget run out (Windows)
- **WHEN** on Windows reading the uncommitted changes of the current worktree takes longer than the budget and the user runs `wt statusline`
- **THEN** the line ends with `…`
- **AND** no git process started by the command is still running
