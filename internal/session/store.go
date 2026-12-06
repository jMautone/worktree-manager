package session

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// DefaultLockWait is how long a write waits for another one to finish.
const DefaultLockWait = 2 * time.Second

// lockRetry is how often a write tries again to take the lock, and to
// replace the file on Windows while a reader holds it open.
const lockRetry = 20 * time.Millisecond

// UnreadableError is a record that is not a wt.session.v1 document.
type UnreadableError struct {
	Path   string
	Reason string
}

func (e *UnreadableError) Error() string {
	return fmt.Sprintf("cannot read %s: %s", e.Path, e.Reason)
}

// LockedError is a write that waited too long for the lock.
type LockedError struct {
	Path string // the lock file
}

func (e *LockedError) Error() string {
	return fmt.Sprintf("%s exists: another wt is writing the record", e.Path)
}

// Store reads and writes the records of one repository.
type Store struct {
	Common   string           // the repository's common git directory
	Now      func() time.Time // for archive names; nil means time.Now
	LockWait time.Duration    // 0 means DefaultLockWait
}

// Dir is the directory of the record of the worktree with id.
func (s Store) Dir(id string) string {
	return filepath.Join(s.Common, "wt", "sessions", id)
}

// Path is the record file of the worktree with id.
func (s Store) Path(id string) string {
	return filepath.Join(s.Dir(id), "session.toml")
}

func (s Store) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s Store) wait() time.Duration {
	if s.LockWait > 0 {
		return s.LockWait
	}
	return DefaultLockWait
}

// Load reads the state of the worktree with id. A missing record is an
// empty state; a record that Decode rejects is an *UnreadableError. It
// takes no lock: a write replaces the file whole, so a reader sees the old
// content or the new one.
func (s Store) Load(id string) (State, error) {
	_, st, err := s.load(id)
	return st, err
}

func (s Store) load(id string) (Record, State, error) {
	path := s.Path(id)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Record{}, State{Vars: map[string]string{}}, nil
	}
	if err != nil {
		return Record{}, State{}, &UnreadableError{Path: path, Reason: errReason(err)}
	}
	r, st, err := Decode(data)
	if err != nil {
		return Record{}, State{}, &UnreadableError{Path: path, Reason: err.Error()}
	}
	return r, st, nil
}

// errReason is the part of a filesystem error that does not repeat the path.
func errReason(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return err.Error()
}

// Update changes the state of the worktree with id with change, under the
// lock, and returns the new state. The file is replaced whole; when the
// record is left empty it is deleted, and its directory too when nothing
// else is in it. An unreadable record is not changed.
func (s Store) Update(id string, change func(State) (State, error)) (State, error) {
	unlock, err := s.lock(id)
	if err != nil {
		return State{}, err
	}
	removeDir := false
	defer func() {
		unlock()
		if removeDir {
			os.Remove(s.Dir(id)) // fails, and that is fine, when not empty
		}
	}()

	r, st, err := s.load(id)
	if err != nil {
		return State{}, err
	}
	next, err := change(st.Clone())
	if err != nil {
		return State{}, err
	}
	r, empty := r.With(next)
	path := s.Path(id)
	if empty {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return State{}, fmt.Errorf("deleting %s: %w", path, err)
		}
		removeDir = true
		return next.Clone(), nil
	}
	data, err := r.Encode()
	if err != nil {
		return State{}, fmt.Errorf("writing %s: %w", path, err)
	}
	if err := s.replace(path, data); err != nil {
		return State{}, fmt.Errorf("writing %s: %w", path, err)
	}
	return next.Clone(), nil
}

// replace writes data to a temporary file next to path, named after it,
// then renames it over path. On Windows the rename fails while a reader
// holds path open, so it is tried again within the lock wait.
func (s Store) replace(path string, data []byte) (err error) {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			os.Remove(tmp.Name())
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	deadline := time.Now().Add(s.wait())
	for {
		err = os.Rename(tmp.Name(), path)
		if err == nil || time.Now().After(deadline) {
			return err
		}
		time.Sleep(lockRetry)
	}
}

// lock takes the record's lock, session.toml.lock, creating the record's
// directory, and returns the function that releases it. It waits for
// another holder up to the lock wait, then fails with *LockedError. There
// is no detection of a stale lock: a wt holds it for milliseconds, and the
// error names the file to delete, as git does with index.lock.
func (s Store) lock(id string) (func(), error) {
	path := s.Path(id) + ".lock"
	deadline := time.Now().Add(s.wait())
	for {
		if err := os.MkdirAll(s.Dir(id), 0o755); err != nil {
			return nil, fmt.Errorf("creating %s: %w", s.Dir(id), err)
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			fmt.Fprintf(f, "%d\n", os.Getpid())
			f.Close()
			return func() { os.Remove(path) }, nil
		}
		// ErrNotExist: another wt removed the empty directory in between.
		if !errors.Is(err, fs.ErrExist) && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, fs.ErrPermission) {
			return nil, fmt.Errorf("locking %s: %w", s.Path(id), err)
		}
		if time.Now().After(deadline) {
			return nil, &LockedError{Path: path}
		}
		time.Sleep(lockRetry)
	}
}

// Archive moves the record of the worktree with id, its whole directory,
// to <common>/wt/archive/<id>-<YYYYMMDDTHHMMSSZ>, with -2, -3... when that
// exists, and returns where; "" when the worktree has no record.
func (s Store) Archive(id string) (string, error) {
	dir := s.Dir(id)
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	unlock, err := s.lock(id)
	if err != nil {
		return "", err
	}
	// The lock file moves with the directory: on Windows a directory with
	// an open file cannot be renamed, and lock already closed it.
	root := filepath.Join(s.Common, "wt", "archive")
	if err := os.MkdirAll(root, 0o755); err != nil {
		unlock()
		return "", fmt.Errorf("archiving %s: %w", dir, err)
	}
	base := filepath.Join(root, id+"-"+s.now().UTC().Format("20060102T150405Z"))
	dest := base
	for n := 2; ; n++ {
		_, err := os.Lstat(dest)
		if errors.Is(err, fs.ErrNotExist) {
			break
		}
		if err != nil {
			unlock()
			return "", fmt.Errorf("archiving %s: %w", dir, err)
		}
		dest = base + "-" + strconv.Itoa(n)
	}
	if err := os.Rename(dir, dest); err != nil {
		unlock()
		return "", fmt.Errorf("archiving %s: %w", dir, err)
	}
	os.Remove(filepath.Join(dest, "session.toml.lock"))
	return dest, nil
}

// Discard deletes the record of the worktree with id, its whole directory,
// under its lock: what Archive does when session.archive is false. A
// worktree without a record is not an error.
func (s Store) Discard(id string) error {
	dir := s.Dir(id)
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if _, err := s.lock(id); err != nil {
		return err
	}
	// The lock file goes with the directory, as with Archive.
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("deleting %s: %w", dir, err)
	}
	return nil
}

// IDs are the ids that have a record directory, in no particular order.
func (s Store) IDs() ([]string, error) {
	des, err := os.ReadDir(filepath.Join(s.Common, "wt", "sessions"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, de := range des {
		if de.IsDir() {
			ids = append(ids, de.Name())
		}
	}
	return ids, nil
}
