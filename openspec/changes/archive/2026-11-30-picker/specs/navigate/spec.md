## MODIFIED Requirements

### Requirement: Targets
`wt cd` SHALL take at most one argument, `<target>`:

| Target | Destination |
|---|---|
| `^` | the main worktree |
| `@` | the root of the current worktree |
| `-` | the previous directory of the shell session |
| `<repo>:<name>` | the worktree `<name>` of the repository `<repo>`, or the repository itself when `<name>` is empty (see the `cross-repo-resolution` capability) |
| anything else | the worktree of the current repository with that name or branch; when there is none, the repository with that name under the configured roots; when there is none, the linked worktree of another repository with that name or branch (see "Resolving a name") |

Without `<target>`, `wt cd` SHALL open the picker when stdin and stdout are both terminals and `--json` is not given (see the `picker` capability). Otherwise a missing `<target>` SHALL be a usage error (exit 2). An extra argument SHALL be a usage error (exit 2) in every case.

#### Scenario: No target
- **WHEN** the user runs `wt cd` with stdin or stdout not a terminal
- **THEN** stderr reports the missing `<target>` argument
- **AND** the exit code is 2

#### Scenario: No target with roots configured
- **WHEN** `repos_root` names at least one root and the user runs `wt cd` with stdin or stdout not a terminal
- **THEN** stderr reports the missing `<target>` argument
- **AND** the shell's working directory does not change
- **AND** the exit code is 2

#### Scenario: No target in a terminal
- **WHEN** the user runs `wt cd` through the function with stdin and stdout in a terminal, inside a repository
- **THEN** the picker opens

#### Scenario: Two targets
- **WHEN** the user runs `wt cd feat fix`
- **THEN** stderr reports the unexpected argument `fix`
- **AND** the exit code is 2

## ADDED Requirements

### Requirement: Every repository in the picker
`wt cd` SHALL accept `--all-repos` only without `<target>`, where it makes the picker list the worktrees of every repository under the roots (see the `picker` capability). `--all-repos` with a `<target>` SHALL be a usage error (exit 2), and `wt cd` SHALL neither resolve the target nor move the shell. `--all-repos` without `<target>` when the picker does not open SHALL fail as a missing `<target>` does (exit 2).

#### Scenario: All repositories with a target
- **WHEN** the user runs `wt cd --all-repos feat`
- **THEN** stderr's first line states that `--all-repos` cannot be used with a `<target>`
- **AND** the shell's working directory does not change
- **AND** the exit code is 2

#### Scenario: All repositories without a terminal
- **WHEN** the user runs `wt cd --all-repos < /dev/null`
- **THEN** stderr reports the missing `<target>` argument
- **AND** the exit code is 2
