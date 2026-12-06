package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// homeFile is a file under the sandbox's home directory.
func homeFile(h *harness, parts ...string) string {
	return filepath.Join(append([]string{h.sb.Getenv("HOME")}, parts...)...)
}

func writeHomeFile(t *testing.T, h *harness, content string, parts ...string) string {
	t.Helper()
	p := homeFile(h, parts...)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func decodeJSONFile(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("%s: %v\n%s", path, err, data)
	}
	return m
}

// commandsOf are the command lines of the handlers of event in a settings
// file with hooks.<event>[].hooks[].command.
func commandsOf(t *testing.T, m map[string]any, event string) []string {
	t.Helper()
	var out []string
	hooks, _ := m["hooks"].(map[string]any)
	groups, _ := hooks[event].([]any)
	for _, g := range groups {
		hs, _ := g.(map[string]any)["hooks"].([]any)
		for _, h := range hs {
			out = append(out, h.(map[string]any)["command"].(string))
		}
	}
	return out
}

// --- agent-integrations: Agent command line, Integration files, Hook entries ---

func TestAgentInstallCommandLine(t *testing.T) {
	t.Run("install one agent", func(t *testing.T) {
		h := newHarness(t)
		r := h.run("agent", "install", "claude")
		r.mustCode(t, 0)
		if r.stdout != "installed claude "+homeFile(h, ".claude", "settings.json")+"\n" {
			t.Errorf("stdout %q", r.stdout)
		}
	})
	t.Run("agent without integration", func(t *testing.T) {
		h := newHarness(t)
		h.userConfig("[agents.aider]\ncommand = [\"aider\"]\n")
		r := h.run("agent", "install", "claude", "aider")
		r.mustCode(t, 2)
		mustContain(t, "stderr", r.stderr, "aider", "claude", "codex", "copilot", "gemini", "opencode")
		if exists(homeFile(h, ".claude", "settings.json")) {
			t.Error("claude was installed")
		}
	})
	t.Run("no agent named", func(t *testing.T) {
		h := newHarness(t)
		h.run("agent", "install").mustCode(t, 2)
		h.run("agent", "uninstall").mustCode(t, 2)
	})
	t.Run("agent alone prints its help", func(t *testing.T) {
		h := newHarness(t)
		r := h.run("agent")
		r.mustCode(t, 0)
		mustContain(t, "stdout", r.stdout, "install", "uninstall")
		h.run("agent", "nope").mustCode(t, 2)
	})
	t.Run("name given twice", func(t *testing.T) {
		h := newHarness(t)
		r := h.run("agent", "install", "gemini", "gemini")
		r.mustCode(t, 0)
		if strings.Count(r.stdout, "\n") != 1 {
			t.Errorf("stdout %q", r.stdout)
		}
	})
	t.Run("a failure stops the rest", func(t *testing.T) {
		h := newHarness(t)
		writeHomeFile(t, h, "{ \"model\": ", ".gemini", "settings.json")
		r := h.run("agent", "install", "claude", "gemini", "copilot")
		r.mustCode(t, 1)
		mustContain(t, "stdout", r.stdout, "installed claude")
		mustContain(t, "stderr", r.stderr, "settings.json")
		if exists(homeFile(h, ".copilot", "hooks", "wt.json")) {
			t.Error("copilot was installed after the failure")
		}
	})
}

func TestIntegrationFiles(t *testing.T) {
	t.Run("codex home", func(t *testing.T) {
		h := newHarness(t)
		dir := h.sb.Path("codex-home")
		h.sb.Setenv("CODEX_HOME", dir)
		h.run("agent", "install", "codex").mustCode(t, 0)
		if !exists(filepath.Join(dir, "hooks.json")) || exists(homeFile(h, ".codex", "hooks.json")) {
			t.Error("hooks.json not in CODEX_HOME")
		}
	})
	t.Run("files of the user, not of the project", func(t *testing.T) {
		h := newHarness(t)
		_, feat := markRepo(h)
		project := filepath.Join(feat, ".claude", "settings.json")
		if err := os.MkdirAll(filepath.Dir(project), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(project, []byte("{}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		h.cwd = feat
		h.run("agent", "install", "claude").mustCode(t, 0)
		if fileText(t, project) != "{}" {
			t.Error("the project's settings changed")
		}
		if !exists(homeFile(h, ".claude", "settings.json")) {
			t.Error("no user settings")
		}
	})
	t.Run("claude entries", func(t *testing.T) {
		h := newHarness(t)
		h.run("agent", "install", "claude").mustCode(t, 0)
		m := decodeJSONFile(t, homeFile(h, ".claude", "settings.json"))
		for ev, want := range map[string]string{"SessionStart": "start", "UserPromptSubmit": "prompt", "Stop": "stop", "SessionEnd": "end"} {
			if got := commandsOf(t, m, ev); len(got) != 1 || got[0] != "git-wt agent hook claude "+want {
				t.Errorf("%s: %v", ev, got)
			}
		}
	})
	t.Run("copilot file", func(t *testing.T) {
		h := newHarness(t)
		h.run("agent", "install", "copilot").mustCode(t, 0)
		m := decodeJSONFile(t, homeFile(h, ".copilot", "hooks", "wt.json"))
		if m["version"] != 1.0 {
			t.Errorf("version %v", m["version"])
		}
		e := m["hooks"].(map[string]any)["agentStop"].([]any)[0].(map[string]any)
		if e["bash"] != "git-wt agent hook copilot stop" || e["powershell"] != e["bash"] {
			t.Errorf("agentStop %v", e)
		}
	})
	t.Run("opencode plugin", func(t *testing.T) {
		h := newHarness(t)
		h.run("agent", "install", "opencode").mustCode(t, 0)
		mustContain(t, "wt.js", fileText(t, homeFile(h, ".config", "opencode", "plugins", "wt.js")), "git-wt agent hook opencode")
	})
}

// --- agent-integrations: Installing an integration, Uninstalling an integration ---

func TestInstallingAnIntegration(t *testing.T) {
	t.Run("other settings kept", func(t *testing.T) {
		h := newHarness(t)
		p := writeHomeFile(t, h, `{"model": "opus", "hooks": {"Stop": [{"hooks": [{"type": "command", "command": "say done"}]}]}}`, ".claude", "settings.json")
		r := h.run("agent", "install", "claude")
		r.mustCode(t, 0)
		if r.stdout != "installed claude "+p+"\n" {
			t.Errorf("stdout %q", r.stdout)
		}
		if !strings.HasPrefix(fileText(t, p), "{\n  \"model\": \"opus\",") {
			t.Errorf("model is not first:\n%s", fileText(t, p))
		}
		if got := commandsOf(t, decodeJSONFile(t, p), "Stop"); len(got) != 2 || got[0] != "say done" || got[1] != "git-wt agent hook claude stop" {
			t.Errorf("Stop %v", got)
		}
	})
	t.Run("install twice", func(t *testing.T) {
		h := newHarness(t)
		h.run("agent", "install", "gemini").mustCode(t, 0)
		p := homeFile(h, ".gemini", "settings.json")
		before := fileText(t, p)
		r := h.run("agent", "install", "gemini")
		r.mustCode(t, 0)
		if r.stdout != "unchanged gemini "+p+"\n" {
			t.Errorf("stdout %q", r.stdout)
		}
		if fileText(t, p) != before {
			t.Error("the file changed")
		}
		m := decodeJSONFile(t, p)
		for _, ev := range []string{"SessionStart", "BeforeAgent", "AfterAgent", "SessionEnd"} {
			if got := commandsOf(t, m, ev); len(got) != 1 {
				t.Errorf("%s: %v", ev, got)
			}
		}
	})
	t.Run("entries of an older version", func(t *testing.T) {
		h := newHarness(t)
		p := writeHomeFile(t, h, `{"hooks": {"AfterAgent": [{"hooks": [{"type": "command", "command": "git-wt agent hook gemini old-event"}]}]}}`, ".gemini", "settings.json")
		r := h.run("agent", "install", "gemini")
		r.mustCode(t, 0)
		if !strings.HasPrefix(r.stdout, "updated gemini") {
			t.Errorf("stdout %q", r.stdout)
		}
		if strings.Contains(fileText(t, p), "old-event") {
			t.Error("old entry kept")
		}
	})
	t.Run("settings that are not JSON", func(t *testing.T) {
		h := newHarness(t)
		p := writeHomeFile(t, h, `{ "model": `, ".claude", "settings.json")
		r := h.run("agent", "install", "claude")
		r.mustCode(t, 1)
		mustContain(t, "stderr", r.stderr, "settings.json")
		if fileText(t, p) != `{ "model":` {
			t.Error("the file changed")
		}
	})
	t.Run("codex asks for approval", func(t *testing.T) {
		h := newHarness(t)
		r := h.run("agent", "install", "codex")
		r.mustCode(t, 0)
		if !regexp.MustCompile(`(?m)^hint: .*/hooks`).MatchString(r.stderr) {
			t.Errorf("stderr %q", r.stderr)
		}
	})
}

func TestUninstallingAnIntegration(t *testing.T) {
	t.Run("uninstall keeps the rest", func(t *testing.T) {
		h := newHarness(t)
		p := writeHomeFile(t, h, `{"model": "opus"}`, ".claude", "settings.json")
		h.run("agent", "install", "claude").mustCode(t, 0)
		r := h.run("agent", "uninstall", "claude")
		r.mustCode(t, 0)
		if r.stdout != "removed claude "+p+"\n" {
			t.Errorf("stdout %q", r.stdout)
		}
		if got := decodeJSONFile(t, p); len(got) != 1 || got["model"] != "opus" {
			t.Errorf("file %v", got)
		}
	})
	t.Run("owned file deleted", func(t *testing.T) {
		h := newHarness(t)
		h.run("agent", "install", "opencode").mustCode(t, 0)
		h.run("agent", "uninstall", "opencode").mustCode(t, 0)
		if exists(homeFile(h, ".config", "opencode", "plugins", "wt.js")) {
			t.Error("wt.js kept")
		}
	})
	t.Run("nothing to uninstall", func(t *testing.T) {
		h := newHarness(t)
		r := h.run("agent", "uninstall", "copilot")
		r.mustCode(t, 0)
		if r.stdout != "not installed copilot\n" {
			t.Errorf("stdout %q", r.stdout)
		}
	})
}

func TestIntegrationDryRunAndJSON(t *testing.T) {
	t.Run("preview an install", func(t *testing.T) {
		h := newHarness(t)
		r := h.run("agent", "install", "claude", "--dry-run")
		r.mustCode(t, 0)
		if r.stdout != "would install claude "+homeFile(h, ".claude", "settings.json")+"\n" {
			t.Errorf("stdout %q", r.stdout)
		}
		if exists(homeFile(h, ".claude")) {
			t.Error("a file was written")
		}
	})
	t.Run("preview an uninstall", func(t *testing.T) {
		h := newHarness(t)
		h.run("agent", "install", "copilot").mustCode(t, 0)
		r := h.run("agent", "uninstall", "copilot", "--dry-run")
		r.mustCode(t, 0)
		mustContain(t, "stdout", r.stdout, "would remove copilot")
		if !exists(homeFile(h, ".copilot", "hooks", "wt.json")) {
			t.Error("the file was deleted")
		}
	})
	t.Run("install as JSON", func(t *testing.T) {
		h := newHarness(t)
		r := h.run("agent", "install", "claude", "copilot", "--json")
		r.mustCode(t, 0)
		var doc struct {
			Schema       string `json:"schema"`
			Integrations []struct {
				Agent  string  `json:"agent"`
				File   *string `json:"file"`
				Result string  `json:"result"`
			} `json:"integrations"`
		}
		if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
			t.Fatalf("%v\n%s", err, r.stdout)
		}
		if doc.Schema != "wt.integration.v1" || len(doc.Integrations) != 2 ||
			doc.Integrations[0].Agent != "claude" || doc.Integrations[1].Agent != "copilot" ||
			doc.Integrations[0].Result != "installed" || doc.Integrations[1].Result != "installed" || doc.Integrations[0].File == nil {
			t.Errorf("document %+v", doc)
		}
		if r.stderr != "" {
			t.Errorf("stderr %q", r.stderr)
		}
		r = h.run("agent", "uninstall", "gemini", "--json")
		r.mustCode(t, 0)
		mustContain(t, "stdout", r.stdout, `"result": "not_installed"`, `"file": null`)
	})
}

// --- agent-integrations: Hook command, Agent events ---

// hook runs git-wt agent hook with input on stdin.
func (h *harness) hook(input string, args ...string) result {
	h.t.Helper()
	var stdout, stderr strings.Builder
	code := h.runWith(strings.NewReader(input), &stdout, &stderr, append([]string{"agent", "hook"}, args...)...)
	return result{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

func hookInput(id, cwd string) string {
	b, _ := json.Marshal(map[string]string{"session_id": id, "cwd": cwd})
	return string(b)
}

func mustBeSilent(t *testing.T, r result) {
	t.Helper()
	r.mustCode(t, 0)
	if r.stdout != "" || r.stderr != "" {
		t.Errorf("stdout %q, stderr %q", r.stdout, r.stderr)
	}
}

func markerOf(t *testing.T, h *harness, target string) string {
	t.Helper()
	r := h.run("mark", target)
	r.mustCode(t, 0)
	return strings.TrimSuffix(r.stdout, "\n")
}

func TestAgentHook(t *testing.T) {
	t.Run("prompt in a worktree", func(t *testing.T) {
		h := newHarness(t)
		_, feat := markRepo(h)
		mustBeSilent(t, h.hook(hookInput("abc", feat), "claude", "prompt"))
		if got := markerOf(t, h, "feat"); got != "🤖" {
			t.Errorf("marker %q", got)
		}
	})
	t.Run("from a subdirectory of the main worktree", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		sub := filepath.Join(repo, "sub")
		if err := os.Mkdir(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		mustBeSilent(t, h.hook(hookInput("abc", sub), "codex", "stop"))
		if got := markerOf(t, h, "^"); got != "💬" {
			t.Errorf("marker %q", got)
		}
	})
	t.Run("session from the environment", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		fix := h.sb.Path("repo.worktrees", "fix")
		h.sb.AddWorktree(repo, fix, "fix")
		h.run("mark", "feat", "x").mustCode(t, 0)
		h.run("mark", "feat", "--clear").mustCode(t, 0)
		dir := filepath.Join(repo, ".git", "wt", "sessions", "feat")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		h.sb.Setenv("WT_SESSION_DIR", dir)
		mustBeSilent(t, h.hook(hookInput("abc", fix), "codex", "stop"))
		if got := markerOf(t, h, "feat"); got != "💬" {
			t.Errorf("feat %q", got)
		}
		if got := markerOf(t, h, "fix"); got != "" {
			t.Errorf("fix %q", got)
		}
	})
	t.Run("environment outside a record directory", func(t *testing.T) {
		h := newHarness(t)
		_, feat := markRepo(h)
		h.sb.Setenv("WT_SESSION_DIR", h.sb.Path("outside"))
		mustBeSilent(t, h.hook(hookInput("abc", feat), "claude", "prompt"))
		if got := markerOf(t, h, "feat"); got != "🤖" {
			t.Errorf("marker %q", got)
		}
	})
	t.Run("camel case id", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		mustBeSilent(t, h.hook(`{"sessionId": "s1", "cwd": `+jsonString(feat)+`}`, "copilot", "prompt"))
		mustContain(t, "record", fileText(t, recordPath(repo, "feat")), `resume_ref = 's1'`)
	})
	for name, input := range map[string]string{"corrupt input": `{"session_`, "empty input": "", "array": "[]"} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			repo, feat := markRepo(h)
			h.cwd = feat
			mustBeSilent(t, h.hook(input, "claude", "prompt"))
			if exists(recordPath(repo, "feat")) {
				t.Error("record written")
			}
		})
	}
	t.Run("outside a repository", func(t *testing.T) {
		h := newHarness(t)
		mustBeSilent(t, h.hook(hookInput("abc", h.sb.Path("outside")), "gemini", "stop"))
	})
	t.Run("unknown event, agent or arguments", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		for _, args := range [][]string{{"claude", "later"}, {"aider", "stop"}, {"claude"}, {"claude", "stop", "x"}, {"--help"}, {"opencode", "end"}} {
			mustBeSilent(t, h.hook(hookInput("abc", feat), args...))
		}
		if exists(recordPath(repo, "feat")) {
			t.Error("record written")
		}
	})
	t.Run("record locked", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		lock := filepath.Join(repo, ".git", "wt", "sessions", "feat", "session.toml.lock")
		if err := os.MkdirAll(filepath.Dir(lock), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(lock, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		mustBeSilent(t, h.hook(hookInput("abc", feat), "claude", "prompt"))
		if d := time.Since(start); d > time.Second {
			t.Errorf("took %v", d)
		}
		if exists(recordPath(repo, "feat")) {
			t.Error("record written")
		}
	})
	t.Run("unreadable record", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		h.sb.WriteFile(recordPath(repo, "feat"), "not toml [")
		mustBeSilent(t, h.hook(hookInput("abc", feat), "claude", "prompt"))
		if fileText(t, recordPath(repo, "feat")) != "not toml [" {
			t.Error("record changed")
		}
	})
	t.Run("not in help or completions", func(t *testing.T) {
		h := newHarness(t)
		r := h.run("agent", "--help")
		if regexp.MustCompile(`(?m)^\s+hook\s`).MatchString(r.stdout) {
			t.Errorf("wt agent --help lists hook:\n%s", r.stdout)
		}
		values, _, _ := h.complete("agent", "")
		for _, v := range values {
			if v == "hook" {
				t.Errorf("completions offer hook: %v", values)
			}
		}
	})
}

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func TestAgentEvents(t *testing.T) {
	t.Run("working, then waiting", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		h.hook(hookInput("abc", feat), "claude", "prompt").mustCode(t, 0)
		h.hook(hookInput("abc", feat), "claude", "stop").mustCode(t, 0)
		if got := markerOf(t, h, "feat"); got != "💬" {
			t.Errorf("marker %q", got)
		}
		mustContain(t, "record", fileText(t, recordPath(repo, "feat")), "source = 'claude'", "[agent_state]", "agent = 'claude'", "state = 'waiting'", "resume_ref = 'abc'")
	})
	t.Run("marker of the user kept", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		h.run("mark", "feat", "review").mustCode(t, 0)
		h.hook(hookInput("abc", feat), "claude", "prompt").mustCode(t, 0)
		if got := markerOf(t, h, "feat"); got != "review" {
			t.Errorf("marker %q", got)
		}
		mustContain(t, "record", fileText(t, recordPath(repo, "feat")), "state = 'working'")
	})
	t.Run("session closed", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		h.hook(hookInput("abc", feat), "codex", "stop").mustCode(t, 0)
		h.hook(hookInput("abc", feat), "codex", "end").mustCode(t, 0)
		if got := markerOf(t, h, "feat"); got != "" {
			t.Errorf("marker %q", got)
		}
		rec := fileText(t, recordPath(repo, "feat"))
		mustContain(t, "record", rec, "agent = 'codex'", "resume_ref = 'abc'")
		if strings.Contains(rec, "state =") {
			t.Errorf("state kept:\n%s", rec)
		}
	})
	t.Run("marker of another agent", func(t *testing.T) {
		h := newHarness(t)
		_, feat := markRepo(h)
		h.hook(hookInput("abc", feat), "claude", "prompt").mustCode(t, 0)
		h.hook(hookInput("x", feat), "gemini", "end").mustCode(t, 0)
		if got := markerOf(t, h, "feat"); got != "🤖" {
			t.Errorf("marker %q", got)
		}
	})
	t.Run("start keeps the marker", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		h.hook(hookInput("abc", feat), "claude", "stop").mustCode(t, 0)
		h.hook(hookInput("def", feat), "claude", "start").mustCode(t, 0)
		if got := markerOf(t, h, "feat"); got != "💬" {
			t.Errorf("marker %q", got)
		}
		mustContain(t, "record", fileText(t, recordPath(repo, "feat")), "resume_ref = 'def'")
	})
	t.Run("worktree without a record", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		h.hook(hookInput("abc", feat), "copilot", "prompt").mustCode(t, 0)
		mustContain(t, "record", fileText(t, recordPath(repo, "feat")), "text = '🤖'", "agent = 'copilot'")
	})
	t.Run("agent state keeps the record", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		h.hook(hookInput("abc", feat), "claude", "prompt").mustCode(t, 0)
		h.run("mark", "feat", "--clear").mustCode(t, 0)
		mustContain(t, "record", fileText(t, recordPath(repo, "feat")), "[agent_state]")
	})
	t.Run("time of the record", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		h.hook(hookInput("abc", feat), "claude", "prompt").mustCode(t, 0)
		mustContain(t, "record", fileText(t, recordPath(repo, "feat")), "time = 2026-11-29T22:30:00Z")
	})
}

// --- sessions: Session document; list-worktrees: JSON state ---

func TestAgentStateReaders(t *testing.T) {
	type agentState struct {
		Agent     string  `json:"agent"`
		State     *string `json:"state"`
		Time      *string `json:"time"`
		ResumeRef *string `json:"resume_ref"`
	}
	t.Run("agent state as JSON", func(t *testing.T) {
		h := newHarness(t)
		_, feat := markRepo(h)
		h.hook(hookInput("abc", feat), "claude", "stop").mustCode(t, 0)
		r := h.run("session", "show", "feat", "--json")
		r.mustCode(t, 0)
		var doc struct {
			AgentState *agentState `json:"agent_state"`
			Marker     *struct {
				Text   string `json:"text"`
				Source string `json:"source"`
			} `json:"marker"`
		}
		if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
			t.Fatal(err)
		}
		a := doc.AgentState
		if a == nil || a.Agent != "claude" || a.State == nil || *a.State != "waiting" || a.ResumeRef == nil || *a.ResumeRef != "abc" || a.Time == nil {
			t.Errorf("agent_state %+v", a)
		}
		if doc.Marker == nil || doc.Marker.Text != "💬" || doc.Marker.Source != "claude" {
			t.Errorf("marker %+v", doc.Marker)
		}
	})
	t.Run("session without agent state", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		r := h.run("session", "show", "feat", "--json")
		r.mustCode(t, 0)
		mustContain(t, "stdout", r.stdout, `"agent_state": null`)
	})
	t.Run("closed session as JSON", func(t *testing.T) {
		h := newHarness(t)
		_, feat := markRepo(h)
		h.hook(hookInput("abc", feat), "codex", "prompt").mustCode(t, 0)
		h.hook(hookInput("abc", feat), "codex", "end").mustCode(t, 0)
		r := h.run("session", "show", "feat", "--json")
		mustContain(t, "stdout", r.stdout, `"state": null`, `"resume_ref": "abc"`)
	})
	t.Run("agent state in the list", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		h.sb.AddWorktree(repo, h.sb.Path("repo.worktrees", "fix"), "fix")
		h.hook(hookInput("abc", feat), "codex", "prompt").mustCode(t, 0)
		r := h.run("list", "--json")
		r.mustCode(t, 0)
		var doc struct {
			Worktrees []struct {
				Name       string      `json:"name"`
				AgentState *agentState `json:"agent_state"`
			} `json:"worktrees"`
		}
		if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
			t.Fatal(err)
		}
		for _, w := range doc.Worktrees {
			switch w.Name {
			case "feat":
				if w.AgentState == nil || w.AgentState.Agent != "codex" || *w.AgentState.State != "working" {
					t.Errorf("feat %+v", w.AgentState)
				}
			case "fix":
				if w.AgentState != nil {
					t.Errorf("fix %+v", w.AgentState)
				}
			}
		}
		mustContain(t, "stdout", r.stdout, `"agent_state": null`)
		if strings.Contains(r.stdout, `"state": "🤖"`) {
			t.Error("a glyph in agent_state")
		}
	})
	t.Run("the views show the marker", func(t *testing.T) {
		h := newHarness(t)
		_, feat := markRepo(h)
		h.hook(hookInput("abc", feat), "claude", "stop").mustCode(t, 0)
		r := h.run("list")
		r.mustCode(t, 0)
		mustContain(t, "wt list", r.stdout, "💬")
		r = h.run("session", "show", "feat")
		mustContain(t, "wt session show", r.stdout, "marker    💬")
		h.cwd = feat
		r = h.run("statusline")
		mustContain(t, "wt statusline", r.stdout, "feat 💬")
	})
}

// --- agents: Conversation of an agent ---

func TestConversationOfAnAgent(t *testing.T) {
	byID := "[agents.claude]\ncommand = [\"echo\", \"new\"]\nresume = [\"echo\", \"resume\", \"{agent_state.resume_ref}\"]\n"
	t.Run("resume by the conversation's id", func(t *testing.T) {
		h := newHarness(t)
		_, feat := markRepo(h)
		h.activate()
		h.userConfig(byID)
		h.hook(hookInput("abc", feat), "claude", "start").mustCode(t, 0)
		r := h.run("resume", "feat", "--agent=claude")
		r.mustCode(t, 0)
		if got := lastLine(r.stdout); got != "resume abc" {
			t.Errorf("last line %q", got)
		}
		r = h.run("session", "run", "feat", "--agent=claude")
		r.mustCode(t, 0)
		if got := lastLine(r.stdout); got != "resume abc" {
			t.Errorf("session run: last line %q", got)
		}
	})
	t.Run("no conversation recorded", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		h.activate()
		h.userConfig(byID)
		r := h.run("resume", "feat", "--agent=claude")
		r.mustCode(t, 0)
		if got := lastLine(r.stdout); got != "new" {
			t.Errorf("last line %q", got)
		}
		mustContain(t, "stderr", r.stderr, "warning", "claude")
	})
	t.Run("conversation of another agent", func(t *testing.T) {
		h := newHarness(t)
		_, feat := markRepo(h)
		h.activate()
		h.userConfig(byID)
		h.hook(hookInput("xyz", feat), "codex", "start").mustCode(t, 0)
		r := h.run("resume", "feat", "--agent=claude")
		r.mustCode(t, 0)
		if got := lastLine(r.stdout); got != "new" {
			t.Errorf("last line %q", got)
		}
	})
	t.Run("variable in command or context", func(t *testing.T) {
		for _, key := range []string{"command", "context"} {
			h := newHarness(t)
			h.userConfig("[agents.x]\ncommand = [\"x\"]\n" + key + " = [\"x\", \"{agent_state.resume_ref}\"]\n")
			if key == "command" {
				h.userConfig("[agents.x]\ncommand = [\"x\", \"{agent_state.resume_ref}\"]\n")
			}
			r := h.run("config", "list")
			r.mustCode(t, 1)
			mustContain(t, "stderr", r.stderr, "agents.x."+key)
		}
	})
}

// --- doctor: Integrations check ---

func TestDoctorIntegrations(t *testing.T) {
	setup := func(t *testing.T, agentName string, gitWt bool) *harness {
		h := newHarness(t)
		h.isolatePath()
		h.script(agentName, "exit 0")
		if gitWt {
			h.script("git-wt", "exit 0")
		}
		h.userConfig("agent = \"" + agentName + "\"\n")
		return h
	}
	t.Run("integration installed", func(t *testing.T) {
		h := setup(t, "claude", true)
		h.run("agent", "install", "claude").mustCode(t, 0)
		r := h.run("doctor")
		r.mustCode(t, 0)
		mustHaveLine(t, r.stdout, "integrations", "ok", "claude", homeFile(h, ".claude", "settings.json"))
		mustHaveLine(t, r.stdout, "integrations", "ok", "git-wt")
		names := strings.Join(sectionNames(r.stdout), ",")
		if !strings.Contains(names, "agents,integrations") {
			t.Errorf("sections %s", names)
		}
	})
	t.Run("integration not installed", func(t *testing.T) {
		h := setup(t, "gemini", true)
		r := h.run("doctor")
		r.mustCode(t, 0)
		mustHaveLine(t, r.stdout, "integrations", "skipped", "gemini", "not installed")
		mustHaveLine(t, r.stdout, "integrations", "hint:", "wt agent install gemini")
		for _, line := range sections(r.stdout)["integrations"] {
			if strings.Contains(line, "git-wt ") && !strings.Contains(line, "hint:") {
				t.Errorf("git-wt checked: %q", line)
			}
		}
	})
	t.Run("integration out of date", func(t *testing.T) {
		h := setup(t, "claude", true)
		writeHomeFile(t, h, `{"hooks": {"Stop": [{"hooks": [{"type": "command", "command": "git-wt agent hook claude old-event"}]}]}}`, ".claude", "settings.json")
		r := h.run("doctor")
		mustHaveLine(t, r.stdout, "integrations", "warning", "claude")
		mustHaveLine(t, r.stdout, "integrations", "hint:", "wt agent install claude")
	})
	t.Run("unreadable settings", func(t *testing.T) {
		h := setup(t, "claude", true)
		writeHomeFile(t, h, `{ "model": `, ".claude", "settings.json")
		r := h.run("doctor")
		mustHaveLine(t, r.stdout, "integrations", "warning", "claude", "settings.json")
	})
	t.Run("git-wt not on the PATH", func(t *testing.T) {
		h := setup(t, "copilot", false)
		h.run("agent", "install", "copilot").mustCode(t, 0)
		r := h.run("doctor")
		r.mustCode(t, 1)
		mustHaveLine(t, r.stdout, "integrations", "error", "git-wt")
	})
	t.Run("codex approval", func(t *testing.T) {
		h := setup(t, "codex", true)
		h.run("agent", "install", "codex").mustCode(t, 0)
		r := h.run("doctor")
		mustHaveLine(t, r.stdout, "integrations", "ok", "codex")
		mustHaveLine(t, r.stdout, "integrations", "hint:", "/hooks")
	})
	t.Run("agent without integration", func(t *testing.T) {
		h := newHarness(t)
		h.isolatePath()
		p := h.script("aider", "exit 0")
		h.userConfig("agent = \"aider\"\n[agents.aider]\ncommand = [" + jsonString(p) + "]\n")
		r := h.run("doctor")
		r.mustCode(t, 0)
		if _, ok := sections(r.stdout)["integrations"]; ok {
			t.Errorf("section integrations:\n%s", r.stdout)
		}
	})
}

func TestHelpOfAgentIntegrations(t *testing.T) {
	h := newHarness(t)
	r := h.run("agent", "--help")
	r.mustCode(t, 0)
	mustContain(t, "wt agent -h", r.stdout, ".claude/settings.json", "hooks.json", "wt.json", ".gemini/settings.json", "wt.js", "git-wt agent hook", "PATH", "/hooks", "OpenCode")
	r = h.run("agent", "install", "--help")
	r.mustCode(t, 0)
	mustContain(t, "wt agent install -h", r.stdout, "unchanged", "--dry-run", "wt.integration.v1")
	r = h.run("agent", "uninstall", "--help")
	r.mustCode(t, 0)
	r = h.run("config", "--help")
	mustContain(t, "wt config -h", r.stdout, "{agent_state.resume_ref}")
	r = h.run("--help")
	mustContain(t, "wt -h", r.stdout, "  agent ")
}

func TestAgentCompletions(t *testing.T) {
	h := newHarness(t)
	values, _, _ := h.complete("agent", "")
	for _, want := range []string{"install", "uninstall"} {
		if !strings.Contains(strings.Join(values, " "), want) {
			t.Errorf("wt agent: %v", values)
		}
	}
	values, _, _ = h.complete("agent", "install", "claude", "")
	if strings.Join(values, " ") != "codex copilot gemini opencode" {
		t.Errorf("wt agent install claude: %v", values)
	}
}
