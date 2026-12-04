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
var presets = []struct {
	name                    string
	command, resume, detect []string
}{
	{"claude", []string{"claude"}, []string{"claude", "--continue"}, []string{"claude", "--version"}},
	{"codex", []string{"codex"}, []string{"codex", "resume", "--last"}, []string{"codex", "--version"}},
	{"copilot", []string{"copilot"}, []string{"copilot", "--continue"}, []string{"copilot", "--version"}},
	{"gemini", []string{"gemini"}, []string{"gemini", "--resume"}, []string{"gemini", "--version"}},
	{"opencode", []string{"opencode"}, []string{"opencode", "--continue"}, []string{"opencode", "--version"}},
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
			"detect":  append([]string(nil), p.detect...),
		}
	}
	return map[string]any{Table: entries}
}
