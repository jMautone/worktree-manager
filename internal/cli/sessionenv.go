package cli

import (
	"github.com/jMautone/worktree-manager/internal/session"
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
