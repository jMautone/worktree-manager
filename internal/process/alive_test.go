package process

import (
	"os"
	"os/exec"
	"runtime"
	"testing"
)

func TestAlive(t *testing.T) {
	if !Alive(os.Getpid()) {
		t.Error("Alive(own pid) = false")
	}
	for _, pid := range []int{0, -1} {
		if Alive(pid) {
			t.Errorf("Alive(%d) = true", pid)
		}
	}
	name, args := "sh", []string{"-c", "exit 0"}
	if runtime.GOOS == "windows" {
		name, args = "cmd.exe", []string{"/c", "exit 0"}
	}
	cmd := exec.Command(name, args...)
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if Alive(cmd.Process.Pid) {
		t.Errorf("Alive(%d) = true for a child that exited and was waited for", cmd.Process.Pid)
	}
}

func TestRunStartedReportsPID(t *testing.T) {
	line := "exit 5"
	pid := 0
	code, err := RunStarted(t.TempDir(), line, os.Environ(), nil, nil, nil, func(p int) { pid = p })
	if err != nil || code != 5 {
		t.Fatalf("RunStarted = %d, %v", code, err)
	}
	if pid <= 0 || pid == os.Getpid() {
		t.Errorf("pid %d", pid)
	}
	if Alive(pid) {
		t.Errorf("the interpreter %d is alive after it exited", pid)
	}
}
