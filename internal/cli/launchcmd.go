package cli

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/jMautone/worktree-manager/internal/config"
	"github.com/jMautone/worktree-manager/internal/git"
	"github.com/jMautone/worktree-manager/internal/launch"
	"github.com/jMautone/worktree-manager/internal/profile"
	"github.com/jMautone/worktree-manager/internal/template"
)

// editorBare is the value of --editor given without a launcher: it cannot
// be a launcher's name, so the usage error can say how to name one.
const editorBare = "(none)"

// launchFlags are --in, --editor, --profile and --no-launch, of wt create
// and wt resume.
type launchFlags struct {
	in       string
	editor   string
	profile  string
	noLaunch bool

	// What a tool of the MCP server asks, never a flag: noEditor drops the
	// profile's editor, and a non-empty terminalFor, the tool's name,
	// requires a terminal.
	noEditor    bool
	terminalFor string
}

func (f *launchFlags) register(cmd *cobra.Command, a *app) {
	fs := cmd.Flags()
	fs.StringVar(&f.in, "in", "", "open the session in the terminal `launcher` instead of this one")
	fs.StringVar(&f.editor, "editor", "", "also open the worktree's folder with the editor `launcher`; write --editor=<launcher>")
	fs.Lookup("editor").NoOptDefVal = editorBare
	fs.StringVar(&f.profile, "profile", "", "use the profile `profile` and record it in the session")
	fs.BoolVar(&f.noLaunch, "no-launch", false, "open neither the terminal nor the editor of the profile")
	_ = cmd.RegisterFlagCompletionFunc("profile", a.completeProfiles)
	_ = cmd.RegisterFlagCompletionFunc("in", a.completeLaunchers(launch.ModeTerminal))
	_ = cmd.RegisterFlagCompletionFunc("editor", a.completeLaunchers(launch.ModeEditor))
}

// validate rejects --editor without a launcher, and --no-launch with --in
// or --editor.
func (f launchFlags) validate(cmd *cobra.Command) error {
	switch {
	case f.noLaunch && f.in != "":
		return usageError(cmd, "--no-launch cannot be used with --in")
	case f.noLaunch && f.editor != "":
		return usageError(cmd, "--no-launch cannot be used with --editor")
	}
	if f.editor == editorBare {
		e := usageError(cmd, "--editor needs the name of a launcher")
		e.Hints = []string{"name it attached to the flag: --editor=<launcher>; see 'wt config --help' for [launchers.<name>]"}
		return e
	}
	return nil
}

// launchStep is one launch of a command: the editor of --editor, then the
// terminal of --in.
type launchStep struct {
	field    string // the profile's key that named the launcher; "" for a flag
	launcher launch.Launcher
	mode     launch.Mode
	req      launch.Request
	action   launch.Action
}

// selectLaunches selects the launchers of f and of the profile p (nil for
// none), editor first: a flag replaces the profile's, --no-launch drops
// the profile's, and stay (-x or --cd of wt create) its terminal; a
// tool of the MCP server may drop the editor and require a terminal. A
// launcher a flag names fails with the usage errors of launch.Select; one
// the profile names, with exit 1 naming its field.
func selectLaunches(cfg *config.Config, p *profile.Profile, f launchFlags, stay bool) ([]launchStep, error) {
	ls := launch.FromConfig(cfg)
	editor, term := profile.Launches(p, profile.LaunchFlags{In: f.in, Editor: f.editor, NoLaunch: f.noLaunch, NoEditor: f.noEditor, Stay: stay})
	if f.terminalFor != "" && term.Name == "" {
		return nil, &Error{
			Code:  ExitUsage,
			Msg:   f.terminalFor + " needs a terminal: name a launcher or a profile with one",
			Hints: []string{"the launchers: list_launchers; the profiles: list_profiles"},
		}
	}
	var steps []launchStep
	for _, s := range []struct {
		choice profile.Choice
		mode   launch.Mode
	}{{editor, launch.ModeEditor}, {term, launch.ModeTerminal}} {
		if s.choice.Name == "" {
			continue
		}
		l, err := launch.Select(ls, s.choice.Name, s.mode)
		var ue *launch.UsageError
		if errors.As(err, &ue) {
			if s.choice.Field != "" {
				return nil, profileLaunchError(s.choice.Field, p.Origin, ue)
			}
			return nil, &Error{Code: ExitUsage, Msg: ue.Msg, Hints: []string{ue.Hint}}
		}
		steps = append(steps, launchStep{field: s.choice.Field, launcher: l, mode: s.mode})
	}
	return steps, nil
}

// terminal reports whether steps open a terminal: --in.
func terminal(steps []launchStep) bool {
	for _, s := range steps {
		if s.mode == launch.ModeTerminal {
			return true
		}
	}
	return false
}

// planLaunches decides each launch for the worktree at path, with values,
// the variables of its cd hooks, and checks that each can be attempted.
// gitDir is where git runs for the worktree's repository, for the log of a
// command launcher; ag is the agent a terminal runs.
func (a *app) planLaunches(ctx context.Context, steps []launchStep, values map[string]string, path, gitDir string, ag launch.Agent) error {
	if len(steps) == 0 {
		return nil
	}
	values["title"] = launch.Title(values["repo"], values["name"])
	var argv []string
	if terminal(steps) {
		self, err := a.self()
		if err != nil {
			return &Error{Code: ExitError, Msg: fmt.Sprintf("cannot find the path of git-wt for the new terminal: %v", err)}
		}
		argv = launch.SessionArgv(self, path, ag)
	}
	env := launch.Env{
		GOOS:    a.env.GOOS,
		Home:    a.home(),
		AppData: a.env.Getenv("APPDATA"),
		TempDir: os.TempDir(),
		Suffix:  randomSuffix(),
	}
	for i := range steps {
		s := &steps[i]
		s.req = launch.Request{Launcher: s.launcher, Mode: s.mode, Values: values, Argv: argv, Env: env}
		if len(s.launcher.Command) > 0 && !a.dryRun {
			common, err := git.CommonDir(ctx, a.git, gitDir)
			if err != nil {
				return gitError(err)
			}
			s.req.Log = filepath.Join(common, "wt", "logs", template.Sanitize(values["name"]), "launch.log")
		}
		action, err := launch.Plan(s.req)
		if err != nil {
			return err
		}
		if err := launch.Preflight(action, a.env.GOOS, a.lookPath); err != nil {
			e := &Error{Code: ExitError, Msg: err.Error()}
			if s.field != "" {
				e.Msg = s.field + ": " + e.Msg
				e.Hints = []string{"to open nothing of the profile, add --no-launch"}
			}
			return e
		}
		s.action = action
	}
	return nil
}

// previewLaunches writes the lines of a dry run.
func previewLaunches(w io.Writer, steps []launchStep) {
	for _, s := range steps {
		fmt.Fprintf(w, "would launch %s in %s\n", s.action.Title, s.launcher.Name)
	}
}

// runLaunches launches each step in the worktree at path, in order, and
// writes a launched line after each, unless out is nil. session gives the
// wt.session.v1 document a plugin receives, read once it is needed.
func (a *app) runLaunches(steps []launchStep, path string, session func() (json.RawMessage, error), out io.Writer) error {
	environ := launchEnviron(a.env.Environ, a.env.GOOS)
	for _, s := range steps {
		action := s.action
		if s.launcher.Plugin != "" {
			doc, err := session()
			if err != nil {
				return err
			}
			req := s.req
			req.Session = doc
			if action, err = launch.Plan(req); err != nil {
				return err
			}
		}
		if err := launch.Run(action, path, environ, a.env.Stderr); err != nil {
			return &Error{Code: ExitError, Msg: err.Error()}
		}
		if out != nil {
			if _, err := fmt.Fprintf(out, "launched %s in %s\n", action.Title, s.launcher.Name); err != nil {
				return err
			}
		}
	}
	return nil
}

// sessionJSON is the wt.session.v1 document of the worktree at path, as a
// plugin receives it.
func (a *app) sessionJSON(ctx context.Context, cfg *config.Config, path string) (json.RawMessage, error) {
	repo, err := a.loadRepository(ctx, path)
	if err != nil {
		return nil, gitError(err)
	}
	if repo.current == nil {
		return nil, &Error{Code: ExitNotFound, Msg: path + " is not a worktree"}
	}
	v, err := a.readSession(ctx, cfg, repo, path, *repo.current, false)
	if err != nil {
		return nil, err
	}
	return json.Marshal(sessionDocument(v))
}

// self is the absolute path of the running git-wt, its symbolic links
// resolved: a new terminal may have another PATH, and wt is the shell
// function there too.
func (a *app) self() (string, error) {
	p, err := os.Executable()
	if err != nil {
		return "", err
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	return p, nil
}

// lookPath finds a program as a launch runs it: a path to an existing
// file, or a name in the directories of wt's PATH, with the extensions of
// PATHEXT on Windows.
func (a *app) lookPath(name string) (string, error) {
	isFile := func(p string) bool {
		st, err := os.Stat(p)
		return err == nil && !st.IsDir() && (a.env.GOOS == "windows" || st.Mode()&0o111 != 0)
	}
	exts := []string{""}
	if a.env.GOOS == "windows" {
		exts = []string{""}
		for _, e := range strings.Split(a.env.Getenv("PATHEXT"), ";") {
			if e != "" {
				exts = append(exts, strings.ToLower(e))
			}
		}
		if len(exts) == 1 {
			exts = append(exts, ".com", ".exe", ".bat", ".cmd")
		}
	}
	try := func(p string) (string, bool) {
		for _, e := range exts {
			if isFile(p + e) {
				return p + e, true
			}
		}
		return "", false
	}
	if strings.ContainsAny(name, `/\`) {
		if p, ok := try(name); ok {
			return p, nil
		}
		return "", os.ErrNotExist
	}
	for _, dir := range filepath.SplitList(a.env.Getenv("PATH")) {
		if dir == "" {
			continue
		}
		if p, ok := try(filepath.Join(dir, name)); ok {
			return p, nil
		}
	}
	return "", os.ErrNotExist
}

func randomSuffix() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// completeLaunchers offers the launchers that the flag of mode takes.
func (a *app) completeLaunchers(mode launch.Mode) func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	return func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		root := ""
		if dir, err := a.workdir(); err == nil {
			if repo, err := a.optionalRepository(cmd.Context(), dir); err == nil {
				root = repo.root()
			}
		}
		cfg, err := a.loadConfigQuiet(root)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		ls := launch.FromConfig(cfg)
		var names []string
		for _, n := range cfg.Entries(launch.Table) {
			l := ls[n]
			ok := l.Terminal()
			if mode == launch.ModeEditor {
				ok = l.Editor()
			}
			if ok && strings.HasPrefix(n, toComplete) {
				names = append(names, n)
			}
		}
		return names, cobra.ShellCompDirectiveNoFileComp
	}
}
