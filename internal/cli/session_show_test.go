package cli_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jMautone/worktree-manager/internal/testutil"
)

// --- sessions: Showing a session, Session document ---

func TestSessionShow(t *testing.T) {
	t.Run("show a session", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		h.run("var", "feat", "ticket=ABC-123").mustCode(t, 0)
		r := h.run("session", "show", "feat")
		r.mustCode(t, 0)
		lines := strings.Split(r.stdout, "\n")
		if lines[0] != "feat" {
			t.Errorf("first line %q", lines[0])
		}
		mustContain(t, "stdout", r.stdout,
			"\npath      "+testutil.Comparable(t, feat)+"\n",
			"\nbranch    feat\n",
			"\nchanges   clean\n",
			"\nagent     none\n",
			"\nvars      ticket=ABC-123\n",
			"\nrecord    "+recordPath(repo, "feat")+"\n")
		if strings.Contains(r.stdout, "\ncreated") || strings.Contains(r.stdout, "\nlast used") {
			t.Errorf("times of a worktree that has none:\n%s", r.stdout)
		}
	})
	t.Run("missing target", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		h.run("session", "show").mustCode(t, 2)
	})
	t.Run("worktree created before sessions", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		r := h.run("session", "show", "feat", "--json")
		r.mustCode(t, 0)
		doc := decodeOne(t, r.stdout)
		for _, k := range []string{"agent", "created", "last_used", "marker"} {
			if v, ok := doc[k]; !ok || v != nil {
				t.Errorf("%s = %v (present %v)", k, v, ok)
			}
		}
		if fileExists(filepath.Dir(recordPath(repo, "feat"))) {
			t.Error("show wrote a record")
		}
	})
	t.Run("session as JSON", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := cloneRepo(h)
		h.quietClaude("fetch_before_create = false")
		h.now = time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC)
		h.run("create", "feat", "--agent=claude", "--no-cd").mustCode(t, 0)
		r := h.run("session", "show", "feat", "--json")
		r.mustCode(t, 0)
		doc := decodeOne(t, r.stdout)
		if doc["schema"] != "wt.session.v1" || doc["name"] != "feat" || doc["branch"] != "feat" || doc["main"] != false || doc["agent"] != "claude" {
			t.Errorf("document %v", doc)
		}
		if doc["created"] != "2026-12-02T15:00:00Z" || doc["last_used"] != "2026-12-02T15:00:00Z" {
			t.Errorf("times %v %v", doc["created"], doc["last_used"])
		}
		if doc["repo"] != "repo" || doc["repo_path"] != testutil.Comparable(t, repo) || testutil.Comparable(t, fmt.Sprint(doc["record"])) != recordPath(testutil.Comparable(t, repo), "feat") {
			t.Errorf("repo %v, repo_path %v, record %v", doc["repo"], doc["repo_path"], doc["record"])
		}
		for _, k := range []string{"changes", "base", "upstream", "last_commit", "operation", "integration", "vars"} {
			if _, ok := doc[k]; !ok {
				t.Errorf("no %s", k)
			}
		}
	})
	t.Run("unreadable record", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		h.sb.WriteFile(recordPath(repo, "feat"), "not = [toml")
		r := h.run("session", "show", "feat")
		r.mustCode(t, 1)
		mustContain(t, "stderr", firstLine(r.stderr), recordPath(repo, "feat"))
	})
	t.Run("directory gone", func(t *testing.T) {
		h := newHarness(t)
		_, feat := markRepo(h)
		h.sb.MakePrunable(feat)
		r := h.run("session", "show", "feat")
		r.mustCode(t, 0)
		mustContain(t, "stdout", r.stdout, "\nstate     prunable\n")
	})
	t.Run("other repository", func(t *testing.T) {
		h := newHarness(t)
		root, _ := crossWorkspace(h)
		h.cwd = filepath.Join(root, "web")
		r := h.run("session", "show", "api:feat")
		r.mustCode(t, 0)
		if firstLine(r.stdout) != "api:feat" {
			t.Errorf("title %q", firstLine(r.stdout))
		}
	})
	t.Run("session without a subcommand", func(t *testing.T) {
		h := newHarness(t)
		r := h.run("session")
		r.mustCode(t, 0)
		mustContain(t, "stdout", r.stdout, "show")
		h.run("session", "nope").mustCode(t, 2)
	})
}

func TestHelpNamesSessions(t *testing.T) {
	h := newHarness(t)
	r := h.run("resume", "--help")
	r.mustCode(t, 0)
	mustContain(t, "wt resume -h", r.stdout, "--fresh", "--no-agent", "--agent=<name>", "wt session show", "--all-repos")
	r = h.run("session", "show", "--help")
	r.mustCode(t, 0)
	mustContain(t, "wt session show -h", r.stdout, "wt.session.v1", "last_used", "agent")
	r = h.run("config", "--help")
	mustContain(t, "wt config -h", r.stdout, "[session]", "archive = false", "WT_SESSION_ARCHIVE")
	r = h.run("create", "--help")
	mustContain(t, "wt create -h", r.stdout, "wt resume")
	r = h.run("cd", "--help")
	mustContain(t, "wt cd -h", r.stdout, "last use")
	r = h.run("--help")
	for _, cmd := range []string{"resume", "session"} {
		mustContain(t, "wt -h", r.stdout, "  "+cmd+" ")
	}
}
