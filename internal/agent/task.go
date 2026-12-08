package agent

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jMautone/worktree-manager/internal/session"
)

// MaxTask is the size, in bytes, of the longest task an agent starts with:
// well under the 8191 characters of a cmd.exe command line.
const MaxTask = 4000

// CheckTask reports why task cannot be an agent's task: empty, too long,
// with a control character other than a line break or a tab, or starting
// with -, which an agent that takes the task as an argument would read as
// an option.
func CheckTask(task string) error {
	switch {
	case strings.TrimSpace(task) == "":
		return &UsageError{Msg: "the task is empty", Hint: "write what the agent should do"}
	case len(task) > MaxTask:
		return &UsageError{Msg: fmt.Sprintf("the task has %d bytes; the most is %d", len(task), MaxTask), Hint: "put the details in the session's context and point the task to it"}
	case !utf8.ValidString(task):
		return &UsageError{Msg: "the task is not valid UTF-8"}
	case strings.HasPrefix(task, "-"):
		return &UsageError{Msg: fmt.Sprintf("the task %q starts with -, which the agent would read as an option", firstLine(task)), Hint: "start it with a word"}
	}
	for i, r := range task {
		if unicode.IsControl(r) && r != '\n' && r != '\t' && (r != '\r' || !strings.HasPrefix(task[i:], "\r\n")) {
			return &UsageError{Msg: fmt.Sprintf("the task has the control character %U", r)}
		}
	}
	return nil
}

// WithTask is argv, an agent's command, followed by its context arguments
// when the session has a context, and its prompt arguments. An agent
// without prompt takes no task.
func WithTask(argv []string, a Agent, hasContext bool) ([]string, error) {
	if len(a.Prompt) == 0 {
		return nil, &UsageError{
			Msg:  fmt.Sprintf("agent %s takes no task", a.Name),
			Hint: fmt.Sprintf(`set agents.%s.prompt to the arguments that give it one, as in prompt = ["--message", "{%s}"]`, a.Name, session.PromptVar),
		}
	}
	return append(WithContext(argv, a, hasContext), a.Prompt...), nil
}

// TaskForGOOS is task as it reaches the agent on goos: on windows each
// line break is a space, since cmd.exe cannot pass one in an argument.
func TaskForGOOS(task, goos string) string {
	if goos != "windows" {
		return task
	}
	return strings.ReplaceAll(strings.ReplaceAll(task, "\r\n", " "), "\n", " ")
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}
