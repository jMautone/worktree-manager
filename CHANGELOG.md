# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/). Versions follow
SemVer with one minor per milestone, and every merged change ships as a
pre-release of it; see [CONTRIBUTING.md](CONTRIBUTING.md).

## [Unreleased]

## [1.1.0] — 2026-12-10

### Added

- A session's context: `context.md`, next to its record under
  `.git/wt/sessions/<id>/`, with the headings `## Goal`, `## Decisions`,
  `## Next step` and `## Links`. A session has none until one is written;
  saving it empty, or unchanged from the template, deletes it. It is
  archived, or deleted, with the record.
- `wt session edit <target>` opens the context in git's editor
  (`git var GIT_EDITOR`), in this terminal, on a copy: `context.md` changes
  only when the editor exits with 0. Without a terminal it is a usage error.
- A session's journal: `wt session note <target> <text>` adds a line
  `- <local time with offset> <text>` to `journal.md`, and
  `wt session note <target>` prints it.
- The brief of `wt resume`, `wt session show` and `wt session run` shows
  `next`, the first line of the context's next step; `wt session show` adds
  the paths of the context and the journal. `wt.session.v1` gains
  `context_file`, `journal_file` and `next_step`, with no new version.
- The agent that wt starts, and the command of `-x`, get `WT_SESSION`
  (`<repo>:<name>`), `WT_SESSION_DIR` and `WT_CONTEXT_FILE` in their
  environment. Hooks do not.
- The template variable `{context_file}`, in every hook event but
  `pre-create`, and so in the `command` and `resume` of agents and in
  aliases.
- `context` in `[agents.<name>]`: arguments appended to `command` or
  `resume` only when the session has a context. The `claude` preset sets
  `["--append-system-prompt-file", "{context_file}"]`, so Claude Code gets
  the context in its system prompt; the other presets set none.
- `wt agent install <agent>` and `wt agent uninstall <agent>` for `claude`,
  `codex`, `copilot`, `gemini` and `opencode`: they add, or remove, the
  hooks that tell wt what the agent does, in the agent's own config
  (`~/.claude/settings.json`, `$CODEX_HOME/hooks.json`,
  `~/.copilot/hooks/wt.json`, `~/.gemini/settings.json`, an OpenCode plugin
  `wt.js`). They keep every other key and hook, `--dry-run` shows what
  would change, and `--json` prints `wt.integration.v1`. Codex asks to
  trust new hooks with `/hooks`.
- With an integration installed, a worktree's marker shows 🤖 while its
  agent works and 💬 when it waits for you, in `wt list`, `statusline` and
  the brief. A marker set with `wt mark`, or by another agent, is never
  changed. When the agent's session ends its marker is cleared (OpenCode
  tells no end, so its 💬 stays until the next prompt or
  `wt mark <target> --clear`). The hook
  never fails the agent's session and prints nothing.
- `[agent_state]` in a session's record: the agent, its state (`working`,
  `waiting`), the time, and `resume_ref`, the id of its conversation.
  `wt.session.v1` and `wt.list.v1` gain `agent_state`, with no new version.
- The template variable `{agent_state.resume_ref}` in an agent's `resume`,
  as in `["claude", "--resume", "{agent_state.resume_ref}"]`. A session
  with no id yet starts a new conversation with `command`, with a warning.
  The presets keep their `resume`.
- An `integrations` section in `wt doctor`: whether each agent in use has
  its integration installed and current, and whether the hooks can find
  `git-wt` in the `PATH`.
- Loose ends of Claude Code sessions: when a session closes with something
  left open, its worktree keeps a marker. ⏸️ means the last message promised
  more ("queda pendiente…", "next step would be…", `TODO`), 💬 that it asked
  a question, and ✂️ that the turn was cut. A cut turn is an API error,
  marked at once through `StopFailure`, or a session closed in the middle of
  a turn. The detection reads only the last 500 characters of the last
  message, without code, with a fixed table of Spanish and English phrases;
  nothing leaves the machine. The other agents are unchanged.
- `wt agent install claude` adds the `StopFailure` hook. An integration
  installed before shows as outdated in `wt doctor` until it is installed
  again.
- `[agent_state.loose_end]` in a session's record, with `kind` (`pending`,
  `question`, `interrupted`), `text` and `time`. `wt.list.v1` and
  `wt.session.v1` gain `agent_state.loose_end`, with no new version.
- `wt list --full` and the brief show the phrase after the marker; the
  template variable `{loose_end}` holds it in `wt statusline --format`, the
  hooks, aliases, launchers and agents.
- `wt mark` over a marker that an agent set, to replace or clear it, also
  drops that agent's loose end.
- `wt mcp serve`, an MCP server over stdin and stdout, for the protocol
  revisions `2025-06-18`, `2025-11-25` and `2026-07-28`. It has no new
  dependency: the binary grows by about 0.2 MB. Its tools
  return the same documents as `--json`, and a failed tool the
  `wt.error.v1` document with the command's exit code. `wt mcp --help`
  shows how to register it in each agent; wt never writes that
  registration.
- Ten tools in two groups. `read`: `list_repos`, `list_sessions`,
  `get_session`, `resume_session` (the session, its brief, and the command
  lines that resume it, without moving, recording or running anything),
  `list_profiles`, `list_agents` and `list_launchers`. `sessions`:
  `append_session_note`, `set_session_status` (a marker with the source
  `mcp`, which the agent hooks keep) and `update_session_context`, which
  replaces one section (`goal`, `decisions`, `next_step`, `links`) of a
  session's `context.md`.
- With `read`, the resources `wt://session/{repo}/{name}/context`,
  `.../journal` and `.../logs/{event}` (hooks and `launch`; a blocking hook
  has a log when it ran with `--json` or from a tool), and
  the prompt `handoff`: a session's brief, its context and its last 20
  notes.
- The key `mcp.tools` (user file only, or `WT_MCP_TOOLS` separated by
  commas): the groups of tools the server exposes, `["read", "sessions"]` by
  default.
- `prompt` in `[agents.<name>]`: arguments appended after `command` and
  `context` to start the agent with a task, with the template variable
  `{prompt}`, valid only there. Every preset sets it: `claude` and `codex`
  `["{prompt}"]`, `copilot` `["--interactive", "{prompt}"]`, `gemini`
  `["--prompt-interactive", "{prompt}"]`, `opencode` `["--prompt",
  "{prompt}"]`.
- `wt create --prompt=<task>` and `wt resume --prompt=<task>` start the
  agent with a task, in a new conversation (`--prompt` implies `--fresh`).
  A task is up to 4000 bytes, not empty, without control characters but
  line breaks and tabs, and does not start with `-`; on Windows, its line
  breaks become spaces. With `--in`, the task goes to the new terminal in a
  file under `.git/wt/prompts/`, which `wt session run --prompt-file=<path>`
  reads and deletes.
- The group of MCP tools `orchestration`, off by default:
  `create_worktree`, `create_session` (a worktree and a new terminal with
  an agent and its task), `launch_session` (an existing session in a new
  terminal), `sync_worktrees` and `close_session`. Each does what its
  command does with `--json`, hooks and approvals included; they take
  agents, profiles and launchers by name only, open a terminal and never an
  editor, and `close_session` removes a worktree only with `confirm: true`,
  never forced, and never the worktree the server runs in. Their documents
  add `dry_run`, and `launch` for the two that launch.
- `wt dash [--all-repos] [--no-hooks]`: a board of the sessions of the
  current repository, or of every repository under the roots, most recently
  used first, with what each agent does, its marker and loose end, its next
  step, its last use and the state of `wt list`. It reads the records every
  2 seconds and git every 10, never the remote. `Enter` resumes the
  highlighted session as `wt resume`, `l` launches it in a terminal chosen
  from a list (the profile's first, never its editor), `n` adds a note to
  its journal, `x` removes its worktree as `wt remove` after `y` (never
  forced, never the worktree `wt dash` runs in), `/` filters, `r` reads
  again and `q` leaves. The hooks of `l` and `x` write to their logs. It
  needs a terminal and has no `--json`.
- `run.toml`, next to a session's record while an agent that wt started
  runs there: the agent, the pid of the shell that runs it and when it
  started. It is a hint: wt deletes it when the agent ends, and a stale one
  only reads as stopped. `wt.list.v1` and `wt.session.v1` gain `run`
  (`agent`, `pid`, `started`, `alive`), null when no agent runs.

### Changed

- A launch no longer passes `WT_SESSION`, `WT_SESSION_DIR` and
  `WT_CONTEXT_FILE` to the launcher: the launched session gets its own from
  `wt session run`.

## [1.0.0] — 2026-12-05

### Added

- Agents as configuration: a table `[agents.<name>]` in the user file with
  `command` (required), `resume` and `env`. `command` and `resume` are
  argument lists, each element one argument and a template with the
  variables of the hooks of `create`; `env` adds variables to the agent's
  environment. A repository's `.wt.toml` cannot define agents.
- Presets for `claude`, `codex`, `copilot`, `gemini` and `opencode`. A table
  `[agents.claude]` in the user file replaces only the fields it sets.
- The key `agent` (and `WT_AGENT`) names the default agent. It is empty by
  default; a name that is not an agent fails the configuration.
- `wt create <name> --agent=<name>` (`-a<name>`) starts the agent in the new
  worktree after `post-create`, in the foreground, as `-x` runs a command,
  and exits with its exit code; `--agent` or `-a` alone starts the default
  agent. `--agent` cannot be used with `-x` or `--json`, and its completions
  offer the defined agents.
- `wt config list` and `wt config get` show `agent` and every
  `agents.<name>.command|resume|env`, presets included; `env` is shown as a
  TOML inline table, as `KEY=value` lines, and as a JSON object.
- `wt resume [<target>]` resumes a session: it moves the shell to the
  worktree as `wt cd` does, with its hooks, prints the brief (path, branch,
  changes, base, upstream, last commit, state, marker, profile and agent) and runs
  the session's agent in the foreground, its `resume` (or its `command`
  with `--fresh` or without a `resume`), exiting with its exit code.
  Without a target, in a terminal, it opens the picker of `wt cd` with the
  sessions used most recently first; `--all-repos` lists every repository's.
  `--agent[=<name>]` gives the session an agent, or another one, and records
  it; `--no-agent` runs none, and with `--json` prints the `wt.session.v1`
  document instead of the brief. A recorded agent that is no longer defined
  fails with exit 1 and says how to pick another.
- `wt session show <target> [--json]` prints the whole brief of a session,
  with its variables, `created`, `last_used` and the path of its record;
  with `--json`, the `wt.session.v1` document.
- The session record (`session.toml`) stores `agent`, `profile`, `created`
  and `last_used`, and `wt list --json` (and `--all-repos`) adds them to
  each element of `wt.list.v1`, without a new version. The `agent` and
  `profile` of `wt.list.v1`, `wt.session.v1` and the brief are the
  session's effective ones: the recorded agent, else its profile's, and the
  recorded profile, else `default_profile`.
- The key `session.archive` (and `WT_SESSION_ARCHIVE`), `true` by default and
  not allowed in `.wt.toml`: with `false`, `wt remove`, `wt merge`,
  `wt prune` and `wt create` delete a record instead of archiving it. The
  variable of a key with a `.` replaces it with `_`.
- Launchers as configuration: a table `[launchers.<name>]` in the user file
  with exactly one of `preset`, `command` or `plugin`. A `command` is an
  argument list with the variables of the hooks of `cd` and `{title}`
  (`<repo>:<name>`); an element `{argv}` becomes the session's argv and makes
  the launcher a terminal, and one without it is an editor. It starts
  detached, with its output in `.git/wt/logs/<name>/launch.log`. A `plugin`
  runs `wt-launch-<x>` from `PATH` with the `wt.launch.v1` JSON document on
  its standard input. A repository's `.wt.toml` cannot define launchers.
- The presets `terminal` (macOS), `warp` (macOS and Windows) and `pwsh`
  (Windows), defined without configuration. A table of the same name
  replaces a preset whole.
- `wt create --in <launcher>` and `wt resume --in <launcher>` open the
  session in another terminal, which prints the brief, runs the agent and
  then the user's shell; the current shell stays where it is.
  `--editor=<launcher>` opens the worktree's folder in an editor. Every launch is checked before
  anything is created or run, `--dry-run` prints `would launch <title> in
  <launcher>`, and completions offer the defined launchers.
- `wt session run <target> [--agent[=<name>]] [--fresh] [--no-agent]` runs a
  session in the current terminal: its brief, its agent in the foreground,
  and then the user's shell when stdin and stdout are a terminal. It is
  what a terminal opened by `--in` runs.
- Profiles as configuration: a table `[profiles.<name>]` in the user file
  with `agent`, `terminal`, `editor` and `hooks`, all optional, and the key
  `default_profile` (and `WT_DEFAULT_PROFILE`), the profile of a session
  that records none. A profile is a configuration layer between the
  repository's `.wt.toml` and the environment: its `agent` beats the user
  file's and loses to `WT_AGENT`, and its hooks run after the user's and
  the repository's, without approval. It applies in every command that
  acts on a session: `create`, `resume`, `cd`, `remove`, `merge`, `step` and
  `session`. `terminal` and `editor` at the root are a warning that points
  to a profile, and a repository's `.wt.toml` cannot define profiles.
- `wt create --profile <name>` and `wt resume --profile <name>` use a
  profile and record it in the session; `default_profile` is not recorded.
  The profile's agent starts without `--agent`, and its terminal and editor
  open as `--in` and `--editor` would, unless a flag replaces them; with
  `-x` or `--cd`, `wt create` opens only its editor. `--no-launch` opens
  neither. An unknown profile is a usage error that lists the defined ones,
  and a profile's agent or launcher that is not defined fails with exit 1
  when it is used.
- `wt create --no-agent` runs no agent, not even the profile's.
- `wt config list --profile <name>` and `wt config get <key> --profile
  <name>` resolve the configuration as a session of that profile would,
  with the source `profile`. Completions of `--profile` offer the defined
  profiles.
- `wt doctor` checks git (2.36 or later; 2.38 to tell squash-merged
  branches), the shell integration, the configuration, the roots of
  `repos_root`, and the agents, launchers and profiles in use, and in the
  current repository the hooks not approved, the worktrees whose directory
  is gone and the session records left over. Only what is in use is
  checked: never a preset nobody uses. Each check is `ok`, `warning`,
  `error` or `skipped`, with hints; the exit code is 1 when a check is an
  error. With `--json` it prints the `wt.doctor.v1` document whatever the
  result, and exits 1 on an error without a `wt.error.v1`. It never writes.
- `detect` in `[agents.<name>]`: an argument list, not a template, that
  `wt doctor` runs with the agent's `env` and that must exit 0 within 10
  seconds; the first line it prints is shown. The presets have
  `detect = ["<agent>", "--version"]`.
- Aliases: a table `[aliases]` in the user file, `name = "command line"`.
  `wt <alias> [<arg>...]` runs the line as `-x` runs a command, in the
  current directory, and exits with its exit code. The line is a template
  with the variables of the hooks of every event of the current worktree
  and `{args}`, the arguments, each quoted as one argument (appended when
  the line has no `{args}`). A repository's `.wt.toml` cannot set aliases.
- External commands: `wt <x> [<arg>...]` runs the program `wt-<x>` on the
  `PATH` with the arguments as they are, and exits with its exit code. A
  command of `wt` always wins over an alias, and an alias over a `wt-<x>`;
  `wt-launch-<x>` plugins are not commands. Neither moves the shell.
  Before the name, `--dry-run` prints the line that would run, `--json` is
  a usage error and `--no-color` sets `NO_COLOR=1`.
- `wt help <name>` says what an alias or an external command runs, and
  completions offer both.
- `wt doctor` has the sections `aliases` and `external`, which warn about an
  alias or a `wt-<x>` that a command of `wt`, or an alias, hides.
- The template filters `hash_port` (a port from 10000 to 19999, the 32-bit
  FNV-1a hash of the text modulo 10000 plus 10000) and `codename(n)` (`n`
  words, 2 by default, from two lists of 256 words), the same on every OS,
  in every template. A filter may take an integer argument in parentheses.

### Changed

- `wt create` writes the record of the new worktree (`created`,
  `last_used`, with `--agent` the `agent` and with `--profile` the
  `profile`) before `post-create`. Its output
  does not change.
- `wt cd` records the use of its destination worktree in `last_used`. Its
  output does not change, and a record it cannot write is a warning.

## [0.4.0] — 2026-12-01

### Added

- `wt step commit|squash|rebase|push [<target>]` runs one step of
  `wt merge` on the current worktree, and nothing else: `commit` commits
  every pending change (modified and untracked files, not the ignored
  ones); `squash` replaces the branch's commits that the target does not
  contain, and the pending changes, by one commit on their merge base;
  `rebase` rebases onto the target as `wt merge` does; `push` fast-forwards
  the local target between `pre-merge` and `post-merge`, and never runs
  `git push`. A step with nothing to do says so and exits 0. With `--json`,
  the schema `wt.step.v1`.
- The commit message of `wt step commit`, `wt step squash` and `wt merge`
  is `-m <msg>`, or what the user writes in git's own editor, which opens
  with the squashed messages for a squash. An empty message commits
  nothing (exit 1); without a terminal, or with `--json`, `-m` is needed
  (exit 2). When a commit fails or is interrupted, the branch and the index
  are left as they were. The repository's own git hooks run.
- `wt merge --squash`, which squashes the branch before rebasing, `-m`, and
  `--no-commit`, which keeps the M3 behavior: pending changes block the
  merge with exit 5. `wt.merge.v1` gains `committed` and `squashed`.
- The hook events `pre-commit`, which blocks and runs before the message is
  asked for, and `post-commit`, which runs in the background, in the main
  worktree when `wt merge` removes the worktree, with the keys
  `hooks.pre-commit` and `hooks.post-commit`.
- `wt list` shows the state of every worktree, read in parallel and never
  from the network: `CHANGES` (`+` staged, `~` modified, `?` untracked, `!`
  conflicted), `BASE` (`↑` ahead and `↓` behind the base), `UPSTREAM` (`⇡`
  and `⇣`, or `gone`), `AGE` of the last commit, and in `STATE` the
  operation stopped (`rebasing`, `merging`, `cherry-picking`, `reverting`)
  and `merged` or `integrated`, for a branch whose changes are in the base
  through other commits, as after a squash merge. `--all-repos` has the
  same columns, each worktree compared with its own repository's base.
- `wt list --full` adds `DIFF`, the lines the branch adds and deletes
  compared with the base, and `SUBJECT`, the subject of the last commit.
- `wt.list.v1` gains `changes`, `base`, `upstream`, `last_commit`,
  `operation`, `integration` and, with `--full`, `diff`.
- `wt mark <target> [<text>] [--clear]` sets, prints or clears a worktree's
  marker, a line of free text such as `🤖 refactor`, and
  `wt var <target> [<key>[=<value>]...] [--unset <key>]` lists, prints,
  sets and unsets its `key=value` variables. Both keep the state per
  worktree, in `<git-common-dir>/wt/sessions/<id>/session.toml` (schema
  `wt.session.v1`), never inside the worktree, and keep the keys a newer
  `wt` writes there. With `--json`, the schemas `wt.mark.v1` and
  `wt.var.v1`.
- `wt list` shows the marker in a `MARK` column after `BRANCH`, measuring
  emoji as two columns, and `wt.list.v1` gains `marker` and `vars`.
- Hook commands can use `{marker}` and `{var.<key>}`, the state of the
  worktree of their event when the command started.
- `wt cd` without a target, in a terminal, opens a picker over the rows of
  `wt list`, with the markers and the marker of each worktree at once and
  the state columns filled in as they are read. Typing filters the rows:
  each word must appear, ignoring case, in `REPO`, `NAME`, `BRANCH` or
  `MARK`. Up and Down (or Ctrl-P and Ctrl-N), PgUp and PgDn move, Enter
  jumps as `wt cd <target>` would, hooks and `--dry-run` included, and Esc
  or Ctrl-C leave the shell where it was with exit code 130.
- `wt cd --all-repos` opens the picker over the rows of
  `wt list --all-repos`, which it also shows outside any repository when
  `repos_root` is set.
- `wt statusline` prints one line with the state of the current worktree,
  for a shell prompt or Claude Code's status line: the branch, the marker,
  the changes, the commits ahead and behind the base and the upstream
  (left out when even), and the state, as `wt list` shows them.
  `--format` takes a template with `{repo}`, `{name}`, `{branch}`,
  `{head}`, `{path}`, `{marker}`, `{var.<key>}`, `{changes}`, `{base}`,
  `{base_counts}`, `{upstream}`, `{upstream_counts}`, `{age}`, `{state}`
  and `{subject}`, and collapses the spaces an empty variable leaves.
  The git reads run in parallel within `--timeout` (500ms by default);
  what is not read in time is left out and the line ends with `…`.
  Outside a repository the line is empty, and it never writes warnings or
  color. With `--json`, the schema `wt.statusline.v1`.

### Changed

- `wt merge` commits the pending changes of the worktree, between
  `pre-commit` and `post-commit`, instead of stopping with exit 5.
  `--no-commit` stops as before.
- `wt remove` deletes a branch integrated into the base, such as one
  squash-merged on a forge, without `-D`; it kept it before. Telling needs
  git 2.38: with an older git, `wt` warns and such a branch is kept.
- `wt remove`, and `wt merge` when it removes the worktree, archive the
  worktree's marker and variables in `<git-common-dir>/wt/archive/`.
  `wt prune` archives those of the worktrees it prunes and of worktrees
  removed with git, and `wt create` those an earlier worktree with the same
  id left, so a new worktree starts without state.
- `wt cd` without a target is no longer a usage error in a terminal: it
  opens the picker. Without a terminal, or with `--json`, it still exits
  with 2.

## [0.3.0] — 2026-11-28

### Added

- Hooks: a `[hooks]` table in the user configuration file sets, for each of
  the events `pre-create`, `post-create`, `pre-cd`, `post-cd`, `pre-remove`
  and `post-remove`, a list of commands that run in order, with `sh -c` on
  macOS and Linux and `cmd.exe` on Windows, as `-x`; the first that fails
  stops the rest. Each event is fired only by its command: `wt create`,
  `wt cd` or `wt remove`. The keys `hooks.<event>` have no
  environment variable, and `wt config get` prints one command per line.
- `pre-create`, `post-create`, `pre-cd` and `pre-remove` block: `wt` waits
  for them, writes `==> <event>  <command>` before each command, and sends
  their output to stderr, so that stdout stays `wt`'s own. `post-create`
  runs in the new worktree before the shell moves and before `-x`, so that
  `-x` starts in a tree that is ready.
- `post-cd` and `post-remove` run in the background, detached from the
  terminal: they outlive `wt`, Ctrl-C and closing the terminal, on every OS.
  `wt` prints where their log is, `<git common dir>/wt/logs/<name>/<event>.log`,
  which has a header, the output and the exit code of each command, and is
  replaced on every run. Their outcome never changes `wt`'s exit code.
- Hook commands are templates with `{repo}`, `{repo_parent}`, `{repo_path}`,
  `{name}` (the worktree's NAME, as in `wt list`), `{branch}`, `{path}`, and
  `{base}` in the events of `wt create`. Values are inserted as they are;
  the quotes are the user's to write. An invalid template is invalid
  configuration, exit 1.
- `--no-hooks` on `wt create`, `wt cd` and `wt remove` runs no hook.
- A blocking hook that fails ends the command with exit 7, a code that was
  reserved: a `pre-*` leaves nothing done, and a failed `post-create` leaves
  the worktree created and moves the shell into it, but does not run `-x`.
  Ctrl-C while a blocking hook runs reaches the hook; once it ends, `wt`
  stops the operation the same way and exits with 130.
- `--dry-run` prints `would run <event> hook: <command>`, or `would run
  <event> hook in the background: <command>`, with the commands rendered,
  in the order they would run. With `--json`, blocking hooks write to their
  log instead of stderr, and a failed one is a `wt.error.v1` with code 7 or
  130 whose hints name the log.
- Repository hooks: a repository's `.wt.toml` may have a `[hooks]` table,
  with the user's events and form. Its commands run after the user's of the
  same event, never instead of them, and only once approved. An approval is
  the repository (its main worktree's path), the event and the SHA-256 of
  the command as written; changing the command asks for it again. Approvals
  live in `approvals.toml`, next to the user configuration file.
- `wt create`, `wt cd` and `wt remove` exit with 8, a code that was
  reserved, before doing anything, when an event they would fire has a
  repository command that is not approved, also under `--dry-run`. The hints
  give the command that approves it and `--no-hooks`.
- `wt hook list [--json]` shows every hook command that would run in the
  current repository, with its source and, for the repository's, whether it
  is approved (`wt.hook.list.v1`). `wt hook approve [<event>...]` approves
  the ones that are not, with `--dry-run` and `--json`
  (`wt.hook.approve.v1`).
- `wt config path` shows `approvals.toml`; `wt.config.path.v1` gains the
  field `approvals`.
- `wt sync [<name>...] [--all] [--base <ref>] [--no-fetch]` rebases
  worktrees onto their base: the current one, the ones named (as `wt remove`
  takes them, other repositories included), or with `--all` every linked
  worktree of the current repository. The base is `--base`, otherwise the
  repository's `default_base` or default branch; a base on a remote is
  fetched once per repository. It never stashes: a worktree with changes to
  tracked files, a detached HEAD, an operation in progress or no directory
  is skipped. A rebase that stops on a conflict is aborted, leaving the
  worktree as it was, and the next one goes on. One line per worktree, a
  summary on stderr, and exit 1 (a rebase failed), 6 (a conflict) or 5 (a
  worktree skipped) when not every worktree was synced. With `--json`, the
  schema `wt.sync.v1`.
- `wt merge [<target>] [--no-rebase] [--no-remove] [--no-hooks]` closes the
  current worktree: it checks that the worktree has no modified or untracked
  files and that the hooks that would run are approved, rebases the branch
  onto the target (a local branch; by default the repository's base without
  its remote, so `origin/main` gives `main`), runs `pre-merge`,
  fast-forwards the target, updating the worktree that has it checked out,
  removes the worktree and its branch as `wt remove` does, and runs
  `post-merge`. It stops at the first step that fails: a conflict aborts the
  rebase (exit 6), a failed `pre-merge` leaves the target where it was
  (exit 7). It never fetches, pushes or creates a merge commit. With
  `--json`, the schema `wt.merge.v1`.
- The hook events `pre-merge`, which blocks and runs in the worktree, and
  `post-merge`, which runs in the background in the main worktree, with the
  keys `hooks.pre-merge` and `hooks.post-merge` and the variable `{target}`,
  only in those two events.

### Changed

- In every template, `worktree_path` included, `{{` is a literal `{` and
  `}}` a literal `}`, as in `awk '{{print $1}}'`. Both were errors before,
  so no valid template changes meaning.
- `wt create` prints its `created worktree` line after `post-create`, and
  after writing the directive: when either fails, stdout stays empty.
- A `[hooks]` table in `.wt.toml` is no longer ignored with a warning: until
  its commands are approved, `wt create`, `wt cd` and `wt remove` fail with
  exit 8. `wt config get` and `wt config list` still show only the user's
  hooks.

## [0.2.0] — 2026-10-19

### Added

- `wt repos`: lists the repositories found under the roots in `repos_root`,
  ordered by name ignoring case, with `@` on the repository of the working
  directory; `--json` uses `wt.repos.v1`. A linked worktree is never a
  repository; one with the `.bare` layout or a separate git directory is. A
  root that does not exist is a warning, not an error.
- Configuration keys `repos_root`, a list of roots that are absolute or start
  with `~`, and `repos_depth`, how many levels below each root to search (1 to
  3, default 1), with the environment variables `WT_REPOS_ROOT` (split at `:`,
  or at `;` on Windows) and `WT_REPOS_DEPTH`. `wt config get` prints a list
  one element per line, and `wt config list` as a TOML array.
- `wt cd <name>` jumps to a repository under the roots from any directory,
  when the current repository has no worktree or branch with that name: by
  exact name, then ignoring letter case, then by a unique prefix ignoring case
  (`wt cd trend` → `TrendFisher`). A name that matches more than one
  repository is exit 4, with a hint per candidate.
- Completions of `wt cd` offer the names of the repositories under the roots,
  also outside a repository.
- The qualified form `<repo>:<name>` names the worktree `<name>` of the
  repository `<repo>` from anywhere, in `wt cd`, `wt path`, `wt remove`,
  `wt lock`, `wt unlock` and `wt create`. `<repo>` matches as in `wt cd
  <repo>`, or, with a `/` (also `\` on Windows), as the end of the
  repository's path, which tells repositories with the same name apart
  (`GIT/api:feat`). `api:` is the repository itself, and `api:^` its main
  worktree. Hints and completions name such repositories by the shortest
  path suffix that is unique.
- `wt cd <name>` also reaches the linked worktrees of the other repositories
  under the roots, by name and then by branch, when neither the current
  repository nor a repository name matched. A name found in more than one
  repository is exit 4, with a hint per candidate in its qualified form.
- `wt path <target>` prints the path `wt cd <target>` would move to, without
  the shell integration; `--json` uses `wt.path.v1`.
- `wt remove`, `wt lock` and `wt unlock` resolve a name in the current
  repository and then among the linked worktrees of the other repositories,
  also outside a repository; `wt create <repo>:<name>` creates the worktree
  in that repository, with its branches, remotes and default branch.
- `wt list --all-repos` lists the worktrees of every repository under the
  roots in one table with a `REPO` column; with `--json`, each element of
  `wt.list.v1` adds `repo` and `repo_path`, and the document an `unreadable`
  array. A repository git cannot read is skipped with a warning.
- Completions of `wt cd`, `wt path`, `wt remove`, `wt lock` and `wt unlock`
  offer the worktrees of every repository under the roots, and `<repo>:` the
  worktrees of that repository; each candidate carries a description of where
  it comes from. `wt create` offers `<repo>:` for `<name>`, and `--base` the
  branches of the repository it names.
- `wt each [--all-repos] [--] <cmd>...` runs a command in every worktree of
  the current repository, main worktree included, or with `--all-repos` in
  every worktree `wt list --all-repos` lists, in that order: one at a time,
  in the root of each worktree, with the terminal. The command starts at the
  first word that is not a flag of `wt`, so `--` is optional, and every word
  after it is the command's (`wt each npm test --json`). A single word is
  the command line as written, run by `sh -c` or `cmd.exe` as `-x` is
  (`wt each 'npm ci && npm test'`); several words reach the program each one
  whole (`wt each git commit -m "fix bug"`). Before each command, a line
  `==> <worktree>  <path>` names the worktree as `wt cd` takes it. When a
  command fails, the next one still runs, and at the end a summary lists the
  failed ones and `wt each` exits with 1. A bare repository is skipped, and
  so is, with a warning, a worktree whose directory does not exist.
  `--dry-run` prints `would run <line> in <path>` for each worktree. Ctrl-C
  reaches the running command; once it ends, `wt each` runs no other and
  exits with 130, a new exit code that means the same on every OS.

### Changed

- When `wt cd <name>` finds nothing, its message says whether it looked for a
  worktree, a repository or both; outside a repository with no roots
  configured, a hint suggests setting `repos_root`.
- With roots configured, `wt cd <name>` that finds nothing outside a
  repository says `no worktree or repository named "<name>"`, and its hints
  name `wt list --all-repos` and `wt repos`. The hints of an exit 4 among
  repositories now give each candidate's qualified form with its path.
- Outside a repository with roots configured, `wt list` and `wt create
  <name>` add a hint that names `wt list --all-repos` and `<repo>:<name>`.
- When a command operates on a worktree of another repository, the
  repository layer of the configuration is that repository's `.wt.toml`, in
  its main worktree, not the working directory's: `wt remove api:feat` judges
  whether the branch is merged with `api`'s `default_base`.
- In PowerShell, a `--` without quotes never reaches `wt`: PowerShell drops
  it before the function gets its arguments, so `wt config get -- --x` reads
  `--x` as a flag. `'--'`, in quotes, does reach it, and no command of `wt`
  needs a `--`.

### Removed

- A worktree or repository whose name contains `:` is no longer reached by
  its bare name, which is now a qualified target; a worktree is still reached
  as `<repo>:<name>`. Only macOS and Linux allow `:` in a directory name.

## [0.1.0] — 2026-10-07

v1 is a from-scratch rewrite in Go, with macOS and Windows as first-class
platforms. No code is ported from v0.9. See
[docs/decisions/0001-de-cero-en-go.md](docs/decisions/0001-de-cero-en-go.md).
It ships as `0.x` pre-releases until M5 closes with `1.0.0`.

### Added

- Project bootstrap: Go module, package layout, CI matrix on macOS, Windows and
  Linux, plus cross-compilation checks for all release targets.
- [`docs/design/product.md`](docs/design/product.md) — the full product design:
  CLI contract, config schema, the 23 capabilities and the M1–M6 execution order.
- OpenSpec project context and per-artifact rules, including the rule that specs
  stay language-agnostic.
- Release pipeline: every merged change publishes a GitHub pre-release with
  binaries for macOS, Windows and Linux, plus `checksums.txt`.
- `wt list`: one table with every worktree of the current repository, current
  (`@`) and main (`^`) marks and a `STATE` column; `--json` uses `wt.list.v1`.
- `wt config path|list|get`: layered configuration (defaults < user file <
  `.wt.toml` < `WT_*`), with an allowlist for the repository file.
- The CLI contract: documented exit codes 0–8, strict validation of commands
  and flags, `wt:`/`hint:` errors or `wt.error.v1` with `--json`, and the
  global flags `--json`, `--dry-run`, `-C` and `--no-color`.
- `wt version`, which works even when the configuration is broken.
- `wt cd <target>`: moves the shell to a worktree of the current repository by
  name or branch, to the main worktree (`^`), to the root of the current one
  (`@`), or back to the previous directory (`-`); `--json` uses `wt.cd.v1`.
- `wt shell init zsh|bash|fish|pwsh`: prints the `wt` shell function that runs
  `git-wt` and moves the shell; `--json` uses `wt.shell.init.v1`. In
  PowerShell on Windows the function hides `wt.exe` (Windows Terminal).
- Completions in the four shells for commands, flags, worktree names in
  `wt cd` and shell names in `wt shell init`.
- The protocol between the function and the binary: the environment
  variables `WT_DIRECTIVE_CD_FILE` and `WT_PREVIOUS_DIR`, which `wt` does not
  pass to the processes it starts.
- `wt create <name>`: creates a worktree of the current repository on a new
  branch, at the path `worktree_path` dictates, and moves the shell into it.
  The branch is `branch_prefix` followed by `<name>`, or `-b <branch>`; it
  starts at `--base`, `default_base` or the repository's default branch, and
  has no upstream. A branch or a path that already exists is exit 5. Shell
  completion offers branches for `--base`; `--json` uses `wt.create.v1`, also
  with `--dry-run`.
- `wt create -x <cmd>` runs a command in the new worktree, in the foreground,
  with `sh -c` on macOS and Linux and `cmd.exe` on Windows, and exits with its
  exit code. `--cd` and `--no-cd` override `create_cd` for one run.
- Path templates: `{repo}`, `{repo_parent}`, `{repo_path}`, `{name}` and
  `{branch}`, with the filters `sanitize` (the same valid directory name on
  every OS) and `lower`. An invalid template in `worktree_path` is invalid
  configuration (exit 1).
- Configuration keys `branch_prefix`, `fetch_before_create` (fetch the
  remote of a `<remote>/<branch>` base before creating) and `create_cd`, which
  `.wt.toml` may not set. Boolean keys read `true`, `false`, `1` or `0` from
  `WT_*`.
- `wt remove <target>`: removes a worktree of the current repository, resolved
  as in `wt cd`, and deletes its branch when it is merged: when its tip is in
  the base (`default_base` or the default branch) or in its upstream, judged
  without fetching; a squash merge does not count. `--keep-branch` keeps the
  branch, `-D` (`--force-delete-branch`) deletes it even if not merged, and
  `-f` (`--force`) removes a worktree with modified or untracked files; `-f`
  never deletes an unmerged branch. A locked worktree, one that contains
  another worktree, or one with uncommitted work (without `-f`) is exit 5;
  the main worktree is exit 2. Ignored files are deleted with the worktree.
  Removed from inside, the shell ends in the main worktree. Coming from
  v0.9: the merged branch is deleted by default (it needed `--delete-branch`)
  and `-D` replaces `--force-branch`.
- `wt lock <target> [<reason>]` and `wt unlock <target>`, and `wt prune`,
  which forgets the worktrees whose directory is gone and never deletes
  branches.
- JSON schemas `wt.remove.v1`, `wt.lock.v1`, `wt.unlock.v1` and
  `wt.prune.v1`, the same with `--dry-run`.
- Completions for the `<target>` of `wt remove` and `wt lock` (worktrees that
  are neither main nor locked) and of `wt unlock` (locked worktrees).

### Changed

- `main` covers the minimum cycle of M1: create, move to and remove
  worktrees.
- The default `worktree_path` is `{repo_parent}/{repo}.worktrees/{name|sanitize}`
  (it was `{branch|sanitize}`), so that `wt cd <name>` finds what `wt create`
  made whatever `-b` or `branch_prefix` chose. The key is now validated as a
  template.
- Exit codes: once a command given with `-x` starts, its exit code replaces
  `wt`'s own, unchanged.

### Fixed

- `wt version` reports the module version when installed with
  `go install …@vX.Y.Z`, instead of `0.0.0-dev`.

---

## PowerShell 0.9.0 — 2026-09-21

Last PowerShell release. Windows only, PowerShell 5.1+. Retired: the Go
rewrite replaces it, and its tag no longer exists. Its commits remain in the
history of `main`. The changelog for that line is at
[docs/historial/CHANGELOG-v0.9.md](docs/historial/CHANGELOG-v0.9.md).
