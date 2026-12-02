package agent

// presets are the agents wt defines without any configuration: the five of
// "wt agent install". Each is data; adding one touches nothing else. The
// resume commands were checked against each CLI's documentation.
var presets = []struct {
	name            string
	command, resume []string
}{
	{"claude", []string{"claude"}, []string{"claude", "--continue"}},
	{"codex", []string{"codex"}, []string{"codex", "resume", "--last"}},
	{"copilot", []string{"copilot"}, []string{"copilot", "--continue"}},
	{"gemini", []string{"gemini"}, []string{"gemini", "--resume"}},
	{"opencode", []string{"opencode"}, []string{"opencode", "--continue"}},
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
		}
	}
	return map[string]any{Table: entries}
}
