package session

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRunFile(t *testing.T) {
	s := Store{Common: t.TempDir()}
	started := time.Date(2026, 12, 9, 21, 0, 0, 999, time.FixedZone("x", 3600))
	if err := s.WriteRun("feat", Run{Agent: "claude", PID: 42, Started: started}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(s.Common, "wt", "sessions", "feat", "run.toml"))
	if err != nil {
		t.Fatal(err)
	}
	r := ParseRun(data)
	if r == nil || r.Agent != "claude" || r.PID != 42 || !r.Started.Equal(time.Date(2026, 12, 9, 20, 0, 0, 0, time.UTC)) || r.Started.Location() != time.UTC {
		t.Fatalf("ParseRun = %+v, from:\n%s", r, data)
	}

	// Another pid's run file stays.
	if err := s.ClearRun("feat", 7); err != nil {
		t.Fatal(err)
	}
	if r, _ := s.LoadRun("feat"); r == nil {
		t.Fatal("ClearRun of another pid deleted the run file")
	}
	if err := s.ClearRun("feat", 42); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.Dir("feat")); !os.IsNotExist(err) {
		t.Errorf("the record's directory with nothing else is still there: %v", err)
	}
	if r, err := s.LoadRun("feat"); r != nil || err != nil {
		t.Errorf("LoadRun after ClearRun = %+v, %v", r, err)
	}
}

func TestParseRun(t *testing.T) {
	for _, data := range []string{
		"",
		"not = [toml",
		`schema = "wt.session.v1"` + "\nagent = \"a\"\npid = 1\nstarted = 2026-12-09T21:00:00Z\n",
		`schema = "wt.run.v1"` + "\npid = 1\nstarted = 2026-12-09T21:00:00Z\n",
		`schema = "wt.run.v1"` + "\nagent = \"a\"\npid = 0\nstarted = 2026-12-09T21:00:00Z\n",
		`schema = "wt.run.v1"` + "\nagent = \"a\"\npid = 1\n",
	} {
		if r := ParseRun([]byte(data)); r != nil {
			t.Errorf("ParseRun(%q) = %+v, want nil", data, r)
		}
	}
}

// The run file keeps the directory, not the record: a record left empty is
// deleted and the directory stays with run.toml; Archive and Discard take
// it with the record.
func TestRunFileAndRecord(t *testing.T) {
	s := Store{Common: t.TempDir()}
	mark := func(st State) (State, error) {
		st.Marker = &Marker{Text: "x", Source: "user", Time: time.Now()}
		return st, nil
	}
	clear := func(st State) (State, error) { st.Marker = nil; return st, nil }
	if _, err := s.Update("feat", mark); err != nil {
		t.Fatal(err)
	}
	if err := s.WriteRun("feat", Run{Agent: "a", PID: 1, Started: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Update("feat", clear); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.Path("feat")); !os.IsNotExist(err) {
		t.Errorf("empty record kept: %v", err)
	}
	if r, _ := s.LoadRun("feat"); r == nil {
		t.Fatal("run file gone with the empty record")
	}

	if _, err := s.Update("feat", mark); err != nil {
		t.Fatal(err)
	}
	dest, err := s.Archive("feat")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, "run.toml")); err != nil {
		t.Errorf("run file not archived with the record: %v", err)
	}

	if err := s.WriteRun("fix", Run{Agent: "a", PID: 1, Started: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := s.Discard("fix"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.Dir("fix")); !os.IsNotExist(err) {
		t.Errorf("Discard left the run file: %v", err)
	}
}
