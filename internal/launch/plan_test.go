package launch

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestSessionArgv(t *testing.T) {
	base := []string{"/bin/git-wt", "-C", "/src/a b", "session", "run", "@"}
	for _, tc := range []struct {
		a    Agent
		tail []string
	}{
		{Agent{Name: "claude"}, []string{"--agent=claude"}},
		{Agent{Name: "claude", Fresh: true}, []string{"--agent=claude", "--fresh"}},
		{Agent{Name: "claude", PromptFile: "/r/.git/wt/prompts/x 1.txt"}, []string{"--agent=claude", "--fresh", "--prompt-file=/r/.git/wt/prompts/x 1.txt"}},
		{Agent{Name: "claude", Fresh: true, PromptFile: "/p.txt"}, []string{"--agent=claude", "--fresh", "--prompt-file=/p.txt"}},
		{Agent{}, []string{"--no-agent"}},
	} {
		if got := SessionArgv("/bin/git-wt", "/src/a b", tc.a); !reflect.DeepEqual(got, append(append([]string{}, base...), tc.tail...)) {
			t.Errorf("%+v: %q", tc.a, got)
		}
	}
	if got := Title("api", "feat"); got != "api:feat" {
		t.Errorf("Title = %q", got)
	}
}

func values(path string) map[string]string {
	return map[string]string{"repo": "api", "name": "feat", "path": path, "title": "api:feat", "branch": "feat"}
}

var argv = []string{"/opt/wt/git-wt", "-C", "/src/api.worktrees/feat", "session", "run", "@", "--agent=claude"}

func TestPlanCommand(t *testing.T) {
	kitty := Launcher{Name: "kitty", Command: []string{"kitty", "--title", "{title}", "--directory", "{path}", "{argv}"}}
	a, err := Plan(Request{Launcher: kitty, Values: values("/src/my repo"), Argv: argv, Log: "/l/launch.log", Env: Env{GOOS: "darwin"}})
	if err != nil {
		t.Fatal(err)
	}
	want := "kitty --title api:feat --directory '/src/my repo' /opt/wt/git-wt -C /src/api.worktrees/feat session run @ --agent=claude"
	if a.Kind != Detached || a.Program != "kitty" || a.Line != want || a.Log != "/l/launch.log" || a.Title != "api:feat" {
		t.Errorf("Plan = %+v\nwant line %s", a, want)
	}

	// An editor gets no argv, even with {argv}.
	a, _ = Plan(Request{Launcher: kitty, Mode: ModeEditor, Values: values("/src/feat"), Argv: argv, Env: Env{GOOS: "darwin"}})
	if a.Line != "kitty --title api:feat --directory /src/feat" {
		t.Errorf("editor line %q", a.Line)
	}

	// On Windows the line is cmd.exe's, each word one argument.
	code := Launcher{Name: "code", Command: []string{"code", "{path}"}}
	a, _ = Plan(Request{Launcher: code, Mode: ModeEditor, Values: values(`C:\src\a & b`), Env: Env{GOOS: "windows"}})
	if a.Line != `code "C:\src\a & b"` {
		t.Errorf("windows line %q", a.Line)
	}
}

func TestPlanPlugin(t *testing.T) {
	rec := Launcher{Name: "r", Plugin: "rec"}
	session := json.RawMessage(`{"schema":"wt.session.v1","name":"feat"}`)
	a, err := Plan(Request{Launcher: rec, Values: values("/src/feat"), Argv: argv, Session: session, Env: Env{GOOS: "linux"}})
	if err != nil {
		t.Fatal(err)
	}
	if a.Kind != Plugin || a.Program != "wt-launch-rec" || a.Line != "wt-launch-rec" {
		t.Errorf("Plan = %+v", a)
	}
	var doc map[string]any
	if err := json.Unmarshal(a.Doc, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["schema"] != "wt.launch.v1" || doc["launcher"] != "r" || doc["path"] != "/src/feat" || doc["title"] != "api:feat" {
		t.Errorf("doc = %v", doc)
	}
	if got := doc["argv"].([]any); len(got) != len(argv) || got[6] != "--agent=claude" {
		t.Errorf("argv = %v", got)
	}
	if env := doc["env"].(map[string]any); len(env) != 0 {
		t.Errorf("env = %v", env)
	}
	if doc["session"].(map[string]any)["name"] != "feat" {
		t.Errorf("session = %v", doc["session"])
	}

	a, _ = Plan(Request{Launcher: rec, Mode: ModeEditor, Values: values("/src/feat"), Argv: argv, Env: Env{GOOS: "linux"}})
	if !strings.Contains(string(a.Doc), `"argv":[]`) {
		t.Errorf("editor doc %s", a.Doc)
	}
}

func TestPreflight(t *testing.T) {
	found := func(string) (string, error) { return "/bin/x", nil }
	missing := func(string) (string, error) { return "", errors.New("not found") }
	for _, tc := range []struct {
		a      Action
		goos   string
		look   func(string) (string, error)
		errHas []string
	}{
		{Action{Launcher: "x", Kind: Detached, Program: "wt-no-such-terminal"}, "linux", missing, []string{"x", "wt-no-such-terminal"}},
		{Action{Launcher: "x", Kind: Detached, Program: "kitty"}, "linux", found, nil},
		{Action{Launcher: "n", Kind: Plugin, Program: "wt-launch-none"}, "linux", missing, []string{"n", "wt-launch-none"}},
		{Action{Launcher: "mac", Kind: Preset, Preset: "terminal"}, "linux", found, []string{"mac", "terminal", "Linux"}},
		{Action{Launcher: "mac", Kind: Preset, Preset: "terminal"}, "darwin", missing, nil},
		{Action{Launcher: "p", Kind: Preset, Preset: "pwsh"}, "darwin", found, []string{"pwsh", "macOS"}},
	} {
		err := Preflight(tc.a, tc.goos, tc.look)
		if tc.errHas == nil {
			if err != nil {
				t.Errorf("%+v on %s: %v", tc.a, tc.goos, err)
			}
			continue
		}
		var le *Error
		if !errors.As(err, &le) {
			t.Errorf("%+v on %s: %v", tc.a, tc.goos, err)
			continue
		}
		for _, w := range tc.errHas {
			if !strings.Contains(le.Msg, w) {
				t.Errorf("%q does not contain %q", le.Msg, w)
			}
		}
	}
}
