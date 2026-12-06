package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"

	"github.com/spf13/cobra"

	"github.com/jMautone/worktree-manager/internal/config"
	"github.com/jMautone/worktree-manager/internal/git"
	"github.com/jMautone/worktree-manager/internal/statusline"
	"github.com/jMautone/worktree-manager/internal/template"
	"github.com/jMautone/worktree-manager/internal/worktree"
)

const statuslineLong = `Print one line with the state of the current worktree, for a shell
prompt or an agent's status line. It never fetches, never writes a
warning and never colors the line.

Without --format, the line is the branch, the marker of "wt mark", the
uncommitted changes, the commits ahead (↑) and behind (↓) the base and
(⇡ ⇣) the upstream, and the state, as "wt list" shows them, leaving out
what is empty and the base and upstream when they are even (=):

  feat 🤖 refactor +1 ~2 ↑3 ↓1 ⇡1

--format takes a template, with the filters of worktree_path (sanitize,
lower) and these variables:

  {repo} {name} {branch} {head} {path}
  {marker} {loose_end} {var.<key>}
  {changes} {base} {base_counts} {upstream} {upstream_counts}
  {age} {state} {subject}

{loose_end} is the phrase of what an agent's session left open, next to
its marker (see "wt agent --help"); the line without --format leaves it
out. {base_counts} and {upstream_counts} are the BASE and UPSTREAM columns of
"wt list", = included. After rendering, repeated spaces become one and
the spaces at both ends go, so an empty variable leaves no gap.

The git reads run in parallel within --timeout (500ms by default). What
is not read in time is left out, and the line ends with …. Outside a
repository the line is empty and the exit code is 0.

Prompts and status lines can call git-wt statusline directly: it does
not need the shell function.`

func (a *app) statuslineCommand() *cobra.Command {
	var format, timeout string
	cmd := &cobra.Command{
		Use:   "statusline",
		Short: "Print the state of the current worktree in one line",
		Long:  statuslineLong,
		Args:  noArgs,
		RunE: action(func(cmd *cobra.Command, args []string) error {
			budget, err := statusline.ParseTimeout(timeout)
			if err != nil {
				return &Error{Code: ExitUsage, Msg: fmt.Sprintf("invalid --timeout %q: want %s", timeout, err)}
			}
			var tpl *template.Template
			if cmd.Flags().Changed("format") {
				if tpl, err = template.ParseVars(format, statusline.Vars); err != nil {
					return &Error{Code: ExitUsage, Msg: "invalid --format: " + err.Error()}
				}
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), budget)
			defer cancel()
			return a.statusline(ctx, tpl)
		}),
	}
	cmd.Flags().StringVar(&format, "format", "", "the line as a `template` (see the variables above)")
	cmd.Flags().StringVar(&timeout, "timeout", statusline.DefaultTimeout.String(), "the time `budget`, such as 500ms or 2s")
	return cmd
}

// statuslineJSON is the wt.statusline.v1 document.
type statuslineJSON struct {
	Schema   string        `json:"schema"`
	Line     string        `json:"line"`
	Complete bool          `json:"complete"`
	Worktree *worktreeJSON `json:"worktree"`
}

// statusline reads the current worktree within ctx's deadline and prints
// its line. What wt writes as warnings is discarded while it reads: the
// line never warns (D5).
func (a *app) statusline(ctx context.Context, tpl *template.Template) error {
	stderr := a.env.Stderr
	a.env.Stderr = io.Discard
	w, s, partial, err := a.readStatusline(ctx)
	a.env.Stderr = stderr
	if err != nil {
		return err
	}

	line := ""
	if w != nil || partial {
		var p statusline.Parts
		if w != nil {
			p = a.statuslineParts(*w.wt, w.main, s)
		}
		if tpl != nil {
			line = statusline.Clean(tpl.Render(statusline.Values(p)))
		} else {
			line = statusline.Default(p)
		}
		line = statusline.Finish(line, partial)
	}

	if a.json {
		doc := statuslineJSON{Schema: "wt.statusline.v1", Line: line, Complete: !partial}
		if w != nil {
			j := toWorktreeJSON(*w.wt, s, false)
			doc.Worktree = &j
		}
		return a.writeJSON(doc)
	}
	_, err = fmt.Fprintln(a.env.Stdout, line)
	return err
}

// currentWorktree is the worktree the line describes, and its repository's
// main worktree, nil when it has none.
type currentWorktree struct {
	wt   *worktree.Worktree
	main *worktree.Worktree
}

// readStatusline reads the current worktree and its state. It returns no
// worktree outside a repository, or when git cannot list the worktrees
// for another reason than a missing git. partial says that the deadline
// ended a read: what it would have filled is left zero.
func (a *app) readStatusline(ctx context.Context) (*currentWorktree, worktree.State, bool, error) {
	var none worktree.State
	dir, err := a.workdir()
	if err != nil {
		return nil, none, false, err
	}
	repo, err := a.loadRepository(ctx, dir)
	switch {
	case errors.Is(err, git.ErrNotInstalled):
		return nil, none, false, gitError(err)
	case err != nil && ctx.Err() != nil:
		// The budget ran out before git listed the worktrees.
		if _, err := a.loadConfigQuiet(""); err != nil {
			return nil, none, false, err
		}
		return nil, none, true, nil
	case err != nil || repo.current == nil:
		// The configuration is still checked, as by every command.
		if _, err := a.loadConfigQuiet(""); err != nil {
			return nil, none, false, err
		}
		return nil, none, false, nil
	}
	cfg, err := a.loadConfigQuiet(repo.root())
	if err != nil {
		return nil, none, false, err
	}

	cur := &currentWorktree{wt: repo.current, main: repo.main()}
	w := *repo.current
	j := stateJob{dir: dir, w: w}
	var reads []func(context.Context, *worktree.State) error
	if !w.Bare && w.Head != "" {
		if !w.Prunable {
			reads = append(reads,
				func(ctx context.Context, s *worktree.State) error { return a.readChanges(ctx, j, s) },
				func(ctx context.Context, s *worktree.State) error { return a.readOperation(ctx, j, s) })
		}
		reads = append(reads, func(ctx context.Context, s *worktree.State) error { return a.readCommit(ctx, j, s) })
		if cur.main != nil {
			main := *cur.main
			reads = append(reads, func(ctx context.Context, s *worktree.State) error {
				return a.readStatuslineBase(ctx, j, cfg, main, s)
			})
		}
	}
	reads = append(reads, func(ctx context.Context, s *worktree.State) error {
		return a.readStatuslineRecord(ctx, dir, repo.worktrees, s)
	})
	s, partial := readParallel(ctx, reads)
	return cur, s, partial, nil
}

// readStatuslineBase reads the base and the comparison with it. It asks
// git's version at the same time, for integrated branches, without the
// warning of canTellIntegrated.
func (a *app) readStatuslineBase(ctx context.Context, j stateJob, cfg *config.Config, main worktree.Worktree, s *worktree.State) error {
	integrated := make(chan bool, 1)
	go func() {
		v, err := a.gitVersion.Get(ctx, a.git, j.dir)
		integrated <- err == nil && v.AtLeast(2, 38)
	}()
	b, err := a.readBase(ctx, j.dir, cfg, main)
	ok := <-integrated
	if err != nil {
		return err
	}
	j.base = b
	return a.readBaseState(ctx, j, ok, s)
}

// readStatuslineRecord reads the record of the current worktree of ws, on
// a copy of ws: assignIDs fills the ids.
func (a *app) readStatuslineRecord(ctx context.Context, dir string, ws []worktree.Worktree, s *worktree.State) error {
	st, err := a.stateStore(ctx, dir)
	if err != nil {
		return err
	}
	ws = slices.Clone(ws)
	if err := a.assignIDs(st, ws); err != nil {
		return err
	}
	i := slices.IndexFunc(ws, func(w worktree.Worktree) bool { return w.Current })
	rec, err := loadState(st, ws[i])
	if err != nil {
		return err
	}
	s.Session = &rec
	return nil
}

// readParallel runs every read at once, each on its own state, and merges
// into one state those that end without error before ctx does. It returns
// when every read has ended, or as soon as ctx ends, once the reads still
// running have returned (ending ctx kills their git). partial says that
// ctx ended before every read did.
func readParallel(ctx context.Context, reads []func(context.Context, *worktree.State) error) (worktree.State, bool) {
	var (
		mu     sync.Mutex
		merged worktree.State
		ended  int  // reads that ended before ctx did, with or without error
		closed bool // ctx ended: later results are dropped
		wg     sync.WaitGroup
	)
	done := make(chan struct{})
	for _, read := range reads {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var s worktree.State
			err := read(ctx, &s)
			mu.Lock()
			defer mu.Unlock()
			if closed || ctx.Err() != nil {
				return
			}
			ended++
			if err == nil {
				mergeState(&merged, s)
			}
		}()
	}
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-ctx.Done():
		mu.Lock()
		closed = true
		mu.Unlock()
		<-done
	}
	mu.Lock()
	defer mu.Unlock()
	return merged, ended < len(reads)
}

// mergeState copies into dst what src has: the reads fill disjoint fields.
func mergeState(dst *worktree.State, src worktree.State) {
	if src.Changes != nil {
		dst.Changes = src.Changes
	}
	if src.Upstream != nil {
		dst.Upstream = src.Upstream
	}
	if src.Operation != "" {
		dst.Operation = src.Operation
	}
	if !src.CommitTime.IsZero() {
		dst.CommitTime, dst.Subject = src.CommitTime, src.Subject
	}
	if src.BaseCounts != nil {
		dst.Base, dst.BaseCounts, dst.Integration = src.Base, src.BaseCounts, src.Integration
	}
	if src.Session != nil {
		dst.Session = src.Session
	}
}

// statuslineParts turns the worktree and its state into the texts of the
// line, those of wt list without their styles.
func (a *app) statuslineParts(w worktree.Worktree, main *worktree.Worktree, s worktree.State) statusline.Parts {
	vars := worktree.HookVars(w, w, "", a.env.GOOS)
	if main != nil {
		vars = worktree.HookVars(*main, w, "", a.env.GOOS)
	}
	p := statusline.Parts{
		Repo:           vars["repo"],
		Name:           w.Name,
		Branch:         vars["branch"],
		BranchColumn:   w.Branch,
		Path:           w.Path,
		Changes:        worktree.ChangesText(s.Changes),
		Base:           s.Base,
		BaseCounts:     worktree.BaseText(s.BaseCounts),
		UpstreamCounts: worktree.UpstreamText(s.Upstream),
		Age:            worktree.Age(a.now(), s.CommitTime),
		State:          strings.Join(worktree.StateWords(w, s), ","),
		Subject:        s.Subject,
	}
	switch {
	case w.Bare:
		p.BranchColumn = "(bare)"
	case w.Detached:
		p.BranchColumn = "(detached)"
	}
	if w.Head != "" {
		p.Head = w.Head[:min(7, len(w.Head))]
	}
	if s.Upstream != nil {
		p.Upstream = s.Upstream.Name
	}
	if s.Session != nil {
		p.Vars = s.Session.Vars
		if l, ok := s.Session.ShownLooseEnd(); ok {
			p.LooseEnd = l.Text
		}
		if m := s.Session.Marker; m != nil {
			p.Marker = m.Text
		}
	}
	return p
}
