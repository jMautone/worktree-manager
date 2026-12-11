package session_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jMautone/worktree-manager/internal/session"
)

func TestBlank(t *testing.T) {
	for _, tc := range []struct {
		name, content string
		want          bool
	}{
		{"empty", "", true},
		{"spaces", "  \n\n\t\n", true},
		{"template", session.Template, true},
		{"template with CRLF", strings.ReplaceAll(session.Template, "\n", "\r\n"), true},
		{"template with trailing blanks", "## Goal  \n\n## Decisions\n\n## Next step\t\n\n## Links\n\n\n  \n", true},
		{"template without last break", strings.TrimSuffix(session.Template, "\n"), true},
		{"goal written", strings.Replace(session.Template, "## Goal\n", "## Goal\nFix it.\n", 1), false},
		{"other text", "notes", false},
		{"template missing a heading", "## Goal\n\n## Decisions\n", false},
	} {
		if got := session.Blank(tc.content); got != tc.want {
			t.Errorf("%s: Blank = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestNextStep(t *testing.T) {
	for _, tc := range []struct {
		name, content, want string
	}{
		{"list", "## Goal\nFix the token refresh.\n## Next step\n\n- Write the expiry test\n- Ask about the clock skew\n## Links\n", "- Write the expiry test\n- Ask about the clock skew"},
		{"case and trailing spaces", "## NEXT Step   \nship it\n", "ship it"},
		{"at the end", "## Goal\nx\n## Next step\n\nlast\n\n\n", "last"},
		{"cut by level 1", "## Next step\na\n# Other\nb\n", "a"},
		{"level 3 inside", "## Next step\na\n### Detail\nb\n## Links\n", "a\n### Detail\nb"},
		{"empty section", "## Next step\n\n\n## Links\nx\n", ""},
		{"no section", "## Goal\nFix the token refresh.\n", ""},
		{"CRLF", "## Next step\r\n- a\r\n- b\r\n", "- a\n- b"},
		{"not a heading", "### Next step\na\n", ""},
		{"first of two", "## Next step\na\n## Next step\nb\n", "a"},
	} {
		if got := session.NextStep(tc.content); got != tc.want {
			t.Errorf("%s: NextStep = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestFirstLine(t *testing.T) {
	for in, want := range map[string]string{
		"- Write the expiry test\n- b": "Write the expiry test",
		"* star":                       "star",
		"+ plus":                       "plus",
		"1. one":                       "one",
		"12) twelve":                   "twelve",
		"  - indented":                 "indented",
		"plain line\nsecond":           "plain line",
		"-no space":                    "-no space",
		"3.no space":                   "3.no space",
		"2026 was the year":            "2026 was the year",
		"":                             "",
	} {
		if got := session.FirstLine(in); got != want {
			t.Errorf("FirstLine(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNote(t *testing.T) {
	at := time.Date(2026, 12, 6, 3, 10, 42, 500, time.UTC)
	for _, tc := range []struct {
		loc  *time.Location
		want string
	}{
		{time.FixedZone("UYT", -3*3600), "- 2026-12-06T00:10:42-03:00 token test written\n"},
		{time.FixedZone("CET", 3600), "- 2026-12-06T04:10:42+01:00 token test written\n"},
		{time.UTC, "- 2026-12-06T03:10:42Z token test written\n"},
	} {
		if got := session.Note(at.In(tc.loc), "token test written"); got != tc.want {
			t.Errorf("Note in %s = %q, want %q", tc.loc, got, tc.want)
		}
	}
}

func TestContextPaths(t *testing.T) {
	s := newStore(t)
	if want := filepath.Join(s.Common, "wt", "sessions", "feat", "context.md"); s.ContextPath("feat") != want {
		t.Errorf("ContextPath = %s", s.ContextPath("feat"))
	}
	if want := filepath.Join(s.Common, "wt", "sessions", "feat", "journal.md"); s.JournalPath("feat") != want {
		t.Errorf("JournalPath = %s", s.JournalPath("feat"))
	}
}

func TestWriteContext(t *testing.T) {
	s := newStore(t)
	goal := strings.Replace(session.Template, "## Goal\n", "## Goal\nFix it.\n", 1)

	if _, ok, err := s.ReadContext("feat"); ok || err != nil {
		t.Fatalf("ReadContext of nothing = %v, %v", ok, err)
	}
	if r, err := s.WriteContext("feat", session.Template); r != session.ContextUnchanged || err != nil {
		t.Fatalf("template without context = %v, %v", r, err)
	}
	if exists(s.Dir("feat")) {
		t.Fatal("the template left a directory")
	}
	if r, err := s.WriteContext("feat", goal); r != session.ContextUpdated || err != nil {
		t.Fatalf("write = %v, %v", r, err)
	}
	if got, ok, err := s.ReadContext("feat"); !ok || err != nil || got != goal {
		t.Fatalf("ReadContext = %q, %v, %v", got, ok, err)
	}
	if r, err := s.WriteContext("feat", strings.ReplaceAll(goal, "\n", "\r\n")+"\n\n"); r != session.ContextUnchanged || err != nil {
		t.Fatalf("same content = %v, %v", r, err)
	}
	if got, _, _ := s.ReadContext("feat"); got != goal {
		t.Fatalf("the same content was rewritten: %q", got)
	}
	if r, err := s.WriteContext("feat", ""); r != session.ContextDeleted || err != nil {
		t.Fatalf("empty = %v, %v", r, err)
	}
	if exists(s.Dir("feat")) {
		t.Fatal("deleting the context left the directory")
	}
	entries, _ := os.ReadDir(filepath.Join(s.Common, "wt", "sessions"))
	if len(entries) != 0 {
		t.Fatalf("left %v", entries)
	}
}

func TestWriteContextKeepsRecord(t *testing.T) {
	s := newStore(t)
	if _, err := s.Update("feat", mark("review")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.WriteContext("feat", "Goal"); err != nil {
		t.Fatal(err)
	}
	if r, err := s.WriteContext("feat", session.Template); r != session.ContextDeleted || err != nil {
		t.Fatalf("template = %v, %v", r, err)
	}
	if !exists(s.Path("feat")) || exists(s.ContextPath("feat")) {
		t.Fatal("want the record kept and the context deleted")
	}
	if exists(s.Path("feat") + ".lock") {
		t.Fatal("lock left behind")
	}
	tmps, _ := filepath.Glob(filepath.Join(s.Dir("feat"), "*.tmp-*"))
	if len(tmps) != 0 {
		t.Fatalf("temporary files left: %v", tmps)
	}
}

func TestWriteContextLocked(t *testing.T) {
	s := newStore(t)
	if err := os.MkdirAll(s.Dir("feat"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.Path("feat")+".lock", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := s.WriteContext("feat", "Goal")
	var le *session.LockedError
	if !errors.As(err, &le) {
		t.Fatalf("err = %v, want *LockedError", err)
	}
	if exists(s.ContextPath("feat")) {
		t.Fatal("context written without the lock")
	}
	if err := s.AppendNote("feat", "- x\n"); !errors.As(err, &le) {
		t.Fatalf("AppendNote err = %v, want *LockedError", err)
	}
}

func TestAppendNoteConcurrent(t *testing.T) {
	s := newStore(t)
	s.LockWait = 5 * time.Second
	const n = 20
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- s.AppendNote("feat", session.Note(fixed, fmt.Sprintf("note %02d %s", i, strings.Repeat("x", 200))))
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(s.JournalPath("feat"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if len(lines) != n {
		t.Fatalf("%d lines, want %d", len(lines), n)
	}
	for _, l := range lines {
		if !strings.HasPrefix(l, "- 2026-11-29T22:30:00Z note ") || !strings.HasSuffix(l, strings.Repeat("x", 200)) {
			t.Fatalf("broken line %q", l)
		}
	}
}

func TestArchiveAndDiscardMoveMemory(t *testing.T) {
	s := newStore(t)
	if _, err := s.WriteContext("feat", "Goal"); err != nil {
		t.Fatal(err)
	}
	if err := s.AppendNote("feat", "- n\n"); err != nil {
		t.Fatal(err)
	}
	dest, err := s.Archive("feat")
	if err != nil || dest == "" {
		t.Fatalf("Archive = %q, %v", dest, err)
	}
	if !exists(filepath.Join(dest, "context.md")) || !exists(filepath.Join(dest, "journal.md")) {
		t.Fatal("memory not archived")
	}
	if err := s.AppendNote("old", "- n\n"); err != nil {
		t.Fatal(err)
	}
	if err := s.Discard("old"); err != nil || exists(s.Dir("old")) {
		t.Fatalf("Discard = %v", err)
	}
}

func TestReplaceSection(t *testing.T) {
	for _, tc := range []struct {
		name, content, heading, text, want string
	}{
		{"empty content starts from the template", "", "## Next step", "Write the test",
			"## Goal\n\n## Decisions\n\n## Next step\n\nWrite the test\n\n## Links\n"},
		{"section in the middle", "## Goal\n\nFix it.\n\n## Next step\n\nold step\n\n## Links\n\nx\n", "## Next step", "new step",
			"## Goal\n\nFix it.\n\n## Next step\n\nnew step\n\n## Links\n\nx\n"},
		{"section at the end", "## Goal\n\nFix it.\n\n## Links\nold\n", "## Links", "https://x",
			"## Goal\n\nFix it.\n\n## Links\n\nhttps://x\n"},
		{"heading with case and trailing spaces", "## GOAL  \nold\n## Links\n", "## Goal", "new",
			"## GOAL  \n\nnew\n\n## Links\n"},
		{"level 3 inside is replaced", "## Next step\na\n### Detail\nb\n## Links\n", "## Next step", "c",
			"## Next step\n\nc\n\n## Links\n"},
		{"cut by level 1", "## Goal\na\n# Other\nb\n", "## Goal", "c",
			"## Goal\n\nc\n\n# Other\nb\n"},
		{"trailing line breaks of the text", "## Goal\n", "## Goal", "two\nlines\n\n\n",
			"## Goal\n\ntwo\nlines\n"},
		{"empty text empties the section", "## Goal\n\nFix it.\n\n## Decisions\n", "## Goal", "",
			"## Goal\n\n## Decisions\n"},
		{"missing section is added at the end", "## Goal\n\nFix it.\n\n\n", "## Links", "x",
			"## Goal\n\nFix it.\n\n## Links\n\nx\n"},
		{"CRLF becomes LF", "## Goal\r\nold\r\n## Links\r\n", "## Goal", "new",
			"## Goal\n\nnew\n\n## Links\n"},
	} {
		if got := session.ReplaceSection(tc.content, tc.heading, tc.text); got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.name, got, tc.want)
		}
	}
	if got := session.ReplaceSection("", "## Goal", ""); !session.Blank(got) {
		t.Errorf("the template with an empty section is not Blank: %q", got)
	}
}

func TestSectionHeading(t *testing.T) {
	var headings []string
	for _, n := range session.SectionNames {
		h, ok := session.SectionHeading(n)
		if !ok {
			t.Fatalf("no heading for %q", n)
		}
		headings = append(headings, h)
	}
	if got := strings.Join(headings, "\n\n") + "\n"; got != session.Template {
		t.Errorf("headings %q are not the template's", got)
	}
	if _, ok := session.SectionHeading("notes"); ok {
		t.Error("notes is a section")
	}
}
