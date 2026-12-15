## ADDED Requirements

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
