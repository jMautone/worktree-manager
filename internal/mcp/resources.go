package mcp

import (
	"context"
	"net/url"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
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
	Event string // for KindLogs: a background hook event, or launch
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

// addResources adds the three templates of a session's files, and makes
// resources/list answer with the files that exist now.
func addResources(s *sdk.Server, b Backend) {
	read := func(ctx context.Context, req *sdk.ReadResourceRequest) (*sdk.ReadResourceResult, error) {
		uri := req.Params.URI
		r, ok := ParseURI(uri)
		if !ok {
			return nil, sdk.ResourceNotFoundError(uri)
		}
		text, ok, err := b.ReadResource(ctx, r)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, sdk.ResourceNotFoundError(uri)
		}
		return &sdk.ReadResourceResult{Contents: []*sdk.ResourceContents{{URI: uri, MIMEType: r.mimeType(), Text: text}}}, nil
	}
	for _, t := range []struct{ kind, title, uri, mime string }{
		{KindContext, "Context of a session", scheme + "{repo}/{name}/context", "text/markdown"},
		{KindJournal, "Journal of a session", scheme + "{repo}/{name}/journal", "text/markdown"},
		{KindLogs, "Log of a hook of a session", scheme + "{repo}/{name}/logs/{event}", "text/plain"},
	} {
		s.AddResourceTemplate(&sdk.ResourceTemplate{
			Name:        "session-" + t.kind,
			Title:       t.title,
			URITemplate: t.uri,
			MIMEType:    t.mime,
			Description: templateDescription[t.kind],
		}, read)
	}
	s.AddReceivingMiddleware(func(next sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, method string, req sdk.Request) (sdk.Result, error) {
			res, err := next(ctx, method, req)
			if err != nil || method != "resources/list" {
				return res, err
			}
			list, ok := res.(*sdk.ListResourcesResult)
			if !ok {
				return res, nil
			}
			found, err := b.Resources(ctx)
			if err != nil {
				return nil, err
			}
			list.Resources = listed(found)
			return list, nil
		}
	})
}

var templateDescription = map[string]string{
	KindContext: "The context.md of a session: its goal, decisions, next step and links. {repo} is the repository's name, as the repo of get_session.",
	KindJournal: "The journal.md of a session: its dated notes, oldest first.",
	KindLogs:    "The log of the last run of a background hook ({event}: post-cd, post-remove, post-merge, post-commit) or of the last launch ({event}: launch) of a session.",
}

// listed are the resources of resources/list for the files rs.
func listed(rs []Resource) []*sdk.Resource {
	out := []*sdk.Resource{}
	for _, r := range rs {
		name := r.Repo + "/" + r.Name + " " + r.Kind
		if r.Kind == KindLogs {
			name += " " + r.Event
		}
		out = append(out, &sdk.Resource{URI: r.URI(), Name: name, MIMEType: r.mimeType()})
	}
	return out
}
