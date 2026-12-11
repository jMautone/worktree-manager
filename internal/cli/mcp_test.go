package cli_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/jMautone/worktree-manager/internal/testutil"
)

// Scenarios of the mcp-server capability, served in process.

// mcpServer is wt mcp serve running in process, with a client connected to
// it.
type mcpServer struct {
	t       *testing.T
	cs      *sdk.ClientSession
	done    chan int
	stderr  *strings.Builder
	schemas map[string]*jsonschema.Resolved // output schemas, by tool
}

// serve starts wt mcp serve with args in h and connects a client to it.
// The server stops when the test ends, or with stop.
func (h *harness) serve(args ...string) *mcpServer {
	h.t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	s := &mcpServer{t: h.t, done: make(chan int, 1), stderr: &strings.Builder{}}
	stderr := &syncWriter{w: s.stderr}
	go func() {
		code := h.runWith(inR, outW, stderr, append([]string{"mcp", "serve"}, args...)...)
		outW.Close()
		s.done <- code
	}()
	cs, err := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil).
		Connect(context.Background(), &sdk.IOTransport{Reader: outR, Writer: inW}, nil)
	if err != nil {
		h.t.Fatalf("connect: %v; stderr %q", err, s.stderr.String())
	}
	s.cs = cs
	h.t.Cleanup(func() { s.stop() })
	return s
}

// stop closes the server's stdin and returns its exit code.
func (s *mcpServer) stop() int {
	if s.cs != nil {
		s.cs.Close()
		s.cs = nil
		return <-s.done
	}
	return 0
}

type syncWriter struct {
	mu chan struct{}
	w  io.Writer
}

func (s *syncWriter) Write(p []byte) (int, error) {
	if s.mu == nil {
		s.mu = make(chan struct{}, 1)
	}
	s.mu <- struct{}{}
	defer func() { <-s.mu }()
	return s.w.Write(p)
}

// call calls the tool name with args and returns its result.
func (s *mcpServer) call(name string, args map[string]any) *sdk.CallToolResult {
	s.t.Helper()
	res, err := s.cs.CallTool(context.Background(), &sdk.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		s.t.Fatalf("%s: %v", name, err)
	}
	return res
}

// doc calls the tool name and returns its structured content, failing on
// an error result. It checks that the text holds the same JSON.
func (s *mcpServer) doc(name string, args map[string]any) map[string]any {
	s.t.Helper()
	res := s.call(name, args)
	if res.IsError {
		s.t.Fatalf("%s: %s", name, resultText(s.t, res))
	}
	got := asMap(s.t, res.StructuredContent)
	if fromText := decodeOne(s.t, resultText(s.t, res)); !reflect.DeepEqual(fromText, got) {
		s.t.Errorf("%s: text %v is not the structured content %v", name, fromText, got)
	}
	if err := s.outputSchema(name).Validate(got); err != nil {
		s.t.Errorf("%s: the document does not fit its output schema: %v", name, err)
	}
	return got
}

// outputSchema is the declared output schema of the tool name.
func (s *mcpServer) outputSchema(name string) *jsonschema.Resolved {
	s.t.Helper()
	if s.schemas == nil {
		s.schemas = map[string]*jsonschema.Resolved{}
		res, err := s.cs.ListTools(context.Background(), nil)
		if err != nil {
			s.t.Fatal(err)
		}
		for _, tool := range res.Tools {
			data, err := json.Marshal(tool.OutputSchema)
			if err != nil {
				s.t.Fatal(err)
			}
			var sch jsonschema.Schema
			if err := json.Unmarshal(data, &sch); err != nil {
				s.t.Fatalf("%s: output schema %s: %v", tool.Name, data, err)
			}
			r, err := sch.Resolve(nil)
			if err != nil {
				s.t.Fatalf("%s: output schema %s: %v", tool.Name, data, err)
			}
			s.schemas[tool.Name] = r
		}
	}
	return s.schemas[name]
}

// fails calls the tool name and returns its wt.error.v1 document, failing
// unless the result is an error with code.
func (s *mcpServer) fails(code int, name string, args map[string]any) map[string]any {
	s.t.Helper()
	res := s.call(name, args)
	if !res.IsError {
		s.t.Fatalf("%s: not an error: %s", name, resultText(s.t, res))
	}
	got := asMap(s.t, res.StructuredContent)
	if got["schema"] != "wt.error.v1" || got["code"] != float64(code) {
		s.t.Fatalf("%s: error %v, want code %d", name, got, code)
	}
	return got
}

func resultText(t *testing.T, res *sdk.CallToolResult) string {
	t.Helper()
	if len(res.Content) != 1 {
		t.Fatalf("content %v", res.Content)
	}
	return res.Content[0].(*sdk.TextContent).Text
}

func asMap(t *testing.T, v any) map[string]any {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return decodeOne(t, string(data))
}

// jsonOf runs wt with args and --json and decodes its document.
func (h *harness) jsonOf(args ...string) map[string]any {
	h.t.Helper()
	r := h.run(append(args, "--json")...)
	r.mustCode(h.t, 0)
	return decodeOne(h.t, r.stdout)
}

// comparablePaths resolves the files of the session documents docs, which
// can name the same file through different links (on macOS, /var and
// /private/var), depending on the directory git ran in.
func comparablePaths(t *testing.T, docs ...map[string]any) {
	t.Helper()
	for _, doc := range docs {
		for _, k := range []string{"path", "repo_path", "record", "context_file", "journal_file"} {
			if p, ok := doc[k].(string); ok {
				doc[k] = testutil.Comparable(t, p)
			}
		}
	}
}

func mustEqualDoc(t *testing.T, what string, got, want map[string]any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		g, _ := json.MarshalIndent(got, "", "  ")
		w, _ := json.MarshalIndent(want, "", "  ")
		t.Errorf("%s:\n%s\nwant\n%s", what, g, w)
	}
}

// --- Serving over standard input and output ---

func TestMCPServe(t *testing.T) {
	t.Run("serve and stop", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		s := h.serve()
		res, err := s.cs.ListTools(context.Background(), nil)
		if err != nil || len(res.Tools) != 10 {
			t.Fatalf("tools %v, %v", res, err)
		}
		if init := s.cs.InitializeResult(); init.ServerInfo.Name != "wt" || init.ServerInfo.Version != "1.2.3-test" {
			t.Errorf("server info %+v", init.ServerInfo)
		}
		if code := s.stop(); code != 0 {
			t.Errorf("exit code %d; stderr %q", code, s.stderr.String())
		}
	})
	t.Run("working directory", func(t *testing.T) {
		h := newHarness(t)
		_, feat := markRepo(h)
		h.cwd = h.sb.Path("outside")
		s := h.serve("-C", feat)
		if got := s.doc("get_session", map[string]any{"target": "@"}); got["name"] != "feat" {
			t.Errorf("session %v", got["name"])
		}
	})
	t.Run("outside a repository", func(t *testing.T) {
		h := newHarness(t)
		s := h.serve()
		s.fails(3, "get_session", map[string]any{"target": "feat"})
		res, err := s.cs.ListResources(context.Background(), nil)
		if err != nil || len(res.Resources) != 0 {
			t.Errorf("resources %v, %v", res, err)
		}
	})
	t.Run("invalid configuration", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		h.userConfig("repos_depth = 9\n")
		var stdout, stderr strings.Builder
		code := h.runWith(strings.NewReader(""), &stdout, &stderr, "mcp", "serve")
		if code != 1 || stdout.String() != "" || !strings.Contains(stderr.String(), "repos_depth") {
			t.Errorf("code %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
		}
	})
	for _, args := range [][]string{{"--dry-run"}, {"--json"}, {"feat"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			h := newHarness(t)
			markRepo(h)
			r := h.run(append([]string{"mcp", "serve"}, args...)...)
			r.mustCode(t, 2)
			if r.stdout != "" {
				t.Errorf("stdout %q", r.stdout)
			}
		})
	}
	t.Run("mcp alone", func(t *testing.T) {
		h := newHarness(t)
		r := h.run("mcp")
		r.mustCode(t, 0)
		mustContain(t, "stdout", r.stdout, "mcp serve")
	})
}

// --- Registering the server, and the help ---

func TestMCPHelp(t *testing.T) {
	h := newHarness(t)
	for _, args := range [][]string{{"mcp", "--help"}, {"mcp", "serve", "--help"}} {
		r := h.run(args...)
		r.mustCode(t, 0)
		mustContain(t, "stdout", r.stdout,
			"claude mcp add --scope user wt -- git-wt mcp serve",
			"codex mcp add wt -- git-wt mcp serve",
			"copilot mcp add wt -- git-wt mcp serve",
			"gemini mcp add --scope user wt git-wt mcp serve",
			"opencode mcp add wt --global -- git-wt mcp serve",
			"mcp.tools", "WT_MCP_TOOLS", "read", "sessions", "orchestration", "confirm",
			"wt://session/{repo}/{name}/context", "handoff",
		)
		for _, tool := range []string{"list_repos", "list_sessions", "get_session", "resume_session", "list_profiles", "list_agents", "list_launchers", "append_session_note", "set_session_status", "update_session_context", "create_worktree", "create_session", "launch_session", "sync_worktrees", "close_session"} {
			mustContain(t, "stdout", r.stdout, tool)
		}
	}
	r := h.run("--help")
	r.mustCode(t, 0)
	mustContain(t, "wt --help", r.stdout, "mcp")
	r = h.run("config", "--help")
	r.mustCode(t, 0)
	mustContain(t, "wt config --help", r.stdout, "mcp.tools")
}

func TestMCPInstallDoesNotRegister(t *testing.T) {
	h := newHarness(t)
	h.run("agent", "install", "claude").mustCode(t, 0)
	settings := filepath.Join(h.sb.Getenv("HOME"), ".claude", "settings.json")
	data, err := os.ReadFile(settings)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "mcpServers") || strings.Contains(string(data), "mcp serve") {
		t.Errorf("settings register the server:\n%s", data)
	}
	if exists(filepath.Join(h.sb.Getenv("HOME"), ".claude.json")) {
		t.Error("wt agent install wrote ~/.claude.json")
	}
}

// --- Tool groups ---

func TestMCPGroups(t *testing.T) {
	names := func(s *mcpServer) []string {
		res, err := s.cs.ListTools(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, tool := range res.Tools {
			out = append(out, tool.Name)
		}
		return out
	}
	t.Run("default groups", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		want := []string{"append_session_note", "get_session", "list_agents", "list_launchers", "list_profiles", "list_repos", "list_sessions", "resume_session", "set_session_status", "update_session_context"}
		if got := names(h.serve()); !slices.Equal(got, want) {
			t.Errorf("tools %v", got)
		}
		r := h.run("config", "get", "mcp.tools")
		r.mustCode(t, 0)
		if r.stdout != "read\nsessions\n" {
			t.Errorf("wt config get mcp.tools = %q", r.stdout)
		}
	})
	t.Run("read only", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		h.sb.Setenv("WT_MCP_TOOLS", "read")
		s := h.serve()
		if got := names(s); len(got) != 7 || slices.Contains(got, "append_session_note") {
			t.Errorf("tools %v", got)
		}
		res, err := s.cs.CallTool(context.Background(), &sdk.CallToolParams{Name: "append_session_note", Arguments: map[string]any{"target": "feat", "text": "x"}})
		if err == nil && !res.IsError {
			t.Error("append_session_note answered")
		}
		if exists(journalPath(repo, "feat")) {
			t.Error("a journal was written")
		}
	})
	t.Run("no groups", func(t *testing.T) {
		h := newHarness(t)
		markRepo(h)
		h.userConfig("[mcp]\ntools = []\n")
		s := h.serve()
		ctx := context.Background()
		tools, err1 := s.cs.ListTools(ctx, nil)
		res, err2 := s.cs.ListResources(ctx, nil)
		prompts, err3 := s.cs.ListPrompts(ctx, nil)
		if err1 != nil || err2 != nil || err3 != nil || len(tools.Tools)+len(res.Resources)+len(prompts.Prompts) != 0 {
			t.Errorf("lists %v %v %v (%v %v %v)", tools, res, prompts, err1, err2, err3)
		}
	})
	t.Run("unknown group", func(t *testing.T) {
		h := newHarness(t)
		p := h.userConfig("[mcp]\ntools = [\"read\", \"admin\"]\n")
		r := h.run("config", "list")
		r.mustCode(t, 1)
		mustContain(t, "stderr", r.stderr, "mcp.tools", "admin", "orchestration", "read", "sessions")
		mustContainPath(t, "stderr", r.stderr, p)
	})
	t.Run("not in the repository file", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		h.sb.WriteFile(filepath.Join(repo, ".wt.toml"), "[mcp]\ntools = [\"read\"]\n")
		r := h.run("config", "get", "mcp.tools")
		r.mustCode(t, 0)
		if r.stdout != "read\nsessions\n" {
			t.Errorf("mcp.tools from .wt.toml: %q", r.stdout)
		}
		mustContain(t, "stderr", r.stderr, "ignoring", "mcp", "may not set it")
	})
}

// --- Reading tools ---

func TestMCPReadingTools(t *testing.T) {
	h := newHarness(t)
	root, feat := crossWorkspace(h)
	api, web := filepath.Join(root, "api"), filepath.Join(root, "web")
	h.userConfig(fmt.Sprintf("repos_root = [%q]\nagent = \"aider\"\ndefault_profile = \"work\"\n\n[agents.aider]\ncommand = [\"aider\"]\n\n[profiles.work]\nagent = \"aider\"\n\n[launchers.tab]\ncommand = [\"echo\", \"{path}\"]\n", root))
	h.cwd = api
	s := h.serve()

	t.Run("same documents as the commands", func(t *testing.T) {
		for _, tc := range []struct {
			tool string
			args map[string]any
			cmd  []string
		}{
			{"list_repos", nil, []string{"repos"}},
			{"list_sessions", nil, []string{"list"}},
			{"list_sessions", map[string]any{"full": true}, []string{"list", "--full"}},
			{"list_sessions", map[string]any{"all_repos": true}, []string{"list", "--all-repos"}},
			{"get_session", map[string]any{"target": "feat"}, []string{"session", "show", "feat"}},
			{"get_session", map[string]any{"target": "web:^"}, []string{"session", "show", "web:^"}},
		} {
			mustEqualDoc(t, tc.tool+" "+fmt.Sprint(tc.args), s.doc(tc.tool, tc.args), h.jsonOf(tc.cmd...))
		}
	})
	t.Run("sessions of another repository", func(t *testing.T) {
		got := s.doc("list_sessions", map[string]any{"repo": "web"})
		h2 := *h
		h2.cwd = web
		mustEqualDoc(t, "list_sessions web", got, h2.jsonOf("list"))
		s.fails(2, "list_sessions", map[string]any{"repo": "web", "all_repos": true})
		s.fails(3, "list_sessions", map[string]any{"repo": "nope"})
	})
	t.Run("agents", func(t *testing.T) {
		got := s.doc("list_agents", nil)
		keys := configKeys(got)
		if got["schema"] != "wt.config.list.v1" || len(keys) == 0 || keys[0] != "agent" {
			t.Fatalf("keys %v", keys)
		}
		if first := got["keys"].([]any)[0].(map[string]any); first["value"] != "aider" {
			t.Errorf("agent %v", first)
		}
		if !slices.Contains(keys, "agents.aider.command") {
			t.Errorf("keys %v lack agents.aider.command", keys)
		}
		for _, k := range keys[1:] {
			if !strings.HasPrefix(k, "agents.") {
				t.Errorf("key %s", k)
			}
		}
		// The rows are those of wt config list, in its order.
		all := h.jsonOf("config", "list")
		var want []any
		for _, k := range all["keys"].([]any) {
			name := k.(map[string]any)["key"].(string)
			if name == "agent" {
				want = append([]any{k}, want...)
			} else if strings.HasPrefix(name, "agents.") {
				want = append(want, k)
			}
		}
		if !reflect.DeepEqual(got["keys"], want) {
			t.Errorf("keys %v, want %v", got["keys"], want)
		}
	})
	t.Run("profiles and launchers", func(t *testing.T) {
		profiles := configKeys(s.doc("list_profiles", nil))
		if profiles[0] != "default_profile" || !slices.Contains(profiles, "profiles.work.agent") {
			t.Errorf("profiles %v", profiles)
		}
		launchers := configKeys(s.doc("list_launchers", nil))
		if !slices.Contains(launchers, "launchers.tab.command") {
			t.Errorf("launchers %v", launchers)
		}
		for _, k := range launchers {
			if !strings.HasPrefix(k, "launchers.") {
				t.Errorf("launcher key %s", k)
			}
		}
	})
	t.Run("unknown worktree", func(t *testing.T) {
		e := s.fails(3, "get_session", map[string]any{"target": "nope"})
		if !strings.Contains(e["message"].(string), "nope") {
			t.Errorf("error %v", e)
		}
		res := s.call("get_session", map[string]any{"target": "nope"})
		if text := resultText(t, res); !strings.HasPrefix(text, "wt: ") || !strings.Contains(text, "\nhint: ") {
			t.Errorf("text %q", text)
		}
		// The server answers the next call.
		s.doc("get_session", map[string]any{"target": "feat"})
	})
	t.Run("missing argument", func(t *testing.T) {
		e := s.fails(2, "get_session", map[string]any{})
		if !strings.Contains(fmt.Sprint(e["message"]), "target") {
			t.Errorf("error %v", e)
		}
	})
	_ = feat
}

func configKeys(doc map[string]any) []string {
	var out []string
	for _, k := range doc["keys"].([]any) {
		out = append(out, k.(map[string]any)["key"].(string))
	}
	return out
}

func TestMCPResumeSession(t *testing.T) {
	h := newHarness(t)
	repo, feat := markRepo(h)
	h.activate()
	agents := "[agents.claude]\ncommand = [\"echo\", \"new\"]\nresume = [\"echo\", \"resume\", \"{agent_state.resume_ref}\"]\n"
	h.userConfig(agents)
	mustBeSilent(t, h.hook(hookInput("abc", feat), "claude", "start"))
	h.run("resume", "feat", "--agent=claude").mustCode(t, 0) // records the agent
	h.userConfig("[hooks]\npre-cd = [\"echo ran > " + filepath.ToSlash(filepath.Join(h.sb.Path("outside"), "hook.txt")) + "\"]\n\n" + agents)
	before := fileText(t, recordPath(repo, "feat"))
	s := h.serve()
	got := s.doc("resume_session", map[string]any{"target": "feat"})
	if got["schema"] != "wt.session.v1" || got["name"] != "feat" {
		t.Errorf("document %v", got)
	}
	mustContainPath(t, "brief", got["brief"].(string), feat)
	resume := got["resume"].(map[string]any)
	if resume["command"] != "wt resume feat" || resume["agent"] != "claude" || !strings.Contains(fmt.Sprint(resume["agent_command"]), "abc") {
		t.Errorf("resume %v", resume)
	}
	// The same line wt resume --dry-run would run.
	r := h.run("resume", "feat", "--dry-run")
	r.mustCode(t, 0)
	mustContain(t, "wt resume --dry-run", r.stdout+r.stderr, resume["agent_command"].(string))

	session := h.jsonOf("session", "show", "feat")
	delete(got, "brief")
	delete(got, "resume")
	comparablePaths(t, got, session)
	mustEqualDoc(t, "resume_session without brief and resume", got, session)
	if after := fileText(t, recordPath(repo, "feat")); after != before {
		t.Errorf("record changed:\n%s\nwas\n%s", after, before)
	}
	if exists(filepath.Join(h.sb.Path("outside"), "hook.txt")) {
		t.Error("a hook ran")
	}

	fresh := s.doc("resume_session", map[string]any{"target": "feat", "fresh": true})["resume"].(map[string]any)
	if strings.Contains(fmt.Sprint(fresh["agent_command"]), "abc") {
		t.Errorf("fresh %v", fresh)
	}
	none := s.doc("resume_session", map[string]any{"target": "^"})["resume"].(map[string]any)
	if none["agent"] != nil || none["agent_command"] != nil {
		t.Errorf("resume of the main worktree %v", none)
	}
}

// --- Session memory tools ---

func TestMCPNote(t *testing.T) {
	h := newHarness(t)
	repo, _ := markRepo(h)
	s := h.serve()
	got := s.doc("append_session_note", map[string]any{"target": "feat", "text": "token test written"})
	if got["schema"] != "wt.session.v1" || got["name"] != "feat" {
		t.Errorf("document %v", got)
	}
	mustEqualDoc(t, "append_session_note", got, h.jsonOf("session", "show", "feat"))
	lines := strings.Split(strings.TrimSuffix(fileText(t, journalPath(repo, "feat"))+"\n", "\n"), "\n")
	if last := lines[len(lines)-1]; !noteLine.MatchString(last) || !strings.HasSuffix(last, " token test written") {
		t.Errorf("journal %q", lines)
	}
	s.fails(2, "append_session_note", map[string]any{"target": "feat", "text": "two\nlines"})
	s.fails(3, "append_session_note", map[string]any{"target": "nope", "text": "x"})
}

func TestMCPStatus(t *testing.T) {
	t.Run("status from an agent", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		s := h.serve()
		got := s.doc("set_session_status", map[string]any{"target": "feat", "text": "review"})
		marker, _ := got["marker"].(map[string]any)
		if got["schema"] != "wt.mark.v1" || marker["source"] != "mcp" || marker["text"] != "review" {
			t.Errorf("document %v", got)
		}
		mustContain(t, "record", fileText(t, recordPath(repo, "feat")), "source = 'mcp'")
		mustEqualDoc(t, "set_session_status", got, h.jsonOf("mark", "feat"))

		// Kept by the agent's hooks.
		mustBeSilent(t, h.hook(hookInput("abc", feat), "claude", "prompt"))
		if m := markerOf(t, h, "feat"); m != "review" {
			t.Errorf("marker after a prompt %q", m)
		}
		mustContain(t, "record", fileText(t, recordPath(repo, "feat")), "source = 'mcp'")

		cleared := s.doc("set_session_status", map[string]any{"target": "feat", "clear": true})
		if cleared["marker"] != nil {
			t.Errorf("cleared %v", cleared)
		}
	})
	t.Run("usage errors", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		s := h.serve()
		s.fails(2, "set_session_status", map[string]any{"target": "feat"})
		s.fails(2, "set_session_status", map[string]any{"target": "feat", "text": "x", "clear": true})
		if exists(recordPath(repo, "feat")) {
			t.Error("a record was written")
		}
	})
	t.Run("clear a loose end", func(t *testing.T) {
		h := newHarness(t)
		repo, feat := markRepo(h)
		closeWith(t, h, feat, promiseMsg)
		if l := looseEndOf(t, repo, "feat"); l == nil {
			t.Fatal("no loose end")
		}
		s := h.serve()
		s.doc("set_session_status", map[string]any{"target": "feat", "clear": true})
		if m := markerOf(t, h, "feat"); m != "" {
			t.Errorf("marker %q", m)
		}
		if l := looseEndOf(t, repo, "feat"); l != nil {
			t.Errorf("loose end %v", l)
		}
	})
}

func TestMCPUpdateContext(t *testing.T) {
	t.Run("next step of a new context", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		s := h.serve()
		got := s.doc("update_session_context", map[string]any{"target": "feat", "section": "next_step", "text": "Write the expiry test"})
		if got["next_step"] != "Write the expiry test" {
			t.Errorf("next_step %v", got["next_step"])
		}
		want := "## Goal\n\n## Decisions\n\n## Next step\n\nWrite the expiry test\n\n## Links\n"
		if data, _ := os.ReadFile(contextPath(repo, "feat")); string(data) != want {
			t.Errorf("context.md %q, want %q", data, want)
		}
		mustEqualDoc(t, "update_session_context", got, h.jsonOf("session", "show", "feat"))
	})
	t.Run("other sections kept", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		h.run("session", "show", "feat").mustCode(t, 0) // gives feat its id
		h.sb.WriteFile(contextPath(repo, "feat"), "## Goal\n\nFix the token refresh.\n\n## Next step\n\nold step\n")
		s := h.serve()
		s.doc("update_session_context", map[string]any{"target": "feat", "section": "next_step", "text": "new step\n\n"})
		want := "## Goal\n\nFix the token refresh.\n\n## Next step\n\nnew step\n"
		if got := fileText(t, contextPath(repo, "feat")); got+"\n" != want && got != want {
			t.Errorf("context.md %q, want %q", got, want)
		}
	})
	t.Run("back to the template", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		s := h.serve()
		s.doc("update_session_context", map[string]any{"target": "feat", "section": "goal", "text": "g"})
		if !exists(contextPath(repo, "feat")) {
			t.Fatal("no context.md")
		}
		s.doc("update_session_context", map[string]any{"target": "feat", "section": "goal", "text": ""})
		if exists(contextPath(repo, "feat")) {
			t.Error("context.md equal to the template was kept")
		}
	})
	t.Run("errors", func(t *testing.T) {
		h := newHarness(t)
		repo, _ := markRepo(h)
		s := h.serve()
		e := s.fails(2, "update_session_context", map[string]any{"target": "feat", "section": "notes", "text": "x"})
		mustContain(t, "hints", fmt.Sprint(e["hints"]), "goal, decisions, next_step, links")
		s.fails(2, "update_session_context", map[string]any{"target": "feat", "section": "goal", "text": "bell\a"})
		s.fails(3, "update_session_context", map[string]any{"target": "nope", "section": "goal", "text": "x"})
		if exists(contextPath(repo, "feat")) {
			t.Error("a context was written")
		}
		// Tabs and line breaks are allowed.
		s.doc("update_session_context", map[string]any{"target": "feat", "section": "links", "text": "- a\tb\n- c"})
	})
}

// --- Session resources ---

func readResource(t *testing.T, s *mcpServer, uri string) (*sdk.ReadResourceResult, error) {
	t.Helper()
	return s.cs.ReadResource(context.Background(), &sdk.ReadResourceParams{URI: uri})
}

func mustBeNotFound(t *testing.T, s *mcpServer, uri string) {
	t.Helper()
	if res, err := readResource(t, s, uri); err == nil || !strings.Contains(strings.ToLower(err.Error()), "not found") {
		t.Errorf("%s: %v, %v; want not found", uri, res, err)
	}
}

func TestMCPResources(t *testing.T) {
	h := newHarness(t)
	repo, _ := markRepo(h)
	fix := h.sb.Path("repo.worktrees", "fix")
	h.sb.AddWorktree(repo, fix, "fix")
	h.run("session", "show", "feat").mustCode(t, 0)
	h.run("session", "show", "fix").mustCode(t, 0)
	h.sb.WriteFile(contextPath(repo, "feat"), "## Goal\n\nFix the token refresh.\n")
	h.run("session", "note", "fix", "started").mustCode(t, 0)
	s := h.serve()

	t.Run("listed resources", func(t *testing.T) {
		res, err := s.cs.ListResources(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		var uris []string
		for _, r := range res.Resources {
			uris = append(uris, r.URI)
		}
		slices.Sort(uris)
		if want := []string{"wt://session/repo/feat/context", "wt://session/repo/fix/journal"}; !slices.Equal(uris, want) {
			t.Errorf("resources %v, want %v", uris, want)
		}
	})
	t.Run("read a context", func(t *testing.T) {
		res, err := readResource(t, s, "wt://session/repo/feat/context")
		if err != nil {
			t.Fatal(err)
		}
		if c := res.Contents[0]; c.Text != "## Goal\n\nFix the token refresh.\n" || c.MIMEType != "text/markdown" {
			t.Errorf("contents %+v", c)
		}
	})
	t.Run("missing journal", func(t *testing.T) {
		mustBeNotFound(t, s, "wt://session/repo/feat/journal")
		mustBeNotFound(t, s, "wt://session/repo/nope/context")
		mustBeNotFound(t, s, "wt://session/repo/feat/logs/pre-cd")
	})
	t.Run("log of a background hook", func(t *testing.T) {
		log := filepath.Join(repo, ".git", "wt", "logs", "feat", "post-cd.log")
		h.sb.WriteFile(log, "$ make setup\nok\n")
		res, err := readResource(t, s, "wt://session/repo/feat/logs/post-cd")
		if err != nil {
			t.Fatal(err)
		}
		if c := res.Contents[0]; c.Text != "$ make setup\nok\n" || c.MIMEType != "text/plain" {
			t.Errorf("contents %+v", c)
		}
		list, err := s.cs.ListResources(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(list.Resources, func(r *sdk.Resource) bool { return r.URI == "wt://session/repo/feat/logs/post-cd" }) {
			t.Errorf("the log is not listed: %v", list.Resources)
		}
	})
	t.Run("reading changes nothing", func(t *testing.T) {
		if exists(recordPath(repo, "feat")) {
			before := fileText(t, recordPath(repo, "feat"))
			readResource(t, s, "wt://session/repo/feat/context")
			if fileText(t, recordPath(repo, "feat")) != before {
				t.Error("the record changed")
			}
		}
	})
}

func TestMCPResourcesOfAnotherRepository(t *testing.T) {
	h := newHarness(t)
	root, _ := crossWorkspace(h)
	api, web := filepath.Join(root, "api"), filepath.Join(root, "web")
	h.cwd = api
	h.run("session", "note", "feat", "from api").mustCode(t, 0)
	h.cwd = web
	s := h.serve()
	res, err := readResource(t, s, "wt://session/api/feat/journal")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(res.Contents[0].Text, " from api\n") {
		t.Errorf("journal %q", res.Contents[0].Text)
	}
	list, err := s.cs.ListResources(context.Background(), nil)
	if err != nil || len(list.Resources) != 0 {
		t.Errorf("resources of web %v, %v", list, err)
	}

	// Without repos_root, only the repository of the server is known.
	h2 := newHarness(t)
	root2, _ := crossWorkspace(h2)
	h2.cwd = filepath.Join(root2, "api")
	h2.run("session", "note", "feat", "from api").mustCode(t, 0)
	h2.userConfig("")
	h2.cwd = filepath.Join(root2, "web")
	mustBeNotFound(t, h2.serve(), "wt://session/api/feat/journal")
}

// --- Handoff prompt ---

func TestMCPHandoff(t *testing.T) {
	h := newHarness(t)
	repo, feat := markRepo(h)
	h.run("session", "show", "feat").mustCode(t, 0)
	h.sb.WriteFile(contextPath(repo, "feat"), "## Goal\n\nFix the token refresh.\n")
	var journal strings.Builder
	for i := 1; i <= 25; i++ {
		fmt.Fprintf(&journal, "- 2026-11-29T22:%02d:00Z note number %d\n", i, i)
	}
	h.sb.WriteFile(journalPath(repo, "feat"), journal.String())
	s := h.serve()
	ctx := context.Background()
	res, err := s.cs.GetPrompt(ctx, &sdk.GetPromptParams{Name: "handoff", Arguments: map[string]string{"target": "feat"}})
	if err != nil {
		t.Fatal(err)
	}
	text := res.Messages[0].Content.(*sdk.TextContent).Text
	brief := h.run("session", "show", "feat")
	brief.mustCode(t, 0)
	mustContain(t, "handoff", text, brief.stdout, "Fix the token refresh.", "note number 6\n", "note number 25\n")
	mustContainPath(t, "handoff", text, feat)
	for i := 1; i <= 5; i++ {
		if strings.Contains(text, fmt.Sprintf("note number %d\n", i)) {
			t.Errorf("note %d shown", i)
		}
	}

	res, err = s.cs.GetPrompt(ctx, &sdk.GetPromptParams{Name: "handoff", Arguments: map[string]string{"target": "^"}})
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, "handoff of ^", res.Messages[0].Content.(*sdk.TextContent).Text, "(no context)", "(no notes)")

	if _, err := s.cs.GetPrompt(ctx, &sdk.GetPromptParams{Name: "handoff", Arguments: map[string]string{"target": "nope"}}); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Errorf("err %v", err)
	}
}
