package cli

import (
	"slices"
	"strings"

	"github.com/jMautone/worktree-manager/internal/session"
	"github.com/jMautone/worktree-manager/internal/shell"
)

// The environment variables of the session-context capability, that an
// agent and a -x command get. None of them is a configuration key.
const (
	envSession     = "WT_SESSION"
	envSessionDir  = "WT_SESSION_DIR"
	envContextFile = "WT_CONTEXT_FILE"
)

// sessionEnv are the session variables of the worktree named name, with
// id in st, of the repository named repo; nil when git has no id for it.
func sessionEnv(repo, name string, st session.Store, id string) map[string]string {
	if id == "" {
		return nil
	}
	return map[string]string{
		envSession:     repo + ":" + name,
		envSessionDir:  st.Dir(id),
		envContextFile: st.ContextPath(id),
	}
}

// addContextFile sets {context_file} in values, for the worktree with id
// in st; nothing when git has no id for it.
func addContextFile(values map[string]string, st session.Store, id string) {
	if id != "" {
		values["context_file"] = st.ContextPath(id)
	}
}

// launchEnviron is the environment of a launch: the child environment of
// wt without the session variables, so that a terminal opened from inside
// a session does not take that session for its own; on windows, names are
// compared ignoring case.
func launchEnviron(environ []string, goos string) []string {
	out := make([]string, 0, len(environ))
	for _, kv := range shell.ChildEnviron(environ, goos) {
		name, _, _ := strings.Cut(kv, "=")
		if !slices.ContainsFunc([]string{envSession, envSessionDir, envContextFile}, func(v string) bool {
			return name == v || goos == "windows" && strings.EqualFold(name, v)
		}) {
			out = append(out, kv)
		}
	}
	return out
}
