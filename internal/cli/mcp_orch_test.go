package cli_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/jMautone/worktree-manager/internal/testutil"
)

// Scenarios of the mcp-server capability, "Orchestration tools", served in
// process.

// orchestrate starts wt mcp serve in h with every group on.
func (h *harness) orchestrate() *mcpServer {
	h.t.Helper()
	h.sb.Setenv("WT_MCP_TOOLS", "read,sessions,orchestration")
	return h.serve()
}

// notWritten checks that a detached launch did not write out.
func notWritten(t *testing.T, out string) {
	t.Helper()
	time.Sleep(300 * time.Millisecond)
	if exists(out) {
		t.Errorf("%s was written: %q", out, fileText(t, out))
	}
}

// hintsOf are the hints of a wt.error.v1 document, joined.
func hintsOf(doc map[string]any) string {
	var out []string
	hints, _ := doc["hints"].([]any)
	for _, h := range hints {
		s, _ := h.(string)
		out = append(out, s)
	}
	return strings.Join(out, "\n")
}

// --- Tool groups ---

func TestMCPOrchestrationGroup(t *testing.T) {
	h := newHarness(t)
	markRepo(h)
	s := h.orchestrate()
	res, err := s.cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	byName := map[string]*sdk.Tool{}
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
		byName[tool.Name] = tool
	}
	want := []string{"append_session_note", "close_session", "create_session", "create_worktree", "get_session", "launch_session", "list_agents", "list_launchers", "list_profiles", "list_repos", "list_sessions", "resume_session", "set_session_status", "sync_worktrees", "update_session_context"}
	if !slices.Equal(names, want) {
		t.Errorf("tools %v", names)
	}
	for name, destructive := range map[string]bool{"close_session": true, "sync_worktrees": true, "create_worktree": false, "create_session": false, "launch_session": false} {
		a := byName[name].Annotations
		if a == nil || a.ReadOnlyHint || a.DestructiveHint == nil || *a.DestructiveHint != destructive || a.OpenWorldHint == nil || !*a.OpenWorldHint || a.IdempotentHint {
			t.Errorf("%s annotations %+v", name, a)
		}
	}
	r := h.run("config", "get", "mcp.tools")
	r.mustCode(t, 0)
	if r.stdout != "read\nsessions\norchestration\n" {
		t.Errorf("wt config get mcp.tools = %q", r.stdout)
	}
}

func TestMCPOrchestrationOffByDefault(t *testing.T) {
	h := newHarness(t)
	repo, _ := cloneRepo(h)
	s := h.serve()
	res, err := s.cs.CallTool(context.Background(), &sdk.CallToolParams{Name: "create_worktree", Arguments: map[string]any{"name": "feat"}})
	if err == nil && !res.IsError {
		t.Error("create_worktree answered")
	}
	if h.branchHead(repo, "feat") != "" || h.worktreeCount(repo) != 1 {
		t.Error("a worktree was created")
	}
}

// --- create_worktree ---

func TestMCPCreateWorktree(t *testing.T) {
	t.Run("create", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := cloneRepo(h)
		h.userConfig("fetch_before_create = false\n")
		s := h.orchestrate()
		got := s.doc("create_worktree", map[string]any{"name": "feat"})
		if got["schema"] != "wt.create.v1" || got["name"] != "feat" || got["branch"] != "feat" || got["dry_run"] != false {
			t.Errorf("document %v", got)
		}
		if h.branchHead(repo, "feat") == "" || h.worktreeCount(repo) != 2 {
			t.Error("the worktree was not created")
		}
		if code := s.stop(); code != 0 || s.stderr.String() != "" {
			t.Errorf("exit %d, stderr %q", code, s.stderr.String())
		}
	})
	t.Run("same document as the command", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := cloneRepo(h)
		h.userConfig("fetch_before_create = false\n")
		want := h.jsonOf("create", "feat", "--dry-run", "--no-cd")
		want["dry_run"] = true
		got := h.orchestrate().doc("create_worktree", map[string]any{"name": "feat", "dry_run": true})
		mustEqualDoc(t, "create_worktree", got, want)
		if h.branchHead(repo, "feat") != "" || h.worktreeCount(repo) != 1 {
			t.Error("a dry run created something")
		}
	})
	t.Run("branch and base", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := cloneRepo(h)
		h.userConfig("fetch_before_create = false\n")
		got := h.orchestrate().doc("create_worktree", map[string]any{"name": "feat", "branch": "topic/x", "base": "main", "dry_run": nil})
		if got["branch"] != "topic/x" || got["base"] != "main" {
			t.Errorf("document %v", got)
		}
		if h.branchHead(repo, "topic/x") == "" {
			t.Error("the branch was not created")
		}
	})
	t.Run("another repository", func(t *testing.T) {
		h := newHarness(t)
		_, api, web := createWorkspace(h)
		h.cwd = web
		got := h.orchestrate().doc("create_worktree", map[string]any{"name": "api:feat"})
		if got["name"] != "feat" || h.worktreeCount(api) != 2 || h.branchHead(api, "feat") == "" || h.worktreeCount(web) != 1 {
			t.Errorf("document %v; the worktree is not api's", got)
		}
	})
	t.Run("hook not approved", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := cloneRepo(h)
		h.userConfig("fetch_before_create = false\n")
		h.repoHooks(repo, "post-create = [\"npm ci\"]\n")
		h.orchestrate().fails(8, "create_worktree", map[string]any{"name": "feat"})
		if h.branchHead(repo, "feat") != "" || h.worktreeCount(repo) != 1 {
			t.Error("a worktree was created")
		}
	})
	t.Run("branch exists", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := cloneRepo(h)
		h.userConfig("fetch_before_create = false\n")
		h.sb.Git(repo, "branch", "feat")
		h.orchestrate().fails(5, "create_worktree", map[string]any{"name": "feat"})
		if h.worktreeCount(repo) != 1 {
			t.Error("a worktree was created")
		}
	})
	t.Run("invalid arguments", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := cloneRepo(h)
		s := h.orchestrate()
		s.fails(2, "create_worktree", map[string]any{"name": "a/../b"})
		s.fails(2, "create_worktree", map[string]any{"name": "feat", "branch": ""})
		s.fails(2, "create_worktree", map[string]any{"name": ":feat"})
		if h.worktreeCount(repo) != 1 {
			t.Error("a worktree was created")
		}
	})
	t.Run("the default profile launches nothing", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := cloneRepo(h)
		out := h.sb.Path("rec.txt")
		rec := h.launchRecorder("rec", out)
		h.launchConfig(rec, rec, "fetch_before_create = false", "default_profile = \"p\"",
			"[profiles.p]", "agent = \"claude\"", "terminal = \"rec\"", "editor = \"ed\"")
		h.orchestrate().doc("create_worktree", map[string]any{"name": "feat"})
		if h.worktreeCount(repo) != 2 {
			t.Error("the worktree was not created")
		}
		notWritten(t, out)
	})
	t.Run("log of a blocking hook", func(t *testing.T) {
		h := newHarness(t)
		cloneRepo(h)
		h.userConfig("fetch_before_create = false\n[hooks]\npost-create = [\"echo hello\"]\n")
		s := h.orchestrate()
		s.doc("create_worktree", map[string]any{"name": "feat"})
		res, err := readResource(t, s, "wt://session/repo/feat/logs/post-create")
		if err != nil {
			t.Fatal(err)
		}
		mustContain(t, "log", res.Contents[0].Text, "==> post-create  echo hello", "hello")
		mustBeNotFound(t, s, "wt://session/repo/feat/logs/deploy")
	})
}

// --- create_session ---

func TestMCPCreateSession(t *testing.T) {
	t.Run("with a task", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := cloneRepo(h)
		out, edOut := h.sb.Path("rec.txt"), h.sb.Path("ed.txt")
		h.launchConfig(h.launchRecorder("rec", out), h.launchRecorder("ed", edOut), "fetch_before_create = false",
			"[profiles.p]", "editor = \"ed\"")
		got := h.orchestrate().doc("create_session", map[string]any{"name": "feat", "launcher": "rec", "agent": "claude", "profile": "p", "prompt": "fix the login"})
		if h.worktreeCount(repo) != 2 {
			t.Fatal("the worktree was not created")
		}
		args := waitLines(t, out)
		n := len(args)
		file, ok := strings.CutPrefix(args[n-2], "--prompt-file=")
		if n < 5 || args[n-4] != "--agent=claude" || args[n-3] != "--fresh" || !ok {
			t.Fatalf("rec recorded %q", args)
		}
		if b, err := os.ReadFile(file); err != nil || string(b) != "fix the login" {
			t.Errorf("task file %q, %v", b, err)
		}
		launch, _ := got["launch"].(map[string]any)
		if launch["launcher"] != "rec" || launch["title"] != "repo:feat" || launch["agent"] != "claude" || got["dry_run"] != false {
			t.Errorf("document %v", got)
		}
		if rec := readRecord(t, recordPath(repo, "feat")); rec["agent"] != "claude" || rec["profile"] != "p" {
			t.Errorf("record %v", rec)
		}
		notWritten(t, edOut)
	})
	t.Run("the profile's terminal and agent", func(t *testing.T) {
		h := newHarness(t)
		cloneRepo(h)
		out, edOut := h.sb.Path("rec.txt"), h.sb.Path("ed.txt")
		h.launchConfig(h.launchRecorder("rec", out), h.launchRecorder("ed", edOut), "fetch_before_create = false",
			"default_profile = \"p\"", "[profiles.p]", "agent = \"claude\"", "terminal = \"rec\"", "editor = \"ed\"")
		got := h.orchestrate().doc("create_session", map[string]any{"name": "feat"})
		args := waitLines(t, out)
		if n := len(args); n < 4 || args[n-3] != "--agent=claude" || args[n-2] != "--fresh" {
			t.Errorf("rec recorded %q", args)
		}
		if launch, _ := got["launch"].(map[string]any); launch["launcher"] != "rec" || launch["agent"] != "claude" {
			t.Errorf("document %v", got)
		}
		notWritten(t, edOut)
	})
	t.Run("no agent", func(t *testing.T) {
		h := newHarness(t)
		cloneRepo(h)
		out := h.sb.Path("rec.txt")
		rec := h.launchRecorder("rec", out)
		h.launchConfig(rec, rec, "fetch_before_create = false")
		got := h.orchestrate().doc("create_session", map[string]any{"name": "feat", "launcher": "rec"})
		if launch, _ := got["launch"].(map[string]any); launch["agent"] != nil {
			t.Errorf("document %v", got)
		}
		args := waitLines(t, out)
		if slices.ContainsFunc(args, func(a string) bool { return strings.HasPrefix(a, "--agent") }) {
			t.Errorf("rec recorded %q", args)
		}
	})
	t.Run("without a terminal", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := cloneRepo(h)
		h.userConfig("fetch_before_create = false\n")
		doc := h.orchestrate().fails(2, "create_session", map[string]any{"name": "feat"})
		mustContain(t, "message", doc["message"].(string), "launcher")
		if h.worktreeCount(repo) != 1 || h.branchHead(repo, "feat") != "" {
			t.Error("a worktree was created")
		}
	})
	t.Run("a command instead of a launcher", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := cloneRepo(h)
		evil := h.sb.Path("evil.txt")
		h.userConfig("fetch_before_create = false\n")
		s := h.orchestrate()
		s.fails(2, "create_session", map[string]any{"name": "feat", "launcher": "sh -c 'touch " + evil + "'"})
		s.fails(2, "create_session", map[string]any{"name": "feat", "launcher": "rec", "agent": "sh -c 'touch " + evil + "'"})
		if h.worktreeCount(repo) != 1 || exists(evil) {
			t.Error("something was created")
		}
	})
	t.Run("an editor as the launcher", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := cloneRepo(h)
		h.launchConfig("true", "true", "fetch_before_create = false")
		h.orchestrate().fails(2, "create_session", map[string]any{"name": "feat", "launcher": "ed"})
		if h.worktreeCount(repo) != 1 {
			t.Error("a worktree was created")
		}
	})
	t.Run("a task without an agent", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := cloneRepo(h)
		h.launchConfig("true", "true", "fetch_before_create = false")
		s := h.orchestrate()
		s.fails(2, "create_session", map[string]any{"name": "feat", "launcher": "rec", "prompt": "fix it"})
		s.fails(2, "create_session", map[string]any{"name": "feat", "launcher": "rec", "agent": "claude", "prompt": "-rf"})
		if h.worktreeCount(repo) != 1 {
			t.Error("a worktree was created")
		}
	})
	t.Run("dry run", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := cloneRepo(h)
		out := h.sb.Path("rec.txt")
		rec := h.launchRecorder("rec", out)
		h.launchConfig(rec, rec, "fetch_before_create = false")
		got := h.orchestrate().doc("create_session", map[string]any{"name": "feat", "launcher": "rec", "agent": "claude", "prompt": "fix it", "dry_run": true})
		if launch, _ := got["launch"].(map[string]any); got["dry_run"] != true || launch["launcher"] != "rec" || launch["agent"] != "claude" {
			t.Errorf("document %v", got)
		}
		if h.worktreeCount(repo) != 1 || exists(filepath.Join(repo, ".git", "wt", "prompts")) {
			t.Error("a dry run created something")
		}
		notWritten(t, out)
	})
}

// --- launch_session ---

func TestMCPLaunchSession(t *testing.T) {
	t.Run("launch", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		out := h.sb.Path("rec.txt")
		rec := h.launchRecorder("rec", out)
		h.launchConfig(rec, rec)
		got := h.orchestrate().doc("launch_session", map[string]any{"target": "feat", "launcher": "rec", "agent": "claude"})
		args := waitLines(t, out)
		if n := len(args); n < 3 || args[n-2] != "--agent=claude" || testutil.Comparable(t, args[n-1]) != testutil.Comparable(t, feat) {
			t.Errorf("rec recorded %q", args)
		}
		launch, _ := got["launch"].(map[string]any)
		if got["schema"] != "wt.session.v1" || got["name"] != "feat" || launch["launcher"] != "rec" || launch["title"] != "repo:feat" || launch["agent"] != "claude" {
			t.Errorf("document %v", got)
		}
		if got["last_used"] == nil || got["agent"] != "claude" {
			t.Errorf("last_used %v, agent %v", got["last_used"], got["agent"])
		}
		if rec := readRecord(t, recordPath(repo, "feat")); rec["agent"] != "claude" {
			t.Errorf("record %v", rec)
		}
	})
	t.Run("with a task", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		out := h.sb.Path("rec.txt")
		rec := h.launchRecorder("rec", out)
		h.launchConfig(rec, rec)
		h.orchestrate().doc("launch_session", map[string]any{"target": "feat", "launcher": "rec", "agent": "claude", "prompt": "add the test"})
		args := waitLines(t, out)
		n := len(args)
		if n < 4 || args[n-4] != "--agent=claude" || args[n-3] != "--fresh" || !strings.HasPrefix(args[n-2], "--prompt-file=") {
			t.Errorf("rec recorded %q", args)
		}
	})
	t.Run("without a terminal", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		doc := h.orchestrate().fails(2, "launch_session", map[string]any{"target": "feat"})
		mustContain(t, "message", doc["message"].(string), "launcher")
		if exists(recordPath(repo, "feat")) {
			if rec := readRecord(t, recordPath(repo, "feat")); rec["last_used"] != nil {
				t.Errorf("record %v", rec)
			}
		}
	})
	t.Run("pre-cd fails", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		out := h.sb.Path("rec.txt")
		rec := h.launchRecorder("rec", out)
		h.launchConfig(rec, rec, "[hooks]", "pre-cd = [\"exit 3\"]")
		doc := h.orchestrate().fails(7, "launch_session", map[string]any{"target": "feat", "launcher": "rec"})
		mustContain(t, "hints", hintsOf(doc), "pre-cd.log")
		notWritten(t, out)
	})
	t.Run("unknown session", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		h.launchConfig("true", "true")
		s := h.orchestrate()
		s.fails(3, "launch_session", map[string]any{"target": "nope", "launcher": "rec"})
		s.fails(2, "launch_session", map[string]any{"target": "-", "launcher": "rec"})
	})
}

// --- sync_worktrees ---

func TestMCPSyncWorktrees(t *testing.T) {
	t.Run("sync", func(t *testing.T) {
		h := newHarness(t)
		_, origin, wts := syncRepo(h, "feat")
		pushed := pushFile(h, origin, "main", "m.txt", "main\n")
		got := h.orchestrate().doc("sync_worktrees", map[string]any{"names": []string{"feat"}})
		ws, _ := got["worktrees"].([]any)
		if got["schema"] != "wt.sync.v1" || got["dry_run"] != false || len(ws) != 1 || ws[0].(map[string]any)["result"] != "rebased" {
			t.Errorf("document %v", got)
		}
		if !h.contains(wts["feat"], pushed) {
			t.Error("feat does not contain its base")
		}
	})
	t.Run("dry run", func(t *testing.T) {
		h := newHarness(t)
		_, origin, wts := syncRepo(h, "feat")
		repo := h.cwd
		before := h.head(wts["feat"])
		pushFile(h, origin, "main", "m.txt", "main\n")
		h.sb.Git(repo, "fetch", "-q", "origin") // a dry run fetches nothing
		got := h.orchestrate().doc("sync_worktrees", map[string]any{"names": []string{"feat"}, "dry_run": true})
		ws, _ := got["worktrees"].([]any)
		if got["dry_run"] != true || len(ws) != 1 || ws[0].(map[string]any)["result"] != "would_rebase" {
			t.Errorf("document %v", got)
		}
		if h.head(wts["feat"]) != before {
			t.Error("a dry run rebased")
		}
	})
	t.Run("conflict", func(t *testing.T) {
		h := newHarness(t)
		_, origin, wts := syncRepo(h, "feat")
		feat := commitIn(h, wts["feat"], "f.txt", "feat\n")
		pushFile(h, origin, "main", "f.txt", "main\n")
		doc := h.orchestrate().fails(6, "sync_worktrees", map[string]any{"names": []string{"feat"}})
		mustContain(t, "hints", hintsOf(doc), "feat: conflicts with origin/main")
		if h.head(wts["feat"]) != feat || h.rebasing(wts["feat"]) {
			t.Error("feat is not as it was")
		}
	})
	t.Run("all", func(t *testing.T) {
		h := newHarness(t)
		_, origin, _ := syncRepo(h, "feat", "fix")
		pushFile(h, origin, "main", "m.txt", "main\n")
		got := h.orchestrate().doc("sync_worktrees", map[string]any{"all": true})
		if ws, _ := got["worktrees"].([]any); len(ws) != 2 {
			t.Errorf("document %v", got)
		}
	})
	t.Run("invalid arguments", func(t *testing.T) {
		h := newHarness(t)
		syncRepo(h, "feat")
		s := h.orchestrate()
		s.fails(2, "sync_worktrees", map[string]any{"names": []string{"feat"}, "all": true})
		s.fails(2, "sync_worktrees", map[string]any{"base": ""})
		s.fails(3, "sync_worktrees", map[string]any{"names": []string{"nope"}})
	})
}

// --- close_session ---

func TestMCPCloseSession(t *testing.T) {
	t.Run("without confirm", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := removeRepo(h)
		got := h.orchestrate().doc("close_session", map[string]any{"target": "feat"})
		if got["schema"] != "wt.remove.v1" || got["branch_deleted"] != true || got["dry_run"] != true {
			t.Errorf("document %v", got)
		}
		h.mustBeIntact(repo, feat, "feat")
	})
	t.Run("not a dry run without confirm", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := removeRepo(h)
		doc := h.orchestrate().fails(2, "close_session", map[string]any{"target": "feat", "dry_run": false})
		mustContain(t, "hints", hintsOf(doc), "confirm")
		h.mustBeIntact(repo, feat, "feat")
	})
	t.Run("dry run wins over confirm", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := removeRepo(h)
		got := h.orchestrate().doc("close_session", map[string]any{"target": "feat", "confirm": true, "dry_run": true})
		if got["dry_run"] != true {
			t.Errorf("document %v", got)
		}
		h.mustBeIntact(repo, feat, "feat")
	})
	t.Run("with confirm", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := removeRepo(h)
		got := h.orchestrate().doc("close_session", map[string]any{"target": "feat", "confirm": true})
		if got["dry_run"] != false || got["branch_deleted"] != true {
			t.Errorf("document %v", got)
		}
		h.mustBeRemoved(repo, feat)
		if h.branchHead(repo, "feat") != "" {
			t.Error("the branch feat is still there")
		}
	})
	t.Run("keep the branch", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := removeRepo(h)
		got := h.orchestrate().doc("close_session", map[string]any{"target": "feat", "confirm": true, "keep_branch": true})
		if got["branch_deleted"] != false {
			t.Errorf("document %v", got)
		}
		h.mustBeRemoved(repo, feat)
		if h.branchHead(repo, "feat") == "" {
			t.Error("the branch feat was deleted")
		}
	})
	t.Run("changes", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := removeRepo(h)
		h.sb.WriteFile(filepath.Join(feat, "notes.txt"), "draft\n")
		h.orchestrate().fails(5, "close_session", map[string]any{"target": "feat", "confirm": true})
		h.mustBeIntact(repo, feat, "feat")
		if !exists(filepath.Join(feat, "notes.txt")) {
			t.Error("the file is gone")
		}
	})
	t.Run("the server's own worktree", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := removeRepo(h)
		lead := h.sb.Path("repo.worktrees", "lead")
		h.sb.AddWorktree(repo, lead, "topic/lead")
		ran := h.sb.Path("ran.txt")
		h.userConfig("[hooks]\npre-remove = [\"touch '" + filepath.ToSlash(ran) + "'\"]\n")
		h.cwd = lead
		s := h.orchestrate()
		for _, target := range []string{"@", "lead", "topic/lead"} {
			doc := s.fails(2, "close_session", map[string]any{"target": target, "confirm": true})
			mustContain(t, target, doc["message"].(string), "MCP server")
		}
		h.mustBeIntact(repo, lead, "topic/lead")
		if exists(ran) {
			t.Error("a hook ran")
		}
	})
	t.Run("never forces", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := removeRepo(h)
		h.commitFile(feat, "x.txt", "x\n")
		got := h.orchestrate().doc("close_session", map[string]any{"target": "feat", "confirm": true})
		if got["branch_deleted"] != false {
			t.Errorf("document %v", got)
		}
		h.mustBeRemoved(repo, feat)
		if h.branchHead(repo, "feat") == "" {
			t.Error("an unmerged branch was deleted")
		}
	})
}
