package mcp

import (
	"context"
	"encoding/json"
	"reflect"
)

// Backend does what the tools, resources and prompt of the server do. A
// document is the value whose JSON the tool returns; an error is a
// *ToolError, or any other error with exit code 1.
type Backend interface {
	ListRepos(ctx context.Context) (any, error)
	ListSessions(ctx context.Context, args ListArgs) (any, error)
	GetSession(ctx context.Context, target string) (any, error)
	ResumeSession(ctx context.Context, args ResumeArgs) (any, error)
	// ConfigTable is wt config list with only the keys of the named table
	// table: agents, launchers or profiles.
	ConfigTable(ctx context.Context, table string) (any, error)
	AppendNote(ctx context.Context, args NoteArgs) (any, error)
	SetStatus(ctx context.Context, args StatusArgs) (any, error)
	UpdateContext(ctx context.Context, args ContextArgs) (any, error)

	// Resources are the files of the sessions of the repository of the
	// server's directory that exist.
	Resources(ctx context.Context) ([]Resource, error)
	// ReadResource reads the file of r; ok is false when its session
	// cannot be resolved or the file does not exist.
	ReadResource(ctx context.Context, r Resource) (text string, ok bool, err error)
	// Handoff reads what the prompt handoff shows of the session target.
	Handoff(ctx context.Context, target string) (Handoff, error)
}

// NoArgs are the arguments of a tool that takes none.
type NoArgs struct{}

// TargetArgs are the arguments of a tool that takes only a target.
type TargetArgs struct {
	Target string `json:"target" jsonschema:"the session: a worktree's name or branch, <repo>:<name>, @ for the worktree of the server's directory, or ^ for the main one"`
}

// ListArgs are the arguments of list_sessions.
type ListArgs struct {
	Repo     string `json:"repo,omitempty" jsonschema:"list the sessions of this repository, as wt repos names it, instead of the one of the server's directory"`
	AllRepos bool   `json:"all_repos,omitempty" jsonschema:"list the sessions of every repository under repos_root, as wt list --all-repos"`
	Full     bool   `json:"full,omitempty" jsonschema:"add the diff against the base and the subject of the last commit, as wt list --full"`
}

// ResumeArgs are the arguments of resume_session.
type ResumeArgs struct {
	Target string `json:"target" jsonschema:"the session, as for get_session"`
	Agent  string `json:"agent,omitempty" jsonschema:"the agent to resume with, as wt resume --agent=<agent>"`
	Fresh  bool   `json:"fresh,omitempty" jsonschema:"start the agent's command instead of its resume, as wt resume --fresh"`
}

// NoteArgs are the arguments of append_session_note.
type NoteArgs struct {
	Target string `json:"target" jsonschema:"the session, as for get_session"`
	Text   string `json:"text" jsonschema:"the note, one line"`
}

// StatusArgs are the arguments of set_session_status.
type StatusArgs struct {
	Target string  `json:"target" jsonschema:"the session, as for get_session"`
	Text   *string `json:"text,omitempty" jsonschema:"the new marker, one line, as wt mark <target> <text>"`
	Clear  bool    `json:"clear,omitempty" jsonschema:"remove the marker, as wt mark <target> --clear"`
}

// ContextArgs are the arguments of update_session_context.
type ContextArgs struct {
	Target  string `json:"target" jsonschema:"the session, as for get_session"`
	Section string `json:"section" jsonschema:"the section of context.md to replace: goal, decisions, next_step or links"`
	Text    string `json:"text" jsonschema:"the new body of the section, in Markdown; empty to empty it"`
}

// tool is one tool of the server, with its group.
type tool struct {
	group       string
	name        string
	description string
	annotations map[string]any
	in          reflect.Type // the struct of its arguments
	input       schema
	output      schema
	call        func(ctx context.Context, args json.RawMessage) (any, error)
}

// reading is a tool of the group read.
func reading[In any](name, desc string, f func(context.Context, In) (any, error)) *tool {
	return newTool(GroupRead, name, desc, map[string]any{"readOnlyHint": true, "idempotentHint": true, "openWorldHint": false}, f)
}

// writing is a tool of the group sessions.
func writing[In any](name, desc string, idempotent bool, f func(context.Context, In) (any, error)) *tool {
	return newTool(GroupSessions, name, desc, map[string]any{"readOnlyHint": false, "destructiveHint": false, "idempotentHint": idempotent, "openWorldHint": false}, f)
}

func newTool[In any](group, name, desc string, ann map[string]any, f func(context.Context, In) (any, error)) *tool {
	in := reflect.TypeFor[In]()
	return &tool{
		group:       group,
		name:        name,
		description: desc,
		annotations: ann,
		in:          in,
		call: func(ctx context.Context, raw json.RawMessage) (any, error) {
			if err := checkArgs(in, raw); err != nil {
				return nil, err
			}
			var args In
			if len(raw) > 0 && string(raw) != "null" {
				if err := json.Unmarshal(raw, &args); err != nil {
					return nil, usage("invalid arguments: " + err.Error())
				}
			}
			return f(ctx, args)
		},
	}
}

func (s *Server) listTools() map[string]any {
	list := []any{}
	for _, t := range s.tools {
		list = append(list, map[string]any{
			"name":         t.name,
			"description":  t.description,
			"inputSchema":  t.input,
			"outputSchema": t.output,
			"annotations":  t.annotations,
		})
	}
	return map[string]any{"tools": list}
}

// callTool runs a tool. A tool that fails returns a result marked as an
// error; only an unknown tool or malformed params is a protocol error.
func (s *Server) callTool(ctx context.Context, params json.RawMessage) (map[string]any, *rpcError) {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if json.Unmarshal(params, &p) != nil {
		return nil, invalidParams("invalid tools/call params")
	}
	var t *tool
	for _, c := range s.tools {
		if c.name == p.Name {
			t = c
		}
	}
	if t == nil {
		return nil, invalidParams("unknown tool %q", p.Name)
	}
	doc, err := t.call(ctx, p.Arguments)
	if err != nil {
		return errorResult(err), nil
	}
	text, merr := json.Marshal(doc)
	if merr != nil {
		return errorResult(merr), nil
	}
	return map[string]any{
		"content":           []any{map[string]any{"type": "text", "text": string(text)}},
		"structuredContent": json.RawMessage(text),
	}, nil
}

// tools are the tools of the server, every group, in the order of the
// mcp-server capability's table.
func tools(b Backend) []*tool {
	return []*tool{
		reading("list_repos", "List the repositories under the roots in repos_root, as wt repos --json: the wt.repos.v1 document.",
			func(ctx context.Context, _ NoArgs) (any, error) { return b.ListRepos(ctx) }),
		reading("list_sessions", "List the sessions (worktrees) of a repository with their state, marker, agent state and loose ends, as wt list --json: the wt.list.v1 document.",
			func(ctx context.Context, a ListArgs) (any, error) {
				if a.Repo != "" && a.AllRepos {
					return nil, usage("repo cannot be used with all_repos")
				}
				return b.ListSessions(ctx, a)
			}),
		reading("get_session", "Read a session, as wt session show <target> --json: the wt.session.v1 document, with its next step, marker, variables and agent state.",
			func(ctx context.Context, a TargetArgs) (any, error) { return b.GetSession(ctx, a.Target) }),
		reading("resume_session", "Tell how to resume a session without opening anything: the wt.session.v1 document with brief, its brief, and resume, the command that resumes it from a shell and the command line of its agent.",
			func(ctx context.Context, a ResumeArgs) (any, error) { return b.ResumeSession(ctx, a) }),
		reading("list_profiles", "List the profiles of the configuration and default_profile: the wt.config.list.v1 document of wt config list --json with only those keys.",
			func(ctx context.Context, _ NoArgs) (any, error) { return b.ConfigTable(ctx, "profiles") }),
		reading("list_agents", "List the agents of the configuration and the default agent: the wt.config.list.v1 document of wt config list --json with only those keys.",
			func(ctx context.Context, _ NoArgs) (any, error) { return b.ConfigTable(ctx, "agents") }),
		reading("list_launchers", "List the launchers of the configuration: the wt.config.list.v1 document of wt config list --json with only their keys.",
			func(ctx context.Context, _ NoArgs) (any, error) { return b.ConfigTable(ctx, "launchers") }),
		writing("append_session_note", "Add a dated note to the journal of a session, as wt session note <target> <text>. Returns the session's wt.session.v1 document.", false,
			func(ctx context.Context, a NoteArgs) (any, error) { return b.AppendNote(ctx, a) }),
		writing("set_session_status", "Set or clear the marker of a session, as wt mark: give text to set it, or clear: true to remove it. Its source is mcp. Returns the wt.mark.v1 document.", true,
			func(ctx context.Context, a StatusArgs) (any, error) {
				if (a.Text != nil) == a.Clear {
					return nil, usage("give either text or clear: true")
				}
				return b.SetStatus(ctx, a)
			}),
		writing("update_session_context", "Replace one section of the context.md of a session (goal, decisions, next_step or links), keeping the others. Read the context resource first. Returns the session's wt.session.v1 document.", true,
			func(ctx context.Context, a ContextArgs) (any, error) { return b.UpdateContext(ctx, a) }),
	}
}
