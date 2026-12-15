package agent

// presets are the agents wt defines without any configuration: the five of
// "wt agent install". Each is data; adding one touches nothing else. The
// resume commands were checked against each CLI's documentation.
//
// detect is what wt doctor runs: each CLI's --version, which starts the
// program without a session and prints its version. Checked on 2026-12-04
// against https://docs.github.com/en/copilot/reference/cli-command-reference
// (copilot -v, --version) and, for the other four, the version probe of
// https://docs.rs/ccc/0.3.1/src/call_coding_clis/help.rs.html, which runs
// <binary> --version for claude, codex, gemini and opencode.
//
// context is added when the session has a context.md. Claude Code's
// --append-system-prompt-file appends a file to its default system prompt,
// in interactive mode too: checked on 2026-12-06 against
// https://code.claude.com/docs/en/cli-reference. The other four have none
// until an equivalent is checked; they still get WT_CONTEXT_FILE.
//
// prompt starts the interactive session with a task, checked on
// 2026-12-08: claude "query" (https://code.claude.com/docs/en/cli-reference);
// codex [PROMPT], "optional text instruction to start the session"
// (https://learn.chatgpt.com/docs/cli/reference); gemini -i,
// --prompt-interactive, "execute prompt and continue in interactive mode";
// opencode --prompt, the TUI's first prompt; and copilot -i, --interactive
// <prompt>, which starts the interactive mode with the prompt
// (https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-command-reference).
var presets = []struct {
	name                                     string
	command, resume, context, prompt, detect []string
}{
	{"claude", []string{"claude"}, []string{"claude", "--continue"}, []string{"--append-system-prompt-file", "{context_file}"}, []string{"{prompt}"}, []string{"claude", "--version"}},
	{"codex", []string{"codex"}, []string{"codex", "resume", "--last"}, []string{}, []string{"{prompt}"}, []string{"codex", "--version"}},
	{"copilot", []string{"copilot"}, []string{"copilot", "--continue"}, []string{}, []string{"--interactive", "{prompt}"}, []string{"copilot", "--version"}},
	{"gemini", []string{"gemini"}, []string{"gemini", "--resume"}, []string{}, []string{"--prompt-interactive", "{prompt}"}, []string{"gemini", "--version"}},
	{"opencode", []string{"opencode"}, []string{"opencode", "--continue"}, []string{}, []string{"--prompt", "{prompt}"}, []string{"opencode", "--version"}},
}

// Presets is the default configuration layer's values that define the
// presets, as a file would: {"agents": {"claude": {"command": …}, …}}. A
// user file that sets a field of a preset replaces only that field.
func Presets() map[string]any {
	entries := map[string]any{}
	for _, p := range presets {
		entries[p.name] = map[string]any{
			"command": append([]string(nil), p.command...),
			"resume":  append([]string(nil), p.resume...),
			"context": append([]string{}, p.context...),
			"prompt":  append([]string(nil), p.prompt...),
			"detect":  append([]string(nil), p.detect...),
		}
	}
	return map[string]any{Table: entries}
}
