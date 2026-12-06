package cli_test

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jMautone/worktree-manager/internal/cli"
)

const (
	promiseMsg  = "Listo el login. Queda pendiente el test de expiración del token."
	promiseText = "Queda pendiente el test de expiración del token."
	questionMsg = "Encontré 40 notas de 2023. ¿Borro las notas viejas o las archivo?"
	pausedGlyph = "⏸️"
	cutGlyph    = "✂️"
)

// stopInput is the input of a hook with a last message and, for failure,
// an error type.
func stopInput(cwd, msg, errType string) string {
	m := map[string]any{"session_id": "abc", "cwd": cwd, "last_assistant_message": msg}
	if errType != "" {
		m["error"] = errType
	}
	b, _ := json.Marshal(m)
	return string(b)
}

// looseEndOf is the table agent_state.loose_end of the record of id, nil
// when there is none.
func looseEndOf(t *testing.T, repo, id string) map[string]any {
	t.Helper()
	rec := readRecord(t, recordPath(repo, id))
	a, _ := rec["agent_state"].(map[string]any)
	l, _ := a["loose_end"].(map[string]any)
	return l
}

// closeWith runs stop with msg and then end in the worktree at path.
func closeWith(t *testing.T, h *harness, path, msg string) {
	t.Helper()
	mustBeSilent(t, h.hook(stopInput(path, msg, ""), "claude", "stop"))
	mustBeSilent(t, h.hook(hookInput("abc", path), "claude", "end"))
}

// --- agent-integrations: Agent events, Loose ends ---

func TestLooseEndEvents(t *testing.T) {
	t.Run("promise when the session closes", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		closeWith(t, h, feat, promiseMsg)
		if got := markerOf(t, h, "feat"); got != pausedGlyph {
			t.Errorf("marker %q", got)
		}
		l := looseEndOf(t, repo, "feat")
		if l["kind"] != "pending" || l["text"] != promiseText {
			t.Errorf("loose_end %v", l)
		}
		if _, ok := l["time"].(time.Time); !ok {
			t.Errorf("loose_end.time %v", l["time"])
		}
	})
	t.Run("promise while the session is open", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		mustBeSilent(t, h.hook(stopInput(feat, promiseMsg, ""), "claude", "stop"))
		if got := markerOf(t, h, "feat"); got != "💬" {
			t.Errorf("marker %q", got)
		}
		if l := looseEndOf(t, repo, "feat"); l["kind"] != "pending" {
			t.Errorf("loose_end %v", l)
		}
	})
	t.Run("unanswered question", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		closeWith(t, h, feat, questionMsg)
		if got := markerOf(t, h, "feat"); got != "💬" {
			t.Errorf("marker %q", got)
		}
		if l := looseEndOf(t, repo, "feat"); l["kind"] != "question" || l["text"] != "¿Borro las notas viejas o las archivo?" {
			t.Errorf("loose_end %v", l)
		}
	})
	t.Run("turn cut by a usage limit", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		mustBeSilent(t, h.hook(stopInput(feat, "API Error: Rate limit reached", "rate_limit"), "claude", "failure"))
		if got := markerOf(t, h, "feat"); got != cutGlyph {
			t.Errorf("marker %q", got)
		}
		rec := readRecord(t, recordPath(repo, "feat"))
		if rec["agent_state"].(map[string]any)["state"] != "waiting" {
			t.Errorf("record %v", rec)
		}
		if l := looseEndOf(t, repo, "feat"); l["kind"] != "interrupted" || l["text"] != "API Error: Rate limit reached" {
			t.Errorf("loose_end %v", l)
		}
	})
	t.Run("clean close", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		closeWith(t, h, feat, "Listo: el login usa el token nuevo y los tests pasan.")
		if got := markerOf(t, h, "feat"); got != "" {
			t.Errorf("marker %q", got)
		}
		if l := looseEndOf(t, repo, "feat"); l != nil {
			t.Errorf("loose_end %v", l)
		}
	})
	t.Run("closed in the middle of a turn", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		mustBeSilent(t, h.hook(hookInput("abc", feat), "claude", "prompt"))
		mustBeSilent(t, h.hook(hookInput("abc", feat), "claude", "end"))
		if got := markerOf(t, h, "feat"); got != cutGlyph {
			t.Errorf("marker %q", got)
		}
		l := looseEndOf(t, repo, "feat")
		if _, ok := l["text"]; l["kind"] != "interrupted" || ok {
			t.Errorf("loose_end %v", l)
		}
	})
	t.Run("the agent works again", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		closeWith(t, h, feat, promiseMsg)
		mustBeSilent(t, h.hook(hookInput("abc", feat), "claude", "prompt"))
		if got := markerOf(t, h, "feat"); got != "🤖" {
			t.Errorf("marker %q", got)
		}
		if l := looseEndOf(t, repo, "feat"); l != nil {
			t.Errorf("loose_end %v", l)
		}
	})
	t.Run("marker of the user at the close", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		h.run("mark", "feat", "review").mustCode(t, 0)
		closeWith(t, h, feat, promiseText)
		if got := markerOf(t, h, "feat"); got != "review" {
			t.Errorf("marker %q", got)
		}
		if l := looseEndOf(t, repo, "feat"); l["kind"] != "pending" {
			t.Errorf("loose_end %v", l)
		}
	})
	t.Run("another agent", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		mustBeSilent(t, h.hook(stopInput(feat, promiseText, ""), "codex", "stop"))
		mustBeSilent(t, h.hook(hookInput("abc", feat), "codex", "end"))
		if got := markerOf(t, h, "feat"); got != "" {
			t.Errorf("marker %q", got)
		}
		if l := looseEndOf(t, repo, "feat"); l != nil {
			t.Errorf("loose_end %v", l)
		}
	})
	t.Run("failure of an integration without it", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		mustBeSilent(t, h.hook(stopInput(feat, "x", "rate_limit"), "codex", "failure"))
		if exists(recordPath(repo, "feat")) {
			t.Error("record written")
		}
	})
	for name, value := range map[string]string{"number": "42", "null": "null", "object": `{"a": 1}`} {
		t.Run("message that is a "+name, func(t *testing.T) {
			h := newHarness(t)
			repo, feat := markRepo(h)
			in := `{"session_id": "abc", "cwd": ` + jsonString(feat) + `, "last_assistant_message": ` + value + `}`
			mustBeSilent(t, h.hook(in, "claude", "stop"))
			if got := markerOf(t, h, "feat"); got != "💬" {
				t.Errorf("marker %q", got)
			}
			if l := looseEndOf(t, repo, "feat"); l != nil {
				t.Errorf("loose_end %v", l)
			}
		})
	}
	t.Run("long message", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		msg := strings.Repeat("Listo el carrito de yerba. ", 900*1024/27) + promiseText
		start := time.Now()
		mustBeSilent(t, h.hook(stopInput(feat, msg, ""), "claude", "stop"))
		if d := time.Since(start); d > 3*time.Second {
			t.Errorf("hook took %v", d)
		}
		if l := looseEndOf(t, repo, "feat"); l["kind"] != "pending" || l["text"] != promiseText {
			t.Errorf("loose_end %v", l)
		}
	})
}

// --- branch-state: Marking a worktree, Clearing a marker ---

func TestMarkDropsLooseEnd(t *testing.T) {
	t.Run("replace the marker of an agent", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		closeWith(t, h, feat, promiseMsg)
		h.run("mark", "feat", "review").mustCode(t, 0)
		if got := markerOf(t, h, "feat"); got != "review" {
			t.Errorf("marker %q", got)
		}
		rec := readRecord(t, recordPath(repo, "feat"))
		if a := rec["agent_state"].(map[string]any); a["agent"] != "claude" || a["loose_end"] != nil {
			t.Errorf("agent_state %v", a)
		}
	})
	t.Run("clear the loose end of an agent", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		mustBeSilent(t, h.hook(stopInput(feat, "API Error: Rate limit reached", "rate_limit"), "claude", "failure"))
		h.run("mark", "feat", "--clear").mustCode(t, 0)
		if got := markerOf(t, h, "feat"); got != "" {
			t.Errorf("marker %q", got)
		}
		rec := readRecord(t, recordPath(repo, "feat"))
		if a := rec["agent_state"].(map[string]any); a["resume_ref"] != "abc" || a["loose_end"] != nil {
			t.Errorf("agent_state %v", a)
		}
	})
	t.Run("marker of the user over an agent state", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		h.run("mark", "feat", "review").mustCode(t, 0)
		closeWith(t, h, feat, promiseMsg)
		h.run("mark", "feat", "--clear").mustCode(t, 0)
		if l := looseEndOf(t, repo, "feat"); l == nil {
			t.Error("loose_end removed")
		}
	})
	t.Run("dry run keeps it", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		closeWith(t, h, feat, promiseMsg)
		h.run("mark", "feat", "--clear", "--dry-run").mustCode(t, 0)
		if l := looseEndOf(t, repo, "feat"); l == nil {
			t.Error("loose_end removed by a dry run")
		}
	})
}

// --- agent-integrations: Hook entries ---

func TestClaudeEntriesWithFailure(t *testing.T) {
	h := newHarness(t)
	h.run("agent", "install", "claude").mustCode(t, 0)
	settings := homeFile(h, ".claude", "settings.json")
	m := decodeJSONFile(t, settings)
	if got := commandsOf(t, m, "StopFailure"); len(got) != 1 || got[0] != "git-wt agent hook claude failure" {
		t.Errorf("StopFailure %v", got)
	}

	// An integration of an earlier version, without StopFailure.
	delete(m["hooks"].(map[string]any), "StopFailure")
	b, _ := json.MarshalIndent(m, "", "  ")
	writeHomeFile(t, h, string(b), ".claude", "settings.json")
	r := h.run("agent", "install", "claude")
	r.mustCode(t, 0)
	mustContain(t, "stdout", r.stdout, "updated")
	if got := commandsOf(t, decodeJSONFile(t, settings), "StopFailure"); len(got) != 1 {
		t.Errorf("StopFailure %v", got)
	}

	// The others install no failure.
	h.run("agent", "install", "codex").mustCode(t, 0)
	if strings.Contains(fileText(t, homeFile(h, ".codex", "hooks.json")), "failure") {
		t.Error("codex has failure")
	}
}

// --- list-worktrees, sessions, statusline, hooks, aliases-plugins: readers ---

func TestLooseEndReaders(t *testing.T) {
	t.Run("loose end in the list", func(t *testing.T) {
		h := newHarness(t)
		_, feat := markRepo(h)
		closeWith(t, h, feat, promiseMsg)
		r := h.run("list", "--json")
		r.mustCode(t, 0)
		var doc struct {
			Worktrees []struct {
				Name       string                 `json:"name"`
				Marker     *struct{ Text string } `json:"marker"`
				AgentState *struct {
					LooseEnd *struct {
						Kind string  `json:"kind"`
						Text *string `json:"text"`
						Time *string `json:"time"`
					} `json:"loose_end"`
				} `json:"agent_state"`
			} `json:"worktrees"`
		}
		if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
			t.Fatal(err)
		}
		for _, w := range doc.Worktrees {
			if w.Name != "feat" {
				continue
			}
			l := w.AgentState.LooseEnd
			if l == nil || l.Kind != "pending" || l.Text == nil || *l.Text != promiseText || l.Time == nil {
				t.Errorf("loose_end %+v", l)
			}
			if w.Marker == nil || w.Marker.Text != pausedGlyph {
				t.Errorf("marker %+v", w.Marker)
			}
		}
		r = h.run("session", "show", "feat", "--json")
		mustContain(t, "wt session show --json", r.stdout, `"loose_end": {`, `"kind": "pending"`)
	})
	t.Run("loose end without text as JSON", func(t *testing.T) {
		h := newHarness(t)
		_, feat := markRepo(h)
		mustBeSilent(t, h.hook(hookInput("abc", feat), "claude", "prompt"))
		mustBeSilent(t, h.hook(hookInput("abc", feat), "claude", "end"))
		r := h.run("session", "show", "feat", "--json")
		mustContain(t, "stdout", r.stdout, `"kind": "interrupted"`, `"text": null`)
	})
	t.Run("loose end in the full table", func(t *testing.T) {
		h := newHarness(t)
		_, feat := markRepo(h)
		closeWith(t, h, feat, promiseMsg)
		r := h.run("list", "--full")
		r.mustCode(t, 0)
		mustContain(t, "wt list --full", r.stdout, pausedGlyph+` "Queda pendiente el test de expiración d…"`)
		r = h.run("list")
		if strings.Contains(r.stdout, "Queda") || !strings.Contains(r.stdout, pausedGlyph) {
			t.Errorf("wt list:\n%s", r.stdout)
		}
	})
	t.Run("loose end not shown", func(t *testing.T) {
		h := newHarness(t)
		_, feat := markRepo(h)
		mustBeSilent(t, h.hook(stopInput(feat, promiseMsg, ""), "claude", "stop"))
		r := h.run("list", "--full")
		if strings.Contains(r.stdout, "Queda") || !strings.Contains(r.stdout, "💬") {
			t.Errorf("wt list --full:\n%s", r.stdout)
		}
	})
	t.Run("brief with a loose end", func(t *testing.T) {
		h := newHarness(t)
		_, feat := markRepo(h)
		closeWith(t, h, feat, promiseMsg)
		r := h.run("session", "show", "feat")
		r.mustCode(t, 0)
		mustContain(t, "brief", r.stdout, "marker    "+pausedGlyph+` "`+promiseText+`"`)
	})
	t.Run("loose end in the line", func(t *testing.T) {
		h := newHarness(t)
		_, feat := markRepo(h)
		closeWith(t, h, feat, questionMsg)
		h.cwd = feat
		r := h.run("statusline", "--format", "{name} {marker} {loose_end}")
		r.mustCode(t, 0)
		if r.stdout != "feat 💬 ¿Borro las notas viejas o las archivo?\n" {
			t.Errorf("stdout %q", r.stdout)
		}
		r = h.run("statusline")
		if r.stdout != "feat 💬\n" {
			t.Errorf("default line %q", r.stdout)
		}
	})
	t.Run("resume accepts the variable", func(t *testing.T) {
		h := newHarness(t)
		h.repo()
		h.userConfig("[agents.claude]\ncommand = [\"echo\", \"{loose_end}\"]\n")
		h.run("config", "list").mustCode(t, 0)
	})
}

func TestLooseEndInAHook(t *testing.T) {
	defer cli.RunBackgroundInProcess()()
	h := newHarness(t)
	repo, feat := removeRepo(h)
	h.cwd = repo
	h.now = time.Date(2026, 11, 29, 22, 30, 0, 0, time.UTC)
	closeWith(t, h, feat, promiseMsg)
	h.hooks("", hookLine("pre-remove", "echo {loose_end} > {repo_path}/end.txt"))
	h.run("remove", "feat", "--force").mustCode(t, 0)
	if got := fileText(t, filepath.Join(repo, "end.txt")); got != promiseText {
		t.Errorf("end.txt = %q", got)
	}
}

func TestLooseEndInAnAlias(t *testing.T) {
	skipOnWindows(t)
	h := newHarness(t)
	_, feat := markRepo(h)
	h.userConfig("[aliases]\nend = \"echo {loose_end}\"\n")
	closeWith(t, h, feat, promiseMsg)
	h.cwd = feat
	r := h.run("end")
	r.mustCode(t, 0)
	if r.stdout != promiseText+"\n" {
		t.Errorf("stdout = %q", r.stdout)
	}
}

func TestHelpOfLooseEnds(t *testing.T) {
	h := newHarness(t)
	r := h.run("agent", "--help")
	r.mustCode(t, 0)
	mustContain(t, "wt agent -h", r.stdout, "StopFailure", pausedGlyph, "💬", cutGlyph, "{loose_end}", "wt agent install claude")
	r = h.run("list", "--help")
	mustContain(t, "wt list -h", r.stdout, "--full", pausedGlyph, "40")
	r = h.run("statusline", "--help")
	mustContain(t, "wt statusline -h", r.stdout, "{loose_end}")
	r = h.run("config", "--help")
	mustContain(t, "wt config -h", r.stdout, "{loose_end}")
}
