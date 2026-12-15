<div align="center">

<h1>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/logo-dark.svg">
    <img src="docs/assets/logo-light.svg" alt="wt · Worktree Manager" height="96">
  </picture>
</h1>

**Git worktrees across every repository you work on, from one terminal.**

Jump to any worktree by name, see all of them in one table, run a command in
every one, and clean up when you are done. Built for running several AI agents
in parallel without losing track of where each one lives.

[![CI](https://github.com/jMautone/worktree-manager/actions/workflows/ci.yml/badge.svg)](https://github.com/jMautone/worktree-manager/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/jMautone/worktree-manager?include_prereleases&sort=semver)](https://github.com/jMautone/worktree-manager/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
![macOS | Windows | Linux](https://img.shields.io/badge/platforms-macOS%20%7C%20Windows%20%7C%20Linux-lightgrey)

![wt demo](docs/assets/demo.gif)

</div>

---

## Why wt

Most worktree tools assume you are already inside the right repository. `wt`
doesn't. It finds your repositories under the folders you point it at,
resolves a name across all of them, and tells you when a name is ambiguous
instead of guessing.

> You have 10 repositories and 3 AI agents working in parallel, in different
> worktrees spread across them. You want to jump to any of them by name, see
> the state of all of them in one table, run a command across them, and close
> a worktree with a single command.

That is the workflow `wt` is built for.

## Features

- 🌳 **One command per step of a worktree's life.** `wt create` makes the
  worktree on a new branch and leaves you standing in it. `wt remove` deletes
  it, and its branch only when it is merged.
- 🧭 **Jump anywhere by name.** `wt cd auth-fix` finds the worktree in the
  current repository, a repository under your roots, or a worktree of
  another repository. `wt cd trend` reaches `TrendFisher` by unique prefix.
  `wt cd -` goes back, `wt cd ^` goes to the main worktree. `wt cd` alone
  opens a picker over the rows of `wt list`: type to filter, Enter to jump.
- 🗂️ **Multi-repo by design.** `wt list --all-repos` shows every worktree of
  every repository in one table. `api:feat` names a worktree of another
  repository from anywhere, in every command.
- 🔁 **Batch execution.** `wt each --all-repos npm test` runs a command in
  every worktree, one after the other, and sums up what failed.
- 🤖 **Agents run in the foreground.** `wt create fix-login -a` creates the
  worktree and starts your default agent in it, in your terminal, with its
  exit code passed through. Agents are configuration: `claude`, `codex`,
  `copilot`, `gemini` and `opencode` come as presets, and `-x <cmd>` runs any
  other command.
- ⏯️ **Resume where you left off.** `wt resume auth-fix` moves you into the
  worktree, prints what state it was left in (changes, base, last commit,
  marker) and resumes its agent's conversation. `wt resume` alone picks among
  the sessions you used most recently.
- 📟 **One board for every session.** `wt dash` shows each session with
  what its agent is doing, its loose end and its next step, refreshes on its
  own, and lets you resume, launch, note or close the highlighted one with a
  key.
- 🎛️ **Profiles.** `wt create fix-login --profile bugfix` opens the session
  in the terminal, editor and agent the profile names, and `wt resume`
  opens it there again. Without a flag or a profile, nothing opens outside
  your terminal.
- 🩺 **A doctor that knows your setup.** `wt doctor` checks git, the shell
  integration and everything your configuration uses: agents, terminals,
  editors, profiles, and the current repository's unapproved hooks and
  leftover records. It never checks what you do not use.
- 🧱 **Extend it without forking it.** `[aliases]` turns your own command
  lines into `wt` commands, with the worktree's values (`wt dev` can start a
  dev server on `{branch|hash_port}`, a port of its own per branch), and any
  `wt-<x>` program on your `PATH` runs as `wt <x>`, as git does.
- 🪝 **Hooks.** Copy `.env`, install dependencies or tear down a database
  around `create`, `cd` and `remove`. Slow cleanup runs in the background,
  with a log.
- 🛡️ **Safe by default.** Nothing with uncommitted changes is removed without
  `-f`, unmerged branches survive without `-D`, and `--dry-run` shows what
  would happen without touching anything.
- 🧩 **Scriptable.** Versioned `--json` output, documented exit codes
  (`4` means "that name is ambiguous") and `wt path` for scripts.
- 💻 **Every shell, every OS.** zsh, bash, fish and PowerShell 7 on macOS,
  Windows and Linux, with completions that know your worktrees and
  repositories.

## Quick start

```sh
# 1. Install the binary (see Installing below), then hook it into your shell:
echo 'eval "$(git-wt shell init zsh)"' >> ~/.zshrc && exec zsh

# 2. Tell wt where your repositories live:
export WT_REPOS_ROOT=~/code

# 3. Go.
wt create auth-fix            # new worktree + branch, and you are in it
wt create rate-limit -a       # same, and start your agent there
wt resume rate-limit          # tomorrow: jump back and resume that agent
wt cd web                     # jump to another repository
wt list --all-repos           # every worktree, every repository
wt remove api:auth-fix        # done: worktree gone, merged branch deleted
```

## Usage

### See everything at once

```console
$ wt list --all-repos
   REPO  NAME        BRANCH      CHANGES  BASE   UPSTREAM  HEAD     AGE  STATE       PATH
^  api   api         main                 =      =         bdf20cc  2h               ~/code/api
   api   auth-fix    auth-fix    ~2 ?1    ↑3     ⇡1        9c1e4a7  15m              ~/code/api.worktrees/auth-fix
   api   rate-limit  rate-limit           ↑2 ↓4  gone      51d0b3e  3d   integrated  ~/code/api.worktrees/rate-limit
^  web   web         main                 =      =         e7a9f02  1d               ~/code/web
   web   dark-mode   dark-mode   +1       ↑5 ↓1            3f8b2c1  4h   rebasing    ~/code/web.worktrees/dark-mode
```

`^` marks the main worktree and `@` the one you are in. `CHANGES` counts
uncommitted files (`+` staged, `~` modified, `?` untracked, `!` conflicted),
`BASE` the commits ahead of and behind the base, and `UPSTREAM` the same
against the upstream. `integrated` means the branch's changes are already in
the base, as after a squash merge on a forge, so `wt remove` deletes it.
`wt list` never fetches; `--full` adds the diff against the base and the
last commit's subject.

### Run something everywhere

```console
$ wt each --all-repos git branch --show-current
==> api:^  ~/code/api
main
==> api:auth-fix  ~/code/api.worktrees/auth-fix
auth-fix
==> web:dark-mode  ~/code/web.worktrees/dark-mode
dark-mode
```

A single quoted word runs as a shell line (`wt each 'npm ci && npm test'`);
several words reach the program as you typed them.

### Resume a session

Every worktree is a session: `wt` records its agent and when you last used
it. `wt create feat -a` starts your agent and records it; the next day,
`wt resume feat` takes you back:

```console
$ wt resume feat
feat
path      /home/me/code/api.worktrees/feat
branch    feat
changes   ~2 ?1
base      main ↑3
commit    15h add the rate limiter
marker    tests for the 429 path
next      cover the Retry-After header
agent     claude
```

and then runs the agent's `resume` (`claude --continue`), in your terminal.
`wt resume` alone opens the picker with the sessions used most recently
first. `--agent[=<name>]` gives a session an agent, or another one, `--fresh`
starts a new conversation and `--no-agent` only jumps and prints the brief.
`wt session show feat` prints the whole record, and `--json` the
`wt.session.v1` document.

A session can also keep what it is for. `wt session edit feat` opens its
`context.md` in git's editor, with four headings: `## Goal`,
`## Decisions`, `## Next step` and `## Links`; the first line of the next
step is the brief's `next`. `wt session note feat "429 test written"` adds a
line to its `journal.md`, and `wt session note feat` prints it. Both live
with the record and are archived with it. The agent finds them too:
`WT_SESSION`, `WT_SESSION_DIR` and `WT_CONTEXT_FILE` are in its environment,
`{context_file}` is a template variable, and the `claude` preset adds the
context to Claude Code's system prompt when the session has one.

### See which agent waits for you

`wt agent install claude` (or `codex`, `copilot`, `gemini`, `opencode`) adds
hooks to the agent's own user configuration, so that the marker of its
session says what it is doing: 🤖 while it works, 💬 once it finishes its
turn and waits for you, and nothing after it closes. `wt list`,
`wt statusline` and the brief show it, and `--json` adds `agent_state` with
words (`working`, `waiting`):

```console
$ wt list
NAME        BRANCH      MARK  CHANGES  BASE  ...
feat        feat        💬    ~2       ↑3
rate-limit  rate-limit  🤖    +1       ↑1
```

The hooks run `git-wt agent hook`, by name, so `git-wt` has to be on the
agent's `PATH`; `wt doctor` checks it. A marker you set with `wt mark` is
never touched. Codex runs new hooks only after you approve them with
`/hooks`. `wt agent uninstall claude` removes wt's entries and leaves the
rest of the file as it was.

With Claude Code, closing a session leaves a mark when something stays
open: ⏸️ when its last message promised more ("queda pendiente…", "next
step would be…", a `TODO`), 💬 when it asked you something, and ✂️ when the
turn was cut by an API error or by closing it halfway. `wt list --full` and
the brief show the phrase, `{loose_end}` holds it for `wt statusline
--format` and the hooks, and `--json` adds `agent_state.loose_end`
(`pending`, `question`, `interrupted`). Only the end of the last message is
read, code left out; nothing leaves your machine. The mark goes when the
agent works again in that worktree, or with `wt mark`.

```console
$ wt list --full
NAME   BRANCH  MARK                                          CHANGES  ...
auth   auth    ⏸️ "Queda pendiente el test de expiración d…"  ~1
notes  notes   💬 "¿Borro las notas viejas o las archivo?"
```

### Watch every session from one board

`wt dash` fills the terminal with one row per session of the current
repository (`--all-repos`: of every repository under your roots), most
recently used first: what its agent is doing, its marker and loose end, the
first line of its next step, its last use, and the changes, base and state
of `wt list`. It reads the records again every 2 seconds and git every 10,
never the remote; `r` reads everything now.

```console
$ wt dash
wt dash                                                               3
     NAME   AGENT            MARK                        NEXT                   USED  CHANGES  BASE
>    auth   claude waiting   ⏸️ "Queda pendiente el te…"  Write the expiry test  3m    ~1       ↑2
     notes  codex working    🤖                                                 12m            ↑1
  ^  api                                                                        2d             =
enter resume  l launch  n note  x close  / filter  r refresh  q quit
```

| Key | Does |
|---|---|
| `Enter` | Close the board and do what `wt resume <session>` does |
| `l` | Pick a terminal (the profile's comes first) and launch the session there, as `--in`; the board stays open and the profile's editor does not open |
| `n` | Add a line to the session's journal, as `wt session note` |
| `x` | Remove the worktree, as `wt remove`, after `y`: never forced, and never the worktree `wt dash` runs in |
| `/` | Filter the rows, as the picker of `wt cd` does |
| `r` | Read everything again now |
| `q`, `Esc` | Leave; `Ctrl-C` leaves with exit code 130 |

The AGENT column says `working` or `waiting` from the hooks of
`wt agent install`, `running` while an agent that wt started runs there
without them, and `stopped` when that process is gone, as when its terminal
was closed. wt knows the last two from `run.toml`, a file it keeps next to
the session's record while the agent runs: the agent, the pid of the shell
that runs it and when it started. It is a hint, not a lock: nothing waits
on it, and a stale one only reads `stopped`. `wt list --json` and
`wt session show --json` carry it as `run`.

The hooks of `l` and `x` write their output to their logs, as with
`--json`, so the board stays clean; a hook that fails names its log in the
status line. With `--dry-run`, every action says what it would do.

### Let an agent read and note its sessions (MCP)

`wt mcp serve` is an MCP server over stdin and stdout. An agent that
registers it can see your sessions and keep their memory itself, with the
same JSON documents as `--json`. Register it once, for every project:

```sh
claude mcp add --scope user wt -- git-wt mcp serve
codex mcp add wt -- git-wt mcp serve
copilot mcp add wt -- git-wt mcp serve
gemini mcp add --scope user wt git-wt mcp serve
opencode mcp add wt --global -- git-wt mcp serve
```

The tools come in three groups. `read` has `list_repos`, `list_sessions`,
`get_session`, `resume_session` (the brief and the command lines that
resume a session, without moving anything), `list_profiles`, `list_agents`
and `list_launchers`. `sessions` writes only in one session's memory:
`append_session_note`, `set_session_status` (a marker whose source is
`mcp`, which the agent's hooks leave alone) and `update_session_context`
(one section of `context.md`). With `read`, each session's context, journal
and hook logs are resources at `wt://session/{repo}/{name}/...`, and the
prompt `handoff` hands a session to the agent: its brief, its context and
its last 20 notes. `read` and `sessions` are on by default; keep only the
reading ones with `tools = ["read"]`.

`orchestration` is off until you turn it on. It lets a lead agent spread
work across sessions: `create_worktree`, `create_session` (a worktree and a
new terminal with an agent and its task), `launch_session` (an existing
session, in a new terminal), `sync_worktrees` and `close_session`. Each does
what its command does with `--json`, hooks and their approvals included;
they take names from your config, never a command line, open a terminal and
never an editor, and `close_session` removes only with `confirm: true`,
never forced, and never the worktree the server runs in.

```toml
[mcp]
tools = ["read", "sessions", "orchestration"]   # or WT_MCP_TOOLS=read,sessions,orchestration
```

wt never edits an agent's configuration to register the server.

### Open a session elsewhere

`--in <launcher>` opens a session in another terminal, which prints the
brief, runs the agent and leaves you a shell in the worktree; your own shell
stays where it is. `--editor=<launcher>` also opens the worktree's folder in
your editor:

```sh
wt create feat --in warp --agent=claude   # a new Warp tab, with Claude Code in it
wt resume feat --editor=code              # resume here, and open VS Code too
wt create feat --in warp --agent=claude --prompt="add the 429 test"
```

`--prompt=<task>` starts the agent with a task, in a new conversation, here
or in the other terminal; each agent's `prompt` arguments say how it takes
one, and every preset sets them.

wt ships the terminals `terminal` (macOS), `warp` (macOS, Windows) and
`pwsh` (Windows). Anything else is a line of your config: a program with
`{argv}` where the session's command goes, or a `wt-launch-<x>` plugin that
reads a JSON document. Nothing opens without the flag or a profile.

```toml
[launchers.code]
command = ["code", "{path}"]

[launchers.kitty]
command = ["kitty", "--directory", "{path}", "--title", "{title}", "{argv}"]
```

### Profiles

A profile names an agent, a terminal and an editor for a kind of work, so
one flag opens all three. The session remembers it, and `wt resume` opens
it the same way:

```toml
[profiles.bugfix]
agent    = "claude"
terminal = "warp"
editor   = "code"

[profiles.bugfix.hooks]
post-create = ["npm ci"]           # runs after your hooks and the repository's
```

```sh
wt create fix-login --profile bugfix   # Warp with Claude Code, and VS Code
wt resume fix-login                    # the same, again
wt resume fix-login --no-launch        # here, in this terminal
```

`default_profile = "<name>"` applies a profile to every session that does
not record one, including worktrees created before profiles. `-x`,
`--agent=<name>`, `--no-agent`, `--in` and `--editor` replace what the
profile says for one run, and `wt config list --profile bugfix` shows the
values a session of that profile gets.

### Check your setup

`wt doctor` checks what your configuration uses on this machine, and says
how to fix what is missing:

```console
$ wt doctor
git
  ok       git        git version 2.47.1
shell
  ok       function   active
config
  ok       user file  /Users/me/.config/wt/config.toml
repos_root
  ok       ~/code     /Users/me/code
agents
  ok       claude     2.1.3 (Claude Code)
launchers
  ok       warp       /Applications/Warp.app
  error    code       cannot find the program code
           hint: install code, or change launchers.code.command
profiles
  ok       bugfix     agent claude, terminal warp, editor code
repository /Users/me/code/api
  warning  hooks      1 of 2 repository hook commands not approved: post-create npm ci
           hint: see them with wt hook list
           hint: approve them with wt hook approve
  ok       worktrees  3 worktrees
  ok       sessions   2 session records

1 error, 1 warning
```

Only what is in use is checked: the default agent, the agents and
launchers you define or your profiles name, and the agents recorded in the
repository's sessions. Each agent's `detect` (for the presets,
`<agent> --version`) must exit 0 within 10 seconds. The exit code is 1 when
a check is an error, and `--json` prints the `wt.doctor.v1` document.

### Extend wt

Aliases are command lines of your user file. They run in the current
directory, with `sh -c` on macOS and Linux and `cmd.exe` on Windows, and
`wt` exits with their exit code:

```toml
[aliases]
dev = "npm run dev -- --port {branch|hash_port}"
db  = "docker run -d --name {repo}-{name|sanitize}-db -p {branch|hash_port}:5432 postgres {args}"
```

```console
$ wt dev                   # npm run dev -- --port 15681 on the branch feat
$ wt help dev
dev is an alias for: npm run dev -- --port {branch|hash_port}
```

An alias takes the variables of the hooks (`{repo}`, `{name}`, `{branch}`,
`{path}`, `{marker}`, `{var.<key>}`) and `{args}`, the arguments you type
after its name, each quoted as one argument; without `{args}` they are
appended. Any program named `wt-<x>` on your `PATH` runs as `wt <x>`, with
your arguments as they are. A command of `wt` always wins over an alias,
and an alias over a `wt-<x>`; `wt doctor` warns about the ones that never
run. Completions offer both.

The filters `hash_port` (a port from 10000 to 19999) and `codename(n)` (a
name of `n` words, like `pink-gorilla`) work in every template: hooks,
`worktree_path`, agents, launchers and aliases. They give the same result
on every OS.

### Commands

| Command | What it does |
|---|---|
| `wt create <name> [-b <branch>] [--base <ref>] [-x <cmd>\|--agent[=<name>]\|--no-agent] [--prompt=<task>] [--in <launcher>] [--editor=<launcher>] [--profile <name>] [--no-launch]` | Create a worktree on a new branch and move into it; optionally start an agent there, or in another terminal |
| `wt cd [<name>\|<repo>\|<repo>:<name>\|-\|^\|@] [--all-repos]` | Move the shell to a worktree or a repository; without a target, pick one |
| `wt resume [<target>] [--agent[=<name>]] [--fresh] [--no-agent] [--prompt=<task>] [--in <launcher>] [--editor=<launcher>] [--profile <name>] [--no-launch]` | Move the shell to a session, print its brief and resume its agent; without a target, pick one |
| `wt session show <target> [--json]` | Print a session's record: its profile, its agent, last use, variables and state |
| `wt session run <target> [--agent[=<name>]] [--fresh] [--no-agent] [--prompt-file=<path>]` | Run a session in this terminal: its brief, its agent and then your shell, as `--in` does |
| `wt session edit <target>` | Edit a session's `context.md` (goal, decisions, next step, links) in git's editor |
| `wt session note <target> [<text>]` | Add a dated line to a session's `journal.md`, or print it |
| `wt dash [--all-repos] [--no-hooks]` | Watch every session on one board and resume, launch, note or close the highlighted one |
| `wt agent install\|uninstall <agent>...` | Add or remove the hooks that show whether `claude`, `codex`, `copilot`, `gemini` or `opencode` works (🤖) or waits (💬) |
| `wt mcp serve` | Serve the sessions to an agent over MCP: tools to read them, keep their notes, marker and context, and, when turned on, create, launch, sync and close them |
| `wt list [--full] [--all-repos]` | List worktrees and their state, of this repository or of all of them |
| `wt repos` | List the repositories under your roots |
| `wt each [--all-repos] <cmd>...` | Run a command in every worktree |
| `wt sync [<name>...] [--all] [--base <ref>] [--no-fetch]` | Rebase worktrees onto their base, skipping dirty ones |
| `wt merge [<target>] [--squash] [-m <msg>] [--no-rebase] [--no-remove]` | Commit (or squash) the current worktree, rebase it, fast-forward the target to it, and remove it |
| `wt step commit\|squash\|rebase\|push [<target>]` | Run one step of `wt merge` on its own |
| `wt remove <target> [-f] [-D] [--keep-branch]` | Remove a worktree, and its branch when merged |
| `wt path <target>` | Print a worktree's path, for scripts |
| `wt lock <target> [<reason>]` / `wt unlock <target>` | Protect a worktree from removal |
| `wt prune` | Forget worktrees whose directory is gone |
| `wt mark <target> [<text>] [--clear]` | Set, print or clear a worktree's marker, shown by `wt list` |
| `wt var <target> [<key>[=<value>]...] [--unset <key>]` | List, print, set or unset a worktree's variables, for scripts and hooks |
| `wt statusline [--format <template>] [--timeout <duration>]` | Print the current worktree's state in one line, for a prompt or a status line |
| `wt config list\|get\|path [--profile <name>]` | Inspect the configuration and where each value comes from |
| `wt doctor` | Check git, the shell integration and what the configuration uses |
| `wt <alias>` / `wt <x>` | Run an alias of `[aliases]`, or the program `wt-<x>` on the `PATH` |

Every command takes `--json`, `--dry-run`, `--no-color` and `-C <dir>`.
`wt <command> --help` explains each one in detail.

## Installing

Download the archive for your platform from
[Releases](https://github.com/jMautone/worktree-manager/releases) and put
`git-wt` on your `PATH`. Builds are published for macOS (arm64, amd64),
Windows (amd64) and Linux (amd64, arm64).

With Go installed:

```sh
go install github.com/jMautone/worktree-manager/cmd/git-wt@latest
```

### Shell integration

The `wt` you type is a shell function that runs `git-wt`: a binary cannot
change the directory of the shell that started it, so `wt cd` needs the
function. Add the line for your shell to its startup file:

| Shell | File | Line |
|---|---|---|
| zsh | `~/.zshrc` | `eval "$(git-wt shell init zsh)"` |
| bash | `~/.bashrc` | `eval "$(git-wt shell init bash)"` |
| fish | `~/.config/fish/config.fish` | `git-wt shell init fish \| source` |
| PowerShell 7 | `$PROFILE` | `Invoke-Expression (& git-wt shell init pwsh \| Out-String)` |

The line also registers completions: in zsh, `compinit` must run before it;
in bash, the `bash-completion` package must be loaded before it.

Supported: zsh 5.8, bash 3.2, fish 3.3 and PowerShell 7.4, or later. On
Windows, the function hides `wt.exe` (Windows Terminal): type `wt.exe` to open
it. Because the binary is named `git-wt`, git also runs it as `git wt <cmd>`.

### Prompt and status line

`git-wt statusline` prints one line with the state of the worktree you are
in, such as `feat 🤖 refactor +1 ~2 ↑3 ↓1 ⇡1`: the branch, the marker of
`wt mark`, the uncommitted changes, the commits ahead and behind the base
and the upstream, and the state. Outside a repository it prints an empty
line. It never fetches and never takes more than its budget (`--timeout`,
500ms by default): what git did not report in time is left out, and the line
ends with `…`. `--format` takes a template, such as
`--format "{repo}:{name} {branch} {changes}"`; `git-wt statusline --help`
lists the variables.

It does not need the shell function, so call `git-wt` directly:

| Where | File | Setting |
|---|---|---|
| zsh | `~/.zshrc` | `setopt PROMPT_SUBST` and `RPROMPT='$(git-wt statusline)'` |
| bash | `~/.bashrc` | `PS1='$(git-wt statusline) \w \$ '` |
| fish | `~/.config/fish/functions/fish_right_prompt.fish` | `function fish_right_prompt; git-wt statusline; end` |
| PowerShell 7 | `$PROFILE` | `function prompt { "$(git-wt statusline) PS $PWD> " }` |
| Claude Code | `~/.claude/settings.json` | `"statusLine": {"type": "command", "command": "git-wt statusline"}` |

In PowerShell, set `[Console]::OutputEncoding = [Text.Encoding]::UTF8` in
`$PROFILE` as well, or the arrows and emoji show as other characters. The
line describes the directory the command runs in: for Claude Code, start the
session inside the worktree.

## Configuration

`wt` works with no configuration. Values come from, lowest to highest
precedence: defaults, your user file, the repository's `.wt.toml` (allowlisted
keys only), the session's profile and `WT_<KEY>` environment variables. `wt config path` shows where
the files are, and `wt config list` shows every value and its source.

```toml
repos_root    = ["~/code", "~/work"]   # where your repositories live
repos_depth   = 1                      # how deep to look under each root (1-3)
worktree_path = "{repo_parent}/{repo}.worktrees/{name|sanitize}"
branch_prefix = ""                     # e.g. "me/"
default_base  = ""                     # defaults to the repository's default branch
agent         = "claude"               # the agent of wt create -a

[agents.claude]                        # a preset: set only what you change
command = ["claude", "--model", "opus"]

[agents.aider]                         # or define your own
command = ["aider", "--no-auto-commits"]
resume  = ["aider", "--restore-chat-history"]
prompt  = ["--message", "{prompt}"]    # how it starts with a task (--prompt)

[hooks]
post-create = ['cp "{repo_path}/.env" .env', "npm ci"]
post-remove = ["docker rm -f {repo}-{name|sanitize}-db"]

[session]
archive = false                        # session.archive: delete a removed worktree's record, not archive it

[aliases]                              # wt dev, wt up ...
dev = "npm run dev -- --port {branch|hash_port}"
```

Hooks run with `sh -c` on macOS and Linux and `cmd.exe` on Windows. `pre-*`
and `post-create` block; `post-cd` and `post-remove` run in the background and
write a log. `--no-hooks` skips them for one run.

An agent's `command` and `resume` are argument lists, one element per
argument, so there is no quoting to get right; `env` adds variables to its
environment, and `context` is appended only when the session has a
`context.md`. With `wt agent install`, `resume` may also use
`{agent_state.resume_ref}`, the id of the agent's conversation, as in
`resume = ["claude", "--resume", "{agent_state.resume_ref}"]`; a session with
no id yet starts a new conversation with `command`, and `wt` says so. A
repository's `.wt.toml` cannot define agents, launchers, profiles or aliases.

A repository can share its hooks in a `[hooks]` table of its `.wt.toml`. They
run after yours, and only once you approve them: `wt hook list` shows what
would run, and `wt hook approve` approves each command for that repository and
event. If a command changes, it needs approving again.

## Principles

- **Terminal-first.** A command leaves you standing in the worktree, in the
  same terminal. Opening another terminal or an editor is always opt-in: a
  flag you pass or a profile you configure.
- **Agents run in the foreground.** `-x <cmd>` runs inside the worktree, in
  your terminal, and passes its exit code through. When a launcher opens
  another terminal, the agent runs in the foreground there.
- **Nothing is hardcoded to one tool.** Agents, terminals, editors and
  profiles are configuration, with presets you can override.
- **A repository does not run code without permission.** A repository's
  `.wt.toml` only sets allowlisted keys, and its hooks run only once you
  approve each command.
- **The contract is public.** Exit codes, versioned `--json` and `--dry-run`
  are part of the API.

## Roadmap

`wt` ships one milestone per minor version. Pre-releases of the open
milestone are on [Releases](https://github.com/jMautone/worktree-manager/releases).

| | Milestone | Version | |
|---|---|---|---|
| ✅ | **Usable skeleton**: list, cd, create, remove, shell integration | `0.1.0` | released |
| ✅ | **The differentiator**: multi-repo workspace, cross-repo names, batch | `0.2.0` | released |
| ✅ | **Closing the loop**: hooks, project hooks, sync, merge | `0.3.0` | released |
| ✅ | **Richness**: one rich list view, branch state, picker, statusline | `0.4.0` | released |
| ✅ | **Extension and sessions**: agents, sessions, resume, launchers, profiles, doctor, aliases and plugins | `1.0.0` | released |
| ✅ | **Orchestration**: session context, agent integrations, MCP server, dashboard | `1.1.0` | released |
| ⏳ | **Product**: distribution, docs generation, forge, LLM commits | `1.2.0` | |

The full design is in [docs/design/product.md](docs/design/product.md)
(Spanish).

## Contributing

Every change to what `wt` does goes through [OpenSpec](https://openspec.dev):
durable capabilities live in `openspec/specs/`, work in flight in
`openspec/changes/`. Branches, pull request titles, versions and the
step-by-step workflow are in [CONTRIBUTING.md](CONTRIBUTING.md).

```sh
go build ./cmd/git-wt
go test -race ./...
```

## License

[MIT](LICENSE)
