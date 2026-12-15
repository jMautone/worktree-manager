package session

import (
	"fmt"
	"strings"
	"time"
)

// UsageError is a command line that wt mark or wt var reject before
// reading anything: exit code 2.
type UsageError struct {
	Msg  string
	Hint string // "" for none
}

func (e *UsageError) Error() string { return e.Msg }

// MarkOp is what one "wt mark" does.
type MarkOp struct {
	Read  bool   // print the marker
	Clear bool   // remove it
	Text  string // set it to Text, when neither Read nor Clear
	// Source is the source of the marker it sets: SourceUser when "",
	// as for wt mark; SourceMCP for the MCP server.
	Source string
}

// ParseMark decides what "wt mark <target> [<text>] [--clear]" does.
// hasText tells "wt mark feat" from "wt mark feat ”"; target is used, as
// typed, in the hint for an empty text.
func ParseMark(target, text string, hasText, clear bool) (MarkOp, error) {
	switch {
	case hasText && clear:
		return MarkOp{}, &UsageError{Msg: "--clear takes no <text>"}
	case clear:
		return MarkOp{Clear: true}, nil
	case !hasText:
		return MarkOp{Read: true}, nil
	case text == "":
		return MarkOp{}, &UsageError{
			Msg:  "empty marker text",
			Hint: fmt.Sprintf("to remove the marker, run: wt mark %s --clear", target),
		}
	}
	if err := ValidText(text); err != nil {
		return MarkOp{}, &UsageError{Msg: "invalid marker text: " + err.Error()}
	}
	return MarkOp{Text: text}, nil
}

// Changes reports whether op writes the record.
func (op MarkOp) Changes() bool { return !op.Read }

// Apply is s after op, with now as the time of a new marker.
// Setting or clearing a marker that an agent set also drops that agent's
// loose end (see DropLooseEnd).
func (op MarkOp) Apply(s State, now time.Time) State {
	s = s.Clone()
	if !op.Read {
		s = DropLooseEnd(s)
	}
	switch {
	case op.Read:
	case op.Clear:
		s.Marker = nil
	default:
		source := op.Source
		if source == "" {
			source = SourceUser
		}
		s.Marker = &Marker{Text: op.Text, Source: source, Time: now.UTC().Truncate(time.Second)}
	}
	return s
}

// Lines are what op prints for the worktree at path, prefixed with
// "would " for a dry run. A read prints the marker, done by the caller.
func (op MarkOp) Lines(path string, dryRun bool) []string {
	verb := "marked"
	if op.Clear {
		verb = "unmarked"
	}
	if op.Read {
		return nil
	}
	if dryRun {
		verb = "would " + strings.TrimSuffix(verb, "ed")
	}
	return []string{fmt.Sprintf("%s worktree %s", verb, path)}
}

// KV is one variable to set.
type KV struct{ Key, Value string }

// VarOp is what one "wt var" does: list (nothing set), read one variable
// (Get), or set and unset some.
type VarOp struct {
	Get   string
	Set   []KV     // in the order given
	Unset []string // in the order given
}

// List reports whether op lists every variable.
func (op VarOp) List() bool { return op.Get == "" && !op.Changes() }

// Changes reports whether op writes the record.
func (op VarOp) Changes() bool { return len(op.Set) > 0 || len(op.Unset) > 0 }

// ParseVar decides what "wt var <target> [<key>[=<value>]...] [--unset
// <key>]..." does from the arguments after the target and the --unset
// values. Each argument is split at its first =.
func ParseVar(args, unset []string) (VarOp, error) {
	var op VarOp
	seen := map[string]bool{}
	use := func(k string) error {
		if err := ValidKey(k); err != nil {
			return &UsageError{Msg: err.Error()}
		}
		if seen[k] {
			return &UsageError{Msg: fmt.Sprintf("variable %s given more than once", k)}
		}
		seen[k] = true
		return nil
	}
	for _, a := range args {
		k, v, isSet := strings.Cut(a, "=")
		if !isSet {
			if len(args) > 1 || len(unset) > 0 {
				return VarOp{}, &UsageError{Msg: fmt.Sprintf("%s has no =: a variable is read alone, without other arguments or --unset", a)}
			}
			if err := use(k); err != nil {
				return VarOp{}, err
			}
			return VarOp{Get: k}, nil
		}
		if err := use(k); err != nil {
			return VarOp{}, err
		}
		if err := ValidText(v); err != nil {
			return VarOp{}, &UsageError{Msg: fmt.Sprintf("invalid value of %s: %v", k, err)}
		}
		op.Set = append(op.Set, KV{k, v})
	}
	for _, k := range unset {
		if err := use(k); err != nil {
			return VarOp{}, err
		}
		op.Unset = append(op.Unset, k)
	}
	return op, nil
}

// Apply is s after op.
func (op VarOp) Apply(s State) State {
	s = s.Clone()
	for _, kv := range op.Set {
		s.Vars[kv.Key] = kv.Value
	}
	for _, k := range op.Unset {
		delete(s.Vars, k)
	}
	return s
}

// Lines are what a change prints for the worktree at path, prefixed with
// "would " for a dry run: sets first, then unsets, each in the order given.
func (op VarOp) Lines(path string, dryRun bool) []string {
	prefix := ""
	if dryRun {
		prefix = "would "
	}
	var lines []string
	for _, kv := range op.Set {
		lines = append(lines, fmt.Sprintf("%sset %s on worktree %s", prefix, kv.Key, path))
	}
	for _, k := range op.Unset {
		lines = append(lines, fmt.Sprintf("%sunset %s on worktree %s", prefix, k, path))
	}
	return lines
}
