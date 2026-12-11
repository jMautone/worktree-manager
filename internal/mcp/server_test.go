package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// doc is the document the fake backend returns.
type doc struct {
	Schema string `json:"schema"`
	Name   string `json:"name"`
	Count  int    `json:"count"`
}

// fake is a Backend that records its calls and returns doc, or err.
type fake struct {
	mu        sync.Mutex
	calls     []string
	err       error
	resources []Resource
	files     map[string]string // by URI
	handoff   Handoff
}

func (f *fake) call(name string, args any) (any, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, fmt.Sprintf("%s %+v", name, args))
	if f.err != nil {
		return nil, f.err
	}
	return doc{Schema: "wt.test.v1", Name: name}, nil
}

func (f *fake) ListRepos(context.Context) (any, error) { return f.call("ListRepos", nil) }
func (f *fake) ListSessions(_ context.Context, a ListArgs) (any, error) {
	return f.call("ListSessions", a)
}
func (f *fake) GetSession(_ context.Context, t string) (any, error) { return f.call("GetSession", t) }
func (f *fake) ResumeSession(_ context.Context, a ResumeArgs) (any, error) {
	return f.call("ResumeSession", a)
}
func (f *fake) ConfigTable(_ context.Context, t string) (any, error) {
	return f.call("ConfigTable", t)
}
func (f *fake) AppendNote(_ context.Context, a NoteArgs) (any, error) { return f.call("AppendNote", a) }
func (f *fake) SetStatus(_ context.Context, a StatusArgs) (any, error) {
	return f.call("SetStatus", fmt.Sprintf("%s %v %v", a.Target, a.Text != nil, a.Clear))
}
func (f *fake) UpdateContext(_ context.Context, a ContextArgs) (any, error) {
	return f.call("UpdateContext", a)
}
func (f *fake) CreateWorktree(_ context.Context, a CreateArgs) (any, error) {
	return f.call("CreateWorktree", a.Name)
}
func (f *fake) CreateSession(_ context.Context, a SessionArgs) (any, error) {
	return f.call("CreateSession", a.Name)
}
func (f *fake) LaunchSession(_ context.Context, a LaunchArgs) (any, error) {
	return f.call("LaunchSession", a.Target)
}
func (f *fake) SyncWorktrees(_ context.Context, a SyncArgs) (any, error) {
	return f.call("SyncWorktrees", fmt.Sprintf("%q %v", a.Names, Is(a.All)))
}
func (f *fake) CloseSession(_ context.Context, a CloseArgs, remove bool) (any, error) {
	return f.call("CloseSession", fmt.Sprintf("%s remove=%v", a.Target, remove))
}

func (f *fake) Resources(context.Context) ([]Resource, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.resources), nil
}

func (f *fake) ReadResource(_ context.Context, r Resource) (string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	text, ok := f.files[r.URI()]
	return text, ok, nil
}

func (f *fake) Handoff(_ context.Context, target string) (Handoff, error) {
	if target == "nope" {
		return Handoff{}, errors.New(`no worktree named "nope"`)
	}
	h := f.handoff
	h.Title = target
	return h, nil
}

var allDocuments = map[string]any{
	"list_repos": doc{}, "list_sessions": doc{}, "get_session": doc{}, "resume_session": doc{},
	"list_profiles": doc{}, "list_agents": doc{}, "list_launchers": doc{},
	"append_session_note": doc{}, "set_session_status": doc{}, "update_session_context": doc{},
	"create_worktree": doc{}, "create_session": doc{}, "launch_session": doc{}, "sync_worktrees": doc{}, "close_session": doc{},
}

// connect serves b with groups over pipes, with Run, and returns a client
// of the SDK, of the newest revision, connected to it.
func connect(t *testing.T, b Backend, groups ...string) *sdk.ClientSession {
	t.Helper()
	return connectWith(t, b, "", groups...)
}

// connectWith is connect with a client of the revision version ("" for
// the SDK's newest).
func connectWith(t *testing.T, b Backend, version string, groups ...string) *sdk.ClientSession {
	t.Helper()
	srv, err := New(b, Options{Version: "1.2.3", Groups: groups, Documents: allDocuments})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, srv, inR, outW)
		outW.Close()
	}()
	cs, err := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil).
		Connect(ctx, &sdk.IOTransport{Reader: outR, Writer: inW}, &sdk.ClientSessionOptions{ProtocolVersion: version})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cs.Close()
		if err := <-done; err != nil && !errors.Is(err, io.ErrClosedPipe) {
			t.Errorf("Run: %v", err)
		}
	})
	return cs
}

func toolNames(t *testing.T, cs *sdk.ClientSession) []string {
	t.Helper()
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
	}
	return names
}

var readTools = []string{"get_session", "list_agents", "list_launchers", "list_profiles", "list_repos", "list_sessions", "resume_session"}
var sessionTools = []string{"append_session_note", "set_session_status", "update_session_context"}
var orchestrationTools = []string{"close_session", "create_session", "create_worktree", "launch_session", "sync_worktrees"}

func TestGroups(t *testing.T) {
	all := slices.Sorted(slices.Values(append(append(slices.Clone(readTools), sessionTools...), orchestrationTools...)))
	byDefault := slices.Sorted(slices.Values(append(slices.Clone(readTools), sessionTools...)))
	for _, tc := range []struct {
		groups     []string
		tools      []string
		resources  bool
		promptsLen int
	}{
		{Groups, all, true, 1},
		{[]string{GroupRead, GroupSessions}, byDefault, true, 1},
		{[]string{GroupOrchestration}, orchestrationTools, false, 0},
		{[]string{GroupRead}, readTools, true, 1},
		{[]string{GroupSessions}, sessionTools, false, 0},
		{nil, nil, false, 0},
	} {
		t.Run(strings.Join(tc.groups, ","), func(t *testing.T) {
			cs := connect(t, &fake{}, tc.groups...)
			if got := toolNames(t, cs); !slices.Equal(got, tc.tools) {
				t.Errorf("tools = %v, want %v", got, tc.tools)
			}
			ctx := context.Background()
			caps := cs.InitializeResult().Capabilities
			if (caps.Resources != nil) != tc.resources {
				t.Errorf("resources capability = %v, want %v", caps.Resources != nil, tc.resources)
			}
			if tc.resources {
				tpl, err := cs.ListResourceTemplates(ctx, nil)
				if err != nil {
					t.Fatal(err)
				}
				if len(tpl.ResourceTemplates) != 3 {
					t.Errorf("templates = %d, want 3", len(tpl.ResourceTemplates))
				}
			}
			// Without the capability, the lists are empty.
			p, err := cs.ListPrompts(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(p.Prompts) != tc.promptsLen {
				t.Errorf("prompts = %d, want %d", len(p.Prompts), tc.promptsLen)
			}
			r, err := cs.ListResources(ctx, nil)
			if err != nil || len(r.Resources) != 0 {
				t.Errorf("resources = %v, %v", r, err)
			}
		})
	}
}

func TestUnlistedToolChangesNothing(t *testing.T) {
	f := &fake{}
	cs := connect(t, f, GroupRead)
	res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: "append_session_note", Arguments: map[string]any{"target": "feat", "text": "x"}})
	if err == nil && !res.IsError {
		t.Fatal("append_session_note answered without the group sessions")
	}
	if len(f.calls) != 0 {
		t.Errorf("calls = %v", f.calls)
	}
}

func TestServerIdentity(t *testing.T) {
	cs := connect(t, &fake{}, Groups...)
	init := cs.InitializeResult()
	if init.ServerInfo.Name != "wt" || init.ServerInfo.Version != "1.2.3" {
		t.Errorf("server info = %+v", init.ServerInfo)
	}
	if init.Instructions != Instructions || !strings.Contains(Instructions, "wt.error.v1") {
		t.Errorf("instructions = %q", init.Instructions)
	}
}

func TestToolSchemasAndAnnotations(t *testing.T) {
	cs := connect(t, &fake{}, Groups...)
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range res.Tools {
		in := asSchema(t, tool.InputSchema)
		if in["type"] != "object" || in["additionalProperties"] == nil || in["additionalProperties"] == true {
			t.Errorf("%s: input schema %v does not forbid unknown arguments", tool.Name, in)
		}
		out := asSchema(t, tool.OutputSchema)
		props, _ := out["properties"].(map[string]any)
		if props["schema"] == nil {
			t.Errorf("%s: output schema %v has no schema property", tool.Name, out)
		}
		if tool.Description == "" {
			t.Errorf("%s: no description", tool.Name)
		}
		a := tool.Annotations
		read := slices.Contains(readTools, tool.Name)
		if a.ReadOnlyHint != read {
			t.Errorf("%s: readOnlyHint = %v", tool.Name, a.ReadOnlyHint)
		}
		orchestration := slices.Contains(orchestrationTools, tool.Name)
		destructive := tool.Name == "close_session" || tool.Name == "sync_worktrees"
		if !read && (a.DestructiveHint == nil || *a.DestructiveHint != destructive) {
			t.Errorf("%s: destructiveHint = %v", tool.Name, a.DestructiveHint)
		}
		if a.OpenWorldHint == nil || *a.OpenWorldHint != orchestration {
			t.Errorf("%s: openWorldHint = %v", tool.Name, a.OpenWorldHint)
		}
		idempotent := read || !orchestration && tool.Name != "append_session_note"
		if a.IdempotentHint != idempotent {
			t.Errorf("%s: idempotentHint = %v, want %v", tool.Name, a.IdempotentHint, idempotent)
		}
	}
	required := map[string][]string{
		"get_session":            {"target"},
		"append_session_note":    {"target", "text"},
		"update_session_context": {"section", "target", "text"},
		"set_session_status":     {"target"},
		"create_worktree":        {"name"},
		"create_session":         {"name"},
		"launch_session":         {"target"},
		"sync_worktrees":         nil,
		"close_session":          {"target"},
	}
	for _, tool := range res.Tools {
		want, ok := required[tool.Name]
		if !ok {
			continue
		}
		var got []string
		req, _ := asSchema(t, tool.InputSchema)["required"].([]any)
		for _, r := range req {
			got = append(got, r.(string))
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s: required = %v, want %v", tool.Name, got, want)
		}
	}
}

func asSchema(t *testing.T, s any) map[string]any {
	t.Helper()
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestMissingDocument(t *testing.T) {
	if _, err := New(&fake{}, Options{Groups: Groups, Documents: map[string]any{}}); err == nil {
		t.Fatal("New without documents succeeded")
	}
}

func callTool(t *testing.T, cs *sdk.ClientSession, name string, args map[string]any) *sdk.CallToolResult {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return res
}

func text(t *testing.T, res *sdk.CallToolResult) string {
	t.Helper()
	if len(res.Content) != 1 {
		t.Fatalf("content = %v", res.Content)
	}
	tc, ok := res.Content[0].(*sdk.TextContent)
	if !ok {
		t.Fatalf("content = %T", res.Content[0])
	}
	return tc.Text
}

func structured(t *testing.T, res *sdk.CallToolResult) map[string]any {
	t.Helper()
	return asSchema(t, res.StructuredContent)
}

func TestToolResult(t *testing.T) {
	f := &fake{}
	cs := connect(t, f, Groups...)
	for name, args := range map[string]map[string]any{
		"list_repos":             {},
		"list_sessions":          {"full": true},
		"get_session":            {"target": "feat"},
		"resume_session":         {"target": "feat", "fresh": true},
		"list_profiles":          {},
		"list_agents":            {},
		"list_launchers":         {},
		"append_session_note":    {"target": "feat", "text": "hi"},
		"set_session_status":     {"target": "feat", "text": "review"},
		"update_session_context": {"target": "feat", "section": "goal", "text": "g"},
	} {
		res := callTool(t, cs, name, args)
		if res.IsError {
			t.Errorf("%s: error %s", name, text(t, res))
			continue
		}
		got := structured(t, res)
		if got["schema"] != "wt.test.v1" {
			t.Errorf("%s: structured = %v", name, got)
		}
		var fromText map[string]any
		if err := json.Unmarshal([]byte(text(t, res)), &fromText); err != nil || !reflect.DeepEqual(fromText, got) {
			t.Errorf("%s: text %q is not the structured content %v", name, text(t, res), got)
		}
	}
	want := []string{
		"ConfigTable agents", "ConfigTable launchers", "ConfigTable profiles",
		"ListSessions {Repo: AllRepos:false Full:true}",
		"ResumeSession {Target:feat Agent: Fresh:true}",
		"SetStatus feat true false",
		"UpdateContext {Target:feat Section:goal Text:g}",
	}
	for _, w := range want {
		if !slices.Contains(f.calls, w) {
			t.Errorf("calls %q lack %q", f.calls, w)
		}
	}
}

func TestToolErrors(t *testing.T) {
	f := &fake{err: &ToolError{Code: 3, Message: `no worktree named "nope"`, Hints: []string{"run 'wt list' to see the worktrees"}}}
	cs := connect(t, f, Groups...)
	res := callTool(t, cs, "get_session", map[string]any{"target": "nope"})
	if !res.IsError {
		t.Fatal("not an error")
	}
	if got, want := text(t, res), "wt: no worktree named \"nope\"\nhint: run 'wt list' to see the worktrees"; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
	got := structured(t, res)
	want := map[string]any{"schema": "wt.error.v1", "code": float64(3), "message": `no worktree named "nope"`, "hints": []any{"run 'wt list' to see the worktrees"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("structured = %v, want %v", got, want)
	}

	// Any other error has code 1, and no hints.
	f.err = errors.New("disk on fire")
	res = callTool(t, cs, "list_repos", map[string]any{})
	if got := structured(t, res); !res.IsError || got["code"] != float64(1) || got["hints"] != nil || text(t, res) != "wt: disk on fire" {
		t.Errorf("result = %v %q", got, text(t, res))
	}

	// The server answers the next call.
	f.err = nil
	if res := callTool(t, cs, "get_session", map[string]any{"target": "feat"}); res.IsError {
		t.Errorf("next call: %s", text(t, res))
	}
}

func TestArgumentErrors(t *testing.T) {
	f := &fake{}
	cs := connect(t, f, Groups...)
	for _, tc := range []struct {
		name  string
		tool  string
		args  map[string]any
		names string
		code  float64
	}{
		{"missing", "get_session", map[string]any{}, "target", 2},
		{"unknown", "get_session", map[string]any{"target": "feat", "color": "red"}, "color", 2},
		{"wrong type", "list_sessions", map[string]any{"full": "yes"}, "full", 2},
		{"null for a string", "get_session", map[string]any{"target": nil}, "target", 2},
		{"repo with all_repos", "list_sessions", map[string]any{"repo": "api", "all_repos": true}, "all_repos", 2},
		{"neither text nor clear", "set_session_status", map[string]any{"target": "feat"}, "clear", 2},
		{"text and clear", "set_session_status", map[string]any{"target": "feat", "text": "x", "clear": true}, "clear", 2},
		{"number in names", "sync_worktrees", map[string]any{"names": []any{"feat", 3}}, "names", 2},
		{"names not an array", "sync_worktrees", map[string]any{"names": "feat"}, "names", 2},
		{"all with names", "sync_worktrees", map[string]any{"names": []any{"feat"}, "all": true}, "all", 2},
		{"empty base", "sync_worktrees", map[string]any{"base": " "}, "base", 2},
		{"not a dry run without confirm", "close_session", map[string]any{"target": "feat", "dry_run": false}, "confirm", 2},
		{"launcher not a string", "create_session", map[string]any{"name": "feat", "launcher": []any{"sh", "-c"}}, "launcher", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: tc.tool, Arguments: tc.args})
			if err != nil {
				t.Fatal(err)
			}
			if !res.IsError {
				t.Fatal("not an error")
			}
			if got := text(t, res); !strings.Contains(got, tc.names) {
				t.Errorf("text %q does not name %s", got, tc.names)
			}
			if got := structured(t, res); got["code"] != tc.code || got["schema"] != "wt.error.v1" {
				t.Errorf("structured = %v", got)
			}
		})
	}
	if len(f.calls) != 0 {
		t.Errorf("calls = %v", f.calls)
	}
}

func TestResourceURI(t *testing.T) {
	for _, tc := range []struct {
		uri string
		r   Resource
		ok  bool
	}{
		{"wt://session/app/feat/context", Resource{Repo: "app", Name: "feat", Kind: KindContext}, true},
		{"wt://session/app/feat/journal", Resource{Repo: "app", Name: "feat", Kind: KindJournal}, true},
		{"wt://session/app/feat/logs/post-cd", Resource{Repo: "app", Name: "feat", Kind: KindLogs, Event: "post-cd"}, true},
		{"wt://session/my%20app/feat%2Fx/context", Resource{Repo: "my app", Name: "feat/x", Kind: KindContext}, true},
		{"wt://session/app/feat/logs", Resource{}, false},
		{"wt://session/app/feat/context/x", Resource{}, false},
		{"wt://session/app/feat/notes", Resource{}, false},
		{"wt://session/app//context", Resource{}, false},
		{"wt://other/app/feat/context", Resource{}, false},
		{"wt://session/app/feat%zz/context", Resource{}, false},
	} {
		r, ok := ParseURI(tc.uri)
		if ok != tc.ok || r != tc.r {
			t.Errorf("ParseURI(%q) = %+v, %v; want %+v, %v", tc.uri, r, ok, tc.r, tc.ok)
		}
		if ok && r.URI() != tc.uri {
			t.Errorf("URI() = %q, want %q", r.URI(), tc.uri)
		}
	}
}

func TestResources(t *testing.T) {
	ctxRes := Resource{Repo: "app", Name: "feat", Kind: KindContext}
	f := &fake{
		resources: []Resource{ctxRes},
		files:     map[string]string{ctxRes.URI(): "## Goal\n\nFix it.\n"},
	}
	cs := connect(t, f, Groups...)
	ctx := context.Background()

	uris := func() []string {
		res, err := cs.ListResources(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, r := range res.Resources {
			out = append(out, r.URI+" "+r.MIMEType)
		}
		return out
	}
	if got, want := uris(), []string{"wt://session/app/feat/context text/markdown"}; !slices.Equal(got, want) {
		t.Errorf("resources = %v, want %v", got, want)
	}
	// The list is computed again on each request.
	logRes := Resource{Repo: "app", Name: "fix", Kind: KindLogs, Event: "post-cd"}
	f.mu.Lock()
	f.resources = append(f.resources, logRes)
	f.files[logRes.URI()] = "$ make\n"
	f.mu.Unlock()
	if got, want := uris(), []string{"wt://session/app/feat/context text/markdown", "wt://session/app/fix/logs/post-cd text/plain"}; !slices.Equal(got, want) {
		t.Errorf("resources = %v, want %v", got, want)
	}

	read, err := cs.ReadResource(ctx, &sdk.ReadResourceParams{URI: ctxRes.URI()})
	if err != nil {
		t.Fatal(err)
	}
	if c := read.Contents; len(c) != 1 || c[0].Text != "## Goal\n\nFix it.\n" || c[0].MIMEType != "text/markdown" || c[0].URI != ctxRes.URI() {
		t.Errorf("contents = %+v", c[0])
	}
	read, err = cs.ReadResource(ctx, &sdk.ReadResourceParams{URI: logRes.URI()})
	if err != nil || read.Contents[0].MIMEType != "text/plain" {
		t.Errorf("log: %v %+v", err, read)
	}

	for _, uri := range []string{"wt://session/app/feat/journal", "wt://session/app/feat/notes", "wt://session/app/feat/logs/pre-create"} {
		_, err := cs.ReadResource(ctx, &sdk.ReadResourceParams{URI: uri})
		if err == nil || !strings.Contains(strings.ToLower(err.Error()), "not found") {
			t.Errorf("%s: err = %v, want not found", uri, err)
		}
	}
}

func TestHandoffText(t *testing.T) {
	var journal strings.Builder
	for i := 1; i <= 25; i++ {
		fmt.Fprintf(&journal, "- 2026-12-06T10:%02d:00Z note %d\n", i, i)
	}
	full := Handoff{Title: "feat", Brief: "feat\npath      /x/feat\n", Context: "## Goal\n\nFix the token refresh.\n", HasContext: true, Journal: journal.String()}
	got := full.Text()
	want := "Continue the work of the session feat with wt. Its brief, context and latest notes follow.\n\n" +
		"feat\npath      /x/feat\n\n## Context\n\n## Goal\n\nFix the token refresh.\n\n## Journal\n\n"
	if !strings.HasPrefix(got, want) {
		t.Errorf("text = %q, want prefix %q", got, want)
	}
	for i := 1; i <= 25; i++ {
		has := strings.Contains(got, fmt.Sprintf(" note %d\n", i))
		if has != (i > 5) {
			t.Errorf("note %d shown = %v", i, has)
		}
	}
	if !strings.HasSuffix(got, "note 25\n") {
		t.Errorf("text does not end with the last note: %q", got)
	}

	empty := Handoff{Title: "app:feat", Brief: "app:feat\n", Context: "\n", HasContext: true}
	got = empty.Text()
	if !strings.Contains(got, "session app:feat ") || !strings.Contains(got, "## Context\n\n(no context)\n\n## Journal\n\n(no notes)\n") {
		t.Errorf("text = %q", got)
	}
}

func TestHandoffPrompt(t *testing.T) {
	f := &fake{handoff: Handoff{Brief: "feat\n", Journal: "- 2026-12-06T10:00:00Z hi\n"}}
	cs := connect(t, f, Groups...)
	ctx := context.Background()
	res, err := cs.GetPrompt(ctx, &sdk.GetPromptParams{Name: "handoff", Arguments: map[string]string{"target": "feat"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Messages) != 1 || res.Messages[0].Role != "user" {
		t.Fatalf("messages = %+v", res.Messages)
	}
	if got := res.Messages[0].Content.(*sdk.TextContent).Text; !strings.Contains(got, "(no context)") || !strings.Contains(got, "hi\n") {
		t.Errorf("text = %q", got)
	}
	if _, err := cs.GetPrompt(ctx, &sdk.GetPromptParams{Name: "handoff", Arguments: map[string]string{"target": "nope"}}); err == nil || !strings.Contains(err.Error(), `no worktree named "nope"`) {
		t.Errorf("err = %v", err)
	}
	if _, err := cs.GetPrompt(ctx, &sdk.GetPromptParams{Name: "handoff"}); err == nil || !strings.Contains(err.Error(), "target") {
		t.Errorf("err = %v", err)
	}
}

func TestRunAnswersBeforeEOF(t *testing.T) {
	srv, err := New(&fake{}, Options{Version: "1", Groups: Groups, Documents: allDocuments})
	if err != nil {
		t.Fatal(err)
	}
	in := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":"two","method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"get_session","arguments":{"target":"feat"}}}`,
	}, "\n") + "\n"
	var out syncBuffer
	if err := Run(context.Background(), srv, strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var m struct {
			ID     any             `json:"id"`
			Result json.RawMessage `json:"result"`
		}
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("line %q: %v", line, err)
		}
		if m.Result != nil {
			ids[fmt.Sprint(m.ID)] = true
		}
	}
	for _, id := range []string{"1", "two", "3"} {
		if !ids[id] {
			t.Errorf("no answer to %s in %q", id, out.String())
		}
	}
}

type syncBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func TestCloseSessionModes(t *testing.T) {
	for _, tc := range []struct {
		name string
		args map[string]any
		want string
	}{
		{"by default a dry run", map[string]any{"target": "feat"}, "remove=false"},
		{"confirm", map[string]any{"target": "feat", "confirm": true}, "remove=true"},
		{"confirm and dry_run false", map[string]any{"target": "feat", "confirm": true, "dry_run": false}, "remove=true"},
		{"confirm and dry_run", map[string]any{"target": "feat", "confirm": true, "dry_run": true}, "remove=false"},
		{"nulls", map[string]any{"target": "feat", "confirm": nil, "dry_run": nil}, "remove=false"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &fake{}
			cs := connect(t, f, GroupOrchestration)
			res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: "close_session", Arguments: tc.args})
			if err != nil || res.IsError {
				t.Fatalf("close_session: %v, %v", res, err)
			}
			if len(f.calls) != 1 || !strings.HasSuffix(f.calls[0], tc.want) {
				t.Errorf("calls = %v, want %s", f.calls, tc.want)
			}
		})
	}
}

func TestSyncNames(t *testing.T) {
	f := &fake{}
	cs := connect(t, f, GroupOrchestration)
	for _, args := range []map[string]any{{"names": []any{"feat", "fix"}}, {"names": nil}, {}} {
		res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: "sync_worktrees", Arguments: args})
		if err != nil || res.IsError {
			t.Fatalf("sync_worktrees %v: %v, %v", args, res, err)
		}
	}
	want := []string{`SyncWorktrees ["feat" "fix"] false`, `SyncWorktrees [] false`, `SyncWorktrees [] false`}
	if !slices.Equal(f.calls, want) {
		t.Errorf("calls = %q, want %q", f.calls, want)
	}
}
