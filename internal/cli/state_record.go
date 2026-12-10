package cli

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/jMautone/worktree-manager/internal/git"
	"github.com/jMautone/worktree-manager/internal/session"
	"github.com/jMautone/worktree-manager/internal/worktree"
)

// stateStore is the store of the records of the repository git runs in at
// gitDir.
func (a *app) stateStore(ctx context.Context, gitDir string) (session.Store, error) {
	common, err := git.CommonDir(ctx, a.git, gitDir)
	if err != nil {
		return session.Store{}, gitError(err)
	}
	return session.Store{Common: common, Now: a.now}, nil
}

// assignIDs fills the administrative id of every worktree of ws, all of the
// repository of st. A worktree git has no entry for keeps an empty id: it
// has no record.
func (a *app) assignIDs(st session.Store, ws []worktree.Worktree) error {
	entries, err := git.AdminEntries(st.Common)
	if err != nil {
		return fmt.Errorf("reading the worktrees of %s: %w", st.Common, err)
	}
	worktree.AssignIDs(ws, entries, a.env.GOOS)
	return nil
}

// loadState reads the state of w, whose id is filled. A worktree without
// an id has none.
func loadState(st session.Store, w worktree.Worktree) (session.State, error) {
	if w.ID == "" {
		return session.State{Vars: map[string]string{}}, nil
	}
	return st.Load(w.ID)
}

// withRun adds to rec the run file of w, whose id is filled, and whether
// its process is alive (see wt.list.v1's run).
func withRun(st session.Store, w worktree.Worktree, rec *session.State) {
	if w.ID != "" {
		rec.Run = st.ReadRunState(w.ID)
	}
}

// stateError maps the errors of a record to the exit-code contract.
func stateError(err error) error {
	var ue *session.UsageError
	var le *session.LockedError
	switch {
	case errors.As(err, &ue):
		e := &Error{Code: ExitUsage, Msg: ue.Msg}
		if ue.Hint != "" {
			e.Hints = []string{ue.Hint}
		}
		return e
	case errors.As(err, &le):
		return &Error{Code: ExitError, Msg: le.Error(), Hints: []string{fmt.Sprintf("if no other wt is running, delete %s", le.Path)}}
	}
	return err
}

// markerJSON is a marker in wt.mark.v1 and wt.list.v1.
type markerJSON struct {
	Text   string `json:"text"`
	Source string `json:"source"`
	Time   string `json:"time"`
}

func toMarkerJSON(m *session.Marker) *markerJSON {
	if m == nil {
		return nil
	}
	return &markerJSON{Text: m.Text, Source: m.Source, Time: m.Time.UTC().Format(time.RFC3339)}
}

// recordWarning is the warning about the unreadable record of w, for a
// command that reads the state of many worktrees or a hook's values.
func recordWarning(w worktree.Worktree, err error) string {
	return fmt.Sprintf("ignoring the state of worktree %s: %s", w.Name, err)
}

// pendingArchive is the record of a worktree about to stop existing,
// found while git still knows the worktree's id.
type pendingArchive struct {
	store   session.Store
	w       worktree.Worktree // with its id; "" when it has none
	discard bool              // delete rather than archive: session.archive = false
}

// recordOf finds the record of w, of the repository git runs in at gitDir,
// before w is removed, to archive it or, with discard, delete it. A failure
// warns, and nothing is archived.
func (a *app) recordOf(ctx context.Context, gitDir string, w worktree.Worktree, discard bool) pendingArchive {
	st, err := a.stateStore(ctx, gitDir)
	if err != nil {
		a.warn(fmt.Sprintf("cannot find the state of worktree %s: %s", w.Name, err))
		return pendingArchive{}
	}
	ws := []worktree.Worktree{w}
	if err := a.assignIDs(st, ws); err != nil {
		a.warn(fmt.Sprintf("cannot find the state of worktree %s: %s", w.Name, err))
		return pendingArchive{}
	}
	return pendingArchive{store: st, w: ws[0], discard: discard}
}

// archive archives the record, if any, or deletes it when p.discard. A
// failure warns and changes no exit code: the worktree is already gone.
func (a *app) archive(p pendingArchive) {
	if p.w.ID == "" || p.w.Main {
		return
	}
	if p.discard {
		if err := p.store.Discard(p.w.ID); err != nil {
			a.warn(fmt.Sprintf("cannot delete the state of worktree %s (%s): %s", p.w.Name, p.store.Dir(p.w.ID), err))
		}
		return
	}
	if _, err := p.store.Archive(p.w.ID); err != nil {
		a.warn(fmt.Sprintf("cannot archive the state of worktree %s (%s): %s", p.w.Name, p.store.Dir(p.w.ID), err))
	}
}

// archiveOrphans archives every record of the repository git runs in at
// gitDir whose id is neither the main worktree's nor one git still knows:
// the records of the worktrees just pruned, and those of worktrees removed
// without wt. Failures warn.
func (a *app) archiveOrphans(ctx context.Context, gitDir string, discard bool) {
	st, err := a.stateStore(ctx, gitDir)
	if err != nil {
		a.warn(fmt.Sprintf("cannot archive the state of pruned worktrees: %s", err))
		return
	}
	ids, err := st.IDs()
	if err != nil || len(ids) == 0 {
		if err != nil {
			a.warn(fmt.Sprintf("cannot archive the state of pruned worktrees: %s", err))
		}
		return
	}
	live, err := git.AdminIDs(st.Common)
	if err != nil {
		a.warn(fmt.Sprintf("cannot archive the state of pruned worktrees: %s", err))
		return
	}
	known := map[string]bool{worktree.MainID: true}
	for _, id := range live {
		known[id] = true
	}
	for _, id := range ids {
		if !known[id] {
			a.archive(pendingArchive{store: st, w: worktree.Worktree{Name: id, ID: id}, discard: discard})
		}
	}
}

// archiveLeftover archives a record found for the id git just gave the
// worktree created at path: one left by an earlier worktree with the same
// id, removed without wt. The new worktree starts without state. It
// returns where the new worktree's record lives, for writeBorn.
func (a *app) archiveLeftover(ctx context.Context, gitDir, path string, discard bool) pendingArchive {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	p := a.recordOf(ctx, gitDir, worktree.Worktree{Name: filepath.Base(path), Path: path}, discard)
	a.archive(p)
	return p
}

// writeBorn writes the record of the worktree wt create just created, as
// archiveLeftover found it, with agent and profile ("" for none). A failure
// warns: the worktree is there.
func (a *app) writeBorn(p pendingArchive, name, agent, profile string) {
	if p.w.ID == "" {
		return
	}
	now := a.now()
	if _, err := p.store.Update(p.w.ID, func(s session.State) (session.State, error) {
		return session.Born(s, now, agent, profile), nil
	}); err != nil {
		a.warn(fmt.Sprintf("cannot record the session of worktree %s: %s", name, err))
	}
}

// recordChange is what a use of a session records besides its last use:
// the agent of --agent and the profile of --profile, "" for none.
type recordChange struct {
	agent   string
	profile string
}

// touch sets the last use of w, of the repository whose common git
// directory st reads, and what change names. A failure warns: using a
// worktree never fails because its record cannot be written.
func (a *app) touch(st session.Store, w worktree.Worktree, change recordChange) {
	if w.ID == "" {
		return
	}
	now := a.now()
	if _, err := st.Update(w.ID, func(s session.State) (session.State, error) {
		s = session.Touch(s, now)
		if change.agent != "" {
			s.Agent = change.agent
		}
		if change.profile != "" {
			s.Profile = change.profile
		}
		return s, nil
	}); err != nil {
		a.warn(fmt.Sprintf("cannot record the use of worktree %s: %s", w.Name, err))
	}
}
