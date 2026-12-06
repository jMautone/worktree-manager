package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/jMautone/worktree-manager/internal/config"
	"github.com/jMautone/worktree-manager/internal/extend"
	"github.com/jMautone/worktree-manager/internal/git"
	"github.com/jMautone/worktree-manager/internal/process"
	"github.com/jMautone/worktree-manager/internal/session"
	"github.com/jMautone/worktree-manager/internal/shell"
	"github.com/jMautone/worktree-manager/internal/template"
	"github.com/jMautone/worktree-manager/internal/worktree"
)

// runArgv runs an external command's program without an interpreter;
// tests replace it to make it fail to start.
var runArgv = process.RunArgv

// splitCommand splits args at the command name: the global flags before
// it (with the value of -C), the name, and every argument after it. name
// is "" when the line has none, or when -- comes first: cobra handles
// those as always.
func splitCommand(args []string) (globals []string, name string, rest []string) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--":
			return nil, "", nil
		case arg == "-C":
			globals = append(globals, arg)
			if i+1 < len(args) {
				globals = append(globals, args[i+1])
				i++
			}
		case strings.HasPrefix(arg, "-") && arg != "-":
			globals = append(globals, arg)
		default:
			return globals, arg, args[i+1:]
		}
	}
	return globals, "", nil
}

// builtin reports whether name is a command of wt: a subcommand of root,
// hidden ones included, help, or a completion request.
func builtin(root *cobra.Command) func(string) bool {
	return func(name string) bool {
		switch name {
		case "help", cobra.ShellCompRequestCmd, cobra.ShellCompNoDescRequestCmd:
			return true
		}
		for _, c := range root.Commands() {
			if c.Name() == name || c.HasAlias(name) {
				return true
			}
		}
		return false
	}
}

// dispatch runs an alias or an external command when the command name of
// args is not a command of wt. handled is false when cobra must run the
// line, which is always the case for a command of wt: those never read the
// configuration or the PATH here.
func (a *app) dispatch(ctx context.Context, root *cobra.Command, args []string) (handled bool, err error) {
	globals, name, rest := splitCommand(args)
	if name == "" || builtin(root)(name) {
		return false, nil
	}
	fs := pflag.NewFlagSet("wt", pflag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.BoolVar(&a.json, "json", false, "")
	fs.BoolVar(&a.dryRun, "dry-run", false, "")
	fs.StringVarP(&a.dir, "", "C", "", "")
	fs.BoolVar(&a.noColor, "no-color", false, "")
	help := fs.BoolP("help", "h", false, "")
	version := fs.Bool("version", false, "")
	if err := fs.Parse(globals); err != nil {
		return true, usageError(root, err.Error())
	}
	if *help || *version {
		// wt -h x prints wt's help, as it always did.
		return false, nil
	}

	dir, err := a.workdir()
	if err != nil {
		return true, err
	}
	res, aliases, repo, repoErr, err := a.resolveCommand(ctx, root, dir, name)
	if err != nil {
		return true, err
	}
	switch {
	case res.Kind == extend.Unknown:
		return true, unknownCommand(root, name, aliases)
	case a.json:
		what := "alias"
		if res.Kind == extend.External {
			what = "external command"
		}
		e := usageError(root, fmt.Sprintf("%s %q has no JSON output", what, name))
		e.Hints = append([]string{"its command writes what it writes; run it without --json"}, e.Hints...)
		return true, e
	case res.Kind == extend.Alias:
		return true, a.runAlias(ctx, res, rest, dir, repo, repoErr)
	default:
		return true, a.runExternal(res, rest, dir)
	}
}

// resolveCommand reads the configuration of dir, with the repository layer
// when dir is in a worktree, and decides what name designates. repo is
// the repository of dir, nil outside one or when git failed, with that
// failure in repoErr; err is an invalid configuration.
func (a *app) resolveCommand(ctx context.Context, root *cobra.Command, dir, name string) (res extend.Resolution, aliases map[string]string, repo *repository, repoErr error, err error) {
	repo, repoErr = a.loadRepository(ctx, dir)
	cfg, err := a.loadConfig(repo.root())
	if err != nil {
		return res, nil, nil, nil, err
	}
	find := func(program string) (string, bool) {
		p, err := a.lookPath(program)
		return p, err == nil
	}
	aliases = aliasesOf(cfg)
	return extend.Resolve(name, builtin(root), aliases, find), aliases, repo, repoErr, nil
}

// aliasesOf returns the aliases of cfg.
func aliasesOf(cfg *config.Config) map[string]string {
	v, _ := cfg.Get("aliases")
	aliases, _ := v.Value.(map[string]string)
	return aliases
}

// unknownCommand is the usage error of a name that is no command, alias
// or external command, with cobra's suggestions and the aliases close to
// it.
func unknownCommand(root *cobra.Command, name string, aliases map[string]string) error {
	e := unknownSubcommand(root, []string{name}).(*Error)
	var names []string
	for n := range aliases {
		if !builtin(root)(n) {
			names = append(names, n)
		}
	}
	var hints []string
	for _, s := range extend.Suggest(name, names) {
		hints = append(hints, fmt.Sprintf("did you mean %q?", s))
	}
	e.Hints = append(hints, e.Hints...)
	return e
}

// extensionEnviron is the environment of an alias or an external command:
// wt's, without the shell protocol variables, and NO_COLOR=1 with
// --no-color.
func (a *app) extensionEnviron() []string {
	env := shell.ChildEnviron(a.env.Environ, a.env.GOOS)
	if !a.noColor {
		return env
	}
	env = slices.DeleteFunc(env, func(kv string) bool {
		k, _, _ := strings.Cut(kv, "=")
		return k == "NO_COLOR" || (a.env.GOOS == "windows" && strings.EqualFold(k, "NO_COLOR"))
	})
	return append(env, "NO_COLOR=1")
}

// runAlias renders and runs the alias res with args in dir, and ends wt
// with its exit code, as -x does.
func (a *app) runAlias(ctx context.Context, res extend.Resolution, args []string, dir string, repo *repository, repoErr error) error {
	t, err := template.ParseVars(res.Line, config.AliasVars())
	if err != nil {
		// The configuration already validated it.
		return err
	}
	values := map[string]string{}
	if extend.UsesWorktree(t) {
		if values, err = a.aliasValues(ctx, res.Name, dir, repo, repoErr); err != nil {
			return err
		}
	}
	line := extend.AliasLine(t, values, args, a.env.GOOS)
	if a.dryRun {
		_, err := fmt.Fprintf(a.env.Stdout, "would run %s in %s\n", line, dir)
		return err
	}
	code, err := runCommand(dir, line, a.extensionEnviron(), a.env.Stdin, a.env.Stdout, a.env.Stderr)
	if err != nil {
		return &Error{Code: ExitError, Msg: fmt.Sprintf("cannot run alias %s: %v", res.Name, err)}
	}
	if code != 0 {
		return &exitStatus{code: code}
	}
	return nil
}

// aliasValues are the worktree variables of an alias: those of the hooks
// of every event for the worktree that contains dir, with its marker and
// variables. Outside a repository the alias cannot run: exit 3.
func (a *app) aliasValues(ctx context.Context, alias, dir string, repo *repository, repoErr error) (map[string]string, error) {
	var nre *git.NotRepoError
	switch {
	case errors.As(repoErr, &nre) || (repoErr == nil && (repo == nil || repo.current == nil)):
		return nil, &Error{
			Code:  ExitNotFound,
			Msg:   fmt.Sprintf("alias %s uses the variables of a worktree: not a git repository: %s", alias, dir),
			Hints: []string{"run it inside a worktree, or with -C <worktree>"},
		}
	case repoErr != nil:
		return nil, gitError(repoErr)
	}
	w := *repo.current
	main := w
	if m := repo.main(); m != nil {
		main = *m
	}
	values := worktree.HookVars(main, w, "", a.env.GOOS)
	delete(values, "base")
	if err := a.addState(ctx, dir, w, values); err != nil {
		a.warn(recordWarning(w, err))
	}
	return values, nil
}

// addState adds the marker and the variables of w's record to values.
func (a *app) addState(ctx context.Context, dir string, w worktree.Worktree, values map[string]string) error {
	common, err := git.CommonDir(ctx, a.git, dir)
	if err != nil {
		return gitError(err)
	}
	st := session.Store{Common: common}
	ws := []worktree.Worktree{w}
	if err := a.assignIDs(st, ws); err != nil {
		return err
	}
	addContextFile(values, st, ws[0].ID)
	s, err := loadState(st, ws[0])
	if err != nil {
		return err
	}
	if s.Marker != nil {
		values["marker"] = s.Marker.Text
	}
	for k, v := range s.Vars {
		values["var."+k] = v
	}
	return nil
}

// runExternal runs the program of the external command res with args in
// dir, and ends wt with its exit code. On windows it goes through cmd.exe,
// as an agent does, so that a .cmd or .bat file starts.
func (a *app) runExternal(res extend.Resolution, args []string, dir string) error {
	argv := append([]string{res.Program}, args...)
	if a.dryRun {
		_, err := fmt.Fprintf(a.env.Stdout, "would run %s in %s\n", process.ArgvLine(a.env.GOOS, argv), dir)
		return err
	}
	env := a.extensionEnviron()
	var code int
	var err error
	if a.env.GOOS == "windows" {
		code, err = runCommand(dir, process.ArgvLine("windows", argv), env, a.env.Stdin, a.env.Stdout, a.env.Stderr)
	} else {
		code, err = runArgv(dir, argv, env, a.env.Stdin, a.env.Stdout, a.env.Stderr)
	}
	if err != nil {
		return &Error{Code: ExitError, Msg: fmt.Sprintf("cannot run %s: %v", res.Program, err)}
	}
	if code != 0 {
		return &exitStatus{code: code}
	}
	return nil
}

// describeName is wt help <name> for an alias or an external command:
// false when name is neither.
func (a *app) describeName(ctx context.Context, root *cobra.Command, name string) (bool, error) {
	dir, err := a.workdir()
	if err != nil {
		return false, err
	}
	res, _, _, _, err := a.resolveCommand(ctx, root, dir, name)
	if err != nil {
		return false, err
	}
	switch res.Kind {
	case extend.Alias:
		_, err = fmt.Fprintf(a.env.Stdout, "%s is an alias for: %s\n", name, res.Line)
	case extend.External:
		_, err = fmt.Fprintf(a.env.Stdout, "%s is the external command %s\n", name, res.Program)
	default:
		return false, nil
	}
	return true, err
}

// completeExtensions completes the command name with the aliases and the
// external commands on the PATH, after the commands of wt that cobra
// offers; once the name is typed, the arguments of an alias or an
// external command are left to the shell, file names included. It never
// writes to the terminal: an invalid configuration only leaves out the
// aliases.
func (a *app) completeExtensions(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveDefault
	}
	root := cmd.Root()
	isBuiltin := builtin(root)
	var aliases map[string]string
	if dir, err := a.workdir(); err == nil {
		repo, _ := a.loadRepository(cmd.Context(), dir)
		if cfg, err := a.loadConfigQuiet(repo.root()); err == nil {
			aliases = aliasesOf(cfg)
		}
	}
	var out []string
	for _, name := range slices.Sorted(maps.Keys(aliases)) {
		if strings.HasPrefix(name, toComplete) && !isBuiltin(name) {
			out = append(out, name+"\talias")
		}
	}
	for _, e := range extend.Externals(a.pathListings(), a.env.GOOS, a.pathExt()) {
		if _, isAlias := aliases[e.Name]; strings.HasPrefix(e.Name, toComplete) && !isBuiltin(e.Name) && !isAlias {
			out = append(out, e.Name+"\texternal command")
		}
	}
	return out, cobra.ShellCompDirectiveNoFileComp
}

// pathListings lists the files whose name starts with wt- of each
// directory of the PATH, in order, for extend.Externals. A directory that
// cannot be read is left out.
func (a *app) pathListings() []extend.Listing {
	var out []extend.Listing
	for _, dir := range filepath.SplitList(a.env.Getenv("PATH")) {
		if dir == "" {
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		l := extend.Listing{Dir: dir}
		for _, e := range entries {
			if !strings.HasPrefix(e.Name(), extend.Prefix) || e.IsDir() {
				continue
			}
			// Follow a symbolic link to see whether it is executable.
			info, err := os.Stat(filepath.Join(dir, e.Name()))
			if err != nil || info.IsDir() {
				continue
			}
			l.Entries = append(l.Entries, extend.Entry{Name: e.Name(), Exec: info.Mode()&0o111 != 0})
		}
		out = append(out, l)
	}
	return out
}

// pathExt is the extensions of PATHEXT on windows, nil elsewhere.
func (a *app) pathExt() []string {
	if a.env.GOOS != "windows" {
		return nil
	}
	var out []string
	for _, e := range strings.Split(a.env.Getenv("PATHEXT"), ";") {
		if e != "" {
			out = append(out, e)
		}
	}
	return out
}
