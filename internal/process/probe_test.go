package process

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TestProbeHelper is the program the probe tests run: the test binary
// itself, doing what WT_PROBE_HELPER says. It does nothing in a normal run.
func TestProbeHelper(t *testing.T) {
	switch os.Getenv("WT_PROBE_HELPER") {
	case "":
		return
	case "version":
		fmt.Println()
		fmt.Println("  fake 1.2.3  ")
		os.Exit(0)
	case "fail":
		fmt.Fprintln(os.Stderr, "node 18 is too old")
		os.Exit(3)
	case "env":
		fmt.Println(os.Getenv("FAKE_HOME"))
		os.Exit(0)
	case "sleep":
		time.Sleep(time.Minute)
		os.Exit(0)
	case "child":
		// A child that inherits the pipes and outlives this process.
		cmd := exec.Command(os.Args[0], "-test.run=^TestProbeHelper$")
		cmd.Env = append(os.Environ(), "WT_PROBE_HELPER=sleep")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Start(); err != nil {
			os.Exit(9)
		}
		time.Sleep(time.Minute)
		os.Exit(0)
	case "loud":
		fmt.Print(strings.Repeat("x", ProbeLimit+100))
		os.Exit(0)
	}
}

func probe(t *testing.T, mode string, timeout time.Duration, extra ...string) (ProbeResult, error) {
	t.Helper()
	env := append(os.Environ(), "WT_PROBE_HELPER="+mode)
	env = append(env, extra...)
	return Probe(context.Background(), os.Args[0], []string{os.Args[0], "-test.run=^TestProbeHelper$"}, t.TempDir(), env, timeout)
}

func TestProbe(t *testing.T) {
	t.Run("exit 0 with output", func(t *testing.T) {
		r, err := probe(t, "version", 10*time.Second)
		if err != nil || r.TimedOut || r.Code != 0 || !strings.Contains(string(r.Stdout), "fake 1.2.3") {
			t.Errorf("result %+v, err %v", r, err)
		}
	})
	t.Run("exit 3 with stderr", func(t *testing.T) {
		r, err := probe(t, "fail", 10*time.Second)
		if err != nil || r.Code != 3 || !strings.Contains(string(r.Stderr), "node 18 is too old") {
			t.Errorf("result %+v, err %v", r, err)
		}
	})
	t.Run("environment", func(t *testing.T) {
		r, err := probe(t, "env", 10*time.Second, "FAKE_HOME=/opt/fake")
		if err != nil || strings.TrimSpace(string(r.Stdout)) != "/opt/fake" {
			t.Errorf("result %+v, err %v", r, err)
		}
	})
	t.Run("program that does not exist", func(t *testing.T) {
		_, err := Probe(context.Background(), "/no/such/program", []string{"x"}, t.TempDir(), nil, time.Second)
		if err == nil {
			t.Error("no error")
		}
	})
	t.Run("output is limited", func(t *testing.T) {
		r, err := probe(t, "loud", 10*time.Second)
		if err != nil || r.Code != 0 || len(r.Stdout) != ProbeLimit {
			t.Errorf("stdout %d bytes, code %d, err %v", len(r.Stdout), r.Code, err)
		}
	})
	t.Run("stopped at the limit", func(t *testing.T) {
		start := time.Now()
		r, err := probe(t, "sleep", 300*time.Millisecond)
		if err != nil || !r.TimedOut {
			t.Errorf("result %+v, err %v", r, err)
		}
		if d := time.Since(start); d > 20*time.Second {
			t.Errorf("took %s", d)
		}
	})
	t.Run("a child holding the pipes does not hang it", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("the grandchild outlives the probe on Windows; WaitDelay is covered by the sleep case")
		}
		start := time.Now()
		r, err := probe(t, "child", 300*time.Millisecond)
		if err != nil || !r.TimedOut {
			t.Errorf("result %+v, err %v", r, err)
		}
		if d := time.Since(start); d > 20*time.Second {
			t.Errorf("took %s", d)
		}
	})
	t.Run("cancelled by the caller", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		time.AfterFunc(200*time.Millisecond, cancel)
		env := append(os.Environ(), "WT_PROBE_HELPER=sleep")
		r, err := Probe(ctx, os.Args[0], []string{os.Args[0], "-test.run=^TestProbeHelper$"}, t.TempDir(), env, time.Minute)
		if err == nil || r.TimedOut {
			t.Errorf("result %+v, err %v", r, err)
		}
	})
}
