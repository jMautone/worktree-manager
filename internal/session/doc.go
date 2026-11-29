// Package session owns a worktree's record, the file
// <git-common-dir>/wt/sessions/<id>/session.toml (schema wt.session.v1):
// today the marker of "wt mark" and the variables of "wt var", and later the
// rest of a session (docs/decisions/0003-orquestacion-de-sesiones.md).
//
// A record keeps every key it holds, also those this version does not know,
// so that an older wt never drops what a newer one wrote.
//
// Decision/effect boundary: Decode, Record.With, Encode, ValidKey and
// ValidText are pure. Store is the only part that touches the filesystem.
package session
