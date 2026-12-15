package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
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

func (s *Server) listPrompts() map[string]any {
	list := []any{}
	if s.read {
		list = append(list, map[string]any{
			"name":        "handoff",
			"title":       "Hand off a session",
			"description": "Continue the work of a session: its brief, its context and the last notes of its journal.",
			"arguments": []any{map[string]any{
				"name":        "target",
				"description": "the session: a worktree's name or branch, <repo>:<name>, @ or ^",
				"required":    true,
			}},
		})
	}
	return map[string]any{"prompts": list}
}

func (s *Server) getPrompt(ctx context.Context, params json.RawMessage) (map[string]any, *rpcError) {
	var p struct {
		Name      string            `json:"name"`
		Arguments map[string]string `json:"arguments"`
	}
	if json.Unmarshal(params, &p) != nil {
		return nil, invalidParams("invalid prompts/get params")
	}
	if p.Name != "handoff" || !s.read {
		return nil, invalidParams("unknown prompt %q", p.Name)
	}
	target := p.Arguments["target"]
	if target == "" {
		return nil, invalidParams("missing argument target")
	}
	h, err := s.b.Handoff(ctx, target)
	if err != nil {
		return nil, invalidParams("wt: %s", err.Error())
	}
	return map[string]any{
		"description": "Hand off the session " + h.Title,
		"messages": []any{map[string]any{
			"role":    "user",
			"content": map[string]any{"type": "text", "text": h.Text()},
		}},
	}, nil
}
