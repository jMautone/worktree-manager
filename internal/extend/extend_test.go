package extend

import (
	"reflect"
	"testing"

	"github.com/jMautone/worktree-manager/internal/config"
	"github.com/jMautone/worktree-manager/internal/template"
)

func TestResolve(t *testing.T) {
	builtin := func(n string) bool { return n == "list" || n == "help" }
	aliases := map[string]string{"hi": "echo alias", "list": "echo mine"}
	path := map[string]string{"wt-hi": "/bin/wt-hi", "wt-pr": "/bin/wt-pr", "wt-list": "/bin/wt-list", "wt-launch-rec": "/bin/wt-launch-rec", "wt-Up": "/bin/wt-Up"}
	var searched []string
	find := func(p string) (string, bool) {
		searched = append(searched, p)
		v, ok := path[p]
		return v, ok
	}
	for _, tc := range []struct {
		name string
		want Resolution
	}{
		{"list", Resolution{Kind: Builtin, Name: "list"}},
		{"help", Resolution{Kind: Builtin, Name: "help"}},
		{"hi", Resolution{Kind: Alias, Name: "hi", Line: "echo alias"}},
		{"pr", Resolution{Kind: External, Name: "pr", Program: "/bin/wt-pr"}},
		{"launch-rec", Resolution{Kind: Unknown, Name: "launch-rec"}},
		{"Up", Resolution{Kind: Unknown, Name: "Up"}},
		{"nope", Resolution{Kind: Unknown, Name: "nope"}},
	} {
		if got := Resolve(tc.name, builtin, aliases, find); got != tc.want {
			t.Errorf("Resolve(%q) = %+v, want %+v", tc.name, got, tc.want)
		}
	}
	// The PATH is searched only for valid names that are not commands or
	// aliases.
	if want := []string{"wt-pr", "wt-nope"}; !reflect.DeepEqual(searched, want) {
		t.Errorf("searched %q, want %q", searched, want)
	}
}

func TestSuggest(t *testing.T) {
	cands := []string{"deploy", "dev", "doc", "release"}
	if got := Suggest("deplyo", cands); !reflect.DeepEqual(got, []string{"deploy"}) {
		t.Errorf("Suggest(deplyo) = %q", got)
	}
	if got := Suggest("de", cands); !reflect.DeepEqual(got, []string{"dev", "doc"}) {
		t.Errorf("Suggest(de) = %q", got)
	}
	if got := Suggest("xyzzy", cands); got != nil {
		t.Errorf("Suggest(xyzzy) = %q", got)
	}
	if got := Suggest("dev", cands); !reflect.DeepEqual(got, []string{"doc"}) {
		t.Errorf("Suggest(dev) = %q, want the others only", got)
	}
}

func TestAliasLine(t *testing.T) {
	values := map[string]string{"branch": "feat", "path": "/src/feat"}
	for _, tc := range []struct {
		src, goos string
		args      []string
		want      string
	}{
		{"echo {args}", "darwin", []string{"a b", "$HOME", "it's", "--json"}, `echo 'a b' '$HOME' 'it'\''s' --json`},
		{"echo {args}", "darwin", []string{"x"}, "echo x"},
		{"echo {args}", "darwin", nil, "echo "},
		{"echo [{args}]", "darwin", nil, "echo []"},
		{"echo said", "darwin", []string{"hi"}, "echo said hi"},
		{"echo said", "darwin", []string{"a b"}, "echo said 'a b'"},
		{"echo said", "darwin", nil, "echo said"},
		{"echo {args|lower}", "darwin", []string{"A", "B"}, "echo a b"},
		{"echo {branch} {branch|hash_port}", "darwin", nil, "echo feat 15681"},
		{"cd {path} && echo {args}", "linux", []string{""}, "cd /src/feat && echo ''"},
		{"p {args}", "windows", []string{"a b", "a&b", `say "hi"`}, `p "a b" "a&b" "say \"hi\""`},
		{"p {args}", "windows", []string{"%PATH%", "x"}, "p %PATH% x"},
		{"p", "windows", []string{"a|b"}, `p "a|b"`},
	} {
		tmpl, err := template.ParseVars(tc.src, config.AliasVars())
		if err != nil {
			t.Fatal(err)
		}
		if got := AliasLine(tmpl, values, tc.args, tc.goos); got != tc.want {
			t.Errorf("AliasLine(%q, %q, %s) = %s, want %s", tc.src, tc.args, tc.goos, got, tc.want)
		}
	}
}

func TestUsesWorktree(t *testing.T) {
	for src, want := range map[string]bool{
		"echo hi":            false,
		"echo {args}":        false,
		"echo {{branch}}":    false,
		"echo {branch}":      true,
		"echo {var.ticket}":  true,
		"echo {marker}":      true,
		"echo {args} {path}": true,
	} {
		tmpl, err := template.ParseVars(src, config.AliasVars())
		if err != nil {
			t.Fatal(err)
		}
		if got := UsesWorktree(tmpl); got != want {
			t.Errorf("UsesWorktree(%q) = %v, want %v", src, got, want)
		}
	}
}

func TestExternals(t *testing.T) {
	unix := []Listing{
		{Dir: "/a", Entries: []Entry{{"wt-pr", true}, {"wt-launch-rec", true}, {"wt-Up", true}, {"wt-noexec", false}, {"git", true}, {"wt-", true}}},
		{Dir: "/b/", Entries: []Entry{{"wt-pr", true}, {"wt-doc", true}}},
	}
	want := []ExternalCommand{{"doc", "/b/wt-doc"}, {"pr", "/a/wt-pr"}}
	if got := Externals(unix, "darwin", nil); !reflect.DeepEqual(got, want) {
		t.Errorf("unix = %+v, want %+v", got, want)
	}
	win := []Listing{
		{Dir: `C:\bin`, Entries: []Entry{{"wt-hi.CMD", false}, {"wt-pr", false}, {"wt-doc.ps1", false}, {"wt-launch-x.exe", false}}},
		{Dir: `D:\tools\`, Entries: []Entry{{"wt-hi.exe", false}, {"wt-pr.exe", false}}},
	}
	want = []ExternalCommand{{"hi", `C:\bin\wt-hi.CMD`}, {"pr", `D:\tools\wt-pr.exe`}}
	if got := Externals(win, "windows", []string{".COM", ".EXE", ".BAT", ".CMD"}); !reflect.DeepEqual(got, want) {
		t.Errorf("windows = %+v, want %+v", got, want)
	}
	if got := Externals(win, "windows", nil); !reflect.DeepEqual(got, want) {
		t.Errorf("windows without PATHEXT = %+v, want %+v", got, want)
	}
}
