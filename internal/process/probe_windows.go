package process

import "os/exec"

// probeGroup keeps the default on Windows: exec.CommandContext terminates
// the process (TerminateProcess), and WaitDelay stops waiting for pipes a
// child of it may hold.
func probeGroup(*exec.Cmd) {}
