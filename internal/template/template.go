package template

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// WorktreePathVars are the variables a worktree_path template may use.
var WorktreePathVars = []string{"repo", "repo_parent", "repo_path", "name", "branch"}

// filter is one filter of the template language. Every filter is pure and
// independent of the OS, so a template renders the same on every OS.
type filter struct {
	fn func(s string, n int) string
	// arg means the filter takes an integer argument, written name(n),
	// from min to max; def is its value when the filter is written alone.
	arg           bool
	def, min, max int
}

// plain is a filter without an argument.
func plain(f func(string) string) filter {
	return filter{fn: func(s string, _ int) string { return f(s) }}
}

// filters maps each filter name to the filter.
var filters = map[string]filter{
	"sanitize":  plain(Sanitize),
	"lower":     plain(strings.ToLower),
	"hash_port": plain(HashPort),
	"codename":  {fn: Codename, arg: true, def: 2, min: 1, max: CodenameMaxWords},
}

// filterNames lists the filters for a message, sorted.
func filterNames() string {
	names := make([]string, 0, len(filters))
	for n := range filters {
		names = append(names, n)
	}
	slices.Sort(names)
	return strings.Join(names, ", ")
}

// SyntaxError is an invalid template. Part is the offending part of the
// template, as the user wrote it; Msg says what is wrong with it and names it.
type SyntaxError struct {
	Part string
	Msg  string
}

func (e *SyntaxError) Error() string { return e.Msg }

func syntaxError(part, format string) *SyntaxError {
	return &SyntaxError{Part: part, Msg: fmt.Sprintf(format, part)}
}

// Template is a parsed template, ready to render.
type Template struct {
	parts []part
}

// part is literal text or one expression.
type part struct {
	literal  string
	variable string // "" for literal text
	filters  []func(string) string
}

// apply runs the part's filters on v, left to right.
func (p part) apply(v string) string {
	for _, f := range p.filters {
		v = f(v)
	}
	return v
}

// Parse parses src and checks that every variable is one of vars and every
// filter exists.
//
// Syntax: literal text with expressions {variable} or
// {variable|filter|filter...}. Whitespace around names inside the braces is
// ignored. {{ is a literal { and }} a literal }, read from left to right, so
// {{{name}}} is a literal {, the expression {name} and a literal }.
func Parse(src string, vars []string) (*Template, error) {
	return ParseVars(src, Vars{Names: vars})
}

// Vars are the variables a template may use: the names in Names, and, for
// each prefix in Prefixes, every name made of that prefix and a key its
// function accepts, as {var.ticket} for the prefix "var.".
type Vars struct {
	Names    []string
	Prefixes map[string]func(key string) error
}

// available lists v for a message: the names, then <prefix><key> per prefix.
func (v Vars) available() string {
	list := slices.Clone(v.Names)
	var prefixes []string
	for p := range v.Prefixes {
		prefixes = append(prefixes, p+"<key>")
	}
	slices.Sort(prefixes)
	return strings.Join(append(list, prefixes...), ", ")
}

// check reports whether name is one of v.
func (v Vars) check(name string) error {
	if slices.Contains(v.Names, name) {
		return nil
	}
	for prefix, valid := range v.Prefixes {
		if key, ok := strings.CutPrefix(name, prefix); ok {
			if err := valid(key); err != nil {
				return syntaxError(name, "invalid variable %q: "+strings.ReplaceAll(err.Error(), "%", "%%"))
			}
			return nil
		}
	}
	return syntaxError(name, "unknown variable %q (available: "+v.available()+")")
}

// ParseVars is Parse with variables that may also be families with a prefix.
func ParseVars(src string, vars Vars) (*Template, error) {
	t := &Template{}
	var lit strings.Builder // the current literal text, with braces unescaped
	start := 0              // where the current literal text starts in src
	for i := 0; i < len(src); i++ {
		switch c := src[i]; {
		case (c == '{' || c == '}') && i+1 < len(src) && src[i+1] == c:
			lit.WriteByte(c)
			i++
		case c == '}':
			return nil, syntaxError(src[start:i+1], "} without { in %q")
		case c == '{':
			end := strings.IndexAny(src[i+1:], "{}")
			if end < 0 || src[i+1+end] == '{' {
				stop := len(src)
				if end >= 0 {
					stop = i + 1 + end
				}
				return nil, syntaxError(src[i:stop], "{ without } in %q")
			}
			end += i + 1
			if lit.Len() > 0 {
				t.parts = append(t.parts, part{literal: lit.String()})
				lit.Reset()
			}
			p, err := parseExpr(src[i:end+1], vars)
			if err != nil {
				return nil, err
			}
			t.parts = append(t.parts, p)
			i = end
			start = end + 1
		default:
			lit.WriteByte(c)
		}
	}
	if lit.Len() > 0 {
		t.parts = append(t.parts, part{literal: lit.String()})
	}
	return t, nil
}

// parseExpr parses one expression, braces included.
func parseExpr(expr string, vars Vars) (part, error) {
	names := strings.Split(expr[1:len(expr)-1], "|")
	for i := range names {
		names[i] = strings.TrimSpace(names[i])
	}
	p := part{variable: names[0]}
	switch {
	case p.variable == "":
		return part{}, syntaxError(expr, "no variable in %q")
	}
	if err := vars.check(p.variable); err != nil {
		return part{}, err
	}
	for _, name := range names[1:] {
		if name == "" {
			return part{}, syntaxError(expr, "empty filter name in %q")
		}
		f, err := parseFilter(name)
		if err != nil {
			return part{}, err
		}
		p.filters = append(p.filters, f)
	}
	return p, nil
}

// parseFilter parses one filter, name or name(n), already trimmed.
func parseFilter(written string) (func(string) string, error) {
	name, arg, hasArg := written, "", false
	if open := strings.IndexByte(written, '('); open >= 0 {
		if !strings.HasSuffix(written, ")") {
			return nil, syntaxError(written, "invalid filter %q: ( without )")
		}
		name = strings.TrimSpace(written[:open])
		arg = strings.TrimSpace(written[open+1 : len(written)-1])
		hasArg = true
	} else if strings.ContainsRune(written, ')') {
		return nil, syntaxError(written, "invalid filter %q: ) without (")
	}
	f, ok := filters[name]
	if !ok {
		return nil, syntaxError(written, "unknown filter %q (available: "+filterNames()+")")
	}
	n := f.def
	switch {
	case hasArg && !f.arg:
		return nil, syntaxError(written, "invalid filter %q: "+name+" takes no argument")
	case hasArg:
		v, err := strconv.Atoi(arg)
		if err != nil || strings.ContainsAny(arg, "+-") {
			return nil, syntaxError(written, "invalid filter %q: the argument must be a whole number")
		}
		if v < f.min || v > f.max {
			return nil, syntaxError(written, fmt.Sprintf("invalid filter %%q: the argument must be from %d to %d", f.min, f.max))
		}
		n = v
	}
	fn := f.fn
	return func(s string) string { return fn(s, n) }, nil
}

// Render replaces each expression by its variable's value with the filters
// applied from left to right. It cannot fail: Parse already checked that
// every variable is one the caller provides.
func (t *Template) Render(values map[string]string) string {
	var b strings.Builder
	for _, p := range t.parts {
		if p.variable == "" {
			b.WriteString(p.literal)
			continue
		}
		b.WriteString(p.apply(values[p.variable]))
	}
	return b.String()
}

// RenderLists is Render with variables whose value is a list: the filters
// of such a variable apply to each element, and join builds the text that
// replaces the expression from the filtered elements. A variable in lists
// takes precedence over the same name in values.
func (t *Template) RenderLists(values map[string]string, lists map[string][]string, join func([]string) string) string {
	var b strings.Builder
	for _, p := range t.parts {
		if p.variable == "" {
			b.WriteString(p.literal)
			continue
		}
		if list, ok := lists[p.variable]; ok {
			out := make([]string, len(list))
			for i, v := range list {
				out[i] = p.apply(v)
			}
			b.WriteString(join(out))
			continue
		}
		b.WriteString(p.apply(values[p.variable]))
	}
	return b.String()
}

// Uses reports whether the template has an expression of the variable name.
func (t *Template) Uses(name string) bool {
	for _, p := range t.parts {
		if p.variable == name {
			return true
		}
	}
	return false
}

// UsesOther reports whether the template has an expression of a variable
// that is not one of names.
func (t *Template) UsesOther(names ...string) bool {
	for _, p := range t.parts {
		if p.variable != "" && !slices.Contains(names, p.variable) {
			return true
		}
	}
	return false
}
