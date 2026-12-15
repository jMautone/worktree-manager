package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"github.com/jMautone/worktree-manager/internal/agent"
	"github.com/jMautone/worktree-manager/internal/git"
	"github.com/jMautone/worktree-manager/internal/session"
)

// checkTask checks task, the task of --prompt or of a tool, for the agent
// ag that would run it, nil for none: the agents capability, "Task of an
// agent". Every failure is a usage error.
func checkTask(task string, ag *agent.Agent) error {
	err := agent.CheckTask(task)
	if err == nil && ag == nil {
		return &Error{
			Code:  ExitUsage,
			Msg:   "a task needs an agent to run it",
			Hints: []string{"name one with --agent=<name>, or set the agent of the profile"},
		}
	}
	if err == nil {
		_, err = agent.WithTask(nil, *ag, false)
	}
	return taskError(err)
}

// taskError is an error of the agent package as a usage error.
func taskError(err error) error {
	var ue *agent.UsageError
	if errors.As(err, &ue) {
		e := &Error{Code: ExitUsage, Msg: ue.Msg}
		if ue.Hint != "" {
			e.Hints = []string{ue.Hint}
		}
		return e
	}
	return err
}

// taskArgv is the argv of agent a, from base, its command or resume, with
// values: with its context arguments when the session has one, and, when
// task is not "", with its prompt arguments and the task as it reaches the
// agent on goos.
func taskArgv(base []string, a agent.Agent, hasContext bool, task string, values map[string]string, goos string) ([]string, error) {
	if task == "" {
		return agent.Argv(agent.WithContext(base, a, hasContext), values)
	}
	argv, err := agent.WithTask(base, a, hasContext)
	if err != nil {
		return nil, taskError(err)
	}
	values = maps.Clone(values)
	values[session.PromptVar] = agent.TaskForGOOS(task, goos)
	return agent.Argv(argv, values)
}

// taskFile is the path of a new file for a task that goes to another
// terminal, under the git common dir of the repository at dir. It is not
// written yet.
func (a *app) taskFile(ctx context.Context, dir string) (string, error) {
	common, err := git.CommonDir(ctx, a.git, dir)
	if err != nil {
		return "", gitError(err)
	}
	return filepath.Join(common, "wt", "prompts", randomSuffix()+".txt"), nil
}

// launchWithTask runs the launches, as runLaunches does, after writing
// task to file when file is not "": the terminal's wt session run reads
// and deletes it. When a launch fails, the file is deleted.
func (a *app) launchWithTask(steps []launchStep, path string, session func() (json.RawMessage, error), out io.Writer, task, file string) error {
	if file != "" {
		if err := writeTask(file, task); err != nil {
			return &Error{Code: ExitError, Msg: fmt.Sprintf("cannot write the task for the new terminal: %v", err)}
		}
	}
	err := a.runLaunches(steps, path, session, out)
	if err != nil && file != "" {
		_ = os.Remove(file)
	}
	return err
}

// writeTask writes task to file, readable by the user only where the OS
// allows it.
func writeTask(file, task string) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	return os.WriteFile(file, []byte(task), 0o600)
}

// readTask reads the task of --prompt-file and deletes the file, so that
// the task runs once: its text without trailing line breaks.
func readTask(file string) (string, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return "", &Error{Code: ExitError, Msg: fmt.Sprintf("cannot read the task file %s: %v", file, pathReason(err))}
	}
	if err := os.Remove(file); err != nil {
		return "", &Error{Code: ExitError, Msg: fmt.Sprintf("cannot delete the task file %s: %v", file, pathReason(err))}
	}
	return strings.TrimRight(string(b), "\r\n"), nil
}

// pathReason is the reason of a file error, without the path it names.
func pathReason(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	return err
}
