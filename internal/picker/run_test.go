package picker

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

// safeBuffer is the terminal's output, read while the picker writes it.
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

type result struct {
	index int
	ok    bool
	err   error
}

// start runs the picker over sampleRs with keys written to its input as
// bytes, as a terminal sends them.
func start(t *testing.T, ctx context.Context, updates <-chan RowUpdate) (keys *io.PipeWriter, out *safeBuffer, done <-chan result) {
	t.Helper()
	r, w := io.Pipe()
	out = &safeBuffer{}
	ch := make(chan result, 1)
	go func() {
		i, ok, err := Run(ctx, Options{In: r, Out: out, Environ: []string{"TERM=xterm-256color"}, Width: 80, Height: 24}, New(header, sampleRs, false), updates)
		ch <- result{i, ok, err}
	}()
	t.Cleanup(func() { w.Close() })
	return w, out, ch
}

func wait(t *testing.T, done <-chan result) result {
	t.Helper()
	select {
	case r := <-done:
		return r
	case <-time.After(10 * time.Second):
		t.Fatal("the picker did not close")
		return result{}
	}
}

func TestRunChoose(t *testing.T) {
	keys, out, done := start(t, context.Background(), nil)
	// "bil", then down (no other row), then Enter: billing, index 2 of
	// the rows given to New, not 0 of the rows shown.
	io.WriteString(keys, "bil\x1b[B\r")
	r := wait(t, done)
	if r.err != nil || !r.ok || r.index != 2 {
		t.Errorf("Run = %d, %v, %v; want 2, true, nil", r.index, r.ok, r.err)
	}
	// It drew on the alternate screen and left it.
	o := out.String()
	if !strings.Contains(o, "\x1b[?1049h") || !strings.Contains(o, "\x1b[?1049l") {
		t.Errorf("no alternate screen in the output: %q", o)
	}
	if strings.LastIndex(o, "\x1b[?1049l") < strings.LastIndex(o, "billing") {
		t.Errorf("drawing after leaving the alternate screen: %q", o)
	}
}

func TestRunCancel(t *testing.T) {
	for _, tc := range []struct{ name, keys string }{{"esc", "\x1b"}, {"ctrl-c", "\x03"}} {
		t.Run(tc.name, func(t *testing.T) {
			keys, _, done := start(t, context.Background(), nil)
			io.WriteString(keys, tc.keys)
			if r := wait(t, done); r.err != nil || r.ok {
				t.Errorf("Run = %d, %v, %v; want cancelled", r.index, r.ok, r.err)
			}
		})
	}
}

func TestRunEnterWithoutRows(t *testing.T) {
	keys, _, done := start(t, context.Background(), nil)
	io.WriteString(keys, "zzz\r")
	select {
	case r := <-done:
		t.Fatalf("Enter with no row closed the picker: %+v", r)
	case <-time.After(200 * time.Millisecond):
	}
	io.WriteString(keys, "\x15doc\r") // Ctrl-U, then a filter that matches
	if r := wait(t, done); !r.ok || r.index != 3 {
		t.Errorf("Run = %d, %v, %v; want 3", r.index, r.ok, r.err)
	}
}

func TestRunUpdates(t *testing.T) {
	updates := make(chan RowUpdate)
	keys, out, done := start(t, context.Background(), updates)
	r := row("docs", "docs", "")
	r.Cells = append(r.Cells, Cell{Text: "~7"})
	updates <- RowUpdate{Index: 3, Row: r}
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(out.String(), "~7") {
		if time.Now().After(deadline) {
			t.Fatalf("the update was not drawn: %q", out.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
	io.WriteString(keys, "\x1b")
	wait(t, done)
}

func TestRunContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	_, _, done := start(t, ctx, nil)
	time.Sleep(50 * time.Millisecond)
	cancel()
	if r := wait(t, done); !errors.Is(r.err, context.Canceled) || r.ok {
		t.Errorf("Run = %d, %v, %v; want context.Canceled", r.index, r.ok, r.err)
	}
}
