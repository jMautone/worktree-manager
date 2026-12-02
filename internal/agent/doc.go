// Package agent owns agents as data: the entries of [agents.<name>] in the
// user's configuration, the presets wt ships, how a flag selects one, and
// the arguments and environment it runs with
// (docs/decisions/0003-orquestacion-de-sesiones.md, point 3).
//
// Decision/effect boundary: everything here is pure. Running the agent is
// the caller's, through internal/process, the same way -x runs.
package agent
