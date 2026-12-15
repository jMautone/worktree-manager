package launch

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/jMautone/worktree-manager/internal/config"
	"github.com/jMautone/worktree-manager/internal/process"
	"github.com/jMautone/worktree-manager/internal/template"
)

// Agent is the agent a session's terminal runs.
type Agent struct {
	Name  string // "" for no agent
	Fresh bool   // its command instead of its resume
	// PromptFile is the file of the task the agent starts with, "" for
	// none; a task implies Fresh.
	PromptFile string
}

// SessionArgv is the argv a terminal runs for the session of the worktree
// at path: self, the absolute path of the running git-wt, with -C path and
// session run @, and the agent explicitly, so that the new terminal neither
// resolves a name again nor depends on the record. A task goes in a file,
// not in the argv: a terminal's command line may not carry it intact.
func SessionArgv(self, path string, a Agent) []string {
	argv := []string{self, "-C", path, "session", "run", "@"}
	switch {
	case a.Name == "":
		argv = append(argv, "--no-agent")
	case a.PromptFile != "":
		argv = append(argv, "--agent="+a.Name, "--fresh", "--prompt-file="+a.PromptFile)
	case a.Fresh:
		argv = append(argv, "--agent="+a.Name, "--fresh")
	default:
		argv = append(argv, "--agent="+a.Name)
	}
	return argv
}

// Title is the title of a session's launch: <repo>:<name>.
func Title(repo, name string) string {
	return repo + ":" + name
}

// argvElement matches an element of a command that is only {argv}.
var argvElement = regexp.MustCompile(`^\{\s*argv\s*\}$`)

func isArgv(s string) bool { return argvElement.MatchString(s) }

// Env is what a preset needs to know about the machine: the OS, its
// directories and a random suffix for a temporary file.
type Env struct {
	GOOS    string
	Home    string // the user's home directory
	AppData string // %APPDATA%, on windows
	TempDir string // the system's temporary directory
	Suffix  string // random, for the name of a temporary file
}

// Request is everything a launch decides with.
type Request struct {
	Launcher Launcher
	Mode     Mode
	// Values are the variables of the launcher's command: those of the
	// hooks of cd, with title.
	Values map[string]string
	// Argv is the session's argv, for ModeTerminal; nil for ModeEditor.
	Argv []string
	// Session is the wt.session.v1 document, for a plugin.
	Session json.RawMessage
	// Log is where a command's output goes.
	Log string
	Env Env
}

// Kind is how an action launches.
type Kind int

const (
	// Detached starts Line through the interpreter, detached, and does not
	// wait for it.
	Detached Kind = iota
	// Plugin runs Line, a wt-launch-<x>, with Doc on its standard input,
	// and waits for its exit code.
	Plugin
	// Preset writes Files, then runs Line, which asks the terminal to
	// open, and waits for it.
	Preset
)

// File is a file a preset writes before it opens its terminal.
type File struct {
	Path    string
	Content string
	Mode    os.FileMode
}

// Action is a launch, decided.
type Action struct {
	Launcher string
	Kind     Kind
	Title    string
	// Line is the interpreter's command line that launches.
	Line string
	// Program is what must be found before anything is done: the
	// command's program, or wt-launch-<x>; "" for a preset.
	Program string
	Preset  string
	Files   []File
	Log     string
	Doc     []byte
}

// Plan decides what launching r does.
func Plan(r Request) (Action, error) {
	l := r.Launcher
	a := Action{Launcher: l.Name, Title: r.Values["title"]}
	argv := r.Argv
	if r.Mode == ModeEditor {
		argv = nil
	}
	switch {
	case len(l.Command) > 0:
		words, err := renderCommand(l.Command, r.Values, argv)
		if err != nil {
			return Action{}, fmt.Errorf("launchers.%s.command: %w", l.Name, err)
		}
		a.Kind, a.Program, a.Log = Detached, words[0], r.Log
		a.Line = process.ArgvLine(r.Env.GOOS, words)
	case l.Plugin != "":
		doc, err := document(l.Name, r.Values, argv, r.Session)
		if err != nil {
			return Action{}, err
		}
		a.Kind, a.Program, a.Doc = Plugin, "wt-launch-"+l.Plugin, doc
		a.Line = process.ArgvLine(r.Env.GOOS, []string{a.Program})
	default:
		a.Kind, a.Preset = Preset, l.Preset
		if !Available(l.Preset, r.Env.GOOS) {
			return a, nil // Preflight reports it
		}
		if err := planPreset(&a, r.Values["path"], argv, r); err != nil {
			return Action{}, err
		}
	}
	return a, nil
}

// renderCommand renders each element of a command, replacing an element
// {argv} with the elements of argv.
func renderCommand(cmd []string, values map[string]string, argv []string) ([]string, error) {
	var words []string
	for _, src := range cmd {
		if isArgv(src) {
			words = append(words, argv...)
			continue
		}
		t, err := template.ParseVars(src, config.LauncherVars())
		if err != nil {
			return nil, err
		}
		words = append(words, t.Render(values))
	}
	return words, nil
}

// Doc is the wt.launch.v1 document a plugin receives.
type Doc struct {
	Schema   string            `json:"schema"`
	Launcher string            `json:"launcher"`
	Path     string            `json:"path"`
	Title    string            `json:"title"`
	Argv     []string          `json:"argv"`
	Env      map[string]string `json:"env"`
	Session  json.RawMessage   `json:"session"`
}

func document(name string, values map[string]string, argv []string, session json.RawMessage) ([]byte, error) {
	if argv == nil {
		argv = []string{}
	}
	if session == nil {
		session = json.RawMessage("null")
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	err := enc.Encode(Doc{
		Schema:   "wt.launch.v1",
		Launcher: name,
		Path:     values["path"],
		Title:    values["title"],
		Argv:     argv,
		Env:      map[string]string{},
		Session:  session,
	})
	return b.Bytes(), err
}

// Error is a launch that cannot be done or that failed: exit code 1.
type Error struct{ Msg string }

func (e *Error) Error() string { return e.Msg }

// Preflight checks, before anything is created, moved or run, that the
// action can be attempted: its preset is available on goos, and its
// program, or its plugin, is found by lookPath.
func Preflight(a Action, goos string, lookPath func(string) (string, error)) error {
	switch a.Kind {
	case Preset:
		if !Available(a.Preset, goos) {
			return &Error{Msg: fmt.Sprintf("launcher %s: the preset %s is not available on %s", a.Launcher, a.Preset, osName(goos))}
		}
	case Plugin:
		if _, err := lookPath(a.Program); err != nil {
			return &Error{Msg: fmt.Sprintf("launcher %s: %s is not in PATH", a.Launcher, a.Program)}
		}
	case Detached:
		if _, err := lookPath(a.Program); err != nil {
			return &Error{Msg: fmt.Sprintf("launcher %s: cannot find the program %s", a.Launcher, a.Program)}
		}
	}
	return nil
}

func osName(goos string) string {
	switch goos {
	case "darwin":
		return "macOS"
	case "windows":
		return "Windows"
	case "linux":
		return "Linux"
	}
	return goos
}

// quoteWord writes one word for goos's interpreter.
func quoteWord(goos, w string) string {
	return process.ArgvLine(goos, []string{w})
}

// pwshQuote writes w between PowerShell's single quotes, inside which only
// ' is special, written ”.
func pwshQuote(w string) string {
	return "'" + strings.ReplaceAll(w, "'", "''") + "'"
}

// yamlString writes s as a YAML scalar: a JSON string, which YAML reads as
// a double-quoted scalar.
func yamlString(s string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return strings.TrimSuffix(b.String(), "\n")
}
