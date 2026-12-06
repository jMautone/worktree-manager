package mcp

import (
	"encoding/json"
	"fmt"
	"slices"
)

// The revisions of the protocol the server serves, newest first.
const (
	Revision20260728 = "2026-07-28"
	Revision20251125 = "2025-11-25"
	Revision20250618 = "2025-06-18"
)

// Revisions are the revisions the server serves, newest first.
var Revisions = []string{Revision20260728, Revision20251125, Revision20250618}

// legacyRevisions are the revisions with the initialize handshake.
var legacyRevisions = []string{Revision20251125, Revision20250618}

// Keys of _meta of the revision 2026-07-28.
const (
	metaProtocolVersion    = "io.modelcontextprotocol/protocolVersion"
	metaClientCapabilities = "io.modelcontextprotocol/clientCapabilities"
	metaServerInfo         = "io.modelcontextprotocol/serverInfo"
)

// JSON-RPC and MCP error codes.
const (
	codeParseError                 = -32700
	codeInvalidRequest             = -32600
	codeMethodNotFound             = -32601
	codeInvalidParams              = -32602
	codeInternalError              = -32603
	codeResourceNotFoundLegacy     = -32002
	codeUnsupportedProtocolVersion = -32022
)

// rpcError is a JSON-RPC error.
type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func (e *rpcError) Error() string { return e.Message }

func invalidParams(format string, args ...any) *rpcError {
	return &rpcError{Code: codeInvalidParams, Message: fmt.Sprintf(format, args...)}
}

// negotiate is the revision the server answers to an initialize that asks
// for asked: asked itself when it is a revision with the handshake, else
// the newest of those.
func negotiate(asked string) string {
	if slices.Contains(legacyRevisions, asked) {
		return asked
	}
	return legacyRevisions[0]
}

// classify reads the _meta of a request's params. A request whose _meta
// names a protocol version of 2026-07-28 follows that revision (modern),
// with no handshake; one with no version, or a version with the handshake,
// follows the handshake. An unknown version, or a modern request without
// the client's capabilities, is an error.
func classify(params json.RawMessage) (modern bool, err *rpcError) {
	var p struct {
		Meta map[string]json.RawMessage `json:"_meta"`
	}
	if len(params) == 0 || json.Unmarshal(params, &p) != nil || p.Meta == nil {
		return false, nil
	}
	var version string
	if raw, ok := p.Meta[metaProtocolVersion]; !ok || json.Unmarshal(raw, &version) != nil || version == "" {
		return false, nil
	}
	if !slices.Contains(Revisions, version) {
		return false, &rpcError{
			Code:    codeUnsupportedProtocolVersion,
			Message: "unsupported protocol version",
			Data:    map[string]any{"supported": Revisions, "requested": version},
		}
	}
	if version != Revision20260728 {
		return false, nil
	}
	var caps map[string]any
	if raw, ok := p.Meta[metaClientCapabilities]; !ok || json.Unmarshal(raw, &caps) != nil || caps == nil {
		return false, invalidParams("missing or invalid _meta field %q", metaClientCapabilities)
	}
	return true, nil
}

// cacheable are the methods whose results carry ttlMs and cacheScope in
// the revision 2026-07-28.
var cacheable = []string{"server/discover", "tools/list", "prompts/list", "resources/list", "resources/read", "resources/templates/list"}

// annotate adds to the result of method what the revision 2026-07-28 asks
// of every result: its type, the server's identity and, for a list or a
// read, how long it may be cached. The server's data are the user's and
// change at any time: never shared, never fresh.
func annotate(result map[string]any, method string, info map[string]any) {
	result["resultType"] = "complete"
	meta, _ := result["_meta"].(map[string]any)
	if meta == nil {
		meta = map[string]any{}
	}
	meta[metaServerInfo] = info
	result["_meta"] = meta
	if slices.Contains(cacheable, method) {
		result["ttlMs"] = 0
		result["cacheScope"] = "private"
	}
}

// resourceNotFound is the error for a resource that is not found, with the
// code of the revision.
func resourceNotFound(uri string, modern bool) *rpcError {
	code := codeResourceNotFoundLegacy
	if modern {
		code = codeInvalidParams
	}
	return &rpcError{Code: code, Message: "Resource not found", Data: map[string]any{"uri": uri}}
}
