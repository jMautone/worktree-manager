## MODIFIED Requirements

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
