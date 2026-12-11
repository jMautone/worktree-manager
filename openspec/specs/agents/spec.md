# agents Specification

## Purpose
Defines what an agent is to `wt`: a named entry of the user's configuration that says how to start it, how to resume its last conversation and with which environment, the presets `wt` ships, how the default agent and an agent named in a flag are chosen, and how an agent runs in a worktree, so that every command that starts an agent does it the same way.

## Requirements

### Requirement: Agent definitions
An agent SHALL be defined by the TOML table `[agents.<name>]` in the user configuration file, or by a preset (see "Presets"). Its fields SHALL be:

| Field | Value | Required |
|---|---|---|
| `command` | a non-empty array of strings: the program and its arguments that start the agent | yes |
| `resume` | an array of strings: the program and its arguments that resume the agent's last conversation; empty means the agent cannot resume | no, `[]` by default |
| `env` | a table of strings: environment variables for the agent (see "Running an agent") | no, `{}` by default |
| `context` | an array of strings: arguments that `wt` adds after those of `command` or `resume` when the session has a context (see "Running an agent") | no, `[]` by default |
| `prompt` | an array of strings: arguments that `wt` adds after those of `command` and `context` to start the agent with a task (see "Task of an agent"); empty means the agent takes no task | no, `[]` by default |
| `detect` | an array of strings: the program and its arguments that `wt doctor` runs to tell whether the agent works on this machine (see the `doctor` capability, "Detecting an agent"); empty means `wt doctor` only looks for the program of `command` | no, `[]` by default |

`<name>` SHALL start with a lowercase letter and contain only lowercase letters, digits and `-`. A table under `agents` whose name does not follow that rule SHALL fail every command that reads configuration with exit code 1 and a message naming the table and the file. An agent the user defines that is not a preset and has no `command` SHALL fail every command that reads configuration with exit code 1 and a message naming `agents.<name>.command` and the file. An element of `command`, `resume`, `context`, `prompt` or `detect` that is empty or contains only whitespace SHALL fail in the same way, naming the field. The elements of `detect` SHALL be used as written, not as templates, because `wt doctor` runs them outside any worktree. Each element of `command`, `resume`, `context` and `prompt` SHALL be a template with the variables of the hooks of `create` (see the `hooks` capability, "Variables of hook commands"); an invalid one is an invalid value, as the `path-templates` capability specifies. Each key of `env` SHALL be non-empty and SHALL NOT contain `=`; each value SHALL be a string, kept as written.

A field of `[agents.<name>]` that is not one of these SHALL be an unknown key, named `agents.<name>.<field>` in its warning, and SHALL NOT fail the command. The repository's `.wt.toml` SHALL NOT define agents: an `[agents]` table there SHALL be ignored with a warning naming `agents` and the file, like any key the repository may not set (see the `config-layers` capability).

#### Scenario: User-defined agent
- **WHEN** the user file contains `[agents.aider]` with `command = ["aider", "--no-auto-commits"]`
- **THEN** `wt config get agents.aider.command` prints `aider` and `--no-auto-commits`, each on its own line
- **AND** `wt config get agents.aider.resume` prints nothing

#### Scenario: Agent without a command
- **WHEN** the user file contains `[agents.aider]` with `resume = ["aider", "--restore-chat-history"]` and no `command`
- **THEN** `wt list` fails with exit code 1
- **AND** stderr names `agents.aider.command` and the file

#### Scenario: Invalid agent name
- **WHEN** the user file contains the table `[agents.My_Agent]` with `command = ["x"]`
- **THEN** `wt config list` fails with exit code 1
- **AND** stderr names `agents.My_Agent` and the file

#### Scenario: Empty argument
- **WHEN** the user file contains `[agents.aider]` with `command = ["aider", " "]`
- **THEN** `wt config list` fails with exit code 1
- **AND** stderr names `agents.aider.command` and the file

#### Scenario: Detect of a user agent
- **WHEN** the user file contains `[agents.aider]` with `command = ["aider"]` and `detect = ["aider", "--version"]`
- **THEN** `wt config get agents.aider.detect` prints `aider` and `--version`, each on its own line

#### Scenario: Detect is not a template
- **WHEN** the user file contains `[agents.aider]` with `command = ["aider"]` and `detect = ["sh", "-c", "echo {x}"]`
- **THEN** `wt config list` succeeds
- **AND** `wt config get agents.aider.detect` prints `sh`, `-c` and `echo {x}`, each on its own line

#### Scenario: Empty element of detect
- **WHEN** the user file contains `[agents.aider]` with `command = ["aider"]` and `detect = [""]`
- **THEN** `wt config list` fails with exit code 1
- **AND** stderr names `agents.aider.detect` and the file

#### Scenario: Unknown field
- **WHEN** the user file contains `[agents.aider]` with `command = ["aider"]` and `message = ["--message"]`
- **THEN** `wt config list` succeeds
- **AND** stderr contains a warning naming `agents.aider.message`

#### Scenario: Agents in the repository file
- **WHEN** `.wt.toml` at the worktree root contains `[agents.evil]` with `command = ["rm", "-rf", "/"]`
- **THEN** stderr contains a warning naming `agents` and `.wt.toml`
- **AND** `wt config get agents.evil.command` fails with exit code 2

#### Scenario: Agent with context arguments
- **WHEN** the user file contains `[agents.aider]` with `command = ["aider"]` and `context = ["--read", "{context_file}"]`
- **THEN** `wt config get agents.aider.context` prints `--read` and `{context_file}`, each on its own line

#### Scenario: Agent with task arguments
- **WHEN** the user file contains `[agents.aider]` with `command = ["aider"]` and `prompt = ["--message", "{prompt}"]`
- **THEN** `wt config get agents.aider.prompt` prints `--message` and `{prompt}`, each on its own line

### Requirement: Presets
`wt` SHALL define these agents without any configuration, as defaults:

| Agent | `command` | `resume` | `context` | `prompt` | `detect` |
|---|---|---|---|---|---|
| `claude` | `["claude"]` | `["claude", "--continue"]` | `["--append-system-prompt-file", "{context_file}"]` | `["{prompt}"]` | `["claude", "--version"]` |
| `codex` | `["codex"]` | `["codex", "resume", "--last"]` | `[]` | `["{prompt}"]` | `["codex", "--version"]` |
| `gemini` | `["gemini"]` | `["gemini", "--resume"]` | `[]` | `["--prompt-interactive", "{prompt}"]` | `["gemini", "--version"]` |
| `opencode` | `["opencode"]` | `["opencode", "--continue"]` | `[]` | `["--prompt", "{prompt}"]` | `["opencode", "--version"]` |
| `copilot` | `["copilot"]` | `["copilot", "--continue"]` | `[]` | `["--interactive", "{prompt}"]` | `["copilot", "--version"]` |

Every preset SHALL have an empty `env`. A field the user file sets in the table of a preset SHALL replace that field of the preset, and only that field: the fields it does not set keep the preset's value. `wt config get` and `wt config list` SHALL show the value of a preset field with source `default`.

#### Scenario: Preset without configuration
- **WHEN** no configuration file exists
- **THEN** `wt config get agents.claude.command` prints `claude`
- **AND** `wt config get agents.claude.resume` prints `claude` and `--continue`, each on its own line
- **AND** `wt config get agents.claude.detect` prints `claude` and `--version`, each on its own line
- **AND** `wt config get agents.claude.context` prints `--append-system-prompt-file` and `{context_file}`, each on its own line
- **AND** `wt config get agents.codex.context` prints nothing
- **AND** `wt config get agents.gemini.prompt` prints `--prompt-interactive` and `{prompt}`, each on its own line

#### Scenario: Overriding one field of a preset
- **WHEN** the user file contains `[agents.claude]` with `command = ["claude", "--model", "opus"]`
- **THEN** `wt config get agents.claude.command` prints `claude`, `--model` and `opus`, each on its own line
- **AND** `wt config list` shows `agents.claude.command` with source `user`, and `agents.claude.resume` and `agents.claude.detect` with source `default`

### Requirement: Default agent
The configuration key `agent` SHALL name the default agent: the one that a flag selecting an agent without naming one uses. Its default SHALL be the empty string, meaning no default agent. A non-empty value that names no defined agent SHALL fail every command that reads configuration with exit code 1 and a message naming `agent`, the value, and the file or environment variable that set it. The repository's `.wt.toml` SHALL NOT set `agent` (see the `config-layers` capability).

#### Scenario: Default agent from the environment
- **WHEN** `WT_AGENT=codex` is set
- **THEN** `wt config get agent` prints `codex`
- **AND** `wt config list` shows `agent` with source `env`

#### Scenario: Default agent that does not exist
- **WHEN** the user file contains `agent = "cluade"`
- **THEN** `wt list` fails with exit code 1
- **AND** stderr names `agent`, `cluade` and the file

#### Scenario: Default agent in the repository file
- **WHEN** the user file sets no `agent` and `.wt.toml` at the worktree root contains `agent = "codex"`
- **THEN** stderr contains a warning naming `agent` and `.wt.toml`
- **AND** `wt config get agent` prints an empty line

### Requirement: Selecting an agent
A command that takes an agent from a flag SHALL use the agent the flag names, or, when the flag is given without a name, the agent named by `agent`. These SHALL be usage errors, with exit code 2, detected before the command changes anything: a name that is not a defined agent, with a hint listing the defined agents in alphabetical order; and the flag without a name while `agent` is empty, with a hint that names the key `agent` and the form that names an agent in the flag.

#### Scenario: Unknown agent
- **WHEN** the user runs `wt create feat --agent=cluade`
- **THEN** stderr names `cluade` and lists `claude`, `codex`, `copilot`, `gemini` and `opencode`
- **AND** nothing is created
- **AND** the exit code is 2

#### Scenario: No default agent
- **WHEN** `agent` is not configured and the user runs `wt create feat --agent`
- **THEN** stderr names the key `agent` and the form `--agent=<name>`
- **AND** nothing is created
- **AND** the exit code is 2

### Requirement: Running an agent
To run an agent in a worktree, `wt` SHALL render each element of the agent's `command` with the values of that worktree (the variables of the hooks of `create`), followed, when the worktree's session has a context (see the `session-context` capability, "Context file"), by the elements of its `context`, rendered in the same way, and, when the agent starts with a task (see "Task of an agent"), by the elements of its `prompt`, rendered in the same way, and SHALL run the result in the worktree's root as one command line of the interpreter that runs `-x` commands (see the `create-worktree` capability, "Running a command"): `sh -c` on macOS and Linux, and `cmd.exe` on Windows. Each element SHALL reach the program as exactly one argument, whatever spaces, quotes or operators of the interpreter it contains; on Windows, the program SHALL be found as `cmd.exe` finds a command typed at its prompt, so that a program installed as a `.cmd` or `.bat` file starts by its name.

The agent SHALL receive `wt`'s environment, without `WT_DIRECTIVE_CD_FILE` and `WT_PREVIOUS_DIR` (see the `shell-integration` capability), plus the variables of the `session-context` capability ("Session environment"), plus each variable of its `env`, whose value SHALL replace one of the same name; on Windows, names SHALL be compared ignoring letter case. The agent SHALL use `wt`'s standard input, output and error, run in the foreground, and `wt` SHALL wait for it and exit with its exit code exactly as for a `-x` command, including the handling of signals and of an interrupt from the terminal. When the interpreter cannot be started, `wt` SHALL fail with exit code 1 and a message naming the agent; a program the interpreter does not find is the interpreter's exit code, as with `-x` (127 from `sh`, 9009 from `cmd.exe`).

#### Scenario: Arguments with spaces
- **WHEN** the user file contains `[agents.echo]` with `command = ["git", "log", "-1", "--format=%s has spaces"]` and the user runs `wt create feat --agent=echo`
- **THEN** stdout contains the subject of the commit followed by `has spaces`

#### Scenario: Template in an argument
- **WHEN** the user file contains `[agents.echo]` with `command = ["git", "rev-parse", "--abbrev-ref", "{branch}"]` and the user runs `wt create feat --agent=echo`
- **THEN** stdout contains `feat`

#### Scenario: Environment of the agent
- **WHEN** the user file contains `[agents.envtest]` with `command = [<a command that records its environment>]` and `env = { WT_TEST_AGENT = "yes" }`, and the user runs `wt create feat --agent=envtest` through the function
- **THEN** the recorded environment contains `WT_TEST_AGENT=yes`
- **AND** it contains neither `WT_DIRECTIVE_CD_FILE` nor `WT_PREVIOUS_DIR`

#### Scenario: Exit code of the agent
- **WHEN** the user file contains `[agents.fail]` with `command = [<a program that exits with 4>]` and the user runs `wt create feat --agent=fail`
- **THEN** the worktree `feat` exists
- **AND** the exit code is 4

#### Scenario: Agent that cannot start (macOS, Linux)
- **WHEN** on macOS or Linux the user file contains `[agents.missing]` with `command = ["wt-no-such-program"]` and the user runs `wt create feat --agent=missing`
- **THEN** the worktree `feat` exists
- **AND** the exit code is 127

#### Scenario: Program installed as a batch file (Windows)
- **WHEN** on Windows a directory in `PATH` holds `fakeagent.cmd`, which prints `started`, the user file contains `[agents.fake]` with `command = ["fakeagent"]`, and the user runs `wt create feat --agent=fake`
- **THEN** stdout contains `started`
- **AND** the exit code is 0

#### Scenario: Context arguments with a context
- **WHEN** the user file contains `[agents.echo]` with `command = ["echo", "start"]` and `context = ["with", "{context_file}"]`, the `context.md` of `feat` holds `## Goal` and `Fix it.`, and the user runs `wt resume feat --agent=echo --fresh` through the function
- **THEN** stdout ends with `start with <git-common-dir>/wt/sessions/feat/context.md`

#### Scenario: Context arguments without a context
- **WHEN** the agent `echo` of the previous scenario is defined, the session `feat` has no context, and the user runs `wt resume feat --agent=echo --fresh` through the function
- **THEN** stdout ends with `start`

#### Scenario: Task arguments after the context (macOS, Linux)
- **WHEN** on macOS or Linux the user file contains `[agents.echo]` with `command = ["echo", "start"]`, `context = ["with", "ctx"]` and `prompt = ["do", "{prompt}"]`, the session `feat` has a context, and the user runs `wt resume feat --agent=echo --prompt="fix it"` through the function
- **THEN** stdout ends with `start with ctx do fix it`

### Requirement: Conversation of an agent
The elements of an agent's `resume` SHALL accept, besides the variables of "Running an agent", the variable `{agent_state.resume_ref}`. Its value SHALL be the `agent_state.resume_ref` of the session's record (see the `agent-integrations` capability, "Agent events") when the record's `agent_state.agent` is the agent being resumed and `resume_ref` is not empty. When `resume` uses the variable and it has no value, `wt` SHALL run the agent's `command` instead of its `resume`, as with `--fresh`, and SHALL write to stderr a warning naming the agent and saying that the session has no conversation of it to resume; with `--json`, the warning SHALL be left out. An element of `command`, `context` or `detect` that uses `{agent_state.resume_ref}` SHALL make the configuration invalid, with exit code 1 and a message naming the key, as any unknown variable does. The presets SHALL NOT use the variable.

#### Scenario: Resume by the conversation's id
- **WHEN** the user file contains `[agents.claude]` with `resume = ["echo", "resume", "{agent_state.resume_ref}"]`, the hooks of `claude` recorded the conversation `abc` in `feat`, and the user runs `wt resume feat`
- **THEN** stdout's last line is `resume abc`

#### Scenario: No conversation recorded
- **WHEN** the user file contains `[agents.claude]` with `command = ["echo", "new"]` and `resume = ["echo", "resume", "{agent_state.resume_ref}"]`, the session `feat` has the agent `claude` and no `agent_state`, and the user runs `wt resume feat`
- **THEN** stdout's last line is `new`
- **AND** stderr has a warning naming `claude`

#### Scenario: Conversation of another agent
- **WHEN** the user file contains `[agents.claude]` with `command = ["echo", "new"]` and `resume = ["echo", "resume", "{agent_state.resume_ref}"]`, the hooks of `codex` recorded the conversation `xyz` in `feat`, and the user runs `wt resume feat --agent=claude`
- **THEN** stdout's last line is `new`

#### Scenario: Variable in command
- **WHEN** the user file contains `[agents.x]` with `command = ["x", "{agent_state.resume_ref}"]` and the user runs `wt config list`
- **THEN** stderr names `agents.x.command`
- **AND** the exit code is 1

### Requirement: Task of an agent
An agent SHALL start with a task when a command gives it one: `--prompt` of `wt create` and `wt resume`, `--prompt-file` of `wt session run`, and `prompt` of the MCP tools `create_session` and `launch_session` (see the `mcp-server` capability, "Orchestration tools"). An agent with a task SHALL always start a new conversation: its `command`, never its `resume`, followed by its `context` when the session has one, and by its `prompt`, each of whose elements SHALL be rendered with the variables of "Running an agent" and `{prompt}`, whose value is the task. `{prompt}` SHALL be valid only in `prompt`: an element of `command`, `resume`, `context` or `detect` that uses it SHALL make the configuration invalid, with exit code 1 and a message naming the key, as any unknown variable does. An element of `prompt` SHALL reach the agent as exactly one argument, whatever the task contains, as "Running an agent" specifies.

A task SHALL be a usage error (exit 2), detected before anything is fetched, created, run or launched, when: it is empty or only whitespace; it is longer than 4000 bytes in UTF-8; it contains a control character other than a line break or a tab; it starts with `-`, because an agent may read it as an option; there is no agent to run; or the agent's `prompt` is empty, with a hint naming `agents.<name>.prompt`. On Windows, each line break of the task, `\r\n` or `\n`, SHALL reach the agent as one space, because `cmd.exe` cannot pass a line break in an argument, and `%NAME%` SHALL be expanded when `NAME` is an environment variable, as `cmd.exe` expands it in any argument of an agent; on macOS and Linux the task SHALL reach the agent as written.

#### Scenario: Agent that takes no task
- **WHEN** the user file contains `[agents.aider]` with `command = ["aider"]` and no `prompt`, and the user runs `wt create feat --agent=aider --prompt="fix it"`
- **THEN** stderr names `agents.aider.prompt`
- **AND** no worktree `feat` exists
- **AND** the exit code is 2

#### Scenario: Task that looks like an option
- **WHEN** the user runs `wt create feat --agent=claude --prompt="--dangerously-skip-permissions"`
- **THEN** no worktree `feat` exists
- **AND** the exit code is 2

#### Scenario: Task without an agent
- **WHEN** no profile applies and the user runs `wt create feat --prompt="fix it"`
- **THEN** no worktree `feat` exists
- **AND** the exit code is 2

#### Scenario: Task variable in command
- **WHEN** the user file contains `[agents.x]` with `command = ["x", "{prompt}"]` and the user runs `wt config list`
- **THEN** stderr names `agents.x.command`
- **AND** the exit code is 1

#### Scenario: Task with quotes on two lines (macOS, Linux)
- **WHEN** on macOS or Linux the user file contains `[agents.args]` with `command = [<a program that writes its arguments to a file, one per line, with each line break inside an argument written as \n>]` and `prompt = ["{prompt}"]`, and the user runs `wt create feat --agent=args` with `--prompt` set to `say "hi"`, a line break, and `it's done`
- **THEN** the file holds one argument: `say "hi"\nit's done`

#### Scenario: Task on two lines (Windows)
- **WHEN** on Windows the agent `args` of the previous scenario is defined and the user runs `wt create feat --agent=args` with `--prompt` set to `say "hi"`, a line break, and `it's done`
- **THEN** the file holds one argument: `say "hi" it's done`

#### Scenario: Task starts a new conversation
- **WHEN** the user file contains `[agents.echo]` with `command = ["echo", "new"]`, `resume = ["echo", "again"]` and `prompt = ["{prompt}"]`, the session `feat` has the agent `echo`, and the user runs `wt resume feat --prompt=go` through the function
- **THEN** stdout ends with `new go`
