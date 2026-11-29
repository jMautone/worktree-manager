package cli_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pelletier/go-toml/v2"

	"github.com/jMautone/worktree-manager/internal/testutil"
)

// markRepo creates <sandbox>/repo with the linked worktree feat at
// <sandbox>/repo.worktrees/feat, and runs from the main worktree.
func markRepo(h *harness) (repo, feat string) {
	h.t.Helper()
	repo = h.repo()
	feat = h.sb.Path("repo.worktrees", "feat")
	h.sb.AddWorktree(repo, feat, "feat")
	h.cwd = repo
	h.now = time.Date(2026, 11, 29, 22, 30, 0, 0, time.UTC)
	return repo, feat
}

func recordPath(repo, id string) string {
	return filepath.Join(repo, ".git", "wt", "sessions", id, "session.toml")
}

func readRecord(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := toml.Unmarshal(data, &doc); err != nil {
		t.Fatalf("%v in\n%s", err, data)
	}
	return doc
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// stdoutIs runs wt with args, wants exit 0 and stdout's lines to be want.
func (h *harness) stdoutIs(want []string, args ...string) {
	h.t.Helper()
	r := h.run(args...)
	r.mustCode(h.t, 0)
	got := strings.Split(strings.TrimSuffix(r.stdout, "\n"), "\n")
	if r.stdout == "" {
		got = nil
	}
	if !slices.Equal(got, want) {
		h.t.Errorf("wt %v: stdout %q, want %q", args, got, want)
	}
}

// --- branch-state: Worktree record ---

func TestRecordLocation(t *testing.T) {
	t.Run("linked worktree", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		r := h.run("mark", "feat", "review")
		r.mustCode(t, 0)
		if want := "marked worktree " + testutil.Comparable(t, feat) + "\n"; r.stdout != want {
			t.Errorf("stdout %q, want %q", r.stdout, want)
		}
		if !fileExists(recordPath(repo, "feat")) {
			t.Fatal("no record at .git/wt/sessions/feat/session.toml")
		}
		if out := h.sb.Git(feat, "status", "--porcelain"); out != "" {
			t.Errorf("the worktree changed: %q", out)
		}
	})
	t.Run("main worktree", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		h.run("mark", "^", "release").mustCode(t, 0)
		if !fileExists(recordPath(repo, "main")) {
			t.Error("no record at .git/wt/sessions/main/session.toml")
		}
	})
	t.Run("worktree moved", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		h.run("mark", "feat", "review").mustCode(t, 0)
		h.sb.Git(repo, "worktree", "move", feat, h.sb.Path("repo.worktrees", "feat2"))
		h.stdoutIs([]string{"review"}, "mark", "feat2")
	})
	t.Run("same branch, two worktrees", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		a, b := h.sb.Path("repo.worktrees", "a"), h.sb.Path("repo.worktrees", "b")
		h.sb.AddWorktree(repo, a, "topic")
		h.sb.AddWorktree(repo, b, "b")
		h.run("mark", "a", "one").mustCode(t, 0)
		h.sb.Git(a, "switch", "-q", "-c", "other")
		h.sb.Git(b, "switch", "-q", "topic")
		h.stdoutIs(nil, "mark", "b")
		h.stdoutIs([]string{"one"}, "mark", "a")
	})
}

// --- branch-state: Record format ---

func TestRecordFormat(t *testing.T) {
	t.Run("marker and a variable", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		h.run("mark", "feat", "🤖 refactor").mustCode(t, 0)
		h.run("var", "feat", "ticket=ABC-123").mustCode(t, 0)
		doc := readRecord(t, recordPath(repo, "feat"))
		if doc["schema"] != "wt.session.v1" {
			t.Errorf("schema = %v", doc["schema"])
		}
		m := doc["marker"].(map[string]any)
		if m["text"] != "🤖 refactor" || m["source"] != "user" {
			t.Errorf("marker = %v", m)
		}
		if tm, ok := m["time"].(time.Time); !ok || !tm.Equal(h.now) || tm.Location() != time.UTC {
			t.Errorf("marker.time = %#v", m["time"])
		}
		if doc["vars"].(map[string]any)["ticket"] != "ABC-123" {
			t.Errorf("vars = %v", doc["vars"])
		}
	})
	t.Run("unknown keys kept", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		h.sb.WriteFile(recordPath(repo, "feat"), "schema = \"wt.session.v1\"\nprofile = \"work\"\n\n[agent_state]\nresume_ref = \"x\"\n")
		h.run("mark", "feat", "review").mustCode(t, 0)
		doc := readRecord(t, recordPath(repo, "feat"))
		if doc["profile"] != "work" || doc["agent_state"].(map[string]any)["resume_ref"] != "x" {
			t.Errorf("unknown keys lost: %v", doc)
		}
	})
	t.Run("empty record deleted", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		h.run("mark", "feat", "review").mustCode(t, 0)
		h.run("mark", "feat", "--clear").mustCode(t, 0)
		if fileExists(filepath.Dir(recordPath(repo, "feat"))) {
			t.Error("the record's directory still exists")
		}
	})
}

// --- branch-state: Reading a record, Writing a record ---

func TestRecordUnreadable(t *testing.T) {
	t.Run("invalid TOML when marking", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		path := recordPath(repo, "feat")
		h.sb.WriteFile(path, "not = [toml")
		r := h.run("mark", "feat", "review")
		r.mustCode(t, 1)
		if !strings.Contains(firstLine(r.stderr), filepath.Join(".git", "wt", "sessions", "feat", "session.toml")) {
			t.Errorf("first line %q does not name the record", firstLine(r.stderr))
		}
		if data, _ := os.ReadFile(path); string(data) != "not = [toml" {
			t.Errorf("record changed: %q", data)
		}
	})
	t.Run("newer schema", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		h.sb.WriteFile(recordPath(repo, "feat"), `schema = "wt.session.v2"`)
		r := h.run("var", "feat")
		r.mustCode(t, 1)
		if first := firstLine(r.stderr); !strings.Contains(first, "session.toml") || !strings.Contains(first, "wt.session.v2") {
			t.Errorf("first line %q", first)
		}
	})
	t.Run("dry run", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		h.sb.WriteFile(recordPath(repo, "feat"), "not = [toml")
		h.run("mark", "feat", "review", "--dry-run").mustCode(t, 1)
	})
}

func TestRecordLockLeftBehind(t *testing.T) {
	h := newHarness(t)
	repo, _ := markRepo(h)
	lock := recordPath(repo, "feat") + ".lock"
	h.sb.WriteFile(lock, "")
	r := h.run("mark", "feat", "review")
	r.mustCode(t, 1)
	if !strings.Contains(firstLine(r.stderr), "session.toml.lock") {
		t.Errorf("first line %q", firstLine(r.stderr))
	}
	mustHint(t, r, "session.toml.lock")
	if fileExists(recordPath(repo, "feat")) {
		t.Error("the record was written")
	}
}

func TestRecordConcurrentWrites(t *testing.T) {
	h := newHarness(t)
	markRepo(h)
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i, kv := range []string{"a=1", "b=2"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = h.run("var", "feat", kv).code
		}()
	}
	wg.Wait()
	if codes[0] != 0 || codes[1] != 0 {
		t.Fatalf("exit codes %v", codes)
	}
	h.stdoutIs([]string{"a=1", "b=2"}, "var", "feat")
}

// --- branch-state: Target of mark and var ---

func TestStateTarget(t *testing.T) {
	t.Run("current worktree", func(t *testing.T) {
		h := newHarness(t)
		_, feat := markRepo(h)
		h.cwd = feat
		h.run("mark", "@", "🤖 working").mustCode(t, 0)
		h.stdoutIs([]string{"🤖 working"}, "mark", "feat")
	})
	t.Run("worktree of another repository", func(t *testing.T) {
		h := newHarness(t)
		root, _ := crossWorkspace(h)
		h.cwd = filepath.Join(root, "web")
		h.run("mark", "api:feat", "review").mustCode(t, 0)
		if !fileExists(recordPath(filepath.Join(root, "api"), "feat")) {
			t.Error("no record in api's git directory")
		}
		h.stdoutIs([]string{"review"}, "mark", "api:feat")
	})
	t.Run("directory gone", func(t *testing.T) {
		h := newHarness(t)
		repo := h.repo()
		old := h.sb.Path("repo.worktrees", "old")
		h.sb.AddWorktree(repo, old, "old")
		h.sb.MakePrunable(old)
		h.cwd = repo
		h.run("mark", "old", "stale").mustCode(t, 0)
		h.stdoutIs([]string{"stale"}, "mark", "old")
	})
	t.Run("locked worktree", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		h.sb.LockWorktree(repo, feat, "usb")
		h.run("var", "feat", "a=1").mustCode(t, 0)
	})
	t.Run("unknown target", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		h.run("mark", "nope", "review").mustCode(t, 3)
	})
	t.Run("missing target", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		h.run("var").mustCode(t, 2)
		h.run("mark").mustCode(t, 2)
	})
}

// --- branch-state: Marking, Reading and Clearing a marker ---

func TestMark(t *testing.T) {
	t.Run("set a marker", func(t *testing.T) {
		h := newHarness(t)
		_, feat := markRepo(h)
		h.stdoutIs([]string{"marked worktree " + testutil.Comparable(t, feat)}, "mark", "feat", "🤖 refactor")
		h.stdoutIs([]string{"🤖 refactor"}, "mark", "feat")
	})
	t.Run("replace a marker", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		h.run("mark", "feat", "review").mustCode(t, 0)
		h.run("mark", "feat", "done").mustCode(t, 0)
		h.stdoutIs([]string{"done"}, "mark", "feat")
	})
	t.Run("empty text", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		r := h.run("mark", "feat", "")
		r.mustCode(t, 2)
		mustHint(t, r, "wt mark feat --clear")
	})
	t.Run("line break in the text", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		h.run("mark", "feat", "a\nb").mustCode(t, 2)
		if fileExists(filepath.Dir(recordPath(repo, "feat"))) {
			t.Error("a record was created")
		}
	})
	t.Run("third argument", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		h.run("mark", "feat", "a", "b").mustCode(t, 2)
	})
	t.Run("no marker", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		h.stdoutIs(nil, "mark", "feat")
		if fileExists(filepath.Dir(recordPath(repo, "feat"))) {
			t.Error("reading created a record")
		}
	})
	t.Run("clear a marker", func(t *testing.T) {
		h := newHarness(t)
		_, feat := markRepo(h)
		h.run("mark", "feat", "review").mustCode(t, 0)
		h.run("var", "feat", "ticket=ABC-123").mustCode(t, 0)
		h.stdoutIs([]string{"unmarked worktree " + testutil.Comparable(t, feat)}, "mark", "feat", "--clear")
		h.stdoutIs(nil, "mark", "feat")
		h.stdoutIs([]string{"ticket=ABC-123"}, "var", "feat")
	})
	t.Run("clear without a marker", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		h.run("mark", "feat", "--clear").mustCode(t, 0)
	})
	t.Run("clear with a text", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		h.run("mark", "feat", "review", "--clear").mustCode(t, 2)
	})
}

// --- branch-state: variables ---

func TestVar(t *testing.T) {
	t.Run("uppercase key", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		r := h.run("var", "feat", "Ticket=ABC")
		r.mustCode(t, 2)
		if !strings.Contains(firstLine(r.stderr), "Ticket") {
			t.Errorf("first line %q", firstLine(r.stderr))
		}
	})
	t.Run("empty value", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		h.run("var", "feat", "note=").mustCode(t, 0)
		h.stdoutIs([]string{"note="}, "var", "feat")
	})
	t.Run("two variables", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		h.run("var", "feat", "ticket=ABC-123", "owner=nacho").mustCode(t, 0)
		h.stdoutIs([]string{"owner=nacho", "ticket=ABC-123"}, "var", "feat")
	})
	t.Run("no variables", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		h.stdoutIs(nil, "var", "feat")
	})
	t.Run("read a value", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		h.run("var", "feat", "ticket=ABC-123").mustCode(t, 0)
		h.stdoutIs([]string{"ABC-123"}, "var", "feat", "ticket")
	})
	t.Run("variable not set", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		r := h.run("var", "feat", "ticket")
		r.mustCode(t, 3)
		if first := firstLine(r.stderr); first != "wt: variable ticket is not set on worktree feat" {
			t.Errorf("first line %q", first)
		}
		r = h.run("var", "feat", "ticket", "--json")
		r.mustCode(t, 3)
		if r.stdout != "" {
			t.Errorf("stdout %q, want empty", r.stdout)
		}
	})
	t.Run("read and set together", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		h.run("var", "feat", "ticket", "owner=nacho").mustCode(t, 2)
	})
	t.Run("set two variables", func(t *testing.T) {
		h := newHarness(t)
		_, feat := markRepo(h)
		p := testutil.Comparable(t, feat)
		h.stdoutIs([]string{"set ticket on worktree " + p, "set owner on worktree " + p}, "var", "feat", "ticket=ABC-123", "owner=nacho")
	})
	t.Run("value with an equals sign", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		h.run("var", "feat", "query=a=b").mustCode(t, 0)
		h.stdoutIs([]string{"a=b"}, "var", "feat", "query")
	})
	t.Run("set and unset", func(t *testing.T) {
		h := newHarness(t)
		_, feat := markRepo(h)
		h.run("mark", "feat", "review").mustCode(t, 0)
		h.run("var", "feat", "old=1").mustCode(t, 0)
		p := testutil.Comparable(t, feat)
		h.stdoutIs([]string{"set new on worktree " + p, "unset old on worktree " + p}, "var", "feat", "new=2", "--unset", "old")
		h.stdoutIs([]string{"new=2"}, "var", "feat")
		h.stdoutIs([]string{"review"}, "mark", "feat")
	})
	t.Run("same key twice", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		h.run("var", "feat", "a=1", "--unset", "a").mustCode(t, 2)
		h.run("var", "feat", "a").mustCode(t, 3)
	})
}

// --- branch-state: JSON output, Dry run, No hooks, Completions ---

func TestStateJSON(t *testing.T) {
	h := newHarness(t)
	_, feat := markRepo(h)
	r := h.run("mark", "feat", "review", "--json")
	r.mustCode(t, 0)
	doc := decodeOne(t, r.stdout)
	m, _ := doc["marker"].(map[string]any)
	if doc["schema"] != "wt.mark.v1" || doc["name"] != "feat" || testutil.Comparable(t, doc["path"].(string)) != testutil.Comparable(t, feat) ||
		m["text"] != "review" || m["source"] != "user" || m["time"] != "2026-11-29T22:30:00Z" {
		t.Errorf("wt.mark.v1 = %v", doc)
	}
	doc = decodeOne(t, h.run("mark", "feat", "--clear", "--json").stdout)
	if v, ok := doc["marker"]; !ok || v != nil {
		t.Errorf("cleared: %v", doc)
	}

	doc = decodeOne(t, h.run("var", "feat", "--json").stdout)
	if vars, ok := doc["vars"].(map[string]any); doc["schema"] != "wt.var.v1" || !ok || len(vars) != 0 {
		t.Errorf("wt.var.v1 = %v", doc)
	}
	doc = decodeOne(t, h.run("var", "feat", "a=1", "--json").stdout)
	if doc["vars"].(map[string]any)["a"] != "1" {
		t.Errorf("after a set: %v", doc)
	}
}

func TestStateDryRun(t *testing.T) {
	h := newHarness(t)
	repo, feat := markRepo(h)
	p := testutil.Comparable(t, feat)
	h.stdoutIs([]string{"would mark worktree " + p}, "mark", "feat", "review", "--dry-run")
	h.stdoutIs([]string{"would set a on worktree " + p, "would unset b on worktree " + p}, "var", "feat", "a=1", "--unset", "b", "--dry-run")
	if fileExists(filepath.Dir(recordPath(repo, "feat"))) {
		t.Error("a dry run created a record")
	}
	doc := decodeOne(t, h.run("mark", "feat", "review", "--dry-run", "--json").stdout)
	if doc["marker"].(map[string]any)["text"] != "review" {
		t.Errorf("dry run JSON: %v", doc)
	}
	h.run("mark", "feat", "x").mustCode(t, 0)
	h.stdoutIs([]string{"would unmark worktree " + p}, "mark", "feat", "--clear", "--dry-run")
	h.stdoutIs([]string{"x"}, "mark", "feat", "--dry-run")
	h.stdoutIs([]string{"x"}, "mark", "feat")
}

func TestStateRunsNoHook(t *testing.T) {
	h := newHarness(t)
	markRepo(h)
	ran := h.sb.Path("hook-ran")
	var cfg strings.Builder
	cfg.WriteString("[hooks]\n")
	for _, e := range []string{"pre-create", "post-create", "pre-cd", "post-cd", "pre-remove", "post-remove", "pre-merge", "post-merge", "pre-commit", "post-commit"} {
		cfg.WriteString(e + ` = ["mkdir '` + filepath.ToSlash(ran) + `'"]` + "\n")
	}
	h.userConfig(cfg.String())
	h.run("mark", "feat", "review").mustCode(t, 0)
	h.run("var", "feat", "a=1").mustCode(t, 0)
	time.Sleep(50 * time.Millisecond)
	if fileExists(ran) {
		t.Error("a hook ran")
	}
}

func TestStateCompletions(t *testing.T) {
	t.Run("keys of a worktree", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		h.run("var", "feat", "ticket=1", "owner=2").mustCode(t, 0)
		got, _, r := h.complete("var", "feat", "--unset", "")
		if !slices.Equal(got, []string{"owner", "ticket"}) || r.stderr != "" {
			t.Errorf("--unset offers %q, stderr %q", got, r.stderr)
		}
		got, _, _ = h.complete("var", "feat", "t")
		if !slices.Equal(got, []string{"ticket"}) {
			t.Errorf("keys offer %q", got)
		}
	})
	t.Run("main worktree offered", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		h.sb.LockWorktree(repo, h.sb.Path("repo.worktrees", "feat"), "")
		got, _, _ := h.complete("mark", "")
		if !slices.Contains(got, "repo") || !slices.Contains(got, "feat") {
			t.Errorf("mark offers %q, want the main worktree and the locked feat", got)
		}
		if got, _, _ := h.complete("mark", "feat", ""); len(got) != 0 {
			t.Errorf("text offers %q", got)
		}
	})
	t.Run("worktree of another repository", func(t *testing.T) {
		h := newHarness(t)
		root, _ := crossWorkspace(h)
		h.cwd = filepath.Join(root, "web")
		offered, _, _ := h.completeDesc("mark", "")
		if offered["feat"] != "worktree of api" {
			t.Errorf("offered %v", offered)
		}
	})
	t.Run("unreadable record", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		h.sb.WriteFile(recordPath(repo, "feat"), "not = [toml")
		got, _, r := h.complete("var", "feat", "--unset", "")
		if len(got) != 0 || r.stderr != "" {
			t.Errorf("offered %q, stderr %q", got, r.stderr)
		}
	})
}
