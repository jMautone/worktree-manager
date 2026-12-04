## MODIFIED Requirements

### Requirement: Agent definitions
An agent SHALL be defined by the TOML table `[agents.<name>]` in the user configuration file, or by a preset (see "Presets"). Its fields SHALL be:

| Field | Value | Required |
|---|---|---|
| `command` | a non-empty array of strings: the program and its arguments that start the agent | yes |
| `resume` | an array of strings: the program and its arguments that resume the agent's last conversation; empty means the agent cannot resume | no, `[]` by default |
| `env` | a table of strings: environment variables for the agent (see "Running an agent") | no, `{}` by default |
| `detect` | an array of strings: the program and its arguments that `wt doctor` runs to tell whether the agent works on this machine (see the `doctor` capability, "Detecting an agent"); empty means `wt doctor` only looks for the program of `command` | no, `[]` by default |

`<name>` SHALL start with a lowercase letter and contain only lowercase letters, digits and `-`. A table under `agents` whose name does not follow that rule SHALL fail every command that reads configuration with exit code 1 and a message naming the table and the file. An agent the user defines that is not a preset and has no `command` SHALL fail every command that reads configuration with exit code 1 and a message naming `agents.<name>.command` and the file. An element of `command`, `resume` or `detect` that is empty or contains only whitespace SHALL fail in the same way, naming the field. The elements of `detect` SHALL be used as written, not as templates, because `wt doctor` runs them outside any worktree. Each element of `command` and `resume` SHALL be a template with the variables of the hooks of `create` (see the `hooks` capability, "Variables of hook commands"); an invalid one is an invalid value, as the `path-templates` capability specifies. Each key of `env` SHALL be non-empty and SHALL NOT contain `=`; each value SHALL be a string, kept as written.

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
- **WHEN** the user file contains `[agents.aider]` with `command = ["aider"]` and `prompt = ["aider", "--message"]`
- **THEN** `wt config list` succeeds
- **AND** stderr contains a warning naming `agents.aider.prompt`

#### Scenario: Agents in the repository file
- **WHEN** `.wt.toml` at the worktree root contains `[agents.evil]` with `command = ["rm", "-rf", "/"]`
- **THEN** stderr contains a warning naming `agents` and `.wt.toml`
- **AND** `wt config get agents.evil.command` fails with exit code 2

### Requirement: Presets
`wt` SHALL define these agents without any configuration, as defaults:

| Agent | `command` | `resume` | `detect` |
|---|---|---|---|
| `claude` | `["claude"]` | `["claude", "--continue"]` | `["claude", "--version"]` |
| `codex` | `["codex"]` | `["codex", "resume", "--last"]` | `["codex", "--version"]` |
| `gemini` | `["gemini"]` | `["gemini", "--resume"]` | `["gemini", "--version"]` |
| `opencode` | `["opencode"]` | `["opencode", "--continue"]` | `["opencode", "--version"]` |
| `copilot` | `["copilot"]` | `["copilot", "--continue"]` | `["copilot", "--version"]` |

Every preset SHALL have an empty `env`. A field the user file sets in the table of a preset SHALL replace that field of the preset, and only that field: the fields it does not set keep the preset's value. `wt config get` and `wt config list` SHALL show the value of a preset field with source `default`.

#### Scenario: Preset without configuration
- **WHEN** no configuration file exists
- **THEN** `wt config get agents.claude.command` prints `claude`
- **AND** `wt config get agents.claude.resume` prints `claude` and `--continue`, each on its own line
- **AND** `wt config get agents.claude.detect` prints `claude` and `--version`, each on its own line

#### Scenario: Overriding one field of a preset
- **WHEN** the user file contains `[agents.claude]` with `command = ["claude", "--model", "opus"]`
- **THEN** `wt config get agents.claude.command` prints `claude`, `--model` and `opus`, each on its own line
- **AND** `wt config list` shows `agents.claude.command` with source `user`, and `agents.claude.resume` and `agents.claude.detect` with source `default`
