// Package extend decides how wt is extended without changing its code:
// which of a command of wt, an alias of [aliases] or an external command
// wt-<x> on the PATH a name designates, the command line an alias runs,
// and which wt-<x> programs a PATH holds.
//
// Decision/effect boundary: every function here is pure. The command line
// reads the configuration, searches the PATH and lists its directories,
// and runs the result; this package only decides, so each rule is tested
// with a table on any OS.
package extend
