package launch

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/jMautone/worktree-manager/internal/process"
)

// Run carries out a, with dir as the working directory and environ as the
// whole environment. A plugin's output, and a preset's opener's, go to
// stderr; a command's go to its log.
func Run(a Action, dir string, environ []string, stderr io.Writer) error {
	switch a.Kind {
	case Detached:
		if err := os.MkdirAll(filepath.Dir(a.Log), 0o755); err != nil {
			return &Error{Msg: fmt.Sprintf("launcher %s: %v", a.Launcher, err)}
		}
		log, err := os.Create(a.Log)
		if err != nil {
			return &Error{Msg: fmt.Sprintf("launcher %s: %v", a.Launcher, err)}
		}
		defer log.Close()
		if err := process.StartDetachedLine(dir, a.Line, environ, log); err != nil {
			return &Error{Msg: fmt.Sprintf("launcher %s: cannot start %s: %v", a.Launcher, a.Program, err)}
		}
		return nil
	case Plugin:
		code, err := process.Run(dir, a.Line, environ, bytes.NewReader(a.Doc), stderr, stderr)
		switch {
		case err != nil:
			return &Error{Msg: fmt.Sprintf("launcher %s: cannot run %s: %v", a.Launcher, a.Program, err)}
		case code != 0:
			return &Error{Msg: fmt.Sprintf("launcher %s: %s exited with %d", a.Launcher, a.Program, code)}
		}
		return nil
	default:
		for _, f := range a.Files {
			if err := writeFile(f); err != nil {
				return &Error{Msg: fmt.Sprintf("launcher %s: %v", a.Launcher, err)}
			}
		}
		code, err := process.Run(dir, a.Line, environ, nil, stderr, stderr)
		switch {
		case err != nil:
			return &Error{Msg: fmt.Sprintf("launcher %s: cannot open the preset %s: %v", a.Launcher, a.Preset, err)}
		case code != 0:
			return &Error{Msg: fmt.Sprintf("launcher %s: the preset %s could not open its terminal (exit code %d)", a.Launcher, a.Preset, code)}
		}
		return nil
	}
}

// writeFile writes f whole or not at all: a temporary file in the same
// directory, renamed over f.Path.
func writeFile(f File) error {
	dir := filepath.Dir(f.Path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".wt-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(f.Content); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), f.Mode); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), f.Path)
}
