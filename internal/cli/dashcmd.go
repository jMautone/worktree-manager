package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/spf13/cobra"

	"github.com/jMautone/worktree-manager/internal/dash"
	"github.com/jMautone/worktree-manager/internal/launch"
	"github.com/jMautone/worktree-manager/internal/picker"
	"github.com/jMautone/worktree-manager/internal/profile"
	"github.com/jMautone/worktree-manager/internal/session"
	"github.com/jMautone/worktree-manager/internal/shell"
	"github.com/jMautone/worktree-manager/internal/textwidth"
	"github.com/jMautone/worktree-manager/internal/worktree"
)

// How often the dashboard reads again: the records, run files and next
// steps (light), and the worktrees and their state with git (heavy).
// Tests make them short.
var dashLight, dashHeavy = 2 * time.Second, 10 * time.Second

// dashFrame, when not nil, gets every frame the dashboard draws. Tests
// read it, since the terminal only gets what changed.
var dashFrame func(string)

// dashWidth and dashHeight are the size of an output that is not a
// terminal; tests make it wide.
var dashWidth, dashHeight int

const dashLong = `Watch the sessions of the current repository, or of every repository
under the roots with --all-repos, and act on the highlighted one.

wt dash fills the terminal with one row per session: its agent and what it
does (working, waiting, running, stopped), its marker with the loose end
of its agent, the first line of its next step, its last use, and the
changes, base and state of wt list. It reads the records again every 2
seconds and git every 10, without contacting any remote; r reads all of it
at once.

Keys:
  enter       resume the session here: close the dashboard and do what
              'wt resume <session>' does
  l           launch the session in another terminal, chosen from a list,
              as 'wt resume <session> --in <launcher>', without the
              profile's editor; the dashboard stays open
  n           add a note to the session's journal, as 'wt session note'
  x           remove the session's worktree, as 'wt remove', after y;
              never with --force, and not the worktree wt dash runs in
  /           filter the rows, as the picker of wt cd does
  r           read everything again now
  j k ↑ ↓     move; also PgUp, PgDn, Home and End
  q, esc      leave (exit 0); ctrl-c leaves with 130

The hooks of l and x write their output to their logs, as with --json.
With --dry-run, the actions say what they would do and change nothing.

AGENT reads "running" while an agent that wt started runs there, from the
run file that wt keeps next to the record, and "stopped" when that
process is gone without its hooks saying so, as when its terminal closed.

wt dash needs a terminal, and has no --json: see 'wt list --json'.`

type dashFlags struct {
	allRepos, noHooks bool
}

func (a *app) dashCommand() *cobra.Command {
	var f dashFlags
	cmd := &cobra.Command{
		Use:   "dash",
		Short: "Watch and act on every session from one view",
		Long:  dashLong,
		Args:  noArgs,
		RunE: action(func(cmd *cobra.Command, args []string) error {
			if a.json {
				return &Error{Code: ExitUsage, Msg: "wt dash has no JSON output", Hints: []string{"for the sessions as JSON, run 'wt list --json'"}}
			}
			if !a.env.StdinTTY || !a.env.IsTTY {
				return &Error{Code: ExitUsage, Msg: "wt dash needs a terminal: its standard input and output must be one", Hints: []string{"for the sessions as text, run 'wt list --full'"}}
			}
			dir, err := a.workdir()
			if err != nil {
				return err
			}
			return a.dash(cmd.Context(), dir, f)
		}),
	}
	cmd.Flags().BoolVar(&f.allRepos, "all-repos", false, "show the sessions of every repository under the roots")
	cmd.Flags().BoolVar(&f.noHooks, "no-hooks", false, "run no hook in the actions")
	return cmd
}

// dash opens the dashboard over the sessions of dir's repository, or of
// every one, and, when the user chooses one to resume, resumes it.
func (a *app) dash(ctx context.Context, dir string, f dashFlags) error {
	b := &board{a: a, dir: dir, f: f, warns: &warnLines{}}
	b.env = a.env
	b.env.Stdout = refusingWriter{}
	b.env.Stderr = b.warns
	b.env.Chdir = nil

	set, err := b.app(false).pickSet(ctx, dir, f.allRepos)
	if err != nil {
		return err
	}
	b.set, b.states, b.records, b.next = set, map[string]worktree.State{}, map[string]*session.State{}, map[string]string{}
	for i, e := range set.entries {
		b.records[e.w.Path] = set.records[i]
		b.warns.add(set.recWarns[i])
	}
	b.readNext(set)
	if repo, err := a.loadRepository(ctx, dir); err == nil && repo.current != nil {
		b.own = repo.current.Path
	}

	readCtx, stop := context.WithCancel(ctx)
	b.kicks = make(chan struct{}, 1)
	var refresher sync.WaitGroup
	m := dash.New(b.header(), b.rows(), a.color(), b, b.kick)
	res, err := dash.Run(ctx, dash.Options{In: a.env.Stdin, Out: a.env.Stdout, Environ: a.env.Environ, Frame: dashFrame, Width: dashWidth, Height: dashHeight}, m, func(p dash.Program) {
		b.prog = p
		refresher.Add(1)
		go func() {
			defer refresher.Done()
			b.refresh(readCtx)
		}()
	})
	stop()
	refresher.Wait()
	b.actions.Wait()
	b.warns.flush(a)
	if err != nil {
		return err
	}
	switch res.Outcome {
	case dash.Interrupted:
		return &exitStatus{code: ExitInterrupted}
	case dash.Resume:
		e, _, ok := b.entry(res.Key)
		if !ok {
			return nil
		}
		for _, w := range e.cfg.Warnings {
			a.warn(w)
		}
		return a.resumeAt(ctx, b.target(e), resumeFlags{noHooks: f.noHooks})
	}
	return nil
}

// board is what the dashboard shows and what its actions run on.
type board struct {
	a     *app
	dir   string // where wt dash runs (-C included)
	f     dashFlags
	env   Env // of the apps of reads and actions: no stdout, warnings kept
	warns *warnLines
	own   string // the worktree that contains dir, "" for none
	prog  dash.Program
	kicks chan struct{}

	mu      sync.Mutex
	set     *pickSet // the sessions, in the order of wt list
	states  map[string]worktree.State
	records map[string]*session.State
	next    map[string]string // the first line of the next step
	heavy   atomic.Bool       // a heavy read runs
	actions sync.WaitGroup    // the actions that run
}

// app is a run of its own for a read or an action: it writes nothing to
// stdout and keeps its warnings for when the dashboard closes. With json,
// the blocking hooks write to their logs.
func (b *board) app(json bool) *app {
	return &app{env: b.env, git: b.a.git, json: json, dryRun: b.a.dryRun, noColor: b.a.noColor}
}

// kick asks for everything to be read again at once.
func (b *board) kick() {
	select {
	case b.kicks <- struct{}{}:
	default:
	}
}

// refresh reads the sessions again until ctx ends: the light read every
// dashLight, the heavy one every dashHeavy, and both on a kick. The first
// heavy read only reads the state: the worktrees were just listed.
func (b *board) refresh(ctx context.Context) {
	b.mu.Lock()
	set := b.set
	b.mu.Unlock()
	b.heavy.Store(true)
	go func() {
		defer b.heavy.Store(false)
		b.readStates(ctx, set)
	}()
	light, heavy := time.NewTicker(dashLight), time.NewTicker(dashHeavy)
	defer light.Stop()
	defer heavy.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-light.C:
			b.readLight(ctx)
		case <-heavy.C:
			go b.readHeavy(ctx)
		case <-b.kicks:
			b.readLight(ctx)
			go b.readHeavy(ctx)
		}
	}
}

// readLight reads again the records, run files and next steps.
func (b *board) readLight(ctx context.Context) {
	b.mu.Lock()
	set := b.set
	b.mu.Unlock()
	records := make(map[string]*session.State, len(set.jobs))
	for _, j := range set.jobs {
		rec, w := readRecord(j)
		records[j.w.Path] = rec
		b.warns.add(w)
	}
	b.mu.Lock()
	if b.set == set {
		for p, r := range records {
			b.records[p] = r
		}
	}
	b.mu.Unlock()
	b.readNext(set)
	b.send(ctx)
}

// readHeavy lists the worktrees again and reads their state, unless a
// heavy read runs.
func (b *board) readHeavy(ctx context.Context) {
	if !b.heavy.CompareAndSwap(false, true) {
		return
	}
	defer b.heavy.Store(false)
	set, err := b.app(false).pickSet(ctx, b.dir, b.f.allRepos)
	if err != nil {
		if ctx.Err() == nil {
			b.warns.add("cannot read the sessions again: " + oneLine(errorText(err)))
		}
		return
	}
	b.mu.Lock()
	b.set = set
	for i, e := range set.entries {
		b.records[e.w.Path] = set.records[i]
		b.warns.add(set.recWarns[i])
	}
	b.mu.Unlock()
	b.readNext(set)
	b.send(ctx)
	b.readStates(ctx, set)
}

// readStates reads with git the state of every session of set, and sends
// the rows as each read ends.
func (b *board) readStates(ctx context.Context, set *pickSet) {
	b.app(false).readStatesEach(ctx, set.jobs, false, set.integrated, func(i int, s worktree.State, warning string) {
		if ctx.Err() != nil {
			return // the dashboard closed: a read cut short is no warning
		}
		b.warns.add(warning)
		b.mu.Lock()
		b.states[set.entries[i].w.Path] = s
		b.mu.Unlock()
		b.send(ctx)
	})
}

// readNext reads the first line of the next step of every session of set.
func (b *board) readNext(set *pickSet) {
	next := map[string]string{}
	for _, j := range set.jobs {
		if j.store == nil || j.w.ID == "" {
			continue
		}
		content, ok, err := j.store.ReadContext(j.w.ID)
		if err != nil {
			b.warns.add(fmt.Sprintf("cannot read %s: %v", j.store.ContextPath(j.w.ID), err))
			continue
		}
		if ok {
			next[j.w.Path] = session.FirstLine(session.NextStep(content))
		}
	}
	b.mu.Lock()
	for _, j := range set.jobs {
		b.next[j.w.Path] = next[j.w.Path]
	}
	b.mu.Unlock()
}

// send gives the dashboard every row as it is now.
func (b *board) send(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	b.prog.Send(dash.Snapshot{Rows: b.rows()})
}

// rows are the dashboard's rows: by last use, most recent first, then in
// the order of wt list.
func (b *board) rows() []dash.Row {
	b.mu.Lock()
	defer b.mu.Unlock()
	set := b.set
	perm := orderByUse(len(set.entries), func(i int) time.Time {
		if r := b.records[set.entries[i].w.Path]; r != nil {
			return r.LastUsed
		}
		return time.Time{}
	})
	rows := make([]dash.Row, 0, len(perm))
	for _, i := range perm {
		rows = append(rows, b.row(set.entries[i]))
	}
	return rows
}

// dashColumns are the columns of wt list --full that the dashboard shows,
// in its order; AGENT, NEXT and USED are its own.
var dashColumns = []string{"REPO", "NAME", "AGENT", "MARK", "NEXT", "USED", "CHANGES", "BASE", "STATE"}

// header is the dashboard's header line.
func (b *board) header() []picker.Cell {
	cells := []picker.Cell{{}}
	for _, c := range dashColumns {
		if c == "REPO" && !b.set.allRepos {
			continue
		}
		cells = append(cells, picker.Cell{Text: c, Style: styleBold})
	}
	return cells
}

// row is the dashboard's row of e, with b.mu held.
func (b *board) row(e pickEntry) dash.Row {
	rec := b.records[e.w.Path]
	s := b.states[e.w.Path]
	s.Session = rec
	var repos []string
	if b.set.allRepos {
		repos = []string{e.repoName}
	}
	now := b.a.now()
	lr := listRows([]worktree.Worktree{e.w}, []worktree.State{s}, repos, true, now)
	byName := map[string]cell{}
	for i, h := range lr[0] {
		byName[h.text] = lr[1][i]
	}
	var agent picker.Cell
	used := ""
	if rec != nil {
		agent = dash.AgentCell(dash.Activity(rec.AgentState, rec.Run, rec.Agent))
		used = worktree.Age(now, rec.LastUsed)
	}
	cells := []picker.Cell{{Text: lr[1][0].text, Style: lr[1][0].style}}
	for _, c := range dashColumns {
		switch c {
		case "REPO":
			if b.set.allRepos {
				cells = append(cells, picker.Cell{Text: e.repoName})
			}
		case "AGENT":
			cells = append(cells, agent)
		case "NEXT":
			cells = append(cells, picker.Cell{Text: textwidth.Truncate(b.next[e.w.Path], looseEndColumns)})
		case "USED":
			cells = append(cells, picker.Cell{Text: used, Style: styleDim})
		default:
			cells = append(cells, picker.Cell{Text: byName[c].text, Style: byName[c].style})
		}
	}
	mark := byName["MARK"].text
	status := e.w.Path
	if s.Subject != "" {
		status += "  " + s.Subject
	}
	return dash.Row{
		Key:    e.w.Path,
		Cells:  cells,
		Search: []string{e.repoName, e.w.Name, agent.Text, mark},
		Status: status,
	}
}

// entry is the session with key, and its record, as last read.
func (b *board) entry(key string) (pickEntry, *session.State, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, e := range b.set.entries {
		if e.w.Path == key {
			return e, b.records[key], true
		}
	}
	return pickEntry{}, nil, false
}

// target is where resuming or launching e goes.
func (b *board) target(e pickEntry) cdTarget {
	w := e.w
	return cdTarget{dest: w.Path, cfg: e.cfg, w: &w, repo: e.repo, other: b.set.allRepos && e.repo.current == nil}
}

// title is how messages name e.
func (b *board) title(e pickEntry) string {
	if b.set.allRepos && e.repo.current == nil {
		return e.repoName + ":" + e.w.Name
	}
	return e.w.Name
}

// act runs one action, counted so that wt dash waits for it before it
// exits, and reads everything again once it ends.
func (b *board) act(key string, f func(e pickEntry, rec *session.State) string) string {
	b.actions.Add(1)
	defer b.actions.Done()
	e, rec, ok := b.entry(key)
	if !ok {
		return "the session is no longer there"
	}
	msg := f(e, rec)
	b.kick()
	return msg
}

func (b *board) CanResume(key string) (string, bool) {
	e, _, ok := b.entry(key)
	if !ok {
		return "the session is no longer there", false
	}
	if shell.Active(b.env.Getenv) {
		return "", true
	}
	// Without the function, only a session that opens in another terminal
	// can be resumed: planning it says so before anything runs.
	a := b.app(true)
	a.dryRun = true
	if _, err := a.planResumeRun(context.Background(), b.target(e), resumeFlags{noHooks: b.f.noHooks}); err != nil {
		var we *Error
		if errors.As(err, &we) && we.Msg == shellInactiveError().(*Error).Msg {
			return errorText(err), false
		}
	}
	return "", true
}

func (b *board) Terminals(key string) ([]string, int, string) {
	e, rec, ok := b.entry(key)
	if !ok {
		return nil, 0, "the session is no longer there"
	}
	ls := launch.FromConfig(e.cfg)
	var names []string
	for _, n := range e.cfg.Entries(launch.Table) {
		if ls[n].Terminal() {
			names = append(names, n)
		}
	}
	if len(names) == 0 {
		return nil, 0, "no terminal launcher is defined · define one under [launchers]; see 'wt config --help'"
	}
	preferred := 0
	ps := b.a.profilesOf(e.cfg)
	recorded := ""
	if rec != nil {
		recorded = rec.Profile
	}
	if p, _ := profile.OfSession(ps.ps, recorded, ps.def, ""); p != nil {
		for i, n := range names {
			if n == p.Terminal {
				preferred = i
			}
		}
	}
	return names, preferred, ""
}

func (b *board) Launch(key, launcher string) string {
	return b.act(key, func(e pickEntry, _ *session.State) string {
		a := b.app(true)
		f := resumeFlags{noHooks: b.f.noHooks, launchFlags: launchFlags{in: launcher, noEditor: true}}
		ctx := context.Background()
		run, err := a.planResumeRun(ctx, b.target(e), f)
		if err != nil {
			return errorText(err)
		}
		title := launchOf(run.launches, "").Title
		if a.dryRun {
			return fmt.Sprintf("would launch %s in %s", title, launcher)
		}
		if _, err := a.resumeRun(ctx, run, f, nil, nil); err != nil {
			return errorText(err)
		}
		return fmt.Sprintf("launched %s in %s", title, launcher)
	})
}

func (b *board) Note(key, text string) string {
	return b.act(key, func(e pickEntry, _ *session.State) string {
		a := b.app(true)
		if _, err := a.noteOp(context.Background(), e.w.Path, "@", text, a.dryRun); err != nil {
			return errorText(err)
		}
		if a.dryRun {
			return "would note " + b.title(e)
		}
		return "noted " + b.title(e)
	})
}

// removal plans the removal of e, as wt remove plans it, without moving
// any shell.
func (b *board) removal(a *app, e pickEntry) (worktree.RemovePlan, worktree.Worktree, error) {
	w := e.w
	res := resolved{Path: w.Path, Worktree: &w, Repo: e.repo, GitDir: mainWorktree(e.repo).Path, Other: e.repo.current == nil}
	return a.planRemoveOf(context.Background(), res, e.cfg, removeFlags{stay: true, noHooks: b.f.noHooks})
}

func (b *board) PlanClose(key string) (string, bool) {
	e, rec, ok := b.entry(key)
	if !ok {
		return "the session is no longer there", false
	}
	if b.own != "" && samePath(b.own, e.w.Path) {
		return fmt.Sprintf("wt dash runs inside worktree %s · remove it with 'wt remove @' once you leave wt dash", e.w.Name), false
	}
	a := b.app(true)
	a.dryRun = true
	plan, _, err := b.removal(a, e)
	if err != nil {
		return errorText(err), false
	}
	q := closeQuestion(b.title(e), plan)
	if rec != nil && rec.Run != nil && rec.Run.Alive {
		q += " an agent is running there"
	}
	return q + " [y/N]", true
}

// closeQuestion is what x asks before it removes name as plan says.
func closeQuestion(name string, plan worktree.RemovePlan) string {
	switch {
	case plan.Branch == "":
		return fmt.Sprintf("remove %s?", name)
	case plan.DeleteBranch:
		return fmt.Sprintf("remove %s and delete its merged branch %s?", name, plan.Branch)
	}
	return fmt.Sprintf("remove %s and keep its branch %s?", name, plan.Branch)
}

func (b *board) Close(key string) string {
	return b.act(key, func(e pickEntry, _ *session.State) string {
		a := b.app(true)
		plan, main, err := b.removal(a, e)
		if err != nil {
			return errorText(err)
		}
		if a.dryRun {
			return "would remove " + b.title(e)
		}
		if err := a.remove(context.Background(), plan, main, func(worktree.RemovePlan) error { return nil }); err != nil {
			return errorText(err)
		}
		return "removed " + b.title(e)
	})
}

// errorText is err in one line, as the status line shows it: the message
// and its hints, separated by " · ".
func errorText(err error) string {
	var e *Error
	if !errors.As(err, &e) {
		return oneLine(err.Error())
	}
	parts := []string{oneLine(e.Msg)}
	for _, h := range e.Hints {
		parts = append(parts, oneLine(h))
	}
	return strings.Join(parts, " · ")
}

// warnLines keeps the lines written to it, each once, in the order they
// first came, and writes them to stderr when the dashboard closes.
type warnLines struct {
	mu    sync.Mutex
	buf   bytes.Buffer
	lines []string
	seen  map[string]bool
}

func (w *warnLines) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf.Write(p)
	for {
		line, err := w.buf.ReadString('\n')
		if err != nil {
			// An incomplete line waits for its end.
			rest := line
			w.buf.Reset()
			w.buf.WriteString(rest)
			return len(p), nil
		}
		w.keep(strings.TrimSuffix(line, "\n"))
	}
}

// add keeps the warning msg, "" for none, as wt writes it.
func (w *warnLines) add(msg string) {
	if msg == "" {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.keep("wt: warning: " + msg)
}

func (w *warnLines) keep(line string) {
	if w.seen == nil {
		w.seen = map[string]bool{}
	}
	if line == "" || w.seen[line] {
		return
	}
	w.seen[line] = true
	w.lines = append(w.lines, line)
}

// flush writes the lines kept to a's stderr, unless a writes JSON.
func (w *warnLines) flush(a *app) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.buf.Len() > 0 {
		w.keep(w.buf.String())
		w.buf.Reset()
	}
	for _, l := range w.lines {
		io.WriteString(a.env.Stderr, l+"\n")
	}
}
