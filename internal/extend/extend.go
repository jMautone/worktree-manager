package extend

import (
	"slices"
	"strings"

	"github.com/jMautone/worktree-manager/internal/config"
	"github.com/jMautone/worktree-manager/internal/process"
	"github.com/jMautone/worktree-manager/internal/template"
)

// Prefix is the prefix of the program of an external command: wt pr runs
// wt-pr.
const Prefix = "wt-"

// launchPrefix names the launcher plugins, wt-launch-<x>, which are not
// external commands.
const launchPrefix = "launch-"

// Kind is what a command name designates.
type Kind int

const (
	Unknown Kind = iota
	Builtin
	Alias
	External
)

// Resolution is what a command name designates.
type Resolution struct {
	Kind Kind
	Name string
	// Line is the alias's command line, as written in the configuration.
	Line string
	// Program is the path of the external command's program.
	Program string
}

// ValidName reports whether name may be an alias or an external command:
// the rule of agent names, and not a launcher plugin.
func ValidName(name string) bool {
	return config.ValidEntryName(name) == nil && !strings.HasPrefix(name, launchPrefix)
}

// Resolve decides what name designates, in the order of the spec: a
// command of wt, an alias, an external command, or nothing. builtin says
// whether a name is a command of wt; find looks for a program on the PATH
// and is called only for a valid name that is neither.
func Resolve(name string, builtin func(string) bool, aliases map[string]string, find func(program string) (string, bool)) Resolution {
	if builtin(name) {
		return Resolution{Kind: Builtin, Name: name}
	}
	if line, ok := aliases[name]; ok {
		return Resolution{Kind: Alias, Name: name, Line: line}
	}
	if ValidName(name) {
		if path, ok := find(Prefix + name); ok {
			return Resolution{Kind: External, Name: name, Program: path}
		}
	}
	return Resolution{Kind: Unknown, Name: name}
}

// Suggest returns the candidates at a Levenshtein distance of 2 or less
// from name, as cobra suggests commands, sorted.
func Suggest(name string, candidates []string) []string {
	var out []string
	for _, c := range candidates {
		if c != name && distance(strings.ToLower(name), strings.ToLower(c)) <= 2 {
			out = append(out, c)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// distance is the Levenshtein distance between a and b, by bytes.
func distance(a, b string) int {
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}

// AliasLine renders an alias's command line t with the worktree values,
// replacing {args} with args, each written for goos's interpreter so that
// it reaches the program as one argument, with {args}'s filters applied to
// each argument first. A line that does not use {args} gets the arguments,
// written the same way, after one space.
func AliasLine(t *template.Template, values map[string]string, args []string, goos string) string {
	join := func(words []string) string {
		if len(words) == 0 {
			return ""
		}
		return process.ArgvLine(goos, words)
	}
	line := t.RenderLists(values, map[string][]string{config.ArgsVar: args}, join)
	if !t.Uses(config.ArgsVar) && len(args) > 0 {
		line += " " + join(args)
	}
	return line
}

// UsesWorktree reports whether an alias's command line uses a variable of
// the worktree, which needs a repository.
func UsesWorktree(t *template.Template) bool {
	return t.UsesOther(config.ArgsVar)
}
