package launch

import (
	"testing"
)

// The presets' files and command lines, for each OS, from any OS. Opening
// a real terminal is checked by hand (tasks 6.2 and 6.3).

func TestPresetTerminal(t *testing.T) {
	a, err := Plan(Request{
		Launcher: Launcher{Name: "terminal", Preset: "terminal"},
		Values:   map[string]string{"repo": "api", "name": "feat", "path": "/src/it's here", "title": "api:feat"},
		Argv:     []string{"/opt/wt/git-wt", "-C", "/src/it's here", "session", "run", "@", "--agent=claude"},
		Env:      Env{GOOS: "darwin", TempDir: "/var/folders/x/T/", Suffix: "abc123"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if a.Kind != Preset || len(a.Files) != 1 {
		t.Fatalf("Plan = %+v", a)
	}
	f := a.Files[0]
	want := `#!/bin/sh
rm -f -- "$0"
printf '\033]0;%s\007' api:feat
cd -- '/src/it'\''s here' || exit
exec /opt/wt/git-wt -C '/src/it'\''s here' session run @ --agent=claude
`
	if f.Path != "/var/folders/x/T/wt-launch-abc123.command" || f.Mode != 0o700 || f.Content != want {
		t.Errorf("file %s (%o):\n%s\nwant:\n%s", f.Path, f.Mode, f.Content, want)
	}
	if a.Line != "open -a Terminal /var/folders/x/T/wt-launch-abc123.command" {
		t.Errorf("line %q", a.Line)
	}
}

func TestPresetWarpMacOS(t *testing.T) {
	a, err := Plan(Request{
		Launcher: Launcher{Name: "warp", Preset: "warp"},
		Values:   map[string]string{"repo": "api", "name": "feat/x", "path": "/src/api.worktrees/feat-x", "title": "api:feat/x"},
		Argv:     []string{"/opt/wt/git-wt", "-C", "/src/api.worktrees/feat-x", "session", "run", "@", "--no-agent"},
		Env:      Env{GOOS: "darwin", Home: "/Users/n"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := `---
name: "wt api:feat/x"
windows:
  - tabs:
      - title: "api:feat/x"
        layout:
          cwd: "/src/api.worktrees/feat-x"
          commands:
            - exec: "exec /opt/wt/git-wt -C /src/api.worktrees/feat-x session run @ --no-agent"
`
	f := a.Files[0]
	if f.Path != "/Users/n/.warp/launch_configurations/wt-api-feat-x.yaml" || f.Content != want {
		t.Errorf("file %s:\n%s\nwant:\n%s", f.Path, f.Content, want)
	}
	if a.Line != "open warp://launch/wt-api-feat-x.yaml" {
		t.Errorf("line %q", a.Line)
	}
}

func TestPresetWarpWindows(t *testing.T) {
	a, err := Plan(Request{
		Launcher: Launcher{Name: "warp", Preset: "warp"},
		Values:   map[string]string{"repo": "api", "name": "feat", "path": `C:\src\O'Brien\feat`, "title": "api:feat"},
		Argv:     []string{`C:\Program Files\wt\git-wt.exe`, "-C", `C:\src\O'Brien\feat`, "session", "run", "@", "--agent=claude"},
		Env:      Env{GOOS: "windows", AppData: `C:\Users\n\AppData\Roaming`},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "---\n" +
		"name: \"wt api:feat\"\n" +
		"windows:\n" +
		"  - tabs:\n" +
		"      - title: \"api:feat\"\n" +
		"        layout:\n" +
		"          cwd: \"C:\\\\src\\\\O'Brien\\\\feat\"\n" +
		"          commands:\n" +
		"            - exec: \"& 'C:\\\\Program Files\\\\wt\\\\git-wt.exe' '-C' 'C:\\\\src\\\\O''Brien\\\\feat' 'session' 'run' '@' '--agent=claude'\"\n"
	f := a.Files[0]
	if f.Path != `C:\Users\n\AppData\Roaming\warp\Warp\data\launch_configurations\wt-api-feat.yaml` || f.Content != want {
		t.Errorf("file %s:\n%s\nwant:\n%s", f.Path, f.Content, want)
	}
	if a.Line != "rundll32 url.dll,FileProtocolHandler warp://launch/wt-api-feat.yaml" {
		t.Errorf("line %q", a.Line)
	}
}

func TestPresetPwsh(t *testing.T) {
	a, err := Plan(Request{
		Launcher: Launcher{Name: "pwsh", Preset: "pwsh"},
		Values:   map[string]string{"repo": "api", "name": "feat", "path": `C:\src\a & b`, "title": "api:feat"},
		Argv:     []string{`C:\Program Files\wt\git-wt.exe`, "-C", `C:\src\a & b`, "session", "run", "@", "--agent=claude"},
		Env:      Env{GOOS: "windows"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := `start "api:feat" /D "C:\src\a & b" "C:\Program Files\wt\git-wt.exe" -C "C:\src\a & b" session run @ --agent=claude`
	if len(a.Files) != 0 || a.Line != want {
		t.Errorf("line %s\nwant %s", a.Line, want)
	}
}

func TestPresetOfAnotherOS(t *testing.T) {
	a, err := Plan(Request{Launcher: Launcher{Name: "mac", Preset: "terminal"}, Values: map[string]string{}, Env: Env{GOOS: "linux"}})
	if err != nil || a.Kind != Preset || a.Line != "" || len(a.Files) != 0 {
		t.Errorf("Plan = %+v, %v", a, err)
	}
	if Preflight(a, "linux", nil) == nil {
		t.Error("Preflight passed")
	}
}
