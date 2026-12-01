package ui

import (
	"fmt"
	"os"
	"os/exec"
	"slices"
	"sync"
)

// PartWindows starts windows of the program of their own, each a
// process of Exe on a model file, for Assembly > Open Part
// (Application.StartWindow), and reaps each process when it ends, so
// that none is left a zombie. The program does not wait for them when
// its own window closes: they are windows of their own, and outlive it.
type PartWindows struct {
	// Exe is the program to start, the running one; Args go before the
	// file.
	Exe  string
	Args []string

	wg sync.WaitGroup
}

// Start starts a window on path and returns once the process runs.
func (pw *PartWindows) Start(path string) error {
	cmd := exec.Command(pw.Exe, append(slices.Clone(pw.Args), path)...)
	// What the window warns of goes where this one's does.
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("starting a window on %s: %w", path, err)
	}
	pw.wg.Go(func() { _ = cmd.Wait() })
	return nil
}

// Wait waits until every window started has closed.
func (pw *PartWindows) Wait() { pw.wg.Wait() }
