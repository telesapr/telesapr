//go:build !linux

package agent

import "os/exec"

// runProcess runs a try's child. Here the system can't kill it with
// this program; it keeps its time limit itself (run --timeout).
func runProcess(cmd *exec.Cmd) error {
	return cmd.Run()
}

// GoFirst would have the system take this program first when memory
// runs out; it is the Linux kernel's alone.
func GoFirst() {}
