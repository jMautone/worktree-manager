package cli

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jMautone/worktree-manager/internal/config"
	"github.com/jMautone/worktree-manager/internal/git"
	"github.com/jMautone/worktree-manager/internal/picker"
	"github.com/jMautone/worktree-manager/internal/session"
	"github.com/jMautone/worktree-manager/internal/worktree"
)

// pickEntry is one row of the picker: a worktree with what wt cd needs to
// go there without resolving it again.
type pickEntry struct {
	w        worktree.Worktree
	repo     *repository
	repoName string // display name; "" with the rows of the current repository
	cfg      *config.Config
}

// pickSet is what the picker shows: its entries and, aligned with them, the
// jobs that read their state and the records read before opening.
type pickSet struct {
	entries    []pickEntry
	jobs       []stateJob
	records    []*session.State
	recWarns   []string // aligned with entries; "" for none
	integrated bool
	allRepos   bool // the rows of wt list --all-repos, with REPO
}

// errNoRepos is the picker's error when there is no repository under the
// roots to pick from.
var errNoRepos = &Error{Code: ExitNotFound, Msg: "no repositories found under the roots", Hints: []string{hintRepos}}

// pickSet reads the rows of the picker of wt cd without a target: those of
// wt list for the repository of dir, or those of wt list --all-repos with
// allRepos or outside a repository with roots configured. It reads
// everything but the state, which the picker reads while it is open.
func (a *app) pickSet(ctx context.Context, dir string, allRepos bool) (*pickSet, error) {
	if !allRepos {
		repo, err := a.loadRepository(ctx, dir)
		var notRepo *git.NotRepoError
		switch {
		case errors.As(err, &notRepo):
			base, err := a.loadConfigQuiet("")
			if err != nil {
				return nil, err
			}
			if len(reposRoot(base)) == 0 {
				e := gitError(notRepo).(*Error)
				e.Hints = append(e.Hints, hintSetRoots)
				return nil, e
			}
			allRepos = true
		case err != nil:
			return nil, gitError(err)
		default:
			cfg, err := a.loadConfigQuiet(repo.root())
			if err != nil {
				return nil, err
			}
			set := &pickSet{}
			for _, w := range repo.worktrees {
				set.entries = append(set.entries, pickEntry{w: w, repo: repo, cfg: cfg})
			}
			return a.prepare(ctx, set, []listRepo{{dir: dir, cfg: cfg, worktrees: repo.worktrees}})
		}
	}

	scanned, names, err := a.workspaceWorktrees(ctx, dir)
	if err != nil {
		return nil, err
	}
	set := &pickSet{allRepos: true}
	var repos []listRepo
	for i, sc := range scanned {
		if sc.Err != nil {
			continue
		}
		r := newRepository(sc.Worktrees)
		root := otherRoot(r)
		if r.current != nil {
			root = r.root()
		}
		cfg, err := a.loadConfigQuiet(root)
		if err != nil {
			return nil, err
		}
		repos = append(repos, listRepo{dir: sc.Repo.Path, cfg: cfg, worktrees: sc.Worktrees, name: names.names[i]})
		for _, w := range sc.Worktrees {
			set.entries = append(set.entries, pickEntry{w: w, repo: r, repoName: names.names[i], cfg: cfg})
		}
	}
	if len(set.entries) == 0 {
		return nil, errNoRepos
	}
	return a.prepare(ctx, set, repos)
}

// prepare reads the base of each repository and the records of every
// worktree, and readies the jobs that read the state.
func (a *app) prepare(ctx context.Context, set *pickSet, repos []listRepo) (*pickSet, error) {
	jobs, integrated, err := a.stateJobs(ctx, repos)
	if err != nil {
		return nil, err
	}
	if len(jobs) != len(set.entries) {
		// stateJobs skips a repository without a main worktree, which git
		// never lists; keep the rows and the jobs aligned all the same.
		return nil, &Error{Code: ExitError, Msg: "cannot read the worktrees to pick from"}
	}
	set.jobs, set.integrated = jobs, integrated
	set.records = make([]*session.State, len(jobs))
	set.recWarns = make([]string, len(jobs))
	for i, j := range jobs {
		set.records[i], set.recWarns[i] = readRecord(j)
	}
	return set, nil
}

// pickerRow is the picker's row of entry e with state s: the cells of its
// wt list row but HEAD and PATH, the texts the filter looks in, and the
// path and HEAD subject for the status line.
func (set *pickSet) pickerRow(e pickEntry, s worktree.State, a *app) picker.Row {
	var repos []string
	if set.allRepos {
		repos = []string{e.repoName}
	}
	rows := listRows([]worktree.Worktree{e.w}, []worktree.State{s}, repos, false, a.now())
	r := picker.Row{Cells: pickerCells(rows[0], rows[1])}
	mark := ""
	if s.Session != nil && s.Session.Marker != nil {
		mark = s.Session.Marker.Text
	}
	r.Search = []string{e.repoName, e.w.Name, e.w.Branch, mark}
	r.Status = e.w.Path
	if s.Subject != "" {
		r.Status += "  " + s.Subject
	}
	return r
}

// pickerHeader is the header line of the picker.
func (set *pickSet) pickerHeader() []picker.Cell {
	var repos []string
	if set.allRepos {
		repos = []string{""}
	}
	rows := listRows(nil, nil, repos, false, time.Time{})
	return pickerCells(rows[0], rows[0])
}

// pickerCells converts row, a row of wt list's table whose header is
// header, to picker cells, leaving out HEAD and PATH.
func pickerCells(header, row []cell) []picker.Cell {
	var out []picker.Cell
	for i, c := range row {
		if h := header[i].text; h == "HEAD" || h == "PATH" {
			continue
		}
		out = append(out, picker.Cell{Text: c.text, Style: c.style})
	}
	return out
}

// pick opens the picker over set and returns the chosen entry, or ok false
// when the user cancelled. The state of every worktree is read while the
// picker is open; reading stops when it closes. The warnings of the reads
// and of the records are written once it is closed, in the order of the
// rows.
func (a *app) pick(ctx context.Context, set *pickSet) (pickEntry, bool, error) {
	rows := make([]picker.Row, len(set.entries))
	for i, e := range set.entries {
		rows[i] = set.pickerRow(e, worktree.State{Session: set.records[i]}, a)
	}
	m := picker.New(set.pickerHeader(), rows, a.color())

	readCtx, stop := context.WithCancel(ctx)
	updates := make(chan picker.RowUpdate)
	warnings := make([]string, len(set.entries))
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer close(updates)
		a.readStatesEach(readCtx, set.jobs, false, set.integrated, func(i int, s worktree.State, warning string) {
			if readCtx.Err() != nil {
				return // the picker closed: a read cut short is no warning
			}
			warnings[i] = warning
			s.Session = set.records[i]
			select {
			case updates <- picker.RowUpdate{Index: i, Row: set.pickerRow(set.entries[i], s, a)}:
			case <-readCtx.Done():
			}
		})
	}()

	index, ok, err := picker.Run(ctx, picker.Options{In: a.env.Stdin, Out: a.env.Stdout, Environ: a.env.Environ}, m, updates)
	stop()
	wg.Wait()
	for i := range set.entries {
		for _, w := range []string{warnings[i], set.recWarns[i]} {
			if w != "" {
				a.warn(w)
			}
		}
	}
	if err != nil {
		return pickEntry{}, false, err
	}
	if !ok {
		return pickEntry{}, false, nil
	}
	return set.entries[index], true, nil
}
