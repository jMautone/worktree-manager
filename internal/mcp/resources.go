package mcp

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
)

// Kinds of the files of a session that are resources.
const (
	KindContext = "context"
	KindJournal = "journal"
	KindLogs    = "logs"
)

// Resource is a file of a session: its context, its journal, or the log of
// the hook or launch Event.
type Resource struct {
	Repo  string // the repository's name, as the repo of wt.session.v1
	Name  string // the worktree's NAME
	Kind  string // KindContext, KindJournal or KindLogs
	Event string // for KindLogs: a hook event, or launch
}

const scheme = "wt://session/"

// URI is the resource's URI: wt://session/{repo}/{name}/{kind}[/{event}],
// each part escaped as a path segment.
func (r Resource) URI() string {
	u := scheme + url.PathEscape(r.Repo) + "/" + url.PathEscape(r.Name) + "/" + r.Kind
	if r.Kind == KindLogs {
		u += "/" + url.PathEscape(r.Event)
	}
	return u
}

// mimeType is the type of the resource's content.
func (r Resource) mimeType() string {
	if r.Kind == KindLogs {
		return "text/plain"
	}
	return "text/markdown"
}

// ParseURI is the resource of a URI of the server, or false.
func ParseURI(uri string) (Resource, bool) {
	rest, ok := strings.CutPrefix(uri, scheme)
	if !ok {
		return Resource{}, false
	}
	parts := strings.Split(rest, "/")
	if len(parts) < 3 {
		return Resource{}, false
	}
	for i, p := range parts {
		u, err := url.PathUnescape(p)
		if err != nil || u == "" {
			return Resource{}, false
		}
		parts[i] = u
	}
	r := Resource{Repo: parts[0], Name: parts[1], Kind: parts[2]}
	switch {
	case (r.Kind == KindContext || r.Kind == KindJournal) && len(parts) == 3:
	case r.Kind == KindLogs && len(parts) == 4:
		r.Event = parts[3]
	default:
		return Resource{}, false
	}
	return r, true
}

// templates are the three templates of a session's files.
var templates = []struct{ kind, title, uri, mime string }{
	{KindContext, "Context of a session", scheme + "{repo}/{name}/context", "text/markdown"},
	{KindJournal, "Journal of a session", scheme + "{repo}/{name}/journal", "text/markdown"},
	{KindLogs, "Log of a hook of a session", scheme + "{repo}/{name}/logs/{event}", "text/plain"},
}

func (s *Server) listTemplates() map[string]any {
	list := []any{}
	if s.read {
		for _, t := range templates {
			list = append(list, map[string]any{
				"name":        "session-" + t.kind,
				"title":       t.title,
				"uriTemplate": t.uri,
				"mimeType":    t.mime,
				"description": templateDescription[t.kind],
			})
		}
	}
	return map[string]any{"resourceTemplates": list}
}

// listResources lists the files of the sessions that exist now.
func (s *Server) listResources(ctx context.Context) (map[string]any, *rpcError) {
	if !s.read {
		return map[string]any{"resources": []any{}}, nil
	}
	found, err := s.b.Resources(ctx)
	if err != nil {
		return nil, &rpcError{Code: codeInternalError, Message: err.Error()}
	}
	return map[string]any{"resources": listed(found)}, nil
}

func (s *Server) readResource(ctx context.Context, params json.RawMessage, modern bool) (map[string]any, *rpcError) {
	var p struct {
		URI string `json:"uri"`
	}
	if json.Unmarshal(params, &p) != nil || p.URI == "" {
		return nil, invalidParams("missing uri")
	}
	r, ok := ParseURI(p.URI)
	if !ok || !s.read {
		return nil, resourceNotFound(p.URI, modern)
	}
	text, ok, err := s.b.ReadResource(ctx, r)
	if err != nil {
		return nil, &rpcError{Code: codeInternalError, Message: err.Error()}
	}
	if !ok {
		return nil, resourceNotFound(p.URI, modern)
	}
	return map[string]any{"contents": []any{map[string]any{"uri": p.URI, "mimeType": r.mimeType(), "text": text}}}, nil
}

var templateDescription = map[string]string{
	KindContext: "The context.md of a session: its goal, decisions, next step and links. {repo} is the repository's name, as the repo of get_session.",
	KindJournal: "The journal.md of a session: its dated notes, oldest first.",
	KindLogs:    "The log of the last run of a hook ({event}: a hook event, as post-create or post-cd; a blocking one has a log only when it ran with --json or from a tool) or of the last launch ({event}: launch) of a session.",
}

// listed are the resources of resources/list for the files rs.
func listed(rs []Resource) []any {
	out := []any{}
	for _, r := range rs {
		name := r.Repo + "/" + r.Name + " " + r.Kind
		if r.Kind == KindLogs {
			name += " " + r.Event
		}
		out = append(out, map[string]any{"uri": r.URI(), "name": name, "mimeType": r.mimeType()})
	}
	return out
}
