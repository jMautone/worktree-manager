package session

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/pelletier/go-toml/v2"

	"github.com/jMautone/worktree-manager/internal/process"
)

// RunSchema is the schema of a run file.
const RunSchema = "wt.run.v1"

// Run is a session's run file, run.toml next to its record: the agent wt
// runs in the foreground there, the process id of the interpreter that
// runs it, and when it started. It is a hint: the process may have ended
// without wt deleting the file, and its pid may have been reused.
type Run struct {
	Agent   string
	PID     int
	Started time.Time
}

type runFile struct {
	Schema  string    `toml:"schema"`
	Agent   string    `toml:"agent"`
	PID     int       `toml:"pid"`
	Started time.Time `toml:"started"`
}

// RunState is a run file and whether its process was alive when it was
// read.
type RunState struct {
	Run
	Alive bool
}

// ReadRunState reads the run file of the worktree with id and checks its
// process: nil when there is none, or it cannot be read or parsed.
func (s Store) ReadRunState(id string) *RunState {
	r, err := s.LoadRun(id)
	if err != nil || r == nil {
		return nil
	}
	return &RunState{Run: *r, Alive: process.Alive(r.PID)}
}

// runName is the run file's name in the record's directory.
const runName = "run.toml"

// RunPath is the run file of the worktree with id.
func (s Store) RunPath(id string) string {
	return filepath.Join(s.Dir(id), runName)
}

// WriteRun replaces the run file of the worktree with id, creating the
// record's directory. It takes no lock: the file is replaced whole.
func (s Store) WriteRun(id string, r Run) error { return s.writeRun(s.Dir(id), r) }

// WriteRunIn is WriteRun for the record's directory dir, as a session's
// environment names it (WT_SESSION_DIR).
func WriteRunIn(dir string, r Run) error { return Store{LockWait: time.Nanosecond}.writeRun(dir, r) }

func (s Store) writeRun(dir string, r Run) error {
	data, err := toml.Marshal(runFile{RunSchema, r.Agent, r.PID, r.Started.UTC().Truncate(time.Second)})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return s.replace(filepath.Join(dir, runName), data)
}

// ClearRun deletes the run file of the worktree with id when it names
// pid, and the record's directory when nothing else is left in it. A run
// file of another pid is another agent's, and stays.
func (s Store) ClearRun(id string, pid int) error { return ClearRunIn(s.Dir(id), pid) }

// ClearRunIn is ClearRun for the record's directory dir.
func ClearRunIn(dir string, pid int) error {
	r, err := loadRun(dir)
	if err != nil || r == nil || r.PID != pid {
		return err
	}
	if err := os.Remove(filepath.Join(dir, runName)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	os.Remove(dir) // fails, and that is fine, when not empty
	return nil
}

// LoadRun reads the run file of the worktree with id: nil when there is
// none or it cannot be parsed, which is the same for a hint. The error is
// only that of reading a file that exists.
func (s Store) LoadRun(id string) (*Run, error) { return loadRun(s.Dir(id)) }

func loadRun(dir string) (*Run, error) {
	data, err := os.ReadFile(filepath.Join(dir, runName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return ParseRun(data), nil
}

// ParseRun is the run file in data, or nil when it is not a wt.run.v1
// document with an agent, a positive pid and a start time.
func ParseRun(data []byte) *Run {
	var f runFile
	if err := toml.Unmarshal(data, &f); err != nil {
		return nil
	}
	if f.Schema != RunSchema || f.Agent == "" || f.PID <= 0 || f.Started.IsZero() {
		return nil
	}
	return &Run{Agent: f.Agent, PID: f.PID, Started: f.Started.UTC()}
}
