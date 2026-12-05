package doctor

import (
	"fmt"
	"io"
	"strings"

	"github.com/jMautone/worktree-manager/internal/textwidth"
)

// styles color each status: green, yellow, red, and dim for skipped.
var styles = map[Status]string{OK: "32", Warning: "33", Error: "31", Skipped: "2"}

// Render writes the report as text: per section, its name and then one line
// per check (status, subject, message, in columns aligned across the
// report), each followed by its hints; then an empty line and the summary.
// color colors the statuses.
func Render(w io.Writer, r Report, color bool) error {
	statusW, subjectW := 0, 0
	for _, c := range r.Checks {
		statusW = max(statusW, textwidth.Width(string(c.Status)))
		subjectW = max(subjectW, textwidth.Width(c.Subject))
	}
	var b strings.Builder
	for _, section := range Sections {
		first := true
		for _, c := range r.Checks {
			if c.Section != section {
				continue
			}
			if first {
				title := section
				if section == SectionRepository && r.Repo != "" {
					title += " " + r.Repo
				}
				b.WriteString(title + "\n")
				first = false
			}
			status := string(c.Status)
			pad := strings.Repeat(" ", statusW-textwidth.Width(status))
			if color {
				status = "\x1b[" + styles[c.Status] + "m" + status + "\x1b[0m"
			}
			line := fmt.Sprintf("  %s%s  %s%s  %s", status, pad, c.Subject, strings.Repeat(" ", subjectW-textwidth.Width(c.Subject)), c.Message)
			b.WriteString(strings.TrimRight(line, " ") + "\n")
			indent := strings.Repeat(" ", 2+statusW+2)
			for _, h := range c.Hints {
				b.WriteString(indent + "hint: " + h + "\n")
			}
		}
	}
	b.WriteString("\n" + r.Summary() + "\n")
	_, err := io.WriteString(w, b.String())
	return err
}

// Document is the wt.doctor.v1 document.
type Document struct {
	Schema   string          `json:"schema"`
	Errors   int             `json:"errors"`
	Warnings int             `json:"warnings"`
	Checks   []DocumentCheck `json:"checks"`
}

// DocumentCheck is one check of the document.
type DocumentCheck struct {
	Section string   `json:"section"`
	Subject string   `json:"subject"`
	Status  Status   `json:"status"`
	Message string   `json:"message"`
	Hints   []string `json:"hints"`
}

// Doc returns the report as the wt.doctor.v1 document: the checks in the
// order of the report, with hints never null.
func (r Report) Doc() Document {
	e, w := r.Counts()
	d := Document{Schema: "wt.doctor.v1", Errors: e, Warnings: w, Checks: []DocumentCheck{}}
	for _, section := range Sections {
		for _, c := range r.Checks {
			if c.Section != section {
				continue
			}
			hints := c.Hints
			if hints == nil {
				hints = []string{}
			}
			d.Checks = append(d.Checks, DocumentCheck{c.Section, c.Subject, c.Status, c.Message, hints})
		}
	}
	return d
}
