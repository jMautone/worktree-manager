package cli_test

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// A command launcher whose program is a .cmd found through PATH and
// PATHEXT starts, detached, and writes its log; a plugin wt-launch-x.cmd
// receives the wt.launch.v1 document on its standard input.
func TestLaunchersOnWindows(t *testing.T) {
	h := newHarness(t)
	repo, _ := cloneRepo(h)
	bin := h.sb.Path("bin")
	out := h.sb.Path("ed.txt")
	doc := h.sb.Path("doc.json")
	h.sb.WriteFile(filepath.Join(bin, "fakeed.cmd"), "@echo off\r\necho editor %1\r\necho %1> \""+out+"\"\r\n")
	h.sb.WriteFile(filepath.Join(bin, "wt-launch-x.cmd"), "@echo off\r\nfindstr \"^\" > \""+doc+"\"\r\n")
	h.sb.Setenv("PATH", bin+";"+h.sb.Getenv("PATH"))
	h.userConfig("[launchers.ed]\ncommand = [\"fakeed\", \"{path}\"]\n[launchers.x]\nplugin = \"x\"\n")

	r := h.run("create", "feat", "--editor=ed", "--no-cd")
	r.mustCode(t, 0)
	path := createdPath(t, r.stdout)
	if !strings.HasSuffix(r.stdout, "launched repo:feat in ed\n") {
		t.Errorf("stdout:\n%s", r.stdout)
	}
	waitContains(t, out, path)
	waitContains(t, filepath.Join(repo, ".git", "wt", "logs", "feat", "launch.log"), "editor")

	r = h.run("create", "fix", "--in", "x", "--no-cd")
	r.mustCode(t, 0)
	var got struct {
		Schema string
		Argv   []string
	}
	if err := json.Unmarshal([]byte(fileText(t, doc)), &got); err != nil {
		t.Fatalf("document: %v\n%s", err, fileText(t, doc))
	}
	if got.Schema != "wt.launch.v1" || len(got.Argv) == 0 || got.Argv[len(got.Argv)-1] != "--no-agent" || !strings.HasSuffix(strings.ToLower(got.Argv[0]), ".exe") {
		t.Errorf("document %+v", got)
	}
}
