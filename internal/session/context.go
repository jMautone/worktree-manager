package session

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ContextFile and JournalFile are the working memory of a session, next to
// its record file: the session-context capability.
const (
	ContextFile = "context.md"
	JournalFile = "journal.md"
)

// Template is the context of a session that has none yet: four level-2
// headings, each followed by a blank line but the last.
const Template = "## Goal\n\n## Decisions\n\n## Next step\n\n## Links\n"

// nextHeading is the heading of the next step, compared ignoring case.
const nextHeading = "## next step"

// normalize turns CRLF into LF, drops the trailing spaces of every line and
// the blank lines at the end: what Blank and the comparison of two contexts
// ignore.
func normalize(content string) string {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t\r")
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

// Blank reports whether content, trailing spaces and blank lines ignored,
// is empty or the template: a context that is not written.
func Blank(content string) bool {
	n := normalize(content)
	return n == "" || n == normalize(Template)
}

// Same reports whether two contexts differ only in what Blank ignores.
func Same(a, b string) bool { return normalize(a) == normalize(b) }

// NextStep is the text of the "## Next step" section of content: the lines
// after the first such heading (case and trailing spaces ignored), up to the
// next line that starts with "# " or "## ", without leading and trailing
// blank lines and with LF line ends; "" when there is none.
func NextStep(content string) string {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	start := -1
	for i, l := range lines {
		if strings.ToLower(strings.TrimRight(l, " \t")) == nextHeading {
			start = i + 1
			break
		}
	}
	if start < 0 {
		return ""
	}
	end := len(lines)
	for i := start; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "# ") || strings.HasPrefix(lines[i], "## ") {
			end = i
			break
		}
	}
	sec := lines[start:end]
	for len(sec) > 0 && strings.TrimSpace(sec[0]) == "" {
		sec = sec[1:]
	}
	for len(sec) > 0 && strings.TrimSpace(sec[len(sec)-1]) == "" {
		sec = sec[:len(sec)-1]
	}
	for i, l := range sec {
		sec[i] = strings.TrimRight(l, " \t")
	}
	return strings.Join(sec, "\n")
}

// SectionHeading is the heading of the section of a context that name
// designates: goal, decisions, next_step or links, the four of Template.
func SectionHeading(name string) (string, bool) {
	h, ok := map[string]string{
		"goal":      "## Goal",
		"decisions": "## Decisions",
		"next_step": "## Next step",
		"links":     "## Links",
	}[name]
	return h, ok
}

// SectionNames are the names SectionHeading knows, in the order of
// Template.
var SectionNames = []string{"goal", "decisions", "next_step", "links"}

// ReplaceSection is content with the body of its section heading replaced
// by text: the lines after the first line equal to heading (case and
// trailing spaces ignored) up to the next line that starts with "# " or
// "## ", or the end. The new body is a blank line, text without its
// trailing line breaks and a blank line; only a blank line when text is
// empty. An empty content starts from Template, and a heading content
// lacks is added at the end. Every other line is kept; line ends become
// LF, and the result ends with one line break.
func ReplaceSection(content, heading, text string) string {
	if content == "" {
		content = Template
	}
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	text = strings.TrimRight(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	body := []string{""}
	if text != "" {
		body = append(append(body, strings.Split(text, "\n")...), "")
	}
	want := strings.ToLower(heading)
	start := -1
	for i, l := range lines {
		if strings.ToLower(strings.TrimRight(l, " \t")) == want {
			start = i
			break
		}
	}
	var out []string
	if start < 0 {
		out = trimBlankEnd(lines)
		if len(out) > 0 {
			out = append(out, "")
		}
		out = append(append(out, heading), body...)
	} else {
		end := len(lines)
		for i := start + 1; i < len(lines); i++ {
			if strings.HasPrefix(lines[i], "# ") || strings.HasPrefix(lines[i], "## ") {
				end = i
				break
			}
		}
		out = append(out, lines[:start+1]...)
		out = append(out, body...)
		out = append(out, lines[end:]...)
	}
	return strings.Join(trimBlankEnd(out), "\n") + "\n"
}

// trimBlankEnd is lines without the blank lines at its end.
func trimBlankEnd(lines []string) []string {
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// FirstLine is the first line of a next step, without leading spaces and
// one list marker: "- ", "* ", "+ ", or digits followed by ". " or ") ".
func FirstLine(next string) string {
	line, _, _ := strings.Cut(next, "\n")
	line = strings.TrimLeft(line, " \t")
	for _, m := range []string{"- ", "* ", "+ "} {
		if rest, ok := strings.CutPrefix(line, m); ok {
			return rest
		}
	}
	i := 0
	for i < len(line) && line[i] >= '0' && line[i] <= '9' {
		i++
	}
	if i > 0 && i+1 < len(line) && (line[i] == '.' || line[i] == ')') && line[i+1] == ' ' {
		return line[i+2:]
	}
	return line
}

// Note is the journal line of a note added at t: "- <t> <text>", with t in
// its own location, as RFC 3339 to the second, and a line break.
func Note(t time.Time, text string) string {
	return "- " + t.Truncate(time.Second).Format(time.RFC3339) + " " + text + "\n"
}

// ContextPath is the context file of the worktree with id, whether it
// exists or not.
func (s Store) ContextPath(id string) string {
	return filepath.Join(s.Dir(id), ContextFile)
}

// JournalPath is the journal of the worktree with id, whether it exists or
// not.
func (s Store) JournalPath(id string) string {
	return filepath.Join(s.Dir(id), JournalFile)
}

// ReadContext returns the context of the worktree with id; ok is false
// when it has none. It takes no lock: a write replaces the file whole.
func (s Store) ReadContext(id string) (content string, ok bool, err error) {
	data, err := os.ReadFile(s.ContextPath(id))
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return string(data), true, nil
}

// ContextResult is what WriteContext did.
type ContextResult int

const (
	ContextUnchanged ContextResult = iota // the same content, or still none
	ContextUpdated                        // written
	ContextDeleted                        // the content was Blank, and there was a context
)

// WriteContext makes content the context of the worktree with id, under
// the record's lock: it replaces context.md whole, or, when content is
// Blank, deletes it, and the record's directory too when nothing else is
// left in it. Content that is the Same as the current one is not written.
func (s Store) WriteContext(id, content string) (ContextResult, error) {
	return s.UpdateContext(id, func(string) string { return content })
}

// UpdateContext is WriteContext with the content that change makes of the
// current one ("" when there is none), read under the same lock.
func (s Store) UpdateContext(id string, change func(old string) string) (ContextResult, error) {
	unlock, err := s.lock(id)
	if err != nil {
		return ContextUnchanged, err
	}
	removeDir := false
	defer func() {
		unlock()
		if removeDir {
			os.Remove(s.Dir(id)) // fails, and that is fine, when not empty
		}
	}()
	path := s.ContextPath(id)
	old, had, err := s.ReadContext(id)
	if err != nil {
		return ContextUnchanged, fmt.Errorf("reading %s: %w", path, pathless(err))
	}
	content := change(old)
	if Blank(content) {
		removeDir = true
		if !had {
			return ContextUnchanged, nil
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return ContextUnchanged, fmt.Errorf("deleting %s: %w", path, err)
		}
		return ContextDeleted, nil
	}
	if had && Same(old, content) {
		return ContextUnchanged, nil
	}
	if err := s.replace(path, []byte(content)); err != nil {
		return ContextUnchanged, fmt.Errorf("writing %s: %w", path, err)
	}
	return ContextUpdated, nil
}

// AppendNote adds line, a Note, at the end of the journal of the worktree
// with id, under the record's lock, in a single write.
func (s Store) AppendNote(id, line string) error {
	unlock, err := s.lock(id)
	if err != nil {
		return err
	}
	defer unlock()
	path := s.JournalPath(id)
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("writing %s: %w", path, pathless(err))
	}
	if _, err := f.WriteString(line); err != nil {
		f.Close()
		return fmt.Errorf("writing %s: %w", path, pathless(err))
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("writing %s: %w", path, pathless(err))
	}
	return nil
}

// pathless is err without the path that a *fs.PathError repeats.
func pathless(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	return err
}
