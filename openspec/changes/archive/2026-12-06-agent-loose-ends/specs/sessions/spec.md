## MODIFIED Requirements

### Requirement: Brief
The brief of a session SHALL be one line naming the session, `<NAME>` or, for a worktree of another repository than the current one, `<repo>:<NAME>`, followed by one line per field, in this order, each with its label left-aligned in a column of 10 characters and then its value: `path`, the worktree's absolute path in the operating system's native form; `branch`, the branch, or `(detached)`; `changes`, `base`, `upstream`, `commit` and `state`, with the values of the `CHANGES`, `BASE`, `UPSTREAM`, `AGE` and `STATE` columns of `wt list` (see the `list-worktrees` capability), where `base` and `upstream` are preceded by the reference's name and `commit` is followed by the commit's subject; `marker`, the marker's text, followed, when the session's loose end is shown and has a text (see the `agent-integrations` capability, "Loose ends"), by a space and that text between double quotes; `next`, the first line of the session's next step (see the `session-context` capability, "Next step of a context"); `profile`, the session's profile (see the `profiles` capability, "Profile of a session"); and `agent`, the session's agent, the recorded one or its profile's (see "Agent of a resume"), or `none`. A line whose value is blank SHALL be left out, except `agent`; `changes` SHALL read `clean` for a worktree without changes. The brief SHALL be computed as `wt list` computes its state, without contacting any remote, and a part that cannot be read SHALL be left out with the warning that `wt list` writes. A `context.md` that cannot be read SHALL leave out `next` with a warning naming the file. It SHALL contain no color or terminal control sequence.

#### Scenario: Brief of a session
- **WHEN** the worktree `feat` of the current repository, on the branch `feat`, has two modified files, three commits that `origin/main` does not contain, no upstream, a HEAD commit with the subject `fix the token test` committed 3 hours ago, the marker `review`, and the agent `claude`, and the user runs `wt resume feat --no-agent`
- **THEN** stdout is, line by line, `feat`, `path      <path of feat>`, `branch    feat`, `changes   ~2`, `base      origin/main ↑3`, `commit    3h fix the token test`, `marker    review` and `agent     claude`

#### Scenario: Clean worktree without agent
- **WHEN** the worktree `feat` is clean, at the base's commit, without marker or agent, and the user runs `wt resume feat`
- **THEN** stdout contains the line `changes   clean`
- **AND** the line `agent     none`
- **AND** no line starts with `marker`

#### Scenario: Brief of a session with a profile
- **WHEN** the user file contains `[profiles.p]` with `agent = "claude"`, the session `feat` records the profile `p` and no agent, and the user runs `wt resume feat --no-agent`
- **THEN** stdout has the lines `profile   p` and `agent     claude`, in that order

#### Scenario: Brief with a next step
- **WHEN** the session `feat` has the marker `review`, the agent `claude`, and a `context.md` whose `## Next step` section holds `- Write the expiry test`, and the user runs `wt resume feat --no-agent`
- **THEN** stdout has the lines `marker    review`, `next      Write the expiry test` and `agent     claude`, in that order

#### Scenario: Brief without context
- **WHEN** the session `feat` has no context and the user runs `wt resume feat --no-agent`
- **THEN** no line of stdout starts with `next`

#### Scenario: Brief with a loose end
- **WHEN** the hooks of `claude` closed the session of `feat` after the last message `Queda pendiente el test de expiración del token.`, and the user runs `wt resume feat --no-agent`
- **THEN** stdout has the line `marker    ⏸️ "Queda pendiente el test de expiración del token."`
