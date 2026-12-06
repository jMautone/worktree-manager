package mcp

import (
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// ToolError is the failure of a tool as its command would fail: Code is the
// command's exit code.
type ToolError struct {
	Code    int
	Message string
	Hints   []string
}

func (e *ToolError) Error() string { return e.Message }

// usage is a ToolError with exit code 2.
func usage(msg string) *ToolError { return &ToolError{Code: 2, Message: msg} }

// errorJSON is the wt.error.v1 document.
type errorJSON struct {
	Schema  string   `json:"schema"`
	Code    int      `json:"code"`
	Message string   `json:"message"`
	Hints   []string `json:"hints,omitempty"`
}

// errorResult is the result of a tool that failed with err: marked as an
// error, with the wt.error.v1 document as structured content and the lines
// the command writes to stderr as text. An error that is not a *ToolError
// has code 1.
func errorResult(err error) *sdk.CallToolResult {
	te, ok := err.(*ToolError)
	if !ok {
		te = &ToolError{Code: 1, Message: err.Error()}
	}
	lines := []string{"wt: " + te.Message}
	for _, h := range te.Hints {
		lines = append(lines, "hint: "+h)
	}
	return &sdk.CallToolResult{
		IsError:           true,
		Content:           []sdk.Content{&sdk.TextContent{Text: strings.Join(lines, "\n")}},
		StructuredContent: errorJSON{Schema: "wt.error.v1", Code: te.Code, Message: te.Message, Hints: te.Hints},
	}
}

func sprint(v any) string {
	if e, ok := v.(error); ok {
		return e.Error()
	}
	if s, ok := v.(string); ok {
		return s
	}
	return "unexpected panic"
}
