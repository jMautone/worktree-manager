package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/jMautone/worktree-manager/internal/config"
	"github.com/jMautone/worktree-manager/internal/git"
	"github.com/jMautone/worktree-manager/internal/hook"
	"github.com/jMautone/worktree-manager/internal/shell"
	"github.com/jMautone/worktree-manager/internal/worktree"
)

const removeLong = `Remove a worktree, and its branch when it is merged.

<target> is resolved as in "wt cd", among worktrees only: the worktree of
the current repository with that NAME or, if none has it, with that branch
checked out; if neither exists, or outside a repository, the linked
worktree of another repository under the roots in repos_root with that
NAME or branch. <repo>:<name> names the worktree <name> of the repository
<repo>, as in "wt cd". @ is the current worktree. The main worktree is
never removed.

Nothing is removed while the worktree has modified or untracked files
(-f removes it with them), is locked (see "wt unlock"), or contains another
worktree. Files that git ignores, such as node_modules or an ignored .env,
are not checked: they are deleted with the worktree, as git does.

The branch is deleted when it is merged: when its last commit is in the
base (default_base, else the repository's default branch, as in "wt
create") or in the branch's upstream, or when it is integrated: merging it
into the base would change nothing, as after a squash merge on a forge
(this needs git 2.38). For a worktree of another repository, default_base
is read from that repository's .wt.toml. Only the references already here
count; nothing is fetched, so fetch first to see a merge made on a forge.
A branch pushed to its upstream counts as merged even while its pull
request is open; its commits stay on the remote, and --keep-branch keeps
the local branch.

-f and -D are independent: -f never deletes a branch that is not merged,
and -D never removes a worktree with modified or untracked files.

When the shell is inside the worktree, it ends up in the main worktree,
through the wt shell function (see "wt shell init --help").

The worktree's marker and variables ("wt mark", "wt var") are archived
under the repository's .git/wt/archive.

Hooks: wt remove runs the commands of pre-remove in the worktree, and waits
for them, before it removes anything; when one fails, nothing is removed
and wt exits with 7. Once the worktree is removed, it starts those of
post-remove in the main worktree, in the background, and does not wait for
them: their output goes to a log under the repository's .git/wt/logs,
whose path wt prints. --no-hooks runs neither; see "wt config --help" for
how to set them.`

// removeFlags are the flags of wt remove.
type removeFlags struct {
	keepBranch  bool
	forceDelete bool
	force       bool
	noHooks     bool
	// committing skips the check of pending changes when planning: wt
	// merge commits them before it removes the worktree.
	committing bool
	// stay never moves a shell: the MCP server has none.
	stay bool
}

func (a *app) removeCommand() *cobra.Command {
	var f removeFlags
	cmd := &cobra.Command{
		Use:   "remove <target>",
		Short: "Remove a worktree, and its branch when it is merged",
		Long:  removeLong,
		Args:  exactArgs("target"),
		// The worktrees that could be removed, including those whose
		// directory is gone.
		ValidArgsFunction: a.completeTargets(modeWorktree, canRemove),
		RunE: action(func(cmd *cobra.Command, args []string) error {
			if f.keepBranch && f.forceDelete {
				return usageError(cmd, "--keep-branch and -D cannot be used together")
			}
			plan, main, err := a.planRemove(cmd.Context(), args[0], f)
			if err != nil {
				return err
			}
			if a.dryRun {
				return a.previewRemove(plan)
			}
			return a.remove(cmd.Context(), plan, main, a.removed)
		}),
	}
	fs := cmd.Flags()
	fs.BoolVar(&f.keepBranch, "keep-branch", false, "keep the branch, even if it is merged")
	fs.BoolVarP(&f.forceDelete, "force-delete-branch", "D", false, "delete the branch, even if it is not merged")
	fs.BoolVarP(&f.force, "force", "f", false, "remove the worktree even if it has modified or untracked files")
	fs.BoolVar(&f.noHooks, "no-hooks", false, "run no hook")
	return cmd
}

// removeOp removes the worktree target names, resolved from dir, as wt
// remove does, without writing anything to stdout; under --dry-run it only
// plans. It returns the plan, which wt.remove.v1 reports.
func (a *app) removeOp(ctx context.Context, dir, target string, f removeFlags) (worktree.RemovePlan, error) {
	res, cfg, err := a.resolve(ctx, dir, target, modeWorktree)
	if err != nil {
		return worktree.RemovePlan{}, err
	}
	plan, main, err := a.planRemoveOf(ctx, res, cfg, f)
	if err != nil || a.dryRun {
		return plan, err
	}
	return plan, a.remove(ctx, plan, main, func(worktree.RemovePlan) error { return nil })
}

// planRemove reads everything wt remove needs and decides what it would do.
// It only reads: every check that can fail by the state of the repository
// happens here, before anything is removed. It also returns the main
// worktree of the target's repository, where the effects run.
func (a *app) planRemove(ctx context.Context, target string, f removeFlags) (worktree.RemovePlan, worktree.Worktree, error) {
	var plan worktree.RemovePlan
	dir, err := a.workdir()
	if err != nil {
		return plan, worktree.Worktree{}, err
	}
	res, cfg, err := a.resolve(ctx, dir, target, modeWorktree)
	if err != nil {
		return plan, worktree.Worktree{}, err
	}
	return a.planRemoveOf(ctx, res, cfg, f)
}

// planRemoveOf is planRemove for a target already resolved, with cfg the
// configuration of its repository: wt merge plans the removal of the
// worktree it merges with it.
func (a *app) planRemoveOf(ctx context.Context, res resolved, cfg *config.Config, f removeFlags) (worktree.RemovePlan, worktree.Worktree, error) {
	var plan worktree.RemovePlan
	w := *res.Worktree
	// The session's profile: its hooks run with the removal's.
	cfg, _, err := a.sessionProfile(ctx, cfg, w, res.GitDir)
	if err != nil {
		return worktree.RemovePlan{}, worktree.Worktree{}, err
	}
	if err := removeBlocked(worktree.CheckRemovable(w, res.Repo.worktrees, a.env.GOOS)); err != nil {
		return plan, worktree.Worktree{}, err
	}
	if info, err := os.Stat(w.Path); err == nil && info.IsDir() && !f.force && !f.committing {
		entries, err := git.Status(ctx, a.git, w.Path)
		if err != nil {
			return plan, worktree.Worktree{}, gitError(err)
		}
		if len(entries) > 0 {
			return plan, worktree.Worktree{}, &Error{
				Code: ExitBlocked,
				Msg:  fmt.Sprintf("worktree %q has modified or untracked files", w.Name),
				Hints: []string{
					fmt.Sprintf("see them with 'git -C %s status'", w.Path),
					"--force removes the worktree with them; they are lost",
				},
			}
		}
	}
	main := mainWorktree(res.Repo)

	var m worktree.Merged
	if w.Branch != "" && !f.keepBranch && !f.forceDelete {
		if m, err = a.readMerged(ctx, res.GitDir, cfg, main, w); err != nil {
			return plan, worktree.Worktree{}, err
		}
	}
	del, keepReason := worktree.BranchOutcome(w.Branch, f.keepBranch, f.forceDelete, m)

	// The shell moves when wt started inside the worktree; -C does not
	// count, since it does not move the shell.
	var cd string
	cwd, err := a.env.Getwd()
	if err != nil {
		return plan, worktree.Worktree{}, fmt.Errorf("cannot determine the working directory: %w", err)
	}
	if real, err := filepath.EvalSymlinks(cwd); err == nil {
		cwd = real
	}
	if worktree.Contains(w.Path, cwd, a.env.GOOS) && !f.stay {
		cd = main.Path
	}

	plan = worktree.RemovePlan{
		Worktree:     w,
		Force:        f.force,
		Branch:       w.Branch,
		DeleteBranch: del,
		KeepReason:   keepReason,
		CD:           cd,
	}

	// pre-remove runs in the worktree, which is still there, unless its
	// directory is already gone; post-remove, once it is gone, in the main
	// worktree.
	plan.DiscardRecord = !configBool(cfg, "session.archive")
	hooks := &hookPlanner{a: a, ctx: ctx, cfg: cfg, noHooks: f.noHooks, gitDir: main.Path}
	values := hooks.withState(w, worktree.HookVars(main, w, "", a.env.GOOS), hook.PreRemove, hook.PostRemove)
	preDir := main.Path
	if info, err := os.Stat(w.Path); err == nil && info.IsDir() {
		preDir = w.Path
	}
	if plan.PreHook, err = hooks.plan(hook.PreRemove, values, preDir); err != nil {
		return worktree.RemovePlan{}, worktree.Worktree{}, err
	}
	if plan.PostHook, err = hooks.plan(hook.PostRemove, values, main.Path); err != nil {
		return worktree.RemovePlan{}, worktree.Worktree{}, err
	}
	return plan, main, nil
}

// removeBlocked maps the errors of CheckRemovable to the exit-code
// contract.
func removeBlocked(err error) error {
	var me *worktree.MainWorktreeError
	var le *worktree.LockedError
	var ce *worktree.ContainsError
	switch {
	case errors.As(err, &me):
		return &Error{Code: ExitUsage, Msg: me.Error()}
	case errors.As(err, &le):
		return &Error{Code: ExitBlocked, Msg: le.Error(), Hints: []string{fmt.Sprintf("run 'wt unlock %s' first", le.Name)}}
	case errors.As(err, &ce):
		return &Error{Code: ExitBlocked, Msg: ce.Error(), Hints: []string{fmt.Sprintf("remove %q first", ce.Inner.Name)}}
	}
	return err
}

func mainWorktree(repo *repository) worktree.Worktree {
	for _, w := range repo.worktrees {
		if w.Main {
			return w
		}
	}
	return worktree.Worktree{}
}

// readMerged reads what BranchOutcome needs to know whether the branch of w
// is merged: whether its tip is in the base and in its upstream, and
// whether it is integrated into the base. A base that cannot be used is a
// warning, not an error: only the upstream counts then. An upstream that no
// longer exists does not count, without a warning: a forge deletes the
// branch of a merged pull request.
func (a *app) readMerged(ctx context.Context, dir string, cfg *config.Config, main, w worktree.Worktree) (worktree.Merged, error) {
	var m worktree.Merged
	b, err := a.readBase(ctx, dir, cfg, main)
	if err != nil {
		return m, err
	}
	if b.why != "" {
		a.warn(fmt.Sprintf("cannot tell whether branch %s is merged: %s", w.Branch, b.why))
	}
	if b.commit != "" {
		in, err := git.IsAncestor(ctx, a.git, dir, w.Head, b.commit)
		if err != nil {
			return m, gitError(err)
		}
		m.Base, m.InBase = b.name, in
		if !in && a.canTellIntegrated(ctx, dir) {
			if m.Integrated, err = git.Integrated(ctx, a.git, dir, b.commit, w.Head); err != nil {
				return m, gitError(err)
			}
		}
	}

	up, err := git.Upstream(ctx, a.git, dir, w.Branch)
	if err != nil {
		return m, gitError(err)
	}
	if up != "" {
		commit, err := git.ResolveCommit(ctx, a.git, dir, up)
		switch {
		case errors.Is(err, git.ErrNoRevision):
		case err != nil:
			return m, gitError(err)
		default:
			if m.InUpstream, err = git.IsAncestor(ctx, a.git, dir, w.Head, commit); err != nil {
				return m, gitError(err)
			}
		}
	}
	return m, nil
}

// base is the base a repository's branches are compared with: its name as
// written, the commit it resolves to, or why there is none to use.
type base struct {
	name, commit string
	why          string // set when name or commit is empty
}

// readBase resolves the base of the repository: default_base when it is
// set, otherwise the default branch. It does not warn: each command says
// what it could not do without one.
func (a *app) readBase(ctx context.Context, dir string, cfg *config.Config, main worktree.Worktree) (base, error) {
	name := configString(cfg, "default_base")
	if name == "" {
		branch, ok, err := a.readDefaultBranch(ctx, dir, main)
		if err != nil {
			return base{}, err
		}
		if !ok {
			return base{why: "the repository has no default branch"}, nil
		}
		name = branch
	}
	commit, err := git.ResolveCommit(ctx, a.git, dir, name)
	if errors.Is(err, git.ErrNoRevision) {
		return base{name: name, why: "base not found: " + name}, nil
	}
	if err != nil {
		return base{}, gitError(err)
	}
	return base{name: name, commit: commit}, nil
}

// canTellIntegrated reports whether git can judge integrated branches
// (merge-tree --write-tree, git 2.38), and warns once per run when it
// cannot.
func (a *app) canTellIntegrated(ctx context.Context, dir string) bool {
	v, err := a.gitVersion.Get(ctx, a.git, dir)
	if err == nil && v.AtLeast(2, 38) {
		return true
	}
	a.oldGit.Do(func() {
		if err != nil {
			a.warn("cannot tell integrated branches: " + err.Error())
			return
		}
		a.warn(fmt.Sprintf("cannot tell integrated branches: git %s is older than 2.38", v.Text))
	})
	return false
}

// previewRemove prints what wt remove would do, from the same plan.
func (a *app) previewRemove(plan worktree.RemovePlan) error {
	active := shell.Active(a.env.Getenv)
	if plan.CD != "" && !active {
		a.warnShellGone()
	}
	if a.json {
		return a.writeJSON(removeDocument(plan))
	}
	_, err := a.env.Stdout.Write([]byte(previewRemoveLines(plan, active)))
	return err
}

// previewRemoveLines are the lines of wt remove --dry-run for plan; active
// is whether the shell function is active.
func previewRemoveLines(plan worktree.RemovePlan, active bool) string {
	var b strings.Builder
	previewHook(&b, plan.PreHook)
	fmt.Fprintf(&b, "would remove worktree %s\n", plan.Worktree.Path)
	if plan.Branch != "" {
		b.WriteString(branchLine(plan, true) + "\n")
	}
	if plan.CD != "" && active {
		fmt.Fprintf(&b, "would change directory to %s\n", plan.CD)
	}
	previewHook(&b, plan.PostHook)
	return b.String()
}

// branchLine says what happens to the branch: what would happen under
// --dry-run, what happened otherwise.
func branchLine(plan worktree.RemovePlan, dryRun bool) string {
	deleted, kept := "deleted", "kept"
	if dryRun {
		deleted, kept = "would delete", "would keep"
	}
	switch {
	case plan.DeleteBranch:
		return deleted + " branch " + plan.Branch
	case plan.KeepReason != "":
		return fmt.Sprintf("%s branch %s: %s", kept, plan.Branch, plan.KeepReason)
	}
	return kept + " branch " + plan.Branch
}

// remove carries out the plan: pre-remove, then, from the main worktree,
// the worktree, the branch, the shell, and the output, so that stdout
// stays empty on any error; post-remove last, once the worktree is gone,
// even when its branch could not be deleted. An error after the worktree
// is gone says so. report writes the output: wt remove's own, or wt
// merge's.
func (a *app) remove(ctx context.Context, plan worktree.RemovePlan, main worktree.Worktree, report func(worktree.RemovePlan) error) error {
	// Before leaving the worktree: the hook runs in it.
	if err := a.runBlocking(plan.PreHook); err != nil {
		return err
	}
	path := plan.Worktree.Path
	// The record's id comes from git's entry of the worktree, which the
	// removal deletes.
	record := a.recordOf(ctx, main.Path, plan.Worktree, plan.DiscardRecord)
	// On Windows a directory that is a process's working directory cannot
	// be deleted, and wt may have started inside the worktree. Elsewhere it
	// is not needed, but one code path is tested on every OS. A failure is
	// not fatal: git's own error explains it, on Windows.
	if a.env.Chdir != nil {
		_ = a.env.Chdir(main.Path)
	}
	if err := git.RemoveWorktree(ctx, a.git, main.Path, path, plan.Force); err != nil {
		e := &Error{Code: ExitError, Msg: err.Error()}
		if ge, ok := gitError(err).(*Error); ok {
			e = ge
		}
		if _, err := os.Lstat(path); err == nil {
			e.Hints = append(e.Hints, "the directory is still there: "+path)
		}
		return e
	}

	var failed error
	if plan.DeleteBranch {
		if err := git.DeleteBranch(ctx, a.git, main.Path, plan.Branch); err != nil {
			failed = &Error{Code: ExitError, Msg: fmt.Sprintf("removed worktree %s, but cannot delete branch %s: %s", path, plan.Branch, gitMessage(err))}
		}
	}
	// The directory is gone whatever happened to the branch: the shell must
	// not stay in it.
	if plan.CD != "" {
		if !shell.Active(a.env.Getenv) {
			a.warnShellGone()
		} else if err := shell.WriteDirective(a.env.Getenv(shell.DirectiveVar), plan.CD); err != nil && failed == nil {
			failed = &Error{Code: ExitError, Msg: fmt.Sprintf("removed worktree %s, but cannot write the directive file: %v", path, err)}
		}
	}
	if failed == nil {
		failed = report(plan)
	}
	a.archive(record)
	a.background(plan.PostHook)
	return failed
}

// removed writes what wt remove did to stdout.
func (a *app) removed(plan worktree.RemovePlan) error {
	if a.json {
		return a.writeJSON(removeDocument(plan))
	}
	_, err := a.env.Stdout.Write([]byte(removedLines(plan)))
	return err
}

// removedLines are the lines wt remove prints once it removed plan's
// worktree.
func removedLines(plan worktree.RemovePlan) string {
	out := fmt.Sprintf("removed worktree %s\n", plan.Worktree.Path)
	if plan.Branch != "" {
		out += branchLine(plan, false) + "\n"
	}
	return out
}

// gitMessage is git's own message in err, or err itself.
func gitMessage(err error) string {
	var ce *git.CommandError
	if errors.As(err, &ce) && ce.Stderr != "" {
		return ce.Stderr
	}
	return err.Error()
}

func (a *app) warnShellGone() {
	a.warn("shell integration is not active, so the shell stays in a directory that no longer exists; see 'wt shell init --help'")
}

// removeJSON is the wt.remove.v1 document.
type removeJSON struct {
	Schema        string  `json:"schema"`
	Name          string  `json:"name"`
	Path          string  `json:"path"`
	Branch        *string `json:"branch"`
	BranchDeleted bool    `json:"branch_deleted"`
}

func removeDocument(plan worktree.RemovePlan) removeJSON {
	doc := removeJSON{Schema: "wt.remove.v1", Name: plan.Worktree.Name, Path: plan.Worktree.Path, BranchDeleted: plan.DeleteBranch}
	if plan.Branch != "" {
		doc.Branch = &plan.Branch
	}
	return doc
}
