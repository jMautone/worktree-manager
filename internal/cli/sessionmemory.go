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
	"github.com/jMautone/worktree-manager/internal/process"
	"github.com/jMautone/worktree-manager/internal/session"
	"github.com/jMautone/worktree-manager/internal/shell"
	"github.com/jMautone/worktree-manager/internal/worktree"
)

const sessionNoteLong = `Add a note to a session's journal, or print the journal.

The journal is journal.md, next to the session's record under the
repository's .git/wt/sessions: one line per note, "- <time> <text>", with
the local time and its offset, as in

  - 2026-12-06T00:10:42-03:00 token test written

Notes are only added; to fix one, edit the file. Without <text>, print
the journal, or nothing when the session has none. <text> is one line: it
cannot be empty or hold a line break or another control character.

<target> is resolved as in "wt mark": a worktree of the current repository
or, if none matches, of another repository under the roots in repos_root;
<repo>:<name> names one of a given repository, @ the current worktree and ^
the main one. "wt remove" and "wt merge" archive the journal with the rest
of the record.`

const sessionEditLong = `Edit a session's context in git's editor, in this terminal.

The context is context.md, next to the session's record under the
repository's .git/wt/sessions: the goal, the decisions, the next step and
the links of the session, under four headings:

  ## Goal
  ## Decisions
  ## Next step
  ## Links

A session has no context until you write one: wt session edit opens the
template, and saving it unchanged, or empty, leaves the session without
context (and deletes the one it had). The first line under "## Next step"
is the "next" line of the brief of "wt resume" and "wt session show".

The editor is git's, as "git var GIT_EDITOR" names it: GIT_EDITOR,
core.editor, VISUAL, EDITOR, or vi. It edits a copy; context.md changes
only when the editor exits with 0. It needs a terminal: without one, add a
note with "wt session note".

An agent that wt starts finds the context in WT_CONTEXT_FILE, or as
{context_file} in its command. The claude preset adds it to Claude Code's
system prompt with --append-system-prompt-file when the session has a
context. A conversation resumed with --continue keeps the system prompt it
started with, so a context edited later reaches a new conversation, or an
agent that reads the file.

<target> is resolved as in "wt mark".`

// memoryTarget is the session that wt session note or wt session edit
// acts on: the resolution, its configuration, and the worktree with its id
// in its repository's store.
type memoryTarget struct {
	res resolved
	cfg *config.Config
	stateTarget
}

// resolveMemory resolves target from dir as wt mark does. A worktree git
// has no entry for has no session to keep memory in.
func (a *app) resolveMemory(ctx context.Context, dir, target string) (memoryTarget, error) {
	res, cfg, err := a.resolve(ctx, dir, target, modeWorktree)
	if err != nil {
		return memoryTarget{}, err
	}
	st, err := a.stateStore(ctx, res.GitDir)
	if err != nil {
		return memoryTarget{}, err
	}
	wts := []worktree.Worktree{*res.Worktree}
	if err := a.assignIDs(st, wts); err != nil {
		return memoryTarget{}, err
	}
	t := memoryTarget{res: res, cfg: cfg, stateTarget: stateTarget{w: wts[0], store: st}}
	if t.w.ID == "" {
		return memoryTarget{}, fmt.Errorf("git has no record of the worktree %s in %s", t.w.Path, st.Common)
	}
	return t, nil
}

// writeMemoryDocument prints the session's wt.session.v1 document.
func (a *app) writeMemoryDocument(ctx context.Context, t memoryTarget) error {
	v, err := a.memorySession(ctx, t)
	if err != nil {
		return err
	}
	return a.writeJSON(sessionDocument(v))
}

// memorySession reads the session of t, as wt session show does, to build
// its document after a change to its memory.
func (a *app) memorySession(ctx context.Context, t memoryTarget) (sessionView, error) {
	return a.readSession(ctx, t.cfg, t.res.Repo, t.res.GitDir, t.w, t.res.Other)
}

func (a *app) sessionNoteCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "note <target> [<text>]",
		Short: "Add a note to a session's journal, or print it",
		Long:  sessionNoteLong,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 2 {
				return usageError(cmd, fmt.Sprintf("unexpected argument %q for %q", args[2], cmd.CommandPath()))
			}
			return exactArgs("target")(cmd, args[:min(len(args), 1)])
		},
		// The second argument, the text, is free: nothing is offered.
		ValidArgsFunction: a.completeTargets(modeWorktree, anyWorktree),
		RunE: action(func(cmd *cobra.Command, args []string) error {
			if len(args) > 1 {
				if err := validNote(args[1]); err != nil {
					return err
				}
			}
			return a.note(cmd.Context(), args)
		}),
	}
}

func (a *app) note(ctx context.Context, args []string) error {
	dir, err := a.workdir()
	if err != nil {
		return err
	}
	if len(args) == 1 {
		t, err := a.resolveMemory(ctx, dir, args[0])
		if err != nil {
			return err
		}
		if a.json {
			return a.writeMemoryDocument(ctx, t)
		}
		data, err := os.ReadFile(t.store.JournalPath(t.w.ID))
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		_, err = a.env.Stdout.Write(data)
		return err
	}
	t, err := a.noteOp(ctx, dir, args[0], args[1], a.dryRun)
	if err != nil {
		return err
	}
	if a.json {
		return a.writeMemoryDocument(ctx, t)
	}
	line := fmt.Sprintf("noted worktree %s", t.w.Path)
	if a.dryRun {
		line = "would note worktree " + t.w.Path
	}
	_, err = fmt.Fprintln(a.env.Stdout, line)
	return err
}

// validNote rejects a note that is empty or that a journal line cannot
// hold, as a usage error.
func validNote(text string) error {
	switch err := session.ValidText(text); {
	case text == "":
		return &Error{Code: ExitUsage, Msg: "empty note"}
	case err != nil:
		return &Error{Code: ExitUsage, Msg: "invalid note: " + err.Error()}
	}
	return nil
}

// noteOp adds text as a note, with the local time, to the journal of the
// session target names, resolved from dir. dryRun writes nothing. The
// text is checked before anything is read.
func (a *app) noteOp(ctx context.Context, dir, target, text string, dryRun bool) (memoryTarget, error) {
	if err := validNote(text); err != nil {
		return memoryTarget{}, err
	}
	t, err := a.resolveMemory(ctx, dir, target)
	if err != nil {
		return memoryTarget{}, err
	}
	if !dryRun {
		if err := t.store.AppendNote(t.w.ID, session.Note(a.now().Local(), text)); err != nil {
			return memoryTarget{}, stateError(err)
		}
	}
	return t, nil
}

// contextOp replaces the body of the section of the context of the
// session target names, resolved from dir as wt session note resolves
// it, with text (see session.ReplaceSection). The context is born from the
// template, and deleted when it is left Blank.
func (a *app) contextOp(ctx context.Context, dir, target, section, text string) (memoryTarget, error) {
	heading, ok := session.SectionHeading(section)
	if !ok {
		return memoryTarget{}, &Error{
			Code:  ExitUsage,
			Msg:   fmt.Sprintf("unknown section %q", section),
			Hints: []string{"the sections are " + strings.Join(session.SectionNames, ", ")},
		}
	}
	if err := validContextText(text); err != nil {
		return memoryTarget{}, err
	}
	t, err := a.resolveMemory(ctx, dir, target)
	if err != nil {
		return memoryTarget{}, err
	}
	if _, err := t.store.UpdateContext(t.w.ID, func(old string) string {
		return session.ReplaceSection(old, heading, text)
	}); err != nil {
		return memoryTarget{}, stateError(err)
	}
	return t, nil
}

// validContextText rejects, as a usage error, a text for a section of a
// context with a control character other than a line break or a tab.
func validContextText(text string) error {
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if err := session.ValidText(strings.ReplaceAll(line, "\t", " ")); err != nil {
			return &Error{Code: ExitUsage, Msg: "invalid text: " + err.Error()}
		}
	}
	return nil
}

func (a *app) sessionEditCommand() *cobra.Command {
	return &cobra.Command{
		Use:               "edit <target>",
		Short:             "Edit a session's context in git's editor",
		Long:              sessionEditLong,
		Args:              exactArgs("target"),
		ValidArgsFunction: a.completeTargets(modeWorktree, anyWorktree),
		RunE: action(func(cmd *cobra.Command, args []string) error {
			return a.edit(cmd.Context(), args[0])
		}),
	}
}

func (a *app) edit(ctx context.Context, target string) error {
	dir, err := a.workdir()
	if err != nil {
		return err
	}
	t, err := a.resolveMemory(ctx, dir, target)
	if err != nil {
		return err
	}
	path := t.store.ContextPath(t.w.ID)
	if !a.env.StdinTTY || !a.env.IsTTY {
		return &Error{
			Code:  ExitUsage,
			Msg:   "wt session edit needs a terminal for the editor",
			Hints: []string{fmt.Sprintf("to add a note without an editor, run: wt session note %s <text>", target)},
		}
	}
	if a.dryRun {
		if a.json {
			return a.writeMemoryDocument(ctx, t)
		}
		_, err := fmt.Fprintln(a.env.Stdout, "would edit context "+path)
		return err
	}
	old, _, err := t.store.ReadContext(t.w.ID)
	if err != nil {
		return fmt.Errorf("cannot read %s: %w", path, pathless(err))
	}
	content := old
	if content == "" {
		content = session.Template
	}
	tmp, err := os.MkdirTemp("", "wt-context-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	file := filepath.Join(tmp, session.ContextFile)
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		return err
	}
	editor, err := a.gitEditor(ctx, t.w.Path)
	if err != nil {
		return err
	}
	if err := a.runEditor(t.w.Path, editor, file); err != nil {
		return err
	}
	edited, err := os.ReadFile(file)
	if err != nil {
		return fmt.Errorf("cannot read the edited context: %w", pathless(err))
	}
	r, err := t.store.WriteContext(t.w.ID, string(edited))
	if err != nil {
		return stateError(err)
	}
	if a.json {
		return a.writeMemoryDocument(ctx, t)
	}
	verb := map[session.ContextResult]string{
		session.ContextUpdated:   "updated context",
		session.ContextDeleted:   "deleted context",
		session.ContextUnchanged: "context unchanged",
	}[r]
	_, err = fmt.Fprintln(a.env.Stdout, verb+" "+path)
	return err
}

// gitEditor is the command line of git's editor, as git var GIT_EDITOR
// prints it in dir.
func (a *app) gitEditor(ctx context.Context, dir string) (string, error) {
	out, err := a.git.Run(ctx, dir, "var", "GIT_EDITOR")
	if err != nil {
		return "", &Error{Code: ExitError, Msg: "cannot find git's editor: " + firstGitLine(err)}
	}
	editor := strings.TrimSpace(string(out))
	if editor == "" {
		return "", &Error{Code: ExitError, Msg: "git names no editor", Hints: []string{"set one with: git config --global core.editor <editor>"}}
	}
	return editor, nil
}

// runEditor runs editor on file, in dir, in the foreground: on macOS and
// Linux as git does, sh -c '<editor> "$@"' with file as its argument; on
// Windows, through the interpreter of -x commands, with file quoted.
func (a *app) runEditor(dir, editor, file string) error {
	env := shell.ChildEnviron(a.env.Environ, a.env.GOOS)
	var code int
	var err error
	if a.env.GOOS == "windows" {
		code, err = runCommand(dir, editor+` "`+file+`"`, env, a.env.Stdin, a.env.Stdout, a.env.Stderr, nil)
	} else {
		code, err = runEditorArgv(dir, []string{"/bin/sh", "-c", editor + ` "$@"`, editor, file}, env, a.env.Stdin, a.env.Stdout, a.env.Stderr)
	}
	if err != nil {
		return &Error{Code: ExitError, Msg: fmt.Sprintf("cannot run the editor %s: %v; the context is unchanged", editor, err)}
	}
	if code != 0 {
		return &Error{Code: ExitError, Msg: fmt.Sprintf("the editor %s exited with %d; the context is unchanged", editor, code)}
	}
	return nil
}

// runEditorArgv runs the editor on macOS and Linux; tests may replace it.
var runEditorArgv = process.RunArgv

// pathless is err without the path that a *fs.PathError repeats.
func pathless(err error) error {
	var pe *os.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	return err
}
