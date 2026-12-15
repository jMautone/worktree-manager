package agent

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestPresetPrompts(t *testing.T) {
	agents := FromConfig(resolve(t, nil))
	want := map[string][]string{
		"claude":   {"{prompt}"},
		"codex":    {"{prompt}"},
		"copilot":  {"--interactive", "{prompt}"},
		"gemini":   {"--prompt-interactive", "{prompt}"},
		"opencode": {"--prompt", "{prompt}"},
	}
	for name, w := range want {
		if got := agents[name].Prompt; !reflect.DeepEqual(got, w) {
			t.Errorf("%s prompt = %q, want %q", name, got, w)
		}
	}
}

func TestCheckTask(t *testing.T) {
	for _, tc := range []struct {
		name, task string
		ok         bool
	}{
		{"word", "fix the login", true},
		{"two lines and a tab", "fix it\n\tthen test\r\nand push", true},
		{"quotes and operators", `say "hi" && it's done | 100%`, true},
		{"longest", strings.Repeat("a", MaxTask), true},
		{"too long", strings.Repeat("a", MaxTask+1), false},
		{"empty", "", false},
		{"only whitespace", " \n\t", false},
		{"escape", "fix \x1b[31m it", false},
		{"lone carriage return", "fix\rit", false},
		{"nul", "fix\x00it", false},
		{"option", "--dangerously-skip-permissions", false},
		{"dash", "-fix", false},
		{"invalid UTF-8", "fix \xff", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := CheckTask(tc.task)
			if (err == nil) != tc.ok {
				t.Fatalf("CheckTask = %v, want ok %v", err, tc.ok)
			}
			var ue *UsageError
			if err != nil && !errors.As(err, &ue) {
				t.Errorf("error %T is not a usage error", err)
			}
		})
	}
}

func TestWithTask(t *testing.T) {
	a := Agent{Name: "echo", Command: []string{"echo"}, Context: []string{"--ctx", "{context_file}"}, Prompt: []string{"do", "{prompt}"}}
	got, err := WithTask(a.Command, a, true)
	if err != nil || !reflect.DeepEqual(got, []string{"echo", "--ctx", "{context_file}", "do", "{prompt}"}) {
		t.Errorf("with context = %q, %v", got, err)
	}
	got, err = WithTask(a.Command, a, false)
	if err != nil || !reflect.DeepEqual(got, []string{"echo", "do", "{prompt}"}) {
		t.Errorf("without context = %q, %v", got, err)
	}
	if !reflect.DeepEqual(a.Command, []string{"echo"}) {
		t.Errorf("WithTask changed the command: %q", a.Command)
	}
	_, err = WithTask([]string{"aider"}, Agent{Name: "aider", Command: []string{"aider"}}, false)
	var ue *UsageError
	if !errors.As(err, &ue) || !strings.Contains(ue.Msg, "aider") || !strings.Contains(ue.Hint, "agents.aider.prompt") {
		t.Errorf("no prompt: %v", err)
	}
	rendered, err := Argv([]string{"do", "{prompt}", "{branch}"}, map[string]string{"prompt": "fix it", "branch": "feat"})
	if err != nil || !reflect.DeepEqual(rendered, []string{"do", "fix it", "feat"}) {
		t.Errorf("Argv = %q, %v", rendered, err)
	}
}

func TestTaskForGOOS(t *testing.T) {
	task := "a\nb\r\nc\td"
	if got := TaskForGOOS(task, "linux"); got != task {
		t.Errorf("linux: %q", got)
	}
	if got := TaskForGOOS(task, "darwin"); got != task {
		t.Errorf("darwin: %q", got)
	}
	if got := TaskForGOOS(task, "windows"); got != "a b c\td" {
		t.Errorf("windows: %q", got)
	}
}
