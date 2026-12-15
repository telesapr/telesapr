package agent

import (
	"os"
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

// GoFirst has the system's out-of-memory killer take this program
// before any other, as a try's child calls it: a script that exhausts
// memory then ends the child, not the window that started it, which
// holds the user's drawing. Raising its own score needs no privilege;
// where it can't be raised the child is still the largest process, which
// the killer takes first anyway.
func GoFirst() {
	_ = os.WriteFile("/proc/self/oom_score_adj", []byte("1000"), 0)
}
