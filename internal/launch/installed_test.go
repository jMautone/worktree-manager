package launch

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestInstalled(t *testing.T) {
	home := filepath.Join(string(filepath.Separator)+"Users", "me")
	userWarp := filepath.Join(home, "Applications", "Warp.app")
	exists := func(dirs ...string) func(string) bool {
		return func(p string) bool {
			for _, d := range dirs {
				if p == d {
					return true
				}
			}
			return false
		}
	}
	lookPath := func(found bool) func(string) (string, error) {
		return func(name string) (string, error) {
			if found {
				return `C:\Program Files\PowerShell\7\` + name + ".exe", nil
			}
			return "", errors.New("not found")
		}
	}
	scheme := func(ok bool) func(string) bool { return func(string) bool { return ok } }
	for _, tc := range []struct {
		name, preset string
		env          InstallEnv
		where        string
		ok           bool
	}{
		{"terminal on macOS", "terminal", InstallEnv{GOOS: "darwin"}, "Terminal", true},
		{"terminal on Windows", "terminal", InstallEnv{GOOS: "windows"}, "", false},
		{"warp in /Applications", "warp", InstallEnv{GOOS: "darwin", Home: home, Exists: exists("/Applications/Warp.app")}, "/Applications/Warp.app", true},
		{"warp in the user's Applications", "warp", InstallEnv{GOOS: "darwin", Home: home, Exists: exists(userWarp)}, userWarp, true},
		{"warp not on macOS", "warp", InstallEnv{GOOS: "darwin", Home: home, Exists: exists()}, "/Applications/Warp.app or " + userWarp, false},
		{"warp without home", "warp", InstallEnv{GOOS: "darwin", Exists: exists()}, "/Applications/Warp.app", false},
		{"warp registered on Windows", "warp", InstallEnv{GOOS: "windows", URIScheme: scheme(true)}, "warp://", true},
		{"warp not registered", "warp", InstallEnv{GOOS: "windows", URIScheme: scheme(false)}, "the URI scheme warp://", false},
		{"warp on Linux", "warp", InstallEnv{GOOS: "linux"}, "", false},
		{"pwsh found", "pwsh", InstallEnv{GOOS: "windows", LookPath: lookPath(true)}, `C:\Program Files\PowerShell\7\pwsh.exe`, true},
		{"pwsh not found", "pwsh", InstallEnv{GOOS: "windows", LookPath: lookPath(false)}, "pwsh", false},
		{"pwsh on macOS", "pwsh", InstallEnv{GOOS: "darwin"}, "", false},
	} {
		where, ok := Installed(tc.preset, tc.env)
		if where != tc.where || ok != tc.ok {
			t.Errorf("%s: %q, %v; want %q, %v", tc.name, where, ok, tc.where, tc.ok)
		}
	}
}
