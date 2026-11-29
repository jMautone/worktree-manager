package cli_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mattn/go-runewidth"

	"github.com/jMautone/worktree-manager/internal/testutil"
)

// --- list-worktrees: Mark column, JSON state ---

func TestListMarkColumn(t *testing.T) {
	t.Run("marked worktree", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		h.run("mark", "feat", "review").mustCode(t, 0)
		r := h.run("list")
		r.mustCode(t, 0)
		rows := parseTable(t, r.stdout)
		if got := findRow(t, rows, "feat").cols["MARK"]; got != "review" {
			t.Errorf("MARK of feat = %q", got)
		}
		if got := findRow(t, rows, "repo").cols["MARK"]; got != "" {
			t.Errorf("MARK of the main worktree = %q", got)
		}
	})
	t.Run("emoji", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		h.run("mark", "feat", "🤖 refactor").mustCode(t, 0)
		h.run("mark", "^", "review").mustCode(t, 0)
		r := h.run("list")
		r.mustCode(t, 0)
		// BASE starts at the same display column in every row, counting
		// the emoji as two: both worktrees are at the base, so it reads =.
		lines := strings.Split(strings.TrimSuffix(r.stdout, "\n"), "\n")
		want := displayIndex(lines[0], "BASE")
		for _, l := range lines[1:] {
			if got := displayIndex(l, "="); got != want {
				t.Errorf("row %q: BASE at column %d, want %d", l, got, want)
			}
		}
	})
	t.Run("marker in every repository", func(t *testing.T) {
		h := newHarness(t)
		root, _ := crossWorkspace(h)
		h.cwd = filepath.Join(root, "web")
		h.run("mark", "api:feat", "review").mustCode(t, 0)
		r := h.run("list", "--all-repos")
		r.mustCode(t, 0)
		if got := findRow(t, parseColumns(t, r.stdout, listAllColumns), "feat").cols["MARK"]; got != "review" {
			t.Errorf("MARK = %q", got)
		}
	})
	t.Run("unreadable record", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		path := recordPath(repo, "feat")
		h.sb.WriteFile(path, "not = [toml")
		r := h.run("list")
		r.mustCode(t, 0)
		if got := findRow(t, parseTable(t, r.stdout), "feat").cols["MARK"]; got != "" {
			t.Errorf("MARK = %q", got)
		}
		if !strings.Contains(r.stderr, "warning") || !strings.Contains(r.stderr, "feat") || !strings.Contains(r.stderr, "session.toml") {
			t.Errorf("stderr = %q", r.stderr)
		}
		ws, _ := listed(t, h)
		for p, w := range ws {
			if strings.HasSuffix(p, "feat") && (w["marker"] != nil || w["vars"] != nil) {
				t.Errorf("JSON of an unreadable record: marker %v, vars %v", w["marker"], w["vars"])
			}
		}
	})
	t.Run("does not show variables", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		h.run("var", "feat", "ticket=ABC-123").mustCode(t, 0)
		r := h.run("list", "--full")
		r.mustCode(t, 0)
		if strings.Contains(r.stdout, "ABC-123") {
			t.Errorf("the table shows a variable:\n%s", r.stdout)
		}
	})
}

func TestListBranchStateJSON(t *testing.T) {
	h := newHarness(t)
	repo, feat := markRepo(h)
	fix := h.sb.Path("repo.worktrees", "fix")
	h.sb.AddWorktree(repo, fix, "fix")
	h.run("mark", "feat", "review").mustCode(t, 0)
	h.run("var", "feat", "ticket=ABC-123").mustCode(t, 0)
	ws, _ := listed(t, h)
	f := ws[testutil.Comparable(t, feat)]
	m, _ := f["marker"].(map[string]any)
	if m["text"] != "review" || m["source"] != "user" || m["time"] != "2026-11-29T22:30:00Z" {
		t.Errorf("marker of feat = %v", f["marker"])
	}
	if v, _ := f["vars"].(map[string]any); len(v) != 1 || v["ticket"] != "ABC-123" {
		t.Errorf("vars of feat = %v", f["vars"])
	}
	x := ws[testutil.Comparable(t, fix)]
	if v, ok := x["vars"].(map[string]any); x["marker"] != nil || !ok || len(v) != 0 {
		t.Errorf("fix: marker %v, vars %v", x["marker"], x["vars"])
	}
}

// displayIndex is the display column, as a terminal shows it, where sub
// first starts in line.
func displayIndex(line, sub string) int {
	i := strings.Index(line, sub)
	if i < 0 {
		return -1
	}
	return (&runewidth.Condition{}).StringWidth(line[:i])
}
