## MODIFIED Requirements

### Requirement: Variables of hook commands
Each command SHALL be a template, with the syntax and filters of the `path-templates` capability. It SHALL be able to use these variables:

| Variable | Value | Events |
|---|---|---|
| `{repo}` | as in `worktree_path` | every event |
| `{repo_parent}` | as in `worktree_path` | every event |
| `{repo_path}` | the main worktree's path | every event |
| `{name}` | the worktree's `NAME`, as `wt list` shows it | every event |
| `{branch}` | the worktree's branch; empty when its HEAD is detached or it is a bare repository | every event |
| `{path}` | the worktree's root | every event |
| `{context_file}` | the path of the worktree's `context.md` (see the `session-context` capability), whether it exists or not | every event but `pre-create`, when git has not yet named the worktree's record |
| `{base}` | the base the new branch starts at, as written in the `created worktree` line | `pre-create`, `post-create` |
| `{target}` | the branch the worktree's branch is merged into | `pre-merge`, `post-merge` |

The worktree SHALL be the one the event concerns: for `pre-create` and `post-create`, the new worktree, whose path and `NAME` are known before it is created; for `pre-cd` and `post-cd`, the destination's worktree; for `pre-remove` and `post-remove`, the worktree removed; for `pre-merge` and `post-merge`, the worktree merged; for `pre-commit` and `post-commit`, the worktree committed, also when `post-commit` runs in the main worktree. Paths SHALL be absolute and in the operating system's native form. Values SHALL be inserted as they are, without quoting: a command that needs quotes around a value SHALL write them.

`{name}` in a hook is the `NAME` of the worktree, the last component of its path, while `{name}` in `worktree_path` is the `<name>` given to `wt create`, as typed. A command that uses a variable not available for its event SHALL be an invalid template (see the `path-templates` capability).

#### Scenario: Values of a create event
- **WHEN** `hooks.post-create` is `["echo {repo} {name} {branch} {base} > vars.txt"]`, and the user runs `wt create feature/x` in the repository `/src/repo`, whose default branch is `origin/main`, with the default `worktree_path`
- **THEN** `vars.txt` in the new worktree contains `repo feature-x feature/x origin/main`

#### Scenario: Name made by worktree_path
- **WHEN** `worktree_path` is `{repo_parent}/{repo}.worktrees/{branch|sanitize}`, `branch_prefix` is `jm/`, `hooks.post-create` is `["echo {name} > name.txt"]`, and the user runs `wt create auth`
- **THEN** `name.txt` in the new worktree contains `jm-auth`

#### Scenario: Base outside a create event
- **WHEN** the user file sets `hooks.pre-remove` to `["echo {base}"]` and the user runs `wt list`
- **THEN** stderr names `hooks.pre-remove`, the user file and `base`
- **AND** the exit code is 1

#### Scenario: Literal braces
- **WHEN** `hooks.post-create` is `["awk '{{print $1}}' in.txt"]` and the user runs `wt create feat --dry-run`
- **THEN** stdout contains `would run post-create hook: awk '{print $1}' in.txt`

#### Scenario: Values of a merge event
- **WHEN** `hooks.pre-merge` is `["echo {branch} {target} > vars.txt"]` and from inside the clean worktree `feat`, on the branch `feat`, the user runs `wt merge main --no-remove`
- **THEN** `vars.txt` in `feat` contains `feat main`

#### Scenario: Target outside a merge event
- **WHEN** the user file sets `hooks.pre-remove` to `["echo {target}"]` and the user runs `wt list`
- **THEN** stderr names `hooks.pre-remove`, the user file and `target`

#### Scenario: Context file in a hook
- **WHEN** `hooks.post-create` is `["echo {context_file} > ctx.txt"]` and the user runs `wt create feat`
- **THEN** `ctx.txt` in the new worktree contains `<git-common-dir>/wt/sessions/feat/context.md`

#### Scenario: Context file before create
- **WHEN** the user file sets `hooks.pre-create` to `["echo {context_file}"]` and the user runs `wt list`
- **THEN** stderr names `hooks.pre-create`, the user file and `context_file`
- **AND** the exit code is 1
