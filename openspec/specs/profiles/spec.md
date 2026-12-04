# profiles Specification

## Purpose
Defines profiles: named sets of an agent, a terminal, an editor and hooks in the user's configuration, applied as a configuration layer to the sessions that use them, so that one name chooses how a session starts, where it opens and what runs around it.

## Requirements

### Requirement: Profile definitions
A profile SHALL be an entry `[profiles.<name>]` of the user configuration file, a named table (see the `config-layers` capability, "Named tables"), whose `<name>` follows the rule of names of named tables. Its fields SHALL be, all optional:

| Field | Type | Meaning |
|---|---|---|
| `agent` | string | the agent of the profile's sessions (see "Agent of a profile") |
| `terminal` | string | the launcher that opens the profile's sessions (see "Opening a session from a profile") |
| `editor` | string | the launcher that opens the folder of the profile's sessions |
| `hooks` | table whose keys are hook events, each with a list of commands | commands added to those of each event (see "Profile layer") |

An empty string and an empty table SHALL mean that the profile does not declare the field, and a profile with no field SHALL be valid. The keys of `hooks` SHALL be validated as the keys of `[hooks]` are (see the `config-layers` capability, "Hook commands"): each value an array of non-blank strings, each a template with the variables of its event. A value of the wrong type, or an invalid command, SHALL fail every command that reads configuration with exit code 1 and a message naming `profiles.<name>.<field>` (`profiles.<name>.hooks.<event>` for a command) and the file. A field that is not one of these, and a key of `hooks` that is not an event, SHALL produce a warning naming `profiles.<name>.<field>` or `profiles.<name>.hooks.<key>` and SHALL NOT fail the command. Whether `agent`, `terminal` and `editor` name a defined agent and launchers SHALL be checked only when the profile is used (see "Agent of a profile" and "Opening a session from a profile"), not when the configuration is read.

The keys `terminal` and `editor` SHALL exist only in a profile: at the root of the user file they SHALL be unknown keys, whose warning SHALL also say that they belong in a `[profiles.<name>]` table. The repository's `.wt.toml` SHALL NOT define profiles: a `profiles` table there SHALL be ignored with a warning, as for every named table.

#### Scenario: Profile of two lines
- **WHEN** the user file contains `[profiles.bugfix]` with `agent = "claude"`
- **THEN** `wt config get profiles.bugfix.agent` prints `claude`
- **AND** `wt config get profiles.bugfix.terminal` prints an empty line
- **AND** the exit code is 0

#### Scenario: Terminal at the root
- **WHEN** the user file contains `terminal = "warp"`
- **THEN** `wt config list` succeeds
- **AND** stderr has a warning naming `terminal` and `[profiles.<name>]`

#### Scenario: Profiles in the repository file
- **WHEN** `.wt.toml` at the worktree root contains `[profiles.x]` with `agent = "codex"`
- **THEN** stderr has a warning naming `profiles` and `.wt.toml`
- **AND** `wt config get profiles.x.agent` fails with exit code 2

#### Scenario: Command list that is a string
- **WHEN** the user file contains `[profiles.web.hooks]` with `post-create = "npm ci"`
- **THEN** `wt config list` fails with exit code 1
- **AND** stderr names `profiles.web.hooks.post-create` and the file

#### Scenario: Event that does not exist in a profile
- **WHEN** the user file contains `[profiles.web.hooks]` with `post-push = ["npm test"]`
- **THEN** `wt config list` succeeds
- **AND** stderr has a warning naming `profiles.web.hooks.post-push`

#### Scenario: Launcher of another machine
- **WHEN** on macOS the user file contains `[profiles.win]` with `terminal = "pwsh"`
- **THEN** `wt list` succeeds

### Requirement: Default profile
The configuration key `default_profile` SHALL name the profile of the sessions that do not record one (see "Profile of a session") and of the worktrees `wt create` creates without `--profile`. Its default SHALL be the empty string, meaning no default profile. A non-empty value that names no profile SHALL fail every command that reads configuration with exit code 1 and a message naming `default_profile`, the value, and the file or environment variable that set it, with the defined profiles. Its environment variable SHALL be `WT_DEFAULT_PROFILE`. The repository's `.wt.toml` SHALL NOT set it.

#### Scenario: Default profile that does not exist
- **WHEN** the user file contains `default_profile = "bugfx"` and `[profiles.bugfix]`
- **THEN** `wt list` fails with exit code 1
- **AND** stderr names `default_profile`, `bugfx`, the file and `bugfix`

#### Scenario: Default profile from the environment
- **WHEN** the user file defines `[profiles.work]` and `WT_DEFAULT_PROFILE=work` is set
- **THEN** `wt config get default_profile` prints `work`
- **AND** `wt config list` shows `default_profile` with source `env`

#### Scenario: Default profile in the repository file
- **WHEN** `.wt.toml` at the worktree root contains `default_profile = "work"`
- **THEN** stderr has a warning naming `default_profile` and `.wt.toml`
- **AND** `wt config get default_profile` prints an empty line

### Requirement: Profile of a session
The profile of a session SHALL be, in this order: the profile its record names (see the `sessions` capability, "Sessions"), when that profile is defined; none, when the record names a profile that is not defined, with a warning to stderr naming the profile and the worktree; the profile `default_profile` names, when the record names none or the record cannot be read; and none. A worktree without a record SHALL follow `default_profile`. The profile of a session that `wt create` is creating SHALL be the one of `--profile`, or otherwise the one `default_profile` names.

`wt create` SHALL write `profile` in the new record only when `--profile` is given, and `wt resume --profile <name>` SHALL write it in the record of the session it resumes; no other command SHALL write it. A session created without `--profile` SHALL therefore follow `default_profile` when it changes. No command SHALL migrate or rewrite the records of existing worktrees.

#### Scenario: Worktree created before profiles
- **WHEN** the worktree `old` was created with `git worktree add`, the user file contains `default_profile = "work"` and `[profiles.work]`, and the user runs `wt session show old --json`
- **THEN** stdout parses as a JSON object with `"profile": "work"`
- **AND** the worktree `old` still has no record

#### Scenario: Recorded profile wins
- **WHEN** the user file defines `[profiles.work]` and `[profiles.spike]` and contains `default_profile = "work"`, the user ran `wt create feat --profile spike --no-cd`, and runs `wt session show feat --json`
- **THEN** stdout has `"profile": "spike"`

#### Scenario: Default profile is not recorded
- **WHEN** the user file defines `[profiles.work]` and `[profiles.spike]` and contains `default_profile = "work"`, the user ran `wt create feat --no-cd`, then changed `default_profile` to `"spike"`, and runs `wt session show feat --json`
- **THEN** stdout has `"profile": "spike"`

#### Scenario: Recorded profile removed from the configuration
- **WHEN** the record of `feat` has `profile = "old"`, no profile `old` is defined, and the user runs `wt remove feat`
- **THEN** stderr has a warning naming `old` and `feat`
- **AND** the worktree `feat` no longer exists
- **AND** the exit code is 0

### Requirement: Selecting a profile
`wt create` and `wt resume` SHALL accept `--profile <name>`, whose value is required, and `wt config list` and `wt config get` SHALL accept it as well (see "Inspecting a profile"). A `<name>` that is not a defined profile SHALL be a usage error (exit 2), detected before anything is fetched, created, run or changed, with a hint listing the defined profiles in alphabetical order, or, when none is defined, naming the table `[profiles.<name>]`.

#### Scenario: Unknown profile
- **WHEN** the user file defines `[profiles.bugfix]` and the user runs `wt create feat --profile bugfx`
- **THEN** stderr names `bugfx` and has a `hint:` line naming `bugfix`
- **AND** no branch `feat` and no worktree exist afterwards
- **AND** the exit code is 2

#### Scenario: Change the profile of a session
- **WHEN** the user file defines `[profiles.spike]`, the worktree `old` has no record, and the user runs `wt resume old --profile spike --no-agent` through the function
- **THEN** `wt session show old --json` has `"profile": "spike"`

### Requirement: Profile layer
When a command acts on a session that has a profile, the profile SHALL be a configuration layer above the repository file and below the environment (see the `config-layers` capability, "Layer precedence"): the profile's `agent`, when it declares one, SHALL be the value of the key `agent`, with the source `profile`. The profile's `hooks` SHALL take no part in precedence: the commands of each of its events SHALL run after those of the user and those of the repository, as one list with them (see the `hooks` capability, "Hook configuration"), and SHALL need no approval.

The commands that act on a session, and the session whose profile they apply, SHALL be: `wt create`, the session it creates; `wt cd` and `wt resume`, the worktree they move to; `wt session show` and `wt session run`, their target; `wt remove`, the worktree it removes; `wt merge`, the worktree it merges; and `wt step`, the worktree it works on. `wt list` SHALL show each session's profile (see the `list-worktrees` capability, "JSON state") without applying it. Every other command SHALL apply no profile. With `--no-hooks`, no hook of the profile SHALL run either.

#### Scenario: Hooks of a profile run last
- **WHEN** the user file sets `[hooks]` with `post-create = ["echo user> order.txt"]` and `[profiles.web.hooks]` with `post-create = ["echo profile>> order.txt"]`, `.wt.toml` sets `post-create = ["echo repo>> order.txt"]`, approved, and the user runs `wt create feat --profile web`
- **THEN** `order.txt` in the new worktree contains `user`, `repo` and `profile`, each on its own line, in that order

#### Scenario: Hook of a profile on remove
- **WHEN** the user file contains `[profiles.web.hooks]` with `pre-remove = ["echo {name}> {repo_path}/removed.txt"]`, the user ran `wt create feat --profile web --no-cd`, and runs `wt remove feat`
- **THEN** the main worktree has the file `removed.txt`, which contains `feat`

#### Scenario: Hook of the default profile on a jump
- **WHEN** the user file contains `default_profile = "web"` and `[profiles.web.hooks]` with `pre-cd = ["echo {name}> {repo_path}/pre.txt"]`, the worktree `old` has no record, and the user runs `wt cd old` through the function
- **THEN** the main worktree has the file `pre.txt`, which contains `old`

#### Scenario: Session without a profile
- **WHEN** the user file defines `[profiles.web.hooks]` with `pre-cd = ["exit 1"]`, `default_profile` is not set, the worktree `feat` records no profile, and the user runs `wt cd feat` through the function
- **THEN** the shell's working directory is the path of `feat`
- **AND** the exit code is 0

### Requirement: Agent of a profile
When the profile of the session that `wt create` creates declares `agent`, and none of `--agent`, `-x`, `--no-agent` and `--json` is given, `wt create` SHALL run the agent that the key `agent` names, as if `--agent` had been given without a name (see the `create-worktree` capability, "Running an agent"), and SHALL NOT write it in the record. `--agent=<name>` SHALL run and record the agent it names, `-x` SHALL run its command, and `--no-agent` SHALL run no agent. With `--json`, the profile's agent SHALL NOT run in the user's terminal. The agent of a session for `wt resume` and `wt session run` SHALL be the profile's when the record names no agent (see the `sessions` capability, "Agent of a resume").

When a profile's agent is to run and the profile names an agent that is not defined, the command SHALL fail with exit code 1 before anything is fetched, created, run or changed, with a message naming `profiles.<name>.agent`, the agent and the file, and a hint listing the defined agents.

#### Scenario: Create starts the profile's agent
- **WHEN** the user file contains `[agents.show]` with `command = ["git", "branch", "--show-current"]` and `[profiles.p]` with `agent = "show"`, and the user runs `wt create feat --profile p`
- **THEN** stdout contains `feat`
- **AND** `wt session show feat --json` has `"agent": "show"` and `"profile": "p"`
- **AND** the record of `feat` has no key `agent`

#### Scenario: Profile's agent edited later
- **WHEN** the user ran `wt create feat --profile p --no-agent --no-cd` with `[profiles.p]` having `agent = "claude"`, then changed it to `agent = "codex"`, and runs `wt session show feat --json`
- **THEN** stdout has `"agent": "codex"`

#### Scenario: Explicit agent wins
- **WHEN** the user file contains `[profiles.p]` with `agent = "claude"` and the user runs `wt create feat --profile p --agent=codex --dry-run`
- **THEN** stdout's last line is `would run codex`

#### Scenario: Profile's agent not defined
- **WHEN** the user file contains `[profiles.p]` with `agent = "aider"`, no agent `aider` is defined, and the user runs `wt create feat --profile p`
- **THEN** stderr names `profiles.p.agent`, `aider` and the file
- **AND** no branch `feat` and no worktree exist afterwards
- **AND** the exit code is 1

#### Scenario: Profile's agent not needed
- **WHEN** the user file contains `[profiles.p]` with `agent = "aider"`, no agent `aider` is defined, and the user runs `wt create feat --profile p -x "echo hi"`
- **THEN** the worktree `feat` exists
- **AND** the exit code is 0

### Requirement: Opening a session from a profile
In `wt create` and `wt resume`, the profile's `terminal`, when declared, SHALL be used as if `--in <terminal>` had been given, and its `editor`, when declared, as if `--editor=<editor>` had been given, with every effect, output, dry-run line and error those flags have (see the `launchers` capability and, for each command, the `create-worktree` and `sessions` capabilities). These SHALL replace them: `--in <launcher>` replaces the profile's terminal and `--editor=<launcher>` its editor; `--no-launch` drops both (see "Opening nothing"); and, in `wt create`, `-x` and `--cd` keep the session in the user's terminal, so the profile's terminal SHALL NOT be used, while its editor SHALL. A session that a profile's terminal opens SHALL receive the argv of the session with the agent `wt` chose for it.

When the profile's `terminal` is not a defined launcher that runs a command, or its `editor` is not a defined command or plugin launcher, the command SHALL fail with exit code 1 before anything is fetched, created, run or changed, with a message naming `profiles.<name>.terminal` or `profiles.<name>.editor`, the launcher and the file, and a hint naming `--no-launch`. Failures to launch SHALL be those of the flags. `wt resume` with a session whose profile declares `terminal` SHALL NOT require the shell integration, as with `--in`, unless `--no-launch` is given. `wt cd` and every other command SHALL open nothing from a profile.

#### Scenario: Create opens the profile's terminal and editor
- **WHEN** the repository `api` has no worktree `feat`, the user file defines a terminal launcher `rec` that records its arguments, an editor launcher `ed` that writes its arguments to a file, `[agents.show]`, and `[profiles.p]` with `agent = "show"`, `terminal = "rec"` and `editor = "ed"`, and the user runs `wt create feat --profile p` through the function
- **THEN** stdout's last two lines are `launched api:feat in ed` and `launched api:feat in rec`
- **AND** `rec` recorded arguments that end with `--agent=show` and `--fresh`
- **AND** the file of `ed` contains the path of `feat`
- **AND** the shell's working directory does not change
- **AND** no agent runs in the user's terminal

#### Scenario: Resume opens the session's terminal
- **WHEN** the user file defines the terminal launcher `rec` and `[profiles.p]` with `terminal = "rec"`, the user ran `wt create feat --profile p --no-agent`, and runs `git-wt resume feat` in a shell that did not load the script
- **THEN** stdout is `launched <repo>:feat in rec`
- **AND** the exit code is 0

#### Scenario: A flag replaces the profile's terminal
- **WHEN** the user file defines the terminal launchers `rec` and `rec2`, and `[profiles.p]` with `terminal = "rec"`, and the user runs `wt create feat --profile p --in rec2`
- **THEN** `rec2` ran
- **AND** `rec` did not run

#### Scenario: A command keeps the session here
- **WHEN** the user file defines the terminal launcher `rec` and `[profiles.p]` with `terminal = "rec"`, and the user runs `wt create feat --profile p -x "git branch --show-current"` through the function
- **THEN** stdout ends with `feat`
- **AND** `rec` did not run
- **AND** the shell's working directory is the path of `feat`

#### Scenario: Profile's terminal is an editor
- **WHEN** the user file contains `[launchers.code]` with `command = ["code", "{path}"]` and `[profiles.p]` with `terminal = "code"`, and the user runs `wt create feat --profile p`
- **THEN** stderr names `profiles.p.terminal` and `code`, and has a `hint:` line naming `--no-launch`
- **AND** no branch `feat` and no worktree exist afterwards
- **AND** the exit code is 1

#### Scenario: Preset of another operating system in a profile (Linux)
- **WHEN** on Linux the user file contains `[profiles.p]` with `terminal = "warp"` and the user runs `wt resume feat --profile p --no-agent` through the function
- **THEN** stderr names `profiles.p.terminal` and `warp`
- **AND** the shell's working directory does not change
- **AND** the exit code is 1

#### Scenario: Preview of a profile's launches
- **WHEN** the repository `api` has the linked worktree `feat` with no agent, the user file defines the terminal launcher `rec` and `[profiles.p]` with `terminal = "rec"`, no hooks are configured, and the user runs `wt resume feat --profile p --dry-run` through the function
- **THEN** stdout is `would launch api:feat in rec`
- **AND** `rec` did not run

### Requirement: Opening nothing
`wt create` and `wt resume` SHALL accept `--no-launch`, which drops the profile's `terminal` and `editor`: the session SHALL run in the user's terminal, as it would for a session without a profile, and nothing SHALL be launched. `--no-launch` together with `--in` or with `--editor` SHALL be a usage error (exit 2), detected before anything is read or changed. `--no-launch` SHALL change neither the agent nor the hooks of the profile.

#### Scenario: Create without opening anything
- **WHEN** the user file defines the terminal launcher `rec`, the editor launcher `ed`, and `[profiles.p]` with `terminal = "rec"` and `editor = "ed"`, and the user runs `wt create feat --profile p --no-launch` through the function
- **THEN** neither `rec` nor `ed` ran
- **AND** the shell's working directory is the path of `feat`
- **AND** `wt session show feat --json` has `"profile": "p"`

#### Scenario: Nothing and something
- **WHEN** the user runs `wt resume feat --no-launch --in warp`
- **THEN** the exit code is 2
- **AND** the shell's working directory does not change

### Requirement: Inspecting a profile
`wt config list --profile <name>` and `wt config get <key> --profile <name>` SHALL resolve the configuration with the layer of the profile `<name>` (see "Profile layer"), and show the source `profile` for the keys it sets, below `env`; without `--profile`, they SHALL apply no profile, `default_profile` included. An unknown `<name>` SHALL be the usage error of "Selecting a profile".

#### Scenario: Agent from a profile
- **WHEN** the user file contains `agent = "claude"` and `[profiles.p]` with `agent = "codex"`, and the user runs `wt config get agent --profile p`
- **THEN** stdout is `codex`
- **AND** `wt config list --profile p` shows `agent` with source `profile`
- **AND** `wt config get agent` prints `claude`

#### Scenario: Environment beats the profile
- **WHEN** the user file contains `[profiles.p]` with `agent = "codex"`, `WT_AGENT=gemini` is set, and the user runs `wt config get agent --profile p`
- **THEN** stdout is `gemini`

### Requirement: Completions of profiles
For the value of `--profile` of `wt create`, `wt resume`, `wt config list` and `wt config get`, completions SHALL offer the name of every defined profile that starts with the word being completed. They SHALL never offer file names, and requesting a completion SHALL never write to the terminal.

#### Scenario: Profiles offered
- **WHEN** the user file defines `[profiles.bugfix]` and `[profiles.spike]`, and the user requests completions for `wt create feat --profile `
- **THEN** `bugfix` and `spike` are offered
