package doctor

import (
	"errors"
	"strings"
	"testing"

	"github.com/jMautone/worktree-manager/internal/integration"
)

func TestIntegrations(t *testing.T) {
	found := Program{Elem: "git-wt", Path: "/bin/git-wt"}
	missing := Program{Elem: "git-wt"}
	tests := []struct {
		name  string
		facts []IntegrationFact
		gitWt Program
		want  []string // status subject, per check
		hint  string   // a hint of the first check contains it
	}{
		{"installed", []IntegrationFact{{Name: "claude", File: "/h/s.json", State: integration.Current}}, found,
			[]string{"ok claude", "ok git-wt"}, ""},
		{"not installed", []IntegrationFact{{Name: "gemini", File: "/h/g.json"}}, missing,
			[]string{"skipped gemini"}, "wt agent install gemini"},
		{"out of date", []IntegrationFact{{Name: "claude", State: integration.Outdated}}, found,
			[]string{"warning claude", "ok git-wt"}, "wt agent install claude"},
		{"unreadable", []IntegrationFact{{Name: "claude", File: "/h/s.json", Err: errors.New("bad")}}, missing,
			[]string{"warning claude"}, ""},
		{"git-wt not on the PATH", []IntegrationFact{{Name: "copilot", State: integration.Current}}, missing,
			[]string{"ok copilot", "error git-wt"}, ""},
		{"codex approval", []IntegrationFact{{Name: "codex", State: integration.Current}}, found,
			[]string{"ok codex", "ok git-wt"}, "/hooks"},
		{"none", nil, missing, nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checks := Integrations(tt.facts, tt.gitWt)
			var got []string
			for _, c := range checks {
				if c.Section != SectionIntegrations {
					t.Errorf("section %s", c.Section)
				}
				got = append(got, string(c.Status)+" "+c.Subject)
			}
			if strings.Join(got, ",") != strings.Join(tt.want, ",") {
				t.Errorf("checks %v, want %v", got, tt.want)
			}
			if tt.hint != "" && (len(checks) == 0 || !strings.Contains(strings.Join(checks[0].Hints, "\n"), tt.hint)) {
				t.Errorf("hints %v, want %q", checks[0].Hints, tt.hint)
			}
		})
	}
	i := -1
	for n, s := range Sections {
		if s == SectionIntegrations {
			i = n
		}
	}
	if i < 1 || Sections[i-1] != SectionAgents {
		t.Errorf("sections %v", Sections)
	}
}
