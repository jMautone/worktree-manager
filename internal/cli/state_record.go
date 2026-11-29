package cli

import (
	"context"
	"errors"
	"fmt"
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
