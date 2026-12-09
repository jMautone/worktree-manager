package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/jMautone/worktree-manager/internal/config"
	"github.com/jMautone/worktree-manager/internal/git"
	"github.com/jMautone/worktree-manager/internal/session"
	"github.com/jMautone/worktree-manager/internal/textwidth"
	"github.com/jMautone/worktree-manager/internal/worktree"
)

const listLong = `List every worktree of the repository that contains the working directory,
with its state.

The first column marks the current worktree with @ and the main one with ^.
The state columns compare against the references already in the repository:
wt list never fetches.

  MARK      the worktree's marker, set with "wt mark"
  CHANGES   uncommitted files: +staged ~modified ?untracked !conflicted
  BASE      commits ahead (↑) and behind (↓) the base: default_base, or
            the default branch; = when even
  UPSTREAM  the same against the branch's upstream (⇡ ⇣), or gone when
            the upstream no longer exists
  AGE       how long ago the HEAD commit was made
  STATE     locked, prunable, an operation stopped (rebasing, merging,
            cherry-picking, reverting), and merged (its commits are in
            the base) or integrated (its changes are, as after a squash
            merge), which wt remove also takes as merged

--full adds DIFF, the lines the branch adds and deletes compared with the
base, and SUBJECT, the subject of the HEAD commit, and puts after a
marker of ⏸️, 💬 or ✂️ left by an agent the phrase it found, cut to 40
columns (see "wt agent --help"). The variables of "wt var" are in --json
only, and so is run: the agent that wt started there, from the run file
kept next to the record, with its pid, when it started and whether that
process is still alive (see "wt dash --help").

--all-repos lists, from anywhere, the worktrees of every repository under
the roots in repos_root (as in "wt repos"), with the REPO column naming
each one's repository as "wt cd <repo>:<name>" takes it. A repository
that git cannot read is left out with a warning.`

func (a *app) listCommand() *cobra.Command {
	var allRepos, full bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List the worktrees of the current repository",
		Long:  listLong,
		Args:  noArgs,
		RunE: action(func(cmd *cobra.Command, args []string) error {
			dir, err := a.workdir()
			if err != nil {
				return err
			}
			res, err := a.listOp(cmd.Context(), dir, allRepos, full)
			if err != nil {
				return err
			}
			if a.json {
				return a.writeJSON(res.document())
			}
			if res.all && len(res.worktrees) == 0 {
				return nil
			}
			return a.writeTable(listRows(res.worktrees, res.states, res.repoNames, full, a.now()))
		}),
	}
	cmd.Flags().BoolVar(&allRepos, "all-repos", false, "list the worktrees of every repository under the roots")
	cmd.Flags().BoolVar(&full, "full", false, "add the DIFF and SUBJECT columns")
	return cmd
}

// listResult is what wt list read: the worktrees, the state of each, in
// their order, and, with --all-repos, the name of each one's repository
// and every repository scanned, the unreadable ones included.
type listResult struct {
	full      bool
	all       bool
	worktrees []worktree.Worktree
	states    []worktree.State
	repoNames []string        // nil without --all-repos
	scanned   []repoWorktrees // with --all-repos
}

// document is the wt.list.v1 document of the result.
func (r listResult) document() any {
	if r.all {
		return listAllDocument(r.scanned, r.states, r.full)
	}
	return listDocument(r.worktrees, r.states, r.full)
}

// listOp reads the worktrees of the repository of dir and their state or,
// with allRepos, those of every repository under the roots; full adds the
// diff and the subject.
func (a *app) listOp(ctx context.Context, dir string, allRepos, full bool) (listResult, error) {
	if allRepos {
		return a.listAll(ctx, dir, full)
	}
	repo, err := a.loadRepository(ctx, dir)
	var notRepo *git.NotRepoError
	if errors.As(err, &notRepo) {
		e := gitError(err).(*Error)
		if base, err := a.loadConfigQuiet(""); err == nil && len(reposRoot(base)) > 0 {
			e.Hints = append(e.Hints, hintListAll)
		}
		return listResult{}, e
	}
	if err != nil {
		return listResult{}, gitError(err)
	}
	cfg, err := a.loadConfig(repo.root())
	if err != nil {
		return listResult{}, err
	}
	states, err := a.listStates(ctx, []listRepo{{dir: dir, cfg: cfg, worktrees: repo.worktrees}}, full)
	if err != nil {
		return listResult{}, err
	}
	return listResult{full: full, worktrees: repo.worktrees, states: states}, nil
}

// listAll is listOp with --all-repos: the worktrees of every repository
// under the roots, which need no current repository.
func (a *app) listAll(ctx context.Context, dir string, full bool) (listResult, error) {
	scanned, names, err := a.workspaceWorktrees(ctx, dir)
	if err != nil {
		return listResult{}, err
	}
	var repos []listRepo
	for i, sc := range scanned {
		if sc.Err != nil {
			continue
		}
		r := &repository{worktrees: sc.Worktrees}
		cfg, err := a.loadConfigQuiet(otherRoot(r))
		if err != nil {
			return listResult{}, err
		}
		repos = append(repos, listRepo{dir: sc.Repo.Path, cfg: cfg, worktrees: sc.Worktrees, name: names.names[i]})
	}
	states, err := a.listStates(ctx, repos, full)
	if err != nil {
		return listResult{}, err
	}
	res := listResult{full: full, all: true, states: states, scanned: scanned, repoNames: []string{}}
	for _, r := range repos {
		for _, w := range r.worktrees {
			res.worktrees = append(res.worktrees, w)
			res.repoNames = append(res.repoNames, r.name)
		}
	}
	return res, nil
}

// listRepo is one repository whose worktrees wt list shows: a directory of
// it, its configuration (for its base) and its display name.
type listRepo struct {
	dir       string
	cfg       *config.Config
	worktrees []worktree.Worktree
	name      string
}

// listStates reads the state of the worktrees of repos, in their order
// (see stateJobs), every worktree at once.
func (a *app) listStates(ctx context.Context, repos []listRepo, full bool) ([]worktree.State, error) {
	jobs, integrated, err := a.stateJobs(ctx, repos)
	if err != nil {
		return nil, err
	}
	states, warnings := a.readStates(ctx, jobs, full, integrated)
	for _, w := range warnings {
		a.warn(w)
	}
	return states, nil
}

// stateJobs prepares the reading of the state of the worktrees of repos,
// in their order: it reads the base of each repository, warning once per
// repository when there is none to use, and where each one keeps its
// records. integrated says whether git can tell integrated branches.
func (a *app) stateJobs(ctx context.Context, repos []listRepo) (jobs []stateJob, integrated bool, err error) {
	for _, r := range repos {
		rr := &repository{worktrees: r.worktrees}
		main := rr.main()
		if main == nil {
			continue
		}
		b, err := a.readBase(ctx, r.dir, r.cfg, *main)
		if err != nil {
			return nil, false, err
		}
		if b.why != "" {
			if r.name != "" {
				a.warn(fmt.Sprintf("cannot compare the worktrees of %s with the base: %s", r.name, b.why))
			} else {
				a.warn("cannot compare with the base: " + b.why)
			}
		}
		var store *session.Store
		if st, err := a.stateStore(ctx, r.dir); err == nil {
			if err := a.assignIDs(st, r.worktrees); err == nil {
				store = &st
			} else {
				a.warn(fmt.Sprintf("cannot read the markers of %s: %s", r.dir, err))
			}
		} else {
			a.warn(fmt.Sprintf("cannot read the markers of %s: %s", r.dir, oneLine(gitMessage(err))))
		}
		for _, w := range r.worktrees {
			profiles := a.profilesOf(r.cfg)
			jobs = append(jobs, stateJob{dir: r.dir, w: w, base: b, store: store, profiles: &profiles})
		}
	}
	integrated = len(jobs) > 0 && a.canTellIntegrated(ctx, repos[0].dir)
	return jobs, integrated, nil
}

// workspaceWorktrees reads the worktrees of every repository under the
// roots, as wt list --all-repos lists them, with the repository of dir
// marking its current worktree. It warns about each repository git cannot
// read, which keeps its error in Err. The configuration has no repository
// layer: the roots never come from one.
func (a *app) workspaceWorktrees(ctx context.Context, dir string) ([]repoWorktrees, workspaceNames, error) {
	repo, _ := a.loadRepository(ctx, dir)
	cfg, err := a.loadConfig("")
	if err != nil {
		return nil, workspaceNames{}, err
	}
	if len(reposRoot(cfg)) == 0 {
		return nil, workspaceNames{}, a.noRootsError()
	}
	repos := a.discoverRepos(cfg, a.warn)
	cwdReal := dir
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		cwdReal = real
	}
	scanned, err := a.scanWorktrees(ctx, repos, currentRepo(repo, repos), cwdReal)
	if err != nil {
		return nil, workspaceNames{}, gitError(err)
	}
	names := newWorkspaceNames(repos, a.env.GOOS)
	a.readable(scanned, names, a.warn)
	return scanned, names, nil
}

// writeTable writes rows to stdout as an aligned table.
func (a *app) writeTable(rows [][]cell) error {
	var buf bytes.Buffer
	if err := renderTable(&buf, rows, a.color()); err != nil {
		return err
	}
	_, err := a.env.Stdout.Write(buf.Bytes())
	return err
}

// listRows builds the table of `wt list`: markers, NAME, BRANCH, MARK, CHANGES,
// BASE, UPSTREAM, (DIFF,) HEAD, AGE, STATE, PATH (, SUBJECT). states is
// aligned with ws. With repos, the REPO of each worktree, aligned with ws,
// it is the table of --all-repos, with REPO after the markers. With full it
// has DIFF and SUBJECT.
func listRows(ws []worktree.Worktree, states []worktree.State, repos []string, full bool, now time.Time) [][]cell {
	bold := func(s string) cell { return cell{text: s, style: styleBold} }
	header := []cell{{}}
	if repos != nil {
		header = append(header, bold("REPO"))
	}
	header = append(header, bold("NAME"), bold("BRANCH"), bold("MARK"), bold("CHANGES"), bold("BASE"), bold("UPSTREAM"))
	if full {
		header = append(header, bold("DIFF"))
	}
	header = append(header, bold("HEAD"), bold("AGE"), bold("STATE"), bold("PATH"))
	if full {
		header = append(header, bold("SUBJECT"))
	}
	rows := [][]cell{header}
	for i, w := range ws {
		var s worktree.State
		if i < len(states) {
			s = states[i]
		}
		markers := cell{}
		switch {
		case w.Current && w.Main:
			markers = cell{text: "@^", style: styleCurrent}
		case w.Current:
			markers = cell{text: "@", style: styleCurrent}
		case w.Main:
			markers = cell{text: "^", style: styleMain}
		}

		name := cell{text: w.Name}
		if w.Current {
			name.style = styleBold
		}

		branch := cell{text: w.Branch, style: styleBranch}
		switch {
		case w.Bare:
			branch = cell{text: "(bare)", style: styleDim}
		case w.Detached:
			branch = cell{text: "(detached)", style: styleWarn}
		}

		head := cell{text: "-", style: styleDim}
		if w.Head != "" {
			head.text = w.Head[:min(7, len(w.Head))]
		}

		row := []cell{markers}
		if repos != nil {
			row = append(row, cell{text: repos[i]})
		}
		mark := cell{}
		if s.Session != nil && s.Session.Marker != nil {
			mark.text = s.Session.Marker.Text
			if l, ok := s.Session.ShownLooseEnd(); ok && full {
				mark.text += ` "` + textwidth.Truncate(l.Text, looseEndColumns) + `"`
			}
		}
		row = append(row, name, branch, mark,
			cell{text: worktree.ChangesText(s.Changes), style: styleWarn},
			countsCell(worktree.BaseText(s.BaseCounts), s.BaseCounts),
			upstreamCell(s.Upstream))
		if full {
			row = append(row, cell{text: worktree.DiffText(s.Diff), style: styleDim})
		}
		row = append(row, head, cell{text: worktree.Age(now, s.CommitTime), style: styleDim},
			stateCell(w, s), cell{text: w.Path})
		if full {
			row = append(row, cell{text: s.Subject})
		}
		rows = append(rows, row)
	}
	return rows
}

// looseEndColumns is the most columns of the text of a loose end in the
// MARK column of wt list --full.
const looseEndColumns = 40

// countsCell colors a comparison: green when only ahead, red when only
// behind, yellow when both, plain when even.
func countsCell(text string, c *worktree.Counts) cell {
	switch {
	case c == nil || (c.Ahead == 0 && c.Behind == 0):
		return cell{text: text}
	case c.Behind == 0:
		return cell{text: text, style: styleCurrent}
	case c.Ahead == 0:
		return cell{text: text, style: styleError}
	}
	return cell{text: text, style: styleWarn}
}

func upstreamCell(u *worktree.Upstream) cell {
	text := worktree.UpstreamText(u)
	if u != nil && u.Gone {
		return cell{text: text, style: styleError}
	}
	if u == nil {
		return cell{text: text}
	}
	return countsCell(text, &u.Counts)
}

// stateCell is the STATE column: red when the worktree needs attention
// (prunable, an operation stopped), yellow when locked, dim when it only
// says that the branch is in the base.
func stateCell(w worktree.Worktree, s worktree.State) cell {
	words := worktree.StateWords(w, s)
	style := ""
	switch {
	case w.Prunable || s.Operation != "":
		style = styleError
	case w.Locked:
		style = styleWarn
	case len(words) > 0:
		style = styleDim
	}
	return cell{text: strings.Join(words, ","), style: style}
}

// listJSON is the wt.list.v1 document.
type listJSON struct {
	Schema    string         `json:"schema"`
	Worktrees []worktreeJSON `json:"worktrees"`
}

type worktreeJSON struct {
	Name           string  `json:"name"`
	Path           string  `json:"path"`
	Branch         *string `json:"branch"`
	Head           *string `json:"head"`
	Detached       bool    `json:"detached"`
	Bare           bool    `json:"bare"`
	Main           bool    `json:"main"`
	Current        bool    `json:"current"`
	Locked         bool    `json:"locked"`
	LockedReason   *string `json:"locked_reason"`
	Prunable       bool    `json:"prunable"`
	PrunableReason *string `json:"prunable_reason"`

	Changes     *changesJSON      `json:"changes"`
	Base        *countsJSON       `json:"base"`
	Upstream    *upstreamJSON     `json:"upstream"`
	LastCommit  *lastCommitJSON   `json:"last_commit"`
	Operation   *string           `json:"operation"`
	Integration *string           `json:"integration"`
	Diff        *diffJSON         `json:"diff"`
	Marker      *markerJSON       `json:"marker"`
	Vars        map[string]string `json:"vars"`
	sessionFields
}

type changesJSON struct {
	Staged     int `json:"staged"`
	Modified   int `json:"modified"`
	Untracked  int `json:"untracked"`
	Conflicted int `json:"conflicted"`
}

type countsJSON struct {
	Name   string `json:"name"`
	Ahead  int    `json:"ahead"`
	Behind int    `json:"behind"`
}

type upstreamJSON struct {
	Name   string `json:"name"`
	Gone   bool   `json:"gone"`
	Ahead  *int   `json:"ahead"`
	Behind *int   `json:"behind"`
}

type lastCommitJSON struct {
	Time    string `json:"time"`
	Subject string `json:"subject"`
}

type diffJSON struct {
	Added   int `json:"added"`
	Deleted int `json:"deleted"`
}

func listDocument(ws []worktree.Worktree, states []worktree.State, full bool) listJSON {
	doc := listJSON{Schema: "wt.list.v1", Worktrees: make([]worktreeJSON, 0, len(ws))}
	for i, w := range ws {
		doc.Worktrees = append(doc.Worktrees, toWorktreeJSON(w, stateAt(states, i), full))
	}
	return doc
}

func stateAt(states []worktree.State, i int) worktree.State {
	if i < len(states) {
		return states[i]
	}
	return worktree.State{}
}

func toWorktreeJSON(w worktree.Worktree, s worktree.State, full bool) worktreeJSON {
	j := worktreeJSON{
		Name:           w.Name,
		Path:           w.Path,
		Branch:         nullable(w.Branch),
		Head:           nullable(w.Head),
		Detached:       w.Detached,
		Bare:           w.Bare,
		Main:           w.Main,
		Current:        w.Current,
		Locked:         w.Locked,
		LockedReason:   nullable(w.LockedReason),
		Prunable:       w.Prunable,
		PrunableReason: nullable(w.PrunableReason),
		Operation:      nullable(s.Operation),
	}
	if c := s.Changes; c != nil {
		j.Changes = &changesJSON{c.Staged, c.Modified, c.Untracked, c.Conflicted}
	}
	if c := s.BaseCounts; c != nil {
		j.Base = &countsJSON{s.Base, c.Ahead, c.Behind}
	}
	if u := s.Upstream; u != nil {
		j.Upstream = &upstreamJSON{Name: u.Name, Gone: u.Gone}
		if !u.Gone {
			ahead, behind := u.Counts.Ahead, u.Counts.Behind
			j.Upstream.Ahead, j.Upstream.Behind = &ahead, &behind
		}
	}
	if !s.CommitTime.IsZero() {
		j.LastCommit = &lastCommitJSON{s.CommitTime.UTC().Format(time.RFC3339), s.Subject}
	}
	if !w.Main && w.Branch != "" {
		j.Integration = nullable(s.Integration.String())
	}
	if full && s.Diff != nil {
		j.Diff = &diffJSON{s.Diff.Added, s.Diff.Deleted}
	}
	if s.Session != nil {
		j.Marker = toMarkerJSON(s.Session.Marker)
		j.Vars = s.Session.Vars
		if j.Vars == nil {
			j.Vars = map[string]string{}
		}
		j.sessionFields = toSessionFields(*s.Session)
	}
	return j
}

// sessionFields are what a session keeps to resume it, in wt.list.v1 and
// wt.session.v1: null when not set or the record is unreadable.
type sessionFields struct {
	Agent    *string `json:"agent"`
	Profile  *string `json:"profile"`
	Created  *string `json:"created"`
	LastUsed *string `json:"last_used"`
	// AgentState is what the hooks of an agent recorded (see the
	// agent-integrations capability), with words, never the markers.
	AgentState *agentStateJSON `json:"agent_state"`
	// Run is the session's run file, a hint that an agent wt started runs
	// there (see the sessions capability, "Run file").
	Run *runJSON `json:"run"`
}

type runJSON struct {
	Agent   string `json:"agent"`
	PID     int    `json:"pid"`
	Started string `json:"started"`
	Alive   bool   `json:"alive"`
}

type agentStateJSON struct {
	Agent     string  `json:"agent"`
	State     *string `json:"state"`
	Time      *string `json:"time"`
	ResumeRef *string `json:"resume_ref"`
	// LooseEnd is what the agent's session left open, null for nothing.
	LooseEnd *looseEndJSON `json:"loose_end"`
}

type looseEndJSON struct {
	Kind string  `json:"kind"`
	Text *string `json:"text"`
	Time *string `json:"time"`
}

func toSessionFields(s session.State) sessionFields {
	f := sessionFields{Agent: nullable(s.Agent), Profile: nullable(s.Profile), Created: jsonTime(s.Created), LastUsed: jsonTime(s.LastUsed)}
	if a := s.AgentState; a != nil {
		f.AgentState = &agentStateJSON{Agent: a.Agent, State: nullable(a.State), Time: jsonTime(a.Time), ResumeRef: nullable(a.ResumeRef)}
		if l := a.LooseEnd; l != nil {
			f.AgentState.LooseEnd = &looseEndJSON{Kind: l.Kind, Text: nullable(l.Text), Time: jsonTime(l.Time)}
		}
	}
	if r := s.Run; r != nil {
		f.Run = &runJSON{Agent: r.Agent, PID: r.PID, Started: r.Started.UTC().Format(time.RFC3339), Alive: r.Alive}
	}
	return f
}

// jsonTime is t in RFC 3339 in UTC, or nil when t is zero.
func jsonTime(t time.Time) *string {
	if t.IsZero() {
		return nil
	}
	v := t.UTC().Format(time.RFC3339)
	return &v
}

// listAllJSON is the wt.list.v1 document of --all-repos: a separate type,
// so that the fields it adds never reach wt list --json.
type listAllJSON struct {
	Schema     string            `json:"schema"`
	Worktrees  []worktreeAllJSON `json:"worktrees"`
	Unreadable []unreadableJSON  `json:"unreadable"`
}

type worktreeAllJSON struct {
	worktreeJSON
	Repo     string `json:"repo"`      // the repository's name, as in wt repos
	RepoPath string `json:"repo_path"` // the repository's path, as in wt repos
}

type unreadableJSON struct {
	Repo    string `json:"repo"`
	Path    string `json:"path"`
	Message string `json:"message"`
}

func listAllDocument(scanned []repoWorktrees, states []worktree.State, full bool) listAllJSON {
	i := 0
	doc := listAllJSON{Schema: "wt.list.v1", Worktrees: []worktreeAllJSON{}, Unreadable: []unreadableJSON{}}
	for _, s := range scanned {
		if s.Err != nil {
			doc.Unreadable = append(doc.Unreadable, unreadableJSON{s.Repo.Name, s.Repo.Path, oneLine(gitMessage(s.Err))})
			continue
		}
		for _, w := range s.Worktrees {
			doc.Worktrees = append(doc.Worktrees, worktreeAllJSON{toWorktreeJSON(w, stateAt(states, i), full), s.Repo.Name, s.Repo.Path})
			i++
		}
	}
	return doc
}

// nullable maps "" to JSON null.
func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
