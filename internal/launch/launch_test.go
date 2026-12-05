package launch

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/jMautone/worktree-manager/internal/config"
)

var testLaunchers = map[string]Launcher{
	"code":  {Name: "code", Command: []string{"code", "{path}"}},
	"kitty": {Name: "kitty", Command: []string{"kitty", "--directory", "{path}", "{argv}"}},
	"rec":   {Name: "rec", Plugin: "rec"},
	"warp":  {Name: "warp", Preset: "warp"},
}

func TestTerminalAndEditor(t *testing.T) {
	for name, want := range map[string][2]bool{
		"code":  {false, true},
		"kitty": {true, true},
		"rec":   {true, true},
		"warp":  {true, false},
	} {
		l := testLaunchers[name]
		if l.Terminal() != want[0] || l.Editor() != want[1] {
			t.Errorf("%s: Terminal %v, Editor %v; want %v", name, l.Terminal(), l.Editor(), want)
		}
	}
}

func TestSelect(t *testing.T) {
	for _, tc := range []struct {
		name string
		mode Mode
		ok   bool
		msg  string
		hint string
	}{
		{"warp", ModeTerminal, true, "", ""},
		{"kitty", ModeEditor, true, "", ""},
		{"rec", ModeEditor, true, "", ""},
		{"wrap", ModeTerminal, false, `unknown launcher "wrap"`, "defined launchers: code, kitty, rec, warp"},
		{"code", ModeTerminal, false, "{argv}", "--editor=code"},
		{"warp", ModeEditor, false, "not an editor", "--in warp"},
	} {
		l, err := Select(testLaunchers, tc.name, tc.mode)
		if tc.ok {
			if err != nil || l.Name != tc.name {
				t.Errorf("%s %s: %v, %v", tc.mode.Flag(), tc.name, l, err)
			}
			continue
		}
		var ue *UsageError
		if !errors.As(err, &ue) || !strings.Contains(ue.Msg, tc.msg) || !strings.Contains(ue.Hint, tc.hint) {
			t.Errorf("%s %s: %v (%+v)", tc.mode.Flag(), tc.name, err, ue)
		}
	}
	if _, err := Select(nil, "x", ModeTerminal); err == nil || !strings.Contains(err.(*UsageError).Hint, "no launcher is defined") {
		t.Errorf("no launchers: %v", err)
	}
}

func TestPresets(t *testing.T) {
	for goos, want := range map[string]map[string]any{
		"darwin":  {"terminal": map[string]any{"preset": "terminal"}, "warp": map[string]any{"preset": "warp"}},
		"windows": {"pwsh": map[string]any{"preset": "pwsh"}, "warp": map[string]any{"preset": "warp"}},
		"linux":   {},
	} {
		if got := Presets(goos)[Table]; !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v, want %v", goos, got, want)
		}
	}
}

func TestFromConfig(t *testing.T) {
	cfg, err := config.Resolve(config.Keys("darwin"),
		config.Layer{Source: config.SourceDefault, Values: Presets("darwin")},
		config.Layer{Source: config.SourceUser, Origin: "/u", Values: map[string]any{Table: map[string]any{
			"code": map[string]any{"command": []any{"code", "{path}"}},
			"warp": map[string]any{"plugin": "mywarp"},
		}}})
	if err != nil {
		t.Fatal(err)
	}
	got := FromConfig(cfg)
	want := map[string]Launcher{
		"code":     {Name: "code", Command: []string{"code", "{path}"}},
		"terminal": {Name: "terminal", Preset: "terminal", Command: []string{}},
		"warp":     {Name: "warp", Plugin: "mywarp", Command: []string{}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("FromConfig = %+v", got)
	}
}
