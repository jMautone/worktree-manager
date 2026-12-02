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

var fixed = time.Date(2026, 11, 29, 22, 30, 0, 0, time.UTC)

func newStore(t *testing.T) session.Store {
	return session.Store{Common: t.TempDir(), Now: func() time.Time { return fixed }, LockWait: 200 * time.Millisecond}
}

func mark(text string) func(session.State) (session.State, error) {
	return func(s session.State) (session.State, error) {
		return session.MarkOp{Text: text}.Apply(s, fixed), nil
	}
}

func setVar(k, v string) func(session.State) (session.State, error) {
	return func(s session.State) (session.State, error) {
		return session.VarOp{Set: []session.KV{{Key: k, Value: v}}}.Apply(s), nil
	}
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func TestStoreLoadMissing(t *testing.T) {
	s := newStore(t)
	st, err := s.Load("feat")
	if err != nil || st.Marker != nil || st.Vars == nil || len(st.Vars) != 0 {
		t.Errorf("Load = %+v, %v", st, err)
	}
	if exists(s.Dir("feat")) {
		t.Error("Load created the directory")
	}
}

func TestStoreUpdate(t *testing.T) {
	s := newStore(t)
	if _, err := s.Update("feat", mark("review")); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(s.Common, "wt", "sessions", "feat", "session.toml")
	if s.Path("feat") != want || !exists(want) {
		t.Fatalf("record not at %s", want)
	}
	st, err := s.Update("feat", setVar("ticket", "ABC-123"))
	if err != nil || st.Marker.Text != "review" || st.Vars["ticket"] != "ABC-123" {
		t.Errorf("Update = %+v, %v", st, err)
	}
	if got, err := s.Load("feat"); err != nil || got.Marker.Text != "review" || !got.Marker.Time.Equal(fixed) || got.Vars["ticket"] != "ABC-123" {
		t.Errorf("Load = %+v, %v", got, err)
	}
	if exists(s.Path("feat") + ".lock") {
		t.Error("lock left behind")
	}
	des, _ := os.ReadDir(s.Dir("feat"))
	if len(des) != 1 {
		t.Errorf("directory holds %d files, want only session.toml", len(des))
	}

	// Emptying it deletes the file and the directory.
	if _, err := s.Update("feat", func(session.State) (session.State, error) {
		return session.State{}, nil
	}); err != nil {
		t.Fatal(err)
	}
	if exists(s.Dir("feat")) {
		t.Error("empty record's directory still exists")
	}
}

func TestStoreUpdateKeepsOtherFiles(t *testing.T) {
	s := newStore(t)
	if _, err := s.Update("feat", mark("x")); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(s.Dir("feat"), "context.md")
	os.WriteFile(other, []byte("goal"), 0o644)
	if _, err := s.Update("feat", func(session.State) (session.State, error) { return session.State{}, nil }); err != nil {
		t.Fatal(err)
	}
	if exists(s.Path("feat")) || !exists(other) {
		t.Error("emptying the record touched the other files of its directory")
	}
}

func TestStoreUnreadable(t *testing.T) {
	s := newStore(t)
	os.MkdirAll(s.Dir("feat"), 0o755)
	os.WriteFile(s.Path("feat"), []byte("not = [toml"), 0o644)

	_, err := s.Load("feat")
	var ue *session.UnreadableError
	if !errors.As(err, &ue) || ue.Path != s.Path("feat") {
		t.Errorf("Load: %v", err)
	}
	if _, err := s.Update("feat", mark("x")); !errors.As(err, &ue) {
		t.Errorf("Update: %v", err)
	}
	if data, _ := os.ReadFile(s.Path("feat")); string(data) != "not = [toml" {
		t.Errorf("unreadable record changed: %q", data)
	}
}

func TestStoreLocked(t *testing.T) {
	s := newStore(t)
	os.MkdirAll(s.Dir("feat"), 0o755)
	lock := s.Path("feat") + ".lock"
	os.WriteFile(lock, nil, 0o644)
	start := time.Now()
	_, err := s.Update("feat", mark("x"))
	var le *session.LockedError
	if !errors.As(err, &le) || le.Path != lock {
		t.Fatalf("Update: %v", err)
	}
	if time.Since(start) < s.LockWait {
		t.Errorf("gave up after %v, before the lock wait", time.Since(start))
	}
	if exists(s.Path("feat")) || !exists(lock) {
		t.Error("a locked update wrote the record or removed the lock")
	}
}

func TestStoreConcurrent(t *testing.T) {
	s := newStore(t)
	s.LockWait = 10 * time.Second
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.Update("feat", setVar(fmt.Sprintf("k%d", i), "v"))
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Error(err)
		}
	}
	st, err := s.Load("feat")
	if err != nil || len(st.Vars) != 20 {
		t.Errorf("after 20 concurrent updates: %d variables, %v", len(st.Vars), err)
	}
}

func TestStoreArchive(t *testing.T) {
	s := newStore(t)
	if dest, err := s.Archive("feat"); dest != "" || err != nil {
		t.Errorf("Archive without a record = %q, %v", dest, err)
	}

	s.Update("feat", mark("review"))
	dest, err := s.Archive("feat")
	want := filepath.Join(s.Common, "wt", "archive", "feat-20261129T223000Z")
	if err != nil || dest != want {
		t.Fatalf("Archive = %q, %v; want %q", dest, err, want)
	}
	if exists(s.Dir("feat")) {
		t.Error("record still in sessions")
	}
	data, err := os.ReadFile(filepath.Join(dest, "session.toml"))
	if err != nil || !strings.Contains(string(data), "review") {
		t.Errorf("archived record: %q, %v", data, err)
	}
	if exists(filepath.Join(dest, "session.toml.lock")) {
		t.Error("lock archived")
	}

	// Same second, same id: -2.
	s.Update("feat", mark("again"))
	if dest, err := s.Archive("feat"); err != nil || dest != want+"-2" {
		t.Errorf("second Archive = %q, %v", dest, err)
	}
}

func TestStoreIDs(t *testing.T) {
	s := newStore(t)
	if ids, err := s.IDs(); err != nil || len(ids) != 0 {
		t.Errorf("IDs = %v, %v", ids, err)
	}
	s.Update("a", mark("x"))
	s.Update("main", mark("y"))
	ids, err := s.IDs()
	if err != nil || len(ids) != 2 {
		t.Errorf("IDs = %v, %v", ids, err)
	}
}

func TestStoreDiscard(t *testing.T) {
	s := newStore(t)
	if err := s.Discard("feat"); err != nil {
		t.Errorf("Discard without a record = %v", err)
	}
	s.Update("feat", mark("review"))
	os.WriteFile(filepath.Join(s.Dir("feat"), "context.md"), []byte("x"), 0o644)
	if err := s.Discard("feat"); err != nil {
		t.Fatal(err)
	}
	if exists(s.Dir("feat")) {
		t.Error("record still in sessions")
	}
	if exists(filepath.Join(s.Common, "wt", "archive")) {
		t.Error("something archived")
	}

	// It waits for the lock as Archive does.
	s.Update("feat", mark("review"))
	s.LockWait = 50 * time.Millisecond
	os.WriteFile(s.Path("feat")+".lock", nil, 0o644)
	var le *session.LockedError
	if err := s.Discard("feat"); !errors.As(err, &le) {
		t.Errorf("Discard with the lock taken = %v", err)
	}
	if !exists(s.Path("feat")) {
		t.Error("record deleted with the lock taken")
	}
}
