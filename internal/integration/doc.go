// Package integration owns what "wt agent install" writes into the user
// configuration of an agent so that its hooks report to wt: for claude,
// codex, copilot, gemini and opencode, the file, the hook entries, the
// agent's events and how they map to wt's (start, prompt, stop, end).
//
// Decision/effect boundary: everything here is pure. Install, Uninstall and
// Status take the current bytes of a file and return the new ones; reading,
// writing and deleting the file are the caller's.
package integration
