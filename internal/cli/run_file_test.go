package cli_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

// snapAgent is the user file with the agent snap: it copies the session's
// run file to out, as it is while the agent runs, and exits with 3.
func snapAgent(out string) string {
	argv := shellArgv(
		`cp "$WT_SESSION_DIR/run.toml" '`+out+`'; exit 3`,
		// cmd.exe does not read the escaped quotes of Go's argv: no quotes,
		// as temporary paths have no spaces.
		`copy /y %WT_SESSION_DIR%\run.toml `+out+` >nul & exit /b 3`)
	return "[agents.snap]\ncommand = " + tomlArray(argv...) + "\n"
}

func readRun(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("no run file while the agent ran: %v", err)
	}
	var doc map[string]any
	if err := toml.Unmarshal(data, &doc); err != nil {
		t.Fatalf("%v in\n%s", err, data)
	}
	return doc
}

// --- sessions: Run file ---

// Scenarios "Run file while the agent runs" and "Run file removed at the
// end", for each command that runs an agent in the foreground.
func TestRunFile(t *testing.T) {
	h := newHarness(t)
	repo, _, _ := resumeRepo(h)
	out := filepath.Join(h.sb.Root, "run.copy")
	h.userConfig(snapAgent(out))
	for _, tc := range []struct {
		args []string
		id   string
	}{
		{[]string{"create", "made", "--agent=snap"}, "made"},
		{[]string{"resume", "feat", "--agent=snap"}, "feat"},
		{[]string{"session", "run", "feat", "--agent=snap"}, "feat"},
	} {
		os.Remove(out)
		r := h.run(tc.args...)
		r.mustCode(t, 3)
		doc := readRun(t, out)
		if doc["schema"] != "wt.run.v1" || doc["agent"] != "snap" {
			t.Errorf("wt %v: run file %v", tc.args, doc)
		}
		if pid, ok := doc["pid"].(int64); !ok || pid <= 0 {
			t.Errorf("wt %v: pid %v", tc.args, doc["pid"])
		}
		if _, ok := doc["started"]; !ok {
			t.Errorf("wt %v: no started in %v", tc.args, doc)
		}
		run := filepath.Join(repo, ".git", "wt", "sessions", tc.id, "run.toml")
		if _, err := os.Stat(run); !os.IsNotExist(err) {
			t.Errorf("wt %v: run file left after the agent: %v", tc.args, err)
		}
		if strings.Contains(r.stderr, "run.toml") {
			t.Errorf("wt %v: stderr %q", tc.args, r.stderr)
		}
	}
}

// Scenario "Another run took over": the run file of another pid stays.
func TestRunFileOfAnotherRun(t *testing.T) {
	h := newHarness(t)
	repo, _, _ := resumeRepo(h)
	other := "schema = \"wt.run.v1\"\nagent = \"other\"\npid = 999999\nstarted = 2026-12-09T21:00:00Z\n"
	src := filepath.Join(h.sb.Root, "other.toml")
	if err := os.WriteFile(src, []byte(other), 0o644); err != nil {
		t.Fatal(err)
	}
	argv := shellArgv(`cp '`+src+`' "$WT_SESSION_DIR/run.toml"`, `copy /y `+src+` %WT_SESSION_DIR%\run.toml >nul`)
	h.userConfig("[agents.take]\ncommand = " + tomlArray(argv...) + "\n")
	h.run("session", "run", "feat", "--agent=take").mustCode(t, 0)
	data, err := os.ReadFile(filepath.Join(repo, ".git", "wt", "sessions", "feat", "run.toml"))
	if err != nil || !strings.Contains(string(data), "pid = 999999") {
		t.Errorf("the other run's file: %q, %v", data, err)
	}
}

// Scenario "Command without a run file".
func TestNoRunFileForCommand(t *testing.T) {
	h := newHarness(t)
	resumeRepo(h)
	line := `test -e "$WT_SESSION_DIR/run.toml" && echo run || echo none`
	if runtime.GOOS == "windows" {
		line = `if exist "%WT_SESSION_DIR%\run.toml" (echo run) else (echo none)`
	}
	r := h.run("create", "made", "-x", line)
	r.mustCode(t, 0)
	if !strings.HasSuffix(strings.TrimSpace(r.stdout), "none") {
		t.Errorf("stdout %q", r.stdout)
	}
}

// Scenario "Run file that cannot be written".
func TestRunFileCannotBeWritten(t *testing.T) {
	h := newHarness(t)
	repo, _, _ := resumeRepo(h)
	if err := os.MkdirAll(filepath.Join(repo, ".git", "wt", "sessions", "feat", "run.toml"), 0o755); err != nil {
		t.Fatal(err)
	}
	h.userConfig("[agents.echo]\ncommand = [\"echo\", \"hi\"]\n")
	r := h.run("session", "run", "feat", "--agent=echo", "--fresh")
	r.mustCode(t, 0)
	if !strings.HasSuffix(strings.TrimSpace(r.stdout), "hi") || r.stderr != "" {
		t.Errorf("stdout %q, stderr %q", r.stdout, r.stderr)
	}
}

// writeRunFile writes the run file of the worktree with id in repo, as an
// agent of wt would, for pid.
func writeRunFile(t *testing.T, repo, id, agent string, pid int) {
	t.Helper()
	dir := filepath.Join(repo, ".git", "wt", "sessions", id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	data := fmt.Sprintf("schema = \"wt.run.v1\"\nagent = %q\npid = %d\nstarted = 2026-12-09T21:00:00Z\n", agent, pid)
	if err := os.WriteFile(filepath.Join(dir, "run.toml"), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

// deadPID is the pid of a process that has exited and was waited for.
func deadPID(t *testing.T) int {
	t.Helper()
	argv := shellArgv("exit 0", "exit 0")
	cmd := exec.Command(argv[0], argv[1:]...)
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	return cmd.Process.Pid
}

// Scenarios "Running agent in the list" of list-worktrees, "Running agent
// as JSON" of sessions, and "Process gone (macOS, Linux)" / "(Windows)".
func TestRunInJSON(t *testing.T) {
	h := newHarness(t)
	repo, _, _ := resumeRepo(h)
	writeRunFile(t, repo, "feat", "codex", os.Getpid())

	doc := decodeOne(t, h.run("list", "--json").stdout)
	for _, w := range doc["worktrees"].([]any) {
		w := w.(map[string]any)
		switch w["name"] {
		case "feat":
			run, _ := w["run"].(map[string]any)
			if run["agent"] != "codex" || run["alive"] != true || run["pid"] != float64(os.Getpid()) || run["started"] != "2026-12-09T21:00:00Z" {
				t.Errorf("run of feat = %v", w["run"])
			}
		default:
			if w["run"] != nil {
				t.Errorf("run of %v = %v", w["name"], w["run"])
			}
		}
	}

	doc = decodeOne(t, h.run("session", "show", "feat", "--json").stdout)
	if run, _ := doc["run"].(map[string]any); run["agent"] != "codex" || run["alive"] != true {
		t.Errorf("run of wt session show = %v", doc["run"])
	}

	writeRunFile(t, repo, "feat", "codex", deadPID(t))
	doc = decodeOne(t, h.run("session", "show", "feat", "--json").stdout)
	if run, _ := doc["run"].(map[string]any); run == nil || run["alive"] != false {
		t.Errorf("run of a process gone = %v", doc["run"])
	}

	// A run file that does not parse is no run file.
	if err := os.WriteFile(filepath.Join(repo, ".git", "wt", "sessions", "feat", "run.toml"), []byte("not = [toml"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := h.run("session", "show", "feat", "--json")
	r.mustCode(t, 0)
	if doc := decodeOne(t, r.stdout); doc["run"] != nil {
		t.Errorf("run of an unparsable file = %v", doc["run"])
	}
}
