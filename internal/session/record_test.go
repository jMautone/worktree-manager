package session_test

import (
	"strings"
	"testing"
	"time"

	"github.com/pelletier/go-toml/v2"

	"github.com/jMautone/worktree-manager/internal/session"
)

func TestValidKey(t *testing.T) {
	for _, k := range []string{"a", "ticket", "my-key", "a_1", "x" + strings.Repeat("y", 63)} {
		if err := session.ValidKey(k); err != nil {
			t.Errorf("ValidKey(%q) = %v, want nil", k, err)
		}
	}
	for _, k := range []string{"", "Ticket", "1a", "-a", "_a", "a.b", "a b", "ñ", "x" + strings.Repeat("y", 64)} {
		if err := session.ValidKey(k); err == nil {
			t.Errorf("ValidKey(%q) = nil, want an error", k)
		}
	}
}

func TestValidText(t *testing.T) {
	for _, s := range []string{"", "review", "🤖 refactor", "a=b", "ünïcode ⏸️"} {
		if err := session.ValidText(s); err != nil {
			t.Errorf("ValidText(%q) = %v, want nil", s, err)
		}
	}
	for _, s := range []string{"a\nb", "a\tb", "a\rb", "a\x7fb", "a\u0085b", "a\x00b", "\xff"} {
		if err := session.ValidText(s); err == nil {
			t.Errorf("ValidText(%q) = nil, want an error", s)
		}
	}
}

func TestDecode(t *testing.T) {
	data := `schema = "wt.session.v1"

[marker]
text = "🤖 refactor"
source = "user"
time = 2026-11-29T22:30:00Z

[vars]
ticket = "ABC-123"
`
	_, s, err := session.Decode([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 11, 29, 22, 30, 0, 0, time.UTC)
	if s.Marker == nil || s.Marker.Text != "🤖 refactor" || s.Marker.Source != "user" || !s.Marker.Time.Equal(want) {
		t.Errorf("marker = %+v", s.Marker)
	}
	if s.Vars["ticket"] != "ABC-123" || len(s.Vars) != 1 {
		t.Errorf("vars = %v", s.Vars)
	}

	_, s, err = session.Decode([]byte(`schema = "wt.session.v1"`))
	if err != nil || s.Marker != nil || s.Vars == nil || len(s.Vars) != 0 {
		t.Errorf("empty record: %+v, %v", s, err)
	}
}

func TestDecodeUnreadable(t *testing.T) {
	for _, tc := range []struct{ name, data, want string }{
		{"invalid TOML", "not = [toml", "invalid TOML"},
		{"no schema", `x = 1`, "no schema"},
		{"newer schema", `schema = "wt.session.v2"`, "wt.session.v2"},
		{"schema not a string", `schema = 1`, "schema is 1"},
		{"marker not a table", "schema = \"wt.session.v1\"\nmarker = \"x\"", "marker is not a table"},
		{"text not a string", "schema = \"wt.session.v1\"\n[marker]\ntext = 1", "marker.text"},
		{"no text", "schema = \"wt.session.v1\"\n[marker]\nsource = \"user\"", "marker.text"},
		{"source not a string", "schema = \"wt.session.v1\"\n[marker]\ntext = \"a\"\nsource = 2", "marker.source"},
		{"local time", "schema = \"wt.session.v1\"\n[marker]\ntext = \"a\"\ntime = 2026-11-29T22:30:00", "marker.time"},
		{"vars not a table", "schema = \"wt.session.v1\"\nvars = 1", "vars is not a table"},
		{"var not a string", "schema = \"wt.session.v1\"\n[vars]\na = 1", "vars.a"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := session.Decode([]byte(tc.data))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want one containing %q", err, tc.want)
			}
		})
	}
}

func TestWithKeepsUnknownKeys(t *testing.T) {
	data := `schema = "wt.session.v1"
profile = "work"

[agent_state]
resume_ref = "x"

[marker]
text = "old"
extra = "kept"
`
	r, s, err := session.Decode([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	s.Marker = &session.Marker{Text: "review", Source: session.SourceUser, Time: time.Date(2026, 11, 29, 22, 30, 15, 500, time.FixedZone("x", 3600))}
	s.Vars["ticket"] = "ABC-123"
	r, empty := r.With(s)
	if empty {
		t.Fatal("empty = true")
	}
	out, err := r.Encode()
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := toml.Unmarshal(out, &got); err != nil {
		t.Fatalf("%v in\n%s", err, out)
	}
	if got["profile"] != "work" {
		t.Errorf("profile = %v in\n%s", got["profile"], out)
	}
	if got["agent_state"].(map[string]any)["resume_ref"] != "x" {
		t.Errorf("agent_state lost in\n%s", out)
	}
	m := got["marker"].(map[string]any)
	if m["text"] != "review" || m["source"] != "user" || m["extra"] != "kept" {
		t.Errorf("marker = %v", m)
	}
	if tm := m["time"].(time.Time); !tm.Equal(time.Date(2026, 11, 29, 21, 30, 15, 0, time.UTC)) || tm.Location() != time.UTC {
		t.Errorf("time = %v", tm)
	}
	if !strings.Contains(string(out), "2026-11-29T21:30:15Z") {
		t.Errorf("time not written in UTC in\n%s", out)
	}
	if got["vars"].(map[string]any)["ticket"] != "ABC-123" {
		t.Errorf("vars = %v", got["vars"])
	}

	// Decoding what was encoded gives the same state.
	_, back, err := session.Decode(out)
	if err != nil || back.Marker.Text != "review" || back.Vars["ticket"] != "ABC-123" {
		t.Errorf("round trip: %+v, %v", back, err)
	}
}

func TestWithEmpty(t *testing.T) {
	r, s, _ := session.Decode([]byte("schema = \"wt.session.v1\"\n[marker]\ntext = \"a\"\n[vars]\nb = \"c\""))
	s.Marker = nil
	if _, empty := r.With(s); empty {
		t.Error("empty with a variable left")
	}
	s.Vars = map[string]string{}
	if _, empty := r.With(s); !empty {
		t.Error("not empty with nothing left")
	}

	r, s, _ = session.Decode([]byte("schema = \"wt.session.v1\"\nprofile = \"work\"\n[marker]\ntext = \"a\""))
	s.Marker = nil
	if _, empty := r.With(s); empty {
		t.Error("empty with an unknown key left")
	}

	// A new record.
	if _, empty := (session.Record{}).With(session.State{}); !empty {
		t.Error("a new record without state is not empty")
	}
}

func TestSessionKeys(t *testing.T) {
	now := time.Date(2026, 12, 2, 15, 4, 5, 999, time.FixedZone("UYT", -3*3600))
	s := session.Born(session.State{Vars: map[string]string{"a": "1"}}, now, "claude", "")
	want := now.UTC().Truncate(time.Second)
	if s.Agent != "claude" || !s.Created.Equal(want) || !s.LastUsed.Equal(want) || s.Vars["a"] != "1" {
		t.Fatalf("born: %+v", s)
	}
	r, empty := (session.Record{}).With(s)
	if empty {
		t.Fatal("record with session keys is empty")
	}
	out, err := r.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "2026-12-02T18:04:05Z") || !strings.Contains(string(out), "agent = 'claude'") && !strings.Contains(string(out), `agent = "claude"`) {
		t.Errorf("encoded:\n%s", out)
	}
	_, back, err := session.Decode(out)
	if err != nil || back.Agent != "claude" || !back.Created.Equal(want) || !back.LastUsed.Equal(want) || back.LastUsed.Location() != time.UTC {
		t.Errorf("round trip: %+v, %v", back, err)
	}

	later := now.Add(time.Hour)
	touched := session.Touch(back, later)
	if !touched.LastUsed.Equal(later.UTC().Truncate(time.Second)) || !touched.Created.Equal(want) || touched.Agent != "claude" {
		t.Errorf("touch: %+v", touched)
	}
	if !back.LastUsed.Equal(want) {
		t.Error("touch changed its input")
	}

	// Only last_used keeps the record.
	r, s, _ = session.Decode([]byte("schema = \"wt.session.v1\"\nlast_used = 2026-12-02T10:00:00Z\n[marker]\ntext = \"a\""))
	s.Marker = nil
	if _, empty := r.With(s); empty {
		t.Error("empty with last_used left")
	}
	// Clearing the keys drops them.
	s.LastUsed = time.Time{}
	if _, empty := r.With(s); !empty {
		t.Error("not empty after clearing last_used")
	}
}

func TestSessionKeysTypes(t *testing.T) {
	for _, tc := range []struct{ doc, want string }{
		{"created = \"ayer\"", "created"},
		{"last_used = 3", "last_used"},
		{"agent = 1", "agent"},
		{"profile = 3", "profile"},
	} {
		_, _, err := session.Decode([]byte("schema = \"wt.session.v1\"\n" + tc.doc))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v", tc.doc, err)
		}
	}
}

func TestProfileKey(t *testing.T) {
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	s := session.Born(session.State{}, now, "", "bugfix")
	r, _ := (session.Record{}).With(s)
	out, err := r.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "profile = 'bugfix'") && !strings.Contains(string(out), `profile = "bugfix"`) {
		t.Errorf("encoded:\n%s", out)
	}
	if strings.Contains(string(out), "agent") {
		t.Errorf("encoded an empty agent:\n%s", out)
	}
	back, st, err := session.Decode(out)
	if err != nil || st.Profile != "bugfix" {
		t.Fatalf("round trip: %+v, %v", st, err)
	}
	st.Profile = ""
	r2, _ := back.With(st)
	out, _ = r2.Encode()
	if strings.Contains(string(out), "profile") {
		t.Errorf("an empty profile was written:\n%s", out)
	}
}
