package cli_test

import (
	"path/filepath"
	"strings"
	"testing"
)

// mustContain fails for each of wants that s does not contain.
func mustContain(t *testing.T, what, s string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(s, w) {
			t.Errorf("%s %q does not contain %q", what, s, w)
		}
	}
}

// listKeys are the keys of `wt config list`, in order.
func listKeys(stdout string) []string {
	var keys []string
	for _, line := range strings.Split(stdout, "\n")[1:] {
		if f := strings.Fields(line); len(f) > 0 {
			keys = append(keys, f[0])
		}
	}
	return keys
}

// Scenarios of "Agent definitions" of agents.
func TestConfigAgentDefinitions(t *testing.T) {
	t.Run("user-defined agent", func(t *testing.T) {
		h := newHarness(t)
		h.userConfig("[agents.aider]\ncommand = [\"aider\", \"--no-auto-commits\"]\n")
		if r := h.run("config", "get", "agents.aider.command"); r.code != 0 || r.stdout != "aider\n--no-auto-commits\n" || r.stderr != "" {
			t.Errorf("command: exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
		}
		if r := h.run("config", "get", "agents.aider.resume"); r.code != 0 || r.stdout != "" {
			t.Errorf("resume: exit %d, stdout %q", r.code, r.stdout)
		}
	})
	t.Run("agent without a command", func(t *testing.T) {
		h := newHarness(t)
		h.cwd = h.repo()
		file := h.userConfig("[agents.aider]\nresume = [\"aider\", \"--restore-chat-history\"]\n")
		r := h.run("list")
		r.mustCode(t, 1)
		mustContain(t, "stderr", r.stderr, "agents.aider.command", file)
	})
	t.Run("invalid agent name", func(t *testing.T) {
		h := newHarness(t)
		file := h.userConfig("[agents.My_Agent]\ncommand = [\"x\"]\n")
		r := h.run("config", "list")
		r.mustCode(t, 1)
		mustContain(t, "stderr", r.stderr, "agents.My_Agent", file)
	})
	t.Run("empty argument", func(t *testing.T) {
		h := newHarness(t)
		file := h.userConfig("[agents.aider]\ncommand = [\"aider\", \" \"]\n")
		r := h.run("config", "list")
		r.mustCode(t, 1)
		mustContain(t, "stderr", r.stderr, "agents.aider.command", file)
	})
	t.Run("detect of a user agent", func(t *testing.T) {
		h := newHarness(t)
		h.userConfig("[agents.aider]\ncommand = [\"aider\"]\ndetect = [\"aider\", \"--version\"]\n")
		if r := h.run("config", "get", "agents.aider.detect"); r.code != 0 || r.stdout != "aider\n--version\n" {
			t.Errorf("detect: exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
		}
	})
	t.Run("detect is not a template", func(t *testing.T) {
		h := newHarness(t)
		h.userConfig("[agents.aider]\ncommand = [\"aider\"]\ndetect = [\"sh\", \"-c\", \"echo {x}\"]\n")
		h.run("config", "list").mustCode(t, 0)
		if r := h.run("config", "get", "agents.aider.detect"); r.stdout != "sh\n-c\necho {x}\n" {
			t.Errorf("detect: %q", r.stdout)
		}
	})
	t.Run("empty element of detect", func(t *testing.T) {
		h := newHarness(t)
		file := h.userConfig("[agents.aider]\ncommand = [\"aider\"]\ndetect = [\"\"]\n")
		r := h.run("config", "list")
		r.mustCode(t, 1)
		mustContain(t, "stderr", r.stderr, "agents.aider.detect", file)
	})
	t.Run("unknown field", func(t *testing.T) {
		h := newHarness(t)
		h.userConfig("[agents.aider]\ncommand = [\"aider\"]\nmessage = [\"--message\"]\n")
		r := h.run("config", "list")
		r.mustCode(t, 0)
		mustContain(t, "stderr", r.stderr, "wt: warning: ", "agents.aider.message")
	})
	t.Run("agents in the repository file", func(t *testing.T) {
		h := newHarness(t)
		repo := h.repo()
		h.sb.WriteFile(filepath.Join(repo, ".wt.toml"), "[agents.evil]\ncommand = [\"rm\", \"-rf\", \"/\"]\n")
		h.cwd = repo
		r := h.run("config", "get", "agents.evil.command")
		r.mustCode(t, 2)
		mustContain(t, "stderr", r.stderr, `"agents"`, ".wt.toml")
	})
}

// Scenarios of "Presets" and "Default agent" of agents.
func TestConfigAgentPresets(t *testing.T) {
	t.Run("preset without configuration", func(t *testing.T) {
		h := newHarness(t)
		if r := h.run("config", "get", "agents.claude.command"); r.stdout != "claude\n" {
			t.Errorf("command: %q", r.stdout)
		}
		if r := h.run("config", "get", "agents.claude.resume"); r.stdout != "claude\n--continue\n" {
			t.Errorf("resume: %q", r.stdout)
		}
		if r := h.run("config", "get", "agents.claude.detect"); r.stdout != "claude\n--version\n" {
			t.Errorf("detect: %q", r.stdout)
		}
		r := h.run("config", "list")
		if line := configListLine(t, r.stdout, "agents.claude.detect"); !strings.HasSuffix(line, " default") {
			t.Errorf("detect line = %q", line)
		}
		keys := strings.Join(listKeys(r.stdout), " ")
		mustContain(t, "keys", keys, "agents.claude.env agents.claude.context agents.claude.prompt agents.claude.detect")
		if r := h.run("config", "get", "agents.claude.context"); r.stdout != "--append-system-prompt-file\n{context_file}\n" {
			t.Errorf("context: %q", r.stdout)
		}
		if r := h.run("config", "get", "agents.codex.context"); r.stdout != "" {
			t.Errorf("codex context: %q", r.stdout)
		}
	})
	t.Run("agent with context arguments", func(t *testing.T) {
		h := newHarness(t)
		h.userConfig("[agents.aider]\ncommand = [\"aider\"]\ncontext = [\"--read\", \"{context_file}\"]\n")
		if r := h.run("config", "get", "agents.aider.context"); r.stdout != "--read\n{context_file}\n" {
			t.Errorf("context: %q", r.stdout)
		}
	})
	t.Run("empty element of context", func(t *testing.T) {
		h := newHarness(t)
		h.userConfig("[agents.aider]\ncommand = [\"aider\"]\ncontext = [\" \"]\n")
		r := h.run("config", "list")
		r.mustCode(t, 1)
		mustContain(t, "stderr", r.stderr, "agents.aider.context")
	})
	t.Run("overriding one field of a preset", func(t *testing.T) {
		h := newHarness(t)
		h.userConfig("[agents.claude]\ncommand = [\"claude\", \"--model\", \"opus\"]\n")
		if r := h.run("config", "get", "agents.claude.command"); r.stdout != "claude\n--model\nopus\n" {
			t.Errorf("command: %q", r.stdout)
		}
		r := h.run("config", "list")
		if line := configListLine(t, r.stdout, "agents.claude.command"); !strings.HasSuffix(line, " user") {
			t.Errorf("command line = %q", line)
		}
		if line := configListLine(t, r.stdout, "agents.claude.resume"); !strings.HasSuffix(line, " default") {
			t.Errorf("resume line = %q", line)
		}
		if line := configListLine(t, r.stdout, "agents.claude.detect"); !strings.HasSuffix(line, " default") {
			t.Errorf("detect line = %q", line)
		}
	})
	t.Run("default agent from the environment", func(t *testing.T) {
		h := newHarness(t)
		h.sb.Setenv("WT_AGENT", "codex")
		if r := h.run("config", "get", "agent"); r.stdout != "codex\n" {
			t.Errorf("get: %q", r.stdout)
		}
		if f := configLine(t, h.run("config", "list").stdout, "agent"); len(f) != 3 || f[2] != "env" {
			t.Errorf("list line = %q", f)
		}
	})
	t.Run("default agent that does not exist", func(t *testing.T) {
		h := newHarness(t)
		h.cwd = h.repo()
		file := h.userConfig("agent = \"cluade\"\n")
		r := h.run("list")
		r.mustCode(t, 1)
		mustContain(t, "stderr", r.stderr, `"agent"`, "cluade", file)
	})
	t.Run("default agent in the repository file", func(t *testing.T) {
		h := newHarness(t)
		repo := h.repo()
		h.sb.WriteFile(filepath.Join(repo, ".wt.toml"), "agent = \"codex\"\n")
		h.cwd = repo
		r := h.run("config", "get", "agent")
		if r.code != 0 || r.stdout != "\n" {
			t.Errorf("get: exit %d, stdout %q", r.code, r.stdout)
		}
		mustContain(t, "stderr", r.stderr, `"agent"`, ".wt.toml")
	})
	t.Run("no environment variable for an agent", func(t *testing.T) {
		h := newHarness(t)
		h.sb.Setenv("WT_AGENTS_CLAUDE_COMMAND", "x")
		if r := h.run("config", "get", "agents.claude.command"); r.stdout != "claude\n" {
			t.Errorf("get: %q", r.stdout)
		}
	})
}

// Scenarios of "Named tables" and "Table values" of config-layers.
func TestConfigNamedTables(t *testing.T) {
	t.Run("fields of every entry", func(t *testing.T) {
		h := newHarness(t)
		h.userConfig("[agents.aider]\ncommand = [\"aider\"]\n")
		r := h.run("config", "list")
		r.mustCode(t, 0)
		keys := strings.Join(listKeys(r.stdout), " ")
		mustContain(t, "keys", keys, "hooks.post-commit session.archive mcp.tools aliases agents.aider.command agents.aider.resume agents.aider.env agents.aider.context agents.aider.prompt agents.aider.detect agents.claude.command")
		if line := configListLine(t, r.stdout, "agents.aider.command"); !strings.HasSuffix(line, " user") {
			t.Errorf("line = %q", line)
		}
	})
	t.Run("table that is not a table of tables", func(t *testing.T) {
		h := newHarness(t)
		file := h.userConfig("agents = [\"claude\"]\n")
		r := h.run("config", "list")
		r.mustCode(t, 1)
		mustContain(t, "stderr", r.stderr, `"agents"`, file)
	})
	t.Run("entry that does not exist", func(t *testing.T) {
		r := newHarness(t).run("config", "get", "agents.aider.command")
		r.mustCode(t, 2)
		mustContain(t, "stderr", r.stderr, `"agents.aider.command"`, "claude, codex")
	})
	t.Run("field that does not exist", func(t *testing.T) {
		r := newHarness(t).run("config", "get", "agents.claude.message")
		r.mustCode(t, 2)
		mustContain(t, "stderr", r.stderr, `"agents.claude.message"`)
	})
	t.Run("environment of an agent", func(t *testing.T) {
		h := newHarness(t)
		h.userConfig("[agents.claude]\nenv = { B = \"2\", A = \"1\" }\n")
		if r := h.run("config", "get", "agents.claude.env"); r.stdout != "A=1\nB=2\n" {
			t.Errorf("get: %q", r.stdout)
		}
		line := configListLine(t, h.run("config", "list").stdout, "agents.claude.env")
		if !strings.Contains(line, ` { A = "1", B = "2" } `) || !strings.HasSuffix(line, " user") {
			t.Errorf("list line = %q", line)
		}
	})
	t.Run("value that is not a string", func(t *testing.T) {
		h := newHarness(t)
		file := h.userConfig("[agents.claude]\nenv = { DEBUG = 1 }\n")
		r := h.run("config", "list")
		r.mustCode(t, 1)
		mustContain(t, "stderr", r.stderr, "agents.claude.env", file)
	})
	t.Run("table as JSON", func(t *testing.T) {
		r := newHarness(t).run("config", "get", "agents.claude.env", "--json")
		r.mustCode(t, 0)
		v, ok := decodeOne(t, r.stdout)["value"].(map[string]any)
		if !ok || len(v) != 0 {
			t.Errorf("--json: %s", r.stdout)
		}
	})
}
