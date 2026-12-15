package cli

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/jMautone/worktree-manager/internal/config"
	"github.com/jMautone/worktree-manager/internal/session"
	"github.com/jMautone/worktree-manager/internal/worktree"
)

// sessionView is a session as wt resume and wt session show read it: the
// worktree, what git says of it, and its record.
type sessionView struct {
	title    string // NAME, or repo:NAME for another repository's
	repoName string // as wt repos shows it
	repoPath string
	w        worktree.Worktree // with its id
	state    worktree.State    // with Session set to &record
	record   session.State
	store    session.Store
	profiles profileSet // to show the session's profile and its agent
	context  string     // the session's context.md; "" when it has none
}

// effective is the record as the brief and the document show it: with the
// session's profile and its agent, the recorded one or its profile's.
func (v sessionView) effective() session.State {
	return v.profiles.effective(v.record)
}

// recordPath is the path of the session's record file, whether it exists
// or not; "" when git has no entry for the worktree.
func (v sessionView) recordPath() string {
	if v.w.ID == "" {
		return ""
	}
	return v.store.Path(v.w.ID)
}

// contextPath and journalPath are the paths of the session's context and
// journal, whether they exist or not; "" when git has no entry for the
// worktree.
func (v sessionView) contextPath() string {
	if v.w.ID == "" {
		return ""
	}
	return v.store.ContextPath(v.w.ID)
}

func (v sessionView) journalPath() string {
	if v.w.ID == "" {
		return ""
	}
	return v.store.JournalPath(v.w.ID)
}

// readSession reads the session of w, a worktree of repo, whose git runs at
// gitDir; other says that repo is not the working directory's. An
// unreadable record is an error, as for wt mark; what git cannot say is
// left out with the warnings of wt list.
func (a *app) readSession(ctx context.Context, cfg *config.Config, repo *repository, gitDir string, w worktree.Worktree, other bool) (sessionView, error) {
	main := repo.main()
	if main == nil {
		return sessionView{}, &Error{Code: ExitNotFound, Msg: "no main worktree in " + gitDir}
	}
	st, err := a.stateStore(ctx, gitDir)
	if err != nil {
		return sessionView{}, err
	}
	ws := []worktree.Worktree{w}
	if err := a.assignIDs(st, ws); err != nil {
		return sessionView{}, err
	}
	w = ws[0]
	rec, err := loadState(st, w)
	if err != nil {
		return sessionView{}, stateError(err)
	}
	withRun(st, w, &rec)
	v := sessionView{
		title:    w.Name,
		repoName: filepath.Base(main.Path),
		repoPath: main.Path,
		w:        w,
		record:   rec,
		store:    st,
		profiles: a.profilesOf(cfg),
	}
	if other {
		v.title = v.repoName + ":" + w.Name
	}
	if w.ID != "" {
		ctxt, _, err := st.ReadContext(w.ID)
		if err != nil {
			a.warn(fmt.Sprintf("cannot read %s: %v", st.ContextPath(w.ID), pathless(err)))
		}
		v.context = ctxt
	}

	b, err := a.readBase(ctx, gitDir, cfg, *main)
	if err != nil {
		return sessionView{}, err
	}
	if b.why != "" {
		a.warn("cannot compare with the base: " + b.why)
	}
	s, err := a.readState(ctx, stateJob{dir: gitDir, w: w, base: b}, false, a.canTellIntegrated(ctx, gitDir))
	if err != nil {
		a.warn(fmt.Sprintf("cannot read the state of worktree %s: %s", w.Name, oneLine(gitMessage(err))))
		s = worktree.State{}
	}
	s.Session = &v.record
	v.state = s
	return v, nil
}

// briefLine is one line of a brief: a label and its value.
type briefLine struct{ label, value string }

// brief is what wt resume prints of a session, and with full what wt
// session show prints.
type brief struct {
	title string
	lines []briefLine
}

// briefLabelWidth is the column the values of a brief start at.
const briefLabelWidth = 10

// briefOf decides the brief of v at now: the lines in their order, without
// those whose value is blank, except agent.
func briefOf(v sessionView, now time.Time, full bool) brief {
	w, s, rec := v.w, v.state, v.effective()
	b := brief{title: v.title}
	add := func(label, value string) {
		if value != "" {
			b.lines = append(b.lines, briefLine{label, value})
		}
	}
	add("path", w.Path)
	branch := w.Branch
	switch {
	case w.Bare:
		branch = "(bare)"
	case w.Detached || branch == "":
		branch = "(detached)"
	}
	add("branch", branch)
	changes := worktree.ChangesText(s.Changes)
	if changes == "" && s.Changes != nil {
		changes = "clean"
	}
	add("changes", changes)
	if text := worktree.BaseText(s.BaseCounts); text != "" {
		add("base", s.Base+" "+text)
	}
	if text := worktree.UpstreamText(s.Upstream); text != "" {
		add("upstream", s.Upstream.Name+" "+text)
	}
	if !s.CommitTime.IsZero() {
		add("commit", strings.TrimSpace(worktree.Age(now, s.CommitTime)+" "+s.Subject))
	}
	add("state", strings.Join(worktree.StateWords(w, s), ","))
	if rec.Marker != nil {
		text := rec.Marker.Text
		if l, ok := rec.ShownLooseEnd(); ok {
			text += ` "` + l.Text + `"`
		}
		add("marker", text)
	}
	add("next", session.FirstLine(session.NextStep(v.context)))
	add("profile", rec.Profile)
	agent := rec.Agent
	if agent == "" {
		agent = "none"
	}
	add("agent", agent)
	if !full {
		return b
	}
	keys := make([]string, 0, len(rec.Vars))
	for k := range rec.Vars {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	vars := make([]string, len(keys))
	for i, k := range keys {
		vars[i] = k + "=" + rec.Vars[k]
	}
	add("vars", strings.Join(vars, " "))
	if !rec.Created.IsZero() {
		add("created", rec.Created.UTC().Format(time.RFC3339))
	}
	if !rec.LastUsed.IsZero() {
		add("last used", rec.LastUsed.UTC().Format(time.RFC3339))
	}
	add("record", v.recordPath())
	add("context", v.contextPath())
	add("journal", v.journalPath())
	return b
}

// render is the brief as text: the title, then a line per field with its
// label padded to briefLabelWidth. No color: a brief may be read by a
// script or pasted.
func (b brief) render() string {
	var sb strings.Builder
	sb.WriteString(b.title + "\n")
	for _, l := range b.lines {
		fmt.Fprintf(&sb, "%-*s%s\n", briefLabelWidth, l.label, l.value)
	}
	return sb.String()
}

// sessionJSON is the wt.session.v1 document.
type sessionJSON struct {
	Schema   string  `json:"schema"`
	Repo     string  `json:"repo"`
	RepoPath string  `json:"repo_path"`
	Name     string  `json:"name"`
	Path     string  `json:"path"`
	Branch   *string `json:"branch"`
	Main     bool    `json:"main"`
	Record   *string `json:"record"`
	sessionFields
	Marker      *markerJSON       `json:"marker"`
	Vars        map[string]string `json:"vars"`
	Changes     *changesJSON      `json:"changes"`
	Base        *countsJSON       `json:"base"`
	Upstream    *upstreamJSON     `json:"upstream"`
	LastCommit  *lastCommitJSON   `json:"last_commit"`
	Operation   *string           `json:"operation"`
	Integration *string           `json:"integration"`
	ContextFile *string           `json:"context_file"`
	JournalFile *string           `json:"journal_file"`
	NextStep    *string           `json:"next_step"`
}

// sessionDocument is the wt.session.v1 document of v: the state fields
// come from the element wt list --json would print for the worktree.
func sessionDocument(v sessionView) sessionJSON {
	st := v.state
	rec := v.effective()
	st.Session = &rec
	j := toWorktreeJSON(v.w, st, false)
	return sessionJSON{
		Schema:        "wt.session.v1",
		Repo:          v.repoName,
		RepoPath:      v.repoPath,
		Name:          v.w.Name,
		Path:          v.w.Path,
		Branch:        j.Branch,
		Main:          v.w.Main,
		Record:        nullable(v.recordPath()),
		sessionFields: j.sessionFields,
		Marker:        j.Marker,
		Vars:          j.Vars,
		Changes:       j.Changes,
		Base:          j.Base,
		Upstream:      j.Upstream,
		LastCommit:    j.LastCommit,
		Operation:     j.Operation,
		Integration:   j.Integration,
		ContextFile:   nullable(v.contextPath()),
		JournalFile:   nullable(v.journalPath()),
		NextStep:      nullable(session.NextStep(v.context)),
	}
}
