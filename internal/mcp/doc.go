// Package mcp is the MCP server of "wt mcp serve" (the mcp-server
// capability): its tools, resources and prompt, grouped as mcp.tools
// selects, over the official Go SDK.
//
// It does not know wt: what each tool, resource and prompt does comes from
// a Backend, which internal/cli implements with the same operations as the
// commands. This package only registers them, checks the combinations of
// arguments a JSON Schema cannot express, and turns a Backend's error into
// a tool result that carries the wt.error.v1 document.
package mcp
