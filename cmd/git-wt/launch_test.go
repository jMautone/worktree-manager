package main

import (
	"os"
	"strconv"
	"strings"
	"testing"
)

// Scenario "Agent of the launched session" of launchers, and the task of
// --prompt through the file of the terminal: a command launcher that runs
// the session's argv, which runs git-wt session run, which runs the agent.
func TestLaunchedSessionAgent(t *testing.T) {
	sb, repo, _ := hookRepo(t)
	record := sb.Path("env.txt")
	userConfig(t, sb, strings.Join([]string{
		"fetch_before_create = false",
		"[launchers.run]", `command = ["{argv}"]`,
		"[agents.envtest]", "command = [" + strconv.Quote(recordEnv) + ", " + strconv.Quote(record) + "]",
		`prompt = ["{prompt}"]`,
	}, "\n")+"\n")
	sb.Setenv("WT_SESSION", "repo:lead")
	sb.Setenv("WT_CONTEXT_FILE", sb.Path("lead-context.md"))

	r := wt(t, sb, repo, "create", "new", "--in", "run", "--agent=envtest", "--prompt=fix it")
	if r.code != 0 {
		t.Fatalf("exit %d\nstderr: %s", r.code, r.stderr)
	}
	waitFor(t, "the agent to record its environment", func() bool {
		b, _ := os.ReadFile(record)
		return strings.Contains(string(b), "\n--\n") || strings.Contains(string(b), "\r\n--\r\n")
	})
	b, _ := os.ReadFile(record)
	env := map[string]string{}
	for _, kv := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n") {
		if k, v, ok := strings.Cut(kv, "="); ok {
			env[strings.ToUpper(k)] = v
		}
	}
	if env["WT_SESSION"] != "repo:new" {
		t.Errorf("WT_SESSION = %q, want repo:new", env["WT_SESSION"])
	}
	if strings.Contains(env["WT_CONTEXT_FILE"], "lead-context") {
		t.Errorf("WT_CONTEXT_FILE = %q, the lead's", env["WT_CONTEXT_FILE"])
	}
	entries, _ := os.ReadDir(sb.Path("repo", ".git", "wt", "prompts"))
	if len(entries) != 0 {
		t.Errorf("the task file was not deleted: %v", entries)
	}
}
