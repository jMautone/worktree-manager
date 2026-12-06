package mcp

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// HandoffNotes is how many notes of the journal the prompt handoff shows.
const HandoffNotes = 20

// Handoff is what the prompt handoff shows of a session.
type Handoff struct {
	Title      string // the session as wt names it: NAME, or repo:NAME
	Brief      string // as wt session show prints it
	Context    string
	HasContext bool
	Journal    string // the whole journal.md, "" for none
}

// Text is the message of the prompt: a line that asks to continue, the
// brief, the context and the last HandoffNotes notes of the journal.
func (h Handoff) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Continue the work of the session %s with wt. Its brief, context and latest notes follow.\n\n", h.Title)
	b.WriteString(strings.TrimRight(h.Brief, "\n"))
	b.WriteString("\n\n## Context\n\n")
	if h.HasContext && strings.TrimSpace(h.Context) != "" {
		b.WriteString(strings.TrimRight(h.Context, "\n"))
	} else {
		b.WriteString("(no context)")
	}
	b.WriteString("\n\n## Journal\n\n")
	var notes []string
	for _, l := range strings.Split(strings.ReplaceAll(h.Journal, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(l, "- ") {
			notes = append(notes, l)
		}
	}
	if len(notes) > HandoffNotes {
		notes = notes[len(notes)-HandoffNotes:]
	}
	if len(notes) == 0 {
		b.WriteString("(no notes)")
	} else {
		b.WriteString(strings.Join(notes, "\n"))
	}
	b.WriteString("\n")
	return b.String()
}

func addPrompt(s *sdk.Server, b Backend) {
	s.AddPrompt(&sdk.Prompt{
		Name:        "handoff",
		Title:       "Hand off a session",
		Description: "Continue the work of a session: its brief, its context and the last notes of its journal.",
		Arguments: []*sdk.PromptArgument{{
			Name:        "target",
			Description: "the session: a worktree's name or branch, <repo>:<name>, @ or ^",
			Required:    true,
		}},
	}, func(ctx context.Context, req *sdk.GetPromptRequest) (*sdk.GetPromptResult, error) {
		target := req.Params.Arguments["target"]
		if target == "" {
			return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "missing argument target"}
		}
		h, err := b.Handoff(ctx, target)
		if err != nil {
			return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "wt: " + err.Error()}
		}
		return &sdk.GetPromptResult{
			Description: "Hand off the session " + h.Title,
			Messages:    []*sdk.PromptMessage{{Role: "user", Content: &sdk.TextContent{Text: h.Text()}}},
		}, nil
	})
}
