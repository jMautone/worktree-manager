package mcp

import (
	"context"
	"fmt"
	"io"
	"reflect"
	"slices"

	"github.com/google/jsonschema-go/jsonschema"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Groups are the groups of tools, the values of mcp.tools: read, the tools
// that only read, the resources and the prompt; sessions, the tools that
// write in one session.
var Groups = []string{GroupRead, GroupSessions}

const (
	GroupRead     = "read"
	GroupSessions = "sessions"
)

// Instructions are what the server tells a client about itself.
const Instructions = `wt manages git worktrees as sessions: a worktree plus its record (marker, ` +
	`variables, agent, last use) and its working memory (context.md, journal.md). ` +
	`The read tools list repositories and sessions and return the same JSON documents as ` +
	`wt's --json; the sessions tools write only in the memory of one session: a note in ` +
	`its journal, its marker, or a section of its context. A target is resolved as wt ` +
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

// New is the server of b with the groups of o.
func New(b Backend, o Options) (*sdk.Server, error) {
	s := sdk.NewServer(&sdk.Implementation{Name: "wt", Version: o.Version}, &sdk.ServerOptions{Instructions: Instructions})
	for _, t := range tools(b) {
		if !slices.Contains(o.Groups, t.group) {
			continue
		}
		doc, ok := o.Documents[t.tool.Name]
		if !ok {
			return nil, fmt.Errorf("no document for the tool %s", t.tool.Name)
		}
		schema, err := jsonschema.ForType(reflect.TypeOf(doc), &jsonschema.ForOptions{})
		if err != nil {
			return nil, fmt.Errorf("output schema of %s: %w", t.tool.Name, err)
		}
		t.tool.OutputSchema = schema
		if err := t.add(s, t.tool); err != nil {
			return nil, err
		}
	}
	if slices.Contains(o.Groups, GroupRead) {
		addResources(s, b)
		addPrompt(s, b)
	}
	return s, nil
}

// Run serves s over in and out, one JSON-RPC message per line, until in
// ends and every request read is answered, or ctx is done. Neither in nor
// out is closed.
func Run(ctx context.Context, s *sdk.Server, in io.Reader, out io.Writer) error {
	return s.Run(ctx, drainTransport{&sdk.IOTransport{Reader: io.NopCloser(in), Writer: nopWriteCloser{out}}})
}
