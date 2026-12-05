package process

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"time"
)

// ProbeLimit is the most of each stream that Probe keeps.
const ProbeLimit = 64 << 10

// ProbeResult is what a probe did: its exit code and the start of what it
// wrote, or that it did not finish in time.
type ProbeResult struct {
	Code           int
	Stdout, Stderr []byte
	// TimedOut is set when the probe was stopped because it had not
	// exited when the time was up; Code is then meaningless.
	TimedOut bool
}

// Probe runs the program at path with args (args[0] included), in dir,
// with env as its whole environment and an empty standard input, captures
// what it writes, and waits for it for at most timeout. A probe still
// running then, or when ctx is done, is stopped: on unix with its whole
// process group, so that a program it started dies with it. err is set
// when it could not be started, or when ctx ended it.
//
// It is what wt doctor runs an agent's detect with: no terminal, no
// shell, and never longer than the limit.
func Probe(parent context.Context, path string, args []string, dir string, env []string, timeout time.Duration) (ProbeResult, error) {
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	var stdout, stderr limitedBuffer
	stdout.limit, stderr.limit = ProbeLimit, ProbeLimit
	cmd := exec.CommandContext(ctx, path)
	cmd.Args, cmd.Dir, cmd.Env = args, dir, env
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	// A program the probe started may keep its pipes open after the probe
	// is stopped: stop waiting for them soon after.
	cmd.WaitDelay = 500 * time.Millisecond
	probeGroup(cmd)
	err := cmd.Run()
	r := ProbeResult{Stdout: stdout.Bytes(), Stderr: stderr.Bytes()}
	if cmd.ProcessState == nil {
		return r, err
	}
	if err := parent.Err(); err != nil {
		return r, err
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		r.TimedOut = true
		return r, nil
	}
	r.Code = exitCode(cmd.ProcessState)
	return r, nil
}

// limitedBuffer keeps the first limit bytes written to it and discards the
// rest, without failing the writer. The buffer is a field, not embedded, so
// that io.Copy cannot bypass Write through bytes.Buffer's ReadFrom.
type limitedBuffer struct {
	buf   bytes.Buffer
	limit int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if room := b.limit - b.buf.Len(); room > 0 {
		b.buf.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

func (b *limitedBuffer) Bytes() []byte { return b.buf.Bytes() }
