package integration

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func mustLookup(t *testing.T, name string) Integration {
	t.Helper()
	in, ok := Lookup(name)
	if !ok {
		t.Fatalf("no integration %s", name)
	}
	return in
}

// decode reads data as plain JSON, for assertions.
func decode(t *testing.T, data []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("%v in\n%s", err, data)
	}
	return m
}

// handlers are the handlers of event in a decoded shared file.
func handlers(t *testing.T, m map[string]any, event string) []map[string]any {
	t.Helper()
	var out []map[string]any
	groups, _ := m["hooks"].(map[string]any)[event].([]any)
	for _, g := range groups {
		for _, h := range g.(map[string]any)["hooks"].([]any) {
			out = append(out, h.(map[string]any))
		}
	}
	return out
}

func TestNames(t *testing.T) {
	if got := Names(); !reflect.DeepEqual(got, []string{"claude", "codex", "copilot", "gemini", "opencode"}) {
		t.Errorf("Names = %v", got)
	}
	if _, ok := Lookup("aider"); ok {
		t.Error("aider has an integration")
	}
}

func TestFiles(t *testing.T) {
	home := filepath.FromSlash("/h")
	none := func(string) string { return "" }
	env := map[string]string{"CODEX_HOME": filepath.FromSlash("/c"), "COPILOT_HOME": filepath.FromSlash("/p")}
	set := func(k string) string { return env[k] }
	for _, tt := range []struct {
		name      string
		want, env string
	}{
		{"claude", "/h/.claude/settings.json", "/h/.claude/settings.json"},
		{"codex", "/h/.codex/hooks.json", "/c/hooks.json"},
		{"copilot", "/h/.copilot/hooks/wt.json", "/p/hooks/wt.json"},
		{"gemini", "/h/.gemini/settings.json", "/h/.gemini/settings.json"},
		{"opencode", "/h/.config/opencode/plugins/wt.js", "/h/.config/opencode/plugins/wt.js"},
	} {
		in := mustLookup(t, tt.name)
		if got := in.File(home, none); got != filepath.FromSlash(tt.want) {
			t.Errorf("%s: %s", tt.name, got)
		}
		if got := in.File(home, set); got != filepath.FromSlash(tt.env) {
			t.Errorf("%s with env: %s", tt.name, got)
		}
	}
}

func TestInstallSharedFiles(t *testing.T) {
	for _, tt := range []struct {
		name     string
		events   []string
		wtEvents []string
		timeout  map[string]float64
	}{
		{"claude", []string{"SessionStart", "UserPromptSubmit", "Stop", "StopFailure", "SessionEnd"},
			[]string{Start, Prompt, Stop, Failure, End}, map[string]float64{"Stop": 5, "StopFailure": 5, "SessionEnd": 5}},
		{"codex", []string{"SessionStart", "UserPromptSubmit", "Stop", "SessionEnd"},
			[]string{Start, Prompt, Stop, End}, map[string]float64{"Stop": 5, "SessionEnd": 3}},
		{"gemini", []string{"SessionStart", "BeforeAgent", "AfterAgent", "SessionEnd"},
			[]string{Start, Prompt, Stop, End}, map[string]float64{"AfterAgent": 5000}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			in := mustLookup(t, tt.name)
			out, res, err := Install(in, nil)
			if err != nil || res != Installed {
				t.Fatalf("Install = %v, %v", res, err)
			}
			m := decode(t, out)
			if got := len(m["hooks"].(map[string]any)); got != len(tt.events) {
				t.Errorf("%d events in\n%s", got, out)
			}
			wtEvent := tt.wtEvents
			for i, ev := range tt.events {
				hs := handlers(t, m, ev)
				if len(hs) != 1 || hs[0]["type"] != "command" || hs[0]["command"] != Line(tt.name, wtEvent[i]) {
					t.Errorf("%s: %v", ev, hs)
				}
				if want, ok := tt.timeout[ev]; ok && hs[0]["timeout"] != want {
					t.Errorf("%s: timeout %v, want %v", ev, hs[0]["timeout"], want)
				}
				if tt.name == "codex" && hs[0]["commandWindows"] != hs[0]["command"] {
					t.Errorf("%s: commandWindows %v", ev, hs[0]["commandWindows"])
				}
			}
			if !strings.HasPrefix(string(out), "{\n  \"hooks\": {\n    \"") || !strings.HasSuffix(string(out), "}\n") {
				t.Errorf("format:\n%s", out)
			}
			if st, err := Status(in, out); st != Current || err != nil {
				t.Errorf("Status = %v, %v", st, err)
			}
		})
	}
}

func TestInstallKeepsTheRest(t *testing.T) {
	in := mustLookup(t, "claude")
	cur := []byte(`{"model": "opus", "hooks": {"Stop": [{"hooks": [{"type": "command", "command": "say done"}]}], "PreToolUse": [{"matcher": "Bash", "hooks": []}]}, "z": 1.0}`)
	out, res, err := Install(in, cur)
	if err != nil || res != Installed {
		t.Fatalf("Install = %v, %v", res, err)
	}
	s := string(out)
	if !strings.HasPrefix(s, "{\n  \"model\": \"opus\",\n  \"hooks\": {\n    \"Stop\": [") || !strings.Contains(s, "\"z\": 1.0\n}") {
		t.Errorf("order or values lost:\n%s", s)
	}
	m := decode(t, out)
	hs := handlers(t, m, "Stop")
	if len(hs) != 2 || hs[0]["command"] != "say done" || hs[1]["command"] != "git-wt agent hook claude stop" {
		t.Errorf("Stop handlers = %v", hs)
	}
	if _, ok := m["hooks"].(map[string]any)["PreToolUse"]; !ok {
		t.Error("PreToolUse lost")
	}

	// Twice: unchanged, the same bytes.
	again, res, err := Install(in, out)
	if err != nil || res != Unchanged || string(again) != string(out) {
		t.Errorf("second Install = %v, %v", res, err)
	}

	// A hook of the user added after ours does not make it outdated.
	o, _ := parseObject(out)
	hv, _ := o.get("hooks")
	hooks := hv.(object)
	sv, _ := hooks.get("Stop")
	hooks = hooks.set("Stop", append(sv.([]any), object{{"hooks", []any{object{{"type", "command"}, {"command", "say later"}}}}}))
	withUser := format(o.set("hooks", hooks))
	if st, _ := Status(in, withUser); st != Current {
		t.Errorf("Status = %v", st)
	}
	if _, res, _ := Install(in, withUser); res != Unchanged {
		t.Errorf("Install after a hook of the user = %v", res)
	}

	// Uninstall leaves the rest as it was.
	back, res, err := Uninstall(in, out)
	if err != nil || res != Removed {
		t.Fatalf("Uninstall = %v, %v", res, err)
	}
	mb := decode(t, back)
	hb := handlers(t, mb, "Stop")
	if len(hb) != 1 || hb[0]["command"] != "say done" {
		t.Errorf("Stop after uninstall = %v", hb)
	}
	if _, ok := mb["hooks"].(map[string]any)["SessionStart"]; ok {
		t.Errorf("SessionStart kept:\n%s", back)
	}
	if _, ok := mb["hooks"].(map[string]any)["PreToolUse"]; !ok {
		t.Errorf("PreToolUse lost:\n%s", back)
	}
}

func TestUninstallLeavesOtherKeys(t *testing.T) {
	in := mustLookup(t, "claude")
	out, _, _ := Install(in, []byte(`{"model": "opus"}`))
	back, res, err := Uninstall(in, out)
	if err != nil || res != Removed || string(back) != "{\n  \"model\": \"opus\"\n}\n" {
		t.Errorf("Uninstall = %q, %v, %v", back, res, err)
	}
	if _, res, _ := Uninstall(in, back); res != NotInstalled {
		t.Errorf("second Uninstall = %v", res)
	}
	if b, res, _ := Uninstall(in, nil); res != NotInstalled || b != nil {
		t.Errorf("Uninstall of nothing = %v", res)
	}
	if st, _ := Status(in, back); st != Absent {
		t.Errorf("Status = %v", st)
	}
}

func TestOlderEntries(t *testing.T) {
	in := mustLookup(t, "gemini")
	cur := []byte(`{"hooks": {"AfterAgent": [{"hooks": [{"type": "command", "command": "git-wt agent hook gemini old-event"}]}]}}`)
	if st, _ := Status(in, cur); st != Outdated {
		t.Errorf("Status = %v", st)
	}
	out, res, err := Install(in, cur)
	if err != nil || res != Updated {
		t.Fatalf("Install = %v, %v", res, err)
	}
	if strings.Contains(string(out), "old-event") {
		t.Errorf("old entry kept:\n%s", out)
	}
	if hs := handlers(t, decode(t, out), "AfterAgent"); len(hs) != 1 {
		t.Errorf("AfterAgent = %v", hs)
	}
}

func TestBrokenSharedFiles(t *testing.T) {
	in := mustLookup(t, "claude")
	for _, cur := range []string{`{ "model": `, `[]`, `{"hooks": []}`, `{"hooks": "x"}`, ``} {
		if _, _, err := Install(in, []byte(cur)); err == nil {
			t.Errorf("Install(%q): no error", cur)
		}
		if _, _, err := Uninstall(in, []byte(cur)); err == nil {
			t.Errorf("Uninstall(%q): no error", cur)
		}
		if _, err := Status(in, []byte(cur)); err == nil {
			t.Errorf("Status(%q): no error", cur)
		}
	}
}

func TestOwnedFiles(t *testing.T) {
	copilot := mustLookup(t, "copilot")
	out, res, err := Install(copilot, nil)
	if err != nil || res != Installed {
		t.Fatalf("Install = %v, %v", res, err)
	}
	want := `{
  "version": 1,
  "hooks": {
    "sessionStart": [
      {
        "type": "command",
        "bash": "git-wt agent hook copilot start",
        "powershell": "git-wt agent hook copilot start",
        "timeoutSec": 5
      }
    ],
    "userPromptSubmitted": [
      {
        "type": "command",
        "bash": "git-wt agent hook copilot prompt",
        "powershell": "git-wt agent hook copilot prompt",
        "timeoutSec": 5
      }
    ],
    "agentStop": [
      {
        "type": "command",
        "bash": "git-wt agent hook copilot stop",
        "powershell": "git-wt agent hook copilot stop",
        "timeoutSec": 5
      }
    ],
    "sessionEnd": [
      {
        "type": "command",
        "bash": "git-wt agent hook copilot end",
        "powershell": "git-wt agent hook copilot end",
        "timeoutSec": 5
      }
    ]
  }
}
`
	if string(out) != want {
		t.Errorf("copilot file:\n%s", out)
	}
	if _, res, _ := Install(copilot, out); res != Unchanged {
		t.Errorf("second Install = %v", res)
	}
	if _, res, _ := Install(copilot, []byte("{}")); res != Updated {
		t.Errorf("Install over another = %v", res)
	}
	for cur, st := range map[string]State{"": Current, "{}": Outdated} {
		b := out
		if cur != "" {
			b = []byte(cur)
		}
		if got, _ := Status(copilot, b); got != st {
			t.Errorf("Status(%q) = %v", cur, got)
		}
	}
	if b, res, _ := Uninstall(copilot, out); res != Removed || b != nil {
		t.Errorf("Uninstall = %v, %v", b, res)
	}
	if _, res, _ := Uninstall(copilot, nil); res != NotInstalled {
		t.Errorf("Uninstall of nothing = %v", res)
	}

	opencode := mustLookup(t, "opencode")
	js, res, _ := Install(opencode, nil)
	if res != Installed {
		t.Errorf("Install = %v", res)
	}
	for _, s := range []string{"git-wt agent hook opencode", `"session.created"`, `"session.idle"`, `"chat.message"`, `hook("start"`, `hook("stop"`, `hook("prompt"`} {
		if !strings.Contains(string(js), s) {
			t.Errorf("wt.js lacks %s", s)
		}
	}
	if _, ok := opencode.Events[End]; ok {
		t.Error("opencode has an end event")
	}
}

func TestClaudeWithoutStopFailure(t *testing.T) {
	in := mustLookup(t, "claude")
	full, _, _ := Install(in, nil)
	m := decode(t, full)
	delete(m["hooks"].(map[string]any), "StopFailure")
	old, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if st, _ := Status(in, old); st != Outdated {
		t.Errorf("Status without StopFailure = %v", st)
	}
	out, res, err := Install(in, old)
	if err != nil || res != Updated {
		t.Fatalf("Install = %v, %v", res, err)
	}
	if hs := handlers(t, decode(t, out), "StopFailure"); len(hs) != 1 || hs[0]["command"] != Line("claude", Failure) {
		t.Errorf("StopFailure = %v", hs)
	}
}

func TestFailureOnlyForClaude(t *testing.T) {
	for _, name := range Names() {
		_, ok := mustLookup(t, name).Events[Failure]
		if ok != (name == "claude") {
			t.Errorf("%s maps failure: %v", name, ok)
		}
	}
}
