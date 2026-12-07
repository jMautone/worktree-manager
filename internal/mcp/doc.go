// Package mcp is the MCP server of "wt mcp serve" (the mcp-server
// capability): its tools, resources and prompt, grouped as mcp.tools
// selects, over newline-delimited JSON-RPC on stdin and stdout.
//
// It implements the protocol itself, with no dependency, for the revisions
// 2025-06-18 and 2025-11-25 (with the initialize handshake) and 2026-07-28
// (a protocol version in each request's _meta, and server/discover). The
// official Go SDK is used only by its tests, as the reference client.
//
// It does not know wt: what each tool, resource and prompt does comes from
// a Backend, which internal/cli implements with the same operations as the
// commands. This package derives the JSON Schemas from Go types, checks
// arguments against them and the combinations a schema cannot express, and
// turns a Backend's error into a tool result that carries the wt.error.v1
// document.
package mcp
