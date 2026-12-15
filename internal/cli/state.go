package cli

import (
	"context"
	"fmt"
	"runtime"
	"sync"

	"github.com/jMautone/worktree-manager/internal/git"
	"github.com/jMautone/worktree-manager/internal/session"
	"github.com/jMautone/worktree-manager/internal/worktree"
)

// stateJob is one worktree whose state wt list reads: dir is a directory of
// its repository, where git reads what does not need the worktree's own
// directory, and base is its repository's base.
type stateJob struct {
	dir  string
	w    worktree.Worktree
	base base
	// store holds the worktree's record; nil reads no record.
	store *session.Store
	// profiles show the session's profile and its agent; nil shows the
	// record's.
	profiles *profileSet
}

// stateReads is how many worktrees have their state read at once, across
// every repository of the run.
func stateReads() int { return min(8, runtime.NumCPU()) }

// readStates reads the state of every job, several at once, and returns the
// states in the order of jobs and the warnings in the same order, so that
// the output does not depend on which read ends first. integrated says
// whether git can tell integrated branches.
func (a *app) readStates(ctx context.Context, jobs []stateJob, full, integrated bool) ([]worktree.State, []string) {
	states := make([]worktree.State, len(jobs))
	warnings := make([]string, len(jobs))
	a.readStatesEach(ctx, jobs, full, integrated, func(i int, s worktree.State, warning string) {
		states[i], warnings[i] = s, warning
	})
	var out []string
	for i, j := range jobs {
		rec, recWarning := readRecord(j)
		states[i].Session = rec
		for _, w := range []string{warnings[i], recWarning} {
			if w != "" {
				out = append(out, w)
			}
		}
	}
	return states, out
}

// readStatesEach reads what git says of every job, several at once, and
// calls done with each job's index, state and warning ("" for none) as
// that read ends, from the goroutine that read it. It returns when every
// read has ended. The states have no Session: see readRecord.
func (a *app) readStatesEach(ctx context.Context, jobs []stateJob, full, integrated bool, done func(i int, s worktree.State, warning string)) {
	sem := make(chan struct{}, stateReads())
	var wg sync.WaitGroup
	for i, j := range jobs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			s, err := a.readState(ctx, j, full, integrated)
			warning := ""
			if err != nil {
				warning = fmt.Sprintf("cannot read the state of worktree %s: %s", j.w.Name, oneLine(gitMessage(err)))
				s = worktree.State{}
			}
			done(i, s, warning)
		}()
	}
	wg.Wait()
}

// readRecord reads the record of a job's worktree: nil and no warning when
// the job reads no record, nil and a warning when it is unreadable. It is
// a few small files and no git, so the picker reads it before it opens.
func readRecord(j stateJob) (*session.State, string) {
	if j.store == nil {
		return nil, ""
	}
	rec, err := loadState(*j.store, j.w)
	if err != nil {
		return nil, recordWarning(j.w, err)
	}
	withRun(*j.store, j.w, &rec)
	if j.profiles != nil {
		rec = j.profiles.effective(rec)
	}
	return &rec, ""
}

// readState reads the state of one worktree. A prunable worktree has no
// directory: what needs one (its changes, its upstream as git status
// reports it, an operation in progress) is left out, and the rest is read
// from the repository with the HEAD git worktree list reported. Each part
// is one of the functions below, which wt statusline runs in parallel.
func (a *app) readState(ctx context.Context, j stateJob, full, integrated bool) (worktree.State, error) {
	var s worktree.State
	w := j.w
	if w.Bare || w.Head == "" {
		return s, nil
	}
	if !w.Prunable {
		if err := a.readChanges(ctx, j, &s); err != nil {
			return worktree.State{}, err
		}
		if err := a.readOperation(ctx, j, &s); err != nil {
			return worktree.State{}, err
		}
	}
	if err := a.readCommit(ctx, j, &s); err != nil {
		return worktree.State{}, err
	}
	if err := a.readBaseState(ctx, j, integrated, &s); err != nil {
		return worktree.State{}, err
	}
	if full && j.base.commit != "" {
		added, deleted, err := git.DiffStat(ctx, a.git, j.dir, j.base.commit, w.Head)
		if err != nil {
			return worktree.State{}, err
		}
		s.Diff = &worktree.Diff{Added: added, Deleted: deleted}
	}
	return s, nil
}

// readChanges fills the changes and the upstream, from git status in the
// worktree's own directory. It needs that directory.
func (a *app) readChanges(ctx context.Context, j stateJob, s *worktree.State) error {
	st, err := git.StatusV2(ctx, a.git, j.w.Path)
	if err != nil {
		return err
	}
	s.Changes = &worktree.Changes{Staged: st.Staged, Modified: st.Modified, Untracked: st.Untracked, Conflicted: st.Conflicted}
	if j.w.Branch != "" && st.Upstream != "" {
		s.Upstream = &worktree.Upstream{Name: st.Upstream, Gone: !st.HasAB}
		if st.HasAB {
			s.Upstream.Counts = worktree.Counts{Ahead: st.Ahead, Behind: st.Behind}
		}
	}
	return nil
}

// readOperation fills the operation stopped in the worktree. It needs the
// worktree's directory.
func (a *app) readOperation(ctx context.Context, j stateJob, s *worktree.State) error {
	op, err := git.InProgress(ctx, a.git, j.w.Path)
	if err != nil {
		return err
	}
	s.Operation = op
	return nil
}

// readCommit fills the time and subject of the HEAD commit.
func (a *app) readCommit(ctx context.Context, j stateJob, s *worktree.State) error {
	when, subject, err := git.LastCommit(ctx, a.git, j.dir, j.w.Head)
	if err != nil {
		return err
	}
	s.CommitTime, s.Subject = when, subject
	return nil
}

// readBaseState fills the comparison with the base, and whether the branch
// is merged or integrated into it; nothing when there is no base to use.
// integrated says whether git can tell integrated branches.
func (a *app) readBaseState(ctx context.Context, j stateJob, integrated bool, s *worktree.State) error {
	w := j.w
	if j.base.commit == "" {
		return nil
	}
	ahead, behind, err := git.AheadBehind(ctx, a.git, j.dir, w.Head, j.base.commit)
	if err != nil {
		return err
	}
	var integration worktree.Integration
	if !w.Main && w.Branch != "" {
		// A branch at the base's own commit is neither: it may be one
		// just created. Its BASE column, =, already says it.
		switch {
		case ahead == 0 && behind > 0:
			integration = worktree.CommitsMerged
		case ahead == 0:
		case integrated:
			ok, err := git.Integrated(ctx, a.git, j.dir, j.base.commit, w.Head)
			if err != nil {
				return err
			}
			if ok {
				integration = worktree.ContentIntegrated
			}
		}
	}
	s.Base, s.BaseCounts, s.Integration = j.base.name, &worktree.Counts{Ahead: ahead, Behind: behind}, integration
	return nil
}
