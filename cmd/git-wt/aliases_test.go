package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jMautone/worktree-manager/internal/testutil"
)

// Scenario "Arguments kept whole (macOS, Linux)" of aliases-plugins, with
// the real binary and a program that prints its arguments.
func TestAliasArgumentsKeptWhole(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh's quoting; see TestAliasOnWindows")
	}
	sb := testutil.New(t)
	userConfig(t, sb, "[aliases]\np = '"+printArgs+" {args}'\n")
	r := wt(t, sb, sb.Root, "p", "a b", "$HOME", "it's", "--json")
	if r.code != 0 {
		t.Fatalf("exit %d\nstderr:\n%s", r.code, r.stderr)
	}
	if want := "a b\n$HOME\nit's\n--json\n"; r.stdout != want {
		t.Errorf("stdout = %q, want %q", r.stdout, want)
	}
}

// Scenarios "Arguments kept whole (Windows)", "Exit code (Windows)" and
// "Batch file (Windows)" of aliases-plugins.
func TestAliasOnWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows only")
	}
	t.Run("arguments kept whole", func(t *testing.T) {
		sb := testutil.New(t)
		userConfig(t, sb, "[aliases]\np = '"+printArgs+" {args}'\n")
		r := wt(t, sb, sb.Root, "p", "a b", "a&b", `say "hi"`)
		if r.code != 0 {
			t.Fatalf("exit %d\nstderr:\n%s", r.code, r.stderr)
		}
		if got, want := strings.ReplaceAll(r.stdout, "\r\n", "\n"), "a b\na&b\nsay \"hi\"\n"; got != want {
			t.Errorf("stdout = %q, want %q", got, want)
		}
	})
	t.Run("exit code", func(t *testing.T) {
		sb := testutil.New(t)
		userConfig(t, sb, "[aliases]\nfail = \"exit /b 4\"\n")
		if r := wt(t, sb, sb.Root, "fail"); r.code != 4 {
			t.Errorf("exit %d, want 4\nstderr:\n%s", r.code, r.stderr)
		}
	})
	t.Run("batch file", func(t *testing.T) {
		sb := testutil.New(t)
		bin := sb.Path("bin")
		if err := os.MkdirAll(bin, 0o755); err != nil {
			t.Fatal(err)
		}
		sb.WriteFile(filepath.Join(bin, "wt-hi.cmd"), "@echo off\r\necho hi %1\r\n")
		sb.Setenv("PATH", bin+";"+sb.Getenv("PATH"))
		r := wt(t, sb, sb.Root, "hi", "there")
		if r.code != 0 {
			t.Fatalf("exit %d\nstderr:\n%s", r.code, r.stderr)
		}
		if got := strings.TrimSpace(r.stdout); got != "hi there" {
			t.Errorf("stdout = %q", got)
		}
	})
}
