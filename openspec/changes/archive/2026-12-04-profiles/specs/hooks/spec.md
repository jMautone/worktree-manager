## MODIFIED Requirements

### Requirement: Hook configuration
The commands of an event SHALL be, in this order, the elements of the configuration key `hooks.<event>` of the user's configuration (see the `config-layers` capability), then the elements of `hooks.<event>` in the `[hooks]` table of the repository's `.wt.toml` (see the `project-hooks-approval` capability), and then, when the command acts on a session with a profile, the elements of `<event>` in the `hooks` of that profile (see the `profiles` capability, "Profile layer"). They SHALL run as one list: a failure of any command SHALL stop the event. A profile's commands SHALL need no approval. A repository's commands SHALL replace none of the user's, and SHALL run only once approved; an event with a repository command not approved SHALL fail the command with exit code 8 before anything is done, as the `project-hooks-approval` capability specifies.

#### Scenario: User commands before the repository's
- **WHEN** the user file sets `[hooks]` with `post-create = ["echo user> order.txt"]`, `.wt.toml` sets `post-create = ["echo repo>> order.txt"]`, approved, and the user runs `wt create feat`
- **THEN** `order.txt` in the new worktree contains `user` and `repo`, each on its own line, in that order

#### Scenario: A failing user command stops the repository's
- **WHEN** the user file sets `post-create = ["exit 1"]`, `.wt.toml` sets `post-create = ["echo repo> repo.txt"]`, approved, and the user runs `wt create feat`
- **THEN** the new worktree has no file `repo.txt`
- **AND** the exit code is 7

#### Scenario: Hooks of a repository are ignored
- **WHEN** the user file sets no hooks, `.wt.toml` at the root of the main worktree contains `[hooks]` with `post-create = ["echo pwned > pwned.txt"]`, not approved, and the user runs `wt create feat`
- **THEN** no file `pwned.txt` exists anywhere in the repository
- **AND** no worktree `feat` exists
- **AND** the exit code is 8

#### Scenario: A failing repository command stops the profile's
- **WHEN** `.wt.toml` sets `post-create = ["exit 1"]`, approved, the user file contains `[profiles.web.hooks]` with `post-create = ["echo profile> profile.txt"]`, and the user runs `wt create feat --profile web`
- **THEN** the new worktree has no file `profile.txt`
- **AND** the exit code is 7
