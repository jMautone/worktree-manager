package profile

// LaunchFlags are the flags of wt create and wt resume that choose what
// opens a session.
type LaunchFlags struct {
	In       string // --in
	Editor   string // --editor
	NoLaunch bool   // --no-launch
	// NoEditor drops the profile's editor only: the MCP server opens a
	// terminal and never an editor.
	NoEditor bool
	// Stay keeps the session in this terminal: -x or --cd of wt create.
	Stay bool
}

// Choice is a launcher to open: Name, and Field, the profile's key it came
// from, as profiles.<p>.terminal, or "" when a flag named it. A Choice with
// no Name opens nothing.
type Choice struct {
	Name  string
	Field string
}

// Launches decides the editor and the terminal of a session of p (nil for
// none): a flag replaces the profile's field, --no-launch drops both of the
// profile's, NoEditor its editor, and Stay its terminal.
func Launches(p *Profile, f LaunchFlags) (editor, terminal Choice) {
	editor, terminal = Choice{Name: f.Editor}, Choice{Name: f.In}
	if p == nil || f.NoLaunch {
		return editor, terminal
	}
	if editor.Name == "" && p.Editor != "" && !f.NoEditor {
		editor = Choice{Name: p.Editor, Field: p.Field("editor")}
	}
	if terminal.Name == "" && p.Terminal != "" && !f.Stay {
		terminal = Choice{Name: p.Terminal, Field: p.Field("terminal")}
	}
	return editor, terminal
}

// OpensElsewhere reports whether a session of p opens in another terminal:
// --in, or the profile's terminal without --no-launch.
func OpensElsewhere(p *Profile, f LaunchFlags) bool {
	_, terminal := Launches(p, f)
	return terminal.Name != ""
}

// AgentFlags are the flags of wt create that choose its agent.
type AgentFlags struct {
	Agent   bool // --agent, with or without a name
	Exec    bool // -x
	NoAgent bool // --no-agent
	JSON    bool // --json
}

// StartsAgent reports whether wt create runs the agent of p: when p
// declares one and no flag chose otherwise.
func StartsAgent(p *Profile, f AgentFlags) bool {
	return p != nil && p.Agent != "" && !f.Agent && !f.Exec && !f.NoAgent && !f.JSON
}

// SessionAgent is the agent of a session: the recorded one; otherwise, the
// agent of its profile p, unless env, the agent the environment sets
// (WT_AGENT), replaces it, as it does in the profile's layer.
func SessionAgent(recorded string, p *Profile, env string) string {
	switch {
	case recorded != "":
		return recorded
	case p == nil || p.Agent == "":
		return ""
	case env != "":
		return env
	}
	return p.Agent
}
