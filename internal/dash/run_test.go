package dash

import (
	"bytes"
	"context"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

type safeBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *safeBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *safeBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type runResult struct {
	r   Result
	err error
}

// start runs the dashboard over sample() with keys written to its input
// as bytes, as a terminal sends them.
func start(t *testing.T, f *fake) (keys *io.PipeWriter, out *safeBuffer, prog <-chan Program, done <-chan runResult) {
	t.Helper()
	r, w := io.Pipe()
	out = &safeBuffer{}
	ch := make(chan runResult, 1)
	pc := make(chan Program, 1)
	go func() {
		res, err := Run(context.Background(), Options{In: r, Out: out, Environ: []string{"TERM=xterm-256color"}, Width: 80, Height: 24},
			New(header, sample(), false, f, nil), func(p Program) { pc <- p })
		ch <- runResult{res, err}
	}()
	t.Cleanup(func() { w.Close() })
	return w, out, pc, ch
}

func wait(t *testing.T, done <-chan runResult) runResult {
	t.Helper()
	select {
	case r := <-done:
		return r
	case <-time.After(10 * time.Second):
		t.Fatal("the dashboard did not close")
		return runResult{}
	}
}

func waitFor(t *testing.T, out *safeBuffer, s string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !strings.Contains(out.String(), s) {
		if time.Now().After(deadline) {
			t.Fatalf("%q never drawn", s)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestRunOutcomes(t *testing.T) {
	for _, tc := range []struct {
		keys string
		want Result
	}{
		{"q", Result{Outcome: Quit}},
		{"\x1b", Result{Outcome: Quit}},
		{"\x03", Result{Outcome: Interrupted}},
		{"j\r", Result{Outcome: Resume, Key: "/src/beta"}},
	} {
		keys, out, _, done := start(t, &fake{resumeOK: true})
		waitFor(t, out, "alpha")
		io.WriteString(keys, tc.keys)
		if r := wait(t, done); r.err != nil || r.r != tc.want {
			t.Errorf("%q: %+v, %v", tc.keys, r.r, r.err)
		}
	}
}

func TestRunSnapshot(t *testing.T) {
	keys, out, prog, done := start(t, &fake{})
	p := <-prog
	waitFor(t, out, "alpha")
	p.Send(Snapshot{Rows: []Row{row("gamma", "codex running", "")}})
	waitFor(t, out, "gamma")
	io.WriteString(keys, "q")
	wait(t, done)
	// Sending after the dashboard closed does not block.
	sent := make(chan struct{})
	go func() { p.Send(Snapshot{}); close(sent) }()
	select {
	case <-sent:
	case <-time.After(5 * time.Second):
		t.Error("Send blocked after the dashboard closed")
	}
}
