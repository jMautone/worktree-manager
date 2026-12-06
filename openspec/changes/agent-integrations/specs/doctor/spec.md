## ADDED Requirements

### Requirement: Integrations check
The section `integrations` SHALL have one check per agent in use (see "Agents in use") whose name is an integration of the `agent-integrations` capability (`claude`, `codex`, `copilot`, `gemini` or `opencode`), in alphabetical order, with the agent's name as its subject, and SHALL then have, when at least one of those integrations is installed, one check with the subject `git-wt`. An agent in use that is not an integration SHALL NOT be a check of this section.

The check of an integration SHALL read its file (see the `agent-integrations` capability, "Integration files") and SHALL be: `skipped`, with the message `not installed` and a hint naming `wt agent install <name>`, when the file does not exist or has no entry of `wt`; `ok`, with the file's path as its message, when its entries of `wt` are those that `wt agent install` would write; a `warning` saying that the integration is out of date, with a hint naming `wt agent install <name>`, when they differ; and a `warning` naming the file when it cannot be read or is not valid JSON. The `ok` check of `codex` SHALL have a hint saying that Codex runs new hooks only after they are approved with `/hooks`.

The check `git-wt` SHALL be `ok`, with the path of the program as its message, when a program named `git-wt` is found on the `PATH` as `wt doctor` sees it; otherwise it SHALL be an `error` saying that the installed hooks cannot run `git-wt`, with a hint to put the directory of `git-wt` on the `PATH`. `wt doctor` SHALL NOT run the hooks or `git-wt`.

#### Scenario: Integration installed
- **WHEN** the user file contains `agent = "claude"`, the user ran `wt agent install claude`, `git-wt` is on the `PATH`, and the user runs `wt doctor`
- **THEN** the section `integrations` has a line with `ok`, `claude` and the path of `<home>/.claude/settings.json`
- **AND** a line with `ok` and `git-wt`

#### Scenario: Integration not installed
- **WHEN** the user file contains `agent = "gemini"`, `<home>/.gemini/settings.json` has no entry of `wt`, and the user runs `wt doctor`
- **THEN** the section `integrations` has a line with `skipped`, `gemini` and `not installed`
- **AND** a `hint:` line names `wt agent install gemini`
- **AND** the section has no line with `git-wt`
- **AND** the exit code is 0

#### Scenario: Integration out of date
- **WHEN** the user file contains `agent = "claude"`, `<home>/.claude/settings.json` has under `Stop` a handler with the command `git-wt agent hook claude old-event`, and the user runs `wt doctor`
- **THEN** the section `integrations` has a line with `warning` and `claude`
- **AND** a `hint:` line names `wt agent install claude`

#### Scenario: git-wt not on the PATH
- **WHEN** the user file contains `agent = "copilot"`, the user ran `wt agent install copilot`, no directory of `PATH` holds `git-wt`, and the user runs `wt doctor` with `wt` started by its path
- **THEN** the section `integrations` has a line with `error` and `git-wt`
- **AND** the exit code is 1

#### Scenario: Agent without integration
- **WHEN** the user file contains `agent = "aider"` and `[agents.aider]` with `command = [<a program that exists>]`, and the user runs `wt doctor`
- **THEN** stdout has no section `integrations`

## MODIFIED Requirements

### Requirement: Checks and report
A diagnosis SHALL be a list of checks. Each check SHALL have a section, a subject, a status, a message and zero or more hints. The status SHALL be one of `ok` (it works), `warning` (it works, or it is the user's choice, but it needs attention), `error` (a command will fail because of it) and `skipped` (it cannot be checked, and the message says why).

The sections SHALL come in this order: `git`, `shell`, `config`, `repos_root`, `agents`, `integrations`, `launchers`, `profiles`, `aliases`, `external` and `repository`. A section with no check SHALL be left out: `wt doctor` SHALL NOT check anything the configuration does not name, other than the external commands installed on the `PATH`, so with no configuration file, outside a repository and with no external command on the `PATH`, the report SHALL have only `git`, `shell` and `config`.

Without `--json`, the report SHALL be written to stdout as one block per section: a line with the section's name (for `repository`, followed by a space and the path of the repository's main worktree), then one line per check, indented, with its status, its subject and its message in aligned columns, and after each check its hints, one per line, indented under the subject and starting with `hint: `. After the last section, the report SHALL end with an empty line and a summary line: `no problems found` when no check is an error or a warning, and otherwise the number of errors and of warnings, leaving out a zero, as in `1 error, 2 warnings` or `3 warnings`. The status SHALL be colored as the `cli-contract` capability specifies in "Color". The warnings that reading the configuration produces SHALL be checks of the report (see "Configuration check") and SHALL NOT be written to stderr.

#### Scenario: Report of a clean machine
- **WHEN** no configuration file exists, `git` is version 2.47.1, and the user runs `wt doctor` through the function outside any repository
- **THEN** stdout's first line is `git`, and the next line has `ok`, `git` and `git version 2.47.1`
- **AND** the last line of stdout is `no problems found`
- **AND** stderr is empty
- **AND** the exit code is 0

#### Scenario: Summary with warnings
- **WHEN** `repos_root` is `["/does/not/exist"]` and the user runs `wt doctor` through the function outside any repository
- **THEN** the last line of stdout is `1 warning`
- **AND** the exit code is 0
