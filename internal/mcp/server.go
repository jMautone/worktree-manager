package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// Groups are the groups of tools, the values of mcp.tools: read, the tools
// that only read, the resources and the prompt; sessions, the tools that
// write in one session; and orchestration, the tools that create, launch,
// sync and close sessions.
var Groups = []string{GroupRead, GroupSessions, GroupOrchestration}

const (
	GroupRead          = "read"
	GroupSessions      = "sessions"
	GroupOrchestration = "orchestration"
)

// Instructions are what the server tells a client about itself.
const Instructions = `wt manages git worktrees as sessions: a worktree plus its record (marker, ` +
	`variables, agent, last use) and its working memory (context.md, journal.md). ` +
	`The read tools list repositories and sessions and return the same JSON documents as ` +
	`wt's --json; the sessions tools write only in the memory of one session: a note in ` +
	`its journal, its marker, or a section of its context; the orchestration tools, when ` +
	`the user turns them on, create worktrees, open sessions of other agents in a new ` +
	`terminal with a task, sync worktrees and close them, as the wt commands they name ` +
	`do: close_session removes only with confirm: true. A target is resolved as wt ` +
	`resolves it in the server's directory: a worktree's name or branch, <repo>:<name>, ` +
	`@ for the worktree of that directory and ^ for the main one. A failed tool returns ` +
	`the wt.error.v1 document, whose code is wt's exit code.`

// Options configure a server.
type Options struct {
	Version string   // the version of wt
	Groups  []string // the groups of mcp.tools
	// Documents holds, for each tool, a value of the type of its document,
	// from which its output schema is derived.
	Documents map[string]any
}

// Server is the MCP server of wt: the tools of its groups, and with read,
// the resources and the prompt. It is served with Run.
type Server struct {
	b     Backend
	o     Options
	read  bool
	tools []*tool // sorted by name
}

// New is the server of b with the groups of o.
func New(b Backend, o Options) (*Server, error) {
	s := &Server{b: b, o: o, read: slices.Contains(o.Groups, GroupRead)}
	for _, t := range tools(b) {
		if !slices.Contains(o.Groups, t.group) {
			continue
		}
		doc, ok := o.Documents[t.name]
		if !ok {
			return nil, fmt.Errorf("no document for the tool %s", t.name)
		}
		t.input = inputSchema(t.in)
		t.output = outputSchema(reflect.TypeOf(doc))
		s.tools = append(s.tools, t)
	}
	slices.SortFunc(s.tools, func(a, b *tool) int { return strings.Compare(a.name, b.name) })
	return s, nil
}

func (s *Server) info() map[string]any {
	return map[string]any{"name": "wt", "version": s.o.Version}
}

func (s *Server) capabilities() map[string]any {
	caps := map[string]any{"tools": map[string]any{}}
	if s.read {
		caps["resources"] = map[string]any{}
		caps["prompts"] = map[string]any{}
	}
	return caps
}

// initialize answers the handshake of the revisions before 2026-07-28.
func (s *Server) initialize(params json.RawMessage) (map[string]any, *rpcError) {
	var p struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if len(params) > 0 && json.Unmarshal(params, &p) != nil {
		return nil, invalidParams("invalid initialize params")
	}
	return map[string]any{
		"protocolVersion": negotiate(p.ProtocolVersion),
		"capabilities":    s.capabilities(),
		"serverInfo":      s.info(),
		"instructions":    Instructions,
	}, nil
}

// dispatch answers a call other than initialize. modern tells whether it
// follows the revision 2026-07-28.
func (s *Server) dispatch(ctx context.Context, req request, modern bool) (res map[string]any, err *rpcError) {
	defer func() {
		if r := recover(); r != nil {
			res, err = nil, &rpcError{Code: codeInternalError, Message: "internal error: " + sprint(r)}
		}
	}()
	switch req.Method {
	case "ping":
		if modern {
			return nil, &rpcError{Code: codeMethodNotFound, Message: `"ping" is not part of the revision 2026-07-28`}
		}
		res = map[string]any{}
	case "initialize":
		return nil, &rpcError{Code: codeMethodNotFound, Message: `"initialize" is not part of the revision 2026-07-28`}
	case "server/discover":
		if !modern {
			return nil, &rpcError{Code: codeMethodNotFound, Message: `"server/discover" needs the revision 2026-07-28`}
		}
		res = map[string]any{"supportedVersions": Revisions, "capabilities": s.capabilities(), "instructions": Instructions}
	case "tools/list":
		res = s.listTools()
	case "tools/call":
		res, err = s.callTool(ctx, req.Params)
	case "resources/list":
		res, err = s.listResources(ctx)
	case "resources/templates/list":
		res = s.listTemplates()
	case "resources/read":
		res, err = s.readResource(ctx, req.Params, modern)
	case "prompts/list":
		res = s.listPrompts()
	case "prompts/get":
		res, err = s.getPrompt(ctx, req.Params)
	default:
		return nil, &rpcError{Code: codeMethodNotFound, Message: "method not found: " + req.Method}
	}
	if err != nil {
		return nil, err
	}
	if modern {
		annotate(res, req.Method, s.info())
	}
	return res, nil
}
