package agent

import (
	"os/exec"
	"runtime"
	"syscall"
)

// runProcess runs a try's child, which is killed if this program
// ends first: a window closed or killed during a try leaves no child
// running a script that loops. Linux sends the signal when the thread
// that started the child ends, not the process, so the goroutine keeps
// its thread until the child has ended.
func runProcess(cmd *exec.Cmd) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	return cmd.Run()
}
