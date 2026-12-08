package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Scenarios "Serve and stop", "Revision 2025-11-25" and "Revision
// 2026-07-28" of mcp-server, with the real binary as the client's
// subprocess.
func TestMCPServeProcess(t *testing.T) {
	for _, version := range []string{"2025-06-18", "2025-11-25", "2026-07-28"} {
		t.Run(version, func(t *testing.T) {
			sb, repo, _ := hookRepo(t)
			cmd := exec.Command(filepath.Join(binDir, exeName()), "mcp", "serve")
			cmd.Dir = repo
			cmd.Env = sb.Environ()
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			cs, err := sdk.NewClient(&sdk.Implementation{Name: "e2e", Version: "1"}, nil).
				Connect(ctx, &sdk.CommandTransport{Command: cmd}, &sdk.ClientSessionOptions{ProtocolVersion: version})
			if err != nil {
				t.Fatalf("connect: %v\nstderr:\n%s", err, stderr.String())
			}

			init := cs.InitializeResult()
			if init.ProtocolVersion != version || init.ServerInfo.Name != "wt" || init.ServerInfo.Version != e2eVersion {
				t.Errorf("initialize %s %+v", init.ProtocolVersion, init.ServerInfo)
			}
			if version == "2026-07-28" {
				d, err := cs.Discover(ctx, nil)
				if err != nil {
					t.Fatal(err)
				}
				info, _ := json.Marshal(d.Meta)
				if !slices.Contains(d.SupportedVersions, version) || !strings.Contains(string(info), `"wt"`) {
					t.Errorf("discover %v %s", d.SupportedVersions, info)
				}
			}

			tools, err := cs.ListTools(ctx, nil)
			if err != nil || len(tools.Tools) != 10 {
				t.Fatalf("tools %v, %v", tools, err)
			}
			res, err := cs.CallTool(ctx, &sdk.CallToolParams{Name: "get_session", Arguments: map[string]any{"target": "feat"}})
			if err != nil || res.IsError {
				t.Fatalf("get_session %v, %v", res, err)
			}
			if doc, _ := res.StructuredContent.(map[string]any); doc["name"] != "feat" || doc["schema"] != "wt.session.v1" {
				t.Errorf("get_session %v", res.StructuredContent)
			}
			res, err = cs.CallTool(ctx, &sdk.CallToolParams{Name: "append_session_note", Arguments: map[string]any{"target": "feat", "text": "from " + version}})
			if err != nil || res.IsError {
				t.Fatalf("append_session_note %v, %v", res, err)
			}
			read, err := cs.ReadResource(ctx, &sdk.ReadResourceParams{URI: "wt://session/repo/feat/journal"})
			if err != nil {
				t.Fatal(err)
			}
			if text := read.Contents[0].Text; !strings.HasSuffix(text, " from "+version+"\n") {
				t.Errorf("journal %q", text)
			}

			// Closing stdin stops the server with exit code 0.
			if err := cs.Close(); err != nil {
				t.Errorf("close: %v\nstderr:\n%s", err, stderr.String())
			}
			if code := cmd.ProcessState.ExitCode(); code != 0 {
				t.Errorf("exit code %d", code)
			}
			if stderr.Len() != 0 {
				t.Errorf("stderr %q", stderr.String())
			}
		})
	}
}

// What the server writes to stdout is only protocol messages, and the
// answers to requests a client wrote before closing stdin all arrive.
func TestMCPServeStdout(t *testing.T) {
	sb, repo, _ := hookRepo(t)
	in := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"list_sessions","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"get_session","arguments":{"target":"nope"}}}`,
	}, "\n") + "\n"
	cmd := exec.Command(filepath.Join(binDir, exeName()), "mcp", "serve")
	cmd.Dir = repo
	cmd.Env = sb.Environ()
	cmd.Stdin = strings.NewReader(in)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("%v\nstderr:\n%s", err, stderr.String())
	}
	answered := map[float64]bool{}
	for _, line := range strings.Split(strings.TrimSuffix(stdout.String(), "\n"), "\n") {
		var m struct {
			JSONRPC string          `json:"jsonrpc"`
			ID      float64         `json:"id"`
			Result  json.RawMessage `json:"result"`
		}
		if err := json.Unmarshal([]byte(line), &m); err != nil || m.JSONRPC != "2.0" {
			t.Fatalf("not a protocol message: %q", line)
		}
		if m.Result != nil {
			answered[m.ID] = true
		}
	}
	for id := 1.0; id <= 4; id++ {
		if !answered[id] {
			t.Errorf("no answer to %v in\n%s", id, stdout.String())
		}
	}
	if !strings.Contains(stdout.String(), `"protocolVersion":"2025-06-18"`) {
		t.Errorf("revision 2025-06-18 not answered:\n%s", stdout.String())
	}
}

// Scenarios "Create a session with a task" and "Close with confirm" of
// mcp-server with the real binary: create_session opens a command launcher
// that runs git-wt session run, which runs the agent with the task, and
// close_session removes the worktree.
func TestMCPOrchestrationProcess(t *testing.T) {
	sb, repo, _ := hookRepo(t)
	record := sb.Path("env.txt")
	userConfig(t, sb, strings.Join([]string{
		"fetch_before_create = false",
		"[launchers.run]", `command = ["{argv}"]`,
		"[agents.envtest]", "command = [" + strconv.Quote(recordEnv) + ", " + strconv.Quote(record) + "]",
		`prompt = ["{prompt}"]`,
		"[hooks]", `post-remove = ["echo bye"]`,
	}, "\n")+"\n")
	sb.Setenv("WT_MCP_TOOLS", "read,sessions,orchestration")
	cmd := exec.Command(filepath.Join(binDir, exeName()), "mcp", "serve")
	cmd.Dir = repo
	cmd.Env = sb.Environ()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cs, err := sdk.NewClient(&sdk.Implementation{Name: "e2e", Version: "1"}, nil).
		Connect(ctx, &sdk.CommandTransport{Command: cmd}, &sdk.ClientSessionOptions{ProtocolVersion: "2025-11-25"})
	if err != nil {
		t.Fatalf("connect: %v\nstderr:\n%s", err, stderr.String())
	}
	defer cs.Close()

	res, err := cs.CallTool(ctx, &sdk.CallToolParams{Name: "create_session", Arguments: map[string]any{
		"name": "new", "launcher": "run", "agent": "envtest", "prompt": "fix it",
	}})
	if err != nil || res.IsError {
		t.Fatalf("create_session %v, %v\nstderr:\n%s", res, err, stderr.String())
	}
	waitFor(t, "the agent to record its environment", func() bool {
		b, _ := os.ReadFile(record)
		return strings.Contains(string(b), "\n--\n") || strings.Contains(string(b), "\r\n--\r\n")
	})
	b, _ := os.ReadFile(record)
	if !strings.Contains(strings.ToUpper(string(b)), "WT_SESSION=REPO:NEW") {
		t.Errorf("the agent's environment:\n%s", b)
	}
	entries, _ := os.ReadDir(sb.Path("repo", ".git", "wt", "prompts"))
	if len(entries) != 0 {
		t.Errorf("the task file was not deleted: %v", entries)
	}

	// On Windows, the launched terminal may still hold the directory for a
	// moment after the agent ends.
	var doc map[string]any
	waitFor(t, "close_session to remove the worktree", func() bool {
		res, err := cs.CallTool(ctx, &sdk.CallToolParams{Name: "close_session", Arguments: map[string]any{"target": "new", "confirm": true}})
		if err != nil {
			t.Fatal(err)
		}
		doc, _ = res.StructuredContent.(map[string]any)
		return !res.IsError
	})
	if doc["schema"] != "wt.remove.v1" || doc["dry_run"] != false || doc["branch_deleted"] != true {
		t.Errorf("close_session %v", doc)
	}
	if fileExists(sb.Path("repo.worktrees", "new")) {
		t.Error("the worktree new is still there")
	}
	// post-remove runs in the background, with its output in its log.
	log := sb.Path("repo", ".git", "wt", "logs", "new", "post-remove.log")
	waitFor(t, "the post-remove log", func() bool {
		b, _ := os.ReadFile(log)
		return strings.Contains(string(b), "bye")
	})
}
